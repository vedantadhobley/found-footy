// TwitterAPI.io state tests prove durable query pinning, page receipts, owner fencing, and bounded recovery without network calls.
package pg_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// setupTwitterAPIState registers one exact pending discovery checklist with opaque sibling metadata.
func setupTwitterAPIState(t *testing.T, completed, unavailable int) (context.Context, *pg.Pool, uuid.UUID, string, discoverycontract.TwitterAPISearchState) {
	t.Helper()
	ctx, pool, fixtures := setupRepo(t)
	floor := time.Date(2026, 11, 22, 20, 0, 0, 123456000, time.UTC)
	require.NoError(t, fixtures.Insert(ctx, makeStaging(97123, floor.Add(-time.Hour))))
	eventID := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO events
		(id,fixture_id,natural_key,event_type,detail,team_id,team_name,player_name,minute)
		VALUES ($1,97123,'40_7_goal_1','goal','normal goal',40,'Team','Player',50)`, eventID)
	require.NoError(t, err)
	root := map[string]any{
		"attempts_completed": completed, "unavailable_attempts": unavailable,
		"search_window": map[string]any{"earliest_tweet_at": floor, "allow_seen_stop": true},
		"unrelated":     map[string]any{"retain": true},
		"sources":       map[string]any{"espn": map[string]any{"polls_completed": 3, "private_shape": []string{"retain"}}},
	}
	raw, err := json.Marshal(root)
	require.NoError(t, err)
	const workflowID = "twitter-api-state-test"
	_, err = pool.Exec(ctx, `INSERT INTO event_downstream_workflows
		(event_id,workflow_type,workflow_id,metadata) VALUES ($1,'discovery',$2,$3)`, eventID, workflowID, raw)
	require.NoError(t, err)
	initial := discoverycontract.TwitterAPISearchState{
		Version: discoverycontract.TwitterAPISearchVersion, AccountID: strings.Repeat("a", 64),
		Query: "Player Team filter:videos", QueryType: "Latest", EarliestTweetAt: floor,
		Policy: discoverycontract.TwitterAPISearchPolicy{
			MaxAttempts: 5, MaxUnavailableAttempts: 4, AttemptSpacing: time.Minute,
			MaxPages: 2, MaxPageAttempts: 3, RequestTimeout: 10 * time.Second, RequestInterval: 6 * time.Second,
		},
	}
	return ctx, pool, eventID, workflowID, initial
}

// TestTwitterAPIStateInitializationPinsStaticInputsAndRootProgress prevents fresh config or corrected text from resetting paid work.
func TestTwitterAPIStateInitializationPinsStaticInputsAndRootProgress(t *testing.T) {
	ctx, pool, eventID, workflowID, initial := setupTwitterAPIState(t, 2, 1)
	absent, err := pool.LoadTwitterAPISearch(ctx, eventID, workflowID)
	require.NoError(t, err)
	require.Nil(t, absent)
	initial.Policy.MaxDuration = 12 * time.Minute
	initial.Revision, initial.OwnerRunID, initial.CompletedAttempts, initial.UnavailableAttempts = 99, "ignored", 99, 99
	initial.Cursor, initial.MaxRequests = "not-an-initial-reservation", 1000
	_, err = pool.StartTwitterAPISearch(ctx, eventID, workflowID, "run-1", initial)
	require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict, "a new lane cannot claim that another owner already existed")
	initial.Revision, initial.OwnerRunID = 0, ""
	var before, after time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&before))
	state, err := pool.StartTwitterAPISearch(ctx, eventID, workflowID, "run-1", initial)
	require.NoError(t, err)
	require.NoError(t, pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&after))
	require.False(t, state.DeadlineAt.Before(before.Add(initial.Policy.MaxDuration)))
	require.False(t, state.DeadlineAt.After(after.Add(initial.Policy.MaxDuration)))
	require.EqualValues(t, 1, state.Revision)
	require.Equal(t, "run-1", state.OwnerRunID)
	require.Equal(t, 2, state.CompletedAttempts)
	require.Equal(t, 1, state.UnavailableAttempts)
	require.Equal(t, 9, state.MaxRequests)
	require.Empty(t, state.Cursor)
	require.False(t, state.AllowSeenStop)
	loaded, err := pool.LoadTwitterAPISearch(ctx, eventID, workflowID)
	require.NoError(t, err)
	require.Equal(t, state, *loaded)
	initial.Query, initial.QueryType = "Corrected Player Team filter:videos", "Top"
	initial.Policy.RequestInterval = time.Second
	retried, err := pool.StartTwitterAPISearch(ctx, eventID, workflowID, "run-1", initial)
	require.NoError(t, err)
	require.Equal(t, state, retried, "same-run retries preserve the first query and policy snapshot")
	initial.OwnerRunID, initial.Revision = state.OwnerRunID, state.Revision
	initial.AccountID = strings.Repeat("b", 64)
	_, err = pool.StartTwitterAPISearch(ctx, eventID, workflowID, "run-2", initial)
	require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
	initial.AccountID = state.AccountID
	initial.EarliestTweetAt = initial.EarliestTweetAt.Add(time.Second)
	_, err = pool.StartTwitterAPISearch(ctx, eventID, workflowID, "run-2", initial)
	require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
	assertTwitterAPIStateSiblings(t, ctx, pool, eventID, 2, 1, "rendered")
}

// TestTwitterAPIStateCASRetryAndConcurrentWriters rejects stale payloads without double-counting a physical attempt.
func TestTwitterAPIStateCASRetryAndConcurrentWriters(t *testing.T) {
	ctx, pool, eventID, workflowID, initial := setupTwitterAPIState(t, 0, 0)
	state, err := pool.StartTwitterAPISearch(ctx, eventID, workflowID, "run-1", initial)
	require.NoError(t, err)
	next := state
	next.Revision++
	next.RequestsMade, next.PageAttempts, next.RequestInFlight, next.LastRequestRevision = 1, 1, true, next.Revision
	saved, err := pool.SaveTwitterAPISearch(ctx, eventID, workflowID, "run-1", state.Revision, next)
	require.NoError(t, err)
	retried, err := pool.SaveTwitterAPISearch(ctx, eventID, workflowID, "run-1", state.Revision, next)
	require.NoError(t, err)
	require.Equal(t, saved, retried)
	stale := next
	stale.PageAttempts++
	_, err = pool.SaveTwitterAPISearch(ctx, eventID, workflowID, "run-1", state.Revision, stale)
	require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)

	var group sync.WaitGroup
	errors := make(chan error, 2)
	for index := range 2 {
		proposal := saved
		proposal.Revision++
		proposal.RequestInFlight = false
		proposal.LastErrorClass = "temporary_failure"
		proposal.UnavailableAttempts = index + 1
		group.Go(func() {
			_, err := pool.SaveTwitterAPISearch(ctx, eventID, workflowID, "run-1", saved.Revision, proposal)
			errors <- err
		})
	}
	group.Wait()
	close(errors)
	var success, conflict int
	for err := range errors {
		if err == nil {
			success++
		} else {
			require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
			conflict++
		}
	}
	require.Equal(t, 1, success)
	require.Equal(t, 1, conflict)
	loaded, err := pool.LoadTwitterAPISearch(ctx, eventID, workflowID)
	require.NoError(t, err)
	require.EqualValues(t, 3, loaded.Revision)
	require.Equal(t, 1, loaded.RequestsMade)
	assertTwitterAPIStateSiblings(t, ctx, pool, eventID, 0, loaded.UnavailableAttempts, "upstream_error")
}

// TestTwitterAPIStateConcurrentReservationAuthorizesExactlyOnce distinguishes
// repeatable checkpoint success from permission to issue a new paid request.
func TestTwitterAPIStateConcurrentReservationAuthorizesExactlyOnce(t *testing.T) {
	ctx, pool, eventID, workflowID, initial := setupTwitterAPIState(t, 0, 0)
	state, err := pool.StartTwitterAPISearch(ctx, eventID, workflowID, "run-1", initial)
	require.NoError(t, err)
	reservation := state
	reservation.Revision++
	reservation.RequestsMade, reservation.PageAttempts = 1, 1
	reservation.RequestInFlight, reservation.LastRequestRevision = true, state.Revision
	start := make(chan struct{})
	errors := make(chan error, 16)
	var group sync.WaitGroup
	for range 16 {
		group.Go(func() {
			<-start
			_, err := pool.ReserveTwitterAPIPage(ctx, eventID, workflowID, "run-1", state.Revision, reservation)
			errors <- err
		})
	}
	close(start)
	group.Wait()
	close(errors)
	var permissions int
	for err := range errors {
		if err == nil {
			permissions++
		} else {
			require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
		}
	}
	require.Equal(t, 1, permissions, "an identical committed reservation cannot authorize another physical send")
	loaded, err := pool.LoadTwitterAPISearch(ctx, eventID, workflowID)
	require.NoError(t, err)
	require.Equal(t, 1, loaded.RequestsMade)
	require.EqualValues(t, 2, loaded.Revision)
	_, err = pool.ReserveTwitterAPIPage(ctx, eventID, workflowID, "run-1", state.Revision, reservation)
	require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
	_, err = pool.SaveTwitterAPISearch(ctx, eventID, workflowID, "run-1", state.Revision, reservation)
	require.NoError(t, err, "ordinary exact checkpoint retries retain their idempotent contract")
}

// TestTwitterAPIStateReplacementPreservesReceiptAndFencesOldSave keeps a paid successful page across execution replacement.
func TestTwitterAPIStateReplacementPreservesReceiptAndFencesOldSave(t *testing.T) {
	ctx, pool, eventID, workflowID, initial := setupTwitterAPIState(t, 0, 0)
	initial.Policy.MaxDuration = 20 * time.Minute
	state, err := pool.StartTwitterAPISearch(ctx, eventID, workflowID, "run-1", initial)
	require.NoError(t, err)
	page := state
	page.Revision++
	page.RequestsMade, page.LastRequestRevision = 1, page.Revision
	page.PagesCompleted, page.Cursor, page.SeenCursors, page.AllowSeenStop = 1, "cursor-two", []string{"cursor-one"}, true
	page.PageAttempts = page.Policy.MaxPageAttempts
	page.Receipt = twitterAPIStateReceipt(eventID, page)
	page, err = pool.SaveTwitterAPISearch(ctx, eventID, workflowID, "run-1", state.Revision, page)
	require.NoError(t, err)
	initial.Query = "a later player-name correction"
	initial.OwnerRunID, initial.Revision = page.OwnerRunID, page.Revision
	claimed, err := pool.StartTwitterAPISearch(ctx, eventID, workflowID, "run-2", initial)
	require.NoError(t, err)
	require.EqualValues(t, page.Revision+1, claimed.Revision)
	require.Equal(t, "run-2", claimed.OwnerRunID)
	require.Equal(t, page.Query, claimed.Query)
	require.Equal(t, page.Cursor, claimed.Cursor)
	require.Equal(t, page.SeenCursors, claimed.SeenCursors)
	require.Equal(t, page.PageAttempts, claimed.PageAttempts, "a committed receipt must not enter unavailable-page abandonment")
	require.Equal(t, page.Receipt, claimed.Receipt)
	require.Equal(t, page.RequestsMade, claimed.RequestsMade)
	require.Equal(t, page.MaxRequests, claimed.MaxRequests)
	require.True(t, page.DeadlineAt.Equal(claimed.DeadlineAt), "recovery cannot renew the finite search lifetime")
	require.Equal(t, page.LastRequestRevision, claimed.LastRequestRevision)
	require.False(t, claimed.AllowSeenStop)
	_, err = pool.StartTwitterAPISearch(ctx, eventID, workflowID, "run-1", initial)
	require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict, "a delayed old Start cannot reclaim a newer execution owner")
	_, err = pool.StartTwitterAPISearch(ctx, eventID, workflowID, "run-3", initial)
	require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict, "a stale competing claim must reload the winning owner and revision")
	late := page
	late.Revision++
	late.Receipt = nil
	late.LastAcknowledgedRevision = page.LastRequestRevision
	_, err = pool.SaveTwitterAPISearch(ctx, eventID, workflowID, "run-1", page.Revision, late)
	require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
	ack := claimed
	ack.Revision++
	ack.Receipt = nil
	ack.Cursor = "cursor-three"
	ack.LastAcknowledgedRevision = claimed.LastRequestRevision
	ack.PageAttempts = 0
	_, err = pool.SaveTwitterAPISearch(ctx, eventID, workflowID, "run-2", claimed.Revision, ack)
	require.NoError(t, err)
}

// TestTwitterAPIStateReplacementChargesUncertainRequestOnce preserves spent allowance even when the HTTP outcome was lost.
func TestTwitterAPIStateReplacementChargesUncertainRequestOnce(t *testing.T) {
	ctx, pool, eventID, workflowID, initial := setupTwitterAPIState(t, 0, 3)
	state, err := pool.StartTwitterAPISearch(ctx, eventID, workflowID, "run-1", initial)
	require.NoError(t, err)
	inFlight := state
	inFlight.Revision++
	inFlight.RequestsMade, inFlight.PageAttempts = 1, 1
	inFlight.RequestInFlight, inFlight.LastRequestRevision = true, inFlight.Revision
	inFlight.Cursor = "failed-page"
	inFlight, err = pool.SaveTwitterAPISearch(ctx, eventID, workflowID, "run-1", state.Revision, inFlight)
	require.NoError(t, err)
	var before, after time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&before))
	initial.OwnerRunID, initial.Revision = inFlight.OwnerRunID, inFlight.Revision
	claimed, err := pool.StartTwitterAPISearch(ctx, eventID, workflowID, "run-2", initial)
	require.NoError(t, err)
	require.NoError(t, pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&after))
	require.Equal(t, 1, claimed.RequestsMade)
	require.Equal(t, inFlight.MaxRequests, claimed.MaxRequests)
	require.Equal(t, inFlight.Cursor, claimed.Cursor)
	require.Equal(t, 4, claimed.UnavailableAttempts)
	require.Equal(t, "uncertain_request", claimed.LastErrorClass)
	require.False(t, claimed.RequestInFlight)
	require.True(t, claimed.Stopped)
	// Failure backoff is independent of the six-second account pacing policy.
	// The first uncertain request uses the existing one-second retry delay.
	const recoveryDelay = time.Second
	require.False(t, claimed.NextRequestAt.Before(before.Add(recoveryDelay)))
	require.False(t, claimed.NextRequestAt.After(after.Add(recoveryDelay)))
	again, err := pool.StartTwitterAPISearch(ctx, eventID, workflowID, "run-2", initial)
	require.NoError(t, err)
	require.Equal(t, claimed, again, "same-owner retry must not charge the uncertain request twice")
	initial.OwnerRunID, initial.Revision = claimed.OwnerRunID, claimed.Revision
	third, err := pool.StartTwitterAPISearch(ctx, eventID, workflowID, "run-3", initial)
	require.NoError(t, err)
	require.Equal(t, claimed.UnavailableAttempts, third.UnavailableAttempts)
	require.True(t, claimed.NextRequestAt.Equal(third.NextRequestAt))
	assertTwitterAPIStateSiblings(t, ctx, pool, eventID, 0, 4, "upstream_error")
}

// TestTwitterAPIStateUncertainBurstRecoveryYieldsBeforeNextReservation covers
// a lost final request in a fast burst, not only the first uncertain request.
func TestTwitterAPIStateUncertainBurstRecoveryYieldsBeforeNextReservation(t *testing.T) {
	ctx, pool, eventID, workflowID, initial := setupTwitterAPIState(t, 0, 0)
	for _, test := range []struct {
		name         string
		pageAttempts int
		delay        time.Duration
		remaining    int
	}{
		{name: "first", pageAttempts: 1, delay: time.Second, remaining: 1},
		{name: "second", pageAttempts: 2, delay: 2 * time.Second, remaining: 2},
		{name: "burst_cap", pageAttempts: 3, delay: time.Minute, remaining: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			checklist := workflowID + "-" + test.name
			_, err := pool.Exec(ctx, `INSERT INTO event_downstream_workflows(event_id,workflow_type,workflow_id,metadata)
				SELECT event_id,workflow_type,$3,metadata FROM event_downstream_workflows
				WHERE event_id=$1 AND workflow_type='discovery' AND workflow_id=$2`, eventID, workflowID, checklist)
			require.NoError(t, err)
			state, err := pool.StartTwitterAPISearch(ctx, eventID, checklist, "run-1", initial)
			require.NoError(t, err)
			inFlight := state
			inFlight.Revision++
			inFlight.RequestsMade, inFlight.PageAttempts = test.pageAttempts, test.pageAttempts
			inFlight.RequestInFlight, inFlight.LastRequestRevision = true, state.Revision
			inFlight.Cursor, inFlight.SeenCursors, inFlight.PagesCompleted = "blocked-continuation", []string{""}, 1
			inFlight, err = pool.ReserveTwitterAPIPage(ctx, eventID, checklist, "run-1", state.Revision, inFlight)
			require.NoError(t, err)
			claim := initial
			claim.OwnerRunID, claim.Revision = inFlight.OwnerRunID, inFlight.Revision
			var before, after time.Time
			require.NoError(t, pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&before))
			recovered, err := pool.StartTwitterAPISearch(ctx, eventID, checklist, "run-2", claim)
			require.NoError(t, err)
			require.NoError(t, pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&after))
			require.Equal(t, test.remaining, recovered.PageAttempts)
			require.Equal(t, test.pageAttempts, recovered.RequestsMade)
			require.Equal(t, 1, recovered.UnavailableAttempts)
			require.Zero(t, recovered.CompletedAttempts)
			require.Equal(t, inFlight.MaxRequests, recovered.MaxRequests)
			require.Equal(t, inFlight.EarliestTweetAt, recovered.EarliestTweetAt)
			require.Equal(t, inFlight.DeadlineAt, recovered.DeadlineAt)
			if test.remaining == 0 {
				require.Empty(t, recovered.Cursor)
				require.Empty(t, recovered.SeenCursors)
				require.Zero(t, recovered.PagesCompleted)
			} else {
				require.Equal(t, inFlight.Cursor, recovered.Cursor)
				require.Equal(t, inFlight.SeenCursors, recovered.SeenCursors)
				require.Equal(t, inFlight.PagesCompleted, recovered.PagesCompleted)
			}
			require.False(t, recovered.NextRequestAt.Before(before.Add(test.delay)))
			require.False(t, recovered.NextRequestAt.After(after.Add(test.delay)))
			// Model the next eligible request without sleeping for the full
			// minute. Its page counter must remain within the pinned policy.
			next := recovered
			next.Revision++
			next.RequestsMade++
			next.PageAttempts++
			next.RequestInFlight, next.LastRequestRevision = true, recovered.Revision
			_, err = pool.ReserveTwitterAPIPage(ctx, eventID, checklist, "run-2", recovered.Revision, next)
			require.NoError(t, err)
		})
	}
}

// TestTwitterAPIStateRejectsMutationAndWrongParent keeps policy, timestamps, cumulative counters, and event identity authoritative.
func TestTwitterAPIStateRejectsMutationAndWrongParent(t *testing.T) {
	ctx, pool, eventID, workflowID, initial := setupTwitterAPIState(t, 2, 1)
	state, err := pool.StartTwitterAPISearch(ctx, eventID, workflowID, "run-1", initial)
	require.NoError(t, err)
	for name, mutate := range map[string]func(*discoverycontract.TwitterAPISearchState){
		"query":   func(s *discoverycontract.TwitterAPISearchState) { s.Query += " changed" },
		"account": func(s *discoverycontract.TwitterAPISearchState) { s.AccountID = strings.Repeat("b", 64) },
		"future_floor": func(s *discoverycontract.TwitterAPISearchState) {
			s.EarliestTweetAt = s.EarliestTweetAt.Add(24 * time.Hour)
		},
		"past_floor": func(s *discoverycontract.TwitterAPISearchState) {
			s.EarliestTweetAt = s.EarliestTweetAt.Add(-time.Second)
		},
		"policy":       func(s *discoverycontract.TwitterAPISearchState) { s.Policy.MaxPages++ },
		"budget":       func(s *discoverycontract.TwitterAPISearchState) { s.MaxRequests++ },
		"deadline":     func(s *discoverycontract.TwitterAPISearchState) { s.DeadlineAt = s.DeadlineAt.Add(time.Minute) },
		"completed":    func(s *discoverycontract.TwitterAPISearchState) { s.CompletedAttempts-- },
		"unavailable":  func(s *discoverycontract.TwitterAPISearchState) { s.UnavailableAttempts-- },
		"wrong_parent": func(s *discoverycontract.TwitterAPISearchState) { s.Receipt = twitterAPIStateReceipt(uuid.New(), *s) },
	} {
		t.Run(name, func(t *testing.T) {
			next := state
			next.Revision++
			mutate(&next)
			_, err := pool.SaveTwitterAPISearch(ctx, eventID, workflowID, "run-1", state.Revision, next)
			require.Error(t, err)
		})
	}
	equivalent := state
	equivalent.Revision++
	equivalent.EarliestTweetAt = equivalent.EarliestTweetAt.In(time.FixedZone("same-instant", 3*60*60))
	_, err = pool.SaveTwitterAPISearch(ctx, eventID, workflowID, "run-1", state.Revision, equivalent)
	require.NoError(t, err, "the same boundary instant is not a policy change")
}

// TestTwitterAPIStateMissingCompletedAndExhaustedRows distinguishes inspection from permission to resume production.
func TestTwitterAPIStateMissingCompletedAndExhaustedRows(t *testing.T) {
	ctx, pool, eventID, workflowID, initial := setupTwitterAPIState(t, 5, 4)
	_, err := pool.LoadTwitterAPISearch(ctx, eventID, "missing")
	require.ErrorIs(t, err, event.ErrDownstreamWorkflowNotFound)
	_, err = pool.StartTwitterAPISearch(ctx, eventID, "missing", "run-1", initial)
	require.ErrorIs(t, err, event.ErrDownstreamWorkflowNotFound)
	state, err := pool.StartTwitterAPISearch(ctx, eventID, workflowID, "run-1", initial)
	require.NoError(t, err)
	require.True(t, state.Stopped)
	require.Equal(t, 1, state.MaxRequests)
	require.True(t, state.DeadlineAt.IsZero(), "zero-duration storage fixtures do not gain an invented deadline")
	next := state
	next.Revision++
	_, err = pool.SaveTwitterAPISearch(ctx, eventID, "missing", "run-1", state.Revision, next)
	require.ErrorIs(t, err, event.ErrDownstreamWorkflowNotFound)
	_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET completed_at=clock_timestamp() WHERE event_id=$1`, eventID)
	require.NoError(t, err)
	loaded, err := pool.LoadTwitterAPISearch(ctx, eventID, workflowID)
	require.NoError(t, err)
	require.Equal(t, state, *loaded)
	_, err = pool.StartTwitterAPISearch(ctx, eventID, workflowID, "run-2", initial)
	require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
	_, err = pool.SaveTwitterAPISearch(ctx, eventID, workflowID, "run-1", state.Revision, next)
	require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
}

