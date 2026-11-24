// Native fixture import regressions exercise atomic allocation and protected history in disposable Postgres.
package pg_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// nativeFixtureImport supplies explicit source identity, season and product priority.
func nativeFixtureImport() football.FixtureImport {
	season := 2026
	observed := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	return football.FixtureImport{
		Match: football.Match{
			Ref: football.MatchRef{Source: football.SourceESPN, ID: "401999999"}, Kickoff: observed.Add(48 * time.Hour),
			Home: football.Team{ID: "espn-home", Name: "Native Home"}, Away: football.Team{ID: "espn-away", Name: "Native Away"},
			Competition: football.Competition{ID: "espn-competition", Slug: "eng.1", Name: "Native Competition", Season: &season, Round: "Round of 32"},
			Phase:       football.PhaseScheduled,
		},
		CompetitionPriority: 7, ObservedAt: observed, ActivationWindow: 5 * time.Minute,
	}
}

// TestFootballFixtureImportIsAtomicAndRetryIdempotent preserves retained numbers and never assigns a reader implicitly.
func TestFootballFixtureImportIsAtomicAndRetryIdempotent(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	legacyID := int64(97401)
	require.NoError(t, fixtures.Insert(ctx, makeStaging(legacyID, time.Now().UTC())))
	identities := pg.NewFootballIdentityRepo(pool)
	require.NoError(t, identities.BackfillLegacy(ctx))
	repo, in := pg.NewFootballSourceRepo(pool), nativeFixtureImport()
	in.Match.Competition.Country = "England"
	created, err := repo.ImportFixture(ctx, in)
	require.NoError(t, err)
	require.Equal(t, football.ImportCreated, created.Outcome)
	require.Greater(t, created.Binding.FixtureID, legacyID)
	require.NotEqual(t, int64(401999999), created.Binding.FixtureID, "ESPN match numbers are not canonical allocation")
	retry, err := repo.ImportFixture(ctx, in)
	require.NoError(t, err)
	require.Equal(t, created.Binding, retry.Binding)
	require.Equal(t, football.ImportNoop, retry.Outcome)
	f, err := fixtures.Get(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, fixture.StateStaging, f.State)
	require.Equal(t, football.SourceESPN, f.OriginSource)
	require.Greater(t, f.Home.ID, 42)
	require.Greater(t, f.League.ID, 39)
	require.Equal(t, 7, f.League.Priority)
	_, err = fixtures.StoreFromIngest(ctx, f)
	require.ErrorIs(t, err, football.ErrSourceConflict, "native input must not enter the raw legacy ingest command")
	require.Equal(t, "Round of 32", f.League.Round)
	require.Equal(t, "England", f.League.Country)
	require.Nil(t, f.APIElapsed)
	require.Nil(t, f.HomeScore)
	byIDs, err := fixtures.GetByIDs(ctx, []int64{f.ID})
	require.NoError(t, err)
	require.Len(t, byIDs, 1)
	require.Equal(t, f, byIDs[0])
	window, err := fixtures.ListPublicWindow(ctx, 14)
	require.NoError(t, err)
	var nativeWindow *fixture.Fixture
	for _, candidate := range window {
		if candidate.ID == f.ID {
			nativeWindow = candidate
		}
	}
	require.Equal(t, f, nativeWindow)
	search, err := fixtures.SearchPublicFixtures(ctx, "Native Home", 20, 14)
	require.NoError(t, err)
	require.Len(t, search, 1)
	require.Equal(t, f, search[0].Fixture)
	_, err = repo.CurrentSourceState(ctx, f.ID)
	require.ErrorIs(t, err, football.ErrSourceNotFound)
	var effects int
	require.NoError(t, pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM events)+(SELECT count(*) FROM event_log)+(SELECT count(*) FROM fixture_source_authorities)`).Scan(&effects))
	require.Zero(t, effects, "import does not launch discovery, create incident history or assign ownership")
	require.NoError(t, identities.BackfillLegacy(ctx))
	_, err = identities.ResolveTeam(ctx, football.SourceAPIFootball, football.TeamID(strconv.Itoa(f.Home.ID)))
	require.ErrorIs(t, err, football.ErrSourceNotFound, "native provenance must not fabricate legacy team refs")
	_, err = identities.ResolveCompetition(ctx, football.SourceAPIFootball, football.CompetitionID(strconv.Itoa(f.League.ID)))
	require.ErrorIs(t, err, football.ErrSourceNotFound)
	_, err = pool.Exec(ctx, `UPDATE fixtures SET origin_source='api-football' WHERE id=$1`, f.ID)
	require.ErrorContains(t, err, "creation source is immutable")
	_, err = pool.Exec(ctx, `UPDATE fixture_source_refs SET is_current=false WHERE fixture_id=$1`, f.ID)
	require.NoError(t, err)
	_, err = repo.ImportFixture(ctx, in)
	require.ErrorIs(t, err, football.ErrSourceConflict, "historical aliases resolve for history but cannot import current data")
	resolved, err := repo.ResolveFixture(ctx, in.Match.Ref)
	require.NoError(t, err)
	require.Equal(t, created.Binding, resolved)
}

// TestFootballFixtureImportRefreshesOnlyNewerUnplayedSchedules accepts kickoff/date corrections without changing canonical identity.
func TestFootballFixtureImportRefreshesOnlyNewerUnplayedSchedules(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	repo, in := pg.NewFootballSourceRepo(pool), nativeFixtureImport()
	created, err := repo.ImportFixture(ctx, in)
	require.NoError(t, err)
	original, err := fixtures.Get(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	in.Match.Kickoff = in.Match.Kickoff.Add(72 * time.Hour)
	in.Match.Home.Name, in.Match.Competition.Round = "Corrected Home", "Quarterfinals"
	in.ObservedAt = in.ObservedAt.Add(time.Minute)
	in.CompetitionPriority = 999
	updated, err := repo.ImportFixture(ctx, in)
	require.NoError(t, err)
	require.Equal(t, football.ImportUpdated, updated.Outcome)
	require.Equal(t, created.Binding, updated.Binding)
	stored, err := fixtures.Get(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, fixture.StateStaging, stored.State)
	require.True(t, in.Match.Kickoff.Equal(stored.Kickoff), "rescheduled kickoff instant changed")
	require.Equal(t, "Corrected Home", stored.Home.Name)
	require.Equal(t, "Quarterfinals", stored.League.Round)
	require.Equal(t, 7, stored.League.Priority, "discovery retry cannot rewrite stored product policy")
	require.Equal(t, original.CreatedAt, stored.CreatedAt)
	older := nativeFixtureImport()
	stale, err := repo.ImportFixture(ctx, older)
	require.NoError(t, err)
	require.Equal(t, football.ImportNoop, stale.Outcome)
	retained, err := fixtures.Get(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, stored, retained)
	// Early authority alone does not turn a never-played schedule into live data.
	_, err = repo.AssignAuthority(ctx, created.Binding, 0)
	require.NoError(t, err)
	in.ObservedAt = in.ObservedAt.Add(time.Minute)
	in.Match.Kickoff = in.Match.Kickoff.Add(time.Hour)
	guarded, err := repo.ImportFixture(ctx, in)
	require.NoError(t, err)
	require.Equal(t, football.ImportUpdated, guarded.Outcome)
	retained, err = fixtures.Get(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	require.True(t, in.Match.Kickoff.Equal(retained.Kickoff))
	require.Equal(t, stored.ID, retained.ID)
	require.Equal(t, stored.CreatedAt, retained.CreatedAt)
	require.Equal(t, stored.LastActivityAt, retained.LastActivityAt)
}

// TestFootballFixtureImportPreservesAbsentStagingFacts keeps known zeros and
// display metadata when a newer valid schedule header omits optional fields.
func TestFootballFixtureImportPreservesAbsentStagingFacts(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	repo, in := pg.NewFootballSourceRepo(pool), nativeFixtureImport()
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
	in.ObservedAt = in.ObservedAt.Add(time.Minute)
	in.Match.Competition.Round = ""
	in.Match.Clock, in.Match.Score, in.Match.Shootout = football.Clock{}, football.Score{}, football.Score{}
	in.Match.Kickoff = in.Match.Kickoff.Add(time.Hour)
	updated, err := repo.ImportFixture(ctx, in)
	require.NoError(t, err)
	require.Equal(t, football.ImportUpdated, updated.Outcome)
	after, err := fixtures.Get(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, before.ID, after.ID)
	require.Equal(t, before.Home, after.Home)
	require.Equal(t, before.Away, after.Away)
	require.Equal(t, before.League, after.League)
	require.Equal(t, before.CreatedAt, after.CreatedAt)
	require.True(t, after.Kickoff.Equal(in.Match.Kickoff))
	for _, value := range []*int{after.APIElapsed, after.APIExtra, after.HomeScore, after.AwayScore, after.HomePenalty, after.AwayPenalty} {
		require.NotNil(t, value)
		require.Zero(t, *value)
	}
}

// TestFootballFixtureImportPreservesReviewedLegacyRows never reassigns provider-owned or played history.
func TestFootballFixtureImportPreservesReviewedLegacyRows(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	repo, identities := pg.NewFootballSourceRepo(pool), pg.NewFootballIdentityRepo(pool)
	in := nativeFixtureImport()
	for i, state := range []fixture.State{fixture.StateStaging, fixture.StateActive, fixture.StateCompleted} {
		f := makeStaging(int64(97410+i), in.Match.Kickoff)
		if state != fixture.StateStaging {
			require.NoError(t, f.Activate(in.ObservedAt.Add(-time.Hour)))
		}
		if state == fixture.StateCompleted {
			require.NoError(t, f.Complete(in.ObservedAt))
		}
		require.NoError(t, fixtures.Insert(ctx, f))
		require.NoError(t, identities.BackfillLegacy(ctx))
		if i == 0 {
			require.NoError(t, identities.BindTeam(ctx, football.SourceESPN, in.Match.Home.ID, 40))
			require.NoError(t, identities.BindTeam(ctx, football.SourceESPN, in.Match.Away.ID, 42))
			require.NoError(t, identities.BindCompetition(ctx, football.SourceESPN, in.Match.Competition.ID, 39))
		}
		in.Match.Ref.ID = football.MatchID("reviewed-" + string(state))
		binding := football.FixtureBinding{FixtureID: f.ID, Match: in.Match.Ref}
		require.NoError(t, repo.BindFixture(ctx, binding))
		before, err := fixtures.Get(ctx, f.ID)
		require.NoError(t, err)
		in.Match.Kickoff = in.Match.Kickoff.Add(time.Hour)
		in.ObservedAt = in.ObservedAt.Add(time.Minute)
		result, err := repo.ImportFixture(ctx, in)
		require.NoError(t, err)
		require.Equal(t, binding, result.Binding)
		require.Equal(t, football.ImportNoop, result.Outcome)
		after, err := fixtures.Get(ctx, f.ID)
		require.NoError(t, err)
		require.Equal(t, before, after)
		_, err = repo.CurrentSourceState(ctx, f.ID)
		require.ErrorIs(t, err, football.ErrSourceNotFound)
		in.Match.Home, in.Match.Away = in.Match.Away, in.Match.Home
		_, err = repo.ImportFixture(ctx, in)
		require.ErrorIs(t, err, football.ErrSourceConflict, "even protected rows must reject an unreviewed orientation swap")
		in.Match.Home, in.Match.Away = in.Match.Away, in.Match.Home
	}
}

// TestFootballFixtureImportLifecycleAndPlayedGuards keeps fresh terminal history direct-complete and protects already-played state.
func TestFootballFixtureImportLifecycleAndPlayedGuards(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	repo := pg.NewFootballSourceRepo(pool)
	for _, test := range []struct {
		name  string
		phase football.Phase
		want  fixture.State
	}{
		{"historical-terminal", football.PhaseFinished, fixture.StateCompleted},
		{"already-playing", football.PhasePlaying, fixture.StateActive},
		{"imminent-kickoff", football.PhaseScheduled, fixture.StateActive},
	} {
		in := nativeFixtureImport()
		in.Match.Ref.ID = football.MatchID(test.name)
		in.Match.Phase = test.phase
		in.Match.Kickoff = in.ObservedAt.Add(time.Minute)
		if test.phase == football.PhaseFinished {
			in.Match.Kickoff = in.ObservedAt.Add(-48 * time.Hour)
			in.Match.FinalStage = football.FinalStageRegulation
		}
		created, err := repo.ImportFixture(ctx, in)
		require.NoError(t, err)
		stored, err := fixtures.Get(ctx, created.Binding.FixtureID)
		require.NoError(t, err)
		require.Equal(t, test.want, stored.State)
		if test.want == fixture.StateCompleted {
			require.True(t, in.Match.Kickoff.Equal(*stored.ActivatedAt), "historical activation must be at kickoff")
			require.True(t, in.ObservedAt.Equal(*stored.CompletedAt), "historical completion must be at observation")
		}
		in.ObservedAt = in.ObservedAt.Add(time.Hour)
		in.Match.Phase, in.Match.Kickoff = football.PhaseScheduled, in.ObservedAt.Add(72*time.Hour)
		in.Match.FinalStage = football.FinalStageUnknown
		result, err := repo.ImportFixture(ctx, in)
		require.NoError(t, err)
		retained, err := fixtures.Get(ctx, stored.ID)
		require.NoError(t, err)
		if test.phase == football.PhaseScheduled {
			require.Equal(t, football.ImportUpdated, result.Outcome)
			require.Equal(t, fixture.StateStaging, retained.State, "unstarted activation alone cannot block a verified reschedule")
			require.True(t, in.Match.Kickoff.Equal(retained.Kickoff))
		} else {
			require.Equal(t, football.ImportNoop, result.Outcome)
			require.Equal(t, stored, retained, "a future schedule cannot reset a played/completed fixture")
		}
	}
}

// TestFootballFixtureImportWithEventHistoryStaysProtected refuses to erase prior observation even on a staging fixture.
func TestFootballFixtureImportWithEventHistoryStaysProtected(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	repo, in := pg.NewFootballSourceRepo(pool), nativeFixtureImport()
	created, err := repo.ImportFixture(ctx, in)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO events(fixture_id,natural_key,event_type,detail,team_id,team_name,minute)
		SELECT id,'test-history','goal','normal goal',home_team_id,home_team_name,1 FROM fixtures WHERE id=$1`, created.Binding.FixtureID)
	require.NoError(t, err)
	before, err := fixtures.Get(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	in.ObservedAt = in.ObservedAt.Add(time.Minute)
	in.Match.Kickoff = in.Match.Kickoff.Add(time.Hour)
	result, err := repo.ImportFixture(ctx, in)
	require.NoError(t, err)
	require.Equal(t, football.ImportNoop, result.Outcome)
	after, err := fixtures.Get(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, before, after)
}

