// Offline API sources and disposable PostgreSQL verify paid live-page ownership across retries and recovery.
package pg_test

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	"github.com/vedantadhobley/found-footy/internal/infra/twitterapi"
)

// newTwitterLiveActivityEvent reuses existing event fixtures and pins natural-live purpose before the first request.
func newTwitterLiveActivityEvent(t *testing.T, ctx context.Context, pool *pg.Pool, fixtureID int64) (*discoveryactivity.Activities, discoveryactivity.TwitterLiveSearchInput, *fakeTwitterAPIPageSource) {
	t.Helper()
	a, legacy, source := newTwitterAPIActivityEvent(t, ctx, pool, fixtureID)
	_, err := pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata='{"discovery_purpose":"natural_live"}'::jsonb
		WHERE event_id=$1 AND workflow_id=$2`, legacy.EventID, legacy.WorkflowID)
	require.NoError(t, err)
	policy := discoverycontract.DefaultTwitterLivePolicy(time.Millisecond, time.Second)
	pinned, err := pool.ResolveTwitterLivePolicy(ctx, legacy.EventID, legacy.WorkflowID, &policy)
	require.NoError(t, err)
	require.NotNil(t, pinned)
	in := discoveryactivity.TwitterLiveSearchInput{
		EventID: legacy.EventID, FixtureID: legacy.FixtureID, WorkflowID: legacy.WorkflowID, RunID: legacy.RunID,
		Query: legacy.Query, Window: legacy.Window, Policy: *pinned,
	}
	return a, in, source
}

// twitterLiveFetchInput preserves the latest owner/revision instead of treating an earlier input as another permit.
func twitterLiveFetchInput(in discoveryactivity.TwitterLiveSearchInput, revision int64) discoveryactivity.FetchTwitterLivePageInput {
	return discoveryactivity.FetchTwitterLivePageInput{EventID: in.EventID, FixtureID: in.FixtureID,
		WorkflowID: in.WorkflowID, RunID: in.RunID, ExpectedRevision: revision}
}

// twitterLiveAckInput makes the candidate intake's frozen-window identity explicit.
func twitterLiveAckInput(in discoveryactivity.TwitterLiveSearchInput, state discoverycontract.TwitterLiveSearchState) discoveryactivity.AckTwitterLivePageInput {
	return discoveryactivity.AckTwitterLivePageInput{EventID: in.EventID, FixtureID: in.FixtureID,
		WorkflowID: in.WorkflowID, RunID: in.RunID, ExpectedRevision: state.Revision, WindowOrdinal: state.Receipt.WindowOrdinal}
}

// readyTwitterLiveActivity moves only disposable test cooldowns, preserving frozen query geometry and budgets.
func readyTwitterLiveActivity(t *testing.T, ctx context.Context, pool *pg.Pool, in discoveryactivity.TwitterLiveSearchInput, state discoverycontract.TwitterLiveSearchState) discoverycontract.TwitterLiveSearchState {
	t.Helper()
	next := state.Clone()
	next.Revision++
	if window := next.ActiveWindow(); window != nil {
		window.RetryAt = time.Time{}
	}
	stored, err := pool.SaveTwitterLiveSearch(ctx, in.EventID, in.WorkflowID, in.RunID, state.Revision, next)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE twitter_api_request_gates SET next_allowed_at=clock_timestamp()-interval '1 second' WHERE account=$1`, state.AccountID)
	require.NoError(t, err)
	return stored
}

