// Replay-source recovery reads authorize exact prepared rows without changing historical activity results.
package pg_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// TestEventReplayActivityReadsPinnedSource checks the actual recovery activity, not only its repository helper.
func TestEventReplayActivityReadsPinnedSource(t *testing.T) {
	ctx, pool, _, fixtures := setupEventRepo(t)
	const fixtureID int64 = 919106
	seedCompletedFixture(t, ctx, fixtures, fixtureID)
	eventID := seedReplayEvent(t, ctx, pool, fixtureID)
	workflowID, err := pg.StableEventReplayWorkflowID(eventID, "activity-source-20261123")
	require.NoError(t, err)
	_, err = pg.NewEventReplayStore(pool).PrepareEventReplay(ctx, pg.EventReplayRequest{
		EventID: eventID, WorkflowID: workflowID, Operation: "activity-source-20261123",
		Mode: pg.EventReplayFreshSearch, SearchSource: discoverycontract.ReplaySearchSourceTwitterAPI,
	})
	require.NoError(t, err)
	a := &discoveryactivity.Activities{Pool: pool}
	in := discoveryactivity.LoadEventRecoveryStateInput{EventID: eventID, WorkflowID: workflowID, WorkflowType: "discovery"}
	legacy, err := a.LoadEventRecoveryState(ctx, in)
	require.NoError(t, err)
	require.Empty(t, legacy.ReplaySearchSource)
	wire, err := json.Marshal(legacy)
	require.NoError(t, err)
	require.NotContains(t, string(wire), "replay_search_source", "old histories keep the old output shape")
	in.LoadReplaySearchSource = true
	current, err := a.LoadEventRecoveryState(ctx, in)
	require.NoError(t, err)
	require.Equal(t, discoverycontract.ReplaySearchSourceTwitterAPI, current.ReplaySearchSource)
	require.False(t, current.SuppressDiscovery)

	// Reading a different exact checklist cannot borrow this operation's grant.
	_, err = pool.Exec(ctx, `INSERT INTO event_downstream_workflows(event_id,workflow_type,workflow_id,metadata)
		VALUES ($1,'discovery','ordinary-source-marker','{}'::jsonb)`, eventID)
	require.NoError(t, err)
	ordinary := in
	ordinary.WorkflowID = "ordinary-source-marker"
	state, err := a.LoadEventRecoveryState(ctx, ordinary)
	require.NoError(t, err)
	require.Empty(t, state.ReplaySearchSource)
	for _, metadata := range []string{`{"replay_search_source":"twitterapi"}`, `{"replay_search_source":123}`, `{"replay_search_source":"unknown"}`} {
		_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=$2::jsonb WHERE event_id=$1 AND workflow_id='ordinary-source-marker'`, eventID, metadata)
		require.NoError(t, err)
		_, err = a.LoadEventRecoveryState(ctx, ordinary)
		require.Error(t, err, "a nonempty raw field is not authorization")
		ordinary.LoadReplaySearchSource = false
		old, err := a.LoadEventRecoveryState(ctx, ordinary)
		require.NoError(t, err)
		require.Empty(t, old.ReplaySearchSource)
		ordinary.LoadReplaySearchSource = true
	}
	_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET completed_at=NOW() WHERE event_id=$1 AND workflow_id=$2`, eventID, workflowID)
	require.NoError(t, err)
	_, err = a.LoadEventRecoveryState(ctx, in)
	require.ErrorContains(t, err, "completed replay")
}
