// Native reconciliation reads bounded occurrence state and derives retryable work from committed ownership.
package pg

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// lockNativeOccurrences orders row locks consistently after the shared fixture lock.
func lockNativeOccurrences(ctx context.Context, tx pgx.Tx, authority football.SourceAuthority) ([]football.SourceOccurrence, error) {
	rows, err := tx.Query(ctx, `SELECT id,play_id,last_generation,current_event_id,current_generation,evidence,accepted_incident
		FROM source_occurrences WHERE fixture_id=$1 AND source=$2 AND external_match_id=$3 ORDER BY id FOR UPDATE`,
		authority.FixtureID, authority.Match.Source, authority.Match.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []football.SourceOccurrence
	for rows.Next() {
		if len(out) == maximumNativeOccurrences {
			return nil, football.ErrSourceConflict
		}
		occurrence := football.SourceOccurrence{FixtureID: authority.FixtureID, Ref: football.OccurrenceRef{Match: authority.Match}}
		var evidence, accepted []byte
		if err := rows.Scan(&occurrence.ID, &occurrence.Ref.PlayID, &occurrence.LastGeneration, &occurrence.CurrentEventID, &occurrence.CurrentGeneration, &evidence, &accepted); err != nil {
			return nil, err
		}
		if len(evidence) != 0 {
			occurrence.Evidence, err = decodeIncidentEvidence(evidence)
			if err != nil || occurrence.Evidence == nil || occurrence.Evidence.Ref != occurrence.Ref {
				return nil, football.ErrInvalidStability
			}
		}
		if len(accepted) != 0 {
			occurrence.AcceptedIncident, err = decodeAcceptedIncident(accepted)
			if err != nil || occurrence.AcceptedIncident == nil || occurrence.AcceptedIncident.Ref != occurrence.Ref {
				return nil, football.ErrInvalidStability
			}
		}
		if occurrence.CurrentEventID != nil && occurrence.AcceptedIncident == nil {
			return nil, football.ErrInvalidStability
		}
		out = append(out, occurrence)
	}
	return out, rows.Err()
}

// lockedNativeGeneration shares video placement's event lock before removal or refinement.
func lockedNativeGeneration(ctx context.Context, tx pgx.Tx, occurrence football.SourceOccurrence) (*event.Event, error) {
	if occurrence.CurrentEventID == nil {
		return nil, nil
	}
	current, err := scanEvent(tx.QueryRow(ctx, `SELECT `+eventColumns+` FROM events WHERE id=$1 FOR UPDATE`, *occurrence.CurrentEventID))
	if err != nil {
		return nil, err
	}
	if current.Native == nil || current.FixtureID != occurrence.FixtureID || current.Native.OccurrenceID != occurrence.ID ||
		occurrence.CurrentGeneration == nil || current.Native.Generation != *occurrence.CurrentGeneration {
		return nil, football.ErrSourceConflict
	}
	return current, nil
}

// checkNativeReconcileFence repeats DB-time eligibility after every blocking
// canonical write. Ordinal pins control/readiness changes even at the same revision.
func checkNativeReconcileFence(ctx context.Context, tx pgx.Tx, state football.SourceState) error {
	var valid bool
	err := tx.QueryRow(ctx, `SELECT session_generation=$2 AND session_id=$3 AND authority_epoch=$4
		AND lease_until>clock_timestamp() AND readiness='ready' AND delivery_ordinal=$5 AND revision=$6
		FROM fixture_source_state WHERE fixture_id=$1`, state.Fence.Authority.FixtureID, state.Fence.Generation,
		state.Fence.SessionID, state.Fence.Authority.Epoch, state.Ordinal, state.Revision).Scan(&valid)
	if err != nil {
		return err
	}
	if !valid {
		return football.ErrSourceFence
	}
	return nil
}

// loadNativeOwedWork makes retries recover discovery after a committed latch.
// Removed generations remain cleanup work even without media: browser/workflow
// teardown has no storage receipt, so an asset-only predicate would lose it.
func loadNativeOwedWork(ctx context.Context, tx pgx.Tx, authority football.SourceAuthority, occurrences []football.SourceOccurrence, out *NativeReconcileResult) error {
	warm := make(map[uuid.UUID]bool, len(occurrences))
	for _, occurrence := range occurrences {
		warm[occurrence.ID] = occurrence.Evidence != nil && occurrence.Evidence.State == football.EvidencePresent && occurrence.Evidence.Since != nil
	}
	rows, err := tx.Query(ctx, `SELECT `+eventColumns+` FROM events WHERE source_occurrence_id IN (
		SELECT id FROM source_occurrences WHERE fixture_id=$1 AND source=$2 AND external_match_id=$3)
		ORDER BY first_seen_at,id`, authority.FixtureID, authority.Match.Source, authority.Match.ID)
	if err != nil {
		return err
	}
	var events []*event.Event
	for rows.Next() {
		current, err := scanEvent(rows)
		if err != nil {
			rows.Close()
			return err
		}
		events = append(events, current)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	pendingRows, err := tx.Query(ctx, `SELECT DISTINCT d.event_id FROM event_downstream_workflows d
		JOIN events e ON e.id=d.event_id JOIN source_occurrences o ON o.id=e.source_occurrence_id
		WHERE o.fixture_id=$1 AND o.source=$2 AND o.external_match_id=$3
		AND d.workflow_type='discovery' AND d.completed_at IS NULL`, authority.FixtureID, authority.Match.Source, authority.Match.ID)
	if err != nil {
		return err
	}
	pending := make(map[uuid.UUID]bool)
	for pendingRows.Next() {
		var id uuid.UUID
		if err := pendingRows.Scan(&id); err != nil {
			pendingRows.Close()
			return err
		}
		pending[id] = true
	}
	err = pendingRows.Err()
	pendingRows.Close()
	if err != nil {
		return err
	}
	for _, current := range events {
		if current.Removed {
			out.CleanupEventIDs = append(out.CleanupEventIDs, current.ID)
			continue
		}
		out.Events = append(out.Events, current)
		if !current.DownstreamTriggered {
			if current.Player.Searchable() && warm[current.Native.OccurrenceID] {
				out.EventsToWarm = append(out.EventsToWarm, current)
			}
			continue
		}
		if pending[current.ID] {
			out.EventsToDiscover = append(out.EventsToDiscover, current)
		}
	}
	return nil
}

// nativeEventWorkflowID preserves the existing event workflow identity contract.
func nativeEventWorkflowID(id uuid.UUID) string { return "event-" + id.String() }
