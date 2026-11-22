// Multi-source replay tests preserve retry-only scope without interpreting one provider's counters.
package pg_test

import (
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// TestMediaCandidateReplaySuppressionModes retains explicit per-source replay
// intent for new rows and derives the same intent for prepared historical rows.
func TestMediaCandidateReplaySuppressionModes(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	for i, mode := range []pg.EventReplayMode{pg.EventReplayRetryTransient, pg.EventReplayFreshSearch, pg.EventReplayRecover} {
		t.Run(string(mode), func(t *testing.T) {
			fixtureID := int64(9490 + i)
			seedCompletedFixture(t, ctx, fixtures, fixtureID)
			eventID := seedReplayEvent(t, ctx, pool, fixtureID)
			seedReplayFailure(t, ctx, pool, eventID, fixtureID,
				"https://x.com/u/status/1", "vision_error", "model_request", "transport")
			operation := "media-replay-" + string(mode)
			workflowID, err := pg.StableEventReplayWorkflowID(eventID, operation)
			require.NoError(t, err)
			request := pg.EventReplayRequest{EventID: eventID, WorkflowID: workflowID, Operation: operation, Mode: mode}
			store := pg.NewEventReplayStore(pool)
			_, err = store.PrepareEventReplay(ctx, request)
			require.NoError(t, err)
			var suppress bool
			require.NoError(t, pool.QueryRow(ctx, `
				SELECT (metadata->>'suppress_discovery')::boolean
				FROM event_downstream_workflows WHERE event_id=$1 AND workflow_id=$2
			`, eventID, workflowID).Scan(&suppress))
			require.Equal(t, !mode.Searches(), suppress)
			a := &discoveryactivity.Activities{Pool: pool}
			input := discoveryactivity.LoadEventRecoveryStateInput{EventID: eventID, WorkflowType: "discovery", WorkflowID: workflowID}
			state, err := a.LoadEventRecoveryState(ctx, input)
			require.NoError(t, err)
			require.Equal(t, !mode.Searches(), state.SuppressDiscovery)

			_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows
				SET metadata=metadata-'suppress_discovery' WHERE event_id=$1 AND workflow_id=$2`, eventID, workflowID)
			require.NoError(t, err)
			retry, err := store.PrepareEventReplay(ctx, request)
			require.NoError(t, err, "an old prepared identity remains retry-compatible")
			require.True(t, retry.AlreadyPrepared)
			state, err = a.LoadEventRecoveryState(ctx, input)
			require.NoError(t, err)
			require.Equal(t, !mode.Searches(), state.SuppressDiscovery, "legacy mode/selector carries the same scope")
			if mode.Searches() {
				_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows
					SET metadata=jsonb_set(metadata,'{attempts_completed}','20'::jsonb)
					WHERE event_id=$1 AND workflow_id=$2`, eventID, workflowID)
				require.NoError(t, err)
				state, err = a.LoadEventRecoveryState(ctx, input)
				require.NoError(t, err)
				require.False(t, state.SuppressDiscovery, "exhausted Twitter alone cannot suppress other sources")
			}
		})
	}
}

