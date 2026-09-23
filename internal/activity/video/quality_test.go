// Quality activity tests keep deterministic evidence and shadow planning isolated from public selection writes.
package video

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	dvideo "github.com/vedantadhobley/found-footy/internal/domain/video"
)

type qualityAssetRepoFake struct{ asset *dvideo.Asset }

func (f *qualityAssetRepoFake) Get(context.Context, uuid.UUID) (*dvideo.Asset, error) {
	return f.asset, nil
}
func (f *qualityAssetRepoFake) ListByEvent(context.Context, uuid.UUID) ([]*dvideo.Asset, error) {
	return []*dvideo.Asset{f.asset}, nil
}
func (f *qualityAssetRepoFake) InsertAsset(context.Context, *dvideo.Asset) (bool, error) {
	return false, nil
}
func (f *qualityAssetRepoFake) AddPopularity(context.Context, uuid.UUID, int) error   { return nil }
func (f *qualityAssetRepoFake) Supersede(context.Context, uuid.UUID, uuid.UUID) error { return nil }
func (f *qualityAssetRepoFake) ListUnreclaimedObjectsByEvent(context.Context, uuid.UUID) ([]dvideo.ObjectRef, error) {
	return nil, nil
}
func (f *qualityAssetRepoFake) MarkObjectReclaimed(context.Context, uuid.UUID) error { return nil }
func (f *qualityAssetRepoFake) ListUnreclaimedEventIDsBefore(context.Context, time.Time) ([]uuid.UUID, error) {
	return nil, nil
}

type qualitySelectionRepoFake struct {
	snapshot dvideo.SelectionSnapshot
	commits  int
}

func (f *qualitySelectionRepoFake) LoadSelection(context.Context, uuid.UUID) (dvideo.SelectionSnapshot, error) {
	return f.snapshot, nil
}
func (f *qualitySelectionRepoFake) CommitSelection(context.Context, dvideo.SelectionRequest) (dvideo.SelectionResult, error) {
	f.commits++
	return dvideo.SelectionResult{}, nil
}

type qualityRepoFake struct {
	evidence []dvideo.PixelEvidence
	records  []dvideo.QualityShadowRecord
}

func (f *qualityRepoFake) GetPixelEvidence(_ context.Context, assetID uuid.UUID, version string) (dvideo.PixelEvidence, error) {
	for _, evidence := range f.evidence {
		if evidence.AssetID == assetID.String() && evidence.Version == version {
			return evidence, nil
		}
	}
	return dvideo.PixelEvidence{}, dvideo.ErrNotFound
}
func (f *qualityRepoFake) ListPixelEvidenceByEvent(_ context.Context, eventID uuid.UUID, version string) ([]dvideo.PixelEvidence, error) {
	var out []dvideo.PixelEvidence
	for _, evidence := range f.evidence {
		if evidence.EventID == eventID.String() && evidence.Version == version {
			out = append(out, evidence)
		}
	}
	return out, nil
}
func (f *qualityRepoFake) PutPixelEvidence(_ context.Context, evidence dvideo.PixelEvidence) (dvideo.PixelEvidence, error) {
	f.evidence = append(f.evidence, evidence)
	return evidence, nil
}
func (f *qualityRepoFake) PutQualityShadow(_ context.Context, record dvideo.QualityShadowRecord) (dvideo.QualityShadowRecord, error) {
	f.records = append(f.records, record)
	return record, nil
}

type qualityObjectStoreFake struct{ downloads int }

func (f *qualityObjectStoreFake) Download(context.Context, string) (io.ReadCloser, int64, error) {
	f.downloads++
	return io.NopCloser(bytes.NewReader(nil)), 0, nil
}

type qualityMeasurerFake struct{ calls int }

func (f *qualityMeasurerFake) MeasurePixelEvidence(context.Context, string, int, int, float64) (dvideo.PixelEvidence, error) {
	f.calls++
	return dvideo.PixelEvidence{}, nil
}

type serialQualityMeasurer struct {
	started chan struct{}
	release chan struct{}
}

func (f *serialQualityMeasurer) MeasurePixelEvidence(context.Context, string, int, int, float64) (dvideo.PixelEvidence, error) {
	f.started <- struct{}{}
	<-f.release
	return dvideo.PixelEvidence{}, nil
}

