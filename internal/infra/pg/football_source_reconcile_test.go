// Native reconciliation regressions cover durable timing, generation identity, transactional closure and current-source fencing.
package pg_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// writeNativeEpisode ages disposable durable evidence without a real-minute sleep.
func writeNativeEpisode(t *testing.T, ctx context.Context, pool *pg.Pool, occurrenceID uuid.UUID, evidence football.IncidentEvidence, age time.Duration, destructive bool) football.IncidentEvidence {
	t.Helper()
	var now time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now))
	at := now.Add(-age)
	evidence.UpdatedAt = now
	if evidence.Incident != nil {
		evidence.FirstSeenAt = &at
	}
	evidence.Since, evidence.DestructiveSince = nil, nil
	if evidence.State != football.EvidenceUncertain && (evidence.State != football.EvidencePresent || evidence.Incident.HasSearchInputs()) {
		evidence.Since = &at
	}
	if evidence.State == football.EvidencePresent && evidence.Since != nil && destructive {
		evidence.DestructiveSince = &at
	}
	require.NoError(t, evidence.Validate())
	raw, err := json.Marshal(map[string]any{"version": 1, "evidence": evidence})
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE source_occurrences SET evidence=$2 WHERE id=$1`, occurrenceID, raw)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE fixture_source_state SET destructive_allowed=$2 WHERE fixture_id=(SELECT fixture_id FROM source_occurrences WHERE id=$1)`, occurrenceID, destructive)
	require.NoError(t, err)
	return evidence
}

// nativeEpisode returns the actual source episode created by accepted ordered deliveries.
func nativeEpisode(t *testing.T, ctx context.Context, repo *pg.FootballSourceRepo, fence football.SourceFence) (football.SourceOccurrence, football.IncidentEvidence) {
	t.Helper()
	occurrence, err := repo.ResolveSourceOccurrence(ctx, football.OccurrenceRef{Match: fence.Authority.Match, PlayID: "native-goal"})
	require.NoError(t, err)
	require.NotNil(t, occurrence.Evidence)
	return occurrence, *occurrence.Evidence
}