// TestMediaCandidateReplayAllowlistSuppressesDiscovery keeps old repair runs
// restricted to their selected candidates, including before the explicit flag.
func TestMediaCandidateReplayAllowlistSuppressesDiscovery(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	const fixtureID int64 = 9494
	seedCompletedFixture(t, ctx, fixtures, fixtureID)
	eventID := seedReplayEvent(t, ctx, pool, fixtureID)
	candidateID := seedReplayFailure(t, ctx, pool, eventID, fixtureID,
		"https://x.com/u/status/1", "vision_error", "model_request", "transport")
	_, err := pool.Exec(ctx, `UPDATE event_search_candidates SET outcome_class='rejected', reject_reason=$2 WHERE id=$1`,
		candidateID, pg.ClockMismatchRejectReason)
	require.NoError(t, err)
	workflowID := "event-replay-media-allowlist-" + eventID.String()
	request := pg.PrepareCandidateReplayInput{
		EventID: eventID, WorkflowID: workflowID, ReplayKind: pg.ClockBoundaryReplayKind,
		RejectReason: pg.ClockMismatchRejectReason, MaxAttempts: 15, CandidateIDs: []uuid.UUID{candidateID},
	}
	store := pg.NewCandidateReplayStore(pool)
	_, err = store.PrepareCandidateReplay(ctx, request)
	require.NoError(t, err)
	var suppress bool
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT (metadata->>'suppress_discovery')::boolean
		FROM event_downstream_workflows WHERE event_id=$1 AND workflow_id=$2
	`, eventID, workflowID).Scan(&suppress))
	require.True(t, suppress, "new candidate-only replays store explicit source-independent scope")
	a := &discoveryactivity.Activities{Pool: pool}
	input := discoveryactivity.LoadEventRecoveryStateInput{EventID: eventID, WorkflowType: "discovery", WorkflowID: workflowID}
	state, err := a.LoadEventRecoveryState(ctx, input)
	require.NoError(t, err)
	require.True(t, state.SuppressDiscovery)
	_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows
		SET metadata=metadata-'suppress_discovery' WHERE event_id=$1 AND workflow_id=$2`, eventID, workflowID)
	require.NoError(t, err)
	retry, err := store.PrepareCandidateReplay(ctx, request)
	require.NoError(t, err)
	require.True(t, retry.AlreadyPrepared)
	state, err = a.LoadEventRecoveryState(ctx, input)
	require.NoError(t, err)
	require.True(t, state.SuppressDiscovery, "historical candidate-only selector still suppresses every source")
}

// TestMediaCandidateReplayRecoveryDoesNotInferFromCounters scopes legacy
// derivation to known replay metadata, not coincidental counter or key values.
func TestMediaCandidateReplayRecoveryDoesNotInferFromCounters(t *testing.T) {
	ctx, pool, eventID, _ := mediaCandidateFixture(t)
	cases := []struct {
		metadata string
		want     bool
	}{
		{`{"attempts_completed":20}`, false},
		{`{"attempts_completed":20,"suppress_discovery":true}`, true},
		{`{"replay_kind":"other","replay_mode":"retry-transient","replay_selector":"transient-failure-v1"}`, false},
		{`{"replay_kind":"operator-event-recovery-v1","replay_mode":"retry-transient","replay_selector":"other"}`, false},
		{`{"replay_kind":"ff-057-clock-boundary","replay_selector":{"outcome_class":"rejected","reject_reason":"clock mismatch"}}`, true},
		{`{"replay_selector":{"outcome_class":"rejected","reject_reason":"clock mismatch"}}`, false},
		{`{"replay_kind":"ff-057-clock-boundary","replay_selector":{"outcome_class":"rejected"}}`, false},
		{`{"suppress_discovery":false,"replay_kind":"operator-event-recovery-v1","replay_mode":"retry-transient","replay_selector":"transient-failure-v1"}`, false},
	}
	for i, tc := range cases {
		workflowID := fmt.Sprintf("legacy-source-scope-%d", i)
		_, err := pool.Exec(ctx, `INSERT INTO event_downstream_workflows (event_id,workflow_type,workflow_id,metadata)
			VALUES ($1,'discovery',$2,$3::jsonb)`, eventID, workflowID, tc.metadata)
		require.NoError(t, err)
		state, err := (&discoveryactivity.Activities{Pool: pool}).LoadEventRecoveryState(ctx, discoveryactivity.LoadEventRecoveryStateInput{
			EventID: eventID, WorkflowType: "discovery", WorkflowID: workflowID,
		})
		require.NoError(t, err)
		require.Equal(t, tc.want, state.SuppressDiscovery, "metadata=%s", tc.metadata)
	}
}
