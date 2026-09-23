// event_planner_report.go — Historical event-wide replay for the FF-081 planner.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"sort"
)

const eventPlannerExperiment = "anchored-event-quality-planner-v2"
const cumulativePlannerExperiment = "cumulative-direct-coverage-planner-v1"

type eventPlannerReport struct {
	Experiment        string                    `json:"experiment"`
	Scope             string                    `json:"scope"`
	SupportProjection string                    `json:"support_projection,omitempty"`
	Summary           eventPlannerReportSummary `json:"summary"`
	Events            []eventPlannerReportEvent `json:"events"`
}

type eventPlannerReportSummary struct {
	Events                               int `json:"events"`
	MultiAnchorEvents                    int `json:"multi_anchor_events"`
	EventsWithSelectionChange            int `json:"events_with_selection_change"`
	EventsWithPublicOrderChange          int `json:"events_with_public_order_change"`
	ReplacedAnchors                      int `json:"replaced_anchors"`
	CoveredAnchors                       int `json:"covered_anchors"`
	AmbiguousAnchors                     int `json:"ambiguous_anchors"`
	EligibleNodes                        int `json:"eligible_nodes"`
	TerminalCandidateNodes               int `json:"terminal_candidate_nodes"`
	SelectedTerminalCandidates           int `json:"selected_terminal_candidates"`
	NodesWithPixelEvidence               int `json:"nodes_with_pixel_evidence"`
	NodesWithoutPixelEvidence            int `json:"nodes_without_pixel_evidence"`
	NodesWithPresentationEvidence        int `json:"nodes_with_presentation_evidence"`
	NodesWithFailedPresentationEvidence  int `json:"nodes_with_failed_presentation_evidence"`
	NodesWithoutPresentationEvidence     int `json:"nodes_without_presentation_evidence"`
	ProposedSelectedNodes                int `json:"proposed_selected_nodes"`
	ProposedSuppressedNodes              int `json:"proposed_suppressed_nodes"`
	EventsWithCumulativeSelectionChange  int `json:"events_with_cumulative_selection_change,omitempty"`
	EventsDifferingFromAnchored          int `json:"events_differing_from_anchored,omitempty"`
	CumulativeMultiWitnessSuppressions   int `json:"cumulative_multi_witness_suppressions,omitempty"`
	CumulativeBoundedEvents              int `json:"cumulative_bounded_events,omitempty"`
	CumulativeSelectedTerminalCandidates int `json:"cumulative_selected_terminal_candidates,omitempty"`
	CumulativeVisibilityRepairs          int `json:"cumulative_visibility_repairs,omitempty"`
}

type eventPlannerReportEvent struct {
	EventID               string                     `json:"event_id"`
	FixtureID             int64                      `json:"fixture_id"`
	EventLabel            string                     `json:"event_label"`
	CurrentSelectedOrder  []string                   `json:"current_selected_order"`
	CurrentVisibleOrder   []string                   `json:"current_visible_order"`
	ProposedVisibleOrder  []string                   `json:"proposed_visible_order"`
	ProposedDirectSupport map[string]int             `json:"proposed_direct_support"`
	SelectionChanges      bool                       `json:"selection_changes"`
	PublicOrderChanges    bool                       `json:"public_order_changes"`
	Decision              plannerAnchoredDecision    `json:"decision"`
	Nodes                 []eventPlannerNode         `json:"nodes"`
	Cumulative            *plannerCumulativeDecision `json:"cumulative,omitempty"`
	CumulativeDiffers     bool                       `json:"cumulative_differs_from_anchored,omitempty"`
	CumulativeAdded       []string                   `json:"cumulative_added_vs_anchored,omitempty"`
	CumulativeRemoved     []string                   `json:"cumulative_removed_vs_anchored,omitempty"`
}

type eventPlannerNode struct {
	AssetID                 string                      `json:"asset_id"`
	MD5                     string                      `json:"md5"`
	ShareID                 string                      `json:"share_id"`
	CurrentRank             int                         `json:"current_rank"`
	FileSizeBytes           int64                       `json:"file_size_bytes"`
	SourceTweetURL          string                      `json:"source_tweet_url,omitempty"`
	Verified                bool                        `json:"verified"`
	DirectSupport           int                         `json:"direct_support"`
	ExactObservations       int                         `json:"exact_observations"`
	PixelEvidence           bool                        `json:"pixel_evidence"`
	Technical               plannerTechnicalFeatures    `json:"technical"`
	Presentation            plannerPresentationFeatures `json:"presentation"`
	PresentationEvidence    string                      `json:"presentation_evidence"`
	PresentationExplanation string                      `json:"presentation_explanation"`
	CurrentSelected         bool                        `json:"current_selected"`
	TerminalCandidate       bool                        `json:"terminal_candidate"`
}

