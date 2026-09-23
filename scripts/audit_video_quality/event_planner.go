// event_planner.go — Anchored direct-substitution planning plus the preserved global FF-081 research planner.
package main

import (
	"fmt"
	"sort"
)

type plannerNode struct {
	ID           string
	Verified     bool
	Technical    plannerTechnicalFeatures
	Presentation plannerPresentationFeatures
}

type plannerPreferenceLayer struct {
	NodeIDs []string `json:"node_ids"`
	Cyclic  bool     `json:"cyclic"`
}

type plannerSuppression struct {
	CandidateID string `json:"candidate_id"`
	SelectedID  string `json:"selected_id"`
}

type plannerEventDecision struct {
	PrimaryStatus   string                   `json:"primary_status"`
	PrimaryID       string                   `json:"primary_id,omitempty"`
	PrimaryLayer    plannerPreferenceLayer   `json:"primary_layer"`
	CandidateLayers []plannerPreferenceLayer `json:"candidate_layers,omitempty"`
	Selected        []string                 `json:"selected"`
	Suppressed      []plannerSuppression     `json:"suppressed,omitempty"`
}

type plannerAnchorOutcome struct {
	AnchorID   string   `json:"anchor_id"`
	Outcome    string   `json:"outcome"`
	SelectedID string   `json:"selected_id"`
	Contenders []string `json:"contenders,omitempty"`
}

type plannerAnchoredDecision struct {
	AnchorOrder []string               `json:"anchor_order"`
	Selected    []string               `json:"selected"`
	Outcomes    []plannerAnchorOutcome `json:"outcomes"`
	Suppressed  []plannerSuppression   `json:"suppressed,omitempty"`
}

// planAnchoredEvent preserves the explicit anchor order while allowing one
// directly related, clearly better candidate to inherit an anchor's position.
// A candidate already hidden by a selected clip cannot become a transitive
// replacement witness for a later anchor.
func planAnchoredEvent(nodes []plannerNode, anchorOrder, candidateOrder, restorationOrder []string,
	substitutes func(selectedID, candidateID string) bool) (plannerAnchoredDecision, error) {
	decision := plannerAnchoredDecision{AnchorOrder: append([]string(nil), anchorOrder...)}
	if len(nodes) == 0 || len(anchorOrder) == 0 {
		return decision, fmt.Errorf("empty anchored planner event")
	}
	byID := make(map[string]plannerNode, len(nodes))
	for _, node := range nodes {
		if node.ID == "" || byID[node.ID].ID != "" {
			return decision, fmt.Errorf("empty or duplicate planner node %q", node.ID)
		}
		byID[node.ID] = node
	}
	if err := validatePlannerOrder("anchor", anchorOrder, byID); err != nil {
		return decision, err
	}
	if len(candidateOrder) == 0 {
		candidateOrder = plannerNodeIDs(nodes)
		sort.Strings(candidateOrder)
	}
	if err := validatePlannerOrder("candidate", candidateOrder, byID); err != nil {
		return decision, err
	}
	if err := validatePlannerOrder("restoration", restorationOrder, byID); err != nil {
		return decision, err
	}

	selected := make(map[string]bool, len(nodes))
	suppressed := make(map[string]bool, len(nodes))
	for _, anchorID := range anchorOrder {
		if selected[anchorID] {
			decision.Outcomes = append(decision.Outcomes, plannerAnchorOutcome{
				AnchorID: anchorID, Outcome: "already_selected", SelectedID: anchorID,
			})
			continue
		}
		if witness := plannerSelectedWitness(decision.Selected, anchorID, substitutes); witness != "" {
			suppressed[anchorID] = true
			decision.Suppressed = append(decision.Suppressed, plannerSuppression{
				CandidateID: anchorID, SelectedID: witness,
			})
			decision.Outcomes = append(decision.Outcomes, plannerAnchorOutcome{
				AnchorID: anchorID, Outcome: "covered_by_selected", SelectedID: witness,
			})
			continue
		}

		contenders := make([]string, 0)
		for _, candidateID := range candidateOrder {
			candidate := byID[candidateID]
			if candidateID == anchorID || selected[candidateID] || suppressed[candidateID] ||
				plannerSelectedWitness(decision.Selected, candidateID, substitutes) != "" ||
				!plannerReliabilityRetains(candidate, byID[anchorID]) ||
				substitutes == nil || !substitutes(candidateID, anchorID) ||
				plannerNodeRelation(candidate, byID[anchorID]) != plannerLeft {
				continue
			}
			contenders = append(contenders, candidateID)
		}
		sort.Strings(contenders)
		winner := plannerUniqueDirectWinner(contenders, byID, substitutes)
		if winner == "" {
			selected[anchorID] = true
			decision.Selected = append(decision.Selected, anchorID)
			outcome := "kept"
			if len(contenders) > 0 {
				outcome = "ambiguous_challengers"
			}
			decision.Outcomes = append(decision.Outcomes, plannerAnchorOutcome{
				AnchorID: anchorID, Outcome: outcome, SelectedID: anchorID,
				Contenders: contenders,
			})
			continue
		}

		selected[winner], suppressed[anchorID] = true, true
		decision.Selected = append(decision.Selected, winner)
		decision.Suppressed = append(decision.Suppressed, plannerSuppression{
			CandidateID: anchorID, SelectedID: winner,
		})
		decision.Outcomes = append(decision.Outcomes, plannerAnchorOutcome{
			AnchorID: anchorID, Outcome: "replaced", SelectedID: winner,
			Contenders: contenders,
		})
	}

	// Restoration order is separate from challenger eligibility. A retained
	// terminal candidate must not become public merely because a stricter
	// presentation rule differs from the already-committed topology planner.
	for _, candidateID := range restorationOrder {
		if selected[candidateID] || suppressed[candidateID] {
			continue
		}
		if witness := plannerSelectedWitness(decision.Selected, candidateID, substitutes); witness != "" {
			suppressed[candidateID] = true
			decision.Suppressed = append(decision.Suppressed, plannerSuppression{
				CandidateID: candidateID, SelectedID: witness,
			})
			continue
		}
		selected[candidateID] = true
		decision.Selected = append(decision.Selected, candidateID)
	}
	return decision, nil
}

