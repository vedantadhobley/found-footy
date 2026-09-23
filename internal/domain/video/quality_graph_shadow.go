// quality_graph_shadow.go — Additive, quality-first event graph proposal without public writes.
package video

import (
	"fmt"
	"slices"
	"sort"

	"github.com/google/uuid"
)

// QualitySampleSpan is a half-open section of one clip's stored dHash samples.
type QualitySampleSpan struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// QualityGraphWitness is one direct edge on the anchor's own sampled timeline.
type QualityGraphWitness struct {
	AssetID  uuid.UUID           `json:"asset_id"`
	Sections []QualitySampleSpan `json:"sections"`
}

// QualityGraphAnchor explains coverage without equating it to a removal vote.
// The current clip remains in Order even when other clips cover every sample.
type QualityGraphAnchor struct {
	AssetID          uuid.UUID             `json:"asset_id"`
	TotalSamples     int                   `json:"total_samples"`
	CoveredSamples   int                   `json:"covered_samples"`
	UncoveredSamples int                   `json:"uncovered_samples"`
	Uncovered        []QualitySampleSpan   `json:"uncovered"`
	FullyCovered     bool                  `json:"fully_covered"`
	Witnesses        []QualityGraphWitness `json:"direct_quality_retaining_witnesses"`
}

// QualityGraphPromotion is a retained exact variant proposed ahead of a
// related current anchor. Its Garage object must be checked before any future
// public selection; absence of a reclamation marker is not such a check.
type QualityGraphPromotion struct {
	AssetID            uuid.UUID `json:"asset_id"`
	DirectAnchorID     uuid.UUID `json:"direct_anchor_id"`
	ObjectAvailability string    `json:"object_availability"`
	QualityEvidence    string    `json:"quality_evidence"`
}

// QualityGraphShadowPlan is a hypothesis, not a replacement instruction.
// It orders related better presentations first while retaining current clips
// as continuity fallbacks; redundancy is a separate, later product decision.
type QualityGraphShadowPlan struct {
	Order                  []uuid.UUID             `json:"quality_first_order"`
	PredictedVisibleOrder  []uuid.UUID             `json:"predicted_visible_order,omitempty"`
	SupportComplete        bool                    `json:"source_support_complete"`
	ProjectedDirectSupport map[string]int          `json:"projected_direct_support,omitempty"`
	Promotions             []QualityGraphPromotion `json:"promotions,omitempty"`
	Anchors                []QualityGraphAnchor    `json:"anchors"`
	SkippedReason          string                  `json:"skipped_reason,omitempty"`
}

// A single event can collect an unbounded number of exact variants. The
// additive shadow is diagnostic, so it fails open instead of multiplying
// pairwise hash alignments and receipt size without a reviewed limit.
const (
	qualityGraphMaxNodes        = 64
	qualityGraphMaxTotalSamples = 3000
)