// validateEventPlannerFlags gives the set-wide replay one unambiguous output
// contract while allowing its optional pixel-evidence input.
func validateEventPlannerFlags(enabled bool, other ...bool) error {
	if !enabled {
		return nil
	}
	for _, value := range other {
		if value {
			return fmt.Errorf("event-planner-json cannot be combined with another output mode")
		}
	}
	return nil
}

// writeEventPlannerJSON emits a deterministic, read-only historical replay.
func writeEventPlannerJSON(w io.Writer, assets []asset, pixelEvidence map[string]pixelFeatureEvidence,
	presentationEvidence map[string]presentationFeatureEvidence, cumulative ...bool) error {
	report, err := planEventPlannerReport(assets, pixelEvidence, presentationEvidence, cumulative...)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		return fmt.Errorf("write event planner report: %w", err)
	}
	return nil
}

// planEventPlannerReport applies the anchored planner to every current selected
// root before FF-078 visibility. It does not manufacture pixel evidence or
// restore terminal graph nodes.
func planEventPlannerReport(assets []asset, pixelEvidence map[string]pixelFeatureEvidence,
	presentationEvidence map[string]presentationFeatureEvidence, cumulative ...bool) (eventPlannerReport, error) {
	compareCumulative := len(cumulative) > 0 && cumulative[0]
	report := eventPlannerReport{
		Experiment: eventPlannerExperiment,
		Scope:      "current_selected_playable_roots_before_FF-078_visibility plus accepted unreclaimed terminal challengers; anchored_order; same_validation_direct_selected_witnesses_only; missing_pixel_and_presentation_evidence_remain_unknown; diagnostic_not_production_policy",
	}
	if compareCumulative {
		report.Experiment = cumulativePlannerExperiment
		report.Scope += "; cumulative_direct_section_union; compare_to_anchored; bounded_ambiguous_sets_keep_incumbent; no_public_mutation"
		report.SupportProjection = "current roots retain cached support; challengers use known accepted exact-MD5 observations; missing historical attribution is not zero proof"
	}
	corpusAssetIDs := make(map[string]bool, len(assets))
	for _, item := range assets {
		corpusAssetIDs[item.id] = true
	}
	for assetID := range presentationEvidence {
		if !corpusAssetIDs[assetID] {
			return report, fmt.Errorf("presentation evidence asset %s has no corpus node", assetID)
		}
	}
	byEvent := make(map[string][]asset)
	for _, item := range assets {
		if item.id == "" || item.eventID == "" || item.eventRemoved {
			continue
		}
		byEvent[item.eventID] = append(byEvent[item.eventID], item)
	}
	eventIDs := make([]string, 0, len(byEvent))
	for eventID := range byEvent {
		eventIDs = append(eventIDs, eventID)
	}
	sort.Strings(eventIDs)
	for _, eventID := range eventIDs {
		anchors := plannerCurrentAnchors(byEvent[eventID])
		if len(anchors) == 0 {
			continue
		}
		candidates := plannerRecoverableCandidates(byEvent[eventID], anchors)
		event, err := planEventPlannerReportEvent(byEvent[eventID], anchors, candidates, pixelEvidence, presentationEvidence, compareCumulative)
		if err != nil {
			return report, fmt.Errorf("event %s: %w", eventID, err)
		}
		report.Events = append(report.Events, event)
		report.Summary.Events++
		if len(anchors) > 1 {
			report.Summary.MultiAnchorEvents++
		}
		if event.SelectionChanges {
			report.Summary.EventsWithSelectionChange++
		}
		if event.PublicOrderChanges {
			report.Summary.EventsWithPublicOrderChange++
		}
		if event.Cumulative != nil {
			if !equalPlannerIDs(event.CurrentSelectedOrder, event.Cumulative.Selected) {
				report.Summary.EventsWithCumulativeSelectionChange++
			}
			if event.CumulativeDiffers {
				report.Summary.EventsDifferingFromAnchored++
			}
			for _, suppression := range event.Cumulative.Suppressed {
				if len(suppression.Witnesses) > 1 {
					report.Summary.CumulativeMultiWitnessSuppressions++
				}
			}
			bounded := false
			for _, outcome := range event.Cumulative.Outcomes {
				if outcome.Outcome == "restored_after_visibility" {
					report.Summary.CumulativeVisibilityRepairs++
				}
				if outcome.Outcome == "kept_bounded_challengers" {
					bounded = true
				}
			}
			if bounded {
				report.Summary.CumulativeBoundedEvents++
			}
			for _, selectedID := range event.Cumulative.Selected {
				for _, node := range event.Nodes {
					if node.AssetID == selectedID && node.TerminalCandidate {
						report.Summary.CumulativeSelectedTerminalCandidates++
					}
				}
			}
		}
		for _, outcome := range event.Decision.Outcomes {
			switch outcome.Outcome {
			case "replaced":
				report.Summary.ReplacedAnchors++
			case "covered_by_selected":
				report.Summary.CoveredAnchors++
			case "ambiguous_challengers":
				report.Summary.AmbiguousAnchors++
			}
		}
		report.Summary.EligibleNodes += len(event.Nodes)
		for _, node := range event.Nodes {
			if node.TerminalCandidate {
				report.Summary.TerminalCandidateNodes++
			}
		}
		for _, selectedID := range event.Decision.Selected {
			for _, node := range event.Nodes {
				if node.AssetID == selectedID && node.TerminalCandidate {
					report.Summary.SelectedTerminalCandidates++
				}
			}
		}
		report.Summary.ProposedSelectedNodes += len(event.Decision.Selected)
		report.Summary.ProposedSuppressedNodes += len(event.Decision.Suppressed)
		for _, node := range event.Nodes {
			if node.PixelEvidence {
				report.Summary.NodesWithPixelEvidence++
			} else {
				report.Summary.NodesWithoutPixelEvidence++
			}
			switch node.PresentationEvidence {
			case "measured":
				report.Summary.NodesWithPresentationEvidence++
			case "request_failed":
				report.Summary.NodesWithFailedPresentationEvidence++
			default:
				report.Summary.NodesWithoutPresentationEvidence++
			}
		}
	}
	return report, nil
}

