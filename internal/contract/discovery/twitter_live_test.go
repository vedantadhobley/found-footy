// Live-search regressions cover frozen geometry, prompt scheduling, bounded recovery and receipt ownership.
package discovery_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// liveContractState creates the accepted default without credentials or external requests.
func liveContractState(t *testing.T) discovery.TwitterLiveSearchState {
	t.Helper()
	started := time.Date(2026, 11, 26, 12, 0, 0, 123000000, time.UTC)
	s, err := discovery.NewTwitterLiveSearch(strings.Repeat("a", 64), "goal filter:videos", started.Add(-3*time.Minute), started,
		discovery.DefaultTwitterLivePolicy(100*time.Millisecond, 35*time.Second))
	require.NoError(t, err)
	s.OwnerRunID = "run"
	require.NoError(t, s.Validate())
	return s
}

// reserveLivePage mirrors the fenced caller's revision ordering, not HTTP behavior.
func reserveLivePage(t *testing.T, s *discovery.TwitterLiveSearchState, now time.Time) {
	t.Helper()
	previous := s.Clone()
	require.NoError(t, s.Reserve(now))
	s.Revision++
	require.NoError(t, s.Validate())
	require.True(t, discovery.MonotonicTwitterLiveState(previous, *s))
}

// receiveLivePage creates a complete timestamp-witness receipt for one owned page.
func receiveLivePage(t *testing.T, s *discovery.TwitterLiveSearchState, now time.Time, hasNext bool, cursor string) {
	t.Helper()
	previous := s.Clone()
	w := s.ActiveWindow()
	id := "2125710924069896626"
	url := discovery.TwitterTweetURL(id)
	s.RequestInFlight = false
	s.LastErrorClass = ""
	s.Receipt = &discovery.TwitterLivePageReceipt{
		WindowOrdinal: w.Ordinal, BoundsValid: true, RawReturnedCount: 1,
		Witnesses: []discovery.TwitterLiveTweetWitness{{ID: id, CreatedAt: w.Upper.Add(-time.Second)}},
		Page: discovery.TwitterAPIPageReceipt{ReceivedAt: now, TweetsParsed: 1, HasNextPage: hasNext, NextCursor: cursor,
			VideoTweetIDs: []string{id}, Candidates: []discovery.CandidateEvidence{{EventID: uuid.New(), FixtureID: 42,
				SearchAttempt: w.Ordinal, Query: w.Query, TweetURL: url, VideoPageURL: url}}},
	}
	s.Revision++
	require.NoError(t, s.Validate())
	require.True(t, discovery.MonotonicTwitterLiveState(previous, *s))
}

// acknowledgeLivePage verifies both the pure transition and its durable next revision.
func acknowledgeLivePage(t *testing.T, s *discovery.TwitterLiveSearchState, now time.Time) {
	t.Helper()
	previous := s.Clone()
	require.NoError(t, s.Acknowledge(now))
	s.Revision++
	require.NoError(t, s.Validate())
	require.True(t, discovery.MonotonicTwitterLiveState(previous, *s))
}

// TestTwitterLiveFrozenGeometry retains the pre-event floor and explicit half-open Unix-second ranges.
func TestTwitterLiveFrozenGeometry(t *testing.T) {
	s := liveContractState(t)
	require.Len(t, s.Windows, 17)
	require.Equal(t, s.EarliestTweetAt.Truncate(time.Second), s.Windows[0].Lower)
	require.Equal(t, s.StartedAt.Truncate(time.Second), s.Windows[0].Upper)
	require.Equal(t, s.Windows[1].Upper.Add(-2*time.Minute), s.Windows[1].Lower)
	require.Equal(t, s.StartedAt.Add(15*time.Minute), s.Windows[15].DueAt)
	catchup := s.Windows[16]
	require.True(t, catchup.Catchup)
	require.Equal(t, s.StartedAt.Add(18*time.Minute), catchup.DueAt)
	require.Equal(t, s.Windows[0].Lower, catchup.Lower)
	require.Equal(t, s.StartedAt.Add(20*time.Minute), s.DeadlineAt)
	for i, w := range s.Windows {
		require.Equal(t, i+1, w.Ordinal)
		require.Contains(t, w.Query, " since_time:")
		require.Contains(t, w.Query, " until_time:")
	}
	_, err := discovery.TwitterLiveQuery(strings.Repeat("x", 500), s.Windows[0].Lower, s.Windows[0].Upper)
	require.Error(t, err)
	_, err = discovery.TwitterLiveQuery("goal since_time:1", s.Windows[0].Lower, s.Windows[0].Upper)
	require.Error(t, err)
}

