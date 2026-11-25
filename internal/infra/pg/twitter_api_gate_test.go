// TwitterAPI.io gate tests prove cross-pool pacing, durable holds, and fail-closed admission without provider calls.
package pg_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/config"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	"github.com/vedantadhobley/found-footy/migrations"
)

// setupTwitterAPIGates opens independent workers against one disposable database.
func setupTwitterAPIGates(t *testing.T) (context.Context, *pg.Pool, *pg.Pool) {
	t.Helper()
	if testing.Short() {
		t.Skip("integration test requires disposable PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	dsn := runTestPostgres(ctx, t)
	newPool := func() *pg.Pool {
		pool, err := pg.New(ctx, config.PGConfig{
			DSN: dsn, MaxConns: 4, MinConns: 1, ConnectTimeout: 10 * time.Second,
		}, newTestFixture().ins)
		require.NoError(t, err)
		t.Cleanup(pool.Close)
		return pool
	}
	return ctx, newPool(), newPool()
}

// TestTwitterAPIGateRejectsInvalidInput checks scope and duration before database access.
func TestTwitterAPIGateRejectsInvalidInput(t *testing.T) {
	var pool *pg.Pool
	for index, account := range []string{"", "alias", strings.Repeat("a", 63), strings.Repeat("a", 65), strings.Repeat("A", 64), strings.Repeat("g", 64), strings.Repeat("é", 32)} {
		t.Run(fmt.Sprintf("scope_%d", index), func(t *testing.T) {
			out, err := pool.AcquireTwitterAPIRequest(context.Background(), account, time.Second)
			require.Error(t, err)
			require.Equal(t, pg.TwitterAPIAdmission{}, out)
			require.Error(t, pool.DelayTwitterAPIAccount(context.Background(), account, time.Second))
		})
	}
	for _, duration := range []time.Duration{0, -time.Nanosecond, -time.Hour} {
		out, err := pool.AcquireTwitterAPIRequest(context.Background(), strings.Repeat("a", 64), duration)
		require.Error(t, err)
		require.Equal(t, pg.TwitterAPIAdmission{}, out)
		require.Error(t, pool.DelayTwitterAPIAccount(context.Background(), strings.Repeat("a", 64), duration))
	}
	out, err := pool.AcquireTwitterAPIRequest(context.Background(), strings.Repeat("a", 64), time.Second)
	require.ErrorContains(t, err, "pool is required")
	require.Equal(t, pg.TwitterAPIAdmission{}, out)
	require.ErrorContains(t, pool.DelayTwitterAPIAccount(context.Background(), strings.Repeat("a", 64), time.Second), "pool is required")
}

// TestTwitterAPIGateConcurrentPoolsAdmitOnce proves contention cannot mint permits or future reservations.
func TestTwitterAPIGateConcurrentPoolsAdmitOnce(t *testing.T) {
	ctx, first, second := setupTwitterAPIGates(t)
	account := strings.Repeat("a", 64)
	const spacing = time.Minute
	var before, after time.Time
	require.NoError(t, first.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&before))
	type result struct {
		admission pg.TwitterAPIAdmission
		err       error
	}
	results := make(chan result, 16)
	start := make(chan struct{})
	var group sync.WaitGroup
	for i := range 16 {
		pool := first
		if i%2 != 0 {
			pool = second
		}
		group.Go(func() {
			<-start
			out, err := pool.AcquireTwitterAPIRequest(ctx, account, spacing)
			results <- result{out, err}
		})
	}
	close(start)
	group.Wait()
	close(results)
	require.NoError(t, first.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&after))
	var admitted int
	var notBefore time.Time
	for result := range results {
		require.NoError(t, result.err)
		if result.admission.Admitted {
			admitted++
		}
		if notBefore.IsZero() {
			notBefore = result.admission.NotBefore
		}
		require.True(t, notBefore.Equal(result.admission.NotBefore), "deferral cannot reserve or extend another turn")
	}
	require.Equal(t, 1, admitted)
	require.False(t, notBefore.Before(before.Add(spacing)))
	require.False(t, notBefore.After(after.Add(spacing)))
	var stored time.Time
	require.NoError(t, second.QueryRow(ctx, `SELECT next_allowed_at FROM twitter_api_request_gates WHERE account=$1`, account).Scan(&stored))
	require.True(t, notBefore.Equal(stored))
	// Expire database state explicitly, without sleeping or trusting host time.
	_, err := first.Exec(ctx, `UPDATE twitter_api_request_gates SET next_allowed_at=clock_timestamp()-interval '1 second' WHERE account=$1`, account)
	require.NoError(t, err)
	next, err := second.AcquireTwitterAPIRequest(ctx, account, spacing)
	require.NoError(t, err)
	require.True(t, next.Admitted)
	require.True(t, next.NotBefore.After(stored))
	// Cancellation while another transaction owns the account must not
	// escape as an admission or modify the already committed hold.
	barrier, err := first.Begin(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = barrier.Rollback(ctx) })
	_, err = barrier.Exec(ctx, `SELECT account FROM twitter_api_request_gates WHERE account=$1 FOR UPDATE`, account)
	require.NoError(t, err)
	bounded, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	canceled, err := second.AcquireTwitterAPIRequest(bounded, account, spacing)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Equal(t, pg.TwitterAPIAdmission{}, canceled)
	require.NoError(t, barrier.Rollback(ctx))
	require.NoError(t, first.QueryRow(ctx, `SELECT next_allowed_at FROM twitter_api_request_gates WHERE account=$1`, account).Scan(&stored))
	require.True(t, next.NotBefore.Equal(stored))
}

