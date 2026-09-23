// event_planner_cumulative_test.go — Direct-union, quality and visibility replay invariants.
package main

import (
	"reflect"
	"slices"
	"testing"
)

// cumulativeTestEvent creates one accepted incumbent and two retained MD5s
// whose distinct direct sections jointly cover its measured timeline.
func cumulativeTestEvent() (eventPlannerReportEvent, []asset) {
	hashes := make([]uint64, 70)
	for index := range hashes {
		hashes[index] = cumulativeTestHash(uint64(index + 1))
	}
	anchor := coverageSweepAsset("anchor", hashes)
	anchor.popularity, anchor.observedPopularity = 3, 3
	first := coverageSweepAsset("first", slices.Clone(hashes[:35]))
	second := coverageSweepAsset("second", slices.Clone(hashes[35:]))
	for _, item := range []*asset{&first, &second} {
		item.shareState, item.supersededBy = "superseded", anchor.id
		item.popularity, item.observedPopularity = 1, 1
	}
	event := eventPlannerReportEvent{CurrentSelectedOrder: []string{anchor.id}, Nodes: []eventPlannerNode{
		cumulativeTestNode(anchor.id, 720, 30, 2, 7000),
		cumulativeTestNode(first.id, 1080, 30, 2, 3500),
		cumulativeTestNode(second.id, 1080, 30, 2, 3500),
	}}
	return event, []asset{anchor, first, second}
}

func cumulativeTestHash(value uint64) uint64 {
	value += 0x9e3779b97f4a7c15
	value = (value ^ value>>30) * 0xbf58476d1ce4e5b9
	value = (value ^ value>>27) * 0x94d049bb133111eb
	return value ^ value>>31
}

func cumulativeTestNode(id string, resolution, cadence, density float64, duration int) eventPlannerNode {
	return eventPlannerNode{AssetID: id, Verified: true, PixelEvidence: true,
		Technical:    plannerTestNode(id, true, resolution, cadence, density, duration).Technical,
		Presentation: plannerPresentationFeatures{Measured: true}}
}

// TestCumulativePlannerUsesTwoDirectWitnesses proves two individually partial
// clips can replace one anchor without inventing a transitive match.
func TestCumulativePlannerUsesTwoDirectWitnesses(t *testing.T) {
	event, assets := cumulativeTestEvent()
	decision, err := planCumulativeAnchoredEvent(event, assets)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(decision.Selected, []string{"first", "second"}) ||
		!slices.Equal(decision.Visible, []string{"first", "second"}) ||
		len(decision.Suppressed) != 1 || decision.Suppressed[0].Coverage.CoveredSamples != 70 ||
		decision.Suppressed[0].Coverage.UncoveredSamples != 0 ||
		len(decision.Suppressed[0].Witnesses) != 2 ||
		decision.DirectSupport["first"] != 4 || decision.DirectSupport["second"] != 4 {
		t.Fatalf("decision = %+v", decision)
	}
}

// TestCumulativePlannerUnionsOverlappingSectionsOnce prevents two covering
// renditions from manufacturing more footage than the incumbent contains.
func TestCumulativePlannerUnionsOverlappingSectionsOnce(t *testing.T) {
	event, assets := cumulativeTestEvent()
	assets[1].frameHashes = slices.Clone(assets[0].frameHashes[:45])
	assets[2].frameHashes = slices.Clone(assets[0].frameHashes[30:])
	decision, err := planCumulativeAnchoredEvent(event, assets)
	if err != nil {
		t.Fatal(err)
	}
	if len(decision.Suppressed) != 1 || decision.Suppressed[0].Coverage.CoveredSamples != 70 ||
		decision.Suppressed[0].Coverage.UncoveredSamples != 0 {
		t.Fatalf("decision = %+v", decision)
	}
}

// TestCumulativePlannerUsesMeasuredCadenceGain keeps a real 60-fps advantage
// available without conflating it with resolution or bitrate density.
func TestCumulativePlannerUsesMeasuredCadenceGain(t *testing.T) {
	event, assets := cumulativeTestEvent()
	event.Nodes[1].Technical.ResolutionPixels = 720
	event.Nodes[2].Technical.ResolutionPixels = 720
	event.Nodes[1].Technical.EffectiveCadence = 60
	decision, err := planCumulativeAnchoredEvent(event, assets)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(decision.Selected, []string{"first", "second"}) {
		t.Fatalf("decision = %+v", decision)
	}
	event.Nodes[1].Technical.EffectiveCadence = 30 // Reported 60, measured 30.
	decision, err = planCumulativeAnchoredEvent(event, assets)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(decision.Selected, []string{"anchor"}) {
		t.Fatalf("unearned cadence gain replaced anchor: %+v", decision)
	}
}

