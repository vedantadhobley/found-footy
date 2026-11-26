// Native discovery eligibility regressions fence old owners and reload only pending current generations.
package pg_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// TestNativeSourceDiscoveryEventRequiresCurrentPendingGeneration exercises the
// source-token/current-pointer/checklist gate without any Temporal RPC.
func TestNativeSourceDiscoveryEventRequiresCurrentPendingGeneration(t *testing.T) {
	ctx, pool, repo, fence, _ := nativeEventSetup(t)
	occurrence, evidence := nativeEpisode(t, ctx, repo, fence)
	evidence = writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, time.Second, true)
	detected, err := repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{ExpectedSessionID: fence.SessionID})
	require.NoError(t, err)
	eventID := detected.Events[0].ID
	work, err := repo.NativeSourceDiscoveryEvent(ctx, fence.Authority, fence.SessionID, eventID)
	require.NoError(t, err)
	require.Nil(t, work, "detected does not imply confirmed")
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	_, err = repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{ExpectedSessionID: fence.SessionID})
	require.NoError(t, err)
	work, err = repo.NativeSourceDiscoveryEvent(ctx, fence.Authority, fence.SessionID, eventID)
	require.NoError(t, err)
	require.NotNil(t, work)
	require.Nil(t, work.Player.ID, "name-only native actors remain eligible")
	_, err = repo.NativeSourceDiscoveryEvent(ctx, fence.Authority, uuid.New(), eventID)
	require.ErrorIs(t, err, football.ErrSourceFence)
	_, err = repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{ExpectedSessionID: uuid.New()})
	require.ErrorIs(t, err, football.ErrSourceFence)
	wrongAuthority := fence.Authority
	wrongAuthority.Epoch++
	_, err = repo.NativeSourceDiscoveryEvent(ctx, wrongAuthority, fence.SessionID, eventID)
	require.ErrorIs(t, err, football.ErrSourceFence)
	work, err = repo.NativeSourceDiscoveryEvent(ctx, fence.Authority, fence.SessionID, uuid.New())
	require.NoError(t, err)
	require.Nil(t, work)
	_, err = pool.Exec(ctx, `UPDATE fixtures SET state='completed',completed_at=clock_timestamp() WHERE id=$1`, fence.Authority.FixtureID)
	require.NoError(t, err)
	work, err = repo.NativeSourceDiscoveryEvent(ctx, fence.Authority, fence.SessionID, eventID)
	require.NoError(t, err)
	require.Nil(t, work, "queued discovery cannot start after processing exits active state")
	_, err = pool.Exec(ctx, `UPDATE fixtures SET state='active',completed_at=NULL WHERE id=$1`, fence.Authority.FixtureID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET completed_at=clock_timestamp(),outcome_class='success' WHERE event_id=$1`, eventID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO event_downstream_workflows(event_id,workflow_type,workflow_id) VALUES($1,'discovery','replay-pending')`, eventID)
	require.NoError(t, err)
	work, err = repo.NativeSourceDiscoveryEvent(ctx, fence.Authority, fence.SessionID, eventID)
	require.NoError(t, err)
	require.Nil(t, work, "a pending replay does not reopen the completed primary workflow")
}