// TestTwitterAPIGateCooldownSurvivesOtherPoolAndNeverShrinks models response loss and worker replacement.
func TestTwitterAPIGateCooldownSurvivesOtherPoolAndNeverShrinks(t *testing.T) {
	ctx, first, replacement := setupTwitterAPIGates(t)
	account := strings.Repeat("b", 64)
	var before, after time.Time
	require.NoError(t, first.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&before))
	require.NoError(t, first.DelayTwitterAPIAccount(ctx, account, 10*time.Minute))
	require.NoError(t, first.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&after))
	out, err := replacement.AcquireTwitterAPIRequest(ctx, account, 6*time.Second)
	require.NoError(t, err)
	require.False(t, out.Admitted)
	require.False(t, out.NotBefore.Before(before.Add(10*time.Minute)))
	require.False(t, out.NotBefore.After(after.Add(10*time.Minute)))
	require.NoError(t, replacement.DelayTwitterAPIAccount(ctx, account, time.Second))
	again, err := first.AcquireTwitterAPIRequest(ctx, account, time.Minute)
	require.NoError(t, err)
	require.False(t, again.Admitted)
	require.True(t, out.NotBefore.Equal(again.NotBefore), "short hint and denied admission cannot shorten or extend a hold")
	require.NoError(t, replacement.DelayTwitterAPIAccount(ctx, account, 20*time.Minute))
	extended, err := first.AcquireTwitterAPIRequest(ctx, account, time.Second)
	require.NoError(t, err)
	require.False(t, extended.Admitted)
	require.True(t, extended.NotBefore.After(out.NotBefore))

	independent, err := replacement.AcquireTwitterAPIRequest(ctx, strings.Repeat("c", 64), 6*time.Second)
	require.NoError(t, err)
	require.True(t, independent.Admitted, "another key has a separate account budget")
}