// TestTwitterLiveProviderDispatch follows a paid cursor across default changes and receipt redelivery.
func TestTwitterLiveProviderDispatch(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	fixture := makeStaging(8893, time.Now().Add(-time.Hour))
	require.NoError(t, fixtures.Insert(ctx, fixture))
	a, legacy, ioSource := newTwitterAPIActivityEvent(t, ctx, pool, fixture.ID)
	_, err := pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata='{"discovery_purpose":"natural_live"}'::jsonb
		WHERE event_id=$1 AND workflow_id=$2`, legacy.EventID, legacy.WorkflowID)
	require.NoError(t, err)
	policy := discoverycontract.DefaultTwitterLivePolicy(time.Millisecond, time.Second)
	policy.Provider = discoverycontract.TwitterProviderSocialData
	_, err = pool.ResolveTwitterLivePolicy(ctx, legacy.EventID, legacy.WorkflowID, &policy)
	require.NoError(t, err)
	in := discoveryactivity.TwitterLiveSearchInput{EventID: legacy.EventID, FixtureID: legacy.FixtureID, WorkflowID: legacy.WorkflowID,
		RunID: legacy.RunID, Query: legacy.Query, Window: legacy.Window, Policy: policy}
	_, err = a.StartTwitterLiveSearch(ctx, in)
	require.ErrorContains(t, err, "not configured")
	social := &fakeTwitterAPIPageSource{account: strings.Repeat("a", 64)}
	a.TwitterSources[policy.Provider] = social
	started, err := a.StartTwitterLiveSearch(ctx, in)
	require.NoError(t, err)
	require.Equal(t, social.account, started.State.AccountID)
	w := started.State.Windows[0]
	social.search = func(_ context.Context, query, cursor string) (twitterapi.Page, error) {
		require.Equal(t, w.Query, query)
		if cursor != "" {
			return twitterapi.Page{}, &twitterapi.APIError{Class: twitterapi.ClassGone, StatusCode: 410, Retryable: true}
		}
		return twitterapi.Page{RawReturnedCount: 1, HasNextPage: true, NextCursor: "social-only", Tweets: []twitterapi.Tweet{
			{ID: "1790000000000000001", CreatedAt: w.Lower.Add(time.Second)},
		}}, nil
	}
	first := twitterLiveFetchInput(in, started.State.Revision)
	page, err := a.FetchTwitterLivePage(ctx, first)
	require.NoError(t, err)
	require.NotNil(t, page.State.Receipt)
	delete(a.TwitterSources, policy.Provider)
	redelivered, err := a.FetchTwitterLivePage(ctx, first)
	require.NoError(t, err)
	require.Equal(t, page.State.Receipt, redelivered.State.Receipt)
	ack, err := a.AckTwitterLivePage(ctx, twitterLiveAckInput(in, page.State))
	require.NoError(t, err)
	state := readyTwitterLiveActivity(t, ctx, pool, in, ack.State)
	second := twitterLiveFetchInput(in, state.Revision)
	_, err = a.FetchTwitterLivePage(ctx, second)
	require.Error(t, err)
	require.Empty(t, ioSource.cursors)
	a.TwitterSources[policy.Provider] = social
	failed, err := a.FetchTwitterLivePage(ctx, second)
	require.NoError(t, err)
	require.True(t, failed.State.Stopped)
	require.Equal(t, "endpoint_gone", failed.State.LastErrorClass)
	require.Equal(t, 2, failed.State.RequestsMade)
	require.Equal(t, []string{"", "social-only"}, social.cursors)
	require.Empty(t, ioSource.cursors)
}

// TestTwitterLiveActivitiesDurablePages protects receipt recovery, explicit bounds and shared account coordination.
func TestTwitterLiveActivitiesDurablePages(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	fixture := makeStaging(8892, time.Now().Add(-time.Hour))
	require.NoError(t, fixtures.Insert(ctx, fixture))
	t.Run("receipt_ack_and_exact_cursor", func(t *testing.T) {
		a, in, source := newTwitterLiveActivityEvent(t, ctx, pool, fixture.ID)
		started, err := a.StartTwitterLiveSearch(ctx, in)
		require.NoError(t, err)
		window := started.State.Windows[0]
		source.search = func(_ context.Context, query, cursor string) (twitterapi.Page, error) {
			require.Equal(t, window.Query, query)
			require.Contains(t, query, " since_time:")
			require.Contains(t, query, " until_time:")
			return twitterapi.Page{RawReturnedCount: 3, HasNextPage: cursor == "", NextCursor: "second-page", Tweets: []twitterapi.Tweet{
				{ID: "1790000000000000001", CreatedAt: window.Lower.Add(time.Second), HasVideo: true, Text: "clip"},
			}}, nil
		}
		fetchIn := twitterLiveFetchInput(in, started.State.Revision)
		page, err := a.FetchTwitterLivePage(ctx, fetchIn)
		require.NoError(t, err, "source calls before failure: %d", len(source.cursors))
		require.NotNil(t, page.State.Receipt)
		require.Equal(t, 3, page.State.Receipt.RawReturnedCount)
		require.Equal(t, 1, page.State.RequestsMade)
		require.Empty(t, page.State.ActiveWindow().Cursor, "a received page cannot advance before candidate ownership")
		restored, err := a.FetchTwitterLivePage(ctx, fetchIn)
		require.NoError(t, err)
		require.Equal(t, page.State.Revision, restored.State.Revision)
		require.Len(t, source.cursors, 1)
		for _, candidate := range page.State.Receipt.Page.Candidates {
			_, err := a.StoreCandidate(ctx, candidate)
			require.NoError(t, err)
		}
		wrong := twitterLiveAckInput(in, page.State)
		wrong.WindowOrdinal++
		_, err = a.AckTwitterLivePage(ctx, wrong)
		require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
		ackIn := twitterLiveAckInput(in, page.State)
		ack, err := a.AckTwitterLivePage(ctx, ackIn)
		require.NoError(t, err)
		require.Equal(t, "second-page", ack.State.ActiveWindow().Cursor)
		require.Nil(t, ack.State.Receipt)
		require.Equal(t, 3, ack.State.ReturnedItems)
		replayed, err := a.AckTwitterLivePage(ctx, ackIn)
		require.NoError(t, err)
		require.Equal(t, ack.State.Revision, replayed.State.Revision)
		wrong = ackIn
		wrong.WindowOrdinal++
		_, err = a.AckTwitterLivePage(ctx, wrong)
		require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict, "even an already-acknowledged revision binds its original window")
		state := readyTwitterLiveActivity(t, ctx, pool, in, ack.State)
		last, err := a.FetchTwitterLivePage(ctx, twitterLiveFetchInput(in, state.Revision))
		require.NoError(t, err)
		require.Equal(t, []string{"", "second-page"}, source.cursors)
		complete, err := a.AckTwitterLivePage(ctx, twitterLiveAckInput(in, last.State))
		require.NoError(t, err)
		require.Equal(t, discoverycontract.TwitterLiveWindowEnumerated, complete.State.Windows[0].Status)
		require.Equal(t, 6, complete.State.ReturnedItems)
		deferred, err := a.FetchTwitterLivePage(ctx, twitterLiveFetchInput(in, complete.State.Revision))
		require.NoError(t, err)
		require.True(t, deferred.DeferredUntil.After(time.Now()))
		require.Len(t, source.cursors, 2)
	})
	t.Run("bounds_violation_keeps_valid_candidate", func(t *testing.T) {
		a, in, source := newTwitterLiveActivityEvent(t, ctx, pool, fixture.ID)
		started, err := a.StartTwitterLiveSearch(ctx, in)
		require.NoError(t, err)
		window := started.State.Windows[0]
		source.search = func(context.Context, string, string) (twitterapi.Page, error) {
			return twitterapi.Page{RawReturnedCount: 2, Tweets: []twitterapi.Tweet{
				{ID: "1790000000000000001", CreatedAt: window.Lower.Add(time.Second), HasVideo: true},
				{ID: "1790000000000000002", CreatedAt: window.Upper, HasVideo: true},
			}}, nil
		}
		page, err := a.FetchTwitterLivePage(ctx, twitterLiveFetchInput(in, started.State.Revision))
		require.NoError(t, err)
		require.False(t, page.State.Receipt.BoundsValid)
		require.Len(t, page.State.Receipt.Page.Candidates, 1)
		_, err = a.StoreCandidate(ctx, page.State.Receipt.Page.Candidates[0])
		require.NoError(t, err)
		ack, err := a.AckTwitterLivePage(ctx, twitterLiveAckInput(in, page.State))
		require.NoError(t, err)
		require.Equal(t, discoverycontract.TwitterLiveWindowInvalid, ack.State.Windows[0].Status)
		require.Len(t, source.cursors, 1)
	})
	t.Run("unavailable_burst_preserves_cursor", func(t *testing.T) {
		a, in, source := newTwitterLiveActivityEvent(t, ctx, pool, fixture.ID)
		started, err := a.StartTwitterLiveSearch(ctx, in)
		require.NoError(t, err)
		window := started.State.Windows[0]
		source.search = func(_ context.Context, _ string, cursor string) (twitterapi.Page, error) {
			if cursor != "" {
				return twitterapi.Page{}, &twitterapi.APIError{Class: twitterapi.ClassUpstream, StatusCode: 503, Retryable: true}
			}
			return twitterapi.Page{HasNextPage: true, NextCursor: "keep-cursor", Tweets: []twitterapi.Tweet{
				{ID: "1790000000000000001", CreatedAt: window.Lower.Add(time.Second), HasVideo: true},
			}}, nil
		}
		page, err := a.FetchTwitterLivePage(ctx, twitterLiveFetchInput(in, started.State.Revision))
		require.NoError(t, err)
		ack, err := a.AckTwitterLivePage(ctx, twitterLiveAckInput(in, page.State))
		require.NoError(t, err)
		state := ack.State
		for attempt := 1; attempt <= 3; attempt++ {
			state = readyTwitterLiveActivity(t, ctx, pool, in, state)
			failed, err := a.FetchTwitterLivePage(ctx, twitterLiveFetchInput(in, state.Revision))
			require.NoError(t, err)
			state = failed.State
			require.Equal(t, "keep-cursor", state.ActiveWindow().Cursor)
			require.Equal(t, attempt, state.UnavailableAttempts)
		}
		require.Equal(t, []string{"", "keep-cursor", "keep-cursor", "keep-cursor"}, source.cursors)
		require.Equal(t, 4, state.RequestsMade)
		require.Equal(t, discoverycontract.TwitterLiveWindowPending, state.ActiveWindow().Status)
		require.Zero(t, state.ActiveWindow().PageAttempts)
		require.True(t, state.ActiveWindow().RetryAt.After(time.Now().Add(50*time.Second)))
	})
	t.Run("rate_hold_and_replacement_owner", func(t *testing.T) {
		a, in, source := newTwitterLiveActivityEvent(t, ctx, pool, fixture.ID)
		source.search = func(context.Context, string, string) (twitterapi.Page, error) {
			return twitterapi.Page{}, &twitterapi.APIError{Class: twitterapi.ClassRateLimited, Retryable: true, RetryAfter: 72 * time.Hour}
		}
		started, err := a.StartTwitterLiveSearch(ctx, in)
		require.NoError(t, err)
		failed, err := a.FetchTwitterLivePage(ctx, twitterLiveFetchInput(in, started.State.Revision))
		require.NoError(t, err)
		next := failed.State.Clone()
		next.ActiveWindow().RetryAt = time.Time{}
		next.Revision++
		state, err := pool.SaveTwitterLiveSearch(ctx, in.EventID, in.WorkflowID, in.RunID, failed.State.Revision, next)
		require.NoError(t, err)
		deferred, err := a.FetchTwitterLivePage(ctx, twitterLiveFetchInput(in, state.Revision))
		require.NoError(t, err)
		require.True(t, deferred.DeferredUntil.Equal(state.DeadlineAt))
		require.Equal(t, 1, deferred.State.RequestsMade)
		require.Len(t, source.cursors, 1)
		old := twitterLiveFetchInput(in, deferred.State.Revision)
		in.ExpectedOwnerRunID, in.ExpectedRevision = deferred.State.OwnerRunID, deferred.State.Revision
		in.RunID = "replacement"
		claimed, err := a.StartTwitterLiveSearch(ctx, in)
		require.NoError(t, err)
		require.Greater(t, claimed.State.Revision, deferred.State.Revision)
		_, err = a.FetchTwitterLivePage(ctx, old)
		require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
		require.Len(t, source.cursors, 1)
	})
	t.Run("canceled_send_is_spent_not_retried", func(t *testing.T) {
		a, in, source := newTwitterLiveActivityEvent(t, ctx, pool, fixture.ID)
		source.search = func(context.Context, string, string) (twitterapi.Page, error) {
			return twitterapi.Page{}, &url.Error{Op: "GET", URL: "https://private.invalid/PRIVATE_CURSOR", Err: context.Canceled}
		}
		started, err := a.StartTwitterLiveSearch(ctx, in)
		require.NoError(t, err)
		fetch := twitterLiveFetchInput(in, started.State.Revision)
		_, err = a.FetchTwitterLivePage(ctx, fetch)
		require.ErrorIs(t, err, context.Canceled)
		require.NotContains(t, err.Error(), "PRIVATE")
		recovered, err := a.FetchTwitterLivePage(ctx, fetch)
		require.NoError(t, err)
		require.False(t, recovered.State.RequestInFlight)
		require.Equal(t, 1, recovered.State.RequestsMade)
		require.Equal(t, 1, recovered.State.UnavailableAttempts)
		require.Equal(t, "uncertain_request", recovered.State.LastErrorClass)
		require.Len(t, source.cursors, 1)
		require.NotContains(t, strings.Join(source.cursors, ","), "PRIVATE")
	})
}
