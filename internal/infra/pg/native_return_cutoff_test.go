// Native return-cutoff regressions retain removed history while a new session earns fresh search and confirmation credit.
package pg_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// TestNativeRemovedReturnAfterClaimHasFreshCutoff upgrades a legacy negative
// envelope through claim/release/replay without reviving its old event or cutoff.
func TestNativeRemovedReturnAfterClaimHasFreshCutoff(t *testing.T) {
	ctx, pool, repo, fence, _ := nativeEventSetup(t)
	occurrence, evidence := nativeEpisode(t, ctx, repo, fence)
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	options := pg.NativeReconcileOptions{DestructiveAllowed: true}
	initial, err := repo.ReconcileSourceFixture(ctx, fence.Authority, options)
	require.NoError(t, err)
	require.Len(t, initial.Events, 1)
	old := initial.Events[0]
	require.True(t, old.DownstreamTriggered)
	oldCutoff := old.FirstSeenAt

	delivery, snapshot := nextNativeEvidenceDelivery(t, ctx, repo, fence)
	positive := snapshot.Inventory.Incidents[0]
	snapshot.Inventory.Incidents = []football.Incident{{Ref: positive.Ref, State: football.IncidentWithdrawn}}
	_, err = repo.PersistSourceDelivery(ctx, fence, delivery, time.Minute)
	require.NoError(t, err)
	_, negative := nativeEpisode(t, ctx, repo, fence)
	require.Equal(t, football.EvidenceWithdrawn, negative.State)
	require.Nil(t, negative.FirstSeenAt, "trusted withdrawal ends the old positive search candidate")
	require.NotNil(t, negative.Incident, "retained source facts remain diagnostic")
	// The existing aging helper also models the old persisted representation:
	// a negative envelope still carrying the retired candidate's cutoff.
	writeNativeEpisode(t, ctx, pool, occurrence.ID, negative, 70*time.Second, true)
	removed, err := repo.ReconcileSourceFixture(ctx, fence.Authority, options)
	require.NoError(t, err)
	require.Empty(t, removed.Events)
	require.Equal(t, []uuid.UUID{old.ID}, removed.CleanupEventIDs)
	claim, err := repo.ClaimSourceSession(ctx, fence.Authority, fence.Generation, uuid.New(), time.Minute)
	require.NoError(t, err)
	_, reset := nativeEpisode(t, ctx, repo, claim.Fence)
	require.Equal(t, football.EvidenceUncertain, reset.State)
	require.Nil(t, reset.FirstSeenAt, "claim must clear the legacy negative cutoff before forgetting its negative state")
	require.NotNil(t, reset.Incident)
	require.NoError(t, repo.ReleaseSourceSession(ctx, claim.Fence))
	claim, err = repo.ClaimSourceSession(ctx, fence.Authority, claim.Fence.Generation, uuid.New(), time.Minute)
	require.NoError(t, err)
	_, reset = nativeEpisode(t, ctx, repo, claim.Fence)
	require.Nil(t, reset.FirstSeenAt, "release and another claim cannot restore a retired cutoff")

	delivery = football.SourceDelivery{Ordinal: 1, Continuity: 1, State: football.AcquisitionCatchingUp,
		Baseline: true, ReceivedAt: time.Now().UTC()}
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, delivery, time.Minute)
	require.NoError(t, err)
	snapshot.Inventory.Incidents = []football.Incident{positive}
	var returnNotBefore time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&returnNotBefore))
	delivery.Ordinal, delivery.WireMID, delivery.CheckpointMID, delivery.Observation = 2, 10, 10, snapshot
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, delivery, time.Minute)
	require.NoError(t, err)
	_, replay := nativeEpisode(t, ctx, repo, claim.Fence)
	require.Equal(t, football.EvidenceUncertain, replay.State)
	require.NotNil(t, replay.FirstSeenAt)
	require.True(t, !replay.FirstSeenAt.Before(returnNotBefore))
	require.True(t, replay.FirstSeenAt.After(oldCutoff))
	require.Nil(t, replay.Since, "replay cannot spend caught-up confirmation time")
	delivery.Ordinal, delivery.WireMID, delivery.State, delivery.Observation = 3, 11, football.AcquisitionReady, nil
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, delivery, time.Minute)
	require.NoError(t, err)
	_, ready := nativeEpisode(t, ctx, repo, claim.Fence)
	require.Equal(t, replay.FirstSeenAt, ready.FirstSeenAt)
	require.NotNil(t, ready.Since)
	require.True(t, !ready.Since.Before(*ready.FirstSeenAt))
	returned, err := repo.ReconcileSourceFixture(ctx, claim.Fence.Authority, options)
	require.NoError(t, err)
	require.Len(t, returned.Events, 1)
	fresh := returned.Events[0]
	require.NotEqual(t, old.ID, fresh.ID)
	require.EqualValues(t, 2, fresh.Native.Generation)
	require.True(t, replay.FirstSeenAt.Equal(fresh.FirstSeenAt))
	require.False(t, fresh.DownstreamTriggered)
	require.Empty(t, returned.EventsToDiscover)
	require.True(t, returned.Pending)
	require.NotNil(t, returned.NextDeadline)
	require.True(t, ready.Since.Add(time.Minute).Equal(*returned.NextDeadline), "a fresh ready minute is required after the return")
	writeNativeEpisode(t, ctx, pool, occurrence.ID, ready, 70*time.Second, true)
	confirmed, err := repo.ReconcileSourceFixture(ctx, claim.Fence.Authority, options)
	require.NoError(t, err)
	require.Equal(t, fresh.ID, confirmed.Events[0].ID)
	require.True(t, confirmed.Events[0].DownstreamTriggered)
	require.Len(t, confirmed.EventsToDiscover, 1)
	retired, err := pg.NewEventRepo(pool).Get(ctx, old.ID)
	require.NoError(t, err)
	require.True(t, retired.Removed)
	require.True(t, oldCutoff.Equal(retired.FirstSeenAt))
}

// TestNativeOrdinaryGapPreservesPositiveCutoff keeps unfinished positive/provisional sightings distinct from retired candidates.
func TestNativeOrdinaryGapPreservesPositiveCutoff(t *testing.T) {
	for _, state := range []football.IncidentState{football.IncidentConfirmed, football.IncidentProvisional} {
		t.Run(string(state), func(t *testing.T) {
			ctx, _, repo, fence, _ := nativeEventSetup(t)
			if state == football.IncidentProvisional {
				delivery, snapshot := nextNativeEvidenceDelivery(t, ctx, repo, fence)
				snapshot.Inventory.Incidents[0].State = state
				_, err := repo.PersistSourceDelivery(ctx, fence, delivery, time.Minute)
				require.NoError(t, err)
			}
			_, before := nativeEpisode(t, ctx, repo, fence)
			require.NotNil(t, before.FirstSeenAt)
			require.NoError(t, repo.ReleaseSourceSession(ctx, fence))
			claim, err := repo.ClaimSourceSession(ctx, fence.Authority, fence.Generation, uuid.New(), time.Minute)
			require.NoError(t, err)
			_, after := nativeEpisode(t, ctx, repo, claim.Fence)
			require.Equal(t, before.FirstSeenAt, after.FirstSeenAt)
			require.Nil(t, after.Since)
			require.Equal(t, before.Incident, after.Incident)
		})
	}
}
