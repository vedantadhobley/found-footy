// Post-placement quality activities persist local pixel facts and shadow-only graph plans.
package video

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/vedantadhobley/found-footy/internal/activity/heartbeat"
	dvideo "github.com/vedantadhobley/found-footy/internal/domain/video"
)

type pixelEvidenceMeasurer interface {
	MeasurePixelEvidence(context.Context, string, int, int, float64) (dvideo.PixelEvidence, error)
}

type qualityObjectStore interface {
	Download(context.Context, string) (io.ReadCloser, int64, error)
}

// QualityActivities owns the isolated post-publication evidence path. It has
// no share writer and cannot apply its shadow plan.
type QualityActivities struct {
	S3         qualityObjectStore
	FFmpeg     pixelEvidenceMeasurer
	Assets     dvideo.AssetRepo
	Selection  dvideo.SelectionRepo
	Quality    dvideo.QualityRepo
	ScratchDir string
	Policy     dvideo.SelectionPolicy

	measureGateOnce sync.Once
	measureGate     chan struct{}
}

// MeasureQualityShadowInput identifies one newly retained exact variant.
type MeasureQualityShadowInput struct {
	AssetID   uuid.UUID
	EventID   uuid.UUID
	FixtureID int64
}

// MeasureQualityShadowOutput summarizes the durable diagnostic receipt.
type MeasureQualityShadowOutput struct {
	Measured             bool
	EvidenceReused       bool
	Skipped              string
	PlanID               uuid.UUID
	AnchoredChanged      bool
	GraphChanged         bool
	Anchors              int
	Proposed             int
	GraphProposed        int
	GraphVisible         int
	GraphSupportComplete bool
	GraphSkipped         string
	MissingEvidence      int
}

// MeasureQualityShadow measures one exact asset at most once per evidence
// version, then evaluates the complete current event snapshot. The public clip
// set has already been announced before this activity is scheduled.
func (a *QualityActivities) MeasureQualityShadow(ctx context.Context, in MeasureQualityShadowInput) (MeasureQualityShadowOutput, error) {
	var out MeasureQualityShadowOutput
	if in.AssetID == uuid.Nil || in.EventID == uuid.Nil || in.FixtureID <= 0 ||
		a.S3 == nil || a.FFmpeg == nil || a.Assets == nil || a.Selection == nil || a.Quality == nil {
		return out, fmt.Errorf("video.MeasureQualityShadow: incomplete input or dependencies")
	}
	if err := a.Policy.Validate(); err != nil {
		return out, fmt.Errorf("video.MeasureQualityShadow: %w", err)
	}
	defer heartbeat.Keepalive(ctx, heartbeat.Interval)()
	asset, err := a.Assets.Get(ctx, in.AssetID)
	if err != nil {
		return out, fmt.Errorf("video.MeasureQualityShadow: get asset: %w", err)
	}
	if asset.EventID != in.EventID || asset.FixtureID != in.FixtureID {
		return out, fmt.Errorf("video.MeasureQualityShadow: asset scope mismatch")
	}
	if asset.ObjectReclaimedAt != nil {
		out.Skipped = "object_reclaimed"
		return out, nil
	}
	if asset.FrameRate == nil || *asset.FrameRate <= 0 {
		out.Skipped = "frame_rate_missing"
		return out, nil
	}

	evidence, err := a.Quality.GetPixelEvidence(ctx, asset.ID, dvideo.PixelEvidenceVersion)
	switch {
	case err == nil:
		out.EvidenceReused = true
	case errors.Is(err, dvideo.ErrNotFound):
		evidence, err = a.measureAsset(ctx, asset)
		if err != nil {
			return out, err
		}
		evidence.AssetID, evidence.EventID, evidence.FixtureID = asset.ID.String(), asset.EventID.String(), asset.FixtureID
		if _, err := a.Quality.PutPixelEvidence(ctx, evidence); err != nil {
			return out, fmt.Errorf("video.MeasureQualityShadow: persist evidence: %w", err)
		}
		out.Measured = true
	default:
		return out, fmt.Errorf("video.MeasureQualityShadow: read evidence: %w", err)
	}

	snapshot, err := a.Selection.LoadSelection(ctx, in.EventID)
	if err != nil {
		return out, fmt.Errorf("video.MeasureQualityShadow: load selection: %w", err)
	}
	evidenceSet, err := a.Quality.ListPixelEvidenceByEvent(ctx, in.EventID, dvideo.PixelEvidenceVersion)
	if err != nil {
		return out, fmt.Errorf("video.MeasureQualityShadow: list evidence: %w", err)
	}
	plan, err := dvideo.PlanQualityShadow(snapshot, evidenceSet, a.Policy)
	if errors.Is(err, dvideo.ErrSelectionRemoved) {
		out.Skipped = "event_removed"
		return out, nil
	}
	if err != nil {
		return out, fmt.Errorf("video.MeasureQualityShadow: plan: %w", err)
	}
	record := dvideo.QualityShadowRecord{
		ID: uuid.NewSHA1(uuid.NameSpaceOID, []byte("quality-shadow:"+asset.ID.String()+":"+
			dvideo.PixelEvidenceVersion+":"+dvideo.QualityShadowPolicyVersion)),
		TriggerAssetID: asset.ID, EventID: in.EventID, FixtureID: in.FixtureID,
		EvidenceVersion: dvideo.PixelEvidenceVersion, PolicyVersion: dvideo.QualityShadowPolicyVersion,
		SnapshotHash: plan.SnapshotHash, Plan: plan, EvaluatedAt: time.Now().UTC(),
	}
	record, err = a.Quality.PutQualityShadow(ctx, record)
	if err != nil {
		return out, fmt.Errorf("video.MeasureQualityShadow: persist plan: %w", err)
	}
	out.PlanID, out.AnchoredChanged = record.ID, record.Plan.AnchoredChanged()
	out.Anchors, out.Proposed, out.MissingEvidence = len(record.Plan.AnchorOrder), len(record.Plan.Selected), len(record.Plan.MissingEvidence)
	out.GraphProposed, out.GraphVisible = len(record.Plan.Graph.Order), len(record.Plan.Graph.PredictedVisibleOrder)
	out.GraphChanged = !slices.Equal(record.Plan.AnchorOrder, record.Plan.Graph.Order)
	out.GraphSupportComplete, out.GraphSkipped = record.Plan.Graph.SupportComplete, record.Plan.Graph.SkippedReason
	return out, nil
}