// TestNativeSourceReconcileLifecycle keeps clocks/identification on one UUID,
// but atomically replaces attribution and never revives a removed generation.
func TestNativeSourceReconcileLifecycle(t *testing.T) {
	ctx, pool, repo, fence, _ := nativeEventSetup(t)
	occurrence, evidence := nativeEpisode(t, ctx, repo, fence)
	evidence = writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, time.Second, true)
	options := pg.NativeReconcileOptions{DestructiveAllowed: true}
	detected, err := repo.ReconcileSourceFixture(ctx, fence.Authority, options)
	require.NoError(t, err)
	require.True(t, detected.Pending)
	require.True(t, detected.PublicChanged)
	require.Len(t, detected.EventsToWarm, 1)
	require.Empty(t, detected.EventsToDiscover)
	require.NotNil(t, detected.NextDeadline)
	first := detected.Events[0]
	require.Equal(t, *evidence.FirstSeenAt, first.FirstSeenAt)
	require.True(t, first.CreatedAt.After(first.FirstSeenAt), "creation time is not backdated to the first source receipt")
	require.Zero(t, first.DebounceCount)

	evidence = writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	stable, err := repo.ReconcileSourceFixture(ctx, fence.Authority, options)
	require.NoError(t, err)
	require.False(t, stable.Pending)
	require.Len(t, stable.EventsToDiscover, 1)
	require.True(t, stable.Events[0].DownstreamTriggered)
	require.Equal(t, first.ID, stable.Events[0].ID)
	require.Zero(t, stable.Events[0].DebounceCount)
	retry, err := repo.ReconcileSourceFixture(ctx, fence.Authority, options)
	require.NoError(t, err)
	require.False(t, retry.PublicChanged)
	require.Len(t, retry.EventsToDiscover, 1, "a lost commit response cannot lose the pending discovery work")
	var audits, checklists, votes int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_log WHERE event_id=$1`, first.ID).Scan(&audits))
	require.Equal(t, 2, audits)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_downstream_workflows WHERE event_id=$1`, first.ID).Scan(&checklists))
	require.Equal(t, 1, checklists)
	var purpose string
	require.NoError(t, pool.QueryRow(ctx, `SELECT metadata->>'discovery_purpose' FROM event_downstream_workflows WHERE event_id=$1`, first.ID).Scan(&purpose))
	require.Equal(t, "natural_live", purpose)
	root := routeMetadata(t, ctx, pool, first.ID, "event-"+first.ID.String())
	require.JSONEq(t, `{"version":1}`, string(root["twitter_route"]))
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_monitor_workflows WHERE event_id=$1`, first.ID).Scan(&votes))
	require.Zero(t, votes)

	minute := 21
	evidence.Incident.Actor.ID = "source-player"
	evidence.Incident.Assist = &football.Actor{ID: "source-assist", Name: "Assistant"}
	evidence.Incident.Clock = football.Clock{Minute: &minute, Period: football.PeriodFirstHalf}
	evidence = writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	refined, err := repo.ReconcileSourceFixture(ctx, fence.Authority, options)
	require.NoError(t, err)
	require.Equal(t, first.ID, refined.Events[0].ID)
	require.NotNil(t, refined.Events[0].Player.ID)
	require.NotNil(t, refined.Events[0].Assist.ID)
	require.Equal(t, &minute, refined.Events[0].Minute)
	_, err = pg.NewFootballIdentityRepo(pool).ResolvePlayer(ctx, football.SourceESPN, "source-player")
	require.NoError(t, err, "source identities allocate in the canonical transaction, not an outside preflight")
	evidence.Incident.Clock = football.Clock{}
	evidence.Incident.Assist = nil
	evidence = writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	retained, err := repo.ReconcileSourceFixture(ctx, fence.Authority, options)
	require.NoError(t, err)
	require.Equal(t, &minute, retained.Events[0].Minute, "unavailable source metadata cannot erase a known clock")
	require.NotNil(t, retained.Events[0].Assist.ID)
	require.False(t, retained.PublicChanged, "retaining already accepted facts is not a public mutation")

	evidence.Incident.Actor = &football.Actor{ID: "corrected-player", Name: "Corrected scorer"}
	evidence = writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, time.Second, true)
	pending, err := repo.ReconcileSourceFixture(ctx, fence.Authority, options)
	require.NoError(t, err)
	require.True(t, pending.Pending)
	require.Equal(t, first.ID, pending.Events[0].ID)
	evidence = writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	replaced, err := repo.ReconcileSourceFixture(ctx, fence.Authority, options)
	require.NoError(t, err)
	require.Len(t, replaced.Events, 1)
	second := replaced.Events[0]
	require.NotEqual(t, first.ID, second.ID)
	require.EqualValues(t, 2, second.Native.Generation)
	require.True(t, second.DownstreamTriggered)
	require.Equal(t, []uuid.UUID{first.ID}, replaced.CleanupEventIDs)
	old, err := pg.NewEventRepo(pool).Get(ctx, first.ID)
	require.NoError(t, err)
	require.True(t, old.Removed)
	require.Equal(t, "Named scorer", *old.Player.Name, "history must not acquire the successor's attribution")
	var correctionSince time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT (payload->>'since')::timestamptz FROM event_log
		WHERE event_id=$1 AND event_type='event.removed' AND payload->>'reason'='source_correction'`, first.ID).Scan(&correctionSince))
	require.Equal(t, *evidence.DestructiveSince, correctionSince)

	_, err = pool.Exec(ctx, `INSERT INTO event_search_candidates(event_id,fixture_id,search_attempt,query,tweet_url,video_page_url)
		VALUES($1,$2,1,'query','https://x.com/example/status/1','https://x.com/example/status/1')`, second.ID, second.FixtureID)
	require.NoError(t, err)
	evidence.State = football.EvidenceWithdrawn
	evidence = writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, time.Second, true)
	pending, err = repo.ReconcileSourceFixture(ctx, fence.Authority, options)
	require.NoError(t, err)
	require.True(t, pending.Pending)
	evidence = writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	removed, err := repo.ReconcileSourceFixture(ctx, fence.Authority, options)
	require.NoError(t, err)
	require.Empty(t, removed.Events)
	require.Len(t, removed.CleanupEventIDs, 2)
	var candidate, reason, outcome string
	require.NoError(t, pool.QueryRow(ctx, `SELECT outcome_class,reject_reason FROM event_search_candidates WHERE event_id=$1`, second.ID).Scan(&candidate, &reason))
	require.Equal(t, "rejected", candidate)
	require.Equal(t, "event_removed", reason)
	require.NoError(t, pool.QueryRow(ctx, `SELECT outcome_class FROM event_downstream_workflows WHERE event_id=$1 AND completed_at IS NOT NULL`, second.ID).Scan(&outcome))
	require.Equal(t, "event_removed", outcome)

	evidence.State = football.EvidencePresent
	evidence = writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, time.Second, true)
	returned, err := repo.ReconcileSourceFixture(ctx, fence.Authority, options)
	require.NoError(t, err)
	require.True(t, returned.Pending)
	require.Len(t, returned.Events, 1)
	require.EqualValues(t, 3, returned.Events[0].Native.Generation)
	require.NotEqual(t, second.ID, returned.Events[0].ID)
	require.False(t, returned.Events[0].DownstreamTriggered)
	require.Zero(t, returned.Events[0].DebounceCount)
}

