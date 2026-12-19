// Real-Postgres activity tests reuse the repository fixture and inject an offline API boundary.
package pg_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	"github.com/vedantadhobley/found-footy/internal/infra/twitterapi"
)

// fakeTwitterAPIPageSource tests orchestration independently of the leaf's
// separately covered HTTP transport, without exposing a configurable key origin.
type fakeTwitterAPIPageSource struct {
	mu      sync.Mutex
	account string
	cursors []string
	search  func(context.Context, string, string) (twitterapi.Page, error)
}

// AccountID supplies an isolated private scope for each disposable test event.
func (s *fakeTwitterAPIPageSource) AccountID() string { return s.account }

// SearchPage counts one physical source boundary and records its exact cursor.
func (s *fakeTwitterAPIPageSource) SearchPage(ctx context.Context, query, cursor string) (twitterapi.Page, error) {
	s.mu.Lock()
	s.cursors = append(s.cursors, cursor)
	s.mu.Unlock()
	return s.search(ctx, query, cursor)
}

// newTwitterAPIActivityEvent seeds only the exact event/checklist under test.
func newTwitterAPIActivityEvent(t *testing.T, ctx context.Context, pool *pg.Pool, fixtureID int64) (*discoveryactivity.Activities, discoveryactivity.TwitterAPISearchInput, *fakeTwitterAPIPageSource) {
	t.Helper()
	id := uuid.New()
	floor := time.Now().UTC().Add(-3 * time.Minute).Truncate(time.Microsecond)
	_, err := pool.Exec(ctx, `INSERT INTO events
		(id,fixture_id,natural_key,event_type,detail,team_id,team_name,player_name,minute,first_seen_at)
		VALUES ($1,$2,$3,'goal','normal goal',40,'Team','Player',50,$4)`, id, fixtureID, id.String(), floor.Add(3*time.Minute))
	require.NoError(t, err)
	workflowID := "event-api-" + id.String()
	_, err = pool.Exec(ctx, `INSERT INTO event_downstream_workflows (event_id,workflow_type,workflow_id)
		VALUES ($1,'discovery',$2)`, id, workflowID)
	require.NoError(t, err)
	fingerprint := sha256.Sum256([]byte(id.String()))
	source := &fakeTwitterAPIPageSource{account: hex.EncodeToString(fingerprint[:])}
	activities := &discoveryactivity.Activities{Pool: pool, TwitterSources: map[discoverycontract.TwitterProvider]discoveryactivity.TwitterPageSource{
		discoverycontract.TwitterProviderIO: source,
	}}
	input := discoveryactivity.TwitterAPISearchInput{
		EventID: id, FixtureID: fixtureID, WorkflowID: workflowID, RunID: "run-one", Query: "player filter:videos",
		Window: twittercontract.SearchWindow{EarliestTweetAt: floor},
		Policy: discoverycontract.TwitterAPISearchPolicy{
			MaxAttempts: 2, MaxUnavailableAttempts: 5, MaxPages: 3, MaxPageAttempts: 3,
			AttemptSpacing: time.Minute, RequestInterval: 6 * time.Second, RequestTimeout: time.Second,
		},
	}
	return activities, input, source
}

// twitterAPIFetchInput ties a fetch to the latest returned state revision.
func twitterAPIFetchInput(in discoveryactivity.TwitterAPISearchInput, revision int64) discoveryactivity.FetchTwitterAPIPageInput {
	return discoveryactivity.FetchTwitterAPIPageInput{EventID: in.EventID, FixtureID: in.FixtureID,
		WorkflowID: in.WorkflowID, RunID: in.RunID, ExpectedRevision: revision}
}

// twitterAPIAckInput preserves the exact receipt revision supplied to intake.
func twitterAPIAckInput(in discoveryactivity.TwitterAPISearchInput, revision int64) discoveryactivity.AckTwitterAPIPageInput {
	return discoveryactivity.AckTwitterAPIPageInput{EventID: in.EventID, FixtureID: in.FixtureID,
		WorkflowID: in.WorkflowID, RunID: in.RunID, ExpectedRevision: revision}
}

