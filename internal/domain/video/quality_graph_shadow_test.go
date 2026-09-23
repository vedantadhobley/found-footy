// quality_graph_shadow_test.go — Additive ordering and direct-union coverage invariants.
package video

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestQualityGraphShadowShowsTwoBetterPartsBefore720Fallback(t *testing.T) {
	eventID := uuid.New()
	hashes := qualityGraphHashes(70)
	anchor := qualityTestNode(eventID, 1, 1280, 720, 30, 2_000_000, 7*time.Second, hashes, true)
	first := qualityTestNode(eventID, 2, 1920, 1080, 60, 9_000_000, 4*time.Second, slices.Clone(hashes[:35]), false)
	second := qualityTestNode(eventID, 3, 1920, 1080, 60, 9_000_000, 4*time.Second, slices.Clone(hashes[35:]), false)
	first.Asset.SupersededBy, second.Asset.SupersededBy = &anchor.Asset.ID, &anchor.Asset.ID
	snapshot := qualityGraphTestSnapshot(eventID, anchor, first, second)
	plan, err := PlanQualityShadow(snapshot, []PixelEvidence{
		qualityTestEvidence(anchor.Asset, 30), qualityTestEvidence(first.Asset, 60), qualityTestEvidence(second.Asset, 60),
	}, SelectionPolicy{MaxHamming: 0, MinRun: 30})
	if err != nil {
		t.Fatal(err)
	}
	want := []uuid.UUID{first.Asset.ID, second.Asset.ID, anchor.Asset.ID}
	if !slices.Equal(plan.Graph.Order, want) || !slices.Equal(plan.Graph.PredictedVisibleOrder, want) ||
		!plan.Graph.SupportComplete || len(plan.Graph.Promotions) != 2 ||
		len(plan.Graph.Anchors) != 1 || !plan.Graph.Anchors[0].FullyCovered ||
		plan.Graph.Anchors[0].CoveredSamples != 70 || len(plan.Graph.Anchors[0].Uncovered) != 0 ||
		len(plan.Graph.Anchors[0].Witnesses) != 2 ||
		!slices.Equal(plan.Selected, []uuid.UUID{anchor.Asset.ID}) {
		t.Fatalf("graph = %+v; anchored = %+v", plan.Graph, plan.Selected)
	}
}

func TestQualityGraphShadowBridgeDoesNotTransferCoverage(t *testing.T) {
	eventID := uuid.New()
	hashes := qualityGraphHashes(80)
	first := qualityTestNode(eventID, 1, 1280, 720, 30, 2_000_000, 4*time.Second, slices.Clone(hashes[:40]), true)
	second := qualityTestNode(eventID, 2, 1280, 720, 30, 2_000_000, 4*time.Second, slices.Clone(hashes[40:]), true)
	bridge := qualityTestNode(eventID, 3, 1920, 1080, 60, 9_000_000, 4*time.Second, slices.Clone(hashes[20:60]), false)
	bridge.Asset.SupersededBy = &first.Asset.ID
	plan, err := PlanQualityShadow(qualityGraphTestSnapshot(eventID, first, second, bridge), []PixelEvidence{
		qualityTestEvidence(first.Asset, 30), qualityTestEvidence(second.Asset, 30), qualityTestEvidence(bridge.Asset, 60),
	}, SelectionPolicy{MaxHamming: 0, MinRun: 20})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(plan.Graph.Order, []uuid.UUID{bridge.Asset.ID, first.Asset.ID, second.Asset.ID}) ||
		len(plan.Graph.Promotions) != 1 || plan.Graph.Promotions[0].DirectAnchorID != first.Asset.ID ||
		len(plan.Graph.Anchors) != 2 || plan.Graph.Anchors[0].CoveredSamples != 20 ||
		plan.Graph.Anchors[1].CoveredSamples != 20 ||
		!slices.Equal(plan.Graph.Anchors[1].Uncovered, []QualitySampleSpan{{Start: 20, End: 40}}) {
		t.Fatalf("bridge graph = %+v", plan.Graph)
	}
}