// TestTwitterAPIStateValidatesStoredShapeAndExistingFloor rejects corrupt JSON instead of silently resetting a lane.
func TestTwitterAPIStateValidatesStoredShapeAndExistingFloor(t *testing.T) {
	ctx, pool, eventID, workflowID, initial := setupTwitterAPIState(t, 0, 0)
	wrongFloor := initial
	wrongFloor.EarliestTweetAt = initial.EarliestTweetAt.Add(time.Second)
	_, err := pool.StartTwitterAPISearch(ctx, eventID, workflowID, "run-1", wrongFloor)
	require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
	for _, malformed := range []string{`null`, `{}`, `{"version":99}`} {
		_, err := pool.Exec(ctx, `UPDATE event_downstream_workflows
			SET metadata=jsonb_set(metadata,'{sources,twitterapi}',$2::jsonb) WHERE event_id=$1`, eventID, malformed)
		require.NoError(t, err)
		loaded, err := pool.LoadTwitterAPISearch(ctx, eventID, workflowID)
		require.Error(t, err)
		require.Nil(t, loaded)
	}
	// A supplied boundary is already owned by fixed-window initialization;
	// this repository must not introduce a new future-time restriction.
	initial.EarliestTweetAt = time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
	window, err := json.Marshal(map[string]any{"earliest_tweet_at": initial.EarliestTweetAt, "allow_seen_stop": false})
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows
		SET metadata=jsonb_set(metadata #- '{sources,twitterapi}','{search_window}',$2::jsonb) WHERE event_id=$1`, eventID, window)
	require.NoError(t, err)
	_, err = pool.StartTwitterAPISearch(ctx, eventID, workflowID, "run-1", initial)
	require.NoError(t, err)
}

// twitterAPIStateReceipt provides one sanitized canonical candidate without a media locator.
func twitterAPIStateReceipt(eventID uuid.UUID, state discoverycontract.TwitterAPISearchState) *discoverycontract.TwitterAPIPageReceipt {
	id := "1234567890123456789"
	page := discoverycontract.TwitterTweetURL(id)
	return &discoverycontract.TwitterAPIPageReceipt{
		Candidates: []discoverycontract.CandidateEvidence{{
			EventID: eventID, FixtureID: 97123, SearchAttempt: state.CompletedAttempts + 1,
			Query: state.Query, TweetURL: page, TweetText: "goal", VideoPageURL: page,
		}},
		VideoTweetIDs: []string{id}, TweetsParsed: 20, HasNextPage: true,
		NextCursor: "cursor-three", ReceivedAt: time.Date(2026, 11, 22, 20, 5, 0, 0, time.UTC),
	}
}

// assertTwitterAPIStateSiblings verifies root mirrors and opaque ESPN/other metadata survive every checkpoint.
func assertTwitterAPIStateSiblings(t *testing.T, ctx context.Context, pool *pg.Pool, eventID uuid.UUID, completed, unavailable int, searchState string) {
	t.Helper()
	var raw []byte
	require.NoError(t, pool.QueryRow(ctx, `SELECT metadata FROM event_downstream_workflows WHERE event_id=$1`, eventID).Scan(&raw))
	var root map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &root))
	require.JSONEq(t, `{"retain":true}`, string(root["unrelated"]))
	var sources map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(root["sources"], &sources))
	require.JSONEq(t, `{"polls_completed":3,"private_shape":["retain"]}`, string(sources["espn"]))
	var gotCompleted, gotUnavailable int
	var gotState string
	require.NoError(t, json.Unmarshal(root["attempts_completed"], &gotCompleted))
	require.NoError(t, json.Unmarshal(root["unavailable_attempts"], &gotUnavailable))
	require.NoError(t, json.Unmarshal(root["last_search_state"], &gotState))
	require.Equal(t, completed, gotCompleted)
	require.Equal(t, unavailable, gotUnavailable)
	require.Equal(t, searchState, gotState)
}
