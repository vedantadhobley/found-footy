// Native scheduling reuses bounded database watchdogs and slow known-match refresh without another lifecycle state.
package pg

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

const maximumManagedFixtures = 1024

// ListFixtureFeedCandidates repairs current active owners and due staging rows without a source request.
func (r *FootballSourceRepo) ListFixtureFeedCandidates(ctx context.Context, at time.Time, activationWindow time.Duration) ([]football.FixtureBinding, error) {
	if at.IsZero() || activationWindow < 0 || activationWindow > 24*time.Hour {
		return nil, football.ErrSourceConflict
	}
	return r.listFixtureFeedBindings(ctx, `SELECT r.fixture_id,r.source,r.external_id FROM fixture_source_refs r
		JOIN fixtures f ON f.id=r.fixture_id
		WHERE r.source='espn' AND r.is_current AND r.reader_league IS NOT NULL
		AND (f.origin_source='espn' OR EXISTS(SELECT 1 FROM fixture_source_state s
			JOIN fixture_source_authorities a ON a.fixture_id=s.fixture_id AND a.authority_epoch=s.authority_epoch
			WHERE s.fixture_id=f.id AND a.source=r.source AND a.external_id=r.external_id))
		AND (f.state='active' OR (f.state='staging' AND f.kickoff<=$1))
		ORDER BY f.kickoff,r.fixture_id LIMIT 1025`, at.Add(activationWindow))
}

// ListFixtureScheduleRefresh includes retained old-kickoff deferred rows that date-board discovery cannot find.
// A live reader owns its own projection; this slower path only refreshes staging
// or disconnected never-started fixtures, including newly rescheduled tomorrow.
func (r *FootballSourceRepo) ListFixtureScheduleRefresh(ctx context.Context, at time.Time) ([]football.FixtureBinding, error) {
	if at.IsZero() {
		return nil, football.ErrSourceConflict
	}
	return r.listFixtureFeedBindings(ctx, `SELECT r.fixture_id,r.source,r.external_id FROM fixture_source_refs r
		JOIN fixtures f ON f.id=r.fixture_id
		WHERE r.source='espn' AND r.is_current AND r.reader_league IS NOT NULL AND f.kickoff<=$1
		AND (f.origin_source='espn' OR EXISTS(SELECT 1 FROM fixture_source_state s
			JOIN fixture_source_authorities a ON a.fixture_id=s.fixture_id AND a.authority_epoch=s.authority_epoch
			WHERE s.fixture_id=f.id AND a.source=r.source AND a.external_id=r.external_id))
		AND (f.state='staging' OR (f.state='active' AND f.api_status_short IN ('ns','pst')
			AND r.play_observed_at IS NULL AND NOT EXISTS(SELECT 1 FROM events e WHERE e.fixture_id=f.id)
			AND NOT EXISTS(SELECT 1 FROM fixture_source_state s WHERE s.fixture_id=f.id AND s.lease_until>clock_timestamp())))
		ORDER BY f.kickoff,r.fixture_id LIMIT 1025`, at.Add(24*time.Hour))
}

// listFixtureFeedBindings fails closed on an oversized inventory instead of silently dropping owners.
func (r *FootballSourceRepo) listFixtureFeedBindings(ctx context.Context, query string, args ...any) ([]football.FixtureBinding, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	bindings := make([]football.FixtureBinding, 0)
	for rows.Next() {
		if len(bindings) == maximumManagedFixtures {
			return nil, football.ErrSourceConflict
		}
		var binding football.FixtureBinding
		if err := rows.Scan(&binding.FixtureID, &binding.Match.Source, &binding.Match.ID); err != nil {
			return nil, err
		}
		bindings = append(bindings, binding)
	}
	return bindings, rows.Err()
}

// RefreshFixtureSchedule refreshes one known match after explicit parent and source validation.
// It never replaces played/live-reader football facts, changes owner epochs,
// imports incidents, or directly completes an already-tracked terminal fixture.
// Verified descriptive metadata may fill authorized blanks, including completed
// rows, without relaxing any football-state or live-reader protection.
func (r *FootballSourceRepo) RefreshFixtureSchedule(ctx context.Context, match football.Match, observedAt time.Time, policy football.FeedPolicy) (football.FixtureImportResult, error) {
	result := football.FixtureImportResult{Binding: football.FixtureBinding{Match: match.Ref}, Outcome: football.ImportNoop}
	if match.Validate() != nil || observedAt.IsZero() || policy.Validate() != nil || !football.ValidFeedRoute(match.Ref, match.Competition.Slug) {
		return result, football.ErrSourceConflict
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := r.lockNativeHealthTx(ctx, tx); err != nil {
		return result, err
	}
	err = tx.QueryRow(ctx, `SELECT fixture_id FROM fixture_source_refs WHERE source=$1 AND external_id=$2 AND is_current`, match.Ref.Source, match.Ref.ID).Scan(&result.Binding.FixtureID)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, football.ErrSourceNotFound
	}
	if err != nil {
		return result, err
	}
	if err := lockFixtureMutation(ctx, tx, result.Binding.FixtureID); err != nil {
		return result, err
	}
	current, _, played, owner, err := loadFixtureFeedTx(ctx, tx, result.Binding)
	if err != nil {
		return result, err
	}
	if err := verifyFixtureFeedParentsTx(ctx, tx, current, match); err != nil {
		return result, err
	}
	var readerLive bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM fixture_source_state WHERE fixture_id=$1 AND lease_until>clock_timestamp())`, current.ID).Scan(&readerLive); err != nil {
		return result, err
	}
	if err := persistFixtureFeedRouteTx(ctx, tx, result.Binding, match, observedAt); err != nil {
		return result, err
	}
	filled, err := fillFootballMetadataTx(ctx, tx, result.Binding, current, match.Competition)
	if err != nil {
		return result, err
	}
	if filled {
		result.Outcome = football.ImportUpdated
	}
	protected := current.State == fixture.StateCompleted || played || readerLive ||
		(owner != nil && owner.FixtureBinding != result.Binding) ||
		(current.OriginSource != football.SourceESPN && owner == nil) ||
		(current.LastPolledAt != nil && !observedAt.After(*current.LastPolledAt))
	if !protected {
		// Unknown football meaning cannot establish a lifecycle transition.
		// Other absent schedule facts retain their known existing values.
		if match.Phase == football.PhaseUnknown {
			return result, tx.Commit(ctx)
		}
		next, err := fixture.RefreshFootballSchedule(current, match, observedAt, policy.ActivationWindow)
		if err != nil {
			return result, err
		}
		if next.State == fixture.StateCompleted {
			// Existing tracked fixtures must obtain normal terminal evidence and
			// downstream/grace completion, never the fresh historical shortcut.
			next.State, next.CompletedAt = fixture.StateActive, nil
			at := observedAt.UTC()
			next.ActivatedAt, next.TerminalObservedAt = &at, &at
		}
		if football.MatchProvesPlay(match) && next.State == fixture.StateStaging {
			if err := next.Activate(policy.At); err != nil {
				return result, err
			}
		}
		if next.State == fixture.StateActive && current.ActivatedAt != nil {
			next.ActivatedAt = current.ActivatedAt
		}
		if err := storeManagedFixtureTx(ctx, tx, next); err != nil {
			return result, err
		}
		if _, err := prepareFixtureFeedTx(ctx, tx, result.Binding, policy); err != nil {
			return result, err
		}
		result.Outcome = football.ImportUpdated
	}
	return result, tx.Commit(ctx)
}
