// Recovery migration tests upgrade the previous sticky-only constraint without rewriting retained source facts.
package pg_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/migrations"
)

// TestMigrateSourceAccessRecoveryPreservesState proves the exact suffix changes admission semantics, not history.
func TestMigrateSourceAccessRecoveryPreservesState(t *testing.T) {
	ctx, pool, repo, _, request := accessRecoveryFixture(t, true)
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	var before, after string
	require.NoError(t, pool.QueryRow(ctx, `SELECT to_jsonb(s)::text FROM fixture_source_state s WHERE fixture_id=$1`, request.FixtureID).Scan(&before))
	_, err := pool.Exec(ctx, `ALTER TABLE fixture_source_state DROP CONSTRAINT fixture_source_state_recovery_check;
		ALTER TABLE fixture_source_state ADD CONSTRAINT fixture_source_state_recovery_check CHECK (
			last_failure IN ('', 'transport', 'http', 'rate_limited', 'access_denied',
				'protocol', 'sequence_gap', 'payload', 'document', 'idle_timeout',
				'catch_up_timeout', 'maintenance', 'canceled')
			AND (retry_not_before IS NULL OR (isfinite(retry_not_before) AND last_failure <> ''))
			AND (NOT access_refused OR (session_generation > 0 AND readiness = 'unavailable'))
			AND (last_failure <> 'access_denied' OR access_refused));
		DROP INDEX event_log_source_access_recovery_operation;
		DELETE FROM schema_migrations WHERE version>='20261117_01_recover_source_access'`)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE fixture_source_state SET access_refused=false WHERE fixture_id=$1`, request.FixtureID)
	require.Error(t, err, "previous schema cannot preserve an access error after explicit clearance")
	require.Error(t, pool.VerifyMigrations(ctx, migrations.FS))
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.VerifyMigrations(ctx, migrations.FS))
	require.NoError(t, pool.QueryRow(ctx, `SELECT to_jsonb(s)::text FROM fixture_source_state s WHERE fixture_id=$1`, request.FixtureID).Scan(&after))
	require.JSONEq(t, before, after, "the migration must not clear a ban or rewrite source/health/reader history")
	var unique bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT indisunique FROM pg_index WHERE indexrelid='event_log_source_access_recovery_operation'::regclass`).Scan(&unique))
	require.True(t, unique)
	result, err := repo.RecoverSourceAccess(ctx, request)
	require.NoError(t, err)
	require.True(t, result.Applied)
	require.True(t, result.Current.Blocked, "retained Retry-After still gates reader admission after recovery")
}

// TestVerifySourceAccessRecoveryRequiresReceiptIndex prevents startup from trusting a ledger without its retry guard.
func TestVerifySourceAccessRecoveryRequiresReceiptIndex(t *testing.T) {
	ctx, pool, _, _, _ := accessRecoveryFixture(t, false)
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	_, err := pool.Exec(ctx, `DROP INDEX event_log_source_access_recovery_operation`)
	require.NoError(t, err)
	require.ErrorContains(t, pool.VerifyMigrations(ctx, migrations.FS), "event_log_source_access_recovery_operation")
}