// TestTwitterLiveFreshHeadsPreemptPartialWindows preserves old cursors instead of replaying their paid prefixes.
func TestTwitterLiveFreshHeadsPreemptPartialWindows(t *testing.T) {
	s := liveContractState(t)
	now := s.StartedAt
	deferUntil, err := s.Prepare(now)
	require.NoError(t, err)
	require.True(t, deferUntil.IsZero())
	reserveLivePage(t, &s, now)
	receiveLivePage(t, &s, now.Add(time.Second), true, "cursor-a")
	acknowledgeLivePage(t, &s, now.Add(time.Second))
	deferUntil, err = s.Prepare(now.Add(time.Minute))
	require.NoError(t, err)
	require.True(t, deferUntil.IsZero())
	require.Equal(t, 2, s.ActiveOrdinal)
	require.Equal(t, "cursor-a", s.Windows[0].Cursor)
	reserveLivePage(t, &s, now.Add(time.Minute))
	receiveLivePage(t, &s, now.Add(time.Minute+time.Second), false, "")
	acknowledgeLivePage(t, &s, now.Add(time.Minute+time.Second))
	_, err = s.Prepare(now.Add(time.Minute + 2*time.Second))
	require.NoError(t, err)
	require.Equal(t, 1, s.ActiveOrdinal)
	require.Equal(t, "cursor-a", s.ActiveWindow().Cursor)
}

// TestTwitterLiveMissedTicksDoNotBurst explicitly records skipped opportunities while requesting the latest head.
func TestTwitterLiveMissedTicksDoNotBurst(t *testing.T) {
	s := liveContractState(t)
	_, err := s.Prepare(s.StartedAt.Add(5 * time.Minute))
	require.NoError(t, err)
	require.Equal(t, 6, s.ActiveOrdinal)
	for _, w := range s.Windows[:5] {
		require.Equal(t, discovery.TwitterLiveWindowMissed, w.Status)
		require.Zero(t, w.RequestsMade)
	}
	require.NoError(t, s.Validate())
}

// TestTwitterLiveFailureBurstsPreserveCursor permits fresh heads while an older window cools down.
func TestTwitterLiveFailureBurstsPreserveCursor(t *testing.T) {
	s := liveContractState(t)
	now := s.StartedAt
	_, err := s.Prepare(now)
	require.NoError(t, err)
	reserveLivePage(t, &s, now)
	receiveLivePage(t, &s, now, true, "saved")
	acknowledgeLivePage(t, &s, now)
	for i := 0; i < 3; i++ {
		now = now.Add(3 * time.Second)
		reserveLivePage(t, &s, now)
		previous := s.Clone()
		s.RecordFailure("upstream", true, now)
		s.Revision++
		require.NoError(t, s.Validate())
		require.True(t, discovery.MonotonicTwitterLiveState(previous, s))
	}
	require.Equal(t, "saved", s.ActiveWindow().Cursor)
	require.Zero(t, s.ActiveWindow().PageAttempts)
	require.Equal(t, now.Add(time.Minute), s.ActiveWindow().RetryAt)
	require.Equal(t, 3, s.UnavailableAttempts)
	_, err = s.Prepare(s.StartedAt.Add(time.Minute))
	require.NoError(t, err)
	require.Equal(t, 2, s.ActiveOrdinal)
}

