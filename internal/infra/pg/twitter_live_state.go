// Live Twitter search storage reuses the exact checklist fence without changing legacy scan semantics.
package pg

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/domain/event"
)

// ResolveTwitterLivePolicy pins enabled or explicitly disabled policy once for an exact natural operation.
// Existing v1, operator and missing-purpose rows never upgrade when configuration changes.
func (p *Pool) ResolveTwitterLivePolicy(ctx context.Context, eventID uuid.UUID, workflowID string, proposed *discoverycontract.TwitterLivePolicy) (*discoverycontract.TwitterLivePolicy, error) {
	if err := validateTwitterAPIStateIdentity(eventID, workflowID, ""); err != nil {
		return nil, err
	}
	if proposed != nil {
		if err := proposed.Validate(); err != nil {
			return nil, err
		}
	}
	tx, err := p.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin live Twitter policy resolution: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	metadata, err := loadTwitterAPIStateMetadata(ctx, tx, eventID, workflowID, true)
	if err != nil {
		return nil, err
	}
	if !metadata.pending {
		return nil, ErrTwitterAPIStateConflict
	}
	// Old-history recovery must not infer a browser/API choice from the null
	// policy of an explicitly disabled or Firefox-bound operation.
	route, _, err := twitterPinnedRoute(metadata.root)
	if err != nil || route.Mode != "" {
		return nil, ErrTwitterRouteConflict
	}
	pinned, present, err := twitterLivePinnedPolicy(metadata.root)
	if err != nil {
		return nil, err
	}
	if present {
		if metadata.live != nil && (pinned == nil || !pinned.Equal(metadata.live.Policy)) {
			return nil, ErrTwitterAPIStateConflict
		}
		return pinned, tx.Commit(ctx)
	}
	if metadata.live != nil {
		return nil, ErrTwitterAPIStateConflict
	}
	var purpose event.DiscoveryPurpose
	var suppressed bool
	if raw, ok := metadata.root["discovery_purpose"]; ok && json.Unmarshal(raw, &purpose) != nil {
		return nil, ErrTwitterAPIStateConflict
	}
	if !purpose.Valid() {
		return nil, ErrTwitterAPIStateConflict
	}
	if raw, ok := metadata.root["suppress_discovery"]; ok && json.Unmarshal(raw, &suppressed) != nil {
		return nil, ErrTwitterAPIStateConflict
	}
	completed, err := twitterAPIStateCounter(metadata.root, "attempts_completed")
	if err != nil {
		return nil, err
	}
	unavailable, err := twitterAPIStateCounter(metadata.root, "unavailable_attempts")
	if err != nil {
		return nil, err
	}
	if metadata.state == nil && purpose == event.DiscoveryPurposeNaturalLive && !suppressed && completed == 0 && unavailable == 0 {
		if proposed != nil {
			policy := proposed.Clone()
			pinned = &policy
		}
	}
	encoded, err := json.Marshal(pinned)
	if err != nil {
		return nil, fmt.Errorf("encode live Twitter policy")
	}
	if _, err := tx.Exec(ctx, `UPDATE event_downstream_workflows
		SET metadata=jsonb_set(COALESCE(metadata,'{}'::jsonb),'{twitter_live_policy}',$3::jsonb,true)
		WHERE event_id=$1 AND workflow_type='discovery' AND workflow_id=$2 AND completed_at IS NULL`, eventID, workflowID, encoded); err != nil {
		return nil, fmt.Errorf("pin live Twitter policy: %w", err)
	}
	return pinned, tx.Commit(ctx)
}

// twitterLivePinnedPolicy distinguishes an absent decision from an explicit disabled null.
func twitterLivePinnedPolicy(root map[string]json.RawMessage) (*discoverycontract.TwitterLivePolicy, bool, error) {
	raw, present := root["twitter_live_policy"]
	if !present || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, present, nil
	}
	var policy discoverycontract.TwitterLivePolicy
	if json.Unmarshal(raw, &policy) != nil || policy.Validate() != nil {
		return nil, true, ErrTwitterAPIStateConflict
	}
	return &policy, true, nil
}

