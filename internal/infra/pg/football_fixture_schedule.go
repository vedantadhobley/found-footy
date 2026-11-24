// Shared native schedule writes reuse acquired headers without crossing live-reader or historical football boundaries.
package pg

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// refreshBoundFootballFixtureTx applies one source- and parent-checked header.
// The bool reports a full schedule write, not a metadata-only fill. Callers keep
// route persistence and policy-aware owner assurance separate: existing played
// and lease evidence must be read before the incoming header records new play.
func refreshBoundFootballFixtureTx(ctx context.Context, tx pgx.Tx, binding football.FixtureBinding, match football.Match, observedAt time.Time, activationWindow time.Duration) (football.FixtureImportOutcome, bool, error) {
	if err := lockFixtureMutation(ctx, tx, binding.FixtureID); err != nil {
		return "", false, err
	}
	current, _, played, owner, err := loadFixtureFeedTx(ctx, tx, binding)
	if err != nil {
		return "", false, err
	}
	if err := verifyFixtureFeedParentsTx(ctx, tx, current, match); err != nil {
		return "", false, err
	}
	var readerLive bool
	var headerAt *time.Time
	if err := tx.QueryRow(ctx, `SELECT r.route_observed_at,EXISTS(SELECT 1 FROM fixture_source_state
		WHERE fixture_id=$1 AND lease_until>clock_timestamp()) FROM fixture_source_refs r
		WHERE r.fixture_id=$1 AND r.source=$2 AND r.external_id=$3 AND r.is_current`,
		binding.FixtureID, binding.Match.Source, binding.Match.ID).Scan(&headerAt, &readerLive); err != nil {
		return "", false, err
	}
	filled, err := fillFootballMetadataTx(ctx, tx, binding, current, match.Competition)
	if err != nil {
		return "", false, err
	}
	outcome := football.ImportNoop
	if filled {
		outcome = football.ImportUpdated
	}
	protected := current.State == fixture.StateCompleted || played || readerLive ||
		(owner != nil && owner.FixtureBinding != binding) ||
		(current.OriginSource != football.SourceESPN && owner == nil) ||
		(headerAt != nil && observedAt.Before(*headerAt)) ||
		(current.LastPolledAt != nil && !observedAt.After(*current.LastPolledAt))
	if protected || match.Phase == football.PhaseUnknown {
		return outcome, false, nil
	}
	next, err := fixture.RefreshFootballSchedule(current, match, observedAt, activationWindow)
	if err != nil {
		return "", false, err
	}
	if next.State == fixture.StateCompleted {
		// Previously retained matches require normal reader evidence, grace and
		// downstream settlement; only fresh historical creation completes here.
		next.State, next.CompletedAt = fixture.StateActive, nil
		at := observedAt.UTC()
		next.ActivatedAt, next.TerminalObservedAt = &at, &at
	}
	if football.MatchProvesPlay(match) && next.State == fixture.StateStaging {
		if err := next.Activate(observedAt); err != nil {
			return "", false, err
		}
	}
	if next.State == fixture.StateActive && current.ActivatedAt != nil {
		next.ActivatedAt = current.ActivatedAt
	}
	if err := storeManagedFixtureTx(ctx, tx, next); err != nil {
		return "", false, err
	}
	return football.ImportUpdated, true, nil
}
