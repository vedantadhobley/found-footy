// Schedule regressions keep acquired header reuse independent of early ownership and live football evidence.
package pg_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// TestFootballScheduleImportReusesOwnedHeader reproduces rediscovery discarding
// a newer kickoff after ordinary early ownership, even without a reader.
func TestFootballScheduleImportReusesOwnedHeader(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	sources, in := pg.NewFootballSourceRepo(pool), nativeFeedImport()
	in.Match.Kickoff = in.ObservedAt.Add(48 * time.Hour)
	in.Match.Competition.Country, in.Match.Competition.Round = "", ""
	created, err := sources.ImportFixture(ctx, in)
	require.NoError(t, err)
	target, err := sources.PrepareFixtureFeed(ctx, created.Binding, nativeFeedPolicy(in.ObservedAt))
	require.NoError(t, err)
	require.Nil(t, target)
	before, err := fixtures.Get(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	_, beforeSource := countryMetadataSnapshot(t, ctx, pool, before.ID)
	owner, err := sources.CurrentSourceState(ctx, before.ID)
	require.NoError(t, err)

	in.ObservedAt = in.ObservedAt.Add(time.Minute)
	in.Match.Kickoff = in.Match.Kickoff.Add(24 * time.Hour)
	in.Match.Competition.Country, in.Match.Competition.Round = "England", "League Phase"
	in.Match.Home.Name = "Corrected Home"
	updated, err := sources.ImportFixture(ctx, in)
	require.NoError(t, err)
	require.Equal(t, created.Binding, updated.Binding)
	require.Equal(t, football.ImportUpdated, updated.Outcome)
	after, err := fixtures.Get(ctx, before.ID)
	require.NoError(t, err)
	expected, err := fixture.RefreshFootballSchedule(before, in.Match, in.ObservedAt, in.ActivationWindow)
	require.NoError(t, err)
	require.True(t, expected.Kickoff.Equal(after.Kickoff))
	require.NotNil(t, after.LastPolledAt)
	require.True(t, expected.LastPolledAt.Equal(*after.LastPolledAt))
	expected.Kickoff, expected.LastPolledAt = after.Kickoff, after.LastPolledAt // Compare timestamps by instant, not location pointer.
	expected.UpdatedAt = after.UpdatedAt                                        // PostgreSQL owns this trigger timestamp.
	require.Equal(t, expected, after)
	require.Equal(t, fixture.StateStaging, after.State)
	require.Equal(t, before.LastActivityAt, after.LastActivityAt)
	_, afterSource := countryMetadataSnapshot(t, ctx, pool, before.ID)
	require.JSONEq(t, string(beforeSource), string(afterSource), "a header refresh must not renew or replace a reader")
	retainedOwner, err := sources.CurrentSourceState(ctx, before.ID)
	require.NoError(t, err)
	require.Equal(t, owner, retainedOwner)

	retry, err := sources.ImportFixture(ctx, in)
	require.NoError(t, err)
	require.Equal(t, created.Binding, retry.Binding)
	require.Equal(t, football.ImportNoop, retry.Outcome)
	afterRetry, err := fixtures.Get(ctx, before.ID)
	require.NoError(t, err)
	require.Equal(t, after, afterRetry, "lost commit acknowledgement cannot apply the schedule twice")
	older := in
	older.ObservedAt = in.ObservedAt.Add(-time.Second)
	older.Match.Kickoff = in.Match.Kickoff.Add(24 * time.Hour)
	stale, err := sources.ImportFixture(ctx, older)
	require.NoError(t, err)
	require.Equal(t, football.ImportNoop, stale.Outcome)
	retained, err := fixtures.Get(ctx, before.ID)
	require.NoError(t, err)
	require.Equal(t, after, retained)
}

// TestFootballScheduleRejectsOlderAcquiredHeader preserves acquisition ordering
// even when a live lease prevented the newest header's original application.
func TestFootballScheduleRejectsOlderAcquiredHeader(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	sources := pg.NewFootballSourceRepo(pool)
	for index, refresh := range []bool{false, true} {
		writer := map[bool]string{false: "import", true: "refresh"}[refresh]
		t.Run(writer, func(t *testing.T) {
			in := nativeFeedImport()
			in.Match.Ref.ID = football.MatchID(fmt.Sprintf("40198600%d", index))
			in.Match.Kickoff = in.ObservedAt
			created, err := sources.ImportFixture(ctx, in)
			require.NoError(t, err)
			target, err := sources.PrepareFixtureFeed(ctx, created.Binding, nativeFeedPolicy(in.ObservedAt))
			require.NoError(t, err)
			require.NotNil(t, target)
			_, err = sources.ClaimSourceSession(ctx, target.Authority, 0, uuid.New(), time.Minute)
			require.NoError(t, err)
			newer := in
			newer.ObservedAt = in.ObservedAt.Add(2 * time.Minute)
			newer.Match.Kickoff = in.Match.Kickoff.Add(72 * time.Hour)
			blocked, err := footballMetadataWrite(ctx, sources, newer, refresh)
			require.NoError(t, err)
			require.Equal(t, football.ImportNoop, blocked.Outcome, "a live lease protects the schedule")
			_, err = pool.Exec(ctx, `UPDATE fixture_source_state SET lease_until=clock_timestamp()-interval '1 second' WHERE fixture_id=$1`, created.Binding.FixtureID)
			require.NoError(t, err)
			before, err := fixtures.Get(ctx, created.Binding.FixtureID)
			require.NoError(t, err)
			_, beforeSource := countryMetadataSnapshot(t, ctx, pool, before.ID)
			older := in
			older.ObservedAt = in.ObservedAt.Add(time.Minute)
			older.Match.Kickoff = in.Match.Kickoff.Add(24 * time.Hour)
			stale, err := footballMetadataWrite(ctx, sources, older, refresh)
			require.NoError(t, err)
			require.Equal(t, football.ImportNoop, stale.Outcome, "last applied time alone cannot authorize an older acquired header")
			after, err := fixtures.Get(ctx, before.ID)
			require.NoError(t, err)
			require.Equal(t, before, after)
			_, afterSource := countryMetadataSnapshot(t, ctx, pool, before.ID)
			require.JSONEq(t, string(beforeSource), string(afterSource))
			applied, err := footballMetadataWrite(ctx, sources, newer, refresh)
			require.NoError(t, err)
			require.Equal(t, football.ImportUpdated, applied.Outcome, "the latest unapplied header remains retryable")
			latest, err := fixtures.Get(ctx, before.ID)
			require.NoError(t, err)
			require.True(t, newer.Match.Kickoff.Equal(latest.Kickoff))
		})
	}
}

// TestFootballScheduleImportResumptionUsesPriorEvidence keeps first live/final
// headers actionable without direct-completing a previously tracked fixture.
func TestFootballScheduleImportResumptionUsesPriorEvidence(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	sources := pg.NewFootballSourceRepo(pool)
	for index, phase := range []football.Phase{football.PhasePlaying, football.PhaseFinished} {
		t.Run(string(phase), func(t *testing.T) {
			in := nativeFeedImport()
			in.Match.Ref.ID = football.MatchID(fmt.Sprintf("40198700%d", index))
			in.Match.Kickoff = in.ObservedAt.Add(-72 * time.Hour)
			created, err := sources.ImportFixture(ctx, in)
			require.NoError(t, err)
			target, err := sources.PrepareFixtureFeed(ctx, created.Binding, nativeFeedPolicy(in.ObservedAt))
			require.NoError(t, err)
			require.Nil(t, target, "expired unstarted fixtures must not start a reader")
			before, err := fixtures.Get(ctx, created.Binding.FixtureID)
			require.NoError(t, err)
			require.Equal(t, fixture.StateStaging, before.State)
			in.ObservedAt = in.ObservedAt.Add(time.Minute)
			in.Match.Phase = phase
			zero := 0
			in.Match.Score = football.Score{Home: &zero, Away: &zero}
			if phase == football.PhaseFinished {
				in.Match.FinalStage = football.FinalStageRegulation
			} else {
				in.Match.Clock = football.Clock{Minute: &zero}
			}
			updated, err := sources.ImportFixture(ctx, in)
			require.NoError(t, err)
			require.Equal(t, created.Binding, updated.Binding)
			require.Equal(t, football.ImportUpdated, updated.Outcome)
			after, err := fixtures.Get(ctx, before.ID)
			require.NoError(t, err)
			require.Equal(t, fixture.StateActive, after.State)
			require.Nil(t, after.CompletedAt)
			require.Equal(t, before.LastActivityAt, after.LastActivityAt)
			if phase == football.PhaseFinished {
				require.NotNil(t, after.TerminalObservedAt, "tracked final results still require reader settlement and grace")
			} else {
				require.Nil(t, after.TerminalObservedAt)
			}
			target, err = sources.PrepareFixtureFeed(ctx, created.Binding, nativeFeedPolicy(in.ObservedAt))
			require.NoError(t, err)
			require.NotNil(t, target)
			require.EqualValues(t, 1, target.Authority.Epoch)
			retry, err := sources.ImportFixture(ctx, in)
			require.NoError(t, err)
			require.Equal(t, football.ImportNoop, retry.Outcome)
		})
	}
}

// TestFootballScheduleWritersPreserveExistingPlayAndLeases proves that reusing
// import headers never turns missing events or an NS regression into permission.
func TestFootballScheduleWritersPreserveExistingPlayAndLeases(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	sources := pg.NewFootballSourceRepo(pool)
	for _, refresh := range []bool{false, true} {
		for index, evidence := range []string{"reader-lease", "source-play", "scoreless-play", "positive-clock", "positive-score"} {
			writer := map[bool]string{false: "import", true: "refresh"}[refresh]
			t.Run(writer+"/"+evidence, func(t *testing.T) {
				in := nativeFeedImport()
				in.Match.Ref.ID = football.MatchID(fmt.Sprintf("401980%03d", index+map[bool]int{false: 0, true: 10}[refresh]))
				in.Match.Kickoff = in.ObservedAt
				created, err := sources.ImportFixture(ctx, in)
				require.NoError(t, err)
				target, err := sources.PrepareFixtureFeed(ctx, created.Binding, nativeFeedPolicy(in.ObservedAt))
				require.NoError(t, err)
				require.NotNil(t, target)
				switch index {
				case 0:
					_, err = sources.ClaimSourceSession(ctx, target.Authority, 0, uuid.New(), time.Minute)
				case 1:
					_, err = pool.Exec(ctx, `UPDATE fixture_source_refs SET play_observed_at=$2 WHERE fixture_id=$1`, created.Binding.FixtureID, in.ObservedAt)
				case 2:
					_, err = pool.Exec(ctx, `UPDATE fixtures SET api_status_short='1h',api_elapsed=0,home_score=0,away_score=0 WHERE id=$1`, created.Binding.FixtureID)
				case 3:
					_, err = pool.Exec(ctx, `UPDATE fixtures SET api_elapsed=1 WHERE id=$1`, created.Binding.FixtureID)
				case 4:
					_, err = pool.Exec(ctx, `UPDATE fixtures SET home_score=1 WHERE id=$1`, created.Binding.FixtureID)
				}
				require.NoError(t, err)
				before, err := fixtures.Get(ctx, created.Binding.FixtureID)
				require.NoError(t, err)
				_, beforeSource := countryMetadataSnapshot(t, ctx, pool, before.ID)
				in.ObservedAt = in.ObservedAt.Add(time.Minute)
				in.Match.Kickoff = in.Match.Kickoff.Add(72 * time.Hour)
				in.Match.Home.Name = "Must Not Replace Live Home"
				result, err := footballMetadataWrite(ctx, sources, in, refresh)
				require.NoError(t, err)
				require.Equal(t, football.ImportNoop, result.Outcome)
				after, err := fixtures.Get(ctx, before.ID)
				require.NoError(t, err)
				require.Equal(t, before, after)
				_, afterSource := countryMetadataSnapshot(t, ctx, pool, before.ID)
				require.JSONEq(t, string(beforeSource), string(afterSource))
			})
		}
	}
}

// TestFootballScheduleWaitsForConcurrentPlay makes a live transaction win while
// each schedule writer waits for the fixture, without relying on a lease guard.
func TestFootballScheduleWaitsForConcurrentPlay(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	sources := pg.NewFootballSourceRepo(pool)
	for index, refresh := range []bool{false, true} {
		writer := map[bool]string{false: "import", true: "refresh"}[refresh]
		t.Run(writer, func(t *testing.T) {
			in := nativeFeedImport()
			in.Match.Ref.ID = football.MatchID(fmt.Sprintf("40198900%d", index))
			created, err := sources.ImportFixture(ctx, in)
			require.NoError(t, err)
			_, err = sources.PrepareFixtureFeed(ctx, created.Binding, nativeFeedPolicy(in.ObservedAt))
			require.NoError(t, err)
			in.ObservedAt = in.ObservedAt.Add(time.Minute)
			in.Match.Kickoff = in.Match.Kickoff.Add(24 * time.Hour)
			writeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			liveTx, err := pool.Begin(ctx)
			require.NoError(t, err)
			defer func() { _ = liveTx.Rollback(ctx) }()
			var livePID int32
			require.NoError(t, liveTx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&livePID))
			var lockedID int64
			require.NoError(t, liveTx.QueryRow(ctx, `SELECT id FROM fixtures WHERE id=$1 FOR UPDATE`, created.Binding.FixtureID).Scan(&lockedID))
			done := make(chan error, 1)
			go func() {
				_, err := footballMetadataWrite(writeCtx, sources, in, refresh)
				done <- err
			}()
			require.Eventually(t, func() bool {
				var blocked bool
				err := pool.QueryRow(writeCtx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity a
					WHERE a.datname=current_database() AND a.wait_event_type='Lock'
					AND a.query LIKE '%FROM fixtures WHERE id=$1 FOR UPDATE%'
					AND $1=ANY(pg_blocking_pids(a.pid)))`, livePID).Scan(&blocked)
				return err == nil && blocked
			}, 5*time.Second, 10*time.Millisecond)
			liveAt := in.ObservedAt.Add(time.Minute)
			_, err = liveTx.Exec(ctx, `UPDATE fixtures SET state='active',activated_at=$2,
				api_status_short='1h',api_status_long='First Half',api_elapsed=3,
				home_score=1,away_score=0,last_polled_at=$2 WHERE id=$1`, created.Binding.FixtureID, liveAt)
			require.NoError(t, err)
			require.NoError(t, liveTx.Commit(ctx))
			select {
			case err := <-done:
				require.NoError(t, err)
			case <-writeCtx.Done():
				t.Fatalf("schedule writer did not drain after live commit: %v", writeCtx.Err())
			}
			after, err := fixtures.Get(ctx, created.Binding.FixtureID)
			require.NoError(t, err)
			require.Equal(t, fixture.StateActive, after.State)
			require.Equal(t, 3, *after.APIElapsed)
			require.Equal(t, 1, *after.HomeScore)
			require.True(t, liveAt.Equal(*after.LastPolledAt))
			require.False(t, in.Match.Kickoff.Equal(after.Kickoff))
		})
	}
}