// TestNativeSourceReconcileBareActorAndPositiveRefinement keeps unidentified
// display context without searches, fake IDs, or a permanently pending timer.
func TestNativeSourceReconcileBareActorAndPositiveRefinement(t *testing.T) {
	ctx, pool, repo, fence, _ := nativeEventSetup(t)
	occurrence, evidence := nativeEpisode(t, ctx, repo, fence)
	evidence.Incident.Actor = nil
	evidence = writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, false)
	bare, err := repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{})
	require.NoError(t, err)
	require.Len(t, bare.Events, 1)
	require.Nil(t, bare.Events[0].Player.Name)
	require.Nil(t, bare.Events[0].Player.ID)
	require.False(t, bare.Pending)
	require.Empty(t, bare.EventsToWarm)
	require.Empty(t, bare.EventsToDiscover)
	evidence.Incident.Actor = &football.Actor{Name: "Eventually identified"}
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, time.Second, false)
	refined, err := repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{})
	require.NoError(t, err)
	require.Equal(t, bare.Events[0].ID, refined.Events[0].ID)
	require.True(t, refined.Pending)
	require.Len(t, refined.EventsToWarm, 1)
	require.Nil(t, refined.Events[0].Player.ID)
}

// TestNativeSourceReconcileDestructivePermission requires both current server
// permission and the retained sample's semantic eligibility, including retries.
func TestNativeSourceReconcileDestructivePermission(t *testing.T) {
	ctx, pool, repo, fence, _ := nativeEventSetup(t)
	occurrence, evidence := nativeEpisode(t, ctx, repo, fence)
	evidence = writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	stable, err := repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{})
	require.NoError(t, err)
	require.True(t, stable.Events[0].DownstreamTriggered, "positive confirmation does not require destructive permission")
	evidence.State = football.EvidenceWithdrawn
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	held, err := repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{})
	require.NoError(t, err)
	require.Len(t, held.Events, 1)
	require.True(t, held.Pending)
	_, err = pool.Exec(ctx, `UPDATE fixture_source_state SET destructive_allowed=false WHERE fixture_id=$1`, fence.Authority.FixtureID)
	require.NoError(t, err)
	held, err = repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{DestructiveAllowed: true})
	require.NoError(t, err)
	require.Len(t, held.Events, 1)
	require.True(t, held.Pending)
	_, err = pool.Exec(ctx, `UPDATE fixture_source_state SET lease_until=clock_timestamp()-interval '1 second' WHERE fixture_id=$1`, fence.Authority.FixtureID)
	require.NoError(t, err)
	_, err = repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{DestructiveAllowed: true})
	require.ErrorIs(t, err, football.ErrSourceFence, "retry work never bypasses the latest lease")
}

