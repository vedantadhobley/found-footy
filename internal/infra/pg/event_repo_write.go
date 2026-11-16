// Event creation, mutable-field updates, placeholder deletion, and upsert operations.
package pg

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/vedantadhobley/found-footy/internal/contract/auditlog"
	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// Insert creates a new event row. A natural-key collision is the concurrent
// detection-race signal; callers re-read the winning row and continue.
func (r *EventRepo) Insert(ctx context.Context, e *event.Event, workflowID string) error {
	return r.insert(ctx, e, workflowID, nil)
}

// InsertWithAudit commits a known-player event's first debounce vote and its
// event.detected evidence in the same transaction.
func (r *EventRepo) InsertWithAudit(
	ctx context.Context,
	e *event.Event,
	workflowID string,
	record auditlog.Record,
) error {
	if !record.Valid() || record.Kind() != auditlog.KindEventDetected || record.EventID() != e.ID || record.FixtureID() != e.FixtureID {
		return fmt.Errorf("pg.EventRepo.InsertWithAudit: audit identity does not match detected event")
	}
	return r.insert(ctx, e, workflowID, &record)
}

func (r *EventRepo) insert(ctx context.Context, e *event.Event, workflowID string, record *auditlog.Record) error {
	if e.Native != nil {
		return fmt.Errorf("pg.EventRepo.Insert: %w", event.ErrNativeMutation)
	}
	if err := e.ValidateInvariants(); err != nil {
		return fmt.Errorf("pg.EventRepo.Insert: %w", err)
	}
	telemetryBytes, err := marshalTelemetry(e.Telemetry)
	if err != nil {
		return fmt.Errorf("pg.EventRepo.Insert: telemetry: %w", err)
	}
	var removedReason *string
	if e.RemovedReason != nil {
		s := string(*e.RemovedReason)
		removedReason = &s
	}

	// Unknown-scorer events land as placeholders: debounce_count=0 and NO
	// presence vote — "not a full event yet" (Python parity, monitor.py
	// initial_count=0). They stay pinned at 0 until the vendor attributes a
	// scorer (a new player-keyed natural_key supersedes this row) or the
	// placeholder vanishes and is hard-deleted (DeleteUnknownEvent). Known
	// scorers seed 1 + the first vote and debounce normally. See
	// decisions.md unknown-scorer debounce entry.
	initialCount := 1
	if !e.Player.Known() {
		initialCount = 0
	}

	// Atomic: INSERT the event (debounce_count=initialCount) AND, for a known
	// scorer, INSERT the first presence vote. If the caller retries after a
	// mid-transaction crash, the outer INSERT hits the natural_key UNIQUE and
	// the caller falls through to RegisterEventPresence — which finds the
	// workflow_id already recorded here (known) and no-ops cleanly.
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("pg.EventRepo.Insert: begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockLegacyFixtureMutation(ctx, tx, e.FixtureID); err != nil {
		return fmt.Errorf("pg.EventRepo.Insert: %w", err)
	}

	const insertEvent = `
		INSERT INTO events (
			id, fixture_id, natural_key,
			event_type, detail,
			team_id, team_name,
			player_id, player_name,
			assist_id, assist_name,
			minute, extra,
			first_seen_at,
			debounce_count, downstream_triggered,
			monitor_complete, download_complete,
			removed, removed_reason, removed_at,
			telemetry
		) VALUES (
			$1, $2, $3,
			$4, $5,
			$6, $7,
			$8, $9,
			$20, $21,
			$10, $11,
			$12,
			$19, FALSE,
			$13, $14,
			$15, $16, $17,
			$18
		)
	`
	if _, err := tx.Exec(ctx, insertEvent,
		e.ID, e.FixtureID, e.NaturalKey,
		string(e.Type), e.Detail,
		e.Team.ID, e.Team.Name,
		e.Player.ID, e.Player.Name,
		e.Minute, e.Extra,
		e.FirstSeenAt.UTC(),
		e.MonitorComplete, e.DownloadComplete,
		e.Removed, removedReason, e.RemovedAt,
		telemetryBytes,
		initialCount,
		e.Assist.ID, e.Assist.Name,
	); err != nil {
		return fmt.Errorf("pg.EventRepo.Insert: event: %w", err)
	}

	// Seed the first presence vote only for a known scorer. An unknown
	// placeholder holds 0 votes (mirrors Python's empty monitor_workflows)
	// so it never counts toward the 3-vote downstream trigger.
	if initialCount > 0 {
		const insertVote = `
			INSERT INTO event_monitor_workflows (event_id, workflow_id)
			VALUES ($1, $2)
		`
		if _, err := tx.Exec(ctx, insertVote, e.ID, workflowID); err != nil {
			return fmt.Errorf("pg.EventRepo.Insert: seed vote: %w", err)
		}
	}
	if record != nil {
		if initialCount == 0 {
			return fmt.Errorf("pg.EventRepo.InsertWithAudit: placeholder event cannot emit detected audit")
		}
		if err := insertAuditLog(ctx, tx, *record); err != nil {
			return fmt.Errorf("pg.EventRepo.InsertWithAudit: audit: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("pg.EventRepo.Insert: commit: %w", err)
	}
	// Reflect the seeded value on the caller's local struct so they
	// don't need to re-read to know what state we ended in.
	e.DebounceCount = initialCount
	e.DownstreamTriggered = false
	return nil
}

// UpdateMutableFields re-persists the provider-mutable, non-identity fields of
// an existing event onto row id — assist (arrives late), minute + extra
// (VAR-corrected), detail (reclassified). Identity (team/player/type/
// natural_key) and lifecycle (debounce, downstream, removal) are untouched.
// ReconcileFixture calls this only when the values actually changed, so it is
// not a per-cycle write. See #199.
func (r *EventRepo) UpdateMutableFields(ctx context.Context, id uuid.UUID, fresh *event.Event) error {
	if fresh.Native != nil {
		return fmt.Errorf("pg.EventRepo.UpdateMutableFields: %w", event.ErrNativeMutation)
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("pg.EventRepo.UpdateMutableFields: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockLegacyEventMutation(ctx, tx, id); err != nil {
		if errors.Is(err, event.ErrNotFound) {
			return nil
		}
		return fmt.Errorf("pg.EventRepo.UpdateMutableFields: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE events SET
			assist_id   = $2,
			assist_name = $3,
			minute      = $4,
			extra       = $5,
			detail      = $6,
			updated_at  = now()
		WHERE id = $1 AND source_occurrence_id IS NULL
	`, id, fresh.Assist.ID, fresh.Assist.Name, fresh.Minute, fresh.Extra, fresh.Detail); err != nil {
		return fmt.Errorf("pg.EventRepo.UpdateMutableFields: %w", err)
	}
	return tx.Commit(ctx)
}

// DeleteUnknownEvent hard-deletes an unknown-scorer placeholder by UUID. It
// is called only from the reconcile absence loop when a placeholder
// (debounce_count 0, no scorer) disappears from the API — usually because
// the vendor attributed the scorer and a new player-keyed natural_key
// superseded it.
//
// Hard delete, NOT the soft-delete/VAR path (RegisterEventAbsence), because a
// placeholder was never a confirmed event: it carries no audit weight, and
// routing it through the VAR path would mis-stamp removed_reason='var', emit a
// misleading event.removed, and overload the count-0 state. The
// debounce_count=0 guard makes this a no-op for any confirmed event (a present
// confirmed event is always ≥1), so a caller bug can't hard-delete a real
// event. Child vote rows CASCADE; the ON DELETE RESTRICT on
// video_shares.event_id can't fire (placeholders never mint shares) and stands
// as a fail-loud guard if one ever did. See decisions.md unknown-scorer entry.
func (r *EventRepo) DeleteUnknownEvent(ctx context.Context, id uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("pg.EventRepo.DeleteUnknownEvent: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockLegacyEventMutation(ctx, tx, id); err != nil {
		if errors.Is(err, event.ErrNativeMutation) {
			return event.ErrNotFound
		}
		return err
	}
	tag, err := tx.Exec(ctx,
		`DELETE FROM events WHERE id = $1 AND debounce_count = 0 AND source_occurrence_id IS NULL`, id)
	if err != nil {
		return fmt.Errorf("pg.EventRepo.DeleteUnknownEvent: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return event.ErrNotFound
	}
	return tx.Commit(ctx)
}

// Upsert updates an EXISTING event row's mutable state fields
// (monitor_complete, download_complete, removed*, telemetry). Native or
// native-owned rows accept only monotonic completion and telemetry here;
// removal belongs to their source-fenced lifecycle. Meant
// for state transitions after Insert has already placed the row. The
// updated_at column is maintained by the trg_events_updated_at
// trigger; caller doesn't set it.
//
// Note on shape: this is UPDATE-not-INSERT-not-conflict — if the row
// doesn't exist, no error is returned but 0 rows affected. Callers
// that need "did I actually update anything?" should either Get first
// or pipeline this with a RETURNING clause on a future change.
func (r *EventRepo) Upsert(ctx context.Context, e *event.Event) error {
	if err := e.ValidateInvariants(); err != nil {
		return fmt.Errorf("pg.EventRepo.Upsert: %w", err)
	}
	telemetryBytes, err := marshalTelemetry(e.Telemetry)
	if err != nil {
		return fmt.Errorf("pg.EventRepo.Upsert: telemetry: %w", err)
	}
	var removedReason *string
	if e.RemovedReason != nil {
		s := string(*e.RemovedReason)
		removedReason = &s
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("pg.EventRepo.Upsert: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	fixtureID, native, err := eventMutationFixture(ctx, tx, e.ID)
	if errors.Is(err, event.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("pg.EventRepo.Upsert: parent: %w", err)
	}
	// Completion is provider-neutral. Keep the same authority lock even when
	// source ownership rejects provider edits, then preserve removal atomically
	// in the UPDATE rather than copying a potentially stale removal DTO.
	if err := lockLegacyFixtureMutation(ctx, tx, fixtureID); err != nil {
		if !errors.Is(err, football.ErrSourceFence) {
			return fmt.Errorf("pg.EventRepo.Upsert: source: %w", err)
		}
		native = true
	}

	const query = `
		UPDATE events SET
			monitor_complete = CASE WHEN $8 THEN monitor_complete OR $2 ELSE $2 END,
			download_complete = CASE WHEN $8 THEN download_complete OR $3 ELSE $3 END,
			removed = CASE WHEN $8 THEN removed ELSE $4 END,
			removed_reason = CASE WHEN $8 THEN removed_reason ELSE $5 END,
			removed_at = CASE WHEN $8 THEN removed_at ELSE $6 END,
			telemetry = $7
		WHERE id = $1 AND fixture_id = $9
	`
	if _, err := tx.Exec(ctx, query,
		e.ID,
		e.MonitorComplete, e.DownloadComplete,
		e.Removed, removedReason, e.RemovedAt,
		telemetryBytes, native, fixtureID,
	); err != nil {
		return fmt.Errorf("pg.EventRepo.Upsert: %w", err)
	}
	return tx.Commit(ctx)
}
