// Browser demand belongs to one discovery operation, independently of candidate processing.
package pg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// BrowserDemand observes provisional warmth and its handoff in one snapshot.
// Only the natural owner can be warm before discovery; a replay must first
// bind its own route, even if the original event still has a positive vote.
func (r *EventRepo) BrowserDemand(ctx context.Context, owner discovery.BrowserOwner) (bool, error) {
	if err := owner.Validate(); err != nil {
		return false, err
	}
	var registered, pending, warm, native bool
	var raw, episode []byte
	var ref football.OccurrenceRef
	err := r.pool.QueryRow(ctx, `
		SELECT d.workflow_id IS NOT NULL, d.completed_at IS NULL, d.metadata,
		       f.state='active' AND NULLIF(btrim(e.player_name),'') IS NOT NULL AND
		       CASE WHEN e.source_occurrence_id IS NULL THEN e.debounce_count>0
		            ELSE NOT e.downstream_triggered AND o.id IS NOT NULL END
		       AND NOT EXISTS (SELECT 1 FROM event_downstream_workflows other
		                       WHERE other.event_id=e.id AND other.workflow_type='discovery'),
		       e.source_occurrence_id IS NOT NULL, o.evidence,
		       COALESCE(o.source,''), COALESCE(o.external_match_id,''), COALESCE(o.play_id,'')
		FROM events e JOIN fixtures f ON f.id=e.fixture_id
		LEFT JOIN source_occurrences o ON o.id=e.source_occurrence_id
		    AND o.current_event_id=e.id AND o.current_generation=e.source_generation
		LEFT JOIN event_downstream_workflows d ON d.event_id=e.id
		    AND d.workflow_type='discovery' AND d.workflow_id=$2
		WHERE e.id=$1 AND NOT e.removed`, owner.EventID, owner.WorkflowID).Scan(
		&registered, &pending, &raw, &warm, &native, &episode, &ref.Match.Source, &ref.Match.ID, &ref.PlayID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read browser demand: %w", err)
	}
	natural := owner == discovery.NaturalBrowserOwner(owner.EventID)
	if !registered {
		if !natural || !warm {
			return false, nil
		}
		if !native {
			return true, nil
		}
		evidence, err := decodeIncidentEvidence(episode)
		if err != nil || evidence == nil {
			return false, err
		}
		if evidence.Ref != ref {
			return false, football.ErrInvalidStability
		}
		return evidence.State == football.EvidencePresent && evidence.Since != nil, nil
	}
	if !pending {
		return false, nil
	}
	state, err := browserChecklist(raw, owner)
	if err != nil {
		return false, err
	}
	return state.provisional || (state.firefox && !state.ended), nil
}

// browserState separates permission to retain a warm browser from permission to dispatch.
type browserState struct {
	provisional bool
	firefox     bool
	ended       bool
	root        map[string]json.RawMessage
}

// browserChecklist verifies the same route, policy and replay evidence used at binding.
func browserChecklist(raw []byte, owner discovery.BrowserOwner) (browserState, error) {
	var out browserState
	meta, err := decodeTwitterAPIStateMetadata(raw, owner.EventID, true)
	if err != nil {
		return out, err
	}
	route, enrolled, err := twitterPinnedRoute(meta.root)
	if err != nil || !enrolled {
		return out, err
	}
	var source discovery.ReplaySearchSource
	if value, ok := meta.root["replay_search_source"]; ok && json.Unmarshal(value, &source) != nil {
		return out, ErrTwitterRouteConflict
	}
	prepared, suppressed, err := twitterRouteReplay(meta.root, owner.EventID, owner.WorkflowID, source)
	if err != nil {
		return out, err
	}
	policy, present, err := twitterLivePinnedPolicy(meta.root)
	if err != nil {
		return out, err
	}
	evidence, err := twitterRouteAPIEvidence(meta, policy, present)
	if err != nil {
		return out, err
	}
	if route.Mode == "" {
		var purpose event.DiscoveryPurpose
		if value, ok := meta.root["discovery_purpose"]; ok && (json.Unmarshal(value, &purpose) != nil || !purpose.Valid()) {
			return out, ErrTwitterRouteConflict
		}
		out.provisional = owner == discovery.NaturalBrowserOwner(owner.EventID) && !prepared && !suppressed &&
			purpose != event.DiscoveryPurposeOperator && evidence == "" && twitterRouteFresh(meta.root, present)
		return out, nil
	}
	if !present || !twitterRouteAgrees(route, evidence, policy, suppressed, prepared) {
		return out, ErrTwitterRouteConflict
	}
	out.firefox = route.Mode == discovery.TwitterFirefox
	_, out.ended = meta.root["browser_search_ended"]
	out.root = meta.root
	return out, nil
}

