// Reviewed cutover regressions prove whole-manifest atomicity and immutable identity preservation in disposable PostgreSQL.
package pg_test

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// footballCutoverManifest builds source observations without a provider call,
// retaining exact canonical orientation while permitting different source names.
func footballCutoverManifest(at time.Time) pg.FootballCutoverManifest {
	season, zero, one, two, ninety := 2026, 0, 1, 2, 90
	completed := pg.FootballCutoverFixture{FixtureID: 99101, HomeTeamID: 40, AwayTeamID: 42,
		CompetitionID: 39, Action: pg.CutoverBindCompleted, ObservedAt: at, EvidenceSHA256: strings.Repeat("a", 64),
		Match: football.Match{Ref: football.MatchRef{Source: football.SourceESPN, ID: "401999101"},
			Kickoff: at.Add(-3 * time.Hour), Home: football.Team{ID: "660", Name: "Source home"}, Away: football.Team{ID: "206", Name: "Source away"},
			Competition: football.Competition{ID: "700", Slug: "eng.1", Name: "Source competition", Season: &season},
			Phase:       football.PhaseFinished, FinalStage: football.FinalStageRegulation,
			Clock: football.Clock{Minute: &ninety, Period: football.PeriodSecondHalf}, Score: football.Score{Home: &two, Away: &one}}}
	future := pg.FootballCutoverFixture{FixtureID: 99102, HomeTeamID: 41, AwayTeamID: 43,
		CompetitionID: 39, Action: pg.CutoverTransferUnplayed, ObservedAt: at, EvidenceSHA256: strings.Repeat("b", 64),
		Match: football.Match{Ref: football.MatchRef{Source: football.SourceESPN, ID: "401999102"},
			Kickoff: at.Add(2 * time.Hour), Home: football.Team{ID: "688", Name: "Source future home"}, Away: football.Team{ID: "207", Name: "Source future away"},
			Competition: football.Competition{ID: "700", Slug: "eng.1", Name: "Source competition", Season: &season},
			Phase:       football.PhaseScheduled, Score: football.Score{Home: &zero, Away: &zero}}}
	return pg.FootballCutoverManifest{Version: pg.FootballCutoverVersion, From: at.Add(-24 * time.Hour), Until: at.Add(3 * 24 * time.Hour),
		ActivationWindowSeconds: 300, UnstartedGraceSeconds: 21600, Fixtures: []pg.FootballCutoverFixture{completed, future},
		Teams: []pg.FootballCutoverTeam{
			{TeamID: 40, SourceTeamID: "660", ObservedAt: at, EvidenceSHA256: completed.EvidenceSHA256},
			{TeamID: 41, SourceTeamID: "688", ObservedAt: at, EvidenceSHA256: future.EvidenceSHA256},
			{TeamID: 42, SourceTeamID: "206", ObservedAt: at, EvidenceSHA256: completed.EvidenceSHA256},
			{TeamID: 43, SourceTeamID: "207", ObservedAt: at, EvidenceSHA256: future.EvidenceSHA256},
		}, Competitions: []pg.FootballCutoverCompetition{
			{CompetitionID: 39, SourceCompetitionID: "700", ObservedAt: at, EvidenceSHA256: completed.EvidenceSHA256},
		}}
}

