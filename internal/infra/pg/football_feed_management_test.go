// Native feed-management regressions exercise eligibility and retry safety in disposable PostgreSQL.
package pg_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// nativeFeedImport uses database-compatible precision and a real reader-topic ID shape.
func nativeFeedImport() football.FixtureImport {
	in := nativeFixtureImport()
	in.ObservedAt = time.Now().UTC().Truncate(time.Microsecond)
	in.Match.Kickoff = in.ObservedAt.Add(time.Hour)
	return in
}

// nativeFeedPolicy pins the accepted six-hour delayed-kickoff policy.
func nativeFeedPolicy(at time.Time) football.FeedPolicy {
	return football.FeedPolicy{At: at, ActivationWindow: 5 * time.Minute, UnstartedGrace: football.DefaultUnstartedGrace}
}

// TestNativeFeedOnboardingDefersAndResumes keeps one authority across activation, slow refresh and restart.
func TestNativeFeedOnboardingDefersAndResumes(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	repo, in := pg.NewFootballSourceRepo(pool), nativeFeedImport()
	created, err := repo.ImportFixture(ctx, in)
	require.NoError(t, err)
	target, err := repo.PrepareFixtureFeed(ctx, created.Binding, nativeFeedPolicy(in.ObservedAt))
	require.NoError(t, err)
	require.Nil(t, target)
	state, err := repo.CurrentSourceState(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	require.EqualValues(t, 1, state.Fence.Authority.Epoch)
	activateAt := in.Match.Kickoff.Add(-5 * time.Minute)
	target, err = repo.PrepareFixtureFeed(ctx, created.Binding, nativeFeedPolicy(activateAt))
	require.NoError(t, err)
	require.NotNil(t, target)
	require.Equal(t, "eng.1", target.League)
	retry, err := repo.PrepareFixtureFeed(ctx, created.Binding, nativeFeedPolicy(activateAt))
	require.NoError(t, err)
	require.Equal(t, target, retry, "lost successful response must not create another epoch")
	claim, err := repo.ClaimSourceSession(ctx, target.Authority, 0, uuid.New(), time.Minute)
	require.NoError(t, err)
	expiredAt := in.Match.Kickoff.Add(6*time.Hour + time.Minute)
	dormant, err := repo.PrepareFixtureFeed(ctx, created.Binding, nativeFeedPolicy(expiredAt))
	require.NoError(t, err)
	require.Nil(t, dormant)
	f, err := fixtures.Get(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, fixture.StateStaging, f.State)
	require.Nil(t, f.ActivatedAt)
	current, err := repo.CurrentFixtureFeed(ctx, target.Authority)
	require.NoError(t, err)
	require.Nil(t, current)
	_, err = repo.ClaimSourceSession(ctx, target.Authority, claim.Fence.Generation, uuid.New(), time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence)
	deferred, err := repo.ListFixtureScheduleRefresh(ctx, expiredAt)
	require.NoError(t, err)
	require.Contains(t, deferred, created.Binding, "old kickoff must remain discoverable outside rolling boards")
	resumed := in.Match
	resumed.Phase = football.PhasePlaying
	zero := 0
	resumed.Clock.Minute, resumed.Score.Home, resumed.Score.Away = &zero, &zero, &zero
	refreshed, err := repo.RefreshFixtureSchedule(ctx, resumed, expiredAt, nativeFeedPolicy(expiredAt))
	require.NoError(t, err)
	require.Equal(t, football.ImportUpdated, refreshed.Outcome)
	target, err = repo.PrepareFixtureFeed(ctx, created.Binding, nativeFeedPolicy(expiredAt))
	require.NoError(t, err)
	require.NotNil(t, target)
	require.EqualValues(t, 1, target.Authority.Epoch)
	_, err = repo.ClaimSourceSession(ctx, target.Authority, claim.Fence.Generation, uuid.New(), time.Minute)
	require.NoError(t, err)
	var playAt *time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT play_observed_at FROM fixture_source_refs WHERE fixture_id=$1`, created.Binding.FixtureID).Scan(&playAt))
	require.NotNil(t, playAt)
}

// TestNativeFeedPlayEvidencePreventsScorelessRegressionDemotion protects actual zero-zero play.
func TestNativeFeedPlayEvidencePreventsScorelessRegressionDemotion(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	repo, in := pg.NewFootballSourceRepo(pool), nativeFeedImport()
	in.Match.Kickoff, in.Match.Phase = in.ObservedAt.Add(-time.Hour), football.PhasePlaying
	zero := 0
	in.Match.Clock.Minute, in.Match.Score.Home, in.Match.Score.Away = &zero, &zero, &zero
	created, err := repo.ImportFixture(ctx, in)
	require.NoError(t, err)
	target, err := repo.PrepareFixtureFeed(ctx, created.Binding, nativeFeedPolicy(in.ObservedAt))
	require.NoError(t, err)
	require.NotNil(t, target)
	before, err := fixtures.Get(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE fixtures SET api_status_short='ns',api_status_long='Not Started',api_elapsed=0,home_score=0,away_score=0 WHERE id=$1`, before.ID)
	require.NoError(t, err)
	later := in.Match.Kickoff.Add(24 * time.Hour)
	target, err = repo.PrepareFixtureFeed(ctx, created.Binding, nativeFeedPolicy(later))
	require.NoError(t, err)
	require.NotNil(t, target, "monotonic proof must survive a scoreless NS regression")
	after, err := fixtures.Get(ctx, before.ID)
	require.NoError(t, err)
	require.Equal(t, fixture.StateActive, after.State)
	require.Equal(t, before.ActivatedAt, after.ActivatedAt)
}

