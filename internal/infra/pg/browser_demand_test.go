// Real PostgreSQL tests exercise browser handoff and release without using a browser or provider.
package pg_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// assertBrowserDemand distinguishes absent ownership from a failed ownership read.
func assertBrowserDemand(t *testing.T, ctx context.Context, repo *pg.EventRepo, owner discovery.BrowserOwner, want bool) {
	t.Helper()
	got, err := repo.BrowserDemand(ctx, owner)
	require.NoError(t, err)
	require.Equal(t, want, got)
}

// TestBrowserDemandNativeHandoff follows genuine native evidence from qualification through binding.
func TestBrowserDemandNativeHandoff(t *testing.T) {
	ctx, pool, sources, fence, _ := nativeEventSetup(t)
	occurrence, evidence := nativeEpisode(t, ctx, sources, fence)
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, time.Second, true)
	detected, err := sources.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{})
	require.NoError(t, err)
	owner := discovery.NaturalBrowserOwner(detected.EventsToWarm[0].ID)
	repo := pg.NewEventRepo(pool)
	assertBrowserDemand(t, ctx, repo, owner, true)
	_, err = pool.BrowserSearchEnded(ctx, owner)
	require.Error(t, err, "pre-confirmation warmth cannot authorize a search")
	evidence.State = football.EvidenceUncertain
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, time.Second, false)
	assertBrowserDemand(t, ctx, repo, owner, false)
	evidence.State = football.EvidencePresent
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, true)
	stable, err := sources.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{})
	require.NoError(t, err)
	require.Equal(t, owner.EventID, stable.EventsToDiscover[0].ID)
	assertBrowserDemand(t, ctx, repo, owner, true)
	_, err = pool.BrowserSearchEnded(ctx, owner)
	require.ErrorIs(t, err, pg.ErrTwitterRouteConflict, "unbound handoff cannot authorize a search")
	_, _, _, err = pool.ResolveTwitterRoute(ctx, owner.EventID, owner.WorkflowID, routeFor(discovery.TwitterDisabled, ""), nil, "")
	require.NoError(t, err)
	assertBrowserDemand(t, ctx, repo, owner, false)
	require.ErrorIs(t, pool.EndBrowserSearch(ctx, owner, 0, 0), pg.ErrTwitterRouteConflict)
}

// TestBrowserDemandOperatorIsolation never lends natural warmth to an operator replay or vice versa.
func TestBrowserDemandOperatorIsolation(t *testing.T) {
	ctx, pool, repo, fixtures := setupEventRepo(t)
	const fixtureID = 919021
	seedCompletedFixture(t, ctx, fixtures, fixtureID)
	id := seedReplayEvent(t, ctx, pool, fixtureID)
	first := discovery.NaturalBrowserOwner(id)
	replayID, err := pg.StableEventReplayWorkflowID(id, "browser-ownership")
	require.NoError(t, err)
	second := discovery.BrowserOwner{EventID: id, WorkflowID: replayID}
	_, err = pg.NewEventReplayStore(pool).PrepareEventReplay(ctx, pg.EventReplayRequest{
		EventID: id, WorkflowID: replayID, Operation: "browser-ownership", Mode: pg.EventReplayFreshSearch,
	})
	require.NoError(t, err)
	assertBrowserDemand(t, ctx, repo, second, false)
	_, _, _, err = pool.ResolveTwitterRoute(ctx, id, replayID, routeFor(discovery.TwitterFirefox, ""), nil, "")
	require.NoError(t, err)
	assertBrowserDemand(t, ctx, repo, second, true)
	assertBrowserDemand(t, ctx, repo, first, false)
	require.Error(t, pool.EndBrowserSearch(ctx, first, 0, 0))
	assertBrowserDemand(t, ctx, repo, second, true)
	_, err = pool.Exec(ctx, `UPDATE events SET removed=true,removed_reason='var',removed_at=clock_timestamp() WHERE id=$1`, id)
	require.NoError(t, err)
	assertBrowserDemand(t, ctx, repo, second, false)
	_, err = pool.BrowserSearchEnded(ctx, second)
	require.Error(t, err)
	require.Error(t, pool.EndBrowserSearch(ctx, second, 0, 0))
}

