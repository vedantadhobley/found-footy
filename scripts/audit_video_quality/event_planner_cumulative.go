// event_planner_cumulative.go — Read-only set-cover replay over direct video edges.
package main

import (
	"fmt"
	"math/bits"
	"slices"
	"sort"
)

const maxCumulativeChallengers = 8

type plannerCumulativeWitness struct {
	AssetID  string          `json:"asset_id"`
	Sections []frameInterval `json:"sections"`
}

type plannerCumulativeSuppression struct {
	AnchorID  string                     `json:"anchor_id"`
	Coverage  candidateCoverage          `json:"coverage"`
	Witnesses []plannerCumulativeWitness `json:"witnesses"`
}

type plannerCumulativeOutcome struct {
	AnchorID        string             `json:"anchor_id"`
	Outcome         string             `json:"outcome"`
	Added           []string           `json:"added,omitempty"`
	AlternativeSets int                `json:"alternative_sets,omitempty"`
	BestCoverage    *candidateCoverage `json:"best_available_coverage,omitempty"`
}

type plannerCumulativeDecision struct {
	AnchorOrder   []string                       `json:"anchor_order"`
	Selected      []string                       `json:"selected"`
	Visible       []string                       `json:"visible"`
	DirectSupport map[string]int                 `json:"projected_direct_support"`
	Outcomes      []plannerCumulativeOutcome     `json:"outcomes"`
	Suppressed    []plannerCumulativeSuppression `json:"suppressed,omitempty"`
}

