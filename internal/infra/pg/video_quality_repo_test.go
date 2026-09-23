// Video quality repository integration tests pin immutable pixel evidence and retry-stable shadow receipts.
package pg_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/video"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

func TestQualityRepoPreservesImmutableEvidenceAndFirstShadowReceipt(t *testing.T) {
	pool, _, assets, _, fixtureID, eventID := setupPlacementRepo(t)
	ctx := t.Context()
	asset := newAsset(eventID, fixtureID, "quality-evidence", []uint64{1, 2, 3}, 1_000_000)
	frameRate := 30.0
	asset.FrameRate = &frameRate
	require.NoError(t, func() error {
		_, err := assets.InsertAsset(ctx, asset)
		return err
	}())

	repo := pg.NewQualityRepo(pool)
	evidence := video.PixelEvidence{
		Version: video.PixelEvidenceVersion, AssetID: asset.ID.String(), EventID: eventID.String(), FixtureID: fixtureID,
		ReportedFPS: 30, DecodedFrames: 60,
		WindowCounts: map[string]int{string(video.CadenceNoRepeat): 1},
		Windows:      []video.CadenceWindow{{Classification: video.CadenceNoRepeat}},
		ActivePicture: video.ActivePictureEvidence{Status: video.ActivePictureFullFrame, SampledFrames: 9, UsableSamples: 9,
			EstimatedActiveWidth: 1280, EstimatedActiveHeight: 720},
	}
	stored, err := repo.PutPixelEvidence(ctx, evidence)
	require.NoError(t, err)
	require.Equal(t, evidence, stored)
	retry, err := repo.PutPixelEvidence(ctx, evidence)
	require.NoError(t, err)
	require.Equal(t, stored, retry)

	changed := evidence
	changed.DecodedFrames++
	_, err = repo.PutPixelEvidence(ctx, changed)
	require.ErrorContains(t, err, "immutable evidence mismatch")

	plan := video.QualityShadowPlan{
		Version: video.QualityShadowPolicyVersion, EvidenceVersion: video.PixelEvidenceVersion,
		EventID: eventID, FixtureID: fixtureID, SnapshotHash: strings.Repeat("a", 64),
		AnchorOrder: []uuid.UUID{asset.ID}, Selected: []uuid.UUID{asset.ID},
		Graph: video.QualityGraphShadowPlan{
			Order: []uuid.UUID{asset.ID},
			Anchors: []video.QualityGraphAnchor{{AssetID: asset.ID, TotalSamples: 3,
				UncoveredSamples: 3, Uncovered: []video.QualitySampleSpan{{Start: 0, End: 3}}}},
		},
	}
	record := video.QualityShadowRecord{
		ID: uuid.New(), TriggerAssetID: asset.ID, EventID: eventID, FixtureID: fixtureID,
		EvidenceVersion: video.PixelEvidenceVersion, PolicyVersion: video.QualityShadowPolicyVersion,
		SnapshotHash: plan.SnapshotHash, Plan: plan, EvaluatedAt: time.Now().UTC().Truncate(time.Microsecond),
	}
	first, err := repo.PutQualityShadow(ctx, record)
	require.NoError(t, err)
	require.Equal(t, record.ID, first.ID)
	require.Equal(t, plan.Graph, first.Plan.Graph)

	conflict := record
	conflict.ID, conflict.SnapshotHash, conflict.Plan.SnapshotHash = uuid.New(), strings.Repeat("b", 64), strings.Repeat("b", 64)
	replayed, err := repo.PutQualityShadow(ctx, conflict)
	require.NoError(t, err)
	require.Equal(t, first.ID, replayed.ID)
	require.Equal(t, strings.Repeat("a", 64), replayed.SnapshotHash)
}