func TestQualityGraphShadowBoundsLargeEventWithoutDroppingAnchors(t *testing.T) {
	eventID := uuid.New()
	anchor := qualityTestNode(eventID, 1, 1280, 720, 30, 2_000_000, 4*time.Second, qualityGraphHashes(40), true)
	nodes := []SelectionNode{anchor}
	for i := 2; i <= qualityGraphMaxNodes+1; i++ {
		candidate := qualityTestNode(eventID, i, 1920, 1080, 60, 9_000_000, 4*time.Second, qualityGraphHashes(40), false)
		candidate.Asset.SupersededBy = &anchor.Asset.ID
		nodes = append(nodes, candidate)
	}
	plan, err := PlanQualityShadow(qualityGraphTestSnapshot(eventID, nodes...), []PixelEvidence{
		qualityTestEvidence(anchor.Asset, 30),
	}, SelectionPolicy{MaxHamming: 0, MinRun: 30})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Graph.SkippedReason != "node_limit" ||
		!slices.Equal(plan.Graph.Order, []uuid.UUID{anchor.Asset.ID}) ||
		len(plan.Graph.Promotions) != 0 || plan.Graph.SupportComplete {
		t.Fatalf("bounded graph = %+v", plan.Graph)
	}
}

func TestQualityGraphShadowBoundsLongEventWithoutDroppingAnchor(t *testing.T) {
	eventID := uuid.New()
	anchor := qualityTestNode(eventID, 1, 1280, 720, 30, 2_000_000, 4*time.Second,
		qualityGraphHashes(qualityGraphMaxTotalSamples+1), true)
	plan, err := PlanQualityShadow(qualityGraphTestSnapshot(eventID, anchor), []PixelEvidence{
		qualityTestEvidence(anchor.Asset, 30),
	}, SelectionPolicy{MaxHamming: 0, MinRun: 30})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Graph.SkippedReason != "sample_limit" ||
		!slices.Equal(plan.Graph.Order, []uuid.UUID{anchor.Asset.ID}) ||
		plan.Graph.Anchors[0].UncoveredSamples != qualityGraphMaxTotalSamples+1 {
		t.Fatalf("bounded graph = %+v", plan.Graph)
	}
}

func TestQualityGraphShadowKeepsBetter720AndDoesNotEquateHashCoverageWithQuality(t *testing.T) {
	eventID := uuid.New()
	hashes := qualityGraphHashes(70)
	anchor := qualityTestNode(eventID, 1, 1280, 720, 60, 2_000_000, 7*time.Second, hashes, true)
	first := qualityTestNode(eventID, 2, 1280, 720, 30, 1_500_000, 4*time.Second, slices.Clone(hashes[:35]), false)
	second := qualityTestNode(eventID, 3, 1280, 720, 50, 1_500_000, 4*time.Second, slices.Clone(hashes[35:]), false)
	first.Asset.SupersededBy, second.Asset.SupersededBy = &anchor.Asset.ID, &anchor.Asset.ID
	plan, err := PlanQualityShadow(qualityGraphTestSnapshot(eventID, anchor, first, second), []PixelEvidence{
		qualityTestEvidence(anchor.Asset, 60), qualityTestEvidence(first.Asset, 30), qualityTestEvidence(second.Asset, 50),
	}, SelectionPolicy{MaxHamming: 0, MinRun: 30})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(plan.Graph.Order, []uuid.UUID{anchor.Asset.ID}) || len(plan.Graph.Promotions) != 0 ||
		plan.Graph.Anchors[0].FullyCovered {
		t.Fatalf("graph = %+v", plan.Graph)
	}
}

func TestQualityGraphShadowPreservesUnrelatedAnchorPosition(t *testing.T) {
	eventID := uuid.New()
	firstHashes, secondHashes := qualityGraphHashes(40), qualityGraphHashes(100)[60:]
	first := qualityTestNode(eventID, 1, 1280, 720, 30, 2_000_000, 4*time.Second, firstHashes, true)
	second := qualityTestNode(eventID, 2, 1280, 720, 30, 2_000_000, 4*time.Second, secondHashes, true)
	better := qualityTestNode(eventID, 3, 1920, 1080, 60, 9_000_000, 4*time.Second, slices.Clone(secondHashes), false)
	better.Asset.SupersededBy = &second.Asset.ID
	plan, err := PlanQualityShadow(qualityGraphTestSnapshot(eventID, first, second, better), []PixelEvidence{
		qualityTestEvidence(first.Asset, 30), qualityTestEvidence(second.Asset, 30), qualityTestEvidence(better.Asset, 60),
	}, SelectionPolicy{MaxHamming: 0, MinRun: 30})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(plan.Graph.Order, []uuid.UUID{first.Asset.ID, better.Asset.ID, second.Asset.ID}) {
		t.Fatalf("order = %v", plan.Graph.Order)
	}
}

