// Quality-shadow tests pin anchored direct replacement without public mutation.
package video

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPlanQualityShadowReplacesOnlyDirectFullCover(t *testing.T) {
	eventID := uuid.New()
	anchor := qualityTestNode(eventID, 1, 1280, 720, 30, 3_000_000, 10*time.Second, []uint64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, true)
	challenger := qualityTestNode(eventID, 2, 1920, 1080, 60, 9_000_000, 12*time.Second, []uint64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}, false)
	challenger.Asset.SupersededBy = &anchor.Asset.ID
	disconnected := qualityTestNode(eventID, 3, 1920, 1080, 60, 9_000_000, 12*time.Second, []uint64{100, 101, 102, 103, 104, 105}, false)
	disconnected.Asset.SupersededBy = &anchor.Asset.ID

	snapshot := SelectionSnapshot{
		EventID: eventID, FixtureID: 7,
		Nodes: []SelectionNode{anchor, challenger, disconnected},
		Sources: []SelectionSource{
			{ID: uuid.New(), ObservedAssetID: anchor.Asset.ID, CreditedAssetID: anchor.Asset.ID},
			{ID: uuid.New(), ObservedAssetID: challenger.Asset.ID, CreditedAssetID: anchor.Asset.ID},
			{ID: uuid.New(), ObservedAssetID: disconnected.Asset.ID, CreditedAssetID: anchor.Asset.ID},
		},
	}
	evidence := []PixelEvidence{
		qualityTestEvidence(anchor.Asset, 30), qualityTestEvidence(challenger.Asset, 60), qualityTestEvidence(disconnected.Asset, 60),
	}
	plan, err := PlanQualityShadow(snapshot, evidence, SelectionPolicy{MaxHamming: 0, MinRun: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Selected) != 1 || plan.Selected[0] != challenger.Asset.ID || !plan.AnchoredChanged() {
		t.Fatalf("plan = %+v", plan)
	}
	if len(plan.Outcomes) != 1 || plan.Outcomes[0].Outcome != "replaced" {
		t.Fatalf("outcomes = %+v", plan.Outcomes)
	}
}

func TestPlanQualityShadowKeepsAnchorWhenEvidenceMissing(t *testing.T) {
	eventID := uuid.New()
	anchor := qualityTestNode(eventID, 1, 1280, 720, 30, 3_000_000, 10*time.Second, []uint64{1, 2, 3}, true)
	snapshot := SelectionSnapshot{EventID: eventID, FixtureID: 7, Nodes: []SelectionNode{anchor},
		Sources: []SelectionSource{{ID: uuid.New(), ObservedAssetID: anchor.Asset.ID, CreditedAssetID: anchor.Asset.ID}}}
	plan, err := PlanQualityShadow(snapshot, nil, SelectionPolicy{MaxHamming: 0, MinRun: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Selected) != 1 || plan.Selected[0] != anchor.Asset.ID || len(plan.MissingEvidence) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
}

func qualityTestNode(eventID uuid.UUID, sequence int, width, height int, fps float64, bitrate int, duration time.Duration, hashes []uint64, active bool) SelectionNode {
	assetID := uuid.NewSHA1(uuid.NameSpaceOID, []byte(eventID.String()+string(rune(sequence))))
	asset := &Asset{
		ID: assetID, EventID: eventID, FixtureID: 7, S3Bucket: "bucket", S3Key: assetID.String() + ".mp4",
		MD5: make([]byte, 16), FrameHashVersion: CurrentFrameHashVersion(.1), FrameHashes: hashes,
		Width: width, Height: height, DurationMS: int(duration.Milliseconds()), FileSizeBytes: 1_000_000,
		Bitrate: &bitrate, FrameRate: &fps, Popularity: 1, FirstSeenAt: time.Unix(int64(sequence), 0).UTC(),
	}
	asset.MD5[0] = byte(sequence)
	node := SelectionNode{Asset: asset}
	if active {
		node.Share = &Share{ID: "s_anchor", AssetID: assetID, EventID: eventID, TimestampVerified: true, State: ShareStateActive, Rank: 1, CreatedAt: asset.FirstSeenAt}
	} else {
		node.Share = &Share{ID: "s_" + assetID.String()[:12], AssetID: assetID, EventID: eventID, TimestampVerified: true, State: ShareStateSuperseded, Rank: sequence, CreatedAt: asset.FirstSeenAt}
	}
	return node
}

func qualityTestEvidence(asset *Asset, fps float64) PixelEvidence {
	return PixelEvidence{
		Version: PixelEvidenceVersion, AssetID: asset.ID.String(), EventID: asset.EventID.String(), FixtureID: asset.FixtureID,
		ReportedFPS: fps, DecodedFrames: 60,
		WindowCounts: map[string]int{string(CadenceNoRepeat): 1},
		Windows:      []CadenceWindow{{Classification: CadenceNoRepeat}},
		ActivePicture: ActivePictureEvidence{Status: ActivePictureFullFrame, SampledFrames: 9, UsableSamples: 9,
			EstimatedActiveWidth: asset.Width, EstimatedActiveHeight: asset.Height},
	}
}