// TestFootballFixtureImportConcurrentCallsCreateOneFixture serializes one source identity and does not leak typed parents.
func TestFootballFixtureImportConcurrentCallsCreateOneFixture(t *testing.T) {
	ctx, pool, _ := setupRepo(t)
	repo, in := pg.NewFootballSourceRepo(pool), nativeFixtureImport()
	type outcome struct {
		result football.FixtureImportResult
		err    error
	}
	results := make(chan outcome, 2)
	for range 2 {
		go func() {
			result, err := repo.ImportFixture(ctx, in)
			results <- outcome{result: result, err: err}
		}()
	}
	first, second := <-results, <-results
	require.NoError(t, first.err)
	require.NoError(t, second.err)
	require.Equal(t, first.result.Binding, second.result.Binding)
	require.ElementsMatch(t, []football.FixtureImportOutcome{football.ImportCreated, football.ImportNoop}, []football.FixtureImportOutcome{first.result.Outcome, second.result.Outcome})
	var fixtures, teams, competitions, refs int
	require.NoError(t, pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM fixtures),(SELECT count(*) FROM football_teams),
		(SELECT count(*) FROM football_competitions),(SELECT count(*) FROM fixture_source_refs)`).Scan(&fixtures, &teams, &competitions, &refs))
	require.Equal(t, 1, fixtures)
	require.Equal(t, 2, teams)
	require.Equal(t, 1, competitions)
	require.Equal(t, 1, refs)
}

// TestFootballFixtureImportRollsBackAfterReferenceFailure proves the last write cannot leave a fixture or typed parents orphaned.
func TestFootballFixtureImportRollsBackAfterReferenceFailure(t *testing.T) {
	ctx, pool, _ := setupRepo(t)
	repo, in := pg.NewFootballSourceRepo(pool), nativeFixtureImport()
	for _, invalid := range []func(*football.FixtureImport){
		func(in *football.FixtureImport) { in.Match.Competition.Season = nil },
		func(in *football.FixtureImport) { in.Match.Home.Name = " " },
		func(in *football.FixtureImport) { in.Match.Phase = football.PhaseUnknown },
		func(in *football.FixtureImport) { in.Match.Ref.Source = football.SourceAPIFootball },
		func(in *football.FixtureImport) { in.CompetitionPriority = 0 },
		func(in *football.FixtureImport) { in.ActivationWindow = -time.Second },
		func(in *football.FixtureImport) {
			in.Match.Phase, in.Match.Clock.Period = football.PhasePlaying, football.PeriodShootout
		},
	} {
		bad := nativeFixtureImport()
		invalid(&bad)
		_, err := repo.ImportFixture(ctx, bad)
		require.Error(t, err)
	}
	_, err := pool.Exec(ctx, `CREATE FUNCTION reject_import_reference() RETURNS trigger AS $$ BEGIN
		RAISE EXCEPTION 'injected source reference failure'; END $$ LANGUAGE plpgsql;
		CREATE TRIGGER reject_import_reference BEFORE INSERT ON fixture_source_refs
		FOR EACH ROW EXECUTE FUNCTION reject_import_reference()`)
	require.NoError(t, err)
	_, err = repo.ImportFixture(ctx, in)
	require.ErrorContains(t, err, "injected source reference failure")
	var rows int
	require.NoError(t, pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM fixtures)+(SELECT count(*) FROM football_teams)+
		(SELECT count(*) FROM football_competitions)+(SELECT count(*) FROM team_source_refs)+(SELECT count(*) FROM competition_source_refs)`).Scan(&rows))
	require.Zero(t, rows)
	_, err = pool.Exec(ctx, `DROP TRIGGER reject_import_reference ON fixture_source_refs; DROP FUNCTION reject_import_reference()`)
	require.NoError(t, err)
	created, err := repo.ImportFixture(ctx, in)
	require.NoError(t, err)
	require.Equal(t, football.ImportCreated, created.Outcome)
}
