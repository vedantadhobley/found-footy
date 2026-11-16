// Direct legacy event writers share fixture authority fencing with source reconciliation before locking event rows.
package pg

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// eventMutationFixture resolves the stored parent, never a caller-owned fixture
// field. A missing event remains a typed miss rather than permission to insert.
func eventMutationFixture(ctx context.Context, tx pgx.Tx, id uuid.UUID) (int64, bool, error) {
	var fixtureID int64
	var native bool
	err := tx.QueryRow(ctx, `SELECT fixture_id,source_occurrence_id IS NOT NULL FROM events WHERE id=$1`, id).Scan(&fixtureID, &native)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, event.ErrNotFound
	}
	return fixtureID, native, err
}

// lockLegacyEventMutation rejects native generations and legacy-shaped events
// inside native-owned fixtures. The shared fixture lock precedes the event row
// lock, matching authority transfer and canonical source reconciliation.
func lockLegacyEventMutation(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	fixtureID, native, err := eventMutationFixture(ctx, tx, id)
	if err != nil {
		return err
	}
	if native {
		return event.ErrNativeMutation
	}
	if err := lockLegacyFixtureMutation(ctx, tx, fixtureID); err != nil {
		return err
	}
	var unchanged bool
	err = tx.QueryRow(ctx, `SELECT fixture_id=$2 AND source_occurrence_id IS NULL FROM events WHERE id=$1 FOR UPDATE`, id, fixtureID).Scan(&unchanged)
	if errors.Is(err, pgx.ErrNoRows) {
		return event.ErrNotFound
	}
	if err != nil {
		return err
	}
	if !unchanged {
		return football.ErrSourceFence
	}
	return nil
}
