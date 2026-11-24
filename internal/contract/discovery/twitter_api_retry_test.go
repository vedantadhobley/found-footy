// Unavailable page yields preserve cumulative ownership while bounding continuation starvation.
package discovery_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// TestTwitterAPIUnavailableYieldRetainsOnlyWithinBurst checks the exact fields
// permitted to change; request allowance, logical attempts and lifetime stay spent.
func TestTwitterAPIUnavailableYieldRetainsOnlyWithinBurst(t *testing.T) {
	for _, pageAttempts := range []int{1, 2, 3} {
		state := twitterContractState()
		state.PageAttempts = pageAttempts
		state.CompletedAttempts, state.UnavailableAttempts, state.RequestsMade = 4, 5, 12
		state.Cursor, state.SeenCursors, state.PagesCompleted = "blocked-page", []string{"", "first-page"}, 2
		state.AllowSeenStop = true
		state.DeadlineAt = state.EarliestTweetAt.Add(time.Hour)
		state.NextRequestAt = state.EarliestTweetAt.Add(time.Minute)
		state.LastRequestRevision, state.LastAcknowledgedRevision = 1, 1
		state.LastErrorClass, state.RequestInFlight, state.Stopped = "upstream_error", true, true
		before := state
		delay := state.YieldUnavailablePage()
		want := before
		want.AllowSeenStop = false
		if pageAttempts < state.Policy.MaxPageAttempts {
			require.Equal(t, time.Duration(1<<(pageAttempts-1))*time.Second, delay)
		} else {
			require.Equal(t, state.Policy.AttemptSpacing, delay)
			want.Cursor, want.SeenCursors, want.PagesCompleted, want.PageAttempts = "", nil, 0, 0
		}
		require.Equal(t, want, state, "yield cannot alter counters, receipt, owner, immutable bounds or timestamps")
	}
}

// TestTwitterAPIUnavailableYieldPendingReceiptIsExactNoOp protects a paid
// successful page even if an inappropriate failure path invokes the helper.
func TestTwitterAPIUnavailableYieldPendingReceiptIsExactNoOp(t *testing.T) {
	state := twitterContractState()
	state.PageAttempts = state.Policy.MaxPageAttempts
	state.Cursor, state.SeenCursors, state.PagesCompleted = "paid-page", []string{""}, 1
	state.AllowSeenStop = true
	state.Receipt = &discovery.TwitterAPIPageReceipt{ReceivedAt: state.EarliestTweetAt, HasNextPage: true, NextCursor: "next-page"}
	before := state
	require.Zero(t, state.YieldUnavailablePage())
	require.Equal(t, before, state)
	require.Same(t, before.Receipt, state.Receipt)
}

// TestTwitterAPIUnavailableYieldCapsExponentialDelay avoids duration overflow
// and cannot delay an ordinary retry beyond the already-pinned scan cadence.
func TestTwitterAPIUnavailableYieldCapsExponentialDelay(t *testing.T) {
	state := twitterContractState()
	state.PageAttempts = 2
	state.Policy.AttemptSpacing = 1500 * time.Millisecond
	require.Equal(t, state.Policy.AttemptSpacing, state.YieldUnavailablePage())
	// Synthetic future burst limits exercise overflow protection; production
	// still permits at most three page attempts and preserves that policy.
	state.Policy.AttemptSpacing = time.Duration(1<<63 - 1)
	state.Policy.MaxPageAttempts = 65
	state.PageAttempts = 64
	require.Equal(t, state.Policy.AttemptSpacing, state.YieldUnavailablePage())
}

// TestTwitterAPIUnavailableYieldIgnoresAccountPacing separates faster paid
// admission from recovery delays without changing the stored operation policy.
func TestTwitterAPIUnavailableYieldIgnoresAccountPacing(t *testing.T) {
	for _, interval := range []time.Duration{100 * time.Millisecond, 6 * time.Second, 40 * time.Second} {
		t.Run(interval.String(), func(t *testing.T) {
			for _, attempts := range []int{1, 2} {
				state := twitterContractState()
				state.Policy.RequestInterval = interval
				state.PageAttempts = attempts
				before := state
				require.Equal(t, time.Second*time.Duration(1<<(attempts-1)), state.YieldUnavailablePage())
				require.Equal(t, before, state, "retry backoff must not rewrite durable pacing or accounting")
			}
		})
	}
}
