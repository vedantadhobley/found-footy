// Quality shadow planning evaluates anchored direct substitutions without mutating public selection.
package video

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"sort"

	"github.com/google/uuid"
)

const (
	// QualityShadowPolicyVersion identifies the first runtime replay of the
	// reviewed active-picture, effective-cadence, and full-section policy.
	QualityShadowPolicyVersion = "quality-graph-additive-shadow-v1"
	qualityResolutionCap       = 1920 * 1080
	qualityDurationCapMS       = 60_000
	qualityMaterialMargin      = 1.10
	qualityRetentionFloor      = 0.90
	qualityOverlapGapFrames    = 2
	qualityOverlapMinFrames    = 10
	qualityOverlapSimilarity   = 0.80
)

// QualityRelation is a partial order. Tradeoffs stay unresolved.
type QualityRelation string

const (
	QualityLeft       QualityRelation = "left"
	QualityRight      QualityRelation = "right"
	QualityEquivalent QualityRelation = "equivalent"
	QualityTradeoff   QualityRelation = "tradeoff"
)

// QualityTechnicalFeatures keeps every quality dimension independent.
type QualityTechnicalFeatures struct {
	ResolutionPixels         float64               `json:"resolution_pixels"`
	EffectiveCadence         float64               `json:"effective_cadence"`
	SpatialBitrateDensity    float64               `json:"spatial_bitrate_density"`
	DurationMS               int                   `json:"duration_ms"`
	EffectiveCadenceBasis    EffectiveCadenceBasis `json:"effective_cadence_basis"`
	ActivePictureMeasurement ActivePictureStatus   `json:"active_picture_measurement"`
}

// QualityShadowOutcome explains one current anchor's proposed disposition.
type QualityShadowOutcome struct {
	AnchorID   uuid.UUID   `json:"anchor_id"`
	Outcome    string      `json:"outcome"`
	SelectedID uuid.UUID   `json:"selected_id"`
	Contenders []uuid.UUID `json:"contenders,omitempty"`
}

// QualityShadowSuppression records only a direct witness.
type QualityShadowSuppression struct {
	CandidateID uuid.UUID `json:"candidate_id"`
	SelectedID  uuid.UUID `json:"selected_id"`
}

// QualityShadowPlan is diagnostic only. It cannot be passed to CommitSelection.
type QualityShadowPlan struct {
	Version         string                     `json:"version"`
	EvidenceVersion string                     `json:"evidence_version"`
	EventID         uuid.UUID                  `json:"event_id"`
	FixtureID       int64                      `json:"fixture_id"`
	SnapshotHash    string                     `json:"snapshot_hash"`
	AnchorOrder     []uuid.UUID                `json:"anchor_order"`
	Selected        []uuid.UUID                `json:"selected"`
	Outcomes        []QualityShadowOutcome     `json:"outcomes"`
	Suppressed      []QualityShadowSuppression `json:"suppressed,omitempty"`
	MissingEvidence []uuid.UUID                `json:"missing_evidence,omitempty"`
	Graph           QualityGraphShadowPlan     `json:"graph"`
}

// AnchoredChanged reports whether the one-for-one comparison differs from
// the current anchor order. The additive graph proposal is independent.
func (p QualityShadowPlan) AnchoredChanged() bool { return !slices.Equal(p.AnchorOrder, p.Selected) }

type qualityShadowNode struct {
	node       SelectionNode
	verified   bool
	features   QualityTechnicalFeatures
	hasPixels  bool
	exactVotes int
}

