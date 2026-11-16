// Native fixture migration coverage upgrades a durable prefix without changing retained fixture, event or media identity.
package pg_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	"github.com/vedantadhobley/found-footy/migrations"
)

// TestMigrateNativeFixtureImportAddsOriginAndSeedsLocalNumbers exercises the missing suffix against retained history.
func TestMigrateNativeFixtureImportAddsOriginAndSeedsLocalNumbers(t *testing.T) {
	ctx, pool, _ := setupMigrationPool(t)
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	fixtures := pg.NewFixtureRepo(pool)
	fixtureID := int64(97499)
	require.NoError(t, fixtures.Insert(ctx, makeStaging(fixtureID, time.Now().UTC())))
	eventID, assetID := seedGoalWithAsset(t, ctx, pool, fixtureID, "native_fixture_migration")
	var oldPath string
	require.NoError(t, pool.QueryRow(ctx, `SELECT s3_key FROM video_assets WHERE id=$1`, assetID).Scan(&oldPath))
	_, err := pool.Exec(ctx, `DROP TRIGGER trg_fixtures_origin_source ON fixtures;
		DROP FUNCTION guard_fixture_origin_source();
		ALTER TABLE fixtures DROP COLUMN origin_source;
		DROP SEQUENCE football_fixture_ids;
		DELETE FROM schema_migrations WHERE version>='20261109_01_import_native_fixtures'`)
	require.NoError(t, err)
	require.Error(t, pool.VerifyMigrations(ctx, migrations.FS))
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.VerifyMigrations(ctx, migrations.FS))
	retained, err := fixtures.Get(ctx, fixtureID)
	require.NoError(t, err)
	require.Equal(t, football.SourceAPIFootball, retained.OriginSource)
	event, err := pg.NewEventRepo(pool).Get(ctx, eventID)
	require.NoError(t, err)
	require.Equal(t, fixtureID, event.FixtureID)
	var path string
	require.NoError(t, pool.QueryRow(ctx, `SELECT s3_key FROM video_assets WHERE id=$1 AND event_id=$2`, assetID, eventID).Scan(&path))
	require.Equal(t, oldPath, path)
	repo := pg.NewFootballSourceRepo(pool)
	created, err := repo.ImportFixture(ctx, nativeFixtureImport())
	require.NoError(t, err)
	require.Greater(t, created.Binding.FixtureID, fixtureID)
	// Replaying the transaction-safe suffix cannot rewind an already advanced sequence.
	_, err = pool.Exec(ctx, `SELECT setval('football_fixture_ids',1000000,true);
		DELETE FROM schema_migrations WHERE version>='20261109_01_import_native_fixtures'`)
	require.NoError(t, err)
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.VerifyMigrations(ctx, migrations.FS))
	in := nativeFixtureImport()
	in.Match.Ref.ID = "after-repeated-fixture-migration"
	second, err := repo.ImportFixture(ctx, in)
	require.NoError(t, err)
	require.Greater(t, second.Binding.FixtureID, int64(1000000))
	_, err = pool.Exec(ctx, `UPDATE fixtures SET origin_source='unknown' WHERE id=$1`, second.Binding.FixtureID)
	require.Error(t, err)
}