// footballCutoverFixtureSet registers retained parents through the existing
// backfill rather than letting cutover allocate or infer entity identities.
func footballCutoverFixtureSet(t *testing.T) (context.Context, *pg.Pool, *pg.FootballSourceRepo, pg.FootballCutoverManifest) {
	t.Helper()
	ctx, pool, fixtures := setupRepo(t)
	at := time.Now().UTC().Truncate(time.Microsecond)
	manifest := footballCutoverManifest(at)
	completed := makeStaging(manifest.Fixtures[0].FixtureID, manifest.Fixtures[0].Match.Kickoff)
	require.NoError(t, completed.Activate(completed.Kickoff))
	require.NoError(t, completed.Complete(at))
	completed.APIStatus = fixture.APIStatus{Short: "ft", Long: "Full Time"}
	require.NoError(t, fixtures.Insert(ctx, completed))
	future := makeStaging(manifest.Fixtures[1].FixtureID, manifest.Fixtures[1].Match.Kickoff)
	future.APIStatus.Short = "ns"
	future.Home, future.Away = fixture.Team{ID: 41, Name: "Canonical future home"}, fixture.Team{ID: 43, Name: "Canonical future away"}
	require.NoError(t, fixtures.Insert(ctx, future))
	require.NoError(t, pg.NewFootballIdentityRepo(pool).BackfillLegacy(ctx))
	repo, err := pg.NewFootballSourceRepoWithHealth(pool, providerintegrity.EnforcementEnforce)
	require.NoError(t, err)
	return ctx, pool, repo, manifest
}

// footballCutoverRequest preserves the exact approved plan for lost-response retries.
func footballCutoverRequest(manifest pg.FootballCutoverManifest, plan pg.FootballCutoverPlan) pg.FootballCutoverRequest {
	return pg.FootballCutoverRequest{Manifest: manifest, ExpectedToken: plan.ExpectedToken, OperationID: uuid.New(),
		MappingsReviewed: true, WritersDrained: true}
}

// footballCutoverSnapshot covers mutable cutover rows and nontransactional
// sequence state, so a partial prefix or hidden allocation cannot pass unnoticed.
func footballCutoverSnapshot(t *testing.T, ctx context.Context, pool *pg.Pool) string {
	t.Helper()
	var snapshot string
	require.NoError(t, pool.QueryRow(ctx, `SELECT jsonb_build_array(
		(SELECT jsonb_agg(to_jsonb(f) ORDER BY id) FROM fixtures f),
		(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM football_teams t),
		(SELECT jsonb_agg(to_jsonb(c) ORDER BY id) FROM football_competitions c),
		(SELECT jsonb_agg(to_jsonb(r) ORDER BY source,external_id) FROM team_source_refs r),
		(SELECT jsonb_agg(to_jsonb(r) ORDER BY source,external_id) FROM competition_source_refs r),
		(SELECT jsonb_agg(to_jsonb(r) ORDER BY source,external_id) FROM fixture_source_refs r),
		(SELECT jsonb_agg(to_jsonb(a) ORDER BY fixture_id,authority_epoch) FROM fixture_source_authorities a),
		(SELECT jsonb_agg(to_jsonb(s) ORDER BY fixture_id) FROM fixture_source_state s),
		(SELECT jsonb_agg(to_jsonb(e) ORDER BY id) FROM event_log e),
		(SELECT jsonb_build_array(last_value,is_called) FROM football_team_ids),
		(SELECT jsonb_build_array(last_value,is_called) FROM football_player_ids),
		(SELECT jsonb_build_array(last_value,is_called) FROM football_competition_ids),
		(SELECT jsonb_build_array(last_value,is_called) FROM football_fixture_ids)
	)::text`).Scan(&snapshot))
	return snapshot
}

