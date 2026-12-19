// Final-window regressions bind the guarded cutoff to one reservation, not to mutable retry progress.
package discovery_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// beforeFinal runs the eight ordinary windows to provider exhaustion and selects the ninth without a send.
func beforeFinal(t *testing.T, guarded bool) discovery.TwitterLiveSearchState {
	t.Helper()
	s := scheduledContractState(t)
	s.Policy.GuardedFinalCutoff = guarded
	for _, w := range s.Windows[:8] {
		_, err := s.Prepare(w.DueAt)
		require.NoError(t, err)
		reserveLivePage(t, &s, w.DueAt)
		receiveLivePage(t, &s, w.DueAt, false, "")
		acknowledgeLivePage(t, &s, w.DueAt)
	}
	_, err := s.Prepare(s.Windows[8].DueAt)
	require.NoError(t, err)
	return s
}

// TestFinalCutoffPinsQueryAtReservation protects inclusive whole-second bounds, cursors and recovery.
func TestFinalCutoffPinsQueryAtReservation(t *testing.T) {
	s := beforeFinal(t, true)
	now := s.ActiveWindow().DueAt
	floor := s.EarliestTweetAt.Truncate(time.Second)
	require.Equal(t, floor, s.ActiveWindow().Lower, "selection before admission must not commit the cutoff")
	prior := s.Clone()
	reserveLivePage(t, &s, now)
	cutoff := s.StartedAt.Truncate(time.Second).Add(2 * time.Minute)
	want, err := discovery.TwitterLiveQuery(s.BaseQuery, cutoff, now.Truncate(time.Second))
	require.NoError(t, err)
	require.Equal(t, cutoff, s.ActiveWindow().Lower)
	require.Equal(t, want, s.ActiveWindow().Query)
	require.Equal(t, prior.Windows[:8], s.Windows[:8])

	broad := s.Clone()
	broad.ActiveWindow().Lower, broad.ActiveWindow().Query = floor, prior.ActiveWindow().Query
	require.False(t, discovery.MonotonicTwitterLiveState(prior, broad), "cannot skip the guard on an eligible first reservation")
	early := prior.Clone()
	early.ActiveWindow().Lower, early.ActiveWindow().Query = cutoff, want
	require.Error(t, early.Validate(), "cutoff before first paid reservation")
	require.False(t, discovery.MonotonicTwitterLiveState(prior, early))
	forged := s.Clone()
	forged.ActiveWindow().Lower = cutoff.Add(time.Second)
	forged.ActiveWindow().Query, err = discovery.TwitterLiveQuery(s.BaseQuery, forged.ActiveWindow().Lower, forged.ActiveWindow().Upper)
	require.NoError(t, err)
	require.Error(t, forged.Validate(), "reject any other time bound even with a consistent query string")

	receiveLivePage(t, &s, now, true, "final-cursor")
	acknowledgeLivePage(t, &s, now)
	raw, err := json.Marshal(s)
	require.NoError(t, err)
	var recovered discovery.TwitterLiveSearchState
	require.NoError(t, json.Unmarshal(raw, &recovered))
	require.NoError(t, recovered.Validate())
	reserveLivePage(t, &recovered, now.Add(time.Second))
	require.Equal(t, want, recovered.ActiveWindow().Query)
	require.Equal(t, "final-cursor", recovered.ActiveWindow().Cursor)
}

