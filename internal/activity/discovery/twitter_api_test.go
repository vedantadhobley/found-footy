// Pure API-search transition tests protect fixed floors, bounded evidence and retry classification.
package discovery

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/infra/twitterapi"
)

// twitterAPIUnitState supplies the same pinned bounds used by the real-PG
// activity tests without creating an artificial database implementation.
func twitterAPIUnitState() discoverycontract.TwitterAPISearchState {
	return discoverycontract.TwitterAPISearchState{
		Version: 1, Revision: 1, OwnerRunID: "run", AccountID: strings.Repeat("a", 64),
		Query: "player filter:videos", QueryType: "Latest", MaxRequests: 165,
		EarliestTweetAt: time.Date(2026, 11, 22, 20, 0, 0, 0, time.UTC),
		Policy: discoverycontract.TwitterAPISearchPolicy{
			MaxAttempts: 15, MaxUnavailableAttempts: 15, MaxPages: 10, MaxPageAttempts: 3,
			AttemptSpacing: time.Minute, RequestInterval: 6 * time.Second, RequestTimeout: 35 * time.Second,
		},
	}
}

// TestTwitterAPIReceiptAllOldFloorDoesNotTrustFirstOldPost retains a later
// eligible tweet on an unordered page and includes nonvideo chronology.
func TestTwitterAPIReceiptAllOldFloorDoesNotTrustFirstOldPost(t *testing.T) {
	state := twitterAPIUnitState()
	old := state.EarliestTweetAt.Add(-time.Second)
	newer := state.EarliestTweetAt.Add(time.Second)
	for _, tc := range []struct {
		name      string
		times     []time.Time
		wantFloor bool
		unordered bool
		wantClips int
	}{
		{"first_old_then_new", []time.Time{old, newer}, false, true, 1},
		{"new_then_old", []time.Time{newer, old}, false, false, 1},
		{"all_old", []time.Time{old, old.Add(-time.Second)}, true, false, 0},
		{"all_old_reordered", []time.Time{old.Add(-time.Second), old}, false, true, 0},
		{"exact_floor", []time.Time{state.EarliestTweetAt}, false, false, 1},
		{"empty", nil, false, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := twitterapi.Page{}
			for i, created := range tc.times {
				page.Tweets = append(page.Tweets, twitterapi.Tweet{
					ID: []string{"1790000000000000001", "1790000000000000002"}[i], CreatedAt: created, HasVideo: true,
				})
			}
			r, err := twitterAPIReceipt(page, state, uuid.New(), 1, newer.Add(time.Minute))
			require.NoError(t, err)
			require.Equal(t, tc.wantFloor, r.ReachedFloor)
			require.Equal(t, tc.unordered, r.Unordered)
			require.Len(t, r.Candidates, tc.wantClips)
			require.Equal(t, len(page.Tweets), r.TweetsParsed)
		})
	}
	page := twitterapi.Page{Tweets: []twitterapi.Tweet{
		{ID: "1790000000000000001", CreatedAt: old, HasVideo: true},
		{ID: "1790000000000000002", CreatedAt: newer},
	}}
	r, err := twitterAPIReceipt(page, state, uuid.New(), 1, newer)
	require.NoError(t, err)
	require.False(t, r.ReachedFloor, "a newer nonvideo post still prevents an all-old boundary")
	require.Empty(t, r.Candidates)
}

// TestTwitterAPIReceiptCanonicalEvidenceAndUTF8 excludes signed locators,
// bounds text on a rune boundary and attributes the current logical cycle.
func TestTwitterAPIReceiptCanonicalEvidenceAndUTF8(t *testing.T) {
	state := twitterAPIUnitState()
	state.CompletedAttempts = 4
	eventID := uuid.New()
	text := strings.Repeat("⚽", 6000) + string([]byte{0xff})
	tweet := twitterapi.Tweet{ID: "1790000000000000001", Text: text, CreatedAt: state.EarliestTweetAt, HasVideo: true, DurationSeconds: 12.5}
	tweet.MP4 = "https://video.twimg.com/amplify_video/123/vid/avc1/1280x720/test.mp4?signature=PRIVATE"
	r, err := twitterAPIReceipt(twitterapi.Page{Tweets: []twitterapi.Tweet{tweet, tweet}}, state, eventID, 42, state.EarliestTweetAt.Add(time.Minute))
	require.NoError(t, err)
	require.Len(t, r.Candidates, 1)
	require.Len(t, r.VideoTweetIDs, 1)
	candidate := r.Candidates[0]
	require.Equal(t, eventID, candidate.EventID)
	require.EqualValues(t, 42, candidate.FixtureID)
	require.Equal(t, 5, candidate.SearchAttempt)
	require.Equal(t, state.Query, candidate.Query)
	require.Equal(t, "https://x.com/i/status/1790000000000000001", candidate.TweetURL)
	require.Equal(t, candidate.TweetURL, candidate.VideoPageURL)
	require.Nil(t, candidate.Reference)
	require.LessOrEqual(t, len(candidate.TweetText), 16384)
	require.True(t, utf8.ValidString(candidate.TweetText))
	require.True(t, utf8.ValidString(twitterAPIText(string([]byte{0xff}))))
	tweet.MP4 = "https://video.twimg.com/amplify_video/123/vid/avc1/1280x720/test.mp4?tag=12"
	r, err = twitterAPIReceipt(twitterapi.Page{Tweets: []twitterapi.Tweet{tweet}}, state, eventID, 42, state.EarliestTweetAt.Add(time.Minute))
	require.NoError(t, err)
	require.Len(t, r.Candidates, 1)
	require.Equal(t, candidate.TweetURL, r.Candidates[0].TweetURL)
	require.Equal(t, tweet.MP4, r.Candidates[0].VideoPageURL)
	require.True(t, r.Candidates[0].ValidTwitterAPIItem())
}