// loadBrowserSearch requires a bound pending Firefox operation, not just pre-confirmation warmth.
func loadBrowserSearch(ctx context.Context, db twitterAPIStateReader, owner discovery.BrowserOwner, lock bool) (browserState, error) {
	if err := owner.Validate(); err != nil {
		return browserState{}, err
	}
	query := `SELECT d.metadata FROM event_downstream_workflows d JOIN events e ON e.id=d.event_id
		WHERE d.event_id=$1 AND d.workflow_type='discovery' AND d.workflow_id=$2
		  AND d.completed_at IS NULL AND NOT e.removed`
	if lock {
		query += " FOR UPDATE OF d"
	}
	var raw []byte
	if err := db.QueryRow(ctx, query, owner.EventID, owner.WorkflowID).Scan(&raw); err != nil {
		return browserState{}, fmt.Errorf("read browser search: %w", err)
	}
	state, err := browserChecklist(raw, owner)
	if err != nil {
		return browserState{}, err
	}
	if !state.firefox {
		return browserState{}, ErrTwitterRouteConflict
	}
	return state, nil
}

// BrowserSearchEnded is the dispatch and recovery check, stricter than the reaper's keep predicate.
func (p *Pool) BrowserSearchEnded(ctx context.Context, owner discovery.BrowserOwner) (bool, error) {
	state, err := loadBrowserSearch(ctx, p, owner, false)
	return state.ended, err
}

// EndBrowserSearch fences delayed results with the last durable counter pair.
// A lost response can repeat the same end, never reset it or close the checklist.
func (p *Pool) EndBrowserSearch(ctx context.Context, owner discovery.BrowserOwner, attempts, unavailable int) error {
	tx, err := p.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin browser search end: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// VAR, candidate writes and browser close all serialize on the event
	// before acquiring either the checklist or individual candidate rows.
	removed, err := lockCandidateEvent(ctx, tx, owner.EventID, 0)
	if err != nil {
		return err
	}
	if removed {
		return ErrTwitterRouteConflict
	}
	state, err := loadBrowserSearch(ctx, tx, owner, true)
	if err != nil {
		return err
	}
	completed, err := twitterAPIStateCounter(state.root, "attempts_completed")
	if err != nil || completed != attempts {
		return ErrTwitterRouteConflict
	}
	failed, err := twitterAPIStateCounter(state.root, "unavailable_attempts")
	if err != nil || failed != unavailable {
		return ErrTwitterRouteConflict
	}
	if !state.ended {
		// Only unfulfilled sightings for this operation close here. Upgraded
		// files, legacy downloads, ESPN and vision may still be in flight.
		_, err := tx.Exec(ctx, `UPDATE event_search_candidates
			SET outcome_class='rejected', reject_reason='no_public_mp4', outcome_at=now(),
			    outcome_detail=NULL
			WHERE event_id=$1 AND outcome_class='pending' AND source_ref IS NULL
			  AND vision_processing IS NULL AND vision_observation_id IS NULL
			  AND outcome_detail->>'browser_wait'=$2
			  AND video_page_url ~ '^https://x[.]com/i/status/[1-9][0-9]{17,21}$'`,
			owner.EventID, owner.WorkflowID)
		if err != nil {
			return fmt.Errorf("close unresolved browser observations: %w", err)
		}
		_, err = tx.Exec(ctx, `UPDATE event_downstream_workflows
			SET metadata=jsonb_set(metadata,'{browser_search_ended}','true'::jsonb)
			WHERE event_id=$1 AND workflow_type='discovery' AND workflow_id=$2`, owner.EventID, owner.WorkflowID)
		if err != nil {
			return fmt.Errorf("end browser search: %w", err)
		}
	}
	return tx.Commit(ctx)
}
