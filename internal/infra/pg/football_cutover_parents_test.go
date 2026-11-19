// Independent parent-catalog regressions preserve canonical identity beyond the reviewed fixture window.
package pg_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// footballCutoverExtraParents registers existing legacy history outside the
// fixture review window, then declares only its parent identities for cutover.
func footballCutoverExtraParents(t *testing.T, ctx context.Context, pool *pg.Pool, manifest *pg.FootballCutoverManifest) {
	t.Helper()
	historical := makeStaging(99103, manifest.From.Add(-30*24*time.Hour))
	historical.Home = fixture.Team{ID: 51, Name: "Historical Home"}
	historical.Away = fixture.Team{ID: 52, Name: "Historical Away"}
	historical.League = fixture.League{ID: 2, Name: "Historical Competition", Season: 2026, Priority: 2}
	require.NoError(t, historical.Activate(historical.Kickoff))
	require.NoError(t, historical.Complete(historical.Kickoff.Add(2*time.Hour)))
	require.NoError(t, pg.NewFixtureRepo(pool).Insert(ctx, historical))
	require.NoError(t, pg.NewFootballIdentityRepo(pool).BackfillLegacy(ctx))
	// Identity evidence does not expire with a future fixture's short transfer TTL.
	observed := manifest.From.Add(-7 * 24 * time.Hour)
	manifest.Teams = append(manifest.Teams,
		pg.FootballCutoverTeam{TeamID: 51, SourceTeamID: "8001", ObservedAt: observed, EvidenceSHA256: strings.Repeat("c", 64)},
		pg.FootballCutoverTeam{TeamID: 52, SourceTeamID: "8002", ObservedAt: observed, EvidenceSHA256: strings.Repeat("d", 64)})
	manifest.Competitions = append(manifest.Competitions,
		pg.FootballCutoverCompetition{CompetitionID: 2, SourceCompetitionID: "775", ObservedAt: observed, EvidenceSHA256: strings.Repeat("e", 64)})
}

// footballCutoverParentSequences excludes fixture allocation so a later new
// native match may allocate its own identity without creating duplicate parents.
func footballCutoverParentSequences(t *testing.T, ctx context.Context, pool *pg.Pool) string {
	t.Helper()
	var result string
	require.NoError(t, pool.QueryRow(ctx, `SELECT jsonb_build_array(
		(SELECT jsonb_build_array(last_value,is_called) FROM football_team_ids),
		(SELECT jsonb_build_array(last_value,is_called) FROM football_player_ids),
		(SELECT jsonb_build_array(last_value,is_called) FROM football_competition_ids))::text`).Scan(&result))
	return result
}