// PlanQualityShadow preserves current public anchor order and permits quality
// only inside same-verdict, direct, full-section substitution relationships.
// It performs no I/O and never changes selection state.
func PlanQualityShadow(snapshot SelectionSnapshot, evidence []PixelEvidence, policy SelectionPolicy) (QualityShadowPlan, error) {
	plan := QualityShadowPlan{
		Version: QualityShadowPolicyVersion, EvidenceVersion: PixelEvidenceVersion,
		EventID: snapshot.EventID, FixtureID: snapshot.FixtureID,
	}
	if snapshot.Removed {
		return plan, ErrSelectionRemoved
	}
	if err := policy.Validate(); err != nil {
		return plan, err
	}
	byEvidence := make(map[uuid.UUID]PixelEvidence, len(evidence))
	for _, item := range evidence {
		assetID, err := uuid.Parse(item.AssetID)
		if err != nil || assetID == uuid.Nil || item.EventID != snapshot.EventID.String() || item.FixtureID != snapshot.FixtureID {
			return plan, fmt.Errorf("video.PlanQualityShadow: pixel evidence scope mismatch")
		}
		if item.Version != PixelEvidenceVersion || byEvidence[assetID].AssetID != "" {
			return plan, fmt.Errorf("video.PlanQualityShadow: duplicate or incompatible pixel evidence")
		}
		byEvidence[assetID] = item
	}

	exactVotes := make(map[uuid.UUID]int)
	for _, source := range snapshot.Sources {
		if source.ObservedAssetID != uuid.Nil {
			exactVotes[source.ObservedAssetID]++
		}
	}
	nodes := make(map[uuid.UUID]qualityShadowNode, len(snapshot.Nodes))
	for _, item := range snapshot.Nodes {
		if item.Asset == nil || item.Asset.EventID != snapshot.EventID || item.Asset.FixtureID != snapshot.FixtureID {
			return plan, fmt.Errorf("video.PlanQualityShadow: invalid snapshot node")
		}
		accepted, verified, _ := selectionAcceptance(item)
		if !accepted {
			continue
		}
		node := qualityShadowNode{node: item, verified: verified, exactVotes: exactVotes[item.Asset.ID]}
		if pixels, ok := byEvidence[item.Asset.ID]; ok {
			features, err := qualityFeatures(item.Asset, pixels)
			if err != nil {
				return plan, fmt.Errorf("video.PlanQualityShadow: asset %s: %w", item.Asset.ID, err)
			}
			node.features, node.hasPixels = features, true
		} else {
			plan.MissingEvidence = append(plan.MissingEvidence, item.Asset.ID)
		}
		nodes[item.Asset.ID] = node
	}
	sortUUIDs(plan.MissingEvidence)

	anchors := make([]qualityShadowNode, 0)
	for _, node := range nodes {
		asset, share := node.node.Asset, node.node.Share
		if asset.SupersededBy == nil && asset.ObjectReclaimedAt == nil && share != nil && share.State == ShareStateActive {
			anchors = append(anchors, node)
		}
	}
	sort.Slice(anchors, func(i, j int) bool {
		return CompareShares(anchors[i].node.Share, anchors[j].node.Share, anchors[i].node.Asset, anchors[j].node.Asset) < 0
	})
	for _, anchor := range anchors {
		plan.AnchorOrder = append(plan.AnchorOrder, anchor.node.Asset.ID)
	}
	if len(plan.AnchorOrder) == 0 {
		plan.Graph = QualityGraphShadowPlan{Order: []uuid.UUID{}, Anchors: []QualityGraphAnchor{}}
		fingerprint, err := qualityShadowFingerprint(snapshot, evidence)
		if err != nil {
			return plan, err
		}
		plan.SnapshotHash = fingerprint
		return plan, nil
	}

	candidates := make([]qualityShadowNode, 0, len(nodes))
	for _, node := range nodes {
		asset := node.node.Asset
		if !node.hasPixels || node.exactVotes < 1 || asset.ObjectReclaimedAt != nil {
			continue
		}
		candidates = append(candidates, node)
	}
	sort.Slice(candidates, func(i, j int) bool {
		left, right := candidates[i].node.Asset, candidates[j].node.Asset
		if !left.FirstSeenAt.Equal(right.FirstSeenAt) {
			return left.FirstSeenAt.Before(right.FirstSeenAt)
		}
		return left.ID.String() < right.ID.String()
	})

	selected := make(map[uuid.UUID]bool)
	suppressed := make(map[uuid.UUID]bool)
	for _, anchor := range anchors {
		anchorID := anchor.node.Asset.ID
		if selected[anchorID] {
			plan.Outcomes = append(plan.Outcomes, QualityShadowOutcome{AnchorID: anchorID, Outcome: "already_selected", SelectedID: anchorID})
			continue
		}
		if witness := qualitySelectedWitness(plan.Selected, anchor, nodes, policy); witness != uuid.Nil {
			suppressed[anchorID] = true
			plan.Suppressed = append(plan.Suppressed, QualityShadowSuppression{CandidateID: anchorID, SelectedID: witness})
			plan.Outcomes = append(plan.Outcomes, QualityShadowOutcome{AnchorID: anchorID, Outcome: "covered_by_selected", SelectedID: witness})
			continue
		}
		contenders := make([]uuid.UUID, 0)
		for _, challenger := range candidates {
			challengerID := challenger.node.Asset.ID
			if challengerID == anchorID || selected[challengerID] || suppressed[challengerID] ||
				challenger.verified != anchor.verified ||
				qualitySelectedWitness(plan.Selected, challenger, nodes, policy) != uuid.Nil ||
				!qualityDirectSubstitute(challenger, anchor, policy) ||
				qualityNodeRelation(challenger.features, anchor.features) != QualityLeft {
				continue
			}
			contenders = append(contenders, challengerID)
		}
		sortUUIDs(contenders)
		winner := uniqueQualityWinner(contenders, nodes, policy)
		if winner == uuid.Nil {
			selected[anchorID] = true
			plan.Selected = append(plan.Selected, anchorID)
			outcome := "kept"
			if len(contenders) > 0 {
				outcome = "ambiguous_challengers"
			}
			plan.Outcomes = append(plan.Outcomes, QualityShadowOutcome{AnchorID: anchorID, Outcome: outcome, SelectedID: anchorID, Contenders: contenders})
			continue
		}
		selected[winner], suppressed[anchorID] = true, true
		plan.Selected = append(plan.Selected, winner)
		plan.Suppressed = append(plan.Suppressed, QualityShadowSuppression{CandidateID: anchorID, SelectedID: winner})
		plan.Outcomes = append(plan.Outcomes, QualityShadowOutcome{AnchorID: anchorID, Outcome: "replaced", SelectedID: winner, Contenders: contenders})
	}
	var err error
	plan.Graph, err = planQualityGraphShadow(snapshot, anchors, nodes, policy)
	if err != nil {
		return plan, err
	}
	if err := ValidateQualityGraphShadowPlan(plan.Graph, plan.AnchorOrder); err != nil {
		return plan, err
	}
	plan.SnapshotHash, err = qualityShadowFingerprint(snapshot, evidence)
	return plan, err
}