// TestCumulativePlannerAllowsSingleLongerEquivalentSuperset preserves the
// existing context tiebreak without requiring a pixel-area improvement.
func TestCumulativePlannerAllowsSingleLongerEquivalentSuperset(t *testing.T) {
	event, assets := cumulativeTestEvent()
	extra := make([]uint64, 20)
	for index := range extra {
		extra[index] = cumulativeTestHash(uint64(index + 100))
	}
	assets[1].frameHashes = append(slices.Clone(assets[0].frameHashes), extra...)
	assets[1].durationMS = 9000
	event.Nodes[1].Technical = event.Nodes[0].Technical
	event.Nodes[1].Technical.DurationMS = 9000
	event.Nodes = event.Nodes[:2]
	decision, err := planCumulativeAnchoredEvent(event, assets)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(decision.Selected, []string{"first"}) {
		t.Fatalf("decision = %+v", decision)
	}
}

// TestCumulativePlannerRetainsUncoveredInterior preserves a clip when a
// plausible pair leaves five measured frames of its own action uncovered.
func TestCumulativePlannerRetainsUncoveredInterior(t *testing.T) {
	event, assets := cumulativeTestEvent()
	assets[2].frameHashes = slices.Clone(assets[0].frameHashes[40:])
	decision, err := planCumulativeAnchoredEvent(event, assets)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(decision.Selected, []string{"anchor"}) ||
		decision.Outcomes[0].BestCoverage == nil ||
		decision.Outcomes[0].BestCoverage.UncoveredSamples != 5 ||
		!slices.Equal(decision.Outcomes[0].BestCoverage.InteriorGaps, []frameInterval{{Start: 35, End: 40}}) {
		t.Fatalf("decision = %+v", decision)
	}
}

// TestCumulativePlannerKeepsAmbiguousSets refuses to select an arbitrary
// first-half rendition when two equally strong minimum covers exist.
func TestCumulativePlannerKeepsAmbiguousSets(t *testing.T) {
	event, assets := cumulativeTestEvent()
	third := coverageSweepAsset("third", slices.Clone(assets[1].frameHashes))
	third.shareState, third.supersededBy = "superseded", "anchor"
	assets = append(assets, third)
	event.Nodes = append(event.Nodes, cumulativeTestNode("third", 1080, 30, 2, 3500))
	decision, err := planCumulativeAnchoredEvent(event, assets)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(decision.Selected, []string{"anchor"}) ||
		decision.Outcomes[0].Outcome != "kept_ambiguous_sets" || decision.Outcomes[0].AlternativeSets != 2 {
		t.Fatalf("decision = %+v", decision)
	}
}

// TestCumulativePlannerRetainsQualityFloor refuses to trade a material
// compression-density loss for more encoded pixels or context.
func TestCumulativePlannerRetainsQualityFloor(t *testing.T) {
	event, assets := cumulativeTestEvent()
	event.Nodes[1].Technical.SpatialBitrateDensity = 1
	decision, err := planCumulativeAnchoredEvent(event, assets)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(decision.Selected, []string{"anchor"}) {
		t.Fatalf("quality floor failed: %+v", decision)
	}
}

// TestCumulativePlannerBoundsSetSearch makes a high-degree event fail open
// rather than silently choose a subset under an unbounded search.
func TestCumulativePlannerBoundsSetSearch(t *testing.T) {
	event, assets := cumulativeTestEvent()
	for index := 0; index < maxCumulativeChallengers; index++ {
		copy := assets[1]
		copy.id = string(rune('d' + index))
		copy.shareID = "s_" + copy.id
		assets = append(assets, copy)
		node := event.Nodes[1]
		node.AssetID = copy.id
		event.Nodes = append(event.Nodes, node)
	}
	decision, err := planCumulativeAnchoredEvent(event, assets)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(decision.Selected, []string{"anchor"}) ||
		decision.Outcomes[0].Outcome != "kept_bounded_challengers" {
		t.Fatalf("decision = %+v", decision)
	}
}