// TestNativeFeedFutureRescheduleAndTrackedFinalPreserveLifecycle avoids direct-completing a tracked match.
func TestNativeFeedFutureRescheduleAndTrackedFinalPreserveLifecycle(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	repo, in := pg.NewFootballSourceRepo(pool), nativeFeedImport()
	in.Match.Kickoff = in.ObservedAt
	created, err := repo.ImportFixture(ctx, in)
	require.NoError(t, err)
	target, err := repo.PrepareFixtureFeed(ctx, created.Binding, nativeFeedPolicy(in.ObservedAt))
	require.NoError(t, err)
	require.NotNil(t, target)
	in.Match.Kickoff = in.ObservedAt.Add(48 * time.Hour)
	in.Match.Phase = football.PhasePostponed
	at := in.ObservedAt.Add(time.Minute)
	_, err = repo.RefreshFixtureSchedule(ctx, in.Match, at, nativeFeedPolicy(at))
	require.NoError(t, err)
	f, err := fixtures.Get(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, fixture.StateStaging, f.State)
	require.Nil(t, f.ActivatedAt)
	require.True(t, f.Kickoff.Equal(in.Match.Kickoff))
	in.Match.Phase, in.Match.FinalStage = football.PhaseFinished, football.FinalStageRegulation
	finalAt := at.Add(72 * time.Hour)
	_, err = repo.RefreshFixtureSchedule(ctx, in.Match, finalAt, nativeFeedPolicy(finalAt))
	require.NoError(t, err)
	f, err = fixtures.Get(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, fixture.StateActive, f.State)
	require.Nil(t, f.CompletedAt, "known fixture must retain terminal grace and downstream gates")
	require.NotNil(t, f.TerminalObservedAt)
	target, err = repo.PrepareFixtureFeed(ctx, created.Binding, nativeFeedPolicy(finalAt))
	require.NoError(t, err)
	require.NotNil(t, target)
	require.EqualValues(t, 1, target.Authority.Epoch)
}

// TestNativeScheduleRefreshPreservesAbsentFacts exercises the shared existing-row
// merge for staging and disconnected never-started rows without a live reader.
func TestNativeScheduleRefreshPreservesAbsentFacts(t *testing.T) {
	for _, imminent := range []bool{false, true} {
		t.Run(map[bool]string{false: "staging", true: "disconnected-active"}[imminent], func(t *testing.T) {
			ctx, pool, fixtures := setupRepo(t)
			repo, in := pg.NewFootballSourceRepo(pool), nativeFeedImport()
			if imminent {
				in.Match.Kickoff = in.ObservedAt
			}
			zero := 0
			in.Match.Clock = football.Clock{Minute: &zero, Extra: &zero}
			in.Match.Score = football.Score{Home: &zero, Away: &zero}
			in.Match.Shootout = football.Score{Home: &zero, Away: &zero}
			created, err := repo.ImportFixture(ctx, in)
			require.NoError(t, err)
			_, err = pool.Exec(ctx, `UPDATE fixtures SET league_country='England' WHERE id=$1`, created.Binding.FixtureID)
			require.NoError(t, err)
			before, err := fixtures.Get(ctx, created.Binding.FixtureID)
			require.NoError(t, err)
			at := in.ObservedAt.Add(time.Minute)
			in.Match.Home.Name, in.Match.Away.Name, in.Match.Competition.Name = "", "", ""
			in.Match.Competition.Round, in.Match.Competition.Season = "", nil
			in.Match.Clock, in.Match.Score, in.Match.Shootout = football.Clock{}, football.Score{}, football.Score{}
			refreshed, err := repo.RefreshFixtureSchedule(ctx, in.Match, at, nativeFeedPolicy(at))
			require.NoError(t, err)
			require.Equal(t, football.ImportUpdated, refreshed.Outcome)
			after, err := fixtures.Get(ctx, created.Binding.FixtureID)
			require.NoError(t, err)
			require.Equal(t, before.State, after.State)
			require.Equal(t, before.ActivatedAt, after.ActivatedAt)
			require.Equal(t, before.Home, after.Home)
			require.Equal(t, before.Away, after.Away)
			require.Equal(t, before.League, after.League)
			require.Equal(t, before.CreatedAt, after.CreatedAt)
			for _, value := range []*int{after.APIElapsed, after.APIExtra, after.HomeScore, after.AwayScore, after.HomePenalty, after.AwayPenalty} {
				require.NotNil(t, value)
				require.Zero(t, *value)
			}
		})
	}
}