func qualityFeatures(asset *Asset, pixels PixelEvidence) (QualityTechnicalFeatures, error) {
	if asset == nil || pixels.AssetID != asset.ID.String() || pixels.EventID != asset.EventID.String() || pixels.FixtureID != asset.FixtureID {
		return QualityTechnicalFeatures{}, fmt.Errorf("pixel identity mismatch")
	}
	if asset.FrameRate == nil || absFloat(*asset.FrameRate-pixels.ReportedFPS) > 0.1 {
		return QualityTechnicalFeatures{}, fmt.Errorf("reported frame rate mismatch")
	}
	effective, err := InterpretEffectiveCadence(pixels)
	if err != nil {
		return QualityTechnicalFeatures{}, err
	}
	activeWidth, activeHeight := asset.Width, asset.Height
	state := pixels.ActivePicture.Status
	if pixels.ActivePicture.Status == ActivePictureFullFrame || pixels.ActivePicture.Status == ActivePictureBlackPadding {
		activeWidth, activeHeight = pixels.ActivePicture.EstimatedActiveWidth, pixels.ActivePicture.EstimatedActiveHeight
	}
	if activeWidth <= 0 || activeHeight <= 0 || activeWidth > asset.Width || activeHeight > asset.Height {
		return QualityTechnicalFeatures{}, fmt.Errorf("invalid active-picture dimensions")
	}
	activePixels := activeWidth * activeHeight
	resolutionPixels := min(activePixels, qualityResolutionCap)
	density := 0.0
	if asset.Bitrate != nil && *asset.Bitrate > 0 {
		density = float64(*asset.Bitrate) / float64(activePixels)
	}
	return QualityTechnicalFeatures{
		ResolutionPixels: float64(resolutionPixels), EffectiveCadence: effective.EffectiveFPS,
		SpatialBitrateDensity: density, DurationMS: asset.DurationMS,
		EffectiveCadenceBasis: effective.Basis, ActivePictureMeasurement: state,
	}, nil
}

func qualityNodeRelation(left, right QualityTechnicalFeatures) QualityRelation {
	leftDominates, rightDominates := qualityTechnicalDominates(left, right), qualityTechnicalDominates(right, left)
	switch {
	case leftDominates && !rightDominates:
		return QualityLeft
	case rightDominates && !leftDominates:
		return QualityRight
	case qualityTechnicalRetains(left, right) && qualityTechnicalRetains(right, left):
		leftDuration, rightDuration := float64(min(left.DurationMS, qualityDurationCapMS)), float64(min(right.DurationMS, qualityDurationCapMS))
		switch {
		case qualityMateriallyBetter(leftDuration, rightDuration):
			return QualityLeft
		case qualityMateriallyBetter(rightDuration, leftDuration):
			return QualityRight
		default:
			return QualityEquivalent
		}
	default:
		return QualityTradeoff
	}
}

