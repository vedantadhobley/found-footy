// Event ownership regressions isolate legacy provider mutations while preserving provider-neutral completion after native retirement.
package pg_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// TestLegacyEventWritersFenceNativeFixtureAuthority checks both fresh writes and
// cached votes against persisted ownership, not an event's legacy-shaped key.
func TestLegacyEventWritersFenceNativeFixtureAuthority(t *testing.T) {
	ctx, pool, repo, fixtures := setupEventRepo(t)
	const fixtureID int64 = 993101
	seedFixture(t, ctx, fixtures, fixtureID)
	sources := pg.NewFootballSourceRepo(pool)
	binding := football.FixtureBinding{FixtureID: fixtureID, Match: football.MatchRef{Source: football.SourceESPN, ID: "event-fence-match"}}
	require.NoError(t, sources.BindFixture(ctx, binding))
	current := makeGoalEvent(fixtureID, 1)
	require.NoError(t, repo.Insert(ctx, current, "initial"), "a reviewed mapping alone does not transfer authority")
	placeholder := event.New(fixtureID, current.Team, event.Player{}, event.TypeGoal, current.Detail, 31, nil, 1, current.FirstSeenAt)
	require.NoError(t, repo.Insert(ctx, placeholder, "placeholder"))
	fresh := *current
	fresh.Minute = eventMinute(33)
	require.NoError(t, repo.UpdateMutableFields(ctx, current.ID, &fresh))
	_, _, err := repo.RegisterEventPresence(ctx, current.ID, "mapped-presence")
	require.NoError(t, err)
	before, err := repo.Get(ctx, current.ID)
	require.NoError(t, err)
	authority, err := sources.AssignAuthority(ctx, binding, 0)
	require.NoError(t, err)
	claim, err := sources.ClaimSourceSession(ctx, authority, 0, uuid.New(), time.Minute)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE fixture_source_state SET lease_until=clock_timestamp()-interval '1 second' WHERE fixture_id=$1`, fixtureID)
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, claim.Fence.SessionID)
	for _, insert := range []func(*event.Event) error{
		func(e *event.Event) error { return repo.Insert(ctx, e, "forbidden-insert") },
		func(e *event.Event) error {
			return repo.InsertWithAudit(ctx, e, "forbidden-audit", guardedDetectedAudit(t, e))
		},
	} {
		require.ErrorIs(t, insert(makeGoalEvent(fixtureID, 2)), football.ErrSourceFence)
	}
	for _, workflowID := range []string{"initial", "forbidden-presence"} {
		_, _, err = repo.RegisterEventPresence(ctx, current.ID, workflowID)
		require.ErrorIs(t, err, football.ErrSourceFence, "even a cached vote must not escape the new owner")
	}
	_, _, err = repo.RegisterEventAbsence(ctx, current.ID, "forbidden-absence")
	require.ErrorIs(t, err, football.ErrSourceFence)
	fresh.Minute = eventMinute(44)
	fresh.FixtureID = fixtureID + 1
	require.ErrorIs(t, repo.UpdateMutableFields(ctx, current.ID, &fresh), football.ErrSourceFence, "the stored parent controls ownership")
	require.ErrorIs(t, repo.DeleteUnknownEvent(ctx, placeholder.ID), football.ErrSourceFence)
	after, err := repo.Get(ctx, current.ID)
	require.NoError(t, err)
	require.Equal(t, before, after)
	_, err = repo.Get(ctx, placeholder.ID)
	require.NoError(t, err)
	var events, presence, absence, audits int
	require.NoError(t, pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM events WHERE fixture_id=$1),
		(SELECT count(*) FROM event_monitor_workflows v JOIN events e ON e.id=v.event_id WHERE e.fixture_id=$1),
		(SELECT count(*) FROM event_drop_workflows v JOIN events e ON e.id=v.event_id WHERE e.fixture_id=$1),
		(SELECT count(*) FROM event_log WHERE fixture_id=$1)`, fixtureID).Scan(&events, &presence, &absence, &audits))
	require.Equal(t, 2, events)
	require.Equal(t, 2, presence)
	require.Zero(t, absence)
	require.Zero(t, audits)
}

// TestLegacyEventInsertRejectsNativeCreationOrigin closes the interval between
// native fixture allocation and its first authority assignment.
func TestLegacyEventInsertRejectsNativeCreationOrigin(t *testing.T) {
	ctx, pool, _ := setupRepo(t)
	created, err := pg.NewFootballSourceRepo(pool).ImportFixture(ctx, nativeFixtureImport())
	require.NoError(t, err)
	_, err = pg.NewFootballSourceRepo(pool).CurrentSourceState(ctx, created.Binding.FixtureID)
	require.ErrorIs(t, err, football.ErrSourceNotFound)
	require.ErrorIs(t, pg.NewEventRepo(pool).Insert(ctx, makeGoalEvent(created.Binding.FixtureID, 1), "old-provider"), football.ErrSourceFence)
}

