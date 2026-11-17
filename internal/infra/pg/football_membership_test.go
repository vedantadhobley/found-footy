// Native roster regressions exercise atomic replacement, provenance and stale receipt protection in disposable PostgreSQL.
package pg_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	"github.com/vedantadhobley/found-footy/migrations"
)

// TestFootballMembershipCacheReplacesOnlyWholeNewerSuccesses preserves old rosters through failures and retries.
func TestFootballMembershipCacheReplacesOnlyWholeNewerSuccesses(t *testing.T) {
	ctx, pool, _ := setupRepo(t)
	repo := pg.NewFootballSourceRepo(pool)
	seed := football.MembershipSeed{Slug: "eng.1", Season: 2026}
	missing, err := repo.LoadMembership(ctx, seed)
	require.NoError(t, err)
	require.Nil(t, missing)
	roster := football.MembershipRoster{Seed: seed, RefreshedAt: time.Now().UTC().Truncate(time.Microsecond),
		Teams: []football.Team{{ID: "2", Name: "Chelsea"}, {ID: "1", Name: "Arsenal"}}}
	require.NoError(t, repo.ReplaceMembership(ctx, roster))
	require.NoError(t, repo.ReplaceMembership(ctx, roster))
	loaded, err := repo.LoadMembership(ctx, seed)
	require.NoError(t, err)
	require.Len(t, loaded.Teams, 2)
	require.Equal(t, football.TeamID("1"), loaded.Teams[0].ID)
	other := roster
	other.Seed.Season--
	other.Teams = []football.Team{{ID: "3", Name: "Leeds"}}
	require.NoError(t, repo.ReplaceMembership(ctx, other))
	newer := roster
	newer.RefreshedAt = newer.RefreshedAt.Add(time.Hour)
	newer.Teams = []football.Team{{ID: "4", Name: "Liverpool"}}
	require.NoError(t, repo.ReplaceMembership(ctx, newer))
	require.NoError(t, repo.ReplaceMembership(ctx, roster), "late old refresh cannot overwrite a newer successful roster")
	conflicting := newer
	conflicting.Teams = other.Teams
	require.ErrorIs(t, repo.ReplaceMembership(ctx, conflicting), football.ErrSourceConflict)
	invalid := newer
	invalid.RefreshedAt = invalid.RefreshedAt.Add(time.Hour)
	invalid.Teams = nil
	require.Error(t, repo.ReplaceMembership(ctx, invalid))
	loaded, err = repo.LoadMembership(ctx, seed)
	require.NoError(t, err)
	require.Equal(t, newer, *loaded)
	oldSeason, err := repo.LoadMembership(ctx, other.Seed)
	require.NoError(t, err)
	require.Equal(t, other.Teams, oldSeason.Teams)
	var legacyRows int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM tracked_teams_cache`).Scan(&legacyRows))
	require.Zero(t, legacyRows)
	_, err = pool.Exec(ctx, `UPDATE football_memberships SET teams='[]' WHERE source='espn'`)
	require.Error(t, err, "schema rejects empty successful roster")
}

// TestMigrateNativeIngestionRetainsHistoryAndDoesNotInventRoutes exercises an old durable schema prefix twice.
func TestMigrateNativeIngestionRetainsHistoryAndDoesNotInventRoutes(t *testing.T) {
	ctx, pool, _ := setupMigrationPool(t)
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	fixtures := pg.NewFixtureRepo(pool)
	f := makeStaging(97999, time.Now().UTC())
	require.NoError(t, fixtures.Insert(ctx, f))
	repo := pg.NewFootballSourceRepo(pool)
	binding := football.FixtureBinding{FixtureID: f.ID, Match: football.MatchRef{Source: football.SourceESPN, ID: "401999001"}}
	require.NoError(t, repo.BindFixture(ctx, binding))
	_, err := pool.Exec(ctx, `DROP TRIGGER trg_fixture_source_refs_feed_metadata ON fixture_source_refs;
		DROP FUNCTION guard_football_feed_metadata();
		ALTER TABLE fixture_source_refs DROP COLUMN reader_league,DROP COLUMN route_observed_at,DROP COLUMN play_observed_at;
		DROP TABLE football_memberships;
		DELETE FROM schema_migrations WHERE version>='20261116_04_native_ingestion'`)
	require.NoError(t, err)
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.VerifyMigrations(ctx, migrations.FS))
	retained, err := fixtures.Get(ctx, f.ID)
	require.NoError(t, err)
	require.Equal(t, f.ID, retained.ID)
	var route *string
	var routeAt, playedAt *time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT reader_league,route_observed_at,play_observed_at
		FROM fixture_source_refs WHERE fixture_id=$1`, f.ID).Scan(&route, &routeAt, &playedAt))
	require.Nil(t, route)
	require.Nil(t, routeAt)
	require.Nil(t, playedAt)
	_, err = pool.Exec(ctx, `UPDATE fixture_source_refs SET reader_league='eng.1' WHERE fixture_id=$1`, f.ID)
	require.Error(t, err, "partial route metadata is invalid")
	_, err = pool.Exec(ctx, `UPDATE fixture_source_refs SET reader_league='eng.1',route_observed_at=now(),play_observed_at=now() WHERE fixture_id=$1`, f.ID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE fixture_source_refs SET play_observed_at=NULL WHERE fixture_id=$1`, f.ID)
	require.ErrorContains(t, err, "play evidence is immutable")
	_, err = pool.Exec(ctx, `UPDATE fixture_source_refs SET reader_league='eng.2' WHERE fixture_id=$1`, f.ID)
	require.ErrorContains(t, err, "reader route is stale")
	_, err = pool.Exec(ctx, `UPDATE fixture_source_refs SET route_observed_at=route_observed_at-interval '1 hour' WHERE fixture_id=$1`, f.ID)
	require.ErrorContains(t, err, "reader route is stale")
}
