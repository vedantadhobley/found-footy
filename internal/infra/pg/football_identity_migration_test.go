// Canonical identity migration tests upgrade the previous source-storage release without renumbering legacy rows.
package pg_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	"github.com/vedantadhobley/found-footy/migrations"
)

// TestMigrateCanonicalIdentitiesBackfillsLegacyAndAdaptsNativeClock tests the actual missing suffix, not only current-schema adoption.
func TestMigrateCanonicalIdentitiesBackfillsLegacyAndAdaptsNativeClock(t *testing.T) {
	ctx, pool, _ := setupMigrationPool(t)
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	f := makeStaging(9731, time.Now().UTC())
	require.NoError(t, pg.NewFixtureRepo(pool).Insert(ctx, f))
	eventID, _ := seedGoalWithAsset(t, ctx, pool, f.ID, "canonical_migration")
	_, err := pool.Exec(ctx, `UPDATE events SET player_id=987,player_name='Retained scorer' WHERE id=$1`, eventID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `DROP TABLE team_source_refs,player_source_refs,competition_source_refs;
		DROP TABLE football_teams,football_players,football_competitions;
		DROP SEQUENCE football_team_ids,football_player_ids,football_competition_ids;
		DROP FUNCTION guard_football_entity_ref();
		DROP FUNCTION backfill_legacy_football_identities();
		ALTER TABLE events DROP CONSTRAINT events_native_clock_check;
		ALTER TABLE events DROP COLUMN event_period;
		ALTER TABLE events ALTER COLUMN minute SET NOT NULL;
		DELETE FROM schema_migrations WHERE version>='20261107_02_add_canonical_football_identities';`)
	require.NoError(t, err)
	require.Error(t, pool.VerifyMigrations(ctx, migrations.FS))
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.VerifyMigrations(ctx, migrations.FS))
	identity := pg.NewFootballIdentityRepo(pool)
	team, err := identity.ResolveTeam(ctx, football.SourceAPIFootball, "40")
	require.NoError(t, err)
	require.Equal(t, 40, team)
	player, err := identity.ResolvePlayer(ctx, football.SourceAPIFootball, "987")
	require.NoError(t, err)
	require.Equal(t, 987, player)
	retained, err := pg.NewEventRepo(pool).Get(ctx, eventID)
	require.NoError(t, err)
	require.Equal(t, eventID, retained.ID)
	require.Equal(t, 987, *retained.Player.ID)
	require.Equal(t, 23, *retained.Minute)
	_, err = pool.Exec(ctx, `UPDATE events SET minute=NULL WHERE id=$1`, eventID)
	require.Error(t, err, "legacy rows cannot silently lose the old clock contract")
}
