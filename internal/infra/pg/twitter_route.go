// Twitter routes bind one acquisition owner and its live-policy decision under the existing checklist lock.
package pg

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/domain/event"
)

// ErrTwitterRouteConflict refuses ambiguous legacy ownership and contradictory route evidence.
var ErrTwitterRouteConflict = errors.New("twitter discovery route conflict")

// ResolveTwitterRoute binds enrolled operations once, or restores proven API ownership.
// Configuration changes never replace a bound route or policy. A null legacy live
// policy is not route evidence; absent enrollment cannot establish fresh work.
func (p *Pool) ResolveTwitterRoute(ctx context.Context, eventID uuid.UUID, workflowID string, proposed discoverycontract.TwitterRoute, policy *discoverycontract.TwitterLivePolicy, replay discoverycontract.ReplaySearchSource) (discoverycontract.TwitterRoute, *discoverycontract.TwitterLivePolicy, bool, error) {
	var zero discoverycontract.TwitterRoute
	if err := validateTwitterAPIStateIdentity(eventID, workflowID, ""); err != nil {
		return zero, nil, false, err
	}
	if proposed.Validate() != nil || !replay.Valid() || (policy != nil && policy.Validate() != nil) {
		return zero, nil, false, ErrTwitterRouteConflict
	}
	tx, err := p.Begin(ctx)
	if err != nil {
		return zero, nil, false, fmt.Errorf("begin Twitter route resolution: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	metadata, err := loadTwitterAPIStateMetadata(ctx, tx, eventID, workflowID, true)
	if err != nil {
		return zero, nil, false, err
	}
	if !metadata.pending {
		return zero, nil, false, ErrTwitterRouteConflict
	}
	prepared, suppressed, err := twitterRouteReplay(metadata.root, eventID, workflowID, replay)
	if err != nil {
		return zero, nil, false, err
	}
	pinned, policyPresent, err := twitterLivePinnedPolicy(metadata.root)
	if err != nil {
		return zero, nil, false, err
	}
	evidence, err := twitterRouteAPIEvidence(metadata, pinned, policyPresent)
	if err != nil {
		return zero, nil, false, err
	}
	stored, enrolled, err := twitterPinnedRoute(metadata.root)
	if err != nil {
		return zero, nil, false, err
	}
	if stored.Mode != "" {
		if !policyPresent || !twitterRouteAgrees(stored, evidence, pinned, suppressed, prepared) {
			return zero, nil, false, ErrTwitterRouteConflict
		}
		return stored, pinned, suppressed, tx.Commit(ctx)
	}

	selected := proposed
	switch {
	case suppressed:
		selected = discoverycontract.TwitterRoute{Version: discoverycontract.TwitterRouteVersion, Mode: discoverycontract.TwitterDisabled}
	case evidence != "":
		selected = discoverycontract.TwitterRoute{Version: discoverycontract.TwitterRouteVersion, Mode: discoverycontract.TwitterAPI, Provider: evidence}
	case prepared:
		// The prepared override grants IO, never a switch to another API vendor.
		if proposed.Mode == discoverycontract.TwitterAPI && proposed.Provider != discoverycontract.TwitterProviderIO {
			return zero, nil, false, ErrTwitterRouteConflict
		}
		selected = discoverycontract.TwitterRoute{Version: discoverycontract.TwitterRouteVersion, Mode: discoverycontract.TwitterAPI, Provider: discoverycontract.TwitterProviderIO}
	case !enrolled || !twitterRouteFresh(metadata.root, policyPresent):
		return zero, nil, false, ErrTwitterRouteConflict
	}
	if !policyPresent {
		var purpose event.DiscoveryPurpose
		if raw, ok := metadata.root["discovery_purpose"]; ok && json.Unmarshal(raw, &purpose) != nil {
			return zero, nil, false, ErrTwitterRouteConflict
		}
		if !purpose.Valid() {
			return zero, nil, false, ErrTwitterRouteConflict
		}
		if selected.Mode == discoverycontract.TwitterAPI && evidence == "" && !prepared && !suppressed && purpose == event.DiscoveryPurposeNaturalLive && policy != nil {
			cloned := policy.Clone()
			pinned = &cloned
		}
	}
	if !twitterRouteAgrees(selected, evidence, pinned, suppressed, prepared) {
		return zero, nil, false, ErrTwitterRouteConflict
	}
	routeJSON, err := json.Marshal(selected)
	if err != nil {
		return zero, nil, false, fmt.Errorf("encode Twitter route: %w", err)
	}
	policyJSON, err := json.Marshal(pinned)
	if err != nil {
		return zero, nil, false, fmt.Errorf("encode Twitter route policy: %w", err)
	}
	_, err = tx.Exec(ctx, `UPDATE event_downstream_workflows
		SET metadata=jsonb_set(jsonb_set(COALESCE(metadata,'{}'::jsonb),'{twitter_route}',$3::jsonb,true),'{twitter_live_policy}',$4::jsonb,true)
		WHERE event_id=$1 AND workflow_type='discovery' AND workflow_id=$2 AND completed_at IS NULL`, eventID, workflowID, routeJSON, policyJSON)
	if err != nil {
		return zero, nil, false, fmt.Errorf("pin Twitter route and policy: %w", err)
	}
	return selected, pinned, suppressed, tx.Commit(ctx)
}

// twitterPinnedRoute accepts only the deliberate version-only enrollment or a valid bound route.
func twitterPinnedRoute(root map[string]json.RawMessage) (discoverycontract.TwitterRoute, bool, error) {
	var route discoverycontract.TwitterRoute
	raw, present := root["twitter_route"]
	ended, marked := root["browser_search_ended"]
	if marked && (!present || !bytes.Equal(ended, []byte("true"))) {
		return route, present, ErrTwitterRouteConflict
	}
	if !present {
		return route, false, nil
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil || json.Unmarshal(raw, &route) != nil || route.Version != discoverycontract.TwitterRouteVersion {
		return route, true, ErrTwitterRouteConflict
	}
	if marked && route.Mode != discoverycontract.TwitterFirefox {
		return route, true, ErrTwitterRouteConflict
	}
	if route.Mode == "" {
		if len(fields) != 1 {
			return route, true, ErrTwitterRouteConflict
		}
	} else if route.Validate() != nil {
		return route, true, ErrTwitterRouteConflict
	}
	if provider, present := fields["provider"]; present && (bytes.Equal(bytes.TrimSpace(provider), []byte("null")) || route.Provider == "") {
		return route, true, ErrTwitterRouteConflict
	}
	return route, true, nil
}

// twitterRouteAPIEvidence recognizes only durable protocols or a non-null pinned live policy.
func twitterRouteAPIEvidence(metadata twitterAPIStateMetadata, policy *discoverycontract.TwitterLivePolicy, present bool) (discoverycontract.TwitterProvider, error) {
	if metadata.live != nil {
		if !present || policy == nil || !policy.Equal(metadata.live.Policy) {
			return "", ErrTwitterRouteConflict
		}
		return metadata.live.Policy.Provider.Effective(), nil
	}
	if metadata.state != nil {
		if policy != nil {
			return "", ErrTwitterRouteConflict
		}
		return discoverycontract.TwitterProviderIO, nil
	}
	if policy != nil {
		return policy.Provider.Effective(), nil
	}
	return "", nil
}

// twitterRouteAgrees rejects corrupted pins without treating current worker configuration as ownership evidence.
func twitterRouteAgrees(route discoverycontract.TwitterRoute, evidence discoverycontract.TwitterProvider, policy *discoverycontract.TwitterLivePolicy, suppressed, prepared bool) bool {
	if route.Validate() != nil || (suppressed && route.Mode != discoverycontract.TwitterDisabled) ||
		(prepared && (route.Mode != discoverycontract.TwitterAPI || route.Provider != discoverycontract.TwitterProviderIO || policy != nil)) ||
		(evidence != "" && (route.Mode != discoverycontract.TwitterAPI || route.Provider != evidence)) {
		return false
	}
	if route.Mode != discoverycontract.TwitterAPI {
		return policy == nil
	}
	if policy == nil {
		return route.Provider == discoverycontract.TwitterProviderIO
	}
	return route.Provider == policy.Provider.Effective()
}

// twitterRouteFresh refuses new enrollment that old-mode recovery has already touched.
func twitterRouteFresh(root map[string]json.RawMessage, policyPresent bool) bool {
	if policyPresent {
		return false
	}
	for _, key := range []string{"search_window", "last_search_state", "last_search_evidence"} {
		if _, present := root[key]; present {
			return false
		}
	}
	for _, key := range []string{"attempts_completed", "unavailable_attempts"} {
		value, err := twitterAPIStateCounter(root, key)
		if err != nil || value != 0 {
			return false
		}
	}
	return true
}

// twitterRouteReplay checks prepared authorization before any route can be restored or selected.
func twitterRouteReplay(root map[string]json.RawMessage, eventID uuid.UUID, workflowID string, replay discoverycontract.ReplaySearchSource) (bool, bool, error) {
	var suppressed bool
	if raw, ok := root["suppress_discovery"]; ok {
		var value *bool
		if json.Unmarshal(raw, &value) != nil || value == nil {
			return false, false, ErrTwitterRouteConflict
		}
		suppressed = *value
	}
	var kind string
	if raw, ok := root["replay_kind"]; ok && (bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, &kind) != nil || kind == "") {
		return false, false, ErrTwitterRouteConflict
	}
	if kind == eventReplayKind {
		raw, err := json.Marshal(root)
		if err != nil {
			return false, false, ErrTwitterRouteConflict
		}
		metadata, err := decodeEventReplayMetadata(raw)
		if err != nil || metadata.SearchSource != replay || metadata.validateIdentity(EventReplayRequest{EventID: eventID, WorkflowID: workflowID, Operation: metadata.Operation, Mode: metadata.Mode, SearchSource: replay}) != nil {
			return false, false, ErrTwitterRouteConflict
		}
		return replay != discoverycontract.ReplaySearchSourceConfigured, suppressed || !metadata.Mode.Searches(), nil
	}
	if replay != discoverycontract.ReplaySearchSourceConfigured {
		return false, false, ErrTwitterRouteConflict
	}
	if raw, ok := root["replay_search_source"]; ok && (!bytes.Equal(raw, []byte(`""`))) {
		return false, false, ErrTwitterRouteConflict
	}
	// The dedicated candidate replay store permits caller-defined repair kinds.
	// All of those identities own processing only, including historical rows.
	return false, suppressed || kind != "", nil
}