// planCumulativeAnchoredEvent searches only bounded, direct, same-category
// witness sets. It is an audit projection, never a production selection plan.
func planCumulativeAnchoredEvent(event eventPlannerReportEvent, all []asset) (plannerCumulativeDecision, error) {
	decision := plannerCumulativeDecision{AnchorOrder: slices.Clone(event.CurrentSelectedOrder)}
	byAsset := make(map[string]asset, len(all))
	for _, item := range all {
		byAsset[item.id] = item
	}
	byNode := make(map[string]eventPlannerNode, len(event.Nodes))
	for _, node := range event.Nodes {
		byNode[node.AssetID] = node
	}
	anchorSet := make(map[string]bool, len(event.CurrentSelectedOrder))
	for _, id := range event.CurrentSelectedOrder {
		if byNode[id].AssetID == "" || byAsset[id].id == "" {
			return decision, fmt.Errorf("missing anchor %s", id)
		}
		anchorSet[id] = true
	}
	// One slot per original anchor preserves the current family order. A later
	// anchor already chosen by an earlier slot still owns a fallback slot.
	slots := make(map[string][]string, len(anchorSet))
	var selected []string
	for _, anchorID := range event.CurrentSelectedOrder {
		anchor := byAsset[anchorID]
		outcome := plannerCumulativeOutcome{AnchorID: anchorID}
		if slices.Contains(selected, anchorID) {
			slots[anchorID] = []string{anchorID}
			outcome.Outcome = "already_selected"
			decision.Outcomes = append(decision.Outcomes, outcome)
			continue
		}
		if !byNode[anchorID].PixelEvidence {
			slots[anchorID] = []string{anchorID}
			selected = append(selected, anchorID)
			outcome.Outcome = "kept_missing_pixel_evidence"
			decision.Outcomes = append(decision.Outcomes, outcome)
			continue
		}

		contributors := make(map[string]coverageContributor)
		for _, node := range event.Nodes {
			witnessID := node.AssetID
			witness := byAsset[witnessID]
			if witnessID == anchorID || !node.PixelEvidence || node.Verified != byNode[anchorID].Verified ||
				witness.id == "" || witness.objectReclaimedAt != "" || witness.shareID == "" ||
				(witness.shareState != "active" && witness.shareState != "superseded") ||
				(node.TerminalCandidate && witness.observedPopularity < 1) ||
				!plannerRetainsCandidateQuality(plannerNodeFromReport(node), plannerNodeFromReport(byNode[anchorID])) ||
				!popularityDirectMatch(anchor, witness) {
				continue
			}
			if contributor := cumulativeContributor(anchor, witness); len(contributor.Sections) > 0 {
				contributors[witnessID] = contributor
			}
		}
		existing := cumulativeContributors(selected, contributors)
		profile := coverageFromContributors(anchor, existing)
		if cumulativeCovers(profile, existing, anchorID, byNode) {
			outcome.Outcome = "covered_by_selected_set"
			decision.Outcomes = append(decision.Outcomes, outcome)
			continue
		}

		var challengers []string
		for _, node := range event.Nodes {
			id := node.AssetID
			if id == anchorID || slices.Contains(selected, id) || len(contributors[id].Sections) == 0 {
				continue
			}
			// A clip already wholly covered by selected survivors cannot act
			// as a hidden bridge for another anchor.
			if coverageWithinTolerance(measureCandidateCoverage(byAsset[id], cumulativeAssets(selected, byAsset)), coverageTolerances[0]) {
				continue
			}
			challengers = append(challengers, id)
		}
		sort.Strings(challengers)
		if len(challengers) > maxCumulativeChallengers {
			outcome.Outcome = "kept_bounded_challengers"
		} else {
			sets := cumulativeMinimalSets(anchor, anchorID, existing, challengers, contributors, byNode)
			outcome.AlternativeSets = len(sets)
			chosen := cumulativeUniqueSet(sets, byNode, byAsset)
			switch {
			case len(chosen) > 0:
				slots[anchorID] = chosen
				selected = append(selected, chosen...)
				outcome.Added = slices.Clone(chosen)
				outcome.Outcome = "replaced_by_set"
				decision.Outcomes = append(decision.Outcomes, outcome)
				continue
			case len(sets) > 1:
				outcome.Outcome = "kept_ambiguous_sets"
			default:
				outcome.Outcome = "kept_uncovered"
			}
		}
		// The union of every admissible challenger is diagnostic evidence,
		// not authority to choose between ambiguous minimum sets.
		available := append(slices.Clone(existing), cumulativeContributors(challengers, contributors)...)
		best := coverageFromContributors(anchor, available)
		outcome.BestCoverage = &best
		slots[anchorID] = []string{anchorID}
		selected = append(selected, anchorID)
		decision.Outcomes = append(decision.Outcomes, outcome)
	}

	// FF-078 can hide a proposed witness. Remove hidden terminal candidates
	// and restore every anchor no longer directly covered by visible survivors.
	for iteration := 0; iteration <= len(event.CurrentSelectedOrder)+len(event.Nodes); iteration++ {
		selected = cumulativeFlattenSlots(event.CurrentSelectedOrder, slots)
		visible, _, err := plannerProjectedVisibleOrder(selected, byAsset, all)
		if err != nil {
			return decision, err
		}
		visibleSet := make(map[string]bool, len(visible))
		for _, id := range visible {
			visibleSet[id] = true
		}
		changed := false
		for _, anchorID := range event.CurrentSelectedOrder {
			kept := slots[anchorID][:0]
			for _, id := range slots[anchorID] {
				if anchorSet[id] || visibleSet[id] {
					kept = append(kept, id)
				} else {
					changed = true
				}
			}
			slots[anchorID] = kept
		}
		selected = cumulativeFlattenSlots(event.CurrentSelectedOrder, slots)
		for index, anchorID := range event.CurrentSelectedOrder {
			if slices.Contains(selected, anchorID) {
				continue
			}
			profile, contributors := cumulativeVisibleCoverage(anchorID, visible, byAsset, byNode)
			if cumulativeCovers(profile, contributors, anchorID, byNode) {
				continue
			}
			slots[anchorID] = []string{anchorID}
			decision.Outcomes[index].Outcome = "restored_after_visibility"
			decision.Outcomes[index].Added = nil
			changed = true
			// Recompute FF-078 before considering another anchor: restoring
			// this one may itself become a visible direct witness.
			break
		}
		if !changed {
			break
		}
		if iteration == len(event.CurrentSelectedOrder)+len(event.Nodes) {
			return decision, fmt.Errorf("cumulative visibility repair did not converge")
		}
	}
	decision.Selected = cumulativeFlattenSlots(event.CurrentSelectedOrder, slots)
	var err error
	decision.Visible, decision.DirectSupport, err = plannerProjectedVisibleOrder(decision.Selected, byAsset, all)
	if err != nil {
		return decision, err
	}
	for _, anchorID := range event.CurrentSelectedOrder {
		if slices.Contains(decision.Selected, anchorID) {
			continue
		}
		profile, contributors := cumulativeVisibleCoverage(anchorID, decision.Visible, byAsset, byNode)
		if !cumulativeCovers(profile, contributors, anchorID, byNode) {
			return decision, fmt.Errorf("suppressed anchor %s lacks a visible direct cover", anchorID)
		}
		suppression := plannerCumulativeSuppression{AnchorID: anchorID, Coverage: profile}
		for _, contributor := range contributors {
			suppression.Witnesses = append(suppression.Witnesses, plannerCumulativeWitness{
				AssetID: contributor.AssetID, Sections: slices.Clone(contributor.Sections),
			})
		}
		decision.Suppressed = append(decision.Suppressed, suppression)
	}
	return decision, nil
}

// cumulativeContributor keeps only qualified direct overlap sections on the
// anchor's timeline. A transitive graph path cannot manufacture sections.
func cumulativeContributor(anchor, witness asset) coverageContributor {
	contributor := coverageContributor{AssetID: witness.id}
	for _, route := range exhaustiveDirectOverlap(anchor, witness) {
		contributor.QualifiedOffsets++
		for _, section := range route.Sections {
			contributor.Sections = append(contributor.Sections, section.Left)
		}
	}
	contributor.Sections = mergeFrameIntervals(contributor.Sections, len(anchor.frameHashes))
	return contributor
}

