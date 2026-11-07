// Native-event storage tests prove source-fenced generation creation without starting confirmation or discovery workflows.
package pg_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// nativeEventSetup provides one active canonical fixture and one confirmed source play with a name but no invented player/clock ID.
func nativeEventSetup(t *testing.T) (context.Context, *pg.Pool, *pg.FootballSourceRepo, football.SourceFence, football.SourceEventCreate) {
	t.Helper()
	ctx, pool, repo, binding := setupFootballSource(t)
	_, err := pool.Exec(ctx, `UPDATE fixtures SET state='active',activated_at=clock_timestamp() WHERE id=$1`, binding.FixtureID)
	require.NoError(t, err)
	identities := pg.NewFootballIdentityRepo(pool)
	require.NoError(t, identities.BackfillLegacy(ctx))
	require.NoError(t, identities.BindTeam(ctx, football.SourceESPN, "home", 40))
	require.NoError(t, identities.BindTeam(ctx, football.SourceESPN, "away", 42))
	authority := sourceAuthority(t, ctx, repo, binding)
	claim, err := repo.ClaimSourceSession(ctx, authority, 0, uuid.New(), time.Minute)
	require.NoError(t, err)
	delivery := football.SourceDelivery{Ordinal: 1, Continuity: 1, State: football.AcquisitionCatchingUp, Baseline: true, ReceivedAt: time.Now().UTC()}
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, delivery, time.Minute)
	require.NoError(t, err)
	observation := footballSourceObservation(binding)
	observation.Match.Phase = football.PhasePlaying
	observation.Inventory.Incidents = []football.Incident{{
		Ref:   football.OccurrenceRef{Match: binding.Match, PlayID: "native-goal"},
		State: football.IncidentConfirmed, Kind: football.KindGoal, Scope: football.ScopeMatch,
		TeamID: "home", Actor: &football.Actor{Name: "Named scorer"}, GoalType: football.GoalNormal,
	}}
	delivery.Ordinal, delivery.WireMID, delivery.CheckpointMID, delivery.Observation = 2, 10, 10, observation
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, delivery, time.Minute)
	require.NoError(t, err)
	delivery.Ordinal, delivery.WireMID, delivery.State, delivery.Observation = 3, 11, football.AcquisitionReady, nil
	ready, err := repo.PersistSourceDelivery(ctx, claim.Fence, delivery, time.Minute)
	require.NoError(t, err)
	occurrence, err := repo.EnsureSourceOccurrence(ctx, claim.Fence, "native-goal")
	require.NoError(t, err)
	return ctx, pool, repo, claim.Fence, football.SourceEventCreate{EventID: uuid.New(), OccurrenceID: occurrence.ID, ExpectedRevision: ready.Revision}
}

// TestNativeSourceEventCreatePreservesUnknownClockAndNameOnlyActor covers ordinary shared readers, not a private native-only projection.
func TestNativeSourceEventCreatePreservesUnknownClockAndNameOnlyActor(t *testing.T) {
	ctx, pool, repo, fence, command := nativeEventSetup(t)
	result, err := repo.CreateSourceEvent(ctx, fence, command)
	require.NoError(t, err)
	require.True(t, result.Created)
	require.Equal(t, command.EventID, result.Event.ID)
	require.Empty(t, result.Event.NaturalKey)
	require.NotNil(t, result.Event.Native)
	require.EqualValues(t, 1, result.Event.Native.Generation)
	require.Nil(t, result.Event.Minute)
	require.Nil(t, result.Event.Player.ID)
	require.Equal(t, "Named scorer", *result.Event.Player.Name)
	require.True(t, result.Event.Player.Searchable())
	require.Zero(t, result.Event.DebounceCount)
	require.False(t, result.Event.DownstreamTriggered)
	stored, err := pg.NewEventRepo(pool).Get(ctx, command.EventID)
	require.NoError(t, err)
	require.Equal(t, result.Event.Native, stored.Native)
	require.Nil(t, stored.Minute)
	listed, err := pg.NewEventRepo(pool).ListByFixture(ctx, fence.Authority.FixtureID)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	require.Equal(t, command.EventID, listed[0].ID)
	retry, err := repo.CreateSourceEvent(ctx, fence, command)
	require.NoError(t, err)
	require.False(t, retry.Created)
	require.Equal(t, command.EventID, retry.Event.ID)
	var audits, votes int
	var unknownMinute bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*),bool_and(payload->'minute'='null'::jsonb) FROM event_log WHERE event_id=$1`, command.EventID).Scan(&audits, &unknownMinute))
	require.Equal(t, 1, audits)
	require.True(t, unknownMinute)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_monitor_workflows WHERE event_id=$1`, command.EventID).Scan(&votes))
	require.Zero(t, votes, "creation is not a fake debounce vote")
	_, _, err = pg.NewEventRepo(pool).RegisterEventPresence(ctx, command.EventID, "legacy-native-presence")
	require.ErrorIs(t, err, event.ErrNativeMutation)
	_, _, err = pg.NewEventRepo(pool).RegisterEventAbsence(ctx, command.EventID, "legacy-native-absence")
	require.ErrorIs(t, err, event.ErrNativeMutation)
	other := command
	other.EventID = uuid.New()
	_, err = repo.CreateSourceEvent(ctx, fence, other)
	require.ErrorIs(t, err, football.ErrSourceFence)
}