func (a *QualityActivities) measureAsset(ctx context.Context, asset *dvideo.Asset) (dvideo.PixelEvidence, error) {
	a.measureGateOnce.Do(func() { a.measureGate = make(chan struct{}, 1) })
	select {
	case a.measureGate <- struct{}{}:
		defer func() { <-a.measureGate }()
	case <-ctx.Done():
		return dvideo.PixelEvidence{}, fmt.Errorf("video.MeasureQualityShadow: local admission: %w", ctx.Err())
	}
	if err := os.MkdirAll(a.ScratchDir, 0o755); err != nil {
		return dvideo.PixelEvidence{}, fmt.Errorf("video.MeasureQualityShadow: scratch: %w", err)
	}
	dir, err := os.MkdirTemp(a.ScratchDir, "quality-*")
	if err != nil {
		return dvideo.PixelEvidence{}, fmt.Errorf("video.MeasureQualityShadow: temp: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	videoPath := filepath.Join(dir, "video.mp4")
	rc, size, err := a.S3.Download(ctx, asset.S3Key)
	if err != nil {
		return dvideo.PixelEvidence{}, fmt.Errorf("video.MeasureQualityShadow: download: %w", err)
	}
	defer func() { _ = rc.Close() }()
	if size != asset.FileSizeBytes {
		return dvideo.PixelEvidence{}, fmt.Errorf("video.MeasureQualityShadow: object size mismatch")
	}
	file, err := os.Create(videoPath)
	if err != nil {
		return dvideo.PixelEvidence{}, fmt.Errorf("video.MeasureQualityShadow: create: %w", err)
	}
	written, copyErr := io.Copy(file, rc)
	closeErr := file.Close()
	if copyErr != nil {
		return dvideo.PixelEvidence{}, fmt.Errorf("video.MeasureQualityShadow: copy: %w", copyErr)
	}
	if closeErr != nil {
		return dvideo.PixelEvidence{}, fmt.Errorf("video.MeasureQualityShadow: close: %w", closeErr)
	}
	if written != size {
		return dvideo.PixelEvidence{}, fmt.Errorf("video.MeasureQualityShadow: short object read")
	}
	evidence, err := a.FFmpeg.MeasurePixelEvidence(ctx, videoPath, asset.Width, asset.Height, *asset.FrameRate)
	if err != nil {
		return dvideo.PixelEvidence{}, fmt.Errorf("video.MeasureQualityShadow: measure: %w", err)
	}
	return evidence, nil
}