// TestTwitterAPIGateCancellationAndCommitFailureNeverAuthorize protects both unknown and canceled execution outcomes.
func TestTwitterAPIGateCancellationAndCommitFailureNeverAuthorize(t *testing.T) {
	ctx, first, second := setupTwitterAPIGates(t)
	account := strings.Repeat("d", 64)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	out, err := first.AcquireTwitterAPIRequest(canceled, account, time.Second)
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, pg.TwitterAPIAdmission{}, out)
	require.ErrorIs(t, first.DelayTwitterAPIAccount(canceled, account, time.Minute), context.Canceled)
	var count int
	require.NoError(t, second.QueryRow(ctx, `SELECT count(*) FROM twitter_api_request_gates`).Scan(&count))
	require.Zero(t, count)

	// A deferred trigger fails COMMIT after admission was calculated. The
	// public method must discard that tentative permission, not leak it out.
	_, err = first.Exec(ctx, `CREATE FUNCTION reject_twitter_api_commit() RETURNS trigger AS $$
		BEGIN RAISE EXCEPTION 'disposable commit failure'; END $$ LANGUAGE plpgsql;
		CREATE CONSTRAINT TRIGGER reject_twitter_api_commit AFTER INSERT OR UPDATE ON twitter_api_request_gates
		DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION reject_twitter_api_commit()`)
	require.NoError(t, err)
	out, err = second.AcquireTwitterAPIRequest(ctx, account, time.Second)
	require.ErrorContains(t, err, "commit twitter API admission")
	require.Equal(t, pg.TwitterAPIAdmission{}, out)
	require.NoError(t, first.QueryRow(ctx, `SELECT count(*) FROM twitter_api_request_gates`).Scan(&count))
	require.Zero(t, count)
}

// TestTwitterAPIGateSchemaRejectsInvalidRows protects the invariant independently of Go validation.
func TestTwitterAPIGateSchemaRejectsInvalidRows(t *testing.T) {
	ctx, pool, _ := setupTwitterAPIGates(t)
	for _, account := range []string{"alias", strings.Repeat("A", 64), strings.Repeat("f", 63), strings.Repeat("f", 65)} {
		_, err := pool.Exec(ctx, `INSERT INTO twitter_api_request_gates VALUES ($1, clock_timestamp())`, account)
		require.Error(t, err)
	}
	for _, timestamp := range []string{"infinity", "-infinity"} {
		_, err := pool.Exec(ctx, `INSERT INTO twitter_api_request_gates VALUES ($1, $2::timestamptz)`, strings.Repeat("e", 64), timestamp)
		require.Error(t, err)
	}
	_, err := pool.Exec(ctx, `INSERT INTO twitter_api_request_gates VALUES ($1, NULL)`, strings.Repeat("e", 64))
	require.Error(t, err)
}

// TestMigrateTwitterAPIGateUpgradesAndRequiresManifest models the exact previous durable prefix.
func TestMigrateTwitterAPIGateUpgradesAndRequiresManifest(t *testing.T) {
	ctx, pool, _ := setupMigrationPool(t)
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pg.NewFixtureRepo(pool).Insert(ctx, makeStaging(97122, time.Now().UTC())))
	var before, after string
	require.NoError(t, pool.QueryRow(ctx, `SELECT to_jsonb(f)::text FROM fixtures f WHERE id=97122`).Scan(&before))
	_, err := pool.Exec(ctx, `DROP TABLE twitter_api_request_gates;
		DELETE FROM schema_migrations WHERE version>='20261122_01_twitter_api_request_gate'`)
	require.NoError(t, err)
	require.Error(t, pool.VerifyMigrations(ctx, migrations.FS))
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.VerifyMigrations(ctx, migrations.FS))
	require.NoError(t, pool.QueryRow(ctx, `SELECT to_jsonb(f)::text FROM fixtures f WHERE id=97122`).Scan(&after))
	require.JSONEq(t, before, after)
	var count int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM twitter_api_request_gates`).Scan(&count))
	require.Zero(t, count, "migration must not invent account scope or provider activity")
	_, err = pool.Exec(ctx, `ALTER TABLE twitter_api_request_gates DROP CONSTRAINT twitter_api_request_gates_next_allowed_at_check`)
	require.NoError(t, err)
	require.ErrorContains(t, pool.VerifyMigrations(ctx, migrations.FS), "twitter_api_request_gates_next_allowed_at_check")
}
