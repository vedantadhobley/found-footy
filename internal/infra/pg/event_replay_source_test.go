// Real-Postgres replay-source checks preserve prepared identity while allowing runtime progress to advance.
package pg_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// replaySourceRequest builds a canonical operation using the existing event
// fixture rather than introducing another operator or storage test harness.
func replaySourceRequest(t *testing.T, eventID uuid.UUID, operation string, mode pg.EventReplayMode, source discoverycontract.ReplaySearchSource) pg.EventReplayRequest {
	t.Helper()
	workflowID, err := pg.StableEventReplayWorkflowID(eventID, operation)
	require.NoError(t, err)
	return pg.EventReplayRequest{EventID: eventID, WorkflowID: workflowID, Operation: operation, Mode: mode, SearchSource: source}
}

// replayMetadataSnapshot returns PostgreSQL's canonical representation so any
// reset of counters, receipt evidence or unrelated source metadata is visible.
func replayMetadataSnapshot(t *testing.T, ctx context.Context, pool *pg.Pool, in pg.EventReplayRequest) string {
	t.Helper()
	var raw string
	require.NoError(t, pool.QueryRow(ctx, `SELECT metadata::text FROM event_downstream_workflows
		WHERE event_id=$1 AND workflow_type='discovery' AND workflow_id=$2`, in.EventID, in.WorkflowID).Scan(&raw))
	return raw
}

// TestEventReplaySourcePreservesPartialAndCompletedProgress closes FF-111:
// attempts_completed is mutable, but operation/source identity never changes.
func TestEventReplaySourcePreservesPartialAndCompletedProgress(t *testing.T) {
	ctx, pool, _, fixtures := setupEventRepo(t)
	const fixtureID int64 = 919101
	seedCompletedFixture(t, ctx, fixtures, fixtureID)
	eventID := seedReplayEvent(t, ctx, pool, fixtureID)
	candidateID := seedReplayFailure(t, ctx, pool, eventID, fixtureID,
		"https://x.com/a/status/1790000000000000001", "vision_error", "model_request", "transport")
	in := replaySourceRequest(t, eventID, "scoped-api-20261123", pg.EventReplayRecover, discoverycontract.ReplaySearchSourceTwitterAPI)
	store := pg.NewEventReplayStore(pool)
	plan, err := store.PlanEventReplay(ctx, in)
	require.NoError(t, err)
	require.Equal(t, in.SearchSource, plan.Input.ReplaySearchSource)
	prepared, err := store.PrepareEventReplay(ctx, in)
	require.NoError(t, err)
	require.Equal(t, 1, prepared.SelectedCandidates)
	require.Equal(t, in.SearchSource, prepared.Input.ReplaySearchSource)
	_, err = pool.Exec(ctx, `UPDATE event_search_candidates SET outcome_class='rejected',reject_reason='test terminal',outcome_at=NOW() WHERE id=$1`, candidateID)
	require.NoError(t, err)
	initial := discoverycontract.TwitterAPISearchState{
		Version: 1, AccountID: strings.Repeat("a", 64), Query: "Player Team filter:videos", QueryType: "Latest",
		EarliestTweetAt: prepared.Input.FirstSeenAt.Add(-3 * time.Minute),
		Policy: discoverycontract.TwitterAPISearchPolicy{MaxAttempts: 15, MaxUnavailableAttempts: 15,
			MaxPages: 3, MaxPageAttempts: 3, AttemptSpacing: time.Minute, RequestInterval: 6 * time.Second,
			RequestTimeout: 35 * time.Second, MaxDuration: time.Hour},
	}
	state, err := pool.StartTwitterAPISearch(ctx, eventID, in.WorkflowID, "run-one", initial)
	require.NoError(t, err)
	partial := state
	partial.Revision++
	partial.CompletedAttempts, partial.UnavailableAttempts, partial.RequestsMade = 4, 2, 9
	partial.PagesCompleted, partial.PageAttempts = 1, 1
	partial.Cursor, partial.SeenCursors = "retained-cursor", []string{""}
	partial.Receipt = twitterAPIStateReceipt(eventID, partial)
	partial.Receipt.Candidates[0].FixtureID = fixtureID
	partial, err = pool.SaveTwitterAPISearch(ctx, eventID, in.WorkflowID, "run-one", state.Revision, partial)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows
		SET metadata=jsonb_set(metadata,'{sources,espn}','{"polls_completed":7}'::jsonb)
		WHERE event_id=$1 AND workflow_id=$2`, eventID, in.WorkflowID)
	require.NoError(t, err)
	assertRetry := func(completed bool) {
		t.Helper()
		before := replayMetadataSnapshot(t, ctx, pool, in)
		planned, err := store.PlanEventReplay(ctx, in)
		require.NoError(t, err)
		require.True(t, planned.AlreadyPrepared)
		require.Equal(t, completed, planned.Completed)
		require.Equal(t, 1, planned.SelectedCandidates)
		require.Empty(t, planned.RetryCandidates)
		retried, err := store.PrepareEventReplay(ctx, in)
		require.NoError(t, err)
		require.Equal(t, in.SearchSource, retried.Input.ReplaySearchSource)
		require.Equal(t, planned.SelectedCandidates, retried.SelectedCandidates)
		require.Equal(t, before, replayMetadataSnapshot(t, ctx, pool, in))
		assertCandidateOutcome(t, ctx, pool, candidateID, "rejected")
	}
	assertRetry(false)
	authorized, err := pool.LoadEventReplaySearchSource(ctx, eventID, in.WorkflowID)
	require.NoError(t, err)
	require.Equal(t, in.SearchSource, authorized)
	before := replayMetadataSnapshot(t, ctx, pool, in)
	changed := in
	changed.SearchSource = discoverycontract.ReplaySearchSourceConfigured
	_, err = store.PrepareEventReplay(ctx, changed)
	require.Error(t, err)
	changed = in
	changed.Mode = pg.EventReplayFreshSearch
	_, err = store.PlanEventReplay(ctx, changed)
	require.Error(t, err)
	require.Equal(t, before, replayMetadataSnapshot(t, ctx, pool, in))
	finished := partial
	finished.Revision++
	finished.CompletedAttempts, finished.PagesCompleted, finished.PageAttempts = 15, 0, 0
	finished.RequestsMade = 21
	finished.Cursor, finished.SeenCursors, finished.Receipt, finished.Stopped = "", nil, nil, true
	_, err = pool.SaveTwitterAPISearch(ctx, eventID, in.WorkflowID, "run-one", partial.Revision, finished)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET completed_at=NOW(),outcome_class='no_candidates'
		WHERE event_id=$1 AND workflow_type='discovery' AND workflow_id=$2`, eventID, in.WorkflowID)
	require.NoError(t, err)
	assertRetry(true)
	_, err = pool.LoadEventReplaySearchSource(ctx, eventID, in.WorkflowID)
	require.Error(t, err)
}