func TestMeasureQualityShadowReusesFactsWithoutPublicSelectionWrite(t *testing.T) {
	eventID, assetID := uuid.New(), uuid.New()
	frameRate, bitrate := 30.0, 3_000_000
	asset := &dvideo.Asset{
		ID: assetID, EventID: eventID, FixtureID: 7, S3Bucket: "bucket", S3Key: "clip.mp4",
		MD5: make([]byte, 16), FrameHashVersion: dvideo.CurrentFrameHashVersion(.1), FrameHashes: []uint64{1, 2, 3},
		Width: 1280, Height: 720, DurationMS: 10_000, FileSizeBytes: 1_000_000,
		Bitrate: &bitrate, FrameRate: &frameRate, Popularity: 1, FirstSeenAt: time.Unix(1, 0).UTC(),
	}
	share := &dvideo.Share{ID: "s_anchor", AssetID: assetID, EventID: eventID, TimestampVerified: true,
		State: dvideo.ShareStateActive, Rank: 1, CreatedAt: asset.FirstSeenAt}
	evidence := dvideo.PixelEvidence{
		Version: dvideo.PixelEvidenceVersion, AssetID: assetID.String(), EventID: eventID.String(), FixtureID: 7,
		ReportedFPS: 30, DecodedFrames: 60,
		WindowCounts: map[string]int{string(dvideo.CadenceNoRepeat): 1},
		Windows:      []dvideo.CadenceWindow{{Classification: dvideo.CadenceNoRepeat}},
		ActivePicture: dvideo.ActivePictureEvidence{Status: dvideo.ActivePictureFullFrame, SampledFrames: 9, UsableSamples: 9,
			EstimatedActiveWidth: 1280, EstimatedActiveHeight: 720},
	}
	selection := &qualitySelectionRepoFake{snapshot: dvideo.SelectionSnapshot{
		EventID: eventID, FixtureID: 7,
		Nodes:   []dvideo.SelectionNode{{Asset: asset, Share: share}},
		Sources: []dvideo.SelectionSource{{ID: uuid.New(), ObservedAssetID: assetID, CreditedAssetID: assetID}},
	}}
	quality := &qualityRepoFake{evidence: []dvideo.PixelEvidence{evidence}}
	store, measurer := &qualityObjectStoreFake{}, &qualityMeasurerFake{}
	activities := &QualityActivities{
		S3: store, FFmpeg: measurer, Assets: &qualityAssetRepoFake{asset: asset}, Selection: selection, Quality: quality,
		ScratchDir: t.TempDir(), Policy: dvideo.SelectionPolicy{MaxHamming: 12, MinRun: 30, MaxGaps: 3,
			LongMaxHamming: 16, LongMinRun: 50, LongMaxGaps: 5},
	}
	out, err := activities.MeasureQualityShadow(t.Context(), MeasureQualityShadowInput{AssetID: assetID, EventID: eventID, FixtureID: 7})
	require.NoError(t, err)
	require.True(t, out.EvidenceReused)
	require.False(t, out.Measured)
	require.NotEqual(t, uuid.Nil, out.PlanID)
	require.Equal(t, 1, out.Anchors)
	require.Equal(t, 1, out.Proposed)
	require.Equal(t, 1, out.GraphProposed)
	require.Equal(t, 1, out.GraphVisible)
	require.True(t, out.GraphSupportComplete)
	require.False(t, out.GraphChanged)
	require.Empty(t, out.GraphSkipped)
	require.Zero(t, store.downloads)
	require.Zero(t, measurer.calls)
	require.Zero(t, selection.commits, "shadow evaluation cannot write public selection")
	require.Len(t, quality.records, 1)
	require.Equal(t, []uuid.UUID{assetID}, quality.records[0].Plan.Graph.Order)
}

func TestQualityMeasurementUsesOneBackgroundDecodeSlot(t *testing.T) {
	frameRate := 30.0
	asset := &dvideo.Asset{S3Key: "clip.mp4", Width: 1280, Height: 720, FileSizeBytes: 0, FrameRate: &frameRate}
	measurer := &serialQualityMeasurer{started: make(chan struct{}, 2), release: make(chan struct{}, 2)}
	activities := &QualityActivities{S3: &qualityObjectStoreFake{}, FFmpeg: measurer, ScratchDir: t.TempDir()}
	errorsOut := make(chan error, 2)
	go func() {
		_, err := activities.measureAsset(t.Context(), asset)
		errorsOut <- err
	}()
	<-measurer.started
	go func() {
		_, err := activities.measureAsset(t.Context(), asset)
		errorsOut <- err
	}()
	select {
	case <-measurer.started:
		t.Fatal("second background decode started before the first released its slot")
	case <-time.After(50 * time.Millisecond):
	}
	measurer.release <- struct{}{}
	select {
	case <-measurer.started:
	case <-time.After(2 * time.Second):
		t.Fatal("second background decode did not acquire the released slot")
	}
	measurer.release <- struct{}{}
	require.NoError(t, <-errorsOut)
	require.NoError(t, <-errorsOut)
}