// TestFootballCutoverBindsAndTransfersOneAtomicManifest preserves display,
// registry priorities and numbers while changing only explicitly reviewed ownership.
func TestFootballCutoverBindsAndTransfersOneAtomicManifest(t *testing.T) {
	ctx, pool, repo, manifest := footballCutoverFixtureSet(t)
	before := footballCutoverSnapshot(t, ctx, pool)
	sequencesBefore := footballCutoverSequences(t, ctx, pool)
	completedBefore, err := pg.NewFixtureRepo(pool).Get(ctx, manifest.Fixtures[0].FixtureID)
	require.NoError(t, err)
	futureBefore, err := pg.NewFixtureRepo(pool).Get(ctx, manifest.Fixtures[1].FixtureID)
	require.NoError(t, err)
	plan, err := repo.PlanFootballCutover(ctx, manifest)
	require.NoError(t, err)
	require.True(t, plan.Eligible, "%+v", plan)
	require.Len(t, plan.ExpectedToken, 64)
	require.Equal(t, before, footballCutoverSnapshot(t, ctx, pool), "dry run must be read-only")
	result, err := repo.ApplyFootballCutover(ctx, footballCutoverRequest(manifest, plan))
	require.NoError(t, err)
	require.True(t, result.Applied)
	require.False(t, result.AlreadyApplied)
	require.Len(t, result.Receipt.Committed, 2)
	require.Len(t, result.Receipt.CommittedTeams, 4)
	require.Len(t, result.Receipt.CommittedCompetitions, 1)
	identities := pg.NewFootballIdentityRepo(pool)
	for _, f := range manifest.Fixtures {
		home, err := identities.ResolveTeam(ctx, football.SourceESPN, f.Match.Home.ID)
		require.NoError(t, err)
		require.Equal(t, f.HomeTeamID, home)
		away, err := identities.ResolveTeam(ctx, football.SourceESPN, f.Match.Away.ID)
		require.NoError(t, err)
		require.Equal(t, f.AwayTeamID, away)
		binding, err := repo.ResolveFixture(ctx, f.Match.Ref)
		require.NoError(t, err)
		require.Equal(t, f.FixtureID, binding.FixtureID)
	}
	competition, err := identities.ResolveCompetition(ctx, football.SourceESPN, "700")
	require.NoError(t, err)
	require.Equal(t, 39, competition)
	priority, err := identities.CompetitionPriority(ctx, competition)
	require.NoError(t, err)
	require.Equal(t, 39, priority)
	completedAfter, err := pg.NewFixtureRepo(pool).Get(ctx, completedBefore.ID)
	require.NoError(t, err)
	futureAfter, err := pg.NewFixtureRepo(pool).Get(ctx, futureBefore.ID)
	require.NoError(t, err)
	require.Equal(t, completedBefore, completedAfter)
	require.Equal(t, futureBefore, futureAfter, "future transfer must not rewrite names, display or priority")
	_, err = repo.CurrentSourceState(ctx, completedBefore.ID)
	require.ErrorIs(t, err, football.ErrSourceNotFound, "completed binding is not source ownership")
	state, err := repo.CurrentSourceState(ctx, futureBefore.ID)
	require.NoError(t, err)
	require.Equal(t, football.SourceESPN, state.Fence.Authority.Match.Source)
	require.EqualValues(t, 1, state.Fence.Authority.Epoch)
	require.Zero(t, state.Fence.Generation)
	require.Nil(t, state.LeaseUntil, "cutover starts no reader")
	var nullScope bool
	var auditCount, teams, leagues, players int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*),bool_and(fixture_id IS NULL AND event_id IS NULL)
		FROM event_log WHERE event_type='football.cutover_applied'`).Scan(&auditCount, &nullScope))
	require.Equal(t, 1, auditCount)
	require.True(t, nullScope)
	require.NoError(t, pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM football_teams),
		(SELECT count(*) FROM football_competitions),(SELECT count(*) FROM football_players)`).Scan(&teams, &leagues, &players))
	require.Equal(t, 4, teams)
	require.Equal(t, 1, leagues)
	require.Zero(t, players)
	require.Equal(t, sequencesBefore, footballCutoverSequences(t, ctx, pool), "reviewed bindings allocate no canonical IDs")
}

