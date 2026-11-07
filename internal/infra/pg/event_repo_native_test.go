// Native read regressions exercise nullable identity/clock fields through existing event and recovery projections.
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

// seedNativeReadEvent creates only a SQL contract fixture, not a native reconciliation policy.
func seedNativeReadEvent(t *testing.T, ctx context.Context, pool *pg.Pool, fixtureID int64) (uuid.UUID, uuid.UUID) {
	t.Helper()
	id, occurrence := uuid.New(), uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO fixture_source_refs(fixture_id,source,external_id)
		VALUES($1,'espn','native-read-match')`, fixtureID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO source_occurrences(id,fixture_id,source,external_match_id,play_id,last_generation)
		VALUES($1,$2,'espn','native-read-match','native-read-play',1)`, occurrence, fixtureID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO events(id,fixture_id,natural_key,source_occurrence_id,source_generation,
		event_type,detail,team_id,team_name,player_name,minute,event_period,debounce_count)
		VALUES($1,$2,NULL,$3,1,'goal','normal goal',40,'Liverpool','Named scorer',NULL,'second_half',0)`, id, fixtureID, occurrence)
	require.NoError(t, err)
	return id, occurrence
}

// TestEventRepoNativeReadsPreserveUnknownClockAndSourceIdentity covers every shared event scanner path.
func TestEventRepoNativeReadsPreserveUnknownClockAndSourceIdentity(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	const fixtureID = int64(97301)
	require.NoError(t, fixtures.Insert(ctx, makeStaging(fixtureID, time.Now().UTC())))
	id, occurrence := seedNativeReadEvent(t, ctx, pool, fixtureID)
	repo := pg.NewEventRepo(pool)
	got, err := repo.Get(ctx, id)
	require.NoError(t, err)
	check := func(e *event.Event) {
		require.Equal(t, id, e.ID)
		require.Empty(t, e.NaturalKey)
		require.Equal(t, &event.SourceBinding{OccurrenceID: occurrence, Generation: 1}, e.Native)
		require.Nil(t, e.Minute)
		require.Equal(t, football.PeriodSecondHalf, e.Period)
		require.Nil(t, e.Player.ID)
		require.True(t, e.Player.Searchable())
		require.False(t, e.Player.Known())
	}
	check(got)
	for _, load := range []func() ([]*event.Event, error){
		func() ([]*event.Event, error) { return repo.GetByIDs(ctx, []uuid.UUID{id}) },
		func() ([]*event.Event, error) { return repo.ListByFixture(ctx, fixtureID) },
		func() ([]*event.Event, error) { return repo.ListByFixtures(ctx, []int64{fixtureID}) },
		func() ([]*event.Event, error) { return repo.ListAllByFixture(ctx, fixtureID) },
		func() ([]*event.Event, error) { return repo.ListPending(ctx, fixtureID) },
	} {
		rows, err := load()
		require.NoError(t, err)
		require.Len(t, rows, 1)
		check(rows[0])
	}
	require.ErrorIs(t, repo.DeleteUnknownEvent(ctx, id), event.ErrNotFound, "legacy placeholder cleanup must not hard-delete a native generation")
	got.DownloadComplete = true
	require.NoError(t, repo.Upsert(ctx, got), "provider-agnostic downstream completion remains supported")
	got, err = repo.Get(ctx, id)
	require.NoError(t, err)
	require.True(t, got.DownloadComplete)
	check(got)
	_, err = pool.Exec(ctx, `UPDATE events SET minute=60,player_id=99 WHERE id=$1`, id)
	require.NoError(t, err)
	identified, err := repo.Get(ctx, id)
	require.NoError(t, err)
	require.Equal(t, got.Native, identified.Native)
	require.Equal(t, id, identified.ID)
	require.Equal(t, 60, *identified.Minute)
}

// TestNativeReplayConvertsMissingClockOnlyAtDiscoveryBoundary keeps canonical clock null while building compatible recovery input.
func TestNativeReplayConvertsMissingClockOnlyAtDiscoveryBoundary(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	const fixtureID = int64(97302)
	f := makeStaging(fixtureID, time.Now().UTC())
	require.NoError(t, f.Activate(time.Now().UTC()))
	require.NoError(t, fixtures.Insert(ctx, f))
	id, _ := seedNativeReadEvent(t, ctx, pool, fixtureID)
	_, err := pool.Exec(ctx, `UPDATE events SET downstream_triggered=true WHERE id=$1`, id)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO event_downstream_workflows(event_id,workflow_type,workflow_id,completed_at)
		VALUES($1,'discovery',$2,now())`, id, "event-"+id.String())
	require.NoError(t, err)
	operation := "native-read-test"
	workflowID, err := pg.StableEventReplayWorkflowID(id, operation)
	require.NoError(t, err)
	plan, err := pg.NewEventReplayStore(pool).PlanEventReplay(ctx, pg.EventReplayRequest{EventID: id, WorkflowID: workflowID, Operation: operation, Mode: pg.EventReplayFreshSearch})
	require.NoError(t, err)
	require.Zero(t, plan.Input.Minute)
	require.Equal(t, id, plan.Input.EventID)
	require.Equal(t, "Named scorer", plan.Input.PlayerName)
	rows, err := pg.NewCandidateReplayStore(pool).ListCandidateReplayEvents(ctx, fixtureID, pg.ClockMismatchRejectReason, "native-replay-")
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Zero(t, rows[0].Input.Minute)
	canonical, err := pg.NewEventRepo(pool).Get(ctx, id)
	require.NoError(t, err)
	require.Nil(t, canonical.Minute)
}

// TestLegacyInsertRejectsNativeWithoutTouchingStorage ensures no caller can accidentally seed legacy votes for a native row.
func TestLegacyInsertRejectsNativeWithoutTouchingStorage(t *testing.T) {
	e := &event.Event{Native: &event.SourceBinding{OccurrenceID: uuid.New(), Generation: 1}}
	require.Error(t, pg.NewEventRepo(nil).Insert(context.Background(), e, "legacy-workflow"))
	require.Error(t, pg.NewEventRepo(nil).UpdateMutableFields(context.Background(), uuid.New(), e))
}
