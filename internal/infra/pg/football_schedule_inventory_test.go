// Schedule-inventory regressions separate published fixture freshness from reader activation and enforce complete bounded worklists.
package pg_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// TestFootballScheduleInventoryHasNoHiddenHorizon refreshes every eligible retained
// schedule, while played state and a live reader keep their own write ownership.
func TestFootballScheduleInventoryHasNoHiddenHorizon(t *testing.T) {
	ctx, pool, _ := setupRepo(t)
	sources, base := pg.NewFootballSourceRepo(pool), nativeFeedImport()
	var expected []football.FixtureBinding
	for i, tc := range []struct {
		name                  string
		kickoffOffset         time.Duration
		phase                 football.Phase
		leased, regress, want bool
	}{
		{name: "owned_staging_beyond_24_hours", kickoffOffset: 72 * time.Hour, phase: football.PhaseScheduled, want: true},
		{name: "old_postponed", kickoffOffset: -72 * time.Hour, phase: football.PhasePostponed, want: true},
		{name: "disconnected_never_started_active", phase: football.PhaseScheduled, want: true},
		{name: "live_never_started_reader", phase: football.PhaseScheduled, leased: true},
		{name: "played_active", phase: football.PhasePlaying},
		{name: "played_regressed_to_not_started", phase: football.PhasePlaying, regress: true},
		{name: "completed", kickoffOffset: -72 * time.Hour, phase: football.PhaseFinished},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := base
			in.Match.Ref.ID = football.MatchID(strconv.Itoa(401960000 + i))
			in.Match.Kickoff, in.Match.Phase = in.ObservedAt.Add(tc.kickoffOffset), tc.phase
			if tc.phase == football.PhaseFinished {
				in.Match.FinalStage = football.FinalStageRegulation
			}
			created, err := sources.ImportFixture(ctx, in)
			require.NoError(t, err)
			target, err := sources.PrepareFixtureFeed(ctx, created.Binding, nativeFeedPolicy(in.ObservedAt))
			require.NoError(t, err)
			if tc.leased {
				require.NotNil(t, target)
				_, err = sources.ClaimSourceSession(ctx, target.Authority, 0, uuid.New(), 2*time.Minute)
				require.NoError(t, err)
			}
			if tc.regress {
				_, err = pool.Exec(ctx, `UPDATE fixtures SET api_status_short='ns',api_status_long='Not Started' WHERE id=$1`, created.Binding.FixtureID)
				require.NoError(t, err)
			}
			rows, err := sources.ListFixtureScheduleRefresh(ctx, in.ObservedAt)
			require.NoError(t, err)
			if tc.want {
				require.Contains(t, rows, created.Binding)
				expected = append(expected, created.Binding)
			} else {
				require.NotContains(t, rows, created.Binding)
			}
		})
	}
	rows, err := sources.ListFixtureScheduleRefresh(ctx, base.ObservedAt)
	require.NoError(t, err)
	require.ElementsMatch(t, expected, rows)
}

// TestFootballScheduleInventoryFailsExplicitlyOnOverflow accepts the complete
// controller limit and rejects an oversized inventory instead of dropping rows.
func TestFootballScheduleInventoryFailsExplicitlyOnOverflow(t *testing.T) {
	ctx, pool, _ := setupRepo(t)
	sources, in := pg.NewFootballSourceRepo(pool), nativeFeedImport()
	created, err := sources.ImportFixture(ctx, in)
	require.NoError(t, err)
	// Bulk-copy the same validated native fixture shape. This exercises list
	// bounds without making a thousand independent importer transactions.
	insertRange := func(first, last int) {
		t.Helper()
		_, err := pool.Exec(ctx, `INSERT INTO fixtures(id,origin_source,api_status_short,api_status_long,kickoff,
			home_team_id,home_team_name,away_team_id,away_team_name,league_id,league_name,league_season)
			SELECT f.id+n,f.origin_source,f.api_status_short,f.api_status_long,f.kickoff,
			f.home_team_id,f.home_team_name,f.away_team_id,f.away_team_name,f.league_id,f.league_name,f.league_season
			FROM fixtures f CROSS JOIN generate_series($2::int,$3::int) n WHERE f.id=$1`, created.Binding.FixtureID, first, last)
		require.NoError(t, err)
		_, err = pool.Exec(ctx, `INSERT INTO fixture_source_refs(source,external_id,fixture_id,reader_league,route_observed_at)
			SELECT r.source,($4::bigint+n)::text,r.fixture_id+n,r.reader_league,r.route_observed_at
			FROM fixture_source_refs r CROSS JOIN generate_series($2::int,$3::int) n
			WHERE r.fixture_id=$1 AND r.source='espn' AND r.is_current`, created.Binding.FixtureID, first, last, string(in.Match.Ref.ID))
		require.NoError(t, err)
	}
	insertRange(1, 999)
	rows, err := sources.ListFixtureScheduleRefresh(ctx, in.ObservedAt)
	require.NoError(t, err)
	require.Len(t, rows, 1000, "the storage worklist must match the activity's accepted limit")
	insertRange(1000, 1000)
	rows, err = sources.ListFixtureScheduleRefresh(ctx, in.ObservedAt)
	require.ErrorIs(t, err, football.ErrSourceConflict)
	require.Nil(t, rows, "oversized coverage must not be reported as a successful prefix")
	rows, err = sources.ListFixtureFeedCandidates(ctx, in.Match.Kickoff, in.ActivationWindow)
	require.ErrorIs(t, err, football.ErrSourceConflict)
	require.Nil(t, rows, "the shared watchdog worklist must enforce the same complete limit")
}
