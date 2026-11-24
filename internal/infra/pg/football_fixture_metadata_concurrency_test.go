// Concurrent metadata regressions prove the shared fixture lock preserves a newer committed live projection.
package pg_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// TestFootballMetadataWaitsForConcurrentLiveProjection commits a live score and
// clock while each metadata writer is demonstrably waiting for the same row.
func TestFootballMetadataWaitsForConcurrentLiveProjection(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	sources := pg.NewFootballSourceRepo(pool)
	for index, refresh := range []bool{false, true} {
		t.Run(map[bool]string{false: "import", true: "refresh"}[refresh], func(t *testing.T) {
			in, binding := countryMetadataFixture(t, ctx, pool, sources, 400+index, false)
			_, err := pool.Exec(ctx, `UPDATE fixtures SET league_country='',league_round='' WHERE id=$1`, binding.FixtureID)
			require.NoError(t, err)
			authority, err := sources.AssignAuthority(ctx, binding, 0)
			require.NoError(t, err)
			_, err = sources.ClaimSourceSession(ctx, authority, 0, uuid.New(), time.Minute)
			require.NoError(t, err)
			_, beforeSource := countryMetadataSnapshot(t, ctx, pool, binding.FixtureID)
			beforeRelated := footballMetadataRelatedSnapshot(t, ctx, pool, binding.FixtureID)
			in.Match.Competition.Country, in.Match.Competition.Round = "England", "League Phase"
			writeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			liveTx, err := pool.Begin(ctx)
			require.NoError(t, err)
			defer func() { _ = liveTx.Rollback(ctx) }()
			var livePID int32
			require.NoError(t, liveTx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&livePID))
			var lockedID int64
			require.NoError(t, liveTx.QueryRow(ctx, `SELECT id FROM fixtures WHERE id=$1 FOR UPDATE`, binding.FixtureID).Scan(&lockedID))
			require.Equal(t, binding.FixtureID, lockedID)
			type writeResult struct {
				result football.FixtureImportResult
				err    error
			}
			done := make(chan writeResult, 1)
			go func() {
				result, err := footballMetadataWrite(writeCtx, sources, in, refresh)
				done <- writeResult{result: result, err: err}
			}()
			// Observe the actual database blocker, not elapsed time or goroutine
			// startup. This also proves the writer has reached its fixture lock.
			require.Eventually(t, func() bool {
				var blocked bool
				err := pool.QueryRow(writeCtx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity a
					WHERE a.datname=current_database() AND a.wait_event_type='Lock'
					AND a.query LIKE '%FROM fixtures WHERE id=$1 FOR UPDATE%'
					AND $1=ANY(pg_blocking_pids(a.pid)))`, livePID).Scan(&blocked)
				return err == nil && blocked
			}, 5*time.Second, 10*time.Millisecond, "metadata must wait behind the live fixture transaction")
			liveAt := in.ObservedAt.Add(10 * time.Minute)
			_, err = liveTx.Exec(ctx, `UPDATE fixtures SET home_score=3,away_score=2,
				api_elapsed=74,api_extra=3,last_polled_at=$2,last_activity_at=$2 WHERE id=$1`, binding.FixtureID, liveAt)
			require.NoError(t, err)
			var liveFixture []byte
			require.NoError(t, liveTx.QueryRow(ctx, `SELECT to_jsonb(f)-'updated_at' FROM fixtures f WHERE id=$1`, binding.FixtureID).Scan(&liveFixture))
			require.NoError(t, liveTx.Commit(ctx))
			select {
			case outcome := <-done:
				require.NoError(t, outcome.err)
				require.Equal(t, binding, outcome.result.Binding)
				require.Equal(t, football.ImportUpdated, outcome.result.Outcome)
			case <-writeCtx.Done():
				t.Fatalf("metadata did not complete after live commit: %v", writeCtx.Err())
			}
			requireFootballMetadataOnly(t, ctx, pool, binding.FixtureID, liveFixture, beforeSource, beforeRelated, "England", "League Phase")
			stored, err := fixtures.Get(ctx, binding.FixtureID)
			require.NoError(t, err)
			require.Equal(t, 3, *stored.HomeScore)
			require.Equal(t, 2, *stored.AwayScore)
			require.Equal(t, 74, *stored.APIElapsed)
			require.Equal(t, 3, *stored.APIExtra)
			require.True(t, liveAt.Equal(*stored.LastPolledAt))
		})
	}
}