// TestEventUpsertPreservesNativeLifecycle treats completion as monotonic and
// cannot use a stale or forged legacy DTO to remove or revive native rows.
func TestEventUpsertPreservesNativeLifecycle(t *testing.T) {
	for _, mode := range []string{"native-binding", "owned-legacy-row"} {
		t.Run(mode, func(t *testing.T) {
			ctx, pool, repo, fixtures := setupEventRepo(t)
			const fixtureID int64 = 993102
			seedFixture(t, ctx, fixtures, fixtureID)
			var id uuid.UUID
			if mode == "native-binding" {
				id, _ = seedNativeReadEvent(t, ctx, pool, fixtureID)
			} else {
				e := makeGoalEvent(fixtureID, 1)
				require.NoError(t, repo.Insert(ctx, e, "seed"))
				id = e.ID
				sources := pg.NewFootballSourceRepo(pool)
				binding := football.FixtureBinding{FixtureID: fixtureID, Match: football.MatchRef{Source: football.SourceESPN, ID: "upsert-fence-match"}}
				require.NoError(t, sources.BindFixture(ctx, binding))
				_, err := sources.AssignAuthority(ctx, binding, 0)
				require.NoError(t, err)
			}
			stale := makeGoalEvent(fixtureID+999, 1)
			stale.ID = id
			stale.MonitorComplete = true
			require.NoError(t, stale.Remove(event.RemovalVAR, time.Now()))
			require.NoError(t, repo.Upsert(ctx, stale))
			got, err := repo.Get(ctx, id)
			require.NoError(t, err)
			require.True(t, got.MonitorComplete)
			require.False(t, got.Removed, "completion cannot enact native source removal")
			require.Nil(t, got.RemovedAt)
			stale.MonitorComplete, stale.DownloadComplete = false, true
			stale.Removed, stale.RemovedAt, stale.RemovedReason = false, nil, nil
			stale.Telemetry = map[string]any{"completion": "retained"}
			_, err = pool.Exec(ctx, `UPDATE events SET removed=true,removed_reason='var',removed_at=clock_timestamp() WHERE id=$1`, id)
			require.NoError(t, err)
			require.NoError(t, repo.Upsert(ctx, stale))
			got, err = repo.Get(ctx, id)
			require.NoError(t, err)
			require.True(t, got.MonitorComplete, "stale completion cannot undo another completion")
			require.True(t, got.DownloadComplete)
			require.True(t, got.Removed, "stale completion cannot revive a removed generation")
			require.NotNil(t, got.RemovedAt)
			require.Equal(t, event.RemovalVAR, *got.RemovedReason)
			require.Equal(t, map[string]any{"completion": "retained"}, got.Telemetry)
		})
	}
}

// TestEventUpsertWaitsBehindNativeRetirement proves completion cannot lock an
// event ahead of the fixture authority transaction and then overwrite removal.
func TestEventUpsertWaitsBehindNativeRetirement(t *testing.T) {
	ctx, pool, repo, fixtures := setupEventRepo(t)
	const fixtureID int64 = 993103
	seedFixture(t, ctx, fixtures, fixtureID)
	id, _ := seedNativeReadEvent(t, ctx, pool, fixtureID)
	stale, err := repo.Get(ctx, id)
	require.NoError(t, err)
	stale.DownloadComplete = true
	barrier, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = barrier.Rollback(ctx) }()
	_, err = barrier.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, fixtureID)
	require.NoError(t, err)
	result := make(chan error, 1)
	go func() { result <- repo.Upsert(ctx, stale) }()
	require.Eventually(t, func() bool {
		var waiting bool
		err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database()
			AND wait_event='advisory' AND query LIKE '%pg_advisory_xact_lock%')`).Scan(&waiting)
		return err == nil && waiting
	}, 5*time.Second, 10*time.Millisecond)
	_, err = barrier.Exec(ctx, `UPDATE events SET removed=true,removed_reason='var',removed_at=clock_timestamp(),monitor_complete=true WHERE id=$1`, id)
	require.NoError(t, err)
	require.NoError(t, barrier.Commit(ctx))
	require.NoError(t, <-result)
	got, err := repo.Get(ctx, id)
	require.NoError(t, err)
	require.True(t, got.Removed)
	require.True(t, got.MonitorComplete)
	require.True(t, got.DownloadComplete)
}
