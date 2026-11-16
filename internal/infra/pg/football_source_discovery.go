// Native discovery reads current eligible canonical work without replaying stale reconciliation outputs.
package pg

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// NativeSourceDiscoveryEvent reloads one canonical event under the current
// source/session boundary. Nil means that its original discovery work is no
// longer eligible; source ownership/readiness failures return ErrSourceFence.
// The caller must release this transaction before its Temporal start RPC.
func (r *FootballSourceRepo) NativeSourceDiscoveryEvent(ctx context.Context, authority football.SourceAuthority, sessionID, eventID uuid.UUID) (*event.Event, error) {
	if authority.Match.Source != football.SourceESPN || sessionID == uuid.Nil || eventID == uuid.Nil {
		return nil, football.ErrSourceFence
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockSourceAuthority(ctx, tx, authority); err != nil {
		return nil, err
	}
	state, live, _, err := loadSourceState(ctx, tx, authority.FixtureID)
	if err != nil {
		return nil, err
	}
	if !live || state.Fence.Authority != authority || state.Fence.SessionID != sessionID || state.State != football.AcquisitionReady || state.Observation == nil {
		return nil, football.ErrSourceFence
	}
	current, err := scanEvent(tx.QueryRow(ctx, `SELECT `+eventColumns+` FROM events WHERE id=$1 AND fixture_id=$2 FOR UPDATE`, eventID, authority.FixtureID))
	if errors.Is(err, event.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if current.Native == nil || current.Removed || !current.DownstreamTriggered || !current.Player.Searchable() {
		return nil, nil
	}
	var eligible bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM source_occurrences o
		WHERE o.id=$1 AND o.fixture_id=$2 AND o.source=$3 AND o.external_match_id=$4
		AND o.current_event_id=$5 AND o.current_generation=$6
		AND EXISTS(SELECT 1 FROM fixtures f WHERE f.id=$2 AND f.state='active')
		AND EXISTS(SELECT 1 FROM event_downstream_workflows d WHERE d.event_id=$5
		AND d.workflow_type='discovery' AND d.workflow_id=$7 AND d.completed_at IS NULL))`,
		current.Native.OccurrenceID, authority.FixtureID, authority.Match.Source, authority.Match.ID,
		current.ID, current.Native.Generation, nativeEventWorkflowID(current.ID)).Scan(&eligible); err != nil {
		return nil, err
	}
	if !eligible {
		return nil, nil
	}
	if err := checkNativeReconcileFence(ctx, tx, state); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return current, nil
}

// NativeSourceCleanupEventIDs recovers committed removals under an immutable
// historical authority even when its reader expired or ownership moved. Event
// UUIDs never revive; these IDs remain safe for idempotent teardown forever.
func (r *FootballSourceRepo) NativeSourceCleanupEventIDs(ctx context.Context, authority football.SourceAuthority) ([]uuid.UUID, error) {
	if !authority.ValidBinding() || authority.Epoch < 1 || authority.Match.Source != football.SourceESPN {
		return nil, football.ErrSourceFence
	}
	var exists bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM fixture_source_authorities a
		JOIN fixture_source_refs r ON r.fixture_id=a.fixture_id AND r.source=a.source AND r.external_id=a.external_id
		WHERE a.fixture_id=$1 AND a.authority_epoch=$2 AND a.source=$3 AND a.external_id=$4)`,
		authority.FixtureID, authority.Epoch, authority.Match.Source, authority.Match.ID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, football.ErrSourceNotFound
	}
	rows, err := r.pool.Query(ctx, `SELECT e.id FROM events e JOIN source_occurrences o ON o.id=e.source_occurrence_id
		WHERE o.fixture_id=$1 AND o.source=$2 AND o.external_match_id=$3 AND e.removed
		ORDER BY e.first_seen_at,e.id`, authority.FixtureID, authority.Match.Source, authority.Match.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