// TestTwitterAPIFailureBurstYieldsWithoutResettingBudgets keeps the third
// physical failure on the ordinary cadence while preserving global accounting.
func TestTwitterAPIFailureBurstYieldsWithoutResettingBudgets(t *testing.T) {
	state := twitterAPIUnitState()
	state.Cursor = "same-cursor"
	state.PagesCompleted = 2
	state.SeenCursors = []string{"", "older-page"}
	state.AllowSeenStop = true
	now := state.EarliestTweetAt
	for attempt, delay := range []time.Duration{time.Second, 2 * time.Second, time.Minute} {
		state.PageAttempts++
		state.RequestsMade++
		state.RequestInFlight = true
		state = twitterAPIFailedState(state, "upstream_error", true, now)
		require.Equal(t, attempt+1, state.UnavailableAttempts)
		require.Equal(t, attempt+1, state.RequestsMade)
		if attempt < 2 {
			require.Equal(t, "same-cursor", state.Cursor)
			require.Equal(t, 2, state.PagesCompleted)
			require.Equal(t, []string{"", "older-page"}, state.SeenCursors)
		} else {
			require.Empty(t, state.Cursor)
			require.Zero(t, state.PagesCompleted)
			require.Empty(t, state.SeenCursors)
		}
		require.Equal(t, now.Add(delay), state.NextRequestAt)
		require.False(t, state.AllowSeenStop)
		require.False(t, state.RequestInFlight)
		require.False(t, state.Stopped)
	}
	require.Zero(t, state.PageAttempts)
	state.Policy.MaxUnavailableAttempts = 4
	state.PageAttempts = 1
	state.RequestsMade++
	state = twitterAPIFailedState(state, "upstream_error", true, now)
	require.True(t, state.Stopped)
	require.Equal(t, 4, state.UnavailableAttempts)
	require.Zero(t, state.CompletedAttempts)
}

// TestTwitterAPIFailedStateCannotDiscardCommittedReceipt makes a pending paid
// result dominate failure accounting, including an exhausted retry burst.
func TestTwitterAPIFailedStateCannotDiscardCommittedReceipt(t *testing.T) {
	state := twitterAPIUnitState()
	state.PageAttempts = state.Policy.MaxPageAttempts
	state.Cursor = "retained-receipt-cursor"
	state.Receipt = &discoverycontract.TwitterAPIPageReceipt{ReceivedAt: state.EarliestTweetAt}
	require.Equal(t, state, twitterAPIFailedState(state, "uncertain_request", true, state.EarliestTweetAt))
}

// TestTwitterAPIFailureClassificationBoundsPrivateErrors rejects arbitrary
// provider classes and prevents permanent failures from opting into retries.
func TestTwitterAPIFailureClassificationBoundsPrivateErrors(t *testing.T) {
	for _, tc := range []struct {
		err       error
		class     string
		retryable bool
	}{
		{errors.New("PRIVATE_BODY"), "transport_error", true},
		{&twitterapi.APIError{Class: "PRIVATE_CLASS", Retryable: true}, "transport_error", true},
		{&twitterapi.APIError{Class: twitterapi.ClassUnauthorized, Retryable: true}, "unauthorized", false},
		{&twitterapi.APIError{Class: twitterapi.ClassCreditsExhausted}, "credits_exhausted", false},
		{&twitterapi.APIError{Class: twitterapi.ClassInvalidRequest}, "invalid_request", false},
		{&twitterapi.APIError{Class: twitterapi.ClassRateLimited, Retryable: true}, "rate_limited", true},
	} {
		class, retryable := twitterAPIFailureClass(tc.err)
		require.Equal(t, tc.class, class)
		require.Equal(t, tc.retryable, retryable)
		require.NotContains(t, class, "PRIVATE")
	}
}

// TestTwitterAPIReceiptRejectsCursorLoops prevents a successful HTTP status
// from advancing an invalid current/history cursor or consuming a usable cycle.
func TestTwitterAPIReceiptRejectsCursorLoops(t *testing.T) {
	state := twitterAPIUnitState()
	state.Cursor = "current"
	state.SeenCursors = []string{"", "previous"}
	for _, cursor := range []string{"", "current", "previous", "bad\x00cursor", strings.Repeat("a", 8193)} {
		page := twitterapi.Page{HasNextPage: true, NextCursor: cursor, Tweets: []twitterapi.Tweet{
			{ID: "1790000000000000001", CreatedAt: state.EarliestTweetAt, HasVideo: true},
		}}
		_, err := twitterAPIReceipt(page, state, uuid.New(), 1, state.EarliestTweetAt)
		require.Error(t, err)
	}
}