// TestNativeSourceEventCreateFencesStaleRetriesAndRollsBackAuditFailure verifies state/audit/pointer commit together.
func TestNativeSourceEventCreateFencesStaleRetriesAndRollsBackAuditFailure(t *testing.T) {
	ctx, pool, repo, fence, command := nativeEventSetup(t)
	_, err := pool.Exec(ctx, `CREATE FUNCTION reject_native_audit() RETURNS trigger AS $$
		BEGIN RAISE EXCEPTION 'forced native audit failure'; END $$ LANGUAGE plpgsql;
		CREATE TRIGGER reject_native_audit BEFORE INSERT ON event_log FOR EACH ROW EXECUTE FUNCTION reject_native_audit();`)
	require.NoError(t, err)
	_, err = repo.CreateSourceEvent(ctx, fence, command)
	require.Error(t, err)
	var generations, count int
	require.NoError(t, pool.QueryRow(ctx, `SELECT last_generation FROM source_occurrences WHERE id=$1`, command.OccurrenceID).Scan(&generations))
	require.Zero(t, generations)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM events WHERE id=$1`, command.EventID).Scan(&count))
	require.Zero(t, count)
	_, err = pool.Exec(ctx, `DROP TRIGGER reject_native_audit ON event_log`)
	require.NoError(t, err)
	_, err = repo.CreateSourceEvent(ctx, fence, command)
	require.NoError(t, err)
	_, err = repo.ClaimSourceSession(ctx, fence.Authority, fence.Generation, uuid.New(), time.Minute)
	require.NoError(t, err)
	_, err = repo.CreateSourceEvent(ctx, fence, command)
	require.ErrorIs(t, err, football.ErrSourceFence, "cached creation cannot bypass a successor's fence")
}

// TestNativeSourceEventCreationRejectsUnknownOrStaleEvidence cannot manufacture events from a caller-owned UUID alone.
func TestNativeSourceEventCreationRejectsUnknownOrStaleEvidence(t *testing.T) {
	ctx, _, repo, fence, command := nativeEventSetup(t)
	wrongRevision := command
	wrongRevision.ExpectedRevision++
	_, err := repo.CreateSourceEvent(ctx, fence, wrongRevision)
	require.ErrorIs(t, err, football.ErrSourceFence)
	wrongOccurrence := command
	wrongOccurrence.OccurrenceID = uuid.New()
	_, err = repo.CreateSourceEvent(ctx, fence, wrongOccurrence)
	require.ErrorIs(t, err, football.ErrSourceConflict)
	missing, err := repo.EnsureSourceOccurrence(ctx, fence, "absent-play")
	require.NoError(t, err)
	wrongOccurrence.OccurrenceID = missing.ID
	_, err = repo.CreateSourceEvent(ctx, fence, wrongOccurrence)
	require.ErrorIs(t, err, football.ErrSourceConflict)
}

// TestNativeSourceEventCachedRetryRechecksLeaseAfterFixtureLock pins expiry after the initial read but before a cached result could escape.
func TestNativeSourceEventCachedRetryRechecksLeaseAfterFixtureLock(t *testing.T) {
	ctx, pool, repo, fence, command := nativeEventSetup(t)
	_, err := repo.CreateSourceEvent(ctx, fence, command)
	require.NoError(t, err)
	blocker, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = blocker.Rollback(ctx) }()
	_, err = blocker.Exec(ctx, `SELECT id FROM fixtures WHERE id=$1 FOR UPDATE`, fence.Authority.FixtureID)
	require.NoError(t, err)
	finished := make(chan error, 1)
	go func() {
		_, err := repo.CreateSourceEvent(ctx, fence, command)
		finished <- err
	}()
	require.Eventually(t, func() bool {
		var waiting bool
		err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity
			WHERE datname=current_database() AND wait_event_type='Lock'
			AND query LIKE '%FROM fixtures WHERE id=$1 FOR UPDATE%')`).Scan(&waiting)
		return err == nil && waiting
	}, 5*time.Second, 5*time.Millisecond, "retry must have passed its initial source read before expiry")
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