func qualityTechnicalDominates(candidate, incumbent QualityTechnicalFeatures) bool {
	return qualityTechnicalRetains(candidate, incumbent) &&
		(qualityMateriallyBetter(candidate.ResolutionPixels, incumbent.ResolutionPixels) ||
			qualityMateriallyBetter(candidate.EffectiveCadence, incumbent.EffectiveCadence) ||
			qualityMateriallyBetter(candidate.SpatialBitrateDensity, incumbent.SpatialBitrateDensity))
}

func qualityTechnicalRetains(candidate, incumbent QualityTechnicalFeatures) bool {
	if candidate.ResolutionPixels <= 0 || incumbent.ResolutionPixels <= 0 ||
		candidate.EffectiveCadence <= 0 || incumbent.EffectiveCadence <= 0 ||
		candidate.SpatialBitrateDensity <= 0 || incumbent.SpatialBitrateDensity <= 0 {
		return false
	}
	return qualityRetainsSignal(candidate.ResolutionPixels, incumbent.ResolutionPixels) &&
		qualityRetainsSignal(candidate.EffectiveCadence, incumbent.EffectiveCadence) &&
		qualityRetainsSignal(candidate.SpatialBitrateDensity, incumbent.SpatialBitrateDensity)
}

func qualityMateriallyBetter(candidate, incumbent float64) bool {
	return incumbent > 0 && candidate >= incumbent*qualityMaterialMargin
}

func qualityRetainsSignal(candidate, incumbent float64) bool {
	switch {
	case candidate <= 0 && incumbent <= 0:
		return true
	case candidate <= 0 || incumbent <= 0:
		return false
	default:
		return candidate >= incumbent*qualityRetentionFloor
	}
}

func qualityDirectSubstitute(selected, candidate qualityShadowNode, policy SelectionPolicy) bool {
	if !selected.hasPixels || !candidate.hasPixels || selected.verified != candidate.verified ||
		!qualityTechnicalRetains(selected.features, candidate.features) {
		return false
	}
	left, right := candidate.node.Asset, selected.node.Asset
	return left.ID != right.ID && left.EventID == right.EventID &&
		CompatibleFrameHashVersions(left.FrameHashVersion, right.FrameHashVersion) &&
		qualityFullSectionCovered(left.FrameHashes, right.FrameHashes, policy)
}

func qualitySelectedWitness(selected []uuid.UUID, candidate qualityShadowNode, nodes map[uuid.UUID]qualityShadowNode, policy SelectionPolicy) uuid.UUID {
	for _, selectedID := range selected {
		if qualityDirectSubstitute(nodes[selectedID], candidate, policy) {
			return selectedID
		}
	}
	return uuid.Nil
}

func uniqueQualityWinner(contenders []uuid.UUID, nodes map[uuid.UUID]qualityShadowNode, policy SelectionPolicy) uuid.UUID {
	if len(contenders) == 1 {
		return contenders[0]
	}
	winners := make([]uuid.UUID, 0, len(contenders))
	for _, candidateID := range contenders {
		winsAll := true
		for _, otherID := range contenders {
			if candidateID == otherID {
				continue
			}
			if !qualityDirectSubstitute(nodes[candidateID], nodes[otherID], policy) ||
				qualityNodeRelation(nodes[candidateID].features, nodes[otherID].features) != QualityLeft {
				winsAll = false
				break
			}
		}
		if winsAll {
			winners = append(winners, candidateID)
		}
	}
	if len(winners) == 1 {
		return winners[0]
	}
	return uuid.Nil
}

type qualityInterval struct{ start, end int }

type qualityRoute struct{ hamming, run, gaps int }

// qualityFullSectionCovered requires qualified direct sections to cover every
// sampled frame in candidate. It never follows graph paths.
func qualityFullSectionCovered(candidate, selected []uint64, policy SelectionPolicy) bool {
	merged := qualityDirectSections(candidate, selected, policy)
	return len(merged) == 1 && merged[0].start == 0 && merged[0].end == len(candidate)
}