// TestNativeSourceReconcileCorrectionRollback keeps retirement, generation,
// checklist closure and newly allocated actor identity in the same transaction.
func TestNativeSourceReconcileCorrectionRollback(t *testing.T) {
	ctx, pool, repo, fence, _ := nativeEventSetup(t)
	occurrence, evidence := nativeEpisode(t, ctx, repo, fence)
	evidence = writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	options := pg.NativeReconcileOptions{DestructiveAllowed: true}
	stable, err := repo.ReconcileSourceFixture(ctx, fence.Authority, options)
	require.NoError(t, err)
	evidence.Incident.Actor = &football.Actor{ID: "rollback-player", Name: "Corrected player"}
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	_, err = pool.Exec(ctx, `CREATE FUNCTION reject_native_successor_audit() RETURNS trigger AS $$
		BEGIN IF NEW.event_type='event.detected' THEN RAISE EXCEPTION 'forced successor audit failure'; END IF; RETURN NEW; END $$ LANGUAGE plpgsql;
		CREATE TRIGGER reject_native_successor_audit BEFORE INSERT ON event_log FOR EACH ROW EXECUTE FUNCTION reject_native_successor_audit();`)
	require.NoError(t, err)
	_, err = repo.ReconcileSourceFixture(ctx, fence.Authority, options)
	require.Error(t, err)
	current, err := pg.NewEventRepo(pool).Get(ctx, stable.Events[0].ID)
	require.NoError(t, err)
	require.False(t, current.Removed)
	stored, err := repo.ResolveSourceOccurrence(ctx, evidence.Ref)
	require.NoError(t, err)
	require.EqualValues(t, 1, stored.LastGeneration)
	require.Equal(t, current.ID, *stored.CurrentEventID)
	var pending bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT completed_at IS NULL FROM event_downstream_workflows WHERE event_id=$1`, current.ID).Scan(&pending))
	require.True(t, pending)
	_, err = pg.NewFootballIdentityRepo(pool).ResolvePlayer(ctx, football.SourceESPN, "rollback-player")
	require.ErrorIs(t, err, football.ErrSourceNotFound)
}

// TestNativeSourceReconcileFinalFenceAfterEventLock prevents a lease expiry
// during video-placement contention from committing a ready-looking old sample.
func TestNativeSourceReconcileFinalFenceAfterEventLock(t *testing.T) {
	ctx, pool, repo, fence, _ := nativeEventSetup(t)
	occurrence, evidence := nativeEpisode(t, ctx, repo, fence)
	evidence = writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, time.Second, true)
	detected, err := repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{})
	require.NoError(t, err)
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	blocker, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = blocker.Rollback(ctx) }()
	_, err = blocker.Exec(ctx, `SELECT id FROM events WHERE id=$1 FOR UPDATE`, detected.Events[0].ID)
	require.NoError(t, err)
	finished := make(chan error, 1)
	go func() {
		_, err := repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{})
		finished <- err
	}()
	require.Eventually(t, func() bool {
		var waiting bool
		err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity
			WHERE datname=current_database() AND wait_event_type='Lock'
			AND query LIKE '%FROM events WHERE id=$1 FOR UPDATE%')`).Scan(&waiting)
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
	current, err := pg.NewEventRepo(pool).Get(ctx, detected.Events[0].ID)
	require.NoError(t, err)
	require.False(t, current.DownstreamTriggered, "the final fence rolls back latch, checklist and stable audit")
	var checklist int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_downstream_workflows WHERE event_id=$1`, current.ID).Scan(&checklist))
	require.Zero(t, checklist)
}

// TestNativeSourceReconcileConcurrentRetry serializes overlapping owner wakes
// without duplicated generations, audits or discovery ownership.
func TestNativeSourceReconcileConcurrentRetry(t *testing.T) {
	ctx, pool, repo, fence, _ := nativeEventSetup(t)
	occurrence, evidence := nativeEpisode(t, ctx, repo, fence)
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	finished := make(chan struct {
		result pg.NativeReconcileResult
		err    error
	}, 4)
	for range 4 {
		go func() {
			result, err := repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{})
			finished <- struct {
				result pg.NativeReconcileResult
				err    error
			}{result, err}
		}()
	}
	var selected uuid.UUID
	for range 4 {
		out := <-finished
		require.NoError(t, out.err)
		require.Len(t, out.result.EventsToDiscover, 1)
		if selected == uuid.Nil {
			selected = out.result.EventsToDiscover[0].ID
		}
		require.Equal(t, selected, out.result.EventsToDiscover[0].ID)
	}
	var generations, audits, checklists int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM events WHERE fixture_id=$1`, fence.Authority.FixtureID).Scan(&generations))
	require.Equal(t, 1, generations)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_log WHERE event_id=$1`, selected).Scan(&audits))
	require.Equal(t, 2, audits)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_downstream_workflows WHERE event_id=$1`, selected).Scan(&checklists))
	require.Equal(t, 1, checklists)
}
