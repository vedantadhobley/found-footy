// Live receipt tests distinguish bounded enumeration evidence from independent candidate eligibility.
package discovery

import (
	"math"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/infra/twitterapi"
)

// twitterLiveUnitState freezes a real policy without introducing an alternative production clock.
func twitterLiveUnitState(t *testing.T) discoverycontract.TwitterLiveSearchState {
	t.Helper()
	started := time.Date(2026, 11, 26, 20, 0, 0, 0, time.UTC)
	state, err := discoverycontract.NewTwitterLiveSearch(strings.Repeat("a", 64), "player filter:videos", started.Add(-3*time.Minute), started,
		discoverycontract.DefaultTwitterLivePolicy(100*time.Millisecond, 35*time.Second))
	require.NoError(t, err)
	state.OwnerRunID = "run"
	_, err = state.Prepare(started)
	require.NoError(t, err)
	return state
}

// TestTwitterLiveReceiptHalfOpenBoundsRetainValidIntake rejects false completeness without discarding valid footage.
func TestTwitterLiveReceiptHalfOpenBoundsRetainValidIntake(t *testing.T) {
	state := twitterLiveUnitState(t)
	window := state.ActiveWindow()
	page := twitterapi.Page{RawReturnedCount: 4, Tweets: []twitterapi.Tweet{
		{ID: "1790000000000000001", CreatedAt: window.Lower, HasVideo: true},
		{ID: "1790000000000000002", CreatedAt: window.Upper.Add(-time.Nanosecond), HasVideo: true},
		{ID: "1790000000000000003", CreatedAt: window.Upper, HasVideo: true},
		{ID: "1790000000000000004", CreatedAt: window.Lower.Add(-time.Nanosecond), HasVideo: true},
	}}
	eventID := uuid.New()
	receipt, err := twitterLiveReceipt(page, state, eventID, 42, window.Upper)
	require.NoError(t, err)
	require.False(t, receipt.BoundsValid)
	require.False(t, receipt.Page.ReachedFloor)
	require.Len(t, receipt.Witnesses, 4)
	require.Equal(t, 4, receipt.RawReturnedCount)
	require.Len(t, receipt.Page.Candidates, 2)
	for _, candidate := range receipt.Page.Candidates {
		require.Equal(t, eventID, candidate.EventID)
		require.EqualValues(t, 42, candidate.FixtureID)
		require.Equal(t, window.Ordinal, candidate.SearchAttempt)
		require.Equal(t, window.Query, candidate.Query)
	}
}

// TestTwitterLiveReceiptUnorderedAndNonvideoDoNotInventStops retains complete query evidence independent of video ownership.
func TestTwitterLiveReceiptUnorderedAndNonvideoDoNotInventStops(t *testing.T) {
	state := twitterLiveUnitState(t)
	window := state.ActiveWindow()
	page := twitterapi.Page{RawReturnedCount: 5, Tweets: []twitterapi.Tweet{
		{ID: "1790000000000000001", CreatedAt: window.Lower.Add(time.Second), HasVideo: true},
		{ID: "1790000000000000002", CreatedAt: window.Lower.Add(2 * time.Second)},
	}}
	receipt, err := twitterLiveReceipt(page, state, uuid.New(), 42, window.Upper)
	require.NoError(t, err)
	require.True(t, receipt.BoundsValid)
	require.True(t, receipt.Page.Unordered)
	require.False(t, receipt.Page.ReachedFloor)
	require.Len(t, receipt.Page.Candidates, 1)
	require.Len(t, receipt.Witnesses, 2)
	require.Equal(t, 5, receipt.RawReturnedCount, "merged raw results remain separate cost evidence")
}