// TestNativeSourceDiscoveryEventRechecksLeaseAfterEventLock prevents delayed
// effects from obtaining work after their reader lease expired behind contention.
func TestNativeSourceDiscoveryEventRechecksLeaseAfterEventLock(t *testing.T) {
	ctx, pool, repo, fence, _ := nativeEventSetup(t)
	occurrence, evidence := nativeEpisode(t, ctx, repo, fence)
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	stable, err := repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{})
	require.NoError(t, err)
	blocker, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = blocker.Rollback(ctx) }()
	_, err = blocker.Exec(ctx, `SELECT id FROM events WHERE id=$1 FOR UPDATE`, stable.Events[0].ID)
	require.NoError(t, err)
	finished := make(chan error, 1)
	go func() {
		_, err := repo.NativeSourceDiscoveryEvent(ctx, fence.Authority, fence.SessionID, stable.Events[0].ID)
		finished <- err
	}()
	require.Eventually(t, func() bool {
		var waiting bool
		err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database()
			AND wait_event_type='Lock' AND query LIKE '%FROM events WHERE id=$1 AND fixture_id=$2 FOR UPDATE%')`).Scan(&waiting)
		return err == nil && waiting
	}, 5*time.Second, 5*time.Millisecond)
	_, err = pool.Exec(ctx, `UPDATE fixture_source_state SET lease_until=clock_timestamp()-interval '1 second' WHERE fixture_id=$1`, fence.Authority.FixtureID)
	require.NoError(t, err)
	require.NoError(t, blocker.Commit(ctx))
	select {
	case err := <-finished:
		require.ErrorIs(t, err, football.ErrSourceFence)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

// TestNativeSourceFleetLeaseUsesCurrentNamedGeneration protects native warmup
// without fake confirmation votes and relinquishes ownership at lifecycle exits.
func TestNativeSourceFleetLeaseUsesCurrentNamedGeneration(t *testing.T) {
	ctx, pool, sources, fence, _ := nativeEventSetup(t)
	occurrence, evidence := nativeEpisode(t, ctx, sources, fence)
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, time.Second, true)
	detected, err := sources.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{})
	require.NoError(t, err)
	eventID := detected.Events[0].ID
	events := pg.NewEventRepo(pool)
	ids, err := events.ListLiveFleetEventIDs(ctx)
	require.NoError(t, err)
	require.Contains(t, ids, eventID)
	_, err = pool.Exec(ctx, `UPDATE events SET player_name=NULL WHERE id=$1`, eventID)
	require.NoError(t, err)
	ids, err = events.ListLiveFleetEventIDs(ctx)
	require.NoError(t, err)
	require.NotContains(t, ids, eventID)
	_, err = pool.Exec(ctx, `UPDATE events SET player_name='Named scorer',downstream_triggered=true WHERE id=$1`, eventID)
	require.NoError(t, err)
	ids, err = events.ListLiveFleetEventIDs(ctx)
	require.NoError(t, err)
	require.NotContains(t, ids, eventID, "native confirmation owns its browser through the atomic checklist, not the old counter")
	require.NoError(t, events.RegisterDownstreamWorkflow(ctx, eventID, "discovery", "event-"+eventID.String(), ""))
	_, err = pool.Exec(ctx, `UPDATE fixtures SET state='completed',completed_at=clock_timestamp() WHERE id=$1`, fence.Authority.FixtureID)
	require.NoError(t, err)
	ids, err = events.ListLiveFleetEventIDs(ctx)
	require.NoError(t, err)
	require.Contains(t, ids, eventID, "late unfinished work retains ownership even after fixture completion")
	_, err = pool.Exec(ctx, `UPDATE events SET removed=true,removed_reason='var',removed_at=clock_timestamp() WHERE id=$1`, eventID)
	require.NoError(t, err)
	ids, err = events.ListLiveFleetEventIDs(ctx)
	require.NoError(t, err)
	require.NotContains(t, ids, eventID)
}

// TestNativeSourceCleanupSurvivesOwnerTransfer recovers committed teardown even
// when the source lease expired and the canonical fixture has another owner.
func TestNativeSourceCleanupSurvivesOwnerTransfer(t *testing.T) {
	ctx, pool, repo, fence, _ := nativeEventSetup(t)
	occurrence, evidence := nativeEpisode(t, ctx, repo, fence)
	evidence = writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	stable, err := repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{})
	require.NoError(t, err)
	evidence.State = football.EvidenceWithdrawn
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	_, err = repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{DestructiveAllowed: true})
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE fixture_source_state SET lease_until=clock_timestamp()-interval '1 second' WHERE fixture_id=$1`, fence.Authority.FixtureID)
	require.NoError(t, err)
	ids, err := repo.NativeSourceCleanupEventIDs(ctx, fence.Authority)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{stable.Events[0].ID}, ids)
	next := fence.Authority.FixtureBinding
	next.Match = football.MatchRef{Source: football.SourceAPIFootball, ID: "reviewed-transfer"}
	require.NoError(t, repo.BindFixture(ctx, next))
	_, err = repo.AssignAuthority(ctx, next, fence.Authority.Epoch)
	require.NoError(t, err)
	ids, err = repo.NativeSourceCleanupEventIDs(ctx, fence.Authority)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{stable.Events[0].ID}, ids)
	unknown := fence.Authority
	unknown.Epoch += 100
	_, err = repo.NativeSourceCleanupEventIDs(ctx, unknown)
	require.ErrorIs(t, err, football.ErrSourceNotFound)
}
