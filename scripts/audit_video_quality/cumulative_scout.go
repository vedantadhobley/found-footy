// cumulative_scout.go — Hash-only discovery of natural multi-clip coverage cases.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math/bits"
	"slices"
	"sort"
)

const (
	cumulativeScoutNearLimit       = 25
	cumulativeScoutNearMaxSamples  = 10
	cumulativeScoutNearMaxFraction = 0.05
)

type cumulativeScoutNode struct {
	AssetID           string  `json:"asset_id"`
	MD5               string  `json:"md5"`
	ShareID           string  `json:"share_id"`
	ExactObservations int     `json:"exact_observations"`
	Width             int     `json:"encoded_width"`
	Height            int     `json:"encoded_height"`
	ReportedFPS       float64 `json:"reported_fps"`
	BitrateBPS        int     `json:"bitrate_bps"`
	DurationMS        int     `json:"duration_ms"`
	CoveredSamples    int     `json:"direct_covered_anchor_samples,omitempty"`
}

type cumulativeScoutCase struct {
	EventID         string                `json:"event_id"`
	FixtureID       int64                 `json:"fixture_id"`
	EventLabel      string                `json:"event_label"`
	Anchor          cumulativeScoutNode   `json:"anchor"`
	Witnesses       []cumulativeScoutNode `json:"partial_direct_witnesses"`
	MinimalCover    []string              `json:"minimal_full_cover,omitempty"`
	AlternativeSets int                   `json:"alternative_minimum_sets,omitempty"`
	BestUnion       candidateCoverage     `json:"all_witness_union"`
	Status          string                `json:"status"`
}

type cumulativeScoutSummary struct {
	Events                 int `json:"events"`
	Anchors                int `json:"anchors"`
	AnchorsWithTwoPartials int `json:"anchors_with_two_partial_direct_witnesses"`
	FullUnionCases         int `json:"full_union_cases"`
	BoundedCases           int `json:"bounded_cases"`
	NearMissCases          int `json:"near_miss_cases"`
}

type cumulativeScoutReport struct {
	Experiment string                 `json:"experiment"`
	Scope      string                 `json:"scope"`
	Summary    cumulativeScoutSummary `json:"summary"`
	Cases      []cumulativeScoutCase  `json:"cases"`
}

// writeCumulativeScoutJSON emits only retained hash/metadata observations.
// It does not fetch media, infer pixel quality, or query production.
func writeCumulativeScoutJSON(w io.Writer, assets []asset) error {
	report := scoutCumulativeCases(assets)
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(report)
}