// TestTwitterLiveReceiptOriginalFractionalFloorSurvivesWireRounding excludes posts before the original eligibility instant.
func TestTwitterLiveReceiptOriginalFractionalFloorSurvivesWireRounding(t *testing.T) {
	state := twitterLiveUnitState(t)
	state.EarliestTweetAt = state.EarliestTweetAt.Add(500 * time.Millisecond)
	window := state.ActiveWindow()
	receipt, err := twitterLiveReceipt(twitterapi.Page{Tweets: []twitterapi.Tweet{
		{ID: "1790000000000000001", CreatedAt: window.Lower, HasVideo: true},
		{ID: "1790000000000000002", CreatedAt: state.EarliestTweetAt, HasVideo: true},
	}}, state, uuid.New(), 42, window.Upper)
	require.NoError(t, err)
	require.True(t, receipt.BoundsValid, "rounded wire range includes the first partial second")
	require.Len(t, receipt.Page.Candidates, 1)
	require.Equal(t, "1790000000000000002", discoverycontract.TwitterTweetID(receipt.Page.Candidates[0].TweetURL))
}

// TestTwitterLiveReceiptMalformedAndCursorFailuresAreNotExhaustion protects the old parser's safety boundaries.
func TestTwitterLiveReceiptMalformedAndCursorFailuresAreNotExhaustion(t *testing.T) {
	state := twitterLiveUnitState(t)
	window := state.ActiveWindow()
	tweet := twitterapi.Tweet{ID: "1790000000000000001", CreatedAt: window.Lower.Add(time.Second), HasVideo: true}
	for _, tc := range []struct {
		name string
		page twitterapi.Page
	}{
		{"empty_continuation", twitterapi.Page{HasNextPage: true, NextCursor: "next"}},
		{"invalid_count", twitterapi.Page{RawReturnedCount: 101}},
		{"invalid_duration", twitterapi.Page{Tweets: []twitterapi.Tweet{{ID: tweet.ID, CreatedAt: tweet.CreatedAt, DurationSeconds: math.NaN()}}}},
		{"invalid_id", twitterapi.Page{Tweets: []twitterapi.Tweet{{ID: "123", CreatedAt: tweet.CreatedAt}}}},
		{"invalid_cursor", twitterapi.Page{Tweets: []twitterapi.Tweet{tweet}, HasNextPage: true, NextCursor: "bad\n"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := twitterLiveReceipt(tc.page, state, uuid.New(), 42, window.Upper)
			require.Error(t, err)
		})
	}
	window.Cursor = "current"
	window.SeenCursorHashes = []string{discoverycontract.TwitterLiveCursorHash(""), discoverycontract.TwitterLiveCursorHash("previous")}
	for _, cursor := range []string{"current", "previous"} {
		_, err := twitterLiveReceipt(twitterapi.Page{Tweets: []twitterapi.Tweet{tweet}, HasNextPage: true, NextCursor: cursor}, state, uuid.New(), 42, window.Upper)
		require.Error(t, err)
	}
}

// TestTwitterLiveReceiptTextBoundKeepsEveryCandidate prevents text and cursor metadata from exhausting Temporal payload limits.
func TestTwitterLiveReceiptTextBoundKeepsEveryCandidate(t *testing.T) {
	state := twitterLiveUnitState(t)
	window := state.ActiveWindow()
	text := strings.Repeat("⚽", 6000) + string([]byte{0xff})
	receipt, err := twitterLiveReceipt(twitterapi.Page{Tweets: []twitterapi.Tweet{
		{ID: "1790000000000000001", CreatedAt: window.Lower.Add(time.Second), Text: text, HasVideo: true},
	}}, state, uuid.New(), 42, window.Upper)
	require.NoError(t, err)
	require.Len(t, receipt.Page.Candidates, 1)
	require.LessOrEqual(t, len(receipt.Page.Candidates[0].TweetText), twitterLiveTweetTextLimit)
	require.True(t, utf8.ValidString(receipt.Page.Candidates[0].TweetText))
	require.True(t, utf8.ValidString(twitterLiveText(string([]byte{0xff}))))
	require.Equal(t, "short", twitterLiveText("short"))
	require.Greater(t, len(twitterAPIText(text)), twitterLiveTweetTextLimit, "legacy v1 provenance bound remains unchanged")
}