// planQualityGraphShadow makes a conservative additive proposal from one
// event snapshot. A terminal node needs a direct edge and a strict technical
// advantage over an existing anchor; independent families keep their order.
func planQualityGraphShadow(snapshot SelectionSnapshot, anchors []qualityShadowNode,
	nodes map[uuid.UUID]qualityShadowNode, policy SelectionPolicy) (QualityGraphShadowPlan, error) {
	plan := QualityGraphShadowPlan{Order: []uuid.UUID{}, Anchors: []QualityGraphAnchor{}}
	if len(anchors) == 0 {
		return plan, nil
	}
	totalSamples := 0
	for _, node := range nodes {
		totalSamples += len(node.node.Asset.FrameHashes)
	}
	if len(nodes) > qualityGraphMaxNodes || totalSamples > qualityGraphMaxTotalSamples {
		if len(nodes) > qualityGraphMaxNodes {
			plan.SkippedReason = "node_limit"
		} else {
			plan.SkippedReason = "sample_limit"
		}
		for _, anchor := range anchors {
			plan.Order = append(plan.Order, anchor.node.Asset.ID)
			plan.Anchors = append(plan.Anchors, QualityGraphAnchor{AssetID: anchor.node.Asset.ID,
				TotalSamples:     len(anchor.node.Asset.FrameHashes),
				UncoveredSamples: len(anchor.node.Asset.FrameHashes),
				Uncovered:        []QualitySampleSpan{{Start: 0, End: len(anchor.node.Asset.FrameHashes)}},
			})
		}
		return plan, nil
	}
	assigned := make(map[uuid.UUID]bool)
	for _, anchor := range anchors {
		var promotions []uuid.UUID
		for id, candidate := range nodes {
			asset, share := candidate.node.Asset, candidate.node.Share
			if assigned[id] || !candidate.hasPixels || candidate.exactVotes < 1 ||
				asset.SupersededBy == nil || asset.ObjectReclaimedAt != nil ||
				share == nil || share.State != ShareStateSuperseded {
				continue
			}
			if !anchor.hasPixels || candidate.verified != anchor.verified ||
				!CompatibleFrameHashVersions(asset.FrameHashVersion, anchor.node.Asset.FrameHashVersion) ||
				!qualityTechnicalDominates(candidate.features, anchor.features) ||
				len(qualityDirectSections(anchor.node.Asset.FrameHashes, asset.FrameHashes, policy)) == 0 {
				continue
			}
			promotions = append(promotions, id)
			plan.Promotions = append(plan.Promotions, QualityGraphPromotion{
				AssetID: id, DirectAnchorID: anchor.node.Asset.ID,
				ObjectAvailability: "not_checked", QualityEvidence: "measured_technical_dominance",
			})
			assigned[id] = true
		}
		sort.Slice(promotions, func(i, j int) bool {
			left, right := nodes[promotions[i]].node.Asset, nodes[promotions[j]].node.Asset
			if !left.FirstSeenAt.Equal(right.FirstSeenAt) {
				return left.FirstSeenAt.Before(right.FirstSeenAt)
			}
			return promotions[i].String() < promotions[j].String()
		})
		plan.Order = append(plan.Order, qualityGraphLayers(promotions, nodes)...)
		plan.Order = append(plan.Order, anchor.node.Asset.ID)
	}
	sort.Slice(plan.Promotions, func(i, j int) bool {
		return plan.Promotions[i].AssetID.String() < plan.Promotions[j].AssetID.String()
	})
	for _, anchor := range anchors {
		item := QualityGraphAnchor{AssetID: anchor.node.Asset.ID,
			TotalSamples: len(anchor.node.Asset.FrameHashes), Witnesses: []QualityGraphWitness{}}
		var intervals []qualityInterval
		for _, id := range plan.Order {
			if id == item.AssetID {
				continue
			}
			witness := nodes[id]
			if !anchor.hasPixels || !witness.hasPixels || witness.verified != anchor.verified ||
				!CompatibleFrameHashVersions(anchor.node.Asset.FrameHashVersion, witness.node.Asset.FrameHashVersion) ||
				!qualityTechnicalRetains(witness.features, anchor.features) {
				continue
			}
			sections := qualityDirectSections(anchor.node.Asset.FrameHashes, witness.node.Asset.FrameHashes, policy)
			if len(sections) == 0 {
				continue
			}
			item.Witnesses = append(item.Witnesses, QualityGraphWitness{AssetID: id, Sections: qualityExportSections(sections)})
			intervals = append(intervals, sections...)
		}
		merged := mergeQualityIntervals(intervals, item.TotalSamples)
		cursor := 0
		for _, section := range merged {
			if section.start > cursor {
				item.Uncovered = append(item.Uncovered, QualitySampleSpan{Start: cursor, End: section.start})
			}
			item.CoveredSamples += section.end - section.start
			cursor = section.end
		}
		if cursor < item.TotalSamples {
			item.Uncovered = append(item.Uncovered, QualitySampleSpan{Start: cursor, End: item.TotalSamples})
		}
		item.UncoveredSamples = item.TotalSamples - item.CoveredSamples
		item.FullyCovered = item.TotalSamples > 0 && item.UncoveredSamples == 0 && len(item.Witnesses) > 0
		plan.Anchors = append(plan.Anchors, item)
	}
	plan.PredictedVisibleOrder, plan.ProjectedDirectSupport, plan.SupportComplete =
		qualityProjectedVisibility(snapshot, plan.Order, nodes, policy)
	return plan, nil
}

func qualityDirectMatch(left, right qualityShadowNode, policy SelectionPolicy) bool {
	a, b := left.node.Asset, right.node.Asset
	if left.verified != right.verified || !CompatibleFrameHashVersions(a.FrameHashVersion, b.FrameHashVersion) {
		return false
	}
	return Match(a.FrameHashes, b.FrameHashes, policy.MaxHamming, policy.MinRun, policy.MaxGaps) ||
		policy.LongMinRun > 0 && Match(a.FrameHashes, b.FrameHashes, policy.LongMaxHamming, policy.LongMinRun, policy.LongMaxGaps)
}

