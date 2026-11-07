// Canonical identity regressions use disposable Postgres and never enable mixed-provider runtime allocation.
package pg_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// TestFootballIdentityBackfillPreservesEveryRetainedNamespace includes IDs outside the team alias cache.
func TestFootballIdentityBackfillPreservesEveryRetainedNamespace(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	repo := pg.NewFootballIdentityRepo(pool)
	fixtureID := int64(9721)
	require.NoError(t, fixtures.Insert(ctx, makeStaging(fixtureID, time.Now().UTC())))
	eventID, _ := seedGoalWithAsset(t, ctx, pool, fixtureID, "identity_backfill")
	_, err := pool.Exec(ctx, `UPDATE events SET player_id=123,player_name='Scorer',assist_id=456,assist_name='Assister' WHERE id=$1`, eventID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO team_aliases(team_id,canonical_name,is_national) VALUES(99,'Alias only',false);
		INSERT INTO tracked_teams_cache(team_id,team_name,league_id,league_name,season,refreshed_at)
		VALUES(101,'Roster only',140,'Roster league',2026,NOW())`)
	require.NoError(t, err)
	require.NoError(t, repo.BackfillLegacy(ctx))
	for external, expected := range map[football.TeamID]int{"40": 40, "42": 42, "99": 99, "101": 101} {
		got, err := repo.ResolveTeam(ctx, football.SourceAPIFootball, external)
		require.NoError(t, err)
		require.Equal(t, expected, got)
	}
	for external, expected := range map[football.PlayerID]int{"123": 123, "456": 456} {
		got, err := repo.ResolvePlayer(ctx, football.SourceAPIFootball, external)
		require.NoError(t, err)
		require.Equal(t, expected, got)
	}
	for external, expected := range map[football.CompetitionID]int{"39": 39, "140": 140} {
		got, err := repo.ResolveCompetition(ctx, football.SourceAPIFootball, external)
		require.NoError(t, err)
		require.Equal(t, expected, got)
		priority, err := repo.CompetitionPriority(ctx, got)
		require.NoError(t, err)
		require.Equal(t, expected, priority)
	}
	teamID, err := repo.ResolveOrCreateTeam(ctx, football.SourceESPN, "espn-team")
	require.NoError(t, err)
	require.Greater(t, teamID, 101)
	playerID, err := repo.ResolveOrCreatePlayer(ctx, football.SourceESPN, "espn-player")
	require.NoError(t, err)
	require.Greater(t, playerID, 456)
	competitionID, err := repo.ResolveOrCreateCompetition(ctx, football.SourceESPN, "espn-league", 7)
	require.NoError(t, err)
	require.Greater(t, competitionID, 140)
	retryID, err := repo.ResolveOrCreateCompetition(ctx, football.SourceESPN, "espn-league", 999)
	require.NoError(t, err)
	require.Equal(t, competitionID, retryID)
	priority, err := repo.CompetitionPriority(ctx, competitionID)
	require.NoError(t, err)
	require.Equal(t, 7, priority, "a lookup retry must not replace explicit product metadata")
	_, err = pool.Exec(ctx, `SELECT setval('football_team_ids',10000,true)`)
	require.NoError(t, err)
	require.NoError(t, repo.BackfillLegacy(ctx))
	require.NoError(t, repo.BackfillLegacy(ctx))
	advanced, err := repo.ResolveOrCreateTeam(ctx, football.SourceESPN, "after-repeated-backfill")
	require.NoError(t, err)
	require.Greater(t, advanced, 10000, "repeated backfill cannot rewind sequence allocation")
	retained, err := pg.NewEventRepo(pool).Get(ctx, eventID)
	require.NoError(t, err)
	require.Equal(t, fixtureID, retained.FixtureID)
	require.Equal(t, 123, *retained.Player.ID)
}

// TestFootballIdentityBindingsAreReviewedAndTyped rejects retargets and fabricated source player IDs.
func TestFootballIdentityBindingsAreReviewedAndTyped(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	repo := pg.NewFootballIdentityRepo(pool)
	require.NoError(t, fixtures.Insert(ctx, makeStaging(9722, time.Now().UTC())))
	require.NoError(t, repo.BackfillLegacy(ctx))
	require.NoError(t, repo.BindTeam(ctx, football.SourceESPN, "reviewed", 40))
	require.NoError(t, repo.BindTeam(ctx, football.SourceESPN, "reviewed", 40))
	require.ErrorIs(t, repo.BindTeam(ctx, football.SourceESPN, "reviewed", 42), football.ErrSourceConflict)
	require.ErrorIs(t, repo.BindTeam(ctx, football.SourceESPN, "unreviewed-alias", 40), football.ErrSourceConflict)
	_, err := pool.Exec(ctx, `UPDATE team_source_refs SET team_id=42 WHERE source='espn' AND external_id='reviewed'`)
	require.Error(t, err)
	_, err = repo.ResolvePlayer(ctx, football.SourceESPN, "reviewed")
	require.ErrorIs(t, err, football.ErrSourceNotFound, "team identity cannot satisfy a player lookup")
	for _, missing := range []football.PlayerID{"", " ", "player\n", football.PlayerID(strings.Repeat("x", 129))} {
		_, err := repo.ResolveOrCreatePlayer(ctx, football.SourceESPN, missing)
		require.ErrorIs(t, err, football.ErrSourceConflict)
	}
	_, err = repo.ResolveOrCreateTeam(ctx, football.Source("unknown"), "team")
	require.ErrorIs(t, err, football.ErrSourceConflict)
	_, err = repo.ResolveOrCreateCompetition(ctx, football.SourceESPN, "league", 0)
	require.ErrorIs(t, err, football.ErrSourceConflict)
	var players int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM football_players`).Scan(&players))
	require.Zero(t, players, "unidentified players must not acquire fake canonical records")
	_, err = pool.Exec(ctx, `INSERT INTO football_players(id) VALUES(0)`)
	require.Error(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO player_source_refs(source,external_id,player_id) VALUES('espn','missing-parent',999)`)
	require.Error(t, err, "typed source refs require a canonical parent")
}

// TestFootballIdentityConcurrentAllocationHasOneParentAndBinding exercises the actual namespace lock and transaction boundary.
func TestFootballIdentityConcurrentAllocationHasOneParentAndBinding(t *testing.T) {
	ctx, pool, _ := setupRepo(t)
	repo := pg.NewFootballIdentityRepo(pool)
	type result struct {
		id  int
		err error
	}
	results := make(chan result, 2)
	for range 2 {
		go func() {
			id, err := repo.ResolveOrCreateTeam(ctx, football.SourceESPN, "same-source-team")
			results <- result{id: id, err: err}
		}()
	}
	first, second := <-results, <-results
	require.NoError(t, first.err)
	require.NoError(t, second.err)
	require.Positive(t, first.id)
	require.Equal(t, first.id, second.id)
	var parents, bindings int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM football_teams`).Scan(&parents))
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM team_source_refs`).Scan(&bindings))
	require.Equal(t, 1, parents)
	require.Equal(t, 1, bindings)
}

// TestFootballIdentityLegacyCollisionFailsClosed makes the mixed raw-ID limitation executable instead of claiming triggers solve it.
func TestFootballIdentityLegacyCollisionFailsClosed(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	repo := pg.NewFootballIdentityRepo(pool)
	nativeID, err := repo.ResolveOrCreateTeam(ctx, football.SourceESPN, "native-first")
	require.NoError(t, err)
	f := makeStaging(9723, time.Now().UTC())
	f.Home.ID = nativeID
	require.NoError(t, fixtures.Insert(ctx, f))
	require.Error(t, repo.BackfillLegacy(ctx), "a later raw legacy ID cannot silently claim a native entity")
	_, err = repo.ResolveTeam(ctx, football.SourceAPIFootball, football.TeamID(strconv.Itoa(nativeID)))
	require.ErrorIs(t, err, football.ErrSourceNotFound)
	retained, err := repo.ResolveTeam(ctx, football.SourceESPN, "native-first")
	require.NoError(t, err)
	require.Equal(t, nativeID, retained)
}

// TestFootballIdentityBackfillDoesNotInventLegacyRefsForNativeActors distinguishes canonical IDs from raw vendor integers.
func TestFootballIdentityBackfillDoesNotInventLegacyRefsForNativeActors(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	identities := pg.NewFootballIdentityRepo(pool)
	binding := football.FixtureBinding{FixtureID: 9724, Match: football.MatchRef{Source: football.SourceESPN, ID: "native-identity-test"}}
	require.NoError(t, fixtures.Insert(ctx, makeStaging(binding.FixtureID, time.Now().UTC())))
	require.NoError(t, identities.BackfillLegacy(ctx))
	nativeActor, err := identities.ResolveOrCreatePlayer(ctx, football.SourceESPN, "native-actor")
	require.NoError(t, err)
	sources := pg.NewFootballSourceRepo(pool)
	authority := sourceAuthority(t, ctx, sources, binding)
	claim, err := sources.ClaimSourceSession(ctx, authority, 0, uuid.New(), time.Minute)
	require.NoError(t, err)
	occurrence, err := sources.EnsureSourceOccurrence(ctx, claim.Fence, "native-play")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO events(fixture_id,natural_key,event_type,detail,team_id,team_name,
		player_id,player_name,minute,source_occurrence_id,source_generation)
		VALUES($1,NULL,'goal','normal goal',40,'Liverpool',$2,'Native Actor',30,$3,1)`, binding.FixtureID, nativeActor, occurrence.ID)
	require.NoError(t, err)
	require.NoError(t, identities.BackfillLegacy(ctx))
	_, err = identities.ResolvePlayer(ctx, football.SourceAPIFootball, football.PlayerID(strconv.Itoa(nativeActor)))
	require.ErrorIs(t, err, football.ErrSourceNotFound)
	retained, err := identities.ResolvePlayer(ctx, football.SourceESPN, "native-actor")
	require.NoError(t, err)
	require.Equal(t, nativeActor, retained)
}

// TestFootballIdentityBackfillRejectsInvalidLegacyNumbers preserves bad evidence for review instead of making fake parents.
func TestFootballIdentityBackfillRejectsInvalidLegacyNumbers(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	require.NoError(t, fixtures.Insert(ctx, makeStaging(9725, time.Now().UTC())))
	eventID, _ := seedGoalWithAsset(t, ctx, pool, 9725, "invalid_identity")
	_, err := pool.Exec(ctx, `UPDATE events SET player_id=0 WHERE id=$1`, eventID)
	require.NoError(t, err)
	err = pg.NewFootballIdentityRepo(pool).BackfillLegacy(ctx)
	require.ErrorContains(t, err, "must be positive")
}
