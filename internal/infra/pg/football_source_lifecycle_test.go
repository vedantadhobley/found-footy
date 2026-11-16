// Native lifecycle regressions cover grace, final-result projection, independent pending debt and atomic completion.
package pg_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// nativeLifecycleSetup extends existing source/event fixtures with the reviewed
// competition mapping required by a canonical fixture projection.
func nativeLifecycleSetup(t *testing.T) (context.Context, *pg.Pool, *pg.FootballSourceRepo, football.SourceFence, football.SourceOccurrence, football.IncidentEvidence, football.Observation) {
	t.Helper()
	ctx, pool, repo, fence, _ := nativeEventSetup(t)
	require.NoError(t, pg.NewFootballIdentityRepo(pool).BindCompetition(ctx, football.SourceESPN, "league", 39))
	occurrence, evidence := nativeEpisode(t, ctx, repo, fence)
	state, err := repo.CurrentSourceState(ctx, fence.Authority.FixtureID)
	require.NoError(t, err)
	observation := *state.Observation
	observation.Match.Phase, observation.Match.FinalStage = football.PhaseFinished, football.FinalStageRegulation
	observation.Match.Score = football.Score{Home: lifecycleInt(1), Away: lifecycleInt(0)}
	return ctx, pool, repo, fence, occurrence, evidence, observation
}

// writeNativeLifecycleObservation seeds disposable durable source state without
// sleeps; ordered terminal episode persistence has its own source-storage tests.
func writeNativeLifecycleObservation(t *testing.T, ctx context.Context, pool *pg.Pool, fence football.SourceFence, observation football.Observation, age time.Duration, destructive bool) *time.Time {
	t.Helper()
	require.NoError(t, observation.Validate())
	raw, err := json.Marshal(map[string]any{"version": 1, "observation": observation})
	require.NoError(t, err)
	var since *time.Time
	if observation.Match.Phase == football.PhaseFinished || observation.Match.Phase == football.PhaseCancelled || observation.Match.Phase == football.PhaseAbandoned || observation.Match.Phase == football.PhaseAwarded {
		var now time.Time
		require.NoError(t, pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now))
		at := now.Add(-age)
		since = &at
	}
	_, err = pool.Exec(ctx, `UPDATE fixture_source_state SET normalized_observation=$2,terminal_since=$3,destructive_allowed=$4 WHERE fixture_id=$1`, fence.Authority.FixtureID, raw, since, destructive)
	require.NoError(t, err)
	return since
}

// lifecycleInt creates detached nullable score/clock facts.
func lifecycleInt(value int) *int { return &value }

// lifecycleOptions enables only the local tested fixture transaction; runtime
// destructive permission remains separately default-off.
func lifecycleOptions() pg.NativeReconcileOptions {
	return pg.NativeReconcileOptions{LifecycleEnabled: true, DestructiveAllowed: true}
}