// planEventPlannerReportEvent joins available evidence and executes one
// anchored decision. FF-078 visibility is projected only after selection.
func planEventPlannerReportEvent(all, anchors, candidates []asset, pixelEvidence map[string]pixelFeatureEvidence,
	presentationEvidence map[string]presentationFeatureEvidence, cumulative ...bool) (eventPlannerReportEvent, error) {
	anchorIDs := presentationIDs(anchors)
	candidateIDs := presentationIDs(candidates)
	currentVisible := presentationIDs(presentationCurrentOrder(anchors))
	byID := make(map[string]asset, len(candidates))
	nodes := make([]plannerNode, 0, len(candidates))
	event := eventPlannerReportEvent{
		EventID: anchors[0].eventID, FixtureID: anchors[0].fixtureID,
		EventLabel: fmt.Sprintf("fixture=%d %s-%s player=%q minute=%s event=%s",
			anchors[0].fixtureID, anchors[0].homeTeam, anchors[0].awayTeam,
			anchors[0].playerName, eventMinute(anchors[0]), anchors[0].eventID),
		CurrentSelectedOrder: anchorIDs, CurrentVisibleOrder: currentVisible,
	}
	currentRanks := make(map[string]int, len(currentVisible))
	for rank, id := range currentVisible {
		currentRanks[id] = rank + 1
	}
	anchorSet := make(map[string]bool, len(anchors))
	for _, item := range anchors {
		anchorSet[item.id] = true
	}
	for _, item := range candidates {
		byID[item.id] = item
		pixel, measured := pixelEvidence[item.md5]
		technical, err := plannerFeaturesForAsset(item, pixel, measured)
		if err != nil {
			return event, fmt.Errorf("asset %s: %w", item.id, err)
		}
		presentation := plannerPresentationFeatures{}
		presentationStatus := "not_measured"
		presentationExplanation := "not measured; zero values are unknown, not clean"
		if evidence, exists := presentationEvidence[item.id]; exists {
			presentation = evidence.Features
			presentationStatus = evidence.Status
			presentationExplanation = evidence.Explanation
		}
		nodes = append(nodes, plannerNode{
			ID: item.id, Verified: item.verified, Technical: technical, Presentation: presentation,
		})
		event.Nodes = append(event.Nodes, eventPlannerNode{
			AssetID: item.id, MD5: item.md5, ShareID: item.shareID,
			CurrentRank: currentRanks[item.id], FileSizeBytes: item.fileSizeBytes, SourceTweetURL: item.sourceTweetURL,
			Verified: item.verified, DirectSupport: item.popularity,
			ExactObservations: item.observedPopularity, PixelEvidence: measured,
			Technical: technical, Presentation: presentation,
			PresentationEvidence: presentationStatus, PresentationExplanation: presentationExplanation,
			CurrentSelected: anchorSet[item.id], TerminalCandidate: !anchorSet[item.id],
		})
	}
	decision, err := planAnchoredEvent(nodes, anchorIDs, candidateIDs, nil, func(selectedID, candidateID string) bool {
		selected, candidate := byID[selectedID], byID[candidateID]
		if !popularityDirectMatch(selected, candidate) {
			return false
		}
		if !coveragePairDirectionFor(candidate, selected).CoveredAt["full_section_span"] {
			return false
		}
		selectedNode := plannerNodeByID(nodes, selectedID)
		candidateNode := plannerNodeByID(nodes, candidateID)
		return plannerRetainsCandidateQuality(selectedNode, candidateNode)
	})
	if err != nil {
		return event, err
	}
	proposedVisible, proposedSupport, err := plannerProjectedVisibleOrder(decision.Selected, byID, all)
	if err != nil {
		return event, err
	}
	event.Decision = decision
	event.ProposedVisibleOrder = proposedVisible
	event.ProposedDirectSupport = proposedSupport
	event.SelectionChanges = !equalPlannerIDs(anchorIDs, decision.Selected)
	event.PublicOrderChanges = !equalPlannerIDs(currentVisible, event.ProposedVisibleOrder)
	sort.Slice(event.Nodes, func(i, j int) bool { return event.Nodes[i].AssetID < event.Nodes[j].AssetID })
	if len(cumulative) > 0 && cumulative[0] {
		proposed, err := planCumulativeAnchoredEvent(event, all)
		if err != nil {
			return event, err
		}
		event.Cumulative = &proposed
		event.CumulativeDiffers = !equalPlannerIDs(event.Decision.Selected, proposed.Selected) ||
			!equalPlannerIDs(event.ProposedVisibleOrder, proposed.Visible)
		for _, id := range proposed.Selected {
			if !slices.Contains(event.Decision.Selected, id) {
				event.CumulativeAdded = append(event.CumulativeAdded, id)
			}
		}
		for _, id := range event.Decision.Selected {
			if !slices.Contains(proposed.Selected, id) {
				event.CumulativeRemoved = append(event.CumulativeRemoved, id)
			}
		}
	}
	return event, nil
}