// TestFootballCutoverRetryReturnsHistoricalReceiptAndCurrentPlan never repeats a
// transfer after successful ownership has since progressed to real play.
func TestFootballCutoverRetryReturnsHistoricalReceiptAndCurrentPlan(t *testing.T) {
	ctx, pool, repo, manifest := footballCutoverFixtureSet(t)
	plan, err := repo.PlanFootballCutover(ctx, manifest)
	require.NoError(t, err)
	request := footballCutoverRequest(manifest, plan)
	first, err := repo.ApplyFootballCutover(ctx, request)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE fixtures SET state='active',activated_at=clock_timestamp(),
		api_status_short='1h',api_status_long='First Half',api_elapsed=5 WHERE id=$1`, manifest.Fixtures[1].FixtureID)
	require.NoError(t, err)
	before := footballCutoverSnapshot(t, ctx, pool)
	repeated, err := repo.ApplyFootballCutover(ctx, request)
	require.NoError(t, err)
	require.False(t, repeated.Applied)
	require.True(t, repeated.AlreadyApplied)
	require.Equal(t, first.Receipt, repeated.Receipt)
	require.False(t, repeated.Current.Eligible)
	require.Equal(t, before, footballCutoverSnapshot(t, ctx, pool), "an old receipt cannot rerun lifecycle work")
	request.ExpectedToken = strings.Repeat("c", 64)
	_, err = repo.ApplyFootballCutover(ctx, request)
	require.ErrorIs(t, err, football.ErrSourceConflict)
}

// TestFootballCutoverAuditFailureRollsBackEveryBinding proves that even a valid
// completed prefix cannot survive failure at the global receipt boundary.
func TestFootballCutoverAuditFailureRollsBackEveryBinding(t *testing.T) {
	ctx, pool, repo, manifest := footballCutoverFixtureSet(t)
	plan, err := repo.PlanFootballCutover(ctx, manifest)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `CREATE FUNCTION reject_cutover_audit() RETURNS trigger AS $$
		BEGIN IF NEW.event_type='football.cutover_applied' THEN RAISE EXCEPTION 'forced cutover audit failure'; END IF; RETURN NEW; END $$ LANGUAGE plpgsql;
		CREATE TRIGGER reject_cutover_audit BEFORE INSERT ON event_log FOR EACH ROW EXECUTE FUNCTION reject_cutover_audit()`)
	require.NoError(t, err)
	before := footballCutoverSnapshot(t, ctx, pool)
	_, err = repo.ApplyFootballCutover(ctx, footballCutoverRequest(manifest, plan))
	require.ErrorContains(t, err, "forced cutover audit failure")
	require.Equal(t, before, footballCutoverSnapshot(t, ctx, pool))
}

// TestFootballCutoverRejectsStalePlan rejects changes that occur after operator review.
func TestFootballCutoverRejectsStalePlan(t *testing.T) {
	for _, change := range []string{"clock", "identity", "reference", "authority", "removed event"} {
		t.Run(change, func(t *testing.T) {
			ctx, pool, repo, manifest := footballCutoverFixtureSet(t)
			plan, err := repo.PlanFootballCutover(ctx, manifest)
			require.NoError(t, err)
			f := manifest.Fixtures[1]
			switch change {
			case "clock":
				_, err = pool.Exec(ctx, `UPDATE fixtures SET api_elapsed=0 WHERE id=$1`, f.FixtureID)
			case "identity":
				_, err = pool.Exec(ctx, `UPDATE fixtures SET home_team_id=40 WHERE id=$1`, f.FixtureID)
			case "reference":
				err = pg.NewFootballIdentityRepo(pool).BindTeam(ctx, football.SourceESPN, f.Match.Home.ID, f.HomeTeamID)
			case "authority":
				binding := football.FixtureBinding{FixtureID: f.FixtureID, Match: football.MatchRef{Source: football.SourceAPIFootball, ID: football.MatchID(strconv.FormatInt(f.FixtureID, 10))}}
				require.NoError(t, repo.BindFixture(ctx, binding))
				_, err = repo.AssignAuthority(ctx, binding, 0)
			case "removed event":
				playerID, name := 999, "Historical scorer"
				e := event.New(f.FixtureID, event.Team{ID: f.HomeTeamID, Name: "Canonical future home"}, event.Player{ID: &playerID, Name: &name},
					event.TypeGoal, "Normal Goal", 1, nil, 1, time.Now().UTC())
				reason := event.RemovalVAR
				e.Removed, e.RemovedReason = true, &reason
				now := time.Now().UTC()
				e.RemovedAt = &now
				err = pg.NewEventRepo(pool).Insert(ctx, e, "cutover-history")
			}
			require.NoError(t, err)
			before := footballCutoverSnapshot(t, ctx, pool)
			_, err = repo.ApplyFootballCutover(ctx, footballCutoverRequest(manifest, plan))
			require.Error(t, err)
			require.Equal(t, before, footballCutoverSnapshot(t, ctx, pool))
		})
	}
}

// TestFootballCutoverPlanRejectsUnsafeInventory keeps immutable mistakes out of
// the transaction rather than partially binding the first valid historical row.
func TestFootballCutoverPlanRejectsUnsafeInventory(t *testing.T) {
	for _, tc := range []struct {
		name  string
		block pg.FootballCutoverBlock
	}{
		{"orientation", pg.CutoverIdentityChanged}, {"epoch", pg.CutoverEpochChanged},
		{"canonical played", pg.CutoverPlayedOrInflight}, {"source not terminal", pg.CutoverSourceNotTerminal},
		{"source played history", pg.CutoverPlayedOrInflight}, {"legacy live lease", pg.CutoverPlayedOrInflight},
		{"reference conflict", pg.CutoverReferenceConflict}, {"fixture reference conflict", pg.CutoverReferenceConflict},
		{"missing parent", pg.CutoverMissingParent}, {"missing fixture", pg.CutoverMissingFixture},
		{"old evidence", pg.CutoverStaleObservation}, {"future evidence", pg.CutoverStaleObservation},
		{"unlisted staging", pg.CutoverUnlistedFixtures}, {"unlisted completed", pg.CutoverUnlistedFixtures},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, pool, repo, manifest := footballCutoverFixtureSet(t)
			switch tc.name {
			case "orientation":
				manifest.Fixtures[1].HomeTeamID, manifest.Fixtures[1].AwayTeamID = 43, 41
				manifest.Fixtures[1].Match.Home, manifest.Fixtures[1].Match.Away = manifest.Fixtures[1].Match.Away, manifest.Fixtures[1].Match.Home
			case "epoch":
				manifest.Fixtures[1].ExpectedEpoch = 1
			case "canonical played":
				_, err := pool.Exec(ctx, `UPDATE fixtures SET api_elapsed=1 WHERE id=$1`, manifest.Fixtures[1].FixtureID)
				require.NoError(t, err)
			case "source played history", "legacy live lease":
				f := &manifest.Fixtures[1]
				binding := football.FixtureBinding{FixtureID: f.FixtureID, Match: football.MatchRef{Source: football.SourceAPIFootball, ID: "99102"}}
				require.NoError(t, repo.BindFixture(ctx, binding))
				if tc.name == "source played history" {
					_, err := pool.Exec(ctx, `UPDATE fixture_source_refs SET play_observed_at=clock_timestamp() WHERE fixture_id=$1`, f.FixtureID)
					require.NoError(t, err)
				} else {
					authority, err := repo.AssignAuthority(ctx, binding, 0)
					require.NoError(t, err)
					f.ExpectedEpoch = authority.Epoch
					_, err = pool.Exec(ctx, `UPDATE fixture_source_state SET session_generation=1,session_id=$2,
						lease_until=clock_timestamp()+interval '1 minute' WHERE fixture_id=$1`, f.FixtureID, uuid.New())
					require.NoError(t, err)
				}
			case "source not terminal":
				manifest.Fixtures[0].Match.Phase, manifest.Fixtures[0].Match.FinalStage = football.PhasePlaying, football.FinalStageUnknown
			case "reference conflict":
				require.NoError(t, pg.NewFootballIdentityRepo(pool).BindTeam(ctx, football.SourceESPN, manifest.Fixtures[1].Match.Home.ID, 43))
			case "fixture reference conflict":
				require.NoError(t, repo.BindFixture(ctx, football.FixtureBinding{FixtureID: manifest.Fixtures[0].FixtureID, Match: manifest.Fixtures[1].Match.Ref}))
			case "missing parent":
				_, err := pool.Exec(ctx, `DELETE FROM team_source_refs WHERE team_id=41`)
				require.NoError(t, err)
				_, err = pool.Exec(ctx, `DELETE FROM football_teams WHERE id=41`)
				require.NoError(t, err)
			case "missing fixture":
				manifest.Fixtures[1].FixtureID = 99999
			case "old evidence":
				manifest.Fixtures[1].ObservedAt = time.Now().UTC().Add(-16 * time.Minute)
			case "future evidence":
				manifest.Fixtures[1].ObservedAt = time.Now().UTC().Add(time.Minute)
			case "unlisted staging", "unlisted completed":
				// Outstanding fixtures are included even outside the retained-history window.
				additional := makeStaging(99103, manifest.From.Add(-time.Hour))
				if tc.name == "unlisted completed" {
					additional.Kickoff = manifest.From
					require.NoError(t, additional.Activate(additional.Kickoff))
					require.NoError(t, additional.Complete(time.Now().UTC()))
				}
				require.NoError(t, pg.NewFixtureRepo(pool).Insert(ctx, additional))
			}
			before := footballCutoverSnapshot(t, ctx, pool)
			plan, err := repo.PlanFootballCutover(ctx, manifest)
			require.NoError(t, err)
			require.False(t, plan.Eligible, "%+v", plan)
			blocks := append([]pg.FootballCutoverBlock{}, plan.Blocked...)
			for _, item := range plan.Items {
				blocks = append(blocks, item.Blocked...)
			}
			for _, item := range append(plan.Teams, plan.Competitions...) {
				blocks = append(blocks, item.Blocked...)
			}
			require.Contains(t, blocks, tc.block)
			require.Equal(t, before, footballCutoverSnapshot(t, ctx, pool))
		})
	}
}

// footballCutoverSequences isolates the nontransactional allocator state from
// legitimate mapping and authority writes in a successful cutover.
func footballCutoverSequences(t *testing.T, ctx context.Context, pool *pg.Pool) string {
	t.Helper()
	var state string
	require.NoError(t, pool.QueryRow(ctx, `SELECT jsonb_build_array(
		(SELECT jsonb_build_array(last_value,is_called) FROM football_team_ids),
		(SELECT jsonb_build_array(last_value,is_called) FROM football_player_ids),
		(SELECT jsonb_build_array(last_value,is_called) FROM football_competition_ids),
		(SELECT jsonb_build_array(last_value,is_called) FROM football_fixture_ids))::text`).Scan(&state))
	return state
}

// TestFootballCutoverBoundsRetainedInventory cannot approve a silently truncated
// table and excludes only completed history outside the explicit half-open window.
func TestFootballCutoverBoundsRetainedInventory(t *testing.T) {
	ctx, pool, repo, manifest := footballCutoverFixtureSet(t)
	for i, kickoff := range []time.Time{manifest.From.Add(-time.Microsecond), manifest.Until} {
		f := makeStaging(int64(99200+i), kickoff)
		require.NoError(t, f.Activate(kickoff))
		require.NoError(t, f.Complete(kickoff.Add(time.Hour)))
		require.NoError(t, pg.NewFixtureRepo(pool).Insert(ctx, f))
	}
	plan, err := repo.PlanFootballCutover(ctx, manifest)
	require.NoError(t, err)
	require.True(t, plan.Eligible, "%+v", plan)
	for i := 0; i < pg.MaximumFootballCutoverFixtures-1; i++ {
		require.NoError(t, pg.NewFixtureRepo(pool).Insert(ctx, makeStaging(int64(100000+i), manifest.From.Add(-time.Hour))))
	}
	before := footballCutoverSnapshot(t, ctx, pool)
	plan, err = repo.PlanFootballCutover(ctx, manifest)
	require.NoError(t, err)
	require.False(t, plan.Eligible)
	require.Contains(t, plan.Blocked, pg.CutoverInventoryTooLarge)
	require.Contains(t, plan.Blocked, pg.CutoverUnlistedFixtures)
	require.LessOrEqual(t, len(plan.UnlistedFixtureIDs), pg.MaximumFootballCutoverFixtures+1)
	require.Equal(t, before, footballCutoverSnapshot(t, ctx, pool))
}

// TestFootballCutoverPreparesOnlyReviewedTracking reuses the existing due and
// overdue policy, without creating a reader session or invoking a workflow.
func TestFootballCutoverPreparesOnlyReviewedTracking(t *testing.T) {
	for _, scenario := range []string{"due staging", "overdue active ns", "overdue active pst"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, pool, repo, manifest := footballCutoverFixtureSet(t)
			f := &manifest.Fixtures[1]
			f.Match.Kickoff = f.ObservedAt.Add(-time.Minute)
			state, status := "staging", "ns"
			var activated *time.Time
			if scenario != "due staging" {
				f.Match.Kickoff, state = f.ObservedAt.Add(-7*time.Hour), "active"
				activated = &f.Match.Kickoff
				if scenario == "overdue active pst" {
					status, f.Match.Phase = "pst", football.PhasePostponed
				}
			}
			_, err := pool.Exec(ctx, `UPDATE fixtures SET kickoff=$2,state=$3,api_status_short=$4,activated_at=$5 WHERE id=$1`,
				f.FixtureID, f.Match.Kickoff, state, status, activated)
			require.NoError(t, err)
			plan, err := repo.PlanFootballCutover(ctx, manifest)
			require.NoError(t, err)
			require.True(t, plan.Eligible, "%+v", plan)
			_, err = repo.ApplyFootballCutover(ctx, footballCutoverRequest(manifest, plan))
			require.NoError(t, err)
			retained, err := pg.NewFixtureRepo(pool).Get(ctx, f.FixtureID)
			require.NoError(t, err)
			if scenario == "due staging" {
				require.Equal(t, fixture.StateActive, retained.State)
				require.NotNil(t, retained.ActivatedAt)
			} else {
				require.Equal(t, fixture.StateStaging, retained.State)
				require.Nil(t, retained.ActivatedAt)
			}
			source, err := repo.CurrentSourceState(ctx, f.FixtureID)
			require.NoError(t, err)
			require.Equal(t, football.SourceESPN, source.Fence.Authority.Match.Source)
			require.Zero(t, source.Fence.Generation)
			require.Nil(t, source.LeaseUntil)
		})
	}
}

// TestFootballCutoverConcurrentRetryCommitsOnce serializes a lost-response retry
// before checking its global receipt, then refuses a new operation on native ownership.
func TestFootballCutoverConcurrentRetryCommitsOnce(t *testing.T) {
	ctx, pool, repo, manifest := footballCutoverFixtureSet(t)
	plan, err := repo.PlanFootballCutover(ctx, manifest)
	require.NoError(t, err)
	request := footballCutoverRequest(manifest, plan)
	type outcome struct {
		result pg.FootballCutoverResult
		err    error
	}
	results := make(chan outcome, 2)
	for i := 0; i < 2; i++ {
		go func() {
			result, err := repo.ApplyFootballCutover(ctx, request)
			results <- outcome{result, err}
		}()
	}
	first, second := <-results, <-results
	require.NoError(t, first.err)
	require.NoError(t, second.err)
	require.NotEqual(t, first.result.Applied, second.result.Applied)
	require.NotEqual(t, first.result.AlreadyApplied, second.result.AlreadyApplied)
	require.Equal(t, first.result.Receipt, second.result.Receipt)
	var audits int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_log WHERE event_type='football.cutover_applied'`).Scan(&audits))
	require.Equal(t, 1, audits)
	request.OperationID = uuid.New()
	before := footballCutoverSnapshot(t, ctx, pool)
	refused, err := repo.ApplyFootballCutover(ctx, request)
	require.ErrorIs(t, err, football.ErrSourceFence)
	require.False(t, refused.Current.Eligible)
	require.Contains(t, refused.Current.Items[1].Blocked, pg.CutoverAlreadyNative)
	require.Equal(t, before, footballCutoverSnapshot(t, ctx, pool))
}