// TestTwitterLiveBudgetReservesFutureFirstPages prevents an early continuation from exhausting every later opportunity.
func TestTwitterLiveBudgetReservesFutureFirstPages(t *testing.T) {
	s := liveContractState(t)
	s.Policy.MaxRequests = 17
	_, err := s.Prepare(s.StartedAt)
	require.NoError(t, err)
	reserveLivePage(t, &s, s.StartedAt)
	receiveLivePage(t, &s, s.StartedAt, true, "next")
	acknowledgeLivePage(t, &s, s.StartedAt)
	until, err := s.Prepare(s.StartedAt.Add(time.Second))
	require.NoError(t, err)
	require.Equal(t, s.StartedAt.Add(time.Minute), until)
	require.Zero(t, s.ActiveOrdinal)
}

// TestTwitterLiveCatchupCanExceedOrdinaryPageCap uses only the remaining total allowance, never a fresh catch-up budget.
func TestTwitterLiveCatchupCanExceedOrdinaryPageCap(t *testing.T) {
	s := liveContractState(t)
	now := s.StartedAt.Add(18 * time.Minute)
	for i := 0; i < 11; i++ {
		_, err := s.Prepare(now)
		require.NoError(t, err)
		require.Equal(t, 17, s.ActiveOrdinal)
		reserveLivePage(t, &s, now)
		receiveLivePage(t, &s, now, true, "cursor-"+strings.Repeat("x", i+1))
		acknowledgeLivePage(t, &s, now)
	}
	require.Equal(t, 11, s.ActiveWindow().PagesCompleted)
	require.Equal(t, discovery.TwitterLiveWindowPending, s.ActiveWindow().Status)
	reserveLivePage(t, &s, now)
	receiveLivePage(t, &s, now, false, "")
	acknowledgeLivePage(t, &s, now)
	require.True(t, s.Stopped)
	require.Equal(t, "catchup_enumerated", s.FinalReason)
	require.Equal(t, 12, s.Summary().RequestsMade)
	require.Equal(t, 1, s.Summary().EnumeratedWindows)
	require.Equal(t, 16, s.Summary().UnresolvedWindows)
}

// TestTwitterLiveReceiptSurvivesDeadline drains already-paid candidates before closing acquisition.
func TestTwitterLiveReceiptSurvivesDeadline(t *testing.T) {
	s := liveContractState(t)
	_, err := s.Prepare(s.StartedAt)
	require.NoError(t, err)
	reserveLivePage(t, &s, s.StartedAt)
	receiveLivePage(t, &s, s.StartedAt, false, "")
	until, err := s.Prepare(s.DeadlineAt.Add(time.Second))
	require.NoError(t, err)
	require.True(t, until.IsZero())
	require.NotNil(t, s.Receipt)
	require.False(t, s.Stopped)
	acknowledgeLivePage(t, &s, s.DeadlineAt.Add(time.Second))
	require.True(t, s.Stopped)
	require.Equal(t, "deadline", s.FinalReason)
}

// TestTwitterLiveCrossWindowAckAndCursorLoopsFail prevents one receipt from advancing another query.
func TestTwitterLiveCrossWindowAckAndCursorLoopsFail(t *testing.T) {
	s := liveContractState(t)
	_, err := s.Prepare(s.StartedAt)
	require.NoError(t, err)
	reserveLivePage(t, &s, s.StartedAt)
	receiveLivePage(t, &s, s.StartedAt, true, "next")
	wrong := s.Clone()
	wrong.Receipt.WindowOrdinal = 2
	require.Error(t, wrong.Validate())
	require.Error(t, wrong.Acknowledge(s.StartedAt))
	loop := s.Clone()
	loop.Receipt.Page.NextCursor = "same"
	loop.ActiveWindow().Cursor = "same"
	require.Error(t, loop.Validate())
	require.Error(t, loop.Acknowledge(s.StartedAt))
}