// TestNativeFixtureLifecycleGraceAndDiagnosticParity keeps the one-hour grace
// and permits permanently missing never-observed goals to retire afterward.
func TestNativeFixtureLifecycleGraceAndDiagnosticParity(t *testing.T) {
	for _, age := range []time.Duration{30 * time.Minute, 2 * time.Hour} {
		t.Run(age.String(), func(t *testing.T) {
			ctx, pool, repo, fence, occurrence, evidence, observation := nativeLifecycleSetup(t)
			evidence.State = football.EvidenceUncertain
			writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, time.Second, true)
			observation.Inventory.Incidents = []football.Incident{}
			observation.Match.Score.Home = lifecycleInt(2)
			since := writeNativeLifecycleObservation(t, ctx, pool, fence, observation, age, true)
			result, err := repo.ReconcileSourceFixture(ctx, fence.Authority, lifecycleOptions())
			require.NoError(t, err)
			require.True(t, result.ProjectionKnown)
			require.Equal(t, apifootball.StatusFullTime, result.Fixture.APIStatus.Short)
			require.True(t, since.Equal(*result.Fixture.TerminalObservedAt))
			require.NotNil(t, result.Completion.DurableScoreEventParity)
			require.False(t, *result.Completion.DurableScoreEventParity)
			if age < time.Hour {
				require.False(t, result.Completed)
				require.Equal(t, fixture.StateActive, result.Fixture.State)
				require.NotNil(t, result.NextDeadline)
				require.True(t, since.Add(time.Hour).Equal(*result.NextDeadline))
			} else {
				require.True(t, result.Completed)
				require.True(t, result.Completion.Ready)
				require.Equal(t, fixture.StateCompleted, result.Fixture.State)
				require.Nil(t, result.NextDeadline, "an expired grace cannot spin the owner")
				var audits int
				require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_log WHERE fixture_id=$1 AND event_type='fixture.completed'`, fence.Authority.FixtureID).Scan(&audits))
				require.Equal(t, 1, audits)
			}
		})
	}
}

// TestNativeFixtureLifecycleUnknownActorDoesNotInventWork keeps a legitimate
// unknown scorer nonblocking without requiring an ID or faking counter votes.
func TestNativeFixtureLifecycleUnknownActorDoesNotInventWork(t *testing.T) {
	ctx, pool, repo, fence, occurrence, evidence, observation := nativeLifecycleSetup(t)
	evidence.Incident.Actor = nil
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, time.Second, true)
	observation.Inventory.Incidents[0].Actor = nil
	writeNativeLifecycleObservation(t, ctx, pool, fence, observation, 2*time.Hour, true)
	result, err := repo.ReconcileSourceFixture(ctx, fence.Authority, lifecycleOptions())
	require.NoError(t, err)
	require.True(t, result.Completed)
	require.False(t, result.Pending)
	require.Len(t, result.Events, 1)
	require.Nil(t, result.Events[0].Player.Name)
	require.Zero(t, result.Events[0].DebounceCount)
	require.Empty(t, result.EventsToDiscover)
}

// TestNativeFixtureLifecycleNamedDebounceAndDownstreamAreIndependent blocks
// retirement first on the native minute and then on its atomic checklist.
func TestNativeFixtureLifecycleNamedDebounceAndDownstreamAreIndependent(t *testing.T) {
	ctx, pool, repo, fence, occurrence, evidence, observation := nativeLifecycleSetup(t)
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, time.Second, true)
	writeNativeLifecycleObservation(t, ctx, pool, fence, observation, 2*time.Hour, true)
	pending, err := repo.ReconcileSourceFixture(ctx, fence.Authority, lifecycleOptions())
	require.NoError(t, err)
	require.True(t, pending.Pending)
	require.False(t, pending.Completed)
	require.NotNil(t, pending.NextDeadline)
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	stable, err := repo.ReconcileSourceFixture(ctx, fence.Authority, lifecycleOptions())
	require.NoError(t, err)
	require.False(t, stable.Pending)
	require.False(t, stable.Completed, "completed native timer cannot bypass downstream work")
	require.Nil(t, stable.NextDeadline)
	_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET completed_at=clock_timestamp(),outcome_class='success' WHERE event_id=$1`, stable.Events[0].ID)
	require.NoError(t, err)
	complete, err := repo.ReconcileSourceFixture(ctx, fence.Authority, lifecycleOptions())
	require.NoError(t, err)
	require.True(t, complete.Completed)
	require.Zero(t, complete.Events[0].DebounceCount)
}

// TestNativeFixtureLifecyclePolicyHeldDebtIsNotPending catches contradictions
// that have no qualified timer but still require future canonical work.
func TestNativeFixtureLifecyclePolicyHeldDebtIsNotPending(t *testing.T) {
	for _, kind := range []string{"correction", "omission", "reclassification", "provisional"} {
		t.Run(kind, func(t *testing.T) {
			ctx, pool, repo, fence, occurrence, evidence, observation := nativeLifecycleSetup(t)
			evidence = writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
			stable, err := repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{})
			require.NoError(t, err)
			_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET completed_at=clock_timestamp(),outcome_class='success' WHERE event_id=$1`, stable.Events[0].ID)
			require.NoError(t, err)
			switch kind {
			case "correction":
				evidence.Incident.Actor = &football.Actor{ID: "changed-player", Name: "Changed scorer"}
				observation.Inventory.Incidents[0].Actor = evidence.Incident.Actor
			case "omission":
				evidence.State = football.EvidenceUncertain
				observation.Inventory.Incidents = []football.Incident{}
			case "reclassification":
				evidence.State = football.EvidenceUncertain
				observation.Inventory.Incidents[0].Kind = football.KindOther
				observation.Inventory.Incidents[0].GoalType = football.GoalUnspecified
			case "provisional":
				evidence.State = football.EvidenceUncertain
				evidence.Incident.State = football.IncidentProvisional
				observation.Inventory.Incidents[0].State = football.IncidentProvisional
			}
			// The current server/sample allow writes, but this interrupted
			// episode earned no destructive minute. A timer alone says nothing.
			writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, false)
			writeNativeLifecycleObservation(t, ctx, pool, fence, observation, 2*time.Hour, true)
			result, err := repo.ReconcileSourceFixture(ctx, fence.Authority, lifecycleOptions())
			require.NoError(t, err)
			require.False(t, result.Pending)
			require.False(t, result.Completed)
			require.Nil(t, result.NextDeadline)
			require.Equal(t, fixture.StateActive, result.Fixture.State)
		})
	}
}

// TestNativeFixtureLifecycleRemovalCompletionRollback composes candidate
// closure, removal and fixture retirement in one recoverable transaction.
func TestNativeFixtureLifecycleRemovalCompletionRollback(t *testing.T) {
	ctx, pool, repo, fence, occurrence, evidence, observation := nativeLifecycleSetup(t)
	evidence = writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	stable, err := repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{})
	require.NoError(t, err)
	eventID := stable.Events[0].ID
	_, err = pool.Exec(ctx, `INSERT INTO event_search_candidates(event_id,fixture_id,search_attempt,query,tweet_url,video_page_url) VALUES($1,$2,1,'query','tweet','page')`, eventID, fence.Authority.FixtureID)
	require.NoError(t, err)
	evidence.State = football.EvidenceWithdrawn
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, time.Second, true)
	observation.Inventory.Incidents[0].State = football.IncidentWithdrawn
	observation.Match.Score.Home = lifecycleInt(0)
	writeNativeLifecycleObservation(t, ctx, pool, fence, observation, 2*time.Hour, true)
	pending, err := repo.ReconcileSourceFixture(ctx, fence.Authority, lifecycleOptions())
	require.NoError(t, err)
	require.False(t, pending.Completed)
	require.True(t, pending.Pending)
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	_, err = pool.Exec(ctx, `CREATE FUNCTION reject_native_completion_audit() RETURNS trigger AS $$ BEGIN IF NEW.event_type='fixture.completed' THEN RAISE EXCEPTION 'forced completion failure'; END IF; RETURN NEW; END $$ LANGUAGE plpgsql;
		CREATE TRIGGER reject_native_completion_audit BEFORE INSERT ON event_log FOR EACH ROW EXECUTE FUNCTION reject_native_completion_audit()`)
	require.NoError(t, err)
	_, err = repo.ReconcileSourceFixture(ctx, fence.Authority, lifecycleOptions())
	require.Error(t, err)
	stored, err := pg.NewEventRepo(pool).Get(ctx, eventID)
	require.NoError(t, err)
	require.False(t, stored.Removed)
	var candidate string
	require.NoError(t, pool.QueryRow(ctx, `SELECT outcome_class FROM event_search_candidates WHERE event_id=$1`, eventID).Scan(&candidate))
	require.Equal(t, "pending", candidate)
	_, err = pool.Exec(ctx, `DROP TRIGGER reject_native_completion_audit ON event_log`)
	require.NoError(t, err)
	complete, err := repo.ReconcileSourceFixture(ctx, fence.Authority, lifecycleOptions())
	require.NoError(t, err)
	require.True(t, complete.Completed)
	require.Equal(t, []uuid.UUID{eventID}, complete.CleanupEventIDs)
	require.Empty(t, complete.Events)
}

// TestNativeFixtureLifecycleUnavailableProjectionStillConfirmsIncidents treats
// unresolved final stage as presentation uncertainty, not loss of goal data.
func TestNativeFixtureLifecycleUnavailableProjectionStillConfirmsIncidents(t *testing.T) {
	ctx, pool, repo, fence, occurrence, evidence, observation := nativeLifecycleSetup(t)
	before, err := pg.NewFixtureRepo(pool).Get(ctx, fence.Authority.FixtureID)
	require.NoError(t, err)
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	observation.Match.FinalStage = football.FinalStageUnknown
	writeNativeLifecycleObservation(t, ctx, pool, fence, observation, 2*time.Hour, true)
	result, err := repo.ReconcileSourceFixture(ctx, fence.Authority, lifecycleOptions())
	require.NoError(t, err)
	require.False(t, result.ProjectionKnown)
	require.False(t, result.Completed)
	require.Equal(t, before.APIStatus.Short, result.Fixture.APIStatus.Short)
	require.Len(t, result.EventsToDiscover, 1)
	require.True(t, result.Events[0].DownstreamTriggered)
}

// TestNativeFixtureLifecyclePreservesRecencyAndPermission checks that a newer
// raw episode gates grace without rebumping a protected terminal fixture.
func TestNativeFixtureLifecyclePreservesRecencyAndPermission(t *testing.T) {
	ctx, pool, repo, fence, occurrence, evidence, observation := nativeLifecycleSetup(t)
	evidence.State = football.EvidenceUncertain
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, time.Second, true)
	observation.Inventory.Incidents = []football.Incident{}
	var old time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT clock_timestamp()-interval '3 hours'`).Scan(&old))
	_, err := pool.Exec(ctx, `UPDATE fixtures SET api_status_short='ft',api_status_long='Full Time',terminal_observed_at=$2 WHERE id=$1`, fence.Authority.FixtureID, old)
	require.NoError(t, err)
	since := writeNativeLifecycleObservation(t, ctx, pool, fence, observation, 30*time.Minute, true)
	held, err := repo.ReconcileSourceFixture(ctx, fence.Authority, lifecycleOptions())
	require.NoError(t, err)
	require.False(t, held.Completed)
	require.True(t, old.Equal(*held.Fixture.TerminalObservedAt))
	require.True(t, since.Add(time.Hour).Equal(*held.NextDeadline))
	writeNativeLifecycleObservation(t, ctx, pool, fence, observation, 2*time.Hour, true)
	options := lifecycleOptions()
	options.DestructiveAllowed = false
	held, err = repo.ReconcileSourceFixture(ctx, fence.Authority, options)
	require.NoError(t, err)
	require.False(t, held.Completed)
	require.Nil(t, held.NextDeadline)
	writeNativeLifecycleObservation(t, ctx, pool, fence, observation, 2*time.Hour, false)
	held, err = repo.ReconcileSourceFixture(ctx, fence.Authority, lifecycleOptions())
	require.NoError(t, err)
	require.False(t, held.Completed)
	require.True(t, old.Equal(*held.Fixture.TerminalObservedAt))
}

// TestNativeFixtureLifecycleFinalFenceRollsBackProjection prevents lease expiry
// during event contention from committing fixture or confirmation fragments.
func TestNativeFixtureLifecycleFinalFenceRollsBackProjection(t *testing.T) {
	ctx, pool, repo, fence, occurrence, evidence, observation := nativeLifecycleSetup(t)
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, time.Second, true)
	detected, err := repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{})
	require.NoError(t, err)
	before, err := pg.NewFixtureRepo(pool).Get(ctx, fence.Authority.FixtureID)
	require.NoError(t, err)
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	writeNativeLifecycleObservation(t, ctx, pool, fence, observation, 2*time.Hour, true)
	blocker, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = blocker.Rollback(ctx) }()
	_, err = blocker.Exec(ctx, `SELECT id FROM events WHERE id=$1 FOR UPDATE`, detected.Events[0].ID)
	require.NoError(t, err)
	finished := make(chan error, 1)
	go func() {
		_, err := repo.ReconcileSourceFixture(ctx, fence.Authority, lifecycleOptions())
		finished <- err
	}()
	require.Eventually(t, func() bool {
		var waiting bool
		err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database()
			AND wait_event_type='Lock' AND query LIKE '%FROM events WHERE id=$1 FOR UPDATE%')`).Scan(&waiting)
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
	f, err := pg.NewFixtureRepo(pool).Get(ctx, fence.Authority.FixtureID)
	require.NoError(t, err)
	require.Equal(t, before.APIStatus.Short, f.APIStatus.Short)
	require.Nil(t, f.TerminalObservedAt)
	require.Nil(t, f.HomeScore)
	ev, err := pg.NewEventRepo(pool).Get(ctx, detected.Events[0].ID)
	require.NoError(t, err)
	require.False(t, ev.DownstreamTriggered)
}

// TestNativeFixtureLifecycleProvesOrientation refuses a source payload whose
// valid participant IDs belong to the opposite canonical sides.
func TestNativeFixtureLifecycleProvesOrientation(t *testing.T) {
	ctx, pool, repo, fence, occurrence, evidence, observation := nativeLifecycleSetup(t)
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	observation.Match.Home, observation.Match.Away = observation.Match.Away, observation.Match.Home
	writeNativeLifecycleObservation(t, ctx, pool, fence, observation, 2*time.Hour, true)
	_, err := repo.ReconcileSourceFixture(ctx, fence.Authority, lifecycleOptions())
	require.ErrorIs(t, err, football.ErrSourceConflict)
	var count int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM events WHERE fixture_id=$1`, fence.Authority.FixtureID).Scan(&count))
	require.Zero(t, count, "orientation is proved before any canonical event allocation")
}