// plannerCurrentAnchors returns every playable current root in today's public
// evidence order without applying the singleton visibility filter.
func plannerCurrentAnchors(items []asset) []asset {
	anchors := make([]asset, 0, len(items))
	for _, item := range items {
		if item.shareID == "" || item.shareState != "active" || item.supersededBy != "" ||
			item.objectReclaimedAt != "" || item.eventRemoved {
			continue
		}
		anchors = append(anchors, item)
	}
	return presentationSelectedOrder(anchors)
}

// plannerRecoverableCandidates keeps terminal variants only when their own
// share supplies accepted timestamp evidence and reclamation is not recorded.
// The offline report still cannot prove Garage availability.
func plannerRecoverableCandidates(items, anchors []asset) []asset {
	result := append([]asset(nil), anchors...)
	anchorSet := make(map[string]bool, len(anchors))
	for _, item := range anchors {
		anchorSet[item.id] = true
	}
	var terminal []asset
	for _, item := range items {
		if anchorSet[item.id] || item.supersededBy == "" || item.shareID == "" ||
			item.shareState != "superseded" ||
			item.observedPopularity < 1 || item.objectReclaimedAt != "" || item.eventRemoved {
			continue
		}
		terminal = append(terminal, item)
	}
	sort.Slice(terminal, func(i, j int) bool {
		if terminal[i].firstSeenAt != terminal[j].firstSeenAt {
			return terminal[i].firstSeenAt < terminal[j].firstSeenAt
		}
		return terminal[i].id < terminal[j].id
	})
	return append(result, terminal...)
}