// validateTwitterLivePinnedPolicy refuses inconsistent policy copies before restoring or changing paid work.
func validateTwitterLivePinnedPolicy(metadata twitterAPIStateMetadata) error {
	if metadata.live == nil {
		return nil
	}
	pinned, present, err := twitterLivePinnedPolicy(metadata.root)
	if err != nil || !present || pinned == nil || !pinned.Equal(metadata.live.Policy) {
		return ErrTwitterAPIStateConflict
	}
	return nil
}

// LoadTwitterLiveSearch reads v2 while allowing the version-aware recovery caller to retain a v1 lane.
func (p *Pool) LoadTwitterLiveSearch(ctx context.Context, eventID uuid.UUID, workflowID string) (*discoverycontract.TwitterLiveSearchState, error) {
	if err := validateTwitterAPIStateIdentity(eventID, workflowID, ""); err != nil {
		return nil, err
	}
	metadata, err := loadTwitterAPIStateMetadata(ctx, p, eventID, workflowID, false)
	if err != nil {
		return nil, err
	}
	if err := validateTwitterLivePinnedPolicy(metadata); err != nil {
		return nil, err
	}
	return metadata.live, nil
}

// StartTwitterLiveSearch creates a pinned v2 operation or fences its replacement owner without replaying paid work.
func (p *Pool) StartTwitterLiveSearch(ctx context.Context, eventID uuid.UUID, workflowID, runID string, initial discoverycontract.TwitterLiveSearchState) (discoverycontract.TwitterLiveSearchState, error) {
	var zero discoverycontract.TwitterLiveSearchState
	if err := validateTwitterAPIStateIdentity(eventID, workflowID, runID); err != nil || runID == "" {
		return zero, ErrTwitterAPIStateConflict
	}
	tx, err := p.Begin(ctx)
	if err != nil {
		return zero, fmt.Errorf("begin live Twitter ownership: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	metadata, err := loadTwitterAPIStateMetadata(ctx, tx, eventID, workflowID, true)
	if err != nil {
		return zero, err
	}
	if !metadata.pending || metadata.state != nil {
		return zero, ErrTwitterAPIStateConflict
	}
	route, _, err := twitterPinnedRoute(metadata.root)
	if err != nil || (route.Mode != "" && (route.Mode != discoverycontract.TwitterAPI || route.Provider != initial.Policy.Provider.Effective())) {
		return zero, ErrTwitterRouteConflict
	}
	if err := validateTwitterLivePinnedPolicy(metadata); err != nil {
		return zero, err
	}
	var next discoverycontract.TwitterLiveSearchState
	var revision int64
	var owner string
	if metadata.live == nil {
		pinned, present, err := twitterLivePinnedPolicy(metadata.root)
		if err != nil || !present || pinned == nil || !pinned.Equal(initial.Policy) || initial.Revision != 0 || initial.OwnerRunID != "" {
			return zero, ErrTwitterAPIStateConflict
		}
		var purpose event.DiscoveryPurpose
		if json.Unmarshal(metadata.root["discovery_purpose"], &purpose) != nil || purpose != event.DiscoveryPurposeNaturalLive {
			return zero, ErrTwitterAPIStateConflict
		}
		var now time.Time
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
			return zero, fmt.Errorf("read live Twitter activation time: %w", err)
		}
		next, err = discoverycontract.NewTwitterLiveSearch(initial.AccountID, initial.BaseQuery, initial.EarliestTweetAt, now.UTC(), initial.Policy)
		if err != nil {
			return zero, err
		}
		next.OwnerRunID = runID
	} else {
		current := *metadata.live
		if current.AccountID != initial.AccountID || !current.EarliestTweetAt.Equal(initial.EarliestTweetAt) ||
			current.Policy.Provider.Effective() != initial.Policy.Provider.Effective() {
			return zero, ErrTwitterAPIStateConflict
		}
		if current.OwnerRunID == runID {
			return current, tx.Commit(ctx)
		}
		if current.Revision == math.MaxInt64 || current.OwnerRunID != initial.OwnerRunID || current.Revision != initial.Revision {
			return zero, ErrTwitterAPIStateConflict
		}
		next, revision, owner = current.Clone(), current.Revision, current.OwnerRunID
		next.Revision++
		next.OwnerRunID = runID
		if current.RequestInFlight {
			var now time.Time
			if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
				return zero, fmt.Errorf("read live Twitter recovery time: %w", err)
			}
			next.RecordFailure("uncertain_request", true, now.UTC())
		}
	}
	if err := validateTwitterLiveSearchState(next, eventID); err != nil {
		return zero, err
	}
	if err := validateTwitterSearchFixedFloor(metadata.root, next.EarliestTweetAt); err != nil {
		return zero, err
	}
	if err := writeTwitterLiveState(ctx, tx, eventID, workflowID, metadata, revision, owner, next); err != nil {
		return zero, err
	}
	if err := tx.Commit(ctx); err != nil {
		return zero, fmt.Errorf("commit live Twitter ownership: %w", err)
	}
	return next, nil
}