// TestTwitterLiveCloneAndMonotonicityProtectSnapshots checks slice isolation and irreversible terminal progress.
func TestTwitterLiveCloneAndMonotonicityProtectSnapshots(t *testing.T) {
	s := liveContractState(t)
	_, err := s.Prepare(s.StartedAt)
	require.NoError(t, err)
	reserveLivePage(t, &s, s.StartedAt)
	receiveLivePage(t, &s, s.StartedAt, true, "next")
	cloned := s.Clone()
	cloned.Windows[0].SeenCursorHashes = append(cloned.Windows[0].SeenCursorHashes, discovery.TwitterLiveCursorHash("mutated"))
	cloned.Receipt.Page.Candidates[0].TweetText = "changed"
	cloned.Receipt.Witnesses[0].ID = "changed"
	require.Empty(t, s.Windows[0].SeenCursorHashes)
	require.Empty(t, s.Receipt.Page.Candidates[0].TweetText)
	require.Equal(t, "2125710924069896626", s.Receipt.Witnesses[0].ID)
	require.False(t, discovery.MonotonicTwitterLiveState(s, cloned))
	cloned = s.Clone()
	cloned.RequestsMade--
	require.False(t, discovery.MonotonicTwitterLiveState(s, cloned))
	cloned = s.Clone()
	cloned.Windows[0].Query = "other"
	require.False(t, discovery.SameTwitterLiveImmutable(s, cloned))
	terminal := s.Clone()
	terminal.Receipt = nil
	terminal.Windows[0].Status = discovery.TwitterLiveWindowCapped
	revived := terminal.Clone()
	revived.Windows[0].Status = discovery.TwitterLiveWindowPending
	require.False(t, discovery.MonotonicTwitterLiveState(terminal, revived))
}

// TestTwitterLiveInvalidBoundsCannotCertifyEnumeration permits valid intake without calling a corrupt page exhaustive.
func TestTwitterLiveInvalidBoundsCannotCertifyEnumeration(t *testing.T) {
	s := liveContractState(t)
	_, err := s.Prepare(s.StartedAt)
	require.NoError(t, err)
	reserveLivePage(t, &s, s.StartedAt)
	receiveLivePage(t, &s, s.StartedAt, false, "")
	s.Receipt.Page.Candidates = nil
	s.Receipt.Witnesses[0].CreatedAt = s.ActiveWindow().Upper
	s.Receipt.BoundsValid = false
	require.NoError(t, s.Validate())
	acknowledgeLivePage(t, &s, s.StartedAt)
	require.Equal(t, discovery.TwitterLiveWindowInvalid, s.Windows[0].Status)
}

// TestTwitterLiveOrdinaryCapNeverClaimsExhaustion preserves the distinction between a safety cap and a finished cursor chain.
func TestTwitterLiveOrdinaryCapNeverClaimsExhaustion(t *testing.T) {
	s := liveContractState(t)
	s.Policy.MaxPages = 1
	_, err := s.Prepare(s.StartedAt)
	require.NoError(t, err)
	reserveLivePage(t, &s, s.StartedAt)
	receiveLivePage(t, &s, s.StartedAt, true, "more")
	acknowledgeLivePage(t, &s, s.StartedAt)
	require.Equal(t, discovery.TwitterLiveWindowCapped, s.Windows[0].Status)
	require.Zero(t, s.Summary().EnumeratedWindows)
	require.Zero(t, s.UnavailableAttempts)
}