// scoutCumulativeCases finds anchors for which no single eligible direct
// neighbor covers the full span, but several partial neighbors might.
func scoutCumulativeCases(assets []asset) cumulativeScoutReport {
	report := cumulativeScoutReport{
		Experiment: "cumulative-direct-coverage-scout-v1",
		Scope:      "accepted_retained_shares; same_event_category_and_hash_version; direct_production_match_routes; no_pixel_quality_or_FF-078_decision; read_only",
	}
	byEvent := make(map[string][]asset)
	for _, item := range assets {
		if item.id != "" && item.eventID != "" && !item.eventRemoved {
			byEvent[item.eventID] = append(byEvent[item.eventID], item)
		}
	}
	ids := make([]string, 0, len(byEvent))
	for id := range byEvent {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, eventID := range ids {
		anchors := plannerCurrentAnchors(byEvent[eventID])
		if len(anchors) == 0 {
			continue
		}
		report.Summary.Events++
		candidates := plannerRecoverableCandidates(byEvent[eventID], anchors)
		for _, anchor := range anchors {
			report.Summary.Anchors++
			var partial []coverageContributor
			byWitness := make(map[string]asset)
			singleFull := false
			for _, candidate := range candidates {
				if candidate.id == anchor.id || candidate.verified != anchor.verified ||
					!popularityDirectMatch(anchor, candidate) {
					continue
				}
				contributor := cumulativeContributor(anchor, candidate)
				if len(contributor.Sections) == 0 {
					continue
				}
				if coverageWithinTolerance(coverageFromContributors(anchor, []coverageContributor{contributor}), coverageTolerances[0]) {
					singleFull = true
					break
				}
				partial = append(partial, contributor)
				byWitness[candidate.id] = candidate
			}
			if singleFull || len(partial) < 2 {
				continue
			}
			report.Summary.AnchorsWithTwoPartials++
			sort.Slice(partial, func(i, j int) bool { return partial[i].AssetID < partial[j].AssetID })
			caseItem := cumulativeScoutCase{
				EventID: anchor.eventID, FixtureID: anchor.fixtureID,
				EventLabel: fmt.Sprintf("fixture=%d %s-%s player=%q minute=%s event=%s",
					anchor.fixtureID, anchor.homeTeam, anchor.awayTeam, anchor.playerName, eventMinute(anchor), anchor.eventID),
				Anchor:    cumulativeScoutNodeFor(anchor, 0),
				BestUnion: coverageFromContributors(anchor, partial),
			}
			for _, contributor := range partial {
				profile := coverageFromContributors(anchor, []coverageContributor{contributor})
				caseItem.Witnesses = append(caseItem.Witnesses,
					cumulativeScoutNodeFor(byWitness[contributor.AssetID], profile.CoveredSamples))
			}
			switch {
			case len(partial) > maxCumulativeChallengers:
				caseItem.Status = "bounded_unmeasured"
				report.Summary.BoundedCases++
			default:
				caseItem.MinimalCover, caseItem.AlternativeSets = cumulativeScoutMinimalCover(anchor, partial)
				if len(caseItem.MinimalCover) > 0 {
					caseItem.Status = "full_union_unmeasured"
					report.Summary.FullUnionCases++
				} else if caseItem.BestUnion.UncoveredSamples <= cumulativeScoutNearMaxSamples ||
					caseItem.BestUnion.UncoveredFraction <= cumulativeScoutNearMaxFraction {
					caseItem.Status = "near_union_unmeasured"
					report.Summary.NearMissCases++
				} else {
					continue
				}
			}
			report.Cases = append(report.Cases, caseItem)
		}
	}
	sort.Slice(report.Cases, func(i, j int) bool {
		left, right := report.Cases[i], report.Cases[j]
		if left.Status != right.Status {
			if left.Status == "full_union_unmeasured" || right.Status == "full_union_unmeasured" {
				return left.Status == "full_union_unmeasured"
			}
			if left.Status == "near_union_unmeasured" || right.Status == "near_union_unmeasured" {
				return left.Status == "near_union_unmeasured"
			}
		}
		if left.BestUnion.UncoveredFraction != right.BestUnion.UncoveredFraction {
			return left.BestUnion.UncoveredFraction < right.BestUnion.UncoveredFraction
		}
		if left.EventID != right.EventID {
			return left.EventID < right.EventID
		}
		return left.Anchor.AssetID < right.Anchor.AssetID
	})
	keptNear := 0
	filtered := report.Cases[:0]
	for _, item := range report.Cases {
		if item.Status == "near_union_unmeasured" {
			if keptNear >= cumulativeScoutNearLimit {
				continue
			}
			keptNear++
		}
		filtered = append(filtered, item)
	}
	report.Cases = filtered
	return report
}

func cumulativeScoutNodeFor(item asset, covered int) cumulativeScoutNode {
	return cumulativeScoutNode{
		AssetID: item.id, MD5: item.md5, ShareID: item.shareID,
		ExactObservations: item.observedPopularity,
		Width:             item.width, Height: item.height, ReportedFPS: item.frameRate,
		BitrateBPS: item.bitrate, DurationMS: item.durationMS, CoveredSamples: covered,
	}
}

// cumulativeScoutMinimalCover is deliberately quality-blind. The measured
// planner must still decide whether any surfaced hash-only set is suitable.
func cumulativeScoutMinimalCover(anchor asset, contributors []coverageContributor) ([]string, int) {
	if len(contributors) > maxCumulativeChallengers {
		return nil, 0
	}
	minimum, alternatives := len(contributors)+1, 0
	var winner []string
	for mask := 1; mask < 1<<len(contributors); mask++ {
		count := bits.OnesCount(uint(mask))
		if count < 2 || count > minimum {
			continue
		}
		var subset []coverageContributor
		var ids []string
		for index, contributor := range contributors {
			if mask&(1<<index) != 0 {
				subset = append(subset, contributor)
				ids = append(ids, contributor.AssetID)
			}
		}
		if !coverageWithinTolerance(coverageFromContributors(anchor, subset), coverageTolerances[0]) {
			continue
		}
		if count < minimum {
			minimum, alternatives, winner = count, 0, nil
		}
		alternatives++
		if winner == nil {
			winner = slices.Clone(ids)
		}
	}
	return winner, alternatives
}