func cumulativeContributors(ids []string, byID map[string]coverageContributor) []coverageContributor {
	result := make([]coverageContributor, 0, len(ids))
	for _, id := range ids {
		if contributor, ok := byID[id]; ok {
			result = append(result, contributor)
		}
	}
	return result
}

func cumulativeAssets(ids []string, byID map[string]asset) []asset {
	result := make([]asset, 0, len(ids))
	for _, id := range ids {
		result = append(result, byID[id])
	}
	return result
}

func cumulativeCovers(profile candidateCoverage, contributors []coverageContributor, anchorID string,
	byNode map[string]eventPlannerNode) bool {
	if !coverageWithinTolerance(profile, coverageTolerances[0]) {
		return false
	}
	anchor := plannerNodeFromReport(byNode[anchorID])
	if len(profile.DirectSelectedAssets) == 1 {
		return plannerNodeRelation(plannerNodeFromReport(byNode[profile.DirectSelectedAssets[0]]), anchor) == plannerLeft
	}
	for _, contributor := range contributors {
		if plannerTechnicalRelation(byNode[contributor.AssetID].Technical, anchor.Technical) == plannerLeft {
			return true
		}
	}
	return false
}

func cumulativeMinimalSets(anchor asset, anchorID string, existing []coverageContributor,
	challengers []string, contributors map[string]coverageContributor, byNode map[string]eventPlannerNode) [][]string {
	var result [][]string
	minimum := len(challengers) + 1
	for mask := 1; mask < 1<<len(challengers); mask++ {
		count := bits.OnesCount(uint(mask))
		if count > minimum {
			continue
		}
		set := make([]string, 0, count)
		witnesses := slices.Clone(existing)
		for index, id := range challengers {
			if mask&(1<<index) != 0 {
				set = append(set, id)
				witnesses = append(witnesses, contributors[id])
			}
		}
		if !cumulativeCovers(coverageFromContributors(anchor, witnesses), witnesses, anchorID, byNode) {
			continue
		}
		if count < minimum {
			minimum = count
			result = nil
		}
		result = append(result, set)
	}
	return result
}

// cumulativeUniqueSet keeps competing minimum covers unresolved. The existing
// direct single-winner relation can settle only one-clip alternatives.
func cumulativeUniqueSet(sets [][]string, nodes map[string]eventPlannerNode, assets map[string]asset) []string {
	if len(sets) == 1 {
		return sets[0]
	}
	if len(sets) == 0 || len(sets[0]) != 1 {
		return nil
	}
	contenders := make([]string, 0, len(sets))
	byNode := make(map[string]plannerNode, len(sets))
	for _, set := range sets {
		contenders = append(contenders, set[0])
		byNode[set[0]] = plannerNodeFromReport(nodes[set[0]])
	}
	winner := plannerUniqueDirectWinner(contenders, byNode, func(left, right string) bool {
		return popularityDirectMatch(assets[left], assets[right]) &&
			coveragePairDirectionFor(assets[right], assets[left]).CoveredAt[coverageTolerances[0].Name] &&
			plannerRetainsCandidateQuality(byNode[left], byNode[right])
	})
	if winner == "" {
		return nil
	}
	return []string{winner}
}

func cumulativeFlattenSlots(anchorOrder []string, slots map[string][]string) []string {
	selected := make([]string, 0, len(anchorOrder))
	seen := make(map[string]bool)
	for _, anchorID := range anchorOrder {
		for _, id := range slots[anchorID] {
			if !seen[id] {
				selected = append(selected, id)
				seen[id] = true
			}
		}
	}
	return selected
}

func cumulativeVisibleCoverage(anchorID string, visible []string, byAsset map[string]asset,
	byNode map[string]eventPlannerNode) (candidateCoverage, []coverageContributor) {
	anchor := byAsset[anchorID]
	var contributors []coverageContributor
	for _, id := range visible {
		witness := byAsset[id]
		if id == anchorID || !byNode[id].PixelEvidence || !byNode[anchorID].PixelEvidence ||
			witness.id == "" || witness.objectReclaimedAt != "" || witness.shareID == "" ||
			(witness.shareState != "active" && witness.shareState != "superseded") ||
			byNode[id].Verified != byNode[anchorID].Verified ||
			!plannerRetainsCandidateQuality(plannerNodeFromReport(byNode[id]), plannerNodeFromReport(byNode[anchorID])) ||
			!popularityDirectMatch(anchor, witness) {
			continue
		}
		if contributor := cumulativeContributor(anchor, witness); len(contributor.Sections) > 0 {
			contributors = append(contributors, contributor)
		}
	}
	return coverageFromContributors(anchor, contributors), contributors
}

func plannerNodeFromReport(node eventPlannerNode) plannerNode {
	return plannerNode{ID: node.AssetID, Verified: node.Verified, Technical: node.Technical, Presentation: node.Presentation}
}
