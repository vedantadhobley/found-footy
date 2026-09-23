// event_planner_test.go — Set-wide graph-planning invariants for FF-081.
package main

import (
	"fmt"
	"slices"
	"sort"
	"testing"
)

// TestPlanAnchoredEventPreservesDisconnectedOrder proves that technical
// superiority cannot move a clip across an independent presentation family.
func TestPlanAnchoredEventPreservesDisconnectedOrder(t *testing.T) {
	nodes := []plannerNode{
		plannerTestNode("first", true, 100, 30, 2, 10_000),
		plannerTestNode("stronger-but-disconnected", true, 200, 60, 4, 20_000),
	}
	decision, err := planAnchoredEvent(nodes, []string{"first", "stronger-but-disconnected"},
		[]string{"first", "stronger-but-disconnected"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(decision.Selected, []string{"first", "stronger-but-disconnected"}) || len(decision.Suppressed) != 0 {
		t.Fatalf("decision=%+v", decision)
	}
}

// TestPlanAnchoredEventLetsDirectUpgradeInheritSlot proves that a clear direct
// substitute can take an incumbent's position without reordering other roots.
func TestPlanAnchoredEventLetsDirectUpgradeInheritSlot(t *testing.T) {
	nodes := []plannerNode{
		plannerTestNode("incumbent", true, 100, 30, 2, 10_000),
		plannerTestNode("upgrade", true, 200, 60, 4, 12_000),
		plannerTestNode("other", true, 90, 30, 2, 10_000),
	}
	substitutes := func(selected, candidate string) bool {
		return selected == "upgrade" && candidate == "incumbent"
	}
	decision, err := planAnchoredEvent(nodes, []string{"incumbent", "other"},
		[]string{"incumbent", "upgrade", "other"}, nil, substitutes)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(decision.Selected, []string{"upgrade", "other"}) ||
		len(decision.Suppressed) != 1 || decision.Suppressed[0] != (plannerSuppression{"incumbent", "upgrade"}) {
		t.Fatalf("decision=%+v", decision)
	}
}

// TestPlanAnchoredEventKeepsIncumbentForAmbiguousChallengers refuses to choose
// between two candidates that each beat the anchor but not each other.
func TestPlanAnchoredEventKeepsIncumbentForAmbiguousChallengers(t *testing.T) {
	incumbent := plannerTestNode("incumbent", true, 100, 30, 2, 10_000)
	resolution := plannerTestNode("resolution", true, 200, 30, 2, 10_000)
	cadence := plannerTestNode("cadence", true, 100, 60, 2, 10_000)
	substitutes := func(selected, candidate string) bool {
		return candidate == "incumbent" && (selected == "resolution" || selected == "cadence")
	}
	decision, err := planAnchoredEvent([]plannerNode{incumbent, resolution, cadence}, []string{"incumbent"},
		[]string{"incumbent", "resolution", "cadence"}, nil, substitutes)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(decision.Selected, []string{"incumbent"}) ||
		decision.Outcomes[0].Outcome != "ambiguous_challengers" {
		t.Fatalf("decision=%+v", decision)
	}
}

// TestPlanAnchoredEventDoesNotReviveSuppressedBridge proves A can hide B and
// B can cover C without hidden B becoming the witness that hides C.
func TestPlanAnchoredEventDoesNotReviveSuppressedBridge(t *testing.T) {
	nodes := []plannerNode{
		plannerTestNode("a", true, 150, 60, 3, 12_000),
		plannerTestNode("b", true, 120, 50, 2.5, 11_000),
		plannerTestNode("c", true, 90, 30, 2, 10_000),
	}
	substitutes := func(selected, candidate string) bool {
		return selected == "a" && candidate == "b" || selected == "b" && candidate == "c"
	}
	decision, err := planAnchoredEvent(nodes, []string{"a", "b", "c"}, []string{"a", "b", "c"}, nil, substitutes)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(decision.Selected, []string{"a", "c"}) ||
		len(decision.Suppressed) != 1 || decision.Suppressed[0] != (plannerSuppression{"b", "a"}) {
		t.Fatalf("decision=%+v", decision)
	}
}

// TestPlanAnchoredEventDoesNotUseCoveredTerminalBridge applies the same
// selected-witness invariant when the bridge is a retained challenger rather
// than one of the current anchors.
func TestPlanAnchoredEventDoesNotUseCoveredTerminalBridge(t *testing.T) {
	nodes := []plannerNode{
		plannerTestNode("a", true, 150, 60, 3, 12_000),
		plannerTestNode("b", true, 120, 50, 2.5, 11_000),
		plannerTestNode("c", true, 90, 30, 2, 10_000),
	}
	substitutes := func(selected, candidate string) bool {
		return selected == "a" && candidate == "b" || selected == "b" && candidate == "c"
	}
	decision, err := planAnchoredEvent(nodes, []string{"a", "c"}, []string{"a", "b", "c"}, nil, substitutes)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(decision.Selected, []string{"a", "c"}) || len(decision.Suppressed) != 0 {
		t.Fatalf("decision=%+v", decision)
	}
}

// TestPlanAnchoredEventAllowsOneBridgeToCoverSeveralAnchors keeps a bridge
// only when the selected bridge is itself the direct witness for every anchor.
func TestPlanAnchoredEventAllowsOneBridgeToCoverSeveralAnchors(t *testing.T) {
	nodes := []plannerNode{
		plannerTestNode("left", true, 100, 30, 2, 10_000),
		plannerTestNode("right", true, 100, 30, 2, 10_000),
		plannerTestNode("bridge", true, 200, 60, 4, 14_000),
	}
	substitutes := func(selected, candidate string) bool {
		return selected == "bridge" && (candidate == "left" || candidate == "right")
	}
	decision, err := planAnchoredEvent(nodes, []string{"left", "right"},
		[]string{"left", "right", "bridge"}, nil, substitutes)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(decision.Selected, []string{"bridge"}) || len(decision.Suppressed) != 2 {
		t.Fatalf("decision=%+v", decision)
	}
}

// TestPlanAnchoredEventIsNodePermutationIndependent keeps map and SQL order
// out of the decision while preserving the explicit anchor order as policy.
func TestPlanAnchoredEventIsNodePermutationIndependent(t *testing.T) {
	nodes := []plannerNode{
		plannerTestNode("a", true, 150, 60, 3, 12_000),
		plannerTestNode("b", true, 120, 50, 2.5, 11_000),
		plannerTestNode("c", true, 90, 30, 2, 10_000),
	}
	substitutes := func(selected, candidate string) bool {
		return selected == "a" && candidate == "b" || selected == "b" && candidate == "c"
	}
	var want string
	for _, permutation := range plannerPermutations(nodes) {
		decision, err := planAnchoredEvent(permutation, []string{"a", "b", "c"}, []string{"a", "b", "c"}, nil, substitutes)
		if err != nil {
			t.Fatal(err)
		}
		got := fmt.Sprintf("%+v", decision)
		if want == "" {
			want = got
		} else if got != want {
			t.Fatalf("node permutation changed decision\nwant %s\n got %s", want, got)
		}
	}
}

// TestPlanAnchoredEventSeparatesChallengersFromRestoration prevents every
// retained superseded MD5 from becoming public merely because it can compete.
func TestPlanAnchoredEventSeparatesChallengersFromRestoration(t *testing.T) {
	nodes := []plannerNode{
		plannerTestNode("anchor", true, 100, 30, 2, 10_000),
		plannerTestNode("terminal", true, 90, 30, 2, 8_000),
	}
	without, err := planAnchoredEvent(nodes, []string{"anchor"}, []string{"anchor", "terminal"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	with, err := planAnchoredEvent(nodes, []string{"anchor"}, []string{"anchor", "terminal"},
		[]string{"terminal"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(without.Selected, []string{"anchor"}) ||
		!slices.Equal(with.Selected, []string{"anchor", "terminal"}) {
		t.Fatalf("without=%+v with=%+v", without, with)
	}
}

// TestPlannerProjectedVisibilityRunsAfterSelection proves FF-078 remains a
// downstream support filter and does not choose the anchored replacement.
func TestPlannerProjectedVisibilityRunsAfterSelection(t *testing.T) {
	verified := true
	anchor := asset{id: "anchor", eventID: "event", popularity: 3, verified: true, supersededBy: ""}
	hidden := asset{id: "hidden", eventID: "event", popularity: 1, verified: true, supersededBy: ""}
	terminal := asset{
		id: "terminal", eventID: "event", verified: true, supersededBy: "anchor",
		shareID: "s_terminal", shareState: "superseded", ownVerified: &verified, observedPopularity: 2,
	}
	byID := map[string]asset{"anchor": anchor, "hidden": hidden, "terminal": terminal}
	current, currentSupport, err := plannerProjectedVisibleOrder([]string{"anchor", "hidden"}, byID,
		[]asset{anchor, hidden, terminal})
	if err != nil {
		t.Fatal(err)
	}
	proposed, proposedSupport, err := plannerProjectedVisibleOrder([]string{"terminal", "hidden"}, byID,
		[]asset{anchor, hidden, terminal})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(current, []string{"anchor"}) || currentSupport["anchor"] != 3 ||
		!slices.Equal(proposed, []string{"terminal", "hidden"}) || proposedSupport["terminal"] != 2 {
		t.Fatalf("current=%v/%v proposed=%v/%v", current, currentSupport, proposed, proposedSupport)
	}
}

// TestPlannerProjectedSupportCreditsOneExactUpgradeFromDirectMatches pins the
// distinction between MD5 recurrence and public direct support. The stronger
// retained variant has one exact source, but three sources of the lower-quality
// clip directly match it and can make it publicly visible.
func TestPlannerProjectedSupportCreditsOneExactUpgradeFromDirectMatches(t *testing.T) {
	hashes := make([]uint64, 60)
	anchor := coverageSweepAsset("anchor", hashes)
	anchor.popularity, anchor.observedPopularity = 3, 3
	upgrade := coverageSweepAsset("upgrade", hashes)
	upgrade.supersededBy, upgrade.shareState = "anchor", "superseded"
	upgrade.popularity, upgrade.observedPopularity = 1, 1
	visible, support, err := plannerProjectedVisibleOrder([]string{"upgrade"},
		map[string]asset{"anchor": anchor, "upgrade": upgrade}, []asset{anchor, upgrade})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(visible, []string{"upgrade"}) || support["upgrade"] != 4 || upgrade.observedPopularity != 1 {
		t.Fatalf("visible=%v support=%v exact=%d, want upgrade/4/1", visible, support, upgrade.observedPopularity)
	}
}

// TestPlanPlannerEventSelectsQualityThenFillsContext proves that one clear
// primary suppresses only directly covered candidates and retains gaps.
func TestPlanPlannerEventSelectsQualityThenFillsContext(t *testing.T) {
	nodes := []plannerNode{
		plannerTestNode("primary", true, 140, 60, 3, 12_000),
		plannerTestNode("covered", true, 100, 30, 2, 10_000),
		plannerTestNode("context", true, 90, 30, 2, 15_000),
	}
	decision, err := planPlannerEvent(nodes, func(selected, candidate string) bool {
		return selected == "primary" && candidate == "covered"
	})
	if err != nil {
		t.Fatal(err)
	}
	if decision.PrimaryStatus != "clear" || decision.PrimaryID != "primary" ||
		!slices.Equal(decision.Selected, []string{"primary", "context"}) ||
		len(decision.Suppressed) != 1 || decision.Suppressed[0] != (plannerSuppression{"covered", "primary"}) {
		t.Fatalf("decision=%+v", decision)
	}
}

// TestPlanPlannerEventDoesNotLetPeersSuppressEachOther proves that candidates
// in one preference layer are evaluated against the previous selected set.
func TestPlanPlannerEventDoesNotLetPeersSuppressEachOther(t *testing.T) {
	nodes := []plannerNode{
		plannerTestNode("primary", true, 140, 60, 3, 12_000),
		plannerTestNode("peer-a", true, 100, 30, 2, 10_000),
		plannerTestNode("peer-b", true, 100, 30, 2, 10_000),
	}
	decision, err := planPlannerEvent(nodes, func(selected, candidate string) bool {
		return selected == "peer-a" && candidate == "peer-b"
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(decision.Selected, []string{"primary", "peer-a", "peer-b"}) || len(decision.Suppressed) != 0 {
		t.Fatalf("peer arrival order changed selection: %+v", decision)
	}
}

// TestPlanPlannerEventDoesNotUseSuppressedBridge proves the selected-witness
// invariant: a hidden B cannot transitively hide C merely because A hid B.
func TestPlanPlannerEventDoesNotUseSuppressedBridge(t *testing.T) {
	nodes := []plannerNode{
		plannerTestNode("a", true, 150, 60, 3, 12_000),
		plannerTestNode("b", true, 120, 50, 2.5, 11_000),
		plannerTestNode("c", true, 90, 30, 2, 10_000),
	}
	decision, err := planPlannerEvent(nodes, func(selected, candidate string) bool {
		return selected == "a" && candidate == "b" || selected == "b" && candidate == "c"
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(decision.Selected, []string{"a", "c"}) ||
		len(decision.Suppressed) != 1 || decision.Suppressed[0] != (plannerSuppression{"b", "a"}) {
		t.Fatalf("suppressed bridge changed selection: %+v", decision)
	}
}

// TestPlanPlannerEventUsesVerifiedPrimaryTier keeps attribution reliability
// ahead of technical preference without excluding later unverified context.
func TestPlanPlannerEventUsesVerifiedPrimaryTier(t *testing.T) {
	nodes := []plannerNode{
		plannerTestNode("unverified-strong", false, 200, 60, 4, 14_000),
		plannerTestNode("verified", true, 100, 30, 2, 10_000),
	}
	decision, err := planPlannerEvent(nodes, nil)
	if err != nil {
		t.Fatal(err)
	}
	if decision.PrimaryID != "verified" || !slices.Equal(decision.Selected, []string{"verified", "unverified-strong"}) {
		t.Fatalf("decision=%+v", decision)
	}
}

// TestPlanPlannerEventIsPermutationIndependent exhausts every arrival order
// for a graph containing suppression, uncovered context, and weaker quality.
func TestPlanPlannerEventIsPermutationIndependent(t *testing.T) {
	nodes := []plannerNode{
		plannerTestNode("a", true, 150, 60, 3, 12_000),
		plannerTestNode("b", true, 120, 50, 2.5, 11_000),
		plannerTestNode("c", true, 90, 30, 2, 10_000),
		plannerTestNode("d", false, 80, 24, 1.8, 9_000),
	}
	substitutes := func(selected, candidate string) bool {
		return selected == "a" && candidate == "b" || selected == "b" && candidate == "c"
	}
	var want string
	for _, permutation := range plannerPermutations(nodes) {
		decision, err := planPlannerEvent(permutation, substitutes)
		if err != nil {
			t.Fatal(err)
		}
		got := fmt.Sprintf("%+v", decision)
		if want == "" {
			want = got
		} else if got != want {
			t.Fatalf("permutation changed decision\nwant %s\n got %s", want, got)
		}
	}
}

// TestPlannerLayersExposeCycles verifies that contradictory pairwise evidence
// becomes an explicit SCC instead of an arbitrary winner.
func TestPlannerLayersExposeCycles(t *testing.T) {
	edges := map[string]map[string]bool{
		"a": {"b": true, "d": true},
		"b": {"c": true, "d": true},
		"c": {"a": true, "d": true},
		"d": {},
	}
	got := plannerLayersFromEdges([]string{"d", "c", "b", "a"}, edges)
	want := []plannerPreferenceLayer{{NodeIDs: []string{"a", "b", "c"}, Cyclic: true}, {NodeIDs: []string{"d"}}}
	if !slices.EqualFunc(got, want, func(left, right plannerPreferenceLayer) bool {
		return left.Cyclic == right.Cyclic && slices.Equal(left.NodeIDs, right.NodeIDs)
	}) {
		t.Fatalf("layers=%+v", got)
	}
}

// TestPlanPlannerEventPreservesAmbiguousPrimary refuses to manufacture an
// order when the strongest tier has incomparable technical tradeoffs.
func TestPlanPlannerEventPreservesAmbiguousPrimary(t *testing.T) {
	left := plannerTestNode("left", true, 200, 30, 2, 10_000)
	right := plannerTestNode("right", true, 100, 60, 3, 10_000)
	decision, err := planPlannerEvent([]plannerNode{right, left}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if decision.PrimaryStatus != "ambiguous" || decision.PrimaryID != "" ||
		!slices.Equal(decision.Selected, []string{"left", "right"}) {
		t.Fatalf("decision=%+v", decision)
	}
}

// TestPlanPlannerEventRejectsInvalidIdentity pins the planner's input boundary.
func TestPlanPlannerEventRejectsInvalidIdentity(t *testing.T) {
	if _, err := planPlannerEvent(nil, nil); err == nil {
		t.Fatal("accepted empty event")
	}
	node := plannerTestNode("duplicate", true, 100, 30, 2, 10_000)
	if _, err := planPlannerEvent([]plannerNode{node, node}, nil); err == nil {
		t.Fatal("accepted duplicate node")
	}
}

// TestPlannerFeaturesForAssetPreservesUnknownCadence ensures a missing frame
// rate cannot be silently converted into a low or zero-quality observation.
func TestPlannerFeaturesForAssetPreservesUnknownCadence(t *testing.T) {
	got, err := plannerFeaturesForAsset(asset{
		id: "asset", width: 1280, height: 720, bitrate: 2_000_000, durationMS: 10_000,
	}, pixelFeatureEvidence{}, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.EffectiveCadence != 0 || got.EffectiveCadenceBasis != cadenceUnmeasured ||
		got.ActivePictureMeasurement != "encoded_fallback" {
		t.Fatalf("features=%+v", got)
	}
}

// TestPlannerRetainsCandidateQualityRejectsOpposedPresentation keeps direct
// overlap from hiding a candidate with better positive presentation evidence.
func TestPlannerRetainsCandidateQualityRejectsOpposedPresentation(t *testing.T) {
	technical := plannerTestNode("technical", true, 100, 30, 2, 10_000).Technical
	selected := plannerNode{Technical: technical, Presentation: plannerPresentationFeatures{
		Measured: true, ThirdPartyWatermarks: 2,
	}}
	candidate := plannerNode{Technical: technical, Presentation: plannerPresentationFeatures{
		Measured: true, ThirdPartyWatermarks: 1,
	}}
	if plannerRetainsCandidateQuality(selected, candidate) {
		t.Fatal("selected clip with worse presentation suppressed candidate")
	}
}

// TestPlanEventPlannerReportRejectsUnknownPresentationIdentity prevents a
// benchmark typo from silently becoming an unmeasured corpus node.
func TestPlanEventPlannerReportRejectsUnknownPresentationIdentity(t *testing.T) {
	_, err := planEventPlannerReport(nil, nil, map[string]presentationFeatureEvidence{
		"unknown": {Status: "measured", Features: plannerPresentationFeatures{Measured: true}},
	})
	if err == nil {
		t.Fatal("accepted presentation evidence outside the corpus")
	}
}

// plannerTestNode creates one fully measured synthetic quality node.
func plannerTestNode(id string, verified bool, resolution, cadence, density float64, duration int) plannerNode {
	return plannerNode{ID: id, Verified: verified, Technical: plannerTechnicalFeatures{
		ResolutionPixels: resolution, EffectiveCadence: cadence, SpatialBitrateDensity: density, DurationMS: duration,
	}, Presentation: plannerPresentationFeatures{Measured: true}}
}

// plannerPermutations returns every deterministic ordering of a small test set.
func plannerPermutations(nodes []plannerNode) [][]plannerNode {
	working := append([]plannerNode(nil), nodes...)
	sort.Slice(working, func(i, j int) bool { return working[i].ID < working[j].ID })
	var result [][]plannerNode
	var visit func(int)
	visit = func(index int) {
		if index == len(working) {
			result = append(result, append([]plannerNode(nil), working...))
			return
		}
		for candidate := index; candidate < len(working); candidate++ {
			working[index], working[candidate] = working[candidate], working[index]
			visit(index + 1)
			working[index], working[candidate] = working[candidate], working[index]
		}
	}
	visit(0)
	return result
}