// qualityDirectSections maps only independently route-qualified alignments
// onto the candidate's sampled timeline. Callers may union several direct
// witnesses, but cannot infer coverage through a graph path.
func qualityDirectSections(candidate, selected []uint64, policy SelectionPolicy) []qualityInterval {
	if len(candidate) == 0 || len(selected) == 0 {
		return nil
	}
	routes := []qualityRoute{{policy.MaxHamming, policy.MinRun, policy.MaxGaps}}
	if policy.LongMinRun > 0 {
		routes = append(routes, qualityRoute{policy.LongMaxHamming, policy.LongMinRun, policy.LongMaxGaps})
	}
	intervals := make([]qualityInterval, 0)
	for _, route := range routes {
		for offset := -(len(candidate) - 1); offset <= len(selected)-1; offset++ {
			anchor := qualityBestAlignmentAtOffset(candidate, selected, offset, route.hamming, route.gaps)
			if anchor.Frames < route.run {
				continue
			}
			intervals = append(intervals, qualitySectionsAtOffset(candidate, selected, offset, route.hamming)...)
		}
	}
	return mergeQualityIntervals(intervals, len(candidate))
}

func qualityBestAlignmentAtOffset(left, right []uint64, offset, maxHamming, maxGaps int) AlignmentEvidence {
	leftStart, leftEnd := max(0, -offset), min(len(left), len(right)-offset)
	best := AlignmentEvidence{}
	lo, misses := 0, 0
	for hi := 0; hi < leftEnd-leftStart; hi++ {
		leftIndex := leftStart + hi
		if Hamming(left[leftIndex], right[leftIndex+offset]) > maxHamming {
			misses++
		}
		for misses > maxGaps {
			old := leftStart + lo
			if Hamming(left[old], right[old+offset]) > maxHamming {
				misses--
			}
			lo++
		}
		candidate := AlignmentEvidence{LeftStart: leftStart + lo, RightStart: leftStart + lo + offset, Frames: hi - lo + 1, Gaps: misses}
		if candidate.Frames > best.Frames || candidate.Frames == best.Frames &&
			(candidate.Gaps < best.Gaps || candidate.Gaps == best.Gaps && candidate.LeftStart < best.LeftStart) {
			best = candidate
		}
	}
	return best
}

func qualitySectionsAtOffset(left, right []uint64, offset, maxHamming int) []qualityInterval {
	start, end := max(0, -offset), min(len(left), len(right)-offset)
	hits := make([]bool, max(0, end-start))
	for index := range hits {
		hits[index] = Hamming(left[start+index], right[start+index+offset]) <= maxHamming
	}
	sections := make([]qualityInterval, 0)
	first, last, similar := -1, -1, 0
	flush := func() {
		span := last - first + 1
		if first >= 0 && span >= qualityOverlapMinFrames && float64(similar)/float64(span) >= qualityOverlapSimilarity {
			sections = append(sections, qualityInterval{start + first, start + last + 1})
		}
	}
	for index, hit := range hits {
		if !hit {
			continue
		}
		if first < 0 || index-last-1 > qualityOverlapGapFrames {
			flush()
			first, similar = index, 0
		}
		last, similar = index, similar+1
	}
	flush()
	return sections
}

func mergeQualityIntervals(intervals []qualityInterval, total int) []qualityInterval {
	valid := make([]qualityInterval, 0, len(intervals))
	for _, interval := range intervals {
		interval.start, interval.end = max(0, min(total, interval.start)), max(0, min(total, interval.end))
		if interval.start < interval.end {
			valid = append(valid, interval)
		}
	}
	sort.Slice(valid, func(i, j int) bool {
		return valid[i].start < valid[j].start || valid[i].start == valid[j].start && valid[i].end < valid[j].end
	})
	merged := make([]qualityInterval, 0, len(valid))
	for _, interval := range valid {
		if len(merged) == 0 || interval.start > merged[len(merged)-1].end {
			merged = append(merged, interval)
			continue
		}
		merged[len(merged)-1].end = max(merged[len(merged)-1].end, interval.end)
	}
	return merged
}

func qualityShadowFingerprint(snapshot SelectionSnapshot, evidence []PixelEvidence) (string, error) {
	selectionHash, err := snapshot.Fingerprint()
	if err != nil {
		return "", err
	}
	ordered := slices.Clone(evidence)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].AssetID < ordered[j].AssetID })
	body, err := json.Marshal(struct {
		Selection string          `json:"selection"`
		Evidence  []PixelEvidence `json:"evidence"`
	}{selectionHash, ordered})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:]), nil
}

func sortUUIDs(ids []uuid.UUID) {
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
}

func absFloat(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}
