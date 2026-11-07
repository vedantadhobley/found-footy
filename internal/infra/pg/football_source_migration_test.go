// Source-storage migration regressions exercise an old durable prefix with retained event/media identities.
package pg_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	"github.com/vedantadhobley/found-footy/migrations"
)

// TestMigrateFootballSourceStoragePreservesLegacyHistory upgrades an unapplied
// suffix, not merely a fresh snapshot, and repeats both migration and startup verification.
func TestMigrateFootballSourceStoragePreservesLegacyHistory(t *testing.T) {
	ctx, pool, _ := setupMigrationPool(t)
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	fixtureID := int64(97101)
	require.NoError(t, pg.NewFixtureRepo(pool).Insert(ctx, makeStaging(fixtureID, time.Now().UTC())))
	eventID, assetID := seedGoalWithAsset(t, ctx, pool, fixtureID, "source_migration")
	shareID := "s_source_migration"
	_, err := pool.Exec(ctx, `INSERT INTO video_shares(id,asset_id,event_id,timestamp_verified,rank)
		VALUES($1,$2,$3,false,1)`, shareID, assetID, eventID)
	require.NoError(t, err)
	var key string
	require.NoError(t, pool.QueryRow(ctx, `SELECT natural_key FROM events WHERE id=$1`, eventID).Scan(&key))
	// Model the exact pre-suffix SQL shape in this disposable database. The
	// immutable historical migrations stay recorded and are not edited/replayed.
	_, err = pool.Exec(ctx, `
		DROP TRIGGER trg_events_source_identity ON events;
		DROP TABLE source_occurrences CASCADE;
		DROP TABLE fixture_source_state;
		DROP TABLE fixture_source_authorities;
		DROP TABLE fixture_source_refs;
		DROP FUNCTION guard_football_source_identity();
		ALTER TABLE events DROP CONSTRAINT events_native_identity_unique;
		ALTER TABLE events DROP CONSTRAINT events_source_binding_unique;
		ALTER TABLE events DROP CONSTRAINT events_source_identity_check;
		ALTER TABLE events DROP COLUMN source_occurrence_id;
		ALTER TABLE events DROP COLUMN source_generation;
		ALTER TABLE events ALTER COLUMN natural_key SET NOT NULL;
		DELETE FROM schema_migrations WHERE version>='20261107_01_add_football_source_storage';
	`)
	require.NoError(t, err)
	require.Error(t, pool.VerifyMigrations(ctx, migrations.FS))
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.VerifyMigrations(ctx, migrations.FS))
	var retainedKey string
	var sourceBindings int
	require.NoError(t, pool.QueryRow(ctx, `SELECT natural_key FROM events WHERE id=$1 AND fixture_id=$2`, eventID, fixtureID).Scan(&retainedKey))
	require.Equal(t, key, retainedKey)
	var retainedAsset bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM video_assets WHERE id=$1 AND event_id=$2 AND fixture_id=$3)`, assetID, eventID, fixtureID).Scan(&retainedAsset))
	require.True(t, retainedAsset)
	var retainedShare bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM video_shares WHERE id=$1 AND asset_id=$2 AND event_id=$3)`, shareID, assetID, eventID).Scan(&retainedShare))
	require.True(t, retainedShare)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM fixture_source_refs`).Scan(&sourceBindings))
	require.Zero(t, sourceBindings, "migration must not invent ESPN mappings or activate a provider")
	_, err = pg.NewEventRepo(pool).Get(ctx, eventID)
	require.NoError(t, err, "legacy event reader must remain compatible")
}
