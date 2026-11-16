// Reviewed transfer regressions distinguish mapping from authority and preserve retained legacy identities.
package pg_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// TestNativeFeedReviewedTransferRequiresExplicitAttestationAndCAS excludes unreviewed legacy fixtures from automatic onboarding.
func TestNativeFeedReviewedTransferRequiresExplicitAttestationAndCAS(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	repo, identities, in := pg.NewFootballSourceRepo(pool), pg.NewFootballIdentityRepo(pool), nativeFeedImport()
	in.Match.Kickoff = in.ObservedAt
	f := makeStaging(97991, in.Match.Kickoff)
	f.APIStatus.Short = "ns"
	require.NoError(t, f.Activate(in.ObservedAt.Add(-time.Hour)))
	require.NoError(t, fixtures.Insert(ctx, f))
	require.NoError(t, identities.BackfillLegacy(ctx))
	require.NoError(t, identities.BindTeam(ctx, football.SourceESPN, in.Match.Home.ID, f.Home.ID))
	require.NoError(t, identities.BindTeam(ctx, football.SourceESPN, in.Match.Away.ID, f.Away.ID))
	require.NoError(t, identities.BindCompetition(ctx, football.SourceESPN, in.Match.Competition.ID, f.League.ID))
	binding := football.FixtureBinding{FixtureID: f.ID, Match: in.Match.Ref}
	require.NoError(t, repo.BindFixture(ctx, binding))
	legacyBinding := football.FixtureBinding{FixtureID: f.ID, Match: football.MatchRef{Source: football.SourceAPIFootball, ID: "97991"}}
	require.NoError(t, repo.BindFixture(ctx, legacyBinding))
	legacy, err := repo.AssignAuthority(ctx, legacyBinding, 0)
	require.NoError(t, err)
	_, err = repo.ImportFixture(ctx, in)
	require.NoError(t, err)
	target, err := repo.PrepareFixtureFeed(ctx, binding, nativeFeedPolicy(in.ObservedAt))
	require.NoError(t, err)
	require.Nil(t, target)
	candidates, err := repo.ListFixtureFeedCandidates(ctx, in.ObservedAt, 5*time.Minute)
	require.NoError(t, err)
	require.NotContains(t, candidates, binding)
	review := football.FixtureTransfer{Binding: binding, ExpectedEpoch: legacy.Epoch, Match: in.Match, ObservedAt: in.ObservedAt}
	_, err = repo.ReviewFixtureTransfer(ctx, review, nativeFeedPolicy(in.ObservedAt))
	require.ErrorIs(t, err, football.ErrSourceConflict)
	review.NeverPlayedReviewed, review.ExpectedEpoch = true, 0
	_, err = repo.ReviewFixtureTransfer(ctx, review, nativeFeedPolicy(in.ObservedAt))
	require.ErrorIs(t, err, football.ErrSourceFence)
	review.ExpectedEpoch = legacy.Epoch
	target, err = repo.ReviewFixtureTransfer(ctx, review, nativeFeedPolicy(in.ObservedAt))
	require.NoError(t, err)
	require.NotNil(t, target)
	require.EqualValues(t, legacy.Epoch+1, target.Authority.Epoch)
	retained, err := fixtures.Get(ctx, f.ID)
	require.NoError(t, err)
	require.True(t, f.ActivatedAt.Equal(*retained.ActivatedAt))
	require.Equal(t, football.SourceAPIFootball, retained.OriginSource)
	require.Equal(t, f.Home.ID, retained.Home.ID)
	claim, err := repo.ClaimSourceSession(ctx, target.Authority, 0, uuid.New(), time.Minute)
	require.NoError(t, err)
	retried, err := repo.ReviewFixtureTransfer(ctx, review, nativeFeedPolicy(in.ObservedAt))
	require.NoError(t, err)
	require.Equal(t, target, retried, "retry must recover committed authority without dropping a newly started reader")
	state, err := repo.CurrentSourceState(ctx, f.ID)
	require.NoError(t, err)
	require.Equal(t, claim.Fence, state.Fence)
}

// TestNativeFeedReviewedTransferRejectsScorelessPlayedProof never mistakes a regressed zero-zero header for a fresh match.
func TestNativeFeedReviewedTransferRejectsScorelessPlayedProof(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	repo, identities, in := pg.NewFootballSourceRepo(pool), pg.NewFootballIdentityRepo(pool), nativeFeedImport()
	in.Match.Kickoff = in.ObservedAt
	f := makeStaging(97992, in.Match.Kickoff)
	f.APIStatus.Short = "ns"
	require.NoError(t, f.Activate(in.ObservedAt.Add(-time.Hour)))
	require.NoError(t, fixtures.Insert(ctx, f))
	require.NoError(t, identities.BackfillLegacy(ctx))
	require.NoError(t, identities.BindTeam(ctx, football.SourceESPN, in.Match.Home.ID, f.Home.ID))
	require.NoError(t, identities.BindTeam(ctx, football.SourceESPN, in.Match.Away.ID, f.Away.ID))
	require.NoError(t, identities.BindCompetition(ctx, football.SourceESPN, in.Match.Competition.ID, f.League.ID))
	binding := football.FixtureBinding{FixtureID: f.ID, Match: in.Match.Ref}
	require.NoError(t, repo.BindFixture(ctx, binding))
	_, err := pool.Exec(ctx, `UPDATE fixture_source_refs SET play_observed_at=clock_timestamp() WHERE fixture_id=$1`, f.ID)
	require.NoError(t, err)
	review := football.FixtureTransfer{Binding: binding, Match: in.Match, ObservedAt: in.ObservedAt, NeverPlayedReviewed: true}
	_, err = repo.ReviewFixtureTransfer(ctx, review, nativeFeedPolicy(in.ObservedAt))
	require.ErrorIs(t, err, football.ErrSourceConflict)
	swapped := review
	swapped.Match.Home, swapped.Match.Away = swapped.Match.Away, swapped.Match.Home
	_, err = repo.ReviewFixtureTransfer(ctx, swapped, nativeFeedPolicy(in.ObservedAt))
	require.ErrorIs(t, err, football.ErrSourceConflict, "same teams in wrong orientation are not reviewed identity")
}
