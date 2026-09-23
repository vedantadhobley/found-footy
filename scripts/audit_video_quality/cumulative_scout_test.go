// cumulative_scout_test.go — Hash-only natural-case scouting invariants.
package main

import (
	"reflect"
	"slices"
	"testing"
)

// TestCumulativeScoutFindsDirectUnion ensures the scout reports only direct
// witnesses and identifies the minimum set without quality inference.
func TestCumulativeScoutFindsDirectUnion(t *testing.T) {
	_, assets := cumulativeTestEvent()
	report := scoutCumulativeCases(assets)
	if report.Summary.FullUnionCases != 1 || len(report.Cases) != 1 ||
		report.Cases[0].Status != "full_union_unmeasured" ||
		!slices.Equal(report.Cases[0].MinimalCover, []string{"first", "second"}) ||
		report.Cases[0].BestUnion.UncoveredSamples != 0 ||
		report.Cases[0].AlternativeSets != 1 {
		t.Fatalf("report = %+v", report)
	}
}

// TestCumulativeScoutReportsNearUnion distinguishes a partial coverage gap
// from a complete replacement opportunity.
func TestCumulativeScoutReportsNearUnion(t *testing.T) {
	_, assets := cumulativeTestEvent()
	assets[2].frameHashes = slices.Clone(assets[0].frameHashes[40:])
	report := scoutCumulativeCases(assets)
	if report.Summary.FullUnionCases != 0 || report.Summary.NearMissCases != 1 ||
		len(report.Cases) != 1 || report.Cases[0].Status != "near_union_unmeasured" ||
		report.Cases[0].BestUnion.UncoveredSamples != 5 {
		t.Fatalf("report = %+v", report)
	}
}

// TestCumulativeScoutSkipsSingleCover keeps this report focused on evidence
// that could change the single-clip planner.
func TestCumulativeScoutSkipsSingleCover(t *testing.T) {
	_, assets := cumulativeTestEvent()
	assets[1].frameHashes = slices.Clone(assets[0].frameHashes)
	report := scoutCumulativeCases(assets)
	if report.Summary.AnchorsWithTwoPartials != 0 || len(report.Cases) != 0 {
		t.Fatalf("report = %+v", report)
	}
}

// TestCumulativeScoutBoundsHighDegree preserves a visible sign that the
// exhaustive minimum-set search was intentionally not run.
func TestCumulativeScoutBoundsHighDegree(t *testing.T) {
	_, assets := cumulativeTestEvent()
	for index := 0; index < maxCumulativeChallengers; index++ {
		copy := assets[1]
		copy.id = string(rune('d' + index))
		copy.shareID = "s_" + copy.id
		assets = append(assets, copy)
	}
	report := scoutCumulativeCases(assets)
	if report.Summary.BoundedCases != 1 || len(report.Cases) != 1 ||
		report.Cases[0].Status != "bounded_unmeasured" ||
		len(report.Cases[0].MinimalCover) != 0 {
		t.Fatalf("report = %+v", report)
	}
}

// TestCumulativeScoutDeterministicAcrossInputOrder makes the report stable
// when the underlying export order changes.
func TestCumulativeScoutDeterministicAcrossInputOrder(t *testing.T) {
	_, assets := cumulativeTestEvent()
	baseline := scoutCumulativeCases(assets)
	slices.Reverse(assets)
	if changed := scoutCumulativeCases(assets); !reflect.DeepEqual(baseline, changed) {
		t.Fatalf("reports changed: baseline=%+v changed=%+v", baseline, changed)
	}
}