// qualityGraphLayers orders only strict dominance. Incomparable peers retain
// their input order: current-anchor order first, then first observation.
func qualityGraphLayers(ids []uuid.UUID, nodes map[uuid.UUID]qualityShadowNode) []uuid.UUID {
	remaining := slices.Clone(ids)
	ordered := make([]uuid.UUID, 0, len(ids))
	position := make(map[uuid.UUID]int, len(ids))
	for index, id := range ids {
		position[id] = index
	}
	for len(remaining) > 0 {
		var layer []uuid.UUID
		for _, candidate := range remaining {
			dominated := false
			for _, other := range remaining {
				if other != candidate && nodes[other].hasPixels && nodes[candidate].hasPixels &&
					qualityTechnicalDominates(nodes[other].features, nodes[candidate].features) &&
					!qualityTechnicalDominates(nodes[candidate].features, nodes[other].features) {
					dominated = true
					break
				}
			}
			if !dominated {
				layer = append(layer, candidate)
			}
		}
		if len(layer) == 0 {
			layer = slices.Clone(remaining) // Cyclic preference: keep every peer.
		}
		sort.Slice(layer, func(i, j int) bool { return position[layer[i]] < position[layer[j]] })
		ordered = append(ordered, layer...)
		for _, id := range layer {
			remaining = slices.DeleteFunc(remaining, func(candidate uuid.UUID) bool { return candidate == id })
		}
	}
	return ordered
}

func qualityExportSections(sections []qualityInterval) []QualitySampleSpan {
	out := make([]QualitySampleSpan, 0, len(sections))
	for _, section := range sections {
		out = append(out, QualitySampleSpan{Start: section.start, End: section.end})
	}
	return out
}

// qualityProjectedVisibility counts each observed exact variant once per
// selected clip, weighted by its distinct sources. It returns unknown rather
// than treating incomplete historical source IDs as an exact support count.
func qualityProjectedVisibility(snapshot SelectionSnapshot, order []uuid.UUID,
	nodes map[uuid.UUID]qualityShadowNode, policy SelectionPolicy) ([]uuid.UUID, map[string]int, bool) {
	seen := make(map[uuid.UUID]bool)
	observed := make(map[uuid.UUID]int)
	for _, source := range snapshot.Sources {
		if source.ID == uuid.Nil || seen[source.ID] || nodes[source.ObservedAssetID].node.Asset == nil {
			return nil, nil, false
		}
		seen[source.ID] = true
		observed[source.ObservedAssetID]++
	}
	for _, node := range nodes {
		if node.exactVotes < 1 {
			return nil, nil, false
		}
	}
	support := make(map[string]int, len(order))
	for _, selectedID := range order {
		selected := nodes[selectedID]
		for observedID, count := range observed {
			if observedID == selectedID || qualityDirectMatch(selected, nodes[observedID], policy) {
				support[selectedID.String()] += count
			}
		}
		if support[selectedID.String()] < 1 {
			return nil, nil, false
		}
	}
	strong := map[bool]bool{}
	for _, id := range order {
		if support[id.String()] >= PublicVisibilityPopularityThreshold {
			strong[nodes[id].verified] = true
		}
	}
	visible := make([]uuid.UUID, 0, len(order))
	for _, id := range order {
		if strong[nodes[id].verified] && support[id.String()] == PublicVisibilitySingletonPopularity {
			continue
		}
		visible = append(visible, id)
	}
	return visible, support, true
}

// ValidateQualityGraphShadowPlan checks only structural output invariants;
// it cannot certify media existence or event semantics.
func ValidateQualityGraphShadowPlan(plan QualityGraphShadowPlan, anchors []uuid.UUID) error {
	seen := make(map[uuid.UUID]bool)
	for _, id := range plan.Order {
		if id == uuid.Nil || seen[id] {
			return fmt.Errorf("quality graph shadow: invalid or repeated order asset")
		}
		seen[id] = true
	}
	for _, id := range anchors {
		if !seen[id] {
			return fmt.Errorf("quality graph shadow: missing fallback anchor %s", id)
		}
	}
	return nil
}