// TestTwitterLiveEmptyReceiptClonePreservesFencing prevents nil-versus-empty JSON arrays from appearing as rewritten receipts.
func TestTwitterLiveEmptyReceiptClonePreservesFencing(t *testing.T) {
	s := liveContractState(t)
	_, err := s.Prepare(s.StartedAt)
	require.NoError(t, err)
	reserveLivePage(t, &s, s.StartedAt)
	s.RequestInFlight = false
	s.Receipt = &discovery.TwitterLivePageReceipt{WindowOrdinal: 1, BoundsValid: true,
		Witnesses: []discovery.TwitterLiveTweetWitness{}, Page: discovery.TwitterAPIPageReceipt{
			ReceivedAt: s.StartedAt, Candidates: []discovery.CandidateEvidence{}, VideoTweetIDs: []string{},
		}}
	require.NoError(t, s.Validate())
	require.True(t, discovery.MonotonicTwitterLiveState(s, s.Clone()))
}

// TestTwitterLiveAtomicSelectionAndReservation avoids an extra checkpoint when selecting unpaid work.
func TestTwitterLiveAtomicSelectionAndReservation(t *testing.T) {
	s := liveContractState(t)
	next := s.Clone()
	_, err := next.Prepare(next.StartedAt)
	require.NoError(t, err)
	require.NoError(t, next.Reserve(next.StartedAt))
	next.Revision++
	require.NoError(t, next.Validate())
	require.True(t, discovery.MonotonicTwitterLiveState(s, next))
	receiveLivePage(t, &next, next.StartedAt, false, "")
	acknowledgeLivePage(t, &next, next.StartedAt)
	s = next.Clone()
	_, err = next.Prepare(next.StartedAt.Add(time.Minute))
	require.NoError(t, err)
	require.NoError(t, next.Reserve(next.StartedAt.Add(time.Minute)))
	next.Revision++
	require.Equal(t, 2, next.ActiveOrdinal)
	require.NoError(t, next.Validate())
	require.True(t, discovery.MonotonicTwitterLiveState(s, next))
}

// TestTwitterLiveCursorHashWitnessesRejectOlderLoops retains bounded evidence without opaque historical tokens.
func TestTwitterLiveCursorHashWitnessesRejectOlderLoops(t *testing.T) {
	s := liveContractState(t)
	_, err := s.Prepare(s.StartedAt)
	require.NoError(t, err)
	reserveLivePage(t, &s, s.StartedAt)
	receiveLivePage(t, &s, s.StartedAt, true, "next")
	acknowledgeLivePage(t, &s, s.StartedAt)
	require.Equal(t, []string{discovery.TwitterLiveCursorHash("")}, s.ActiveWindow().SeenCursorHashes)
	require.Len(t, s.ActiveWindow().SeenCursorHashes[0], 64)
	reserveLivePage(t, &s, s.StartedAt)
	receiveLivePage(t, &s, s.StartedAt, true, "last")
	acknowledgeLivePage(t, &s, s.StartedAt)
	reserveLivePage(t, &s, s.StartedAt)
	receiveLivePage(t, &s, s.StartedAt, false, "")
	s.Receipt.Page.HasNextPage = true
	s.Receipt.Page.NextCursor = "next"
	require.Error(t, s.Validate())
	require.Error(t, s.Acknowledge(s.StartedAt))
	s.Receipt.Page.HasNextPage = false
	s.Receipt.Page.NextCursor = ""
	s.Windows[0].SeenCursorHashes[0] = "raw-provider-cursor"
	require.Error(t, s.Validate())
}

// TestTwitterLivePayloadBoundRejectsOversizeMetadata leaves room for enclosing Temporal result fields.
func TestTwitterLivePayloadBoundRejectsOversizeMetadata(t *testing.T) {
	s := liveContractState(t)
	_, err := s.Prepare(s.StartedAt)
	require.NoError(t, err)
	reserveLivePage(t, &s, s.StartedAt)
	receiveLivePage(t, &s, s.StartedAt, false, "")
	s.Receipt.Page.Candidates[0].Username = strings.Repeat("x", discovery.TwitterLiveStateSizeLimit)
	require.ErrorContains(t, s.Validate(), "size limit")
	s.Receipt.Page.Candidates[0].Username = ""
	s.Receipt.Page.Candidates[0].TweetText = strings.Repeat("x", 1025)
	require.Error(t, s.Validate())
}
