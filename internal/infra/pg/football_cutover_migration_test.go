// Reviewed cutover migration tests prove receipt uniqueness/scope without rewriting football state.
package pg_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/migrations"
)

// TestMigrateFootballCutoverPreservesFixtureAndAudit exercises the exact pending migration suffix and repeat verification.
func TestMigrateFootballCutoverPreservesFixtureAndAudit(t *testing.T) {
	ctx, pool, repo := setupRepo(t)
	f := makeStaging(982101, time.Now().UTC().Add(time.Hour))
	require.NoError(t, repo.Insert(ctx, f))
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	var before, after string
	require.NoError(t, pool.QueryRow(ctx, `SELECT to_jsonb(f)::text FROM fixtures f WHERE id=$1`, f.ID).Scan(&before))
	_, err := pool.Exec(ctx, `INSERT INTO event_log(event_type,fixture_id,payload) VALUES('retained.test',$1,'{"keep":true}')`, f.ID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `DROP INDEX event_log_football_cutover_operation;
		ALTER TABLE event_log DROP CONSTRAINT event_log_football_cutover_receipt;
		DELETE FROM schema_migrations WHERE version>='20261117_02_reviewed_football_cutover'`)
	require.NoError(t, err)
	require.Error(t, pool.VerifyMigrations(ctx, migrations.FS))
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.VerifyMigrations(ctx, migrations.FS))
	require.NoError(t, pool.QueryRow(ctx, `SELECT to_jsonb(f)::text FROM fixtures f WHERE id=$1`, f.ID).Scan(&after))
	require.Equal(t, before, after)
	var retained int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_log WHERE event_type='retained.test' AND payload='{"keep":true}'::jsonb`).Scan(&retained))
	require.Equal(t, 1, retained)
	op := uuid.New().String()
	_, err = pool.Exec(ctx, `INSERT INTO event_log(event_type,payload) VALUES('football.cutover_applied',jsonb_build_object('operation_id',$1::text))`, op)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO event_log(event_type,payload) VALUES('football.cutover_applied',jsonb_build_object('operation_id',$1::text))`, op)
	require.Error(t, err, "a retry cannot commit another receipt")
	for _, payload := range []string{`{}`, `{"operation_id":null}`, `{"operation_id":"not-a-uuid"}`, `{"operation_id":"00000000-0000-0000-0000-000000000000"}`} {
		_, err = pool.Exec(ctx, `INSERT INTO event_log(event_type,payload) VALUES('football.cutover_applied',$1)`, payload)
		require.Error(t, err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO event_log(event_type,fixture_id,payload) VALUES('football.cutover_applied',$1,jsonb_build_object('operation_id',$2::text))`, f.ID, uuid.New().String())
	require.Error(t, err, "batch scope cannot be attached to an arbitrary fixture")
	_, err = pool.Exec(ctx, `DROP INDEX event_log_football_cutover_operation`)
	require.NoError(t, err)
	require.ErrorContains(t, pool.VerifyMigrations(ctx, migrations.FS), "event_log_football_cutover_operation")
}