// TestFinalCutoffNeedsAllEarlierWindows forbids skipping coverage on any unfinished ordinary status.
func TestFinalCutoffNeedsAllEarlierWindows(t *testing.T) {
	base := beforeFinal(t, true)
	base.Policy.ESPNFinalCutoff = true
	for _, status := range []discovery.TwitterLiveWindowStatus{discovery.TwitterLiveWindowCapped, discovery.TwitterLiveWindowPending,
		discovery.TwitterLiveWindowMissed, discovery.TwitterLiveWindowInvalid, discovery.TwitterLiveWindowUnresolved} {
		t.Run(string(status), func(t *testing.T) {
			s := base.Clone()
			s.Windows[1].Status = status
			switch status {
			case discovery.TwitterLiveWindowMissed:
				s.Windows[1].PagesCompleted, s.Windows[1].RequestsMade = 0, 0
				s.RequestsMade--
			case discovery.TwitterLiveWindowCapped:
				s.Policy.MaxPages = 1
			}
			want := s.ActiveWindow().Query
			now := s.ActiveWindow().DueAt
			reserveLivePage(t, &s, now)
			require.False(t, s.NeedsESPNCheck())
			require.Error(t, s.ResolveESPNCutoff(true))
			require.Equal(t, want, s.ActiveWindow().Query)
			if status == discovery.TwitterLiveWindowPending {
				s.RecordFailure("unavailable", true, now)
				// Earlier coverage can later improve; never narrow an already reserved or retried query.
				s.Windows[1].Status = discovery.TwitterLiveWindowEnumerated
				reserveLivePage(t, &s, now.Add(time.Minute))
				require.Equal(t, want, s.ActiveWindow().Query)
			}
		})
	}
}

// TestESPNFinalCutoffFreezesEvidence keeps paging and failure retries on the same paid query.
func TestESPNFinalCutoffFreezesEvidence(t *testing.T) {
	s := beforeFinal(t, true)
	s.Policy.ESPNFinalCutoff = true
	now := s.ActiveWindow().DueAt
	before := s.Clone()
	require.False(t, s.NeedsESPNCheck())
	reserveLivePage(t, &s, now)
	require.True(t, s.NeedsESPNCheck())
	require.NoError(t, s.ResolveESPNCutoff(true))
	lower := s.StartedAt.Truncate(time.Second).Add(6 * time.Minute)
	want, err := discovery.TwitterLiveQuery(s.BaseQuery, lower, now.Truncate(time.Second))
	require.NoError(t, err)
	require.Equal(t, lower, s.ActiveWindow().Lower)
	require.Equal(t, want, s.ActiveWindow().Query)
	require.Equal(t, before.Windows[:8], s.Windows[:8])
	require.NoError(t, s.Validate())
	require.True(t, discovery.MonotonicTwitterLiveState(before, s))
	legacy := s.Clone()
	legacy.Policy.ESPNFinalCutoff = false
	require.Error(t, legacy.Validate())

	s.RecordFailure("unavailable", true, now)
	s.Revision++
	reserveLivePage(t, &s, now.Add(time.Minute))
	require.False(t, s.NeedsESPNCheck())
	require.Error(t, s.ResolveESPNCutoff(false))
	receiveLivePage(t, &s, now.Add(time.Minute), true, "next")
	acknowledgeLivePage(t, &s, now.Add(time.Minute))
	reserveLivePage(t, &s, now.Add(time.Minute+time.Second))
	require.False(t, s.NeedsESPNCheck())
	require.Equal(t, want, s.ActiveWindow().Query)
	require.Equal(t, "next", s.ActiveWindow().Cursor)
}

// TestFinalCutoffPolicyCompatibility leaves older scheduled searches untouched and rejects untested cadence opt-in.
func TestFinalCutoffPolicyCompatibility(t *testing.T) {
	s := beforeFinal(t, false)
	legacyQuery := s.ActiveWindow().Query
	reserveLivePage(t, &s, s.ActiveWindow().DueAt)
	require.Equal(t, legacyQuery, s.ActiveWindow().Query)
	raw, err := json.Marshal(s.Policy)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "guarded_final_cutoff")
	p := s.Policy.Clone()
	p.GuardedFinalCutoff = true
	require.False(t, p.Equal(s.Policy))
	require.NoError(t, p.Validate())
	legacy := p.Clone()
	raw, err = json.Marshal(legacy)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "espn_final_cutoff")
	p.ESPNFinalCutoff = true
	require.False(t, p.Equal(legacy))
	require.NoError(t, p.Validate())
	p.GuardedFinalCutoff = false
	require.Error(t, p.Validate())
	p.GuardedFinalCutoff = true
	p.ScheduleMinutes = []int{0, 3, 15}
	require.Error(t, p.Validate())
}