// setupPendingBrowser uses the legacy debounce path but a new natural operation.
func setupPendingBrowser(t *testing.T) (context.Context, *pg.Pool, *pg.EventRepo, discovery.BrowserOwner) {
	t.Helper()
	ctx, pool, repo, fixtures := setupEventRepo(t)
	const fixtureID = 919022
	seedFixture(t, ctx, fixtures, fixtureID)
	ev := makeGoalEvent(fixtureID, 1)
	insertAndTrigger(t, ctx, repo, ev)
	owner := discovery.NaturalBrowserOwner(ev.ID)
	assertBrowserDemand(t, ctx, repo, owner, true)
	assertBrowserDemand(t, ctx, repo, discovery.BrowserOwner{EventID: ev.ID, WorkflowID: "not-natural"}, false)
	require.NoError(t, repo.RegisterDownstreamWorkflow(ctx, ev.ID, "discovery", owner.WorkflowID, event.DiscoveryPurposeNaturalLive))
	_, _, _, err := pool.ResolveTwitterRoute(ctx, ev.ID, owner.WorkflowID, routeFor(discovery.TwitterFirefox, ""), nil, "")
	require.NoError(t, err)
	return ctx, pool, repo, owner
}

// TestBrowserEndIsMonotonic keeps work pending for OCR and cannot be reopened by progress or config.
func TestBrowserEndIsMonotonic(t *testing.T) {
	ctx, pool, repo, owner := setupPendingBrowser(t)
	_, err := pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=metadata||
		'{"sources":{"espn":{"polls_completed":3}},"unrelated":42}'::jsonb WHERE event_id=$1`, owner.EventID)
	require.NoError(t, err)
	acts := &discoveryactivity.Activities{Pool: pool}
	proposed := routeFor(discovery.TwitterDisabled, "")
	input := discoveryactivity.LoadEventRecoveryStateInput{
		EventID: owner.EventID, WorkflowType: "discovery", WorkflowID: owner.WorkflowID,
		SearchLookbackMinutes: 3, TwitterRoute: &proposed,
		LoadTwitterAPIState: true, LoadTwitterLiveState: true, LoadReplaySearchSource: true,
	}
	before, err := acts.LoadEventRecoveryState(ctx, input)
	require.NoError(t, err)
	require.NotNil(t, before.BrowserSearchEnded)
	require.False(t, *before.BrowserSearchEnded)
	require.NotNil(t, before.Window)
	_, err = acts.StoreCandidate(ctx, discovery.CandidateEvidence{
		EventID: owner.EventID, FixtureID: 919022, SearchAttempt: 1, Query: "offline recovery",
		TweetURL: "https://x.com/a/status/1", VideoPageURL: "https://x.com/i/status/1",
	})
	require.NoError(t, err)
	step := discoveryactivity.RecordDiscoveryProgressInput{
		EventID: owner.EventID, WorkflowType: "discovery", WorkflowID: owner.WorkflowID, Attempt: 15, UnavailableAttempts: 2,
	}
	require.NoError(t, acts.RecordDiscoveryProgress(ctx, step))
	require.ErrorIs(t, pool.EndBrowserSearch(ctx, owner, 14, 2), pg.ErrTwitterRouteConflict)
	require.ErrorIs(t, pool.EndBrowserSearch(ctx, owner, 15, 1), pg.ErrTwitterRouteConflict)
	ended, err := pool.BrowserSearchEnded(ctx, owner)
	require.NoError(t, err)
	require.False(t, ended)
	assertBrowserDemand(t, ctx, repo, owner, true)
	for range 2 {
		require.NoError(t, pool.EndBrowserSearch(ctx, owner, 15, 2), "a lost commit reply is safe to retry")
	}
	step.Attempt++
	require.Error(t, acts.RecordDiscoveryProgress(ctx, step))
	route, _, _, err := pool.ResolveTwitterRoute(ctx, owner.EventID, owner.WorkflowID, routeFor(discovery.TwitterAPI, discovery.TwitterProviderIO), nil, "")
	require.NoError(t, err)
	require.Equal(t, discovery.TwitterFirefox, route.Mode)
	ended, err = pool.BrowserSearchEnded(ctx, owner)
	require.NoError(t, err)
	require.True(t, ended)
	assertBrowserDemand(t, ctx, repo, owner, false)
	after, err := acts.LoadEventRecoveryState(ctx, input)
	require.NoError(t, err)
	require.NotNil(t, after.BrowserSearchEnded)
	require.True(t, *after.BrowserSearchEnded)
	require.Nil(t, after.Window, "recovery must not restart a finished search")
	require.Equal(t, 3, after.ESPNPollsCompleted)
	require.Len(t, after.Candidates, 1)
	require.True(t, after.Candidates[0].Pending)
	root := routeMetadata(t, ctx, pool, owner.EventID, owner.WorkflowID)
	require.JSONEq(t, `{"espn":{"polls_completed":3}}`, string(root["sources"]))
	require.JSONEq(t, "42", string(root["unrelated"]))
	require.JSONEq(t, "15", string(root["attempts_completed"]))
	legacy, err := repo.ListLiveFleetEventIDs(ctx)
	require.NoError(t, err)
	require.Contains(t, legacy, owner.EventID, "unmarked containers retain their conservative pending checklist")
}

// TestBrowserEndRacesProgress requires one linearization point: either an old
// finalizer loses to fresh progress or a closed browser rejects the late write.
func TestBrowserEndRacesProgress(t *testing.T) {
	ctx, pool, repo, owner := setupPendingBrowser(t)
	acts := &discoveryactivity.Activities{Pool: pool}
	start := make(chan struct{})
	closed, advanced := make(chan error, 1), make(chan error, 1)
	go func() {
		<-start
		closed <- pool.EndBrowserSearch(ctx, owner, 0, 0)
	}()
	go func() {
		<-start
		advanced <- acts.RecordDiscoveryProgress(ctx, discoveryactivity.RecordDiscoveryProgressInput{
			EventID: owner.EventID, WorkflowType: "discovery", WorkflowID: owner.WorkflowID, Attempt: 1,
		})
	}()
	close(start)
	closeErr, advanceErr := <-closed, <-advanced
	require.NotEqual(t, closeErr == nil, advanceErr == nil)
	ended, err := pool.BrowserSearchEnded(ctx, owner)
	require.NoError(t, err)
	require.Equal(t, closeErr == nil, ended)
	assertBrowserDemand(t, ctx, repo, owner, !ended)
	if !ended {
		require.ErrorIs(t, closeErr, pg.ErrTwitterRouteConflict)
		require.NoError(t, pool.EndBrowserSearch(ctx, owner, 1, 0))
	}
}

// TestBrowserDemandConflictingPins rejects corrupt state on both the dispatch
// and reaping paths; an error is not permission to remove a container.
func TestBrowserDemandConflictingPins(t *testing.T) {
	ctx, pool, repo, owner := setupPendingBrowser(t)
	for name, patch := range map[string]string{
		"null end":        `{"browser_search_ended":null}`,
		"false end":       `{"browser_search_ended":false}`,
		"disabled end":    `{"browser_search_ended":true,"twitter_route":{"version":1,"mode":"disabled"}}`,
		"unbound end":     `{"browser_search_ended":true,"twitter_route":{"version":1}}`,
		"missing policy":  `{"twitter_live_policy":{}}`,
		"replay override": `{"replay_search_source":"twitterapi"}`,
		"suppressed":      `{"suppress_discovery":true}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=
				'{"twitter_route":{"version":1,"mode":"firefox"},"twitter_live_policy":null}'::jsonb||$2::jsonb
				WHERE event_id=$1`, owner.EventID, patch)
			require.NoError(t, err)
			_, err = repo.BrowserDemand(ctx, owner)
			require.Error(t, err)
			_, err = pool.BrowserSearchEnded(ctx, owner)
			require.Error(t, err)
			require.Error(t, pool.EndBrowserSearch(ctx, owner, 0, 0))
			_, _, _, err = pool.ResolveTwitterRoute(ctx, owner.EventID, owner.WorkflowID, routeFor(discovery.TwitterFirefox, ""), nil, "")
			require.Error(t, err)
		})
	}
}
