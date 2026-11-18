// Native feed onboarding serializes eligibility, reviewed ownership and reader revocation under the fixture fence.
package pg

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"
)

var _ football.FeedManager = (*FootballSourceRepo)(nil)

// PrepareFixtureFeed repairs due activation and missing initial ownership from durable state.
// A bound legacy fixture is not permission to transfer it; only an existing ESPN
// authority or native creation provenance enables automatic preparation.
func (r *FootballSourceRepo) PrepareFixtureFeed(ctx context.Context, binding football.FixtureBinding, policy football.FeedPolicy) (*football.FeedTarget, error) {
	if !binding.ValidBinding() || binding.Match.Source != football.SourceESPN || policy.Validate() != nil {
		return nil, football.ErrSourceConflict
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := r.lockNativeHealthTx(ctx, tx); err != nil {
		return nil, err
	}
	if err := lockFixtureMutation(ctx, tx, binding.FixtureID); err != nil {
		return nil, err
	}
	target, err := prepareFixtureFeedTx(ctx, tx, binding, policy)
	if err != nil {
		return nil, err
	}
	return target, tx.Commit(ctx)
}

// prepareFixtureFeedTx requires the shared fixture lock before assessing current authority.
func prepareFixtureFeedTx(ctx context.Context, tx pgx.Tx, binding football.FixtureBinding, policy football.FeedPolicy) (*football.FeedTarget, error) {
	f, route, played, authority, err := loadFixtureFeedTx(ctx, tx, binding)
	if err != nil {
		return nil, err
	}
	if route == "" || f.State == fixture.StateCompleted {
		return nil, nil
	}
	if !football.ValidFeedRoute(binding.Match, route) {
		return nil, football.ErrSourceConflict
	}
	if authority != nil && authority.FixtureBinding != binding {
		return nil, nil
	}
	if authority == nil {
		if f.OriginSource != football.SourceESPN {
			return nil, nil
		}
		assigned, err := assignFixtureFeedAuthorityTx(ctx, tx, binding, 0)
		if err != nil {
			return nil, err
		}
		authority = &assigned
	}
	neverStarted := !played && (f.APIStatus.Short == apifootball.StatusNotStarted || f.APIStatus.Short == apifootball.StatusPostponed)
	if neverStarted && !policy.UnstartedDue(f.Kickoff) {
		if f.State == fixture.StateActive {
			if err := f.Reschedule(f.Kickoff, policy.At); err != nil {
				return nil, err
			}
			if err := storeManagedFixtureTx(ctx, tx, f); err != nil {
				return nil, err
			}
		}
		if err := revokeFixtureFeedTx(ctx, tx, binding, policy.At); err != nil {
			return nil, err
		}
		return nil, nil
	}
	if f.State == fixture.StateStaging {
		if !played && !policy.UnstartedDue(f.Kickoff) {
			return nil, nil
		}
		if err := f.Activate(policy.At); err != nil {
			return nil, err
		}
		if err := storeManagedFixtureTx(ctx, tx, f); err != nil {
			return nil, err
		}
	}
	held, err := sourceRecoveryHeld(ctx, tx, binding.FixtureID)
	if err != nil || held {
		return nil, err
	}
	return &football.FeedTarget{Authority: *authority, League: route}, nil
}

// ReviewFixtureTransfer admits only explicitly reviewed never-played fixtures.
// Identity bindings and an exact expected epoch remain mandatory even on retries.
func (r *FootballSourceRepo) ReviewFixtureTransfer(ctx context.Context, review football.FixtureTransfer, policy football.FeedPolicy) (*football.FeedTarget, error) {
	if !review.NeverPlayedReviewed || !review.Binding.ValidBinding() || review.Binding.Match != review.Match.Ref ||
		review.ExpectedEpoch < 0 || review.ObservedAt.IsZero() || policy.Validate() != nil || review.Match.Validate() != nil ||
		!football.ValidFeedRoute(review.Match.Ref, review.Match.Competition.Slug) || football.MatchProvesPlay(review.Match) ||
		(review.Match.Phase != football.PhaseScheduled && review.Match.Phase != football.PhasePostponed) {
		return nil, football.ErrSourceConflict
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := r.lockNativeHealthTx(ctx, tx); err != nil {
		return nil, err
	}
	if err := lockFixtureMutation(ctx, tx, review.Binding.FixtureID); err != nil {
		return nil, err
	}
	target, err := reviewFixtureTransferTx(ctx, tx, review, policy)
	if err != nil {
		return nil, err
	}
	return target, tx.Commit(ctx)
}

// reviewFixtureTransferTx keeps the existing never-played and epoch checks
// inside a reviewed batch's transaction instead of committing ownership before
// its other immutable mappings have been validated. The caller validates review
// and policy and holds native-health followed by this fixture's mutation lock.
func reviewFixtureTransferTx(ctx context.Context, tx pgx.Tx, review football.FixtureTransfer, policy football.FeedPolicy) (*football.FeedTarget, error) {
	f, _, played, authority, err := loadFixtureFeedTx(ctx, tx, review.Binding)
	if err != nil {
		return nil, err
	}
	if err := verifyFixtureFeedParentsTx(ctx, tx, f, review.Match); err != nil {
		return nil, err
	}
	if authority != nil && authority.FixtureBinding == review.Binding {
		// A lost successful response may be retried after the fixture starts.
		// Recover that assignment without repeating a transfer or clearing state.
		if authority.Epoch != review.ExpectedEpoch && authority.Epoch != review.ExpectedEpoch+1 {
			return nil, football.ErrSourceFence
		}
		target, err := prepareFixtureFeedTx(ctx, tx, review.Binding, policy)
		if err != nil {
			return nil, err
		}
		return target, nil
	}
	var history bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM events WHERE fixture_id=$1)
		OR EXISTS(SELECT 1 FROM source_occurrences WHERE fixture_id=$1)
		OR EXISTS(SELECT 1 FROM fixture_source_state WHERE fixture_id=$1 AND lease_until>clock_timestamp())`, f.ID).Scan(&history); err != nil {
		return nil, err
	}
	if f.State == fixture.StateCompleted || played || history ||
		(f.APIStatus.Short != apifootball.StatusNotStarted && f.APIStatus.Short != apifootball.StatusPostponed) {
		return nil, football.ErrSourceConflict
	}
	if _, err := assignFixtureFeedAuthorityTx(ctx, tx, review.Binding, review.ExpectedEpoch); err != nil {
		return nil, err
	}
	if err := persistFixtureFeedRouteTx(ctx, tx, review.Binding, review.Match, review.ObservedAt); err != nil {
		return nil, err
	}
	target, err := prepareFixtureFeedTx(ctx, tx, review.Binding, policy)
	if err != nil {
		return nil, err
	}
	return target, nil
}

// CurrentFixtureFeed checks owner eligibility immediately before an external effect.
// Missing, stopped or superseded owners return nil rather than a cached target.
// Acquisition holds stay owned by the durable owner and reader claim boundary.
func (r *FootballSourceRepo) CurrentFixtureFeed(ctx context.Context, authority football.SourceAuthority) (*football.FeedTarget, error) {
	if !authority.ValidBinding() || authority.Epoch < 1 || authority.Match.Source != football.SourceESPN {
		return nil, football.ErrSourceConflict
	}
	var league string
	err := r.pool.QueryRow(ctx, `SELECT r.reader_league FROM fixture_source_refs r
		JOIN fixtures f ON f.id=r.fixture_id
		JOIN fixture_source_state s ON s.fixture_id=f.id
		JOIN fixture_source_authorities a ON a.fixture_id=s.fixture_id AND a.authority_epoch=s.authority_epoch
		WHERE f.id=$1 AND f.state='active' AND r.source=$2 AND r.external_id=$3 AND r.is_current
		AND s.authority_epoch=$4 AND a.source=r.source AND a.external_id=r.external_id
		AND r.reader_league IS NOT NULL`,
		authority.FixtureID, authority.Match.Source, authority.Match.ID, authority.Epoch).Scan(&league)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !football.ValidFeedRoute(authority.Match, league) {
		return nil, football.ErrSourceConflict
	}
	return &football.FeedTarget{Authority: authority, League: league}, nil
}