// plannerProjectedVisibleOrder recomputes direct support for the proposed set,
// applies FF-078, and otherwise preserves anchored order. Popularity cannot
// become an implicit picture-quality comparator inside this projection.
func plannerProjectedVisibleOrder(selectedIDs []string, byID map[string]asset, all []asset) ([]string, map[string]int, error) {
	counts := make(map[string]int, len(selectedIDs))
	for _, selectedID := range selectedIDs {
		selected := byID[selectedID]
		if selected.supersededBy == "" {
			// Current roots already carry the runtime direct-support projection.
			// Recomputing them from an incomplete historical export would turn an
			// anchored selection experiment into an unrelated score repair.
			counts[selectedID] = selected.popularity
		}
	}
	for _, source := range all {
		// An active/superseded share is itself the asset's accepted evidence.
		// The optional own_verified export column only distinguishes never-public
		// observations in older saved corpora.
		knownOwnAcceptance := source.shareID != "" &&
			(source.shareState == "active" || source.shareState == "superseded")
		if !knownOwnAcceptance || source.observedPopularity < 1 {
			continue
		}
		for _, selectedID := range selectedIDs {
			selected := byID[selectedID]
			if selected.supersededBy == "" {
				continue
			}
			if source.id == selectedID || popularityDirectMatch(source, selected) {
				counts[selectedID] += source.observedPopularity
			}
		}
	}
	verifiedThreshold, unverifiedThreshold := false, false
	for _, selectedID := range selectedIDs {
		selected, exists := byID[selectedID]
		if !exists || counts[selectedID] < 1 {
			return nil, nil, fmt.Errorf("selected asset %s has no attributable direct support", selectedID)
		}
		if counts[selectedID] >= 3 {
			verifiedThreshold = verifiedThreshold || selected.verified
			unverifiedThreshold = unverifiedThreshold || !selected.verified
		}
	}
	visible := make([]string, 0, len(selectedIDs))
	for _, selectedID := range selectedIDs {
		selected := byID[selectedID]
		hidden := counts[selectedID] == 1 && (verifiedThreshold || !selected.verified && unverifiedThreshold)
		if !hidden {
			visible = append(visible, selectedID)
		}
	}
	return visible, counts, nil
}

func equalPlannerIDs(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

// plannerFeaturesForAsset uses exact pixel evidence when present and otherwise
// preserves encoded metadata as reported-only or unmeasured signals.
func plannerFeaturesForAsset(item asset, pixel pixelFeatureEvidence, measured bool) (plannerTechnicalFeatures, error) {
	if measured {
		repeatFactors := make(map[int]int)
		for _, window := range pixel.Windows {
			if window.Classification == "periodic_repeat_evidence" {
				repeatFactors[window.RepeatFactor]++
			}
		}
		measurement := effectiveCadenceMeasurement{
			AssetID: item.id, MD5: item.md5, SHA256: pixel.SHA256,
			ReportedFPS: pixel.ReportedFPS, WindowCounts: pixel.Counts, RepeatFactors: repeatFactors,
			ActivePictureState: pixel.ActivePicture.Status,
			ActiveWidth:        pixel.ActivePicture.EstimatedActiveWidth, ActiveHeight: pixel.ActivePicture.EstimatedActiveHeight,
		}
		reportedFPS := item.frameRate
		if reportedFPS <= 0 {
			reportedFPS = pixel.ReportedFPS
		}
		return plannerFeatures(reviewedAsset{
			AssetID: item.id, Width: item.width, Height: item.height, DurationMS: item.durationMS,
			Bitrate: item.bitrate, FrameRate: reportedFPS, SHA256: pixel.SHA256,
		}, measurement)
	}
	activePixels := item.width * item.height
	resolutionPixels := activePixels
	if resolutionPixels > maximumResolutionCredit {
		resolutionPixels = maximumResolutionCredit
	}
	density := 0.0
	if item.bitrate > 0 && activePixels > 0 {
		density = float64(item.bitrate) / float64(activePixels)
	}
	basis := cadenceUnmeasured
	if item.frameRate > 0 {
		basis = cadenceReportedOnly
	}
	return plannerTechnicalFeatures{
		ResolutionPixels: float64(resolutionPixels), EffectiveCadence: item.frameRate,
		SpatialBitrateDensity: density, DurationMS: item.durationMS,
		EffectiveCadenceBasis: basis, ActivePictureMeasurement: "encoded_fallback",
	}, nil
}

// plannerNodeByID resolves one validated planner node for report callbacks.
func plannerNodeByID(nodes []plannerNode, id string) plannerNode {
	for _, node := range nodes {
		if node.ID == id {
			return node
		}
	}
	return plannerNode{}
}
