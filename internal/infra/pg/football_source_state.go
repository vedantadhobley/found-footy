// Latest source-state reads validate evidence versions and evaluate leases using database time, never a persisted ready flag alone.
package pg

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// sourceObservation is versioned because normalized evidence can outlive a worker release.
type sourceObservation struct {
	Version     int                  `json:"version"`
	Observation football.Observation `json:"observation"`
}

// sourceQuerier lets reads share the pool and the already-fenced transaction.
type sourceQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// CurrentSourceState returns diagnostic last-good facts but never expired readiness.
func (r *FootballSourceRepo) CurrentSourceState(ctx context.Context, fixtureID int64) (football.SourceState, error) {
	state, live, _, err := loadSourceState(ctx, r.pool, fixtureID)
	if !live {
		state.State = football.AcquisitionUnavailable
	}
	return state, err
}

// loadSourceState returns raw state only to guarded internal operations; callers must honor the separate live result.
func loadSourceState(ctx context.Context, q sourceQuerier, fixtureID int64) (football.SourceState, bool, []byte, error) {
	var state football.SourceState
	var sessionID *uuid.UUID
	var received *time.Time
	var snapshot, hash []byte
	var live bool
	state.Fence.Authority.FixtureID = fixtureID
	err := q.QueryRow(ctx, `SELECT a.authority_epoch,a.source,a.external_id,
		s.session_generation,s.session_id,s.lease_until,s.readiness,s.continuity,s.delivery_ordinal,
		s.wire_mid,s.checkpoint_mid,s.revision,s.baseline,s.received_at,s.wire_received_at,
		s.normalized_observation,s.delivery_hash,COALESCE(s.lease_until>clock_timestamp(),false) AND r.is_current,s.destructive_allowed,
		s.retry_not_before,s.access_refused,s.last_failure,s.terminal_since
		FROM fixture_source_state s JOIN fixture_source_authorities a USING(fixture_id,authority_epoch)
		JOIN fixture_source_refs r ON r.fixture_id=a.fixture_id AND r.source=a.source AND r.external_id=a.external_id
		WHERE s.fixture_id=$1`, fixtureID).Scan(
		&state.Fence.Authority.Epoch, &state.Fence.Authority.Match.Source, &state.Fence.Authority.Match.ID,
		&state.Fence.Generation, &sessionID, &state.LeaseUntil, &state.State, &state.Continuity, &state.Ordinal,
		&state.WireMID, &state.CheckpointMID, &state.Revision, &state.Baseline, &received, &state.WireReceivedAt,
		&snapshot, &hash, &live, &state.DestructiveAllowed,
		&state.RetryNotBefore, &state.AccessRefused, &state.LastFailure, &state.TerminalSince)
	if errors.Is(err, pgx.ErrNoRows) {
		return state, false, nil, football.ErrSourceNotFound
	}
	if err != nil {
		return state, false, nil, err
	}
	if sessionID != nil {
		state.Fence.SessionID = *sessionID
	}
	if received != nil {
		state.ReceivedAt = *received
	}
	if len(snapshot) > 0 {
		var envelope sourceObservation
		if json.Unmarshal(snapshot, &envelope) != nil || envelope.Version != 1 || envelope.Observation.Validate() != nil || envelope.Observation.Match.Ref != state.Fence.Authority.Match {
			return state, false, nil, football.ErrInvalidObservation
		}
		state.Observation = &envelope.Observation
	}
	return state, live, hash, nil
}