// TestEventReplaySourceLegacyAndRetryOnlyCompatibility preserves source-less
// historical operations and retry-only candidate ownership after progress.
func TestEventReplaySourceLegacyAndRetryOnlyCompatibility(t *testing.T) {
	ctx, pool, _, fixtures := setupEventRepo(t)
	for index, mode := range []pg.EventReplayMode{pg.EventReplayFreshSearch, pg.EventReplayRetryTransient} {
		fixtureID := int64(919102 + index)
		seedCompletedFixture(t, ctx, fixtures, fixtureID)
		eventID := seedReplayEvent(t, ctx, pool, fixtureID)
		candidateID := seedReplayFailure(t, ctx, pool, eventID, fixtureID,
			"https://x.com/a/status/1790000000000000001", "download_error", "cdn_download", "transport")
		in := replaySourceRequest(t, eventID, "legacy-source-20261123", mode, discoverycontract.ReplaySearchSourceConfigured)
		store := pg.NewEventReplayStore(pool)
		prepared, err := store.PrepareEventReplay(ctx, in)
		require.NoError(t, err)
		require.Empty(t, prepared.Input.ReplaySearchSource)
		var present bool
		require.NoError(t, pool.QueryRow(ctx, `SELECT metadata ? 'replay_search_source' FROM event_downstream_workflows
			WHERE event_id=$1 AND workflow_id=$2`, eventID, in.WorkflowID).Scan(&present))
		require.False(t, present, "default preparation must preserve legacy omission")
		_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows
			SET metadata=metadata || '{"attempts_completed":27,"unavailable_attempts":3,"unrelated":{"keep":true}}'::jsonb
			WHERE event_id=$1 AND workflow_id=$2`, eventID, in.WorkflowID)
		require.NoError(t, err)
		if mode.RetriesTransient() {
			_, err = pool.Exec(ctx, `UPDATE event_search_candidates SET outcome_class='failed',reject_reason='download_error',outcome_at=NOW() WHERE id=$1`, candidateID)
			require.NoError(t, err)
		}
		before := replayMetadataSnapshot(t, ctx, pool, in)
		retried, err := store.PrepareEventReplay(ctx, in)
		require.NoError(t, err)
		require.Equal(t, prepared.SelectedCandidates, retried.SelectedCandidates)
		require.Empty(t, retried.Input.ReplaySearchSource)
		require.Equal(t, before, replayMetadataSnapshot(t, ctx, pool, in))
		assertCandidateOutcome(t, ctx, pool, candidateID, "failed")
		_, err = pool.LoadEventReplaySearchSource(ctx, eventID, in.WorkflowID)
		require.Error(t, err)
		changed := in
		changed.SearchSource = discoverycontract.ReplaySearchSourceTwitterAPI
		_, err = store.PrepareEventReplay(ctx, changed)
		require.Error(t, err, "a retry cannot convert legacy/default source to an explicit API source")
		require.Equal(t, before, replayMetadataSnapshot(t, ctx, pool, in))
	}
}

// TestEventReplaySourceRejectsCorruptAndForgedAuthorization checks the same
// metadata rules used by preparation before granting a scoped source override.
func TestEventReplaySourceRejectsCorruptAndForgedAuthorization(t *testing.T) {
	ctx, pool, _, fixtures := setupEventRepo(t)
	const fixtureID int64 = 919104
	seedCompletedFixture(t, ctx, fixtures, fixtureID)
	eventID := seedReplayEvent(t, ctx, pool, fixtureID)
	in := replaySourceRequest(t, eventID, "source-authorization-20261123", pg.EventReplayFreshSearch, discoverycontract.ReplaySearchSourceTwitterAPI)
	store := pg.NewEventReplayStore(pool)
	_, err := store.PrepareEventReplay(ctx, in)
	require.NoError(t, err)
	valid := replayMetadataSnapshot(t, ctx, pool, in)
	for name, change := range map[string]func(map[string]any){
		"missing_attempts":    func(m map[string]any) { delete(m, "attempts_completed") },
		"null_attempts":       func(m map[string]any) { m["attempts_completed"] = nil },
		"negative_attempts":   func(m map[string]any) { m["attempts_completed"] = -1 },
		"string_attempts":     func(m map[string]any) { m["attempts_completed"] = "four" },
		"fractional_attempts": func(m map[string]any) { m["attempts_completed"] = 1.5 },
		"negative_selected":   func(m map[string]any) { m["selected_candidates"] = -1 },
		"missing_selected":    func(m map[string]any) { delete(m, "selected_candidates") },
		"wrong_kind":          func(m map[string]any) { m["replay_kind"] = "unprepared" },
		"wrong_operation":     func(m map[string]any) { m["replay_operation"] = "another-operation" },
		"wrong_selector":      func(m map[string]any) { m["replay_selector"] = "other" },
		"retry_only_override": func(m map[string]any) { m["replay_mode"] = pg.EventReplayRetryTransient },
		"unknown_source":      func(m map[string]any) { m["replay_search_source"] = "unreviewed" },
		"null_source":         func(m map[string]any) { m["replay_search_source"] = nil },
		"numeric_source":      func(m map[string]any) { m["replay_search_source"] = 1 },
		"suppressed_search":   func(m map[string]any) { m["suppress_discovery"] = true },
	} {
		t.Run(name, func(t *testing.T) {
			var metadata map[string]any
			require.NoError(t, json.Unmarshal([]byte(valid), &metadata))
			change(metadata)
			raw, err := json.Marshal(metadata)
			require.NoError(t, err)
			_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=$3::jsonb WHERE event_id=$1 AND workflow_id=$2`, eventID, in.WorkflowID, raw)
			require.NoError(t, err)
			before := replayMetadataSnapshot(t, ctx, pool, in)
			_, err = store.PrepareEventReplay(ctx, in)
			require.Error(t, err)
			_, err = pool.LoadEventReplaySearchSource(ctx, eventID, in.WorkflowID)
			require.Error(t, err)
			require.Equal(t, before, replayMetadataSnapshot(t, ctx, pool, in))
		})
	}
	_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=$3::jsonb WHERE event_id=$1 AND workflow_id=$2`, eventID, in.WorkflowID, valid)
	require.NoError(t, err)
	for _, workflowID := range []string{"event-" + eventID.String(), "unprepared"} {
		_, err := pool.LoadEventReplaySearchSource(ctx, eventID, workflowID)
		require.Error(t, err)
	}
	_, err = pool.LoadEventReplaySearchSource(ctx, uuid.New(), in.WorkflowID)
	require.Error(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO event_downstream_workflows(event_id,workflow_type,workflow_id,metadata)
		VALUES ($1,'discovery','forged-ordinary',$2::jsonb)`, eventID, valid)
	require.NoError(t, err)
	_, err = pool.LoadEventReplaySearchSource(ctx, eventID, "forged-ordinary")
	require.Error(t, err, "copied metadata cannot authorize a noncanonical workflow identity")
}