// plannerUniqueDirectWinner refuses a quality tournament between disconnected
// challengers. One contender wins only when it directly substitutes and is
// clearly preferred to every other contender.
func plannerUniqueDirectWinner(contenders []string, byID map[string]plannerNode,
	substitutes func(selectedID, candidateID string) bool) string {
	if len(contenders) == 1 {
		return contenders[0]
	}
	var winners []string
	for _, candidateID := range contenders {
		winsAll := true
		for _, otherID := range contenders {
			if candidateID == otherID {
				continue
			}
			if substitutes == nil || !substitutes(candidateID, otherID) ||
				plannerNodeRelation(byID[candidateID], byID[otherID]) != plannerLeft {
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
	return ""
}

// plannerNodeRelation compares quality without using source recurrence.
func plannerNodeRelation(left, right plannerNode) plannerRelation {
	return plannerPrimaryRelation(
		plannerTechnicalRelation(left.Technical, right.Technical),
		plannerPresentationRelation(left.Presentation, right.Presentation),
		plannerContextRelation(left.Technical, right.Technical),
	)
}

// plannerReliabilityRetains prevents an unverified rendition from replacing a
// verified anchor. A verified candidate may replace an unverified anchor when
// all direct coverage and quality requirements also pass.
func plannerReliabilityRetains(candidate, anchor plannerNode) bool {
	return candidate.Verified || !anchor.Verified
}

func plannerSelectedWitness(selected []string, candidateID string,
	substitutes func(selectedID, candidateID string) bool) string {
	for _, selectedID := range selected {
		if substitutes != nil && substitutes(selectedID, candidateID) {
			return selectedID
		}
	}
	return ""
}

func validatePlannerOrder(name string, ids []string, byID map[string]plannerNode) error {
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if byID[id].ID == "" {
			return fmt.Errorf("%s planner node %q is missing", name, id)
		}
		if seen[id] {
			return fmt.Errorf("duplicate %s planner node %q", name, id)
		}
		seen[id] = true
	}
	return nil
}

// planPlannerEvent selects one order-independent primary from the strongest
// reliability tier, then considers weaker preference layers in batches. Peers
// in one layer cannot suppress each other because none has yet been selected.
func planPlannerEvent(nodes []plannerNode, substitutes func(selectedID, candidateID string) bool) (plannerEventDecision, error) {
	if len(nodes) == 0 {
		return plannerEventDecision{}, fmt.Errorf("empty planner event")
	}
	byID := make(map[string]plannerNode, len(nodes))
	for _, node := range nodes {
		if node.ID == "" || byID[node.ID].ID != "" {
			return plannerEventDecision{}, fmt.Errorf("empty or duplicate planner node %q", node.ID)
		}
		byID[node.ID] = node
	}
	all := append([]plannerNode(nil), nodes...)
	sortPlannerNodes(all)
	primaryTier := all
	hasVerified := false
	for _, node := range all {
		if node.Verified {
			hasVerified = true
			break
		}
	}
	if hasVerified {
		primaryTier = make([]plannerNode, 0, len(all))
		for _, candidate := range all {
			if candidate.Verified {
				primaryTier = append(primaryTier, candidate)
			}
		}
	}
	primaryLayers := plannerPreferenceLayers(primaryTier)
	decision := plannerEventDecision{PrimaryLayer: primaryLayers[0]}
	if len(primaryLayers[0].NodeIDs) != 1 || primaryLayers[0].Cyclic {
		decision.PrimaryStatus = "ambiguous"
		decision.Selected = plannerNodeIDs(all)
		return decision, nil
	}
	decision.PrimaryStatus = "clear"
	decision.PrimaryID = primaryLayers[0].NodeIDs[0]
	decision.Selected = []string{decision.PrimaryID}

	for _, verified := range []bool{true, false} {
		remaining := make([]plannerNode, 0, len(all)-1)
		for _, node := range all {
			if node.ID != decision.PrimaryID && node.Verified == verified {
				remaining = append(remaining, node)
			}
		}
		for _, layer := range plannerPreferenceLayers(remaining) {
			decision.CandidateLayers = append(decision.CandidateLayers, layer)
			additions := make([]string, 0, len(layer.NodeIDs))
			for _, candidateID := range layer.NodeIDs {
				witness := ""
				for _, selectedID := range decision.Selected {
					if substitutes != nil && substitutes(selectedID, candidateID) {
						witness = selectedID
						break
					}
				}
				if witness == "" {
					additions = append(additions, candidateID)
				} else {
					decision.Suppressed = append(decision.Suppressed, plannerSuppression{
						CandidateID: candidateID, SelectedID: witness,
					})
				}
			}
			decision.Selected = append(decision.Selected, additions...)
		}
	}
	return decision, nil
}

// plannerPreferenceLayers converts pairwise partial preferences into
// deterministic condensation-DAG layers. Strongly connected preferences stay
// together and are reported as cyclic rather than resolved by input order.
func plannerPreferenceLayers(nodes []plannerNode) []plannerPreferenceLayer {
	if len(nodes) == 0 {
		return nil
	}
	ordered := append([]plannerNode(nil), nodes...)
	sortPlannerNodes(ordered)
	ids := plannerNodeIDs(ordered)
	edges := make(map[string]map[string]bool, len(ids))
	for _, id := range ids {
		edges[id] = make(map[string]bool)
	}
	for leftIndex, left := range ordered {
		for _, right := range ordered[leftIndex+1:] {
			relation := plannerPrimaryRelation(
				plannerTechnicalRelation(left.Technical, right.Technical),
				plannerPresentationRelation(left.Presentation, right.Presentation),
				plannerContextRelation(left.Technical, right.Technical),
			)
			switch relation {
			case plannerLeft:
				edges[left.ID][right.ID] = true
			case plannerRight:
				edges[right.ID][left.ID] = true
			}
		}
	}
	return plannerLayersFromEdges(ids, edges)
}

// plannerLayersFromEdges creates topological layers over strongly connected
// components. It is separate so cycle and ordering invariants can be tested
// without fitting artificial video metadata.
func plannerLayersFromEdges(ids []string, edges map[string]map[string]bool) []plannerPreferenceLayer {
	components, componentFor := plannerStrongComponents(ids, edges)
	componentEdges := make([]map[int]bool, len(components))
	indegree := make([]int, len(components))
	for index := range componentEdges {
		componentEdges[index] = make(map[int]bool)
	}
	for from, targets := range edges {
		fromComponent := componentFor[from]
		for to := range targets {
			toComponent := componentFor[to]
			if fromComponent != toComponent && !componentEdges[fromComponent][toComponent] {
				componentEdges[fromComponent][toComponent] = true
				indegree[toComponent]++
			}
		}
	}
	remaining := make(map[int]bool, len(components))
	for index := range components {
		remaining[index] = true
	}
	var layers []plannerPreferenceLayer
	for len(remaining) > 0 {
		var sources []int
		for index := range remaining {
			if indegree[index] == 0 {
				sources = append(sources, index)
			}
		}
		sort.Slice(sources, func(i, j int) bool { return components[sources[i]][0] < components[sources[j]][0] })
		layer := plannerPreferenceLayer{}
		for _, source := range sources {
			layer.NodeIDs = append(layer.NodeIDs, components[source]...)
			layer.Cyclic = layer.Cyclic || len(components[source]) > 1
		}
		sort.Strings(layer.NodeIDs)
		layers = append(layers, layer)
		for _, source := range sources {
			delete(remaining, source)
			for target := range componentEdges[source] {
				indegree[target]--
			}
		}
	}
	return layers
}

// plannerStrongComponents returns deterministic Kosaraju components and each
// node's component index.
func plannerStrongComponents(ids []string, edges map[string]map[string]bool) ([][]string, map[string]int) {
	orderedIDs := append([]string(nil), ids...)
	sort.Strings(orderedIDs)
	reverse := make(map[string][]string, len(orderedIDs))
	for _, id := range orderedIDs {
		reverse[id] = nil
	}
	for from, targets := range edges {
		for to := range targets {
			reverse[to] = append(reverse[to], from)
		}
	}
	for id := range reverse {
		sort.Strings(reverse[id])
	}
	visited := make(map[string]bool, len(orderedIDs))
	var finish []string
	var visitForward func(string)
	visitForward = func(id string) {
		visited[id] = true
		var targets []string
		for target := range edges[id] {
			targets = append(targets, target)
		}
		sort.Strings(targets)
		for _, target := range targets {
			if !visited[target] {
				visitForward(target)
			}
		}
		finish = append(finish, id)
	}
	for _, id := range orderedIDs {
		if !visited[id] {
			visitForward(id)
		}
	}
	visited = make(map[string]bool, len(orderedIDs))
	var components [][]string
	var visitReverse func(string, *[]string)
	visitReverse = func(id string, component *[]string) {
		visited[id] = true
		*component = append(*component, id)
		for _, source := range reverse[id] {
			if !visited[source] {
				visitReverse(source, component)
			}
		}
	}
	for index := len(finish) - 1; index >= 0; index-- {
		id := finish[index]
		if visited[id] {
			continue
		}
		var component []string
		visitReverse(id, &component)
		sort.Strings(component)
		components = append(components, component)
	}
	sort.Slice(components, func(i, j int) bool { return components[i][0] < components[j][0] })
	componentFor := make(map[string]int, len(orderedIDs))
	for index, component := range components {
		for _, id := range component {
			componentFor[id] = index
		}
	}
	return components, componentFor
}

// sortPlannerNodes establishes deterministic report order only; it does not
// choose quality.
func sortPlannerNodes(nodes []plannerNode) {
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
}

// plannerNodeIDs projects an already ordered node collection.
func plannerNodeIDs(nodes []plannerNode) []string {
	ids := make([]string, len(nodes))
	for index, node := range nodes {
		ids[index] = node.ID
	}
	return ids
}