func TestQualityGraphShadowLeavesVisibilityUnknownForMissingSourceAttribution(t *testing.T) {
	eventID := uuid.New()
	hashes := qualityGraphHashes(40)
	anchor := qualityTestNode(eventID, 1, 1280, 720, 30, 2_000_000, 4*time.Second, hashes, true)
	better := qualityTestNode(eventID, 2, 1920, 1080, 60, 9_000_000, 4*time.Second, slices.Clone(hashes), false)
	better.Asset.SupersededBy = &anchor.Asset.ID
	legacy := qualityTestNode(eventID, 3, 1280, 720, 30, 2_000_000, 4*time.Second, slices.Clone(qualityGraphHashes(100)[60:]), false)
	legacy.Asset.SupersededBy = &anchor.Asset.ID
	snapshot := qualityGraphTestSnapshot(eventID, anchor, better, legacy)
	snapshot.Sources = snapshot.Sources[:2]
	plan, err := PlanQualityShadow(snapshot, []PixelEvidence{
		qualityTestEvidence(anchor.Asset, 30), qualityTestEvidence(better.Asset, 60),
	}, SelectionPolicy{MaxHamming: 0, MinRun: 30})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(plan.Graph.Order, []uuid.UUID{better.Asset.ID, anchor.Asset.ID}) ||
		plan.Graph.SupportComplete || len(plan.Graph.PredictedVisibleOrder) != 0 || plan.Graph.ProjectedDirectSupport != nil {
		t.Fatalf("graph = %+v", plan.Graph)
	}
}

func TestQualityGraphShadowDoesNotPromoteWithUnknownBitrate(t *testing.T) {
	eventID := uuid.New()
	hashes := qualityGraphHashes(40)
	anchor := qualityTestNode(eventID, 1, 1280, 720, 30, 2_000_000, 4*time.Second, hashes, true)
	better := qualityTestNode(eventID, 2, 1920, 1080, 60, 9_000_000, 4*time.Second, slices.Clone(hashes), false)
	better.Asset.SupersededBy = &anchor.Asset.ID
	anchor.Asset.Bitrate, better.Asset.Bitrate = nil, nil
	plan, err := PlanQualityShadow(qualityGraphTestSnapshot(eventID, anchor, better), []PixelEvidence{
		qualityTestEvidence(anchor.Asset, 30), qualityTestEvidence(better.Asset, 60),
	}, SelectionPolicy{MaxHamming: 0, MinRun: 30})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(plan.Graph.Order, []uuid.UUID{anchor.Asset.ID}) ||
		!slices.Equal(plan.Selected, []uuid.UUID{anchor.Asset.ID}) {
		t.Fatalf("unknown bitrate promoted a clip: graph=%+v anchored=%v", plan.Graph, plan.Selected)
	}
}

func qualityGraphTestSnapshot(eventID uuid.UUID, nodes ...SelectionNode) SelectionSnapshot {
	snapshot := SelectionSnapshot{EventID: eventID, FixtureID: 7, Nodes: nodes}
	for _, node := range nodes {
		snapshot.Sources = append(snapshot.Sources, SelectionSource{
			ID: uuid.New(), ObservedAssetID: node.Asset.ID, CreditedAssetID: node.Asset.ID,
		})
	}
	return snapshot
}

func qualityGraphHashes(count int) []uint64 {
	hashes := make([]uint64, count)
	for i := range hashes {
		value := uint64(i+1) + 0x9e3779b97f4a7c15
		value = (value ^ value>>30) * 0xbf58476d1ce4e5b9
		value = (value ^ value>>27) * 0x94d049bb133111eb
		hashes[i] = value ^ value>>31
	}
	return hashes
}