// TestFootballCutoverIndependentParentsAreReusedByLaterNativeFixture proves
// that future discovery does not allocate new identities for known old teams.
func TestFootballCutoverIndependentParentsAreReusedByLaterNativeFixture(t *testing.T) {
	ctx, pool, repo, manifest := footballCutoverFixtureSet(t)
	footballCutoverExtraParents(t, ctx, pool, &manifest)
	before := footballCutoverSnapshot(t, ctx, pool)
	parentSequences := footballCutoverParentSequences(t, ctx, pool)
	plan, err := repo.PlanFootballCutover(ctx, manifest)
	require.NoError(t, err)
	require.True(t, plan.Eligible, "%+v", plan)
	require.Len(t, plan.Teams, 6)
	require.Len(t, plan.Competitions, 2)
	require.Equal(t, before, footballCutoverSnapshot(t, ctx, pool), "parent preview cannot allocate or bind")
	request := footballCutoverRequest(manifest, plan)
	applied, err := repo.ApplyFootballCutover(ctx, request)
	require.NoError(t, err)
	require.Len(t, applied.Receipt.Committed, 2)
	require.Len(t, applied.Receipt.CommittedTeams, 6)
	require.Len(t, applied.Receipt.CommittedCompetitions, 2)
	for _, parent := range append(applied.Receipt.CommittedTeams, applied.Receipt.CommittedCompetitions...) {
		require.True(t, parent.BindingExists, "%+v", parent)
		require.Empty(t, parent.Blocked)
	}
	_, err = repo.ResolveFixture(ctx, football.MatchRef{Source: football.SourceESPN, ID: "99103"})
	require.ErrorIs(t, err, football.ErrSourceNotFound, "declaring parents does not bind their historical fixture")

	input := nativeFixtureImport()
	input.Match.Ref.ID = "402000777"
	input.ObservedAt = time.Now().UTC()
	input.Match.Kickoff = input.ObservedAt.Add(10 * 24 * time.Hour)
	input.Match.Home = football.Team{ID: "8001", Name: "New Source Home Name"}
	input.Match.Away = football.Team{ID: "8002", Name: "New Source Away Name"}
	input.Match.Competition.ID = "775"
	input.CompetitionPriority = 999
	created, err := repo.ImportFixture(ctx, input)
	require.NoError(t, err)
	require.Equal(t, football.ImportCreated, created.Outcome)
	stored, err := pg.NewFixtureRepo(pool).Get(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, 51, stored.Home.ID)
	require.Equal(t, 52, stored.Away.ID)
	require.Equal(t, 2, stored.League.ID)
	require.Equal(t, 2, stored.League.Priority, "import must not overwrite reviewed canonical priority")
	require.Equal(t, parentSequences, footballCutoverParentSequences(t, ctx, pool))
	var teams, competitions int
	require.NoError(t, pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM football_teams),(SELECT count(*) FROM football_competitions)`).Scan(&teams, &competitions))
	require.Equal(t, 6, teams)
	require.Equal(t, 2, competitions)
	beforeRetry := footballCutoverSnapshot(t, ctx, pool)
	retried, err := repo.ApplyFootballCutover(ctx, request)
	require.NoError(t, err)
	require.True(t, retried.AlreadyApplied)
	require.Equal(t, applied.Receipt, retried.Receipt)
	require.False(t, retried.Current.Eligible, "new unmatched fixture remains visible in current inventory")
	require.Equal(t, beforeRetry, footballCutoverSnapshot(t, ctx, pool))
	request.Manifest.Teams[4].EvidenceSHA256 = strings.Repeat("f", 64)
	_, err = repo.ApplyFootballCutover(ctx, request)
	require.ErrorIs(t, err, football.ErrSourceConflict, "same operation cannot approve different parent evidence")
}

// TestFootballCutoverExtraParentDriftInvalidatesApproval binds approval to all
// declared catalog rows and refs, including parents absent from fixture inputs.
func TestFootballCutoverExtraParentDriftInvalidatesApproval(t *testing.T) {
	for _, change := range []string{"team reference", "competition reference", "competition priority", "missing registry"} {
		t.Run(change, func(t *testing.T) {
			ctx, pool, repo, manifest := footballCutoverFixtureSet(t)
			footballCutoverExtraParents(t, ctx, pool, &manifest)
			plan, err := repo.PlanFootballCutover(ctx, manifest)
			require.NoError(t, err)
			require.True(t, plan.Eligible, "%+v", plan)
			switch change {
			case "team reference":
				err = pg.NewFootballIdentityRepo(pool).BindTeam(ctx, football.SourceESPN, "8001", 51)
			case "competition reference":
				err = pg.NewFootballIdentityRepo(pool).BindCompetition(ctx, football.SourceESPN, "775", 2)
			case "competition priority":
				_, err = pool.Exec(ctx, `UPDATE football_competitions SET priority=99 WHERE id=2`)
			case "missing registry":
				_, err = pool.Exec(ctx, `DELETE FROM team_source_refs WHERE team_id=51; DELETE FROM football_teams WHERE id=51`)
			}
			require.NoError(t, err)
			before := footballCutoverSnapshot(t, ctx, pool)
			_, err = repo.ApplyFootballCutover(ctx, footballCutoverRequest(manifest, plan))
			require.ErrorIs(t, err, football.ErrSourceFence)
			require.Equal(t, before, footballCutoverSnapshot(t, ctx, pool))
		})
	}
}

// TestFootballCutoverIndependentParentConflictBlocksWholeBatch verifies both
// directions of each namespace's one-to-one relation before any prefix commits.
func TestFootballCutoverIndependentParentConflictBlocksWholeBatch(t *testing.T) {
	for _, change := range []string{"team external", "team canonical", "competition external", "competition canonical", "future evidence"} {
		t.Run(change, func(t *testing.T) {
			ctx, pool, repo, manifest := footballCutoverFixtureSet(t)
			footballCutoverExtraParents(t, ctx, pool, &manifest)
			identities := pg.NewFootballIdentityRepo(pool)
			var err error
			blocked := pg.CutoverReferenceConflict
			switch change {
			case "team external":
				err = identities.BindTeam(ctx, football.SourceESPN, "8001", 52)
			case "team canonical":
				err = identities.BindTeam(ctx, football.SourceESPN, "8003", 51)
			case "competition external":
				err = identities.BindCompetition(ctx, football.SourceESPN, "775", 39)
			case "competition canonical":
				err = identities.BindCompetition(ctx, football.SourceESPN, "776", 2)
			case "future evidence":
				manifest.Teams[4].ObservedAt = time.Now().Add(time.Hour)
				blocked = pg.CutoverFutureParentEvidence
			}
			require.NoError(t, err)
			before := footballCutoverSnapshot(t, ctx, pool)
			plan, err := repo.PlanFootballCutover(ctx, manifest)
			require.NoError(t, err)
			require.False(t, plan.Eligible)
			require.Empty(t, plan.ExpectedToken)
			blocks := []pg.FootballCutoverBlock{}
			for _, parent := range append(plan.Teams, plan.Competitions...) {
				blocks = append(blocks, parent.Blocked...)
			}
			require.Contains(t, blocks, blocked)
			_, err = repo.ApplyFootballCutover(ctx, footballCutoverRequest(manifest, pg.FootballCutoverPlan{ExpectedToken: strings.Repeat("a", 64)}))
			require.ErrorIs(t, err, football.ErrSourceFence)
			require.Equal(t, before, footballCutoverSnapshot(t, ctx, pool))
		})
	}
}

// TestFootballCutoverIndependentParentsRollbackWithReceipt prevents parent-only
// writes from surviving a failure after fixture preparation has finished.
func TestFootballCutoverIndependentParentsRollbackWithReceipt(t *testing.T) {
	ctx, pool, repo, manifest := footballCutoverFixtureSet(t)
	footballCutoverExtraParents(t, ctx, pool, &manifest)
	plan, err := repo.PlanFootballCutover(ctx, manifest)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `CREATE FUNCTION reject_cutover_parents_audit() RETURNS trigger AS $$
		BEGIN IF NEW.event_type='football.cutover_applied' THEN RAISE EXCEPTION 'forced parent audit failure'; END IF; RETURN NEW; END $$ LANGUAGE plpgsql;
		CREATE TRIGGER reject_cutover_parents_audit BEFORE INSERT ON event_log FOR EACH ROW EXECUTE FUNCTION reject_cutover_parents_audit()`)
	require.NoError(t, err)
	before := footballCutoverSnapshot(t, ctx, pool)
	_, err = repo.ApplyFootballCutover(ctx, footballCutoverRequest(manifest, plan))
	require.ErrorContains(t, err, "forced parent audit failure")
	require.Equal(t, before, footballCutoverSnapshot(t, ctx, pool))
}

// TestFootballCutoverParentOnlyReviewStillRequiresCompleteFixtureInventory does
// not turn an independent catalog into an exception to the fixture safety gate.
func TestFootballCutoverParentOnlyReviewStillRequiresCompleteFixtureInventory(t *testing.T) {
	ctx, pool, repo, manifest := footballCutoverFixtureSet(t)
	manifest.Fixtures = nil
	plan, err := repo.PlanFootballCutover(ctx, manifest)
	require.NoError(t, err)
	require.False(t, plan.Eligible)
	require.Contains(t, plan.Blocked, pg.CutoverUnlistedFixtures)
	require.Len(t, plan.UnlistedFixtureIDs, 2)
	// These retained historical rows are outside the new explicit window; no
	// outstanding fixture may be hidden there by a parent-only review.
	_, err = pool.Exec(ctx, `UPDATE fixtures SET state='completed',activated_at=kickoff,completed_at=clock_timestamp() WHERE state<>'completed'`)
	require.NoError(t, err)
	manifest.From = manifest.Until.Add(24 * time.Hour)
	manifest.Until = manifest.From.Add(24 * time.Hour)
	plan, err = repo.PlanFootballCutover(ctx, manifest)
	require.NoError(t, err)
	require.True(t, plan.Eligible, "%+v", plan)
	sequences := footballCutoverSequences(t, ctx, pool)
	applied, err := repo.ApplyFootballCutover(ctx, footballCutoverRequest(manifest, plan))
	require.NoError(t, err)
	require.Empty(t, applied.Receipt.Committed)
	require.Len(t, applied.Receipt.CommittedTeams, 4)
	require.Len(t, applied.Receipt.CommittedCompetitions, 1)
	require.Equal(t, sequences, footballCutoverSequences(t, ctx, pool))
}
