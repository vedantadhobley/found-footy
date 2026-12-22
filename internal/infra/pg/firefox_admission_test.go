// Firefox admission tests use independent PostgreSQL sessions without Docker fleet traffic.
package pg_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// TestFirefoxAdmissionScopes holds the first lock while a second worker tries
// both networks. The short deadline bounds regressions to blocking acquisition.
func TestFirefoxAdmissionScopes(t *testing.T) {
	ctx, first, second := setupTwitterAPIGates(t)
	try := pg.FirefoxAdmission(second)
	calls := 0
	record := func() error {
		calls++
		return nil
	}
	acquired, err := pg.FirefoxAdmission(first)(ctx, "fleet-a", func() error {
		attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		got, err := try(attempt, "fleet-a", record)
		require.NoError(t, err)
		require.False(t, got)
		require.Zero(t, calls)
		got, err = try(attempt, "fleet-b", record)
		require.NoError(t, err)
		require.True(t, got)
		require.Equal(t, 1, calls)
		return nil
	})
	require.NoError(t, err)
	require.True(t, acquired)
	acquired, err = try(ctx, "fleet-a", record)
	require.NoError(t, err)
	require.True(t, acquired)
	require.Equal(t, 2, calls)
}

// TestFirefoxAdmissionCleanup pins the original connection so that discarding
// it on cancellation cannot masquerade as a successful rollback.
func TestFirefoxAdmissionCleanup(t *testing.T) {
	ctx, first, second := setupTwitterAPIGates(t)
	conn, err := first.Acquire(ctx)
	require.NoError(t, err)
	defer conn.Release()
	try := pg.FirefoxAdmission(conn.Conn())
	const network = "fleet-a"
	checkReleased := func() {
		t.Helper()
		require.NoError(t, conn.Ping(ctx))
		require.Equal(t, byte('I'), conn.Conn().PgConn().TxStatus())
		got, err := pg.FirefoxAdmission(second)(ctx, network, func() error { return nil })
		require.NoError(t, err)
		require.True(t, got)
	}

	failed := errors.New("start failed")
	got, err := try(ctx, network, func() error { return failed })
	require.True(t, got)
	require.ErrorIs(t, err, failed)
	checkReleased()

	attempt, cancel := context.WithCancel(ctx)
	defer cancel()
	got, err = try(attempt, network, func() error {
		cancel()
		return attempt.Err()
	})
	require.True(t, got)
	require.ErrorIs(t, err, context.Canceled)
	checkReleased()

	got, err = try(attempt, network, func() error {
		t.Fatal("a canceled request must not run the callback")
		return nil
	})
	require.False(t, got)
	require.ErrorIs(t, err, context.Canceled)
	checkReleased()

	require.PanicsWithValue(t, failed, func() {
		_, _ = try(ctx, network, func() error { panic(failed) })
	})
	checkReleased()
}