// TestCumulativePlannerRestoresWhenFF078HidesWitnesses checks the final
// public set, not merely the proposed graph-selection set.
func TestCumulativePlannerRestoresWhenFF078HidesWitnesses(t *testing.T) {
	event, assets := cumulativeTestEvent()
	assets[0].observedPopularity, assets[0].popularity = 0, 1 // Incomplete old source export.
	other := coverageSweepAsset("other", make([]uint64, 70))
	for index := range other.frameHashes {
		other.frameHashes[index] = ^assets[0].frameHashes[index]
	}
	other.observedPopularity, other.popularity = 3, 3
	assets = append(assets, other)
	event.CurrentSelectedOrder = append(event.CurrentSelectedOrder, "other")
	event.Nodes = append(event.Nodes, cumulativeTestNode("other", 720, 30, 2, 7000))
	decision, err := planCumulativeAnchoredEvent(event, assets)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(decision.Selected, []string{"anchor", "other"}) ||
		decision.Outcomes[0].Outcome != "restored_after_visibility" || len(decision.Suppressed) != 0 {
		t.Fatalf("decision = %+v", decision)
	}
}

// TestCumulativePlannerRejectsHiddenTransitiveBridge uses A↔B and B↔C
// matches whose A↔C Hamming distance exceeds both production routes.
func TestCumulativePlannerRejectsHiddenTransitiveBridge(t *testing.T) {
	hashes := make([]uint64, 40)
	for index := range hashes {
		hashes[index] = cumulativeTestHash(uint64(index + 1))
	}
	a := coverageSweepAsset("a", hashes)
	b := coverageSweepAsset("b", slices.Clone(hashes))
	c := coverageSweepAsset("c", slices.Clone(hashes))
	for index := range hashes {
		b.frameHashes[index] ^= (1 << 10) - 1
		c.frameHashes[index] ^= (1 << 20) - 1
	}
	a.popularity, c.popularity = 3, 3
	b.shareState, b.supersededBy = "superseded", "a"
	event := eventPlannerReportEvent{CurrentSelectedOrder: []string{"a", "c"}, Nodes: []eventPlannerNode{
		cumulativeTestNode("a", 150, 30, 2, 4000),
		cumulativeTestNode("b", 120, 30, 2, 4000),
		cumulativeTestNode("c", 90, 30, 2, 4000),
	}}
	decision, err := planCumulativeAnchoredEvent(event, []asset{a, b, c})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(decision.Selected, []string{"a", "c"}) {
		t.Fatalf("decision = %+v", decision)
	}
}

// TestCumulativePlannerRequiresMeasuredPixelsAndOwnCategory keeps unknown or
// opposite-verdict challengers out of a video-quality claim.
func TestCumulativePlannerRequiresMeasuredPixelsAndOwnCategory(t *testing.T) {
	for _, testCase := range []struct {
		name   string
		mutate func(*eventPlannerReportEvent, []asset)
	}{
		{name: "unknown pixels", mutate: func(event *eventPlannerReportEvent, _ []asset) {
			event.Nodes[1].PixelEvidence = false
		}},
		{name: "opposite verification", mutate: func(event *eventPlannerReportEvent, assets []asset) {
			event.Nodes[2].Verified = false
			assets[2].verified = false
		}},
		{name: "reclaimed media", mutate: func(_ *eventPlannerReportEvent, assets []asset) {
			assets[1].objectReclaimedAt = "2026-09-23"
		}},
	} {
		event, assets := cumulativeTestEvent()
		testCase.mutate(&event, assets)
		decision, err := planCumulativeAnchoredEvent(event, assets)
		if err != nil {
			t.Fatalf("%s: %v", testCase.name, err)
		}
		if !slices.Equal(decision.Selected, []string{"anchor"}) {
			t.Fatalf("%s: decision = %+v", testCase.name, decision)
		}
	}
}

// TestCumulativePlannerIgnoresNodeOrder keeps SQL and map iteration out of
// the decision while preserving the explicit chronological anchor order.
func TestCumulativePlannerIgnoresNodeOrder(t *testing.T) {
	event, assets := cumulativeTestEvent()
	baseline, err := planCumulativeAnchoredEvent(event, assets)
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(event.Nodes)
	slices.Reverse(assets)
	reversed, err := planCumulativeAnchoredEvent(event, assets)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(baseline, reversed) {
		t.Fatalf("baseline=%+v reversed=%+v", baseline, reversed)
	}
}