// TestNativeFeedKnownTerminalImportKeepsGrace handles a lost response before initial authority assignment.
func TestNativeFeedKnownTerminalImportKeepsGrace(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	repo, in := pg.NewFootballSourceRepo(pool), nativeFeedImport()
	created, err := repo.ImportFixture(ctx, in)
	require.NoError(t, err)
	// Simulate import commit followed by process loss before PrepareFixtureFeed.
	in.ObservedAt = in.ObservedAt.Add(48 * time.Hour)
	in.Match.Phase, in.Match.FinalStage = football.PhaseFinished, football.FinalStageRegulation
	updated, err := repo.ImportFixture(ctx, in)
	require.NoError(t, err)
	require.Equal(t, football.ImportUpdated, updated.Outcome)
	f, err := fixtures.Get(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, fixture.StateActive, f.State)
	require.Nil(t, f.CompletedAt)
	require.NotNil(t, f.TerminalObservedAt)
	target, err := repo.PrepareFixtureFeed(ctx, created.Binding, nativeFeedPolicy(in.ObservedAt))
	require.NoError(t, err)
	require.NotNil(t, target)
}

// TestNativeFeedRouteChangeRevokesOldSession fences a route-changing response atomically.
func TestNativeFeedRouteChangeRevokesOldSession(t *testing.T) {
	ctx, pool, _ := setupRepo(t)
	repo, in := pg.NewFootballSourceRepo(pool), nativeFeedImport()
	in.Match.Kickoff = in.ObservedAt
	created, err := repo.ImportFixture(ctx, in)
	require.NoError(t, err)
	target, err := repo.PrepareFixtureFeed(ctx, created.Binding, nativeFeedPolicy(in.ObservedAt))
	require.NoError(t, err)
	require.NotNil(t, target)
	claim, err := repo.ClaimSourceSession(ctx, target.Authority, 0, uuid.New(), time.Minute)
	require.NoError(t, err)
	observation := &football.Observation{Match: in.Match, Inventory: football.IncidentInventory{State: football.InventoryComplete, Incidents: []football.Incident{}}}
	observation.Match.Phase = football.PhasePlaying
	delivery := football.SourceDelivery{Ordinal: 1, Continuity: 1, State: football.AcquisitionCatchingUp, Baseline: true, ReceivedAt: in.ObservedAt}
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, delivery, time.Minute)
	require.NoError(t, err)
	delivery.Ordinal, delivery.State, delivery.WireMID, delivery.Observation = 2, football.AcquisitionReady, 1, observation
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, delivery, time.Minute)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE fixture_source_state SET retry_not_before=clock_timestamp()+interval '1 minute',last_failure='rate_limited' WHERE fixture_id=$1`, created.Binding.FixtureID)
	require.NoError(t, err)
	in.Match.Competition.Slug = "eng.fa"
	_, err = repo.RefreshFixtureSchedule(ctx, in.Match, in.ObservedAt.Add(time.Minute), nativeFeedPolicy(in.ObservedAt.Add(time.Minute)))
	require.NoError(t, err)
	current, err := repo.CurrentFixtureFeed(ctx, target.Authority)
	require.NoError(t, err)
	require.NotNil(t, current, "acquisition hold must not stop the durable owner")
	require.Equal(t, "eng.fa", current.League)
	state, err := repo.CurrentSourceState(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, football.AcquisitionUnavailable, state.State)
	require.Nil(t, state.Observation)
	require.NotNil(t, state.RetryNotBefore, "route change must preserve account/source recovery controls")
	var playedAt *time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT play_observed_at FROM fixture_source_refs WHERE fixture_id=$1`, created.Binding.FixtureID).Scan(&playedAt))
	require.NotNil(t, playedAt, "scoreless reader play must remain positive history after revocation")
	delivery.Ordinal, delivery.WireMID = 3, 2
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, delivery, time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence)
}