// readyTwitterAPIActivity advances disposable test clocks without sleeping,
// while retaining the same production CAS and global-gate code paths.
func readyTwitterAPIActivity(t *testing.T, ctx context.Context, pool *pg.Pool, in discoveryactivity.TwitterAPISearchInput, state discoverycontract.TwitterAPISearchState) discoverycontract.TwitterAPISearchState {
	t.Helper()
	next := state
	next.Revision++
	next.NextRequestAt = time.Time{}
	stored, err := pool.SaveTwitterAPISearch(ctx, in.EventID, in.WorkflowID, in.RunID, state.Revision, next)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE twitter_api_request_gates SET next_allowed_at=clock_timestamp()-interval '1 second' WHERE account=$1`, state.AccountID)
	require.NoError(t, err)
	return stored
}

// TestTwitterAPIActivitiesReceiptsAndFailureRecovery exercises real storage
// receipts, retry budgets, cooldown and execution fencing without paid calls.
func TestTwitterAPIActivitiesReceiptsAndFailureRecovery(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	fixture := makeStaging(8891, time.Now().Add(-time.Hour))
	require.NoError(t, fixtures.Insert(ctx, fixture))
	t.Run("deferred_no_call", func(t *testing.T) {
		a, in, source := newTwitterAPIActivityEvent(t, ctx, pool, fixture.ID)
		source.search = func(context.Context, string, string) (twitterapi.Page, error) {
			t.Fatal("deferred search cannot reach the API")
			return twitterapi.Page{}, nil
		}
		started, err := a.StartTwitterAPISearch(ctx, in)
		require.NoError(t, err)
		next := started.State
		next.Revision++
		next.NextRequestAt = time.Now().Add(time.Hour)
		state, err := pool.SaveTwitterAPISearch(ctx, in.EventID, in.WorkflowID, in.RunID, started.State.Revision, next)
		require.NoError(t, err)
		out, err := a.FetchTwitterAPIPage(ctx, twitterAPIFetchInput(in, state.Revision))
		require.NoError(t, err)
		require.Equal(t, state.Revision, out.State.Revision)
		require.True(t, state.DeadlineAt.Equal(out.DeferredUntil))
		require.Zero(t, out.State.RequestsMade)
		require.Zero(t, out.State.UnavailableAttempts)
		require.Empty(t, source.cursors)
	})
	t.Run("503_receipt_ack_next_cursor", func(t *testing.T) {
		a, in, source := newTwitterAPIActivityEvent(t, ctx, pool, fixture.ID)
		source.search = func(_ context.Context, query, cursor string) (twitterapi.Page, error) {
			require.Equal(t, in.Query, query)
			if len(source.cursors) == 1 {
				return twitterapi.Page{}, &twitterapi.APIError{Class: twitterapi.ClassUpstream, StatusCode: 503, Retryable: true}
			}
			return twitterapi.Page{Tweets: []twitterapi.Tweet{{ID: "1790000000000000001", Text: "clip", HasVideo: true,
				CreatedAt: in.Window.EarliestTweetAt.Add(time.Minute)}}, HasNextPage: cursor == "", NextCursor: "next-page"}, nil
		}
		started, err := a.StartTwitterAPISearch(ctx, in)
		require.NoError(t, err)
		failed, err := a.FetchTwitterAPIPage(ctx, twitterAPIFetchInput(in, started.State.Revision))
		require.NoError(t, err)
		require.Equal(t, 1, failed.State.UnavailableAttempts)
		require.Zero(t, failed.State.CompletedAttempts)
		state := readyTwitterAPIActivity(t, ctx, pool, in, failed.State)
		fetchIn := twitterAPIFetchInput(in, state.Revision)
		page, err := a.FetchTwitterAPIPage(ctx, fetchIn)
		require.NoError(t, err)
		require.NotNil(t, page.State.Receipt)
		require.Equal(t, "", page.State.Cursor, "receiving a page alone cannot advance its cursor")
		require.Zero(t, page.State.CompletedAttempts)
		persisted, err := pool.LoadTwitterAPISearch(ctx, in.EventID, in.WorkflowID)
		require.NoError(t, err)
		require.NotNil(t, persisted.Receipt)
		replayed, err := a.FetchTwitterAPIPage(ctx, fetchIn)
		require.NoError(t, err)
		require.Equal(t, page.State.Revision, replayed.State.Revision)
		require.Len(t, source.cursors, 2)
		for _, candidate := range page.State.Receipt.Candidates {
			_, err := a.StoreCandidate(ctx, candidate)
			require.NoError(t, err)
		}
		ackIn := twitterAPIAckInput(in, page.State.Revision)
		ack, err := a.AckTwitterAPIPage(ctx, ackIn)
		require.NoError(t, err)
		require.Equal(t, "next-page", ack.State.Cursor)
		require.Equal(t, 1, ack.State.PagesCompleted)
		require.Nil(t, ack.State.Receipt)
		duplicate, err := a.AckTwitterAPIPage(ctx, ackIn)
		require.NoError(t, err)
		require.Equal(t, ack.State.Revision, duplicate.State.Revision)
		state = readyTwitterAPIActivity(t, ctx, pool, in, ack.State)
		last, err := a.FetchTwitterAPIPage(ctx, twitterAPIFetchInput(in, state.Revision))
		require.NoError(t, err)
		require.Equal(t, []string{"", "", "next-page"}, source.cursors)
		complete, err := a.AckTwitterAPIPage(ctx, twitterAPIAckInput(in, last.State.Revision))
		require.NoError(t, err)
		require.Equal(t, 1, complete.State.CompletedAttempts)
		require.Equal(t, 1, complete.State.UnavailableAttempts)
		require.Equal(t, 3, complete.State.RequestsMade)
		require.Empty(t, complete.State.Cursor)
	})
	t.Run("burst_and_global_budget", func(t *testing.T) {
		a, in, source := newTwitterAPIActivityEvent(t, ctx, pool, fixture.ID)
		in.Policy.MaxUnavailableAttempts = 4
		source.search = func(context.Context, string, string) (twitterapi.Page, error) {
			return twitterapi.Page{}, &twitterapi.APIError{Class: twitterapi.ClassUpstream, StatusCode: 503, Retryable: true}
		}
		started, err := a.StartTwitterAPISearch(ctx, in)
		require.NoError(t, err)
		state := started.State
		for attempt := 1; attempt <= 4; attempt++ {
			if attempt > 1 {
				state = readyTwitterAPIActivity(t, ctx, pool, in, state)
			}
			before := time.Now()
			out, err := a.FetchTwitterAPIPage(ctx, twitterAPIFetchInput(in, state.Revision))
			require.NoError(t, err)
			state = out.State
			require.Equal(t, attempt, state.RequestsMade)
			require.Equal(t, attempt, state.UnavailableAttempts)
			if attempt == 3 {
				require.Zero(t, state.PageAttempts)
				require.False(t, state.NextRequestAt.Before(before.Add(time.Minute)))
			}
		}
		require.True(t, state.Stopped)
		_, err = a.FetchTwitterAPIPage(ctx, twitterAPIFetchInput(in, state.Revision))
		require.NoError(t, err)
		require.Len(t, source.cursors, 4)
	})
	t.Run("shared_cooldown_and_owner", func(t *testing.T) {
		a, in, source := newTwitterAPIActivityEvent(t, ctx, pool, fixture.ID)
		source.search = func(context.Context, string, string) (twitterapi.Page, error) {
			return twitterapi.Page{}, &twitterapi.APIError{Class: twitterapi.ClassRateLimited, StatusCode: 429, Retryable: true, RetryAfter: 72 * time.Hour}
		}
		started, err := a.StartTwitterAPISearch(ctx, in)
		require.NoError(t, err)
		failed, err := a.FetchTwitterAPIPage(ctx, twitterAPIFetchInput(in, started.State.Revision))
		require.NoError(t, err)
		next := failed.State
		next.Revision++
		next.NextRequestAt = time.Time{}
		state, err := pool.SaveTwitterAPISearch(ctx, in.EventID, in.WorkflowID, in.RunID, failed.State.Revision, next)
		require.NoError(t, err)
		deferred, err := a.FetchTwitterAPIPage(ctx, twitterAPIFetchInput(in, state.Revision))
		require.NoError(t, err)
		require.True(t, deferred.DeferredUntil.Equal(state.DeadlineAt))
		shared, err := pool.AcquireTwitterAPIRequest(ctx, state.AccountID, time.Second)
		require.NoError(t, err)
		require.False(t, shared.Admitted)
		require.True(t, shared.NotBefore.After(time.Now().Add(71*time.Hour)))
		require.Equal(t, 1, deferred.State.RequestsMade)
		require.Len(t, source.cursors, 1)
		oldIn := twitterAPIFetchInput(in, state.Revision)
		in.RunID = "replacement"
		in.ExpectedOwnerRunID = state.OwnerRunID
		in.ExpectedRevision = state.Revision
		claimed, err := a.StartTwitterAPISearch(ctx, in)
		require.NoError(t, err)
		require.Greater(t, claimed.State.Revision, state.Revision)
		_, err = a.FetchTwitterAPIPage(ctx, oldIn)
		require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
		require.Len(t, source.cursors, 1)
	})
	t.Run("cancellation_uncertain_no_resend", func(t *testing.T) {
		a, in, source := newTwitterAPIActivityEvent(t, ctx, pool, fixture.ID)
		source.search = func(context.Context, string, string) (twitterapi.Page, error) {
			return twitterapi.Page{}, &url.Error{Op: "GET", URL: "https://private.invalid/PRIVATE_CURSOR", Err: context.Canceled}
		}
		started, err := a.StartTwitterAPISearch(ctx, in)
		require.NoError(t, err)
		fetchIn := twitterAPIFetchInput(in, started.State.Revision)
		_, err = a.FetchTwitterAPIPage(ctx, fetchIn)
		require.ErrorIs(t, err, context.Canceled)
		require.NotContains(t, err.Error(), "PRIVATE")
		state, err := pool.LoadTwitterAPISearch(ctx, in.EventID, in.WorkflowID)
		require.NoError(t, err)
		require.True(t, state.RequestInFlight)
		recovered, err := a.FetchTwitterAPIPage(ctx, fetchIn)
		require.NoError(t, err)
		require.False(t, recovered.State.RequestInFlight)
		require.Equal(t, 1, recovered.State.UnavailableAttempts)
		require.Equal(t, 1, recovered.State.RequestsMade)
		require.Equal(t, "uncertain_request", recovered.State.LastErrorClass)
		require.Len(t, source.cursors, 1)
	})
	t.Run("malformed_loop_is_unavailable", func(t *testing.T) {
		a, in, source := newTwitterAPIActivityEvent(t, ctx, pool, fixture.ID)
		source.search = func(context.Context, string, string) (twitterapi.Page, error) {
			return twitterapi.Page{HasNextPage: true, NextCursor: "", Tweets: []twitterapi.Tweet{
				{ID: "1790000000000000001", CreatedAt: in.Window.EarliestTweetAt, HasVideo: true},
			}}, nil
		}
		started, err := a.StartTwitterAPISearch(ctx, in)
		require.NoError(t, err)
		out, err := a.FetchTwitterAPIPage(ctx, twitterAPIFetchInput(in, started.State.Revision))
		require.NoError(t, err)
		require.Nil(t, out.State.Receipt)
		require.Zero(t, out.State.CompletedAttempts)
		require.Equal(t, 1, out.State.UnavailableAttempts)
		require.Equal(t, "invalid_response", out.State.LastErrorClass)
	})
	t.Run("all_old_receipt_completes_only_after_ack", func(t *testing.T) {
		a, in, source := newTwitterAPIActivityEvent(t, ctx, pool, fixture.ID)
		source.search = func(context.Context, string, string) (twitterapi.Page, error) {
			return twitterapi.Page{HasNextPage: true, NextCursor: "older", Tweets: []twitterapi.Tweet{
				{ID: "1790000000000000001", CreatedAt: in.Window.EarliestTweetAt.Add(-time.Second), HasVideo: true},
				{ID: "1790000000000000002", CreatedAt: in.Window.EarliestTweetAt.Add(-2 * time.Second)},
			}}, nil
		}
		started, err := a.StartTwitterAPISearch(ctx, in)
		require.NoError(t, err)
		out, err := a.FetchTwitterAPIPage(ctx, twitterAPIFetchInput(in, started.State.Revision))
		require.NoError(t, err)
		require.True(t, out.State.Receipt.ReachedFloor)
		require.Empty(t, out.State.Receipt.Candidates)
		require.Zero(t, out.State.CompletedAttempts)
		ack, err := a.AckTwitterAPIPage(ctx, twitterAPIAckInput(in, out.State.Revision))
		require.NoError(t, err)
		require.Equal(t, 1, ack.State.CompletedAttempts)
		require.True(t, ack.State.AllowSeenStop)
		require.Empty(t, ack.State.Cursor)
	})
	t.Run("all_old_reordered_page_continues_cursor", func(t *testing.T) {
		a, in, source := newTwitterAPIActivityEvent(t, ctx, pool, fixture.ID)
		source.search = func(context.Context, string, string) (twitterapi.Page, error) {
			return twitterapi.Page{HasNextPage: true, NextCursor: "continue-page", Tweets: []twitterapi.Tweet{
				{ID: "1790000000000000001", CreatedAt: in.Window.EarliestTweetAt.Add(-2 * time.Second), HasVideo: true},
				{ID: "1790000000000000002", CreatedAt: in.Window.EarliestTweetAt.Add(-time.Second)},
			}}, nil
		}
		started, err := a.StartTwitterAPISearch(ctx, in)
		require.NoError(t, err)
		out, err := a.FetchTwitterAPIPage(ctx, twitterAPIFetchInput(in, started.State.Revision))
		require.NoError(t, err)
		require.True(t, out.State.Receipt.Unordered)
		require.False(t, out.State.Receipt.ReachedFloor)
		require.Empty(t, out.State.Receipt.Candidates)
		ack, err := a.AckTwitterAPIPage(ctx, twitterAPIAckInput(in, out.State.Revision))
		require.NoError(t, err)
		require.Zero(t, ack.State.CompletedAttempts)
		require.Equal(t, 1, ack.State.PagesCompleted)
		require.Equal(t, "continue-page", ack.State.Cursor)
		require.False(t, ack.State.AllowSeenStop)
	})
	t.Run("elapsed_lifetime_stops_without_http", func(t *testing.T) {
		a, in, source := newTwitterAPIActivityEvent(t, ctx, pool, fixture.ID)
		in.Policy.MaxDuration = time.Nanosecond
		source.search = func(context.Context, string, string) (twitterapi.Page, error) {
			t.Fatal("expired discovery must not reach HTTP")
			return twitterapi.Page{}, nil
		}
		started, err := a.StartTwitterAPISearch(ctx, in)
		require.NoError(t, err)
		out, err := a.FetchTwitterAPIPage(ctx, twitterAPIFetchInput(in, started.State.Revision))
		require.NoError(t, err)
		require.True(t, out.State.Stopped)
		require.Equal(t, "discovery_deadline", out.State.LastErrorClass)
		require.Zero(t, out.State.UnavailableAttempts)
		require.Zero(t, out.State.RequestsMade)
		require.Empty(t, source.cursors)
	})
	t.Run("duplicate_delivery_cannot_reuse_reservation", func(t *testing.T) {
		a, in, source := newTwitterAPIActivityEvent(t, ctx, pool, fixture.ID)
		in.Policy.RequestInterval = time.Nanosecond
		callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		releaseHTTP := make(chan struct{})
		var releaseOnce sync.Once
		release := func() { releaseOnce.Do(func() { close(releaseHTTP) }) }
		defer release()
		source.search = func(context.Context, string, string) (twitterapi.Page, error) {
			select {
			case <-releaseHTTP:
				return twitterapi.Page{}, nil
			case <-callCtx.Done():
				return twitterapi.Page{}, callCtx.Err()
			}
		}
		started, err := a.StartTwitterAPISearch(callCtx, in)
		require.NoError(t, err)
		_, err = pool.AcquireTwitterAPIRequest(callCtx, source.account, time.Nanosecond)
		require.NoError(t, err)
		_, err = pool.Exec(callCtx, `UPDATE twitter_api_request_gates SET next_allowed_at=clock_timestamp()-interval '1 second' WHERE account=$1`, source.account)
		require.NoError(t, err)
		lock, err := pool.Begin(callCtx)
		require.NoError(t, err)
		defer func() { _ = lock.Rollback(ctx) }()
		_, err = lock.Exec(callCtx, `SELECT next_allowed_at FROM twitter_api_request_gates WHERE account=$1 FOR UPDATE`, source.account)
		require.NoError(t, err)
		type result struct {
			out discoveryactivity.FetchTwitterAPIPageOutput
			err error
		}
		results := make(chan result, 2)
		for range 2 {
			go func() {
				out, err := a.FetchTwitterAPIPage(callCtx, twitterAPIFetchInput(in, started.State.Revision))
				results <- result{out, err}
			}()
		}
		// Both deliveries have read the same revision before either can consume
		// the gate. The one-microsecond interval then admits both independently.
		require.Eventually(t, func() bool {
			var waiting int
			err := pool.QueryRow(callCtx, `SELECT count(*) FROM pg_stat_activity
				WHERE datname=current_database() AND wait_event_type='Lock'
				AND query LIKE 'SELECT next_allowed_at FROM twitter_api_request_gates%'`).Scan(&waiting)
			return err == nil && waiting == 2
		}, 2*time.Second, 10*time.Millisecond)
		require.NoError(t, lock.Commit(callCtx))
		select {
		case first := <-results:
			require.ErrorIs(t, first.err, pg.ErrTwitterAPIStateConflict)
		case <-callCtx.Done():
			t.Fatal("duplicate delivery reused an in-flight reservation")
		}
		release()
		second := <-results
		require.NoError(t, second.err)
		require.NotNil(t, second.out.State.Receipt)
		require.Equal(t, 1, second.out.State.RequestsMade)
		require.Len(t, source.cursors, 1)
	})
}

// TestTwitterAPIActivitiesUnavailableBurstRefreshesLatestHead proves known
// failures and both uncertain-delivery recovery paths share bounded abandonment
// without losing candidate ownership, cumulative budgets or the fixed lifetime.
func TestTwitterAPIActivitiesUnavailableBurstRefreshesLatestHead(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	fixture := makeStaging(8892, time.Now().Add(-time.Hour))
	require.NoError(t, fixtures.Insert(ctx, fixture))
	for _, mode := range []string{"known_failure", "same_owner_uncertain", "replacement_uncertain"} {
		t.Run(mode, func(t *testing.T) {
			a, in, source := newTwitterAPIActivityEvent(t, ctx, pool, fixture.ID)
			source.search = func(_ context.Context, query, cursor string) (twitterapi.Page, error) {
				require.Equal(t, in.Query, query)
				if cursor != "" {
					require.Equal(t, "blocked-continuation", cursor)
					if mode != "known_failure" {
						return twitterapi.Page{}, context.Canceled
					}
					return twitterapi.Page{}, &twitterapi.APIError{Class: twitterapi.ClassUpstream, StatusCode: 503, Retryable: true}
				}
				page := twitterapi.Page{Tweets: []twitterapi.Tweet{{ID: "1790000000000000001", Text: "first clip", HasVideo: true,
					CreatedAt: in.Window.EarliestTweetAt.Add(time.Minute)}}}
				if len(source.cursors) == 1 {
					page.HasNextPage, page.NextCursor = true, "blocked-continuation"
				} else {
					// This video did not exist in the earlier page-one observation.
					page.Tweets = append([]twitterapi.Tweet{{ID: "1790000000000000002", Text: "later clip", HasVideo: true,
						CreatedAt: in.Window.EarliestTweetAt.Add(2 * time.Minute)}}, page.Tweets...)
				}
				return page, nil
			}
			started, err := a.StartTwitterAPISearch(ctx, in)
			require.NoError(t, err)
			first, err := a.FetchTwitterAPIPage(ctx, twitterAPIFetchInput(in, started.State.Revision))
			require.NoError(t, err)
			require.Len(t, first.State.Receipt.Candidates, 1)
			owned, err := a.StoreCandidate(ctx, first.State.Receipt.Candidates[0])
			require.NoError(t, err)
			require.True(t, owned.Inserted)
			ack, err := a.AckTwitterAPIPage(ctx, twitterAPIAckInput(in, first.State.Revision))
			require.NoError(t, err)
			state := ack.State
			deadline, floor, maxRequests := state.DeadlineAt, state.EarliestTweetAt, state.MaxRequests
			for attempt := 1; attempt <= in.Policy.MaxPageAttempts; attempt++ {
				state = readyTwitterAPIActivity(t, ctx, pool, in, state)
				fetchIn := twitterAPIFetchInput(in, state.Revision)
				before := time.Now()
				result, err := a.FetchTwitterAPIPage(ctx, fetchIn)
				if mode == "known_failure" {
					require.NoError(t, err)
				} else {
					require.ErrorIs(t, err, context.Canceled)
					reserved, err := pool.LoadTwitterAPISearch(ctx, in.EventID, in.WorkflowID)
					require.NoError(t, err)
					require.True(t, reserved.RequestInFlight)
					if mode == "same_owner_uncertain" {
						result, err = a.FetchTwitterAPIPage(ctx, fetchIn)
						require.NoError(t, err)
					} else {
						in.ExpectedOwnerRunID, in.ExpectedRevision = reserved.OwnerRunID, reserved.Revision
						in.RunID = fmt.Sprintf("replacement-%d", attempt)
						claimed, err := a.StartTwitterAPISearch(ctx, in)
						require.NoError(t, err)
						result.State = claimed.State
					}
				}
				state = result.State
				require.False(t, state.RequestInFlight)
				require.Equal(t, 1+attempt, state.RequestsMade)
				require.Equal(t, attempt, state.UnavailableAttempts)
				require.Zero(t, state.CompletedAttempts, "an abandoned partial scan is not a usable observation")
				require.Equal(t, deadline, state.DeadlineAt)
				require.Equal(t, floor, state.EarliestTweetAt)
				require.Equal(t, maxRequests, state.MaxRequests)
				require.False(t, state.AllowSeenStop)
				require.Len(t, source.cursors, 1+attempt, "uncertain recovery cannot dispatch another HTTP request")
				if attempt < in.Policy.MaxPageAttempts {
					require.Equal(t, "blocked-continuation", state.Cursor)
					require.Equal(t, 1, state.PagesCompleted)
				} else {
					require.Empty(t, state.Cursor)
					require.Empty(t, state.SeenCursors)
					require.Zero(t, state.PagesCompleted)
					require.Zero(t, state.PageAttempts)
					require.False(t, state.NextRequestAt.Before(before.Add(in.Policy.AttemptSpacing)))
				}
			}
			deferred, err := a.FetchTwitterAPIPage(ctx, twitterAPIFetchInput(in, state.Revision))
			require.NoError(t, err)
			require.True(t, state.NextRequestAt.Equal(deferred.DeferredUntil))
			require.Len(t, source.cursors, 4, "freshness recovery still observes the ordinary cadence")
			state = readyTwitterAPIActivity(t, ctx, pool, in, state)
			fetchIn := twitterAPIFetchInput(in, state.Revision)
			fresh, err := a.FetchTwitterAPIPage(ctx, fetchIn)
			require.NoError(t, err)
			require.Len(t, fresh.State.Receipt.Candidates, 2)
			replayed, err := a.FetchTwitterAPIPage(ctx, fetchIn)
			require.NoError(t, err)
			require.Equal(t, fresh.State, replayed.State)
			require.Equal(t, []string{"", "blocked-continuation", "blocked-continuation", "blocked-continuation", ""}, source.cursors)
			inserted := 0
			for _, candidate := range fresh.State.Receipt.Candidates {
				observed, err := a.StoreCandidate(ctx, candidate)
				require.NoError(t, err)
				if observed.Inserted {
					inserted++
				}
			}
			require.Equal(t, 1, inserted, "the old head candidate remains owned and cannot become another support vote")
			var candidates int
			require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_search_candidates WHERE event_id=$1`, in.EventID).Scan(&candidates))
			require.Equal(t, 2, candidates)
			complete, err := a.AckTwitterAPIPage(ctx, twitterAPIAckInput(in, fresh.State.Revision))
			require.NoError(t, err)
			require.Equal(t, 1, complete.State.CompletedAttempts)
			require.Equal(t, 3, complete.State.UnavailableAttempts)
			require.Equal(t, 5, complete.State.RequestsMade)
			require.Equal(t, deadline, complete.State.DeadlineAt)
		})
	}
}