// SaveTwitterLiveSearch retries an identical checkpoint without resetting windows or spent requests.
func (p *Pool) SaveTwitterLiveSearch(ctx context.Context, eventID uuid.UUID, workflowID, runID string, expectedRevision int64, next discoverycontract.TwitterLiveSearchState) (discoverycontract.TwitterLiveSearchState, error) {
	return p.saveTwitterLiveSearch(ctx, eventID, workflowID, runID, expectedRevision, next, true)
}

// ReserveTwitterLivePage grants HTTP permission only for the first newly committed reservation.
func (p *Pool) ReserveTwitterLivePage(ctx context.Context, eventID uuid.UUID, workflowID, runID string, expectedRevision int64, next discoverycontract.TwitterLiveSearchState) (discoverycontract.TwitterLiveSearchState, error) {
	return p.saveTwitterLiveSearch(ctx, eventID, workflowID, runID, expectedRevision, next, false)
}

// saveTwitterLiveSearch shares exact owner/revision checks without treating a reservation retry as another send.
func (p *Pool) saveTwitterLiveSearch(ctx context.Context, eventID uuid.UUID, workflowID, runID string, expectedRevision int64, next discoverycontract.TwitterLiveSearchState, allowIdempotent bool) (discoverycontract.TwitterLiveSearchState, error) {
	var zero discoverycontract.TwitterLiveSearchState
	if err := validateTwitterAPIStateIdentity(eventID, workflowID, runID); err != nil || runID == "" || expectedRevision < 1 || expectedRevision == math.MaxInt64 || next.Revision != expectedRevision+1 || next.OwnerRunID != runID {
		return zero, ErrTwitterAPIStateConflict
	}
	if err := validateTwitterLiveSearchState(next, eventID); err != nil {
		return zero, err
	}
	tx, err := p.Begin(ctx)
	if err != nil {
		return zero, fmt.Errorf("begin live Twitter checkpoint: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	metadata, err := loadTwitterAPIStateMetadata(ctx, tx, eventID, workflowID, true)
	if err != nil {
		return zero, err
	}
	current := metadata.live
	if !metadata.pending || current == nil || current.OwnerRunID != runID {
		return zero, ErrTwitterAPIStateConflict
	}
	if err := validateTwitterLivePinnedPolicy(metadata); err != nil {
		return zero, err
	}
	if err := validateTwitterSearchFixedFloor(metadata.root, next.EarliestTweetAt); err != nil {
		return zero, err
	}
	if allowIdempotent && current.Revision == next.Revision && equalTwitterLiveState(*current, next) {
		return next, nil
	}
	if allowIdempotent && next.RequestsMade != current.RequestsMade {
		return zero, ErrTwitterAPIStateConflict
	}
	if !allowIdempotent && (current.RequestInFlight || current.Receipt != nil || !next.RequestInFlight ||
		next.RequestsMade != current.RequestsMade+1 || next.LastRequestRevision != current.Revision) {
		return zero, ErrTwitterAPIStateConflict
	}
	if current.Revision != expectedRevision {
		return zero, ErrTwitterAPIStateConflict
	}
	if !allowIdempotent && next.NeedsESPNCheck() {
		verified, err := hasVerifiedESPNClip(ctx, tx, eventID, next.ActiveWindow().DueAt)
		if err != nil {
			return zero, err
		}
		// The caller may reuse its proposed state after a lost acknowledgement.
		next = next.Clone()
		if err := next.ResolveESPNCutoff(verified); err != nil {
			return zero, err
		}
	}
	if !discoverycontract.MonotonicTwitterLiveState(*current, next) {
		return zero, ErrTwitterAPIStateConflict
	}
	if err := writeTwitterLiveState(ctx, tx, eventID, workflowID, metadata, expectedRevision, runID, next); err != nil {
		return zero, err
	}
	if err := tx.Commit(ctx); err != nil {
		return zero, fmt.Errorf("commit live Twitter checkpoint: %w", err)
	}
	return next, nil
}

// hasVerifiedESPNClip follows the observed bytes, never the dHash winner. As in
// loadSelectionTx, a share's original verdict wins; a never-public variant uses
// its earliest acceptance. A delayed reservation cannot count late arrivals.
func hasVerifiedESPNClip(ctx context.Context, tx pgx.Tx, eventID uuid.UUID, due time.Time) (bool, error) {
	var verified bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM event_search_candidates c
			JOIN video_assets a ON a.id=c.observed_asset_id AND a.event_id=c.event_id
			LEFT JOIN video_shares sh ON sh.asset_id=a.id
			WHERE c.event_id=$1 AND c.source_ref->>'source'='espn'
			  AND c.outcome_class IN ('promoted','duplicate','superseded') AND c.outcome_at < $2
			  AND a.width=1920 AND a.height=1080 AND a.object_reclaimed_at IS NULL
			  AND sh.state IS DISTINCT FROM 'removed'
			  AND COALESCE(sh.timestamp_verified, (
				SELECT v.evidence#>>'{evaluation,Outcome}'='verified'
				FROM video_asset_validations v WHERE v.event_id=c.event_id AND v.asset_id=a.id
				ORDER BY v.recorded_at,v.id LIMIT 1
			  ))
		)`, eventID, due).Scan(&verified)
	if err != nil {
		return false, fmt.Errorf("check ESPN evidence for Twitter final reservation: %w", err)
	}
	return verified, nil
}

// writeTwitterLiveState changes only the source lane; v1 root scan counters retain their original meaning.
func writeTwitterLiveState(ctx context.Context, tx pgx.Tx, eventID uuid.UUID, workflowID string, metadata twitterAPIStateMetadata, expectedRevision int64, expectedOwner string, state discoverycontract.TwitterLiveSearchState) error {
	encoded, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("encode live Twitter checkpoint")
	}
	return writeTwitterAPILane(ctx, tx, eventID, workflowID, metadata, expectedRevision, expectedOwner, encoded)
}

// validateTwitterLiveSearchState binds retained candidate parents as well as the pure source-state contract.
func validateTwitterLiveSearchState(state discoverycontract.TwitterLiveSearchState, eventID uuid.UUID) error {
	if err := state.Validate(); err != nil {
		return err
	}
	if state.Receipt != nil {
		for _, candidate := range state.Receipt.Page.Candidates {
			if candidate.EventID != eventID {
				return fmt.Errorf("live Twitter receipt candidate has another parent event")
			}
		}
	}
	return nil
}

// equalTwitterLiveState compares a committed retry without relying on JSONB key order.
func equalTwitterLiveState(current, next discoverycontract.TwitterLiveSearchState) bool {
	left, leftErr := json.Marshal(current)
	right, rightErr := json.Marshal(next)
	return leftErr == nil && rightErr == nil && bytes.Equal(left, right)
}
