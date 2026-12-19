// Irregular-schedule regressions protect publication coverage, pinned legacy geometry and independent retry timing.
package discovery_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// scheduledContractState crosses midnight so elapsed offsets cannot depend on calendar-day arithmetic.
func scheduledContractState(t *testing.T) discovery.TwitterLiveSearchState {
	t.Helper()
	p, err := discovery.ScheduledTwitterLivePolicy([]int{0, 1, 2, 4, 6, 9, 12, 16, 20}, 100*time.Millisecond, 35*time.Second)
	require.NoError(t, err)
	started := time.Date(2026, 11, 28, 23, 50, 0, 123000000, time.UTC)
	s, err := discovery.NewTwitterLiveSearch(strings.Repeat("a", 64), "goal filter:videos", started.Add(-3*time.Minute), started, p)
	require.NoError(t, err)
	s.OwnerRunID = "scheduled-run"
	require.NoError(t, s.Validate())
	return s
}

// TestTwitterLiveScheduleValidation refuses ambiguous geometry rather than repairing a paid-query policy.
func TestTwitterLiveScheduleValidation(t *testing.T) {
	for _, minutes := range [][]int{
		nil, {}, {0}, {1, 15}, {0, -1, 15}, {0, 1, 1, 15}, {0, 4, 2, 15}, {0, 14}, {0, 31},
		{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20},
	} {
		require.Error(t, discovery.ValidateTwitterLiveSchedule(minutes), "offsets %v", minutes)
	}
	for _, minutes := range [][]int{{0, 15}, {0, 30}, {0, 3, 6, 10, 16}, {0, 1, 2, 4, 6, 9, 12, 16, 20}} {
		require.NoError(t, discovery.ValidateTwitterLiveSchedule(minutes))
	}
}

// TestTwitterLiveScheduledGeometry covers each changed-width range and the sole explicit final opportunity.
func TestTwitterLiveScheduledGeometry(t *testing.T) {
	s := scheduledContractState(t)
	require.Len(t, s.Windows, 9)
	lowerMinutes := []int{-3, -1, 0, 1, 3, 5, 8, 11, -3}
	for i, w := range s.Windows {
		require.Equal(t, i+1, w.Ordinal)
		require.Equal(t, s.StartedAt.Add(time.Duration(s.Policy.ScheduleMinutes[i])*time.Minute), w.DueAt)
		require.Equal(t, w.DueAt.Truncate(time.Second), w.Upper)
		require.Equal(t, s.StartedAt.Add(time.Duration(lowerMinutes[i])*time.Minute).Truncate(time.Second), w.Lower)
		require.Equal(t, i == 8, w.Catchup)
		query, err := discovery.TwitterLiveQuery(s.BaseQuery, w.Lower, w.Upper)
		require.NoError(t, err)
		require.Equal(t, query, w.Query)
		if i > 0 && !w.Catchup {
			require.Equal(t, s.Windows[i-1].Upper.Add(-time.Minute), w.Lower)
		}
	}
	require.Equal(t, s.StartedAt.Add(22*time.Minute), s.DeadlineAt)
	require.Equal(t, s.EarliestTweetAt.Truncate(time.Second), s.Windows[8].Lower)
	for _, minutes := range [][]int{{0, 15}, {0, 3, 6, 10, 16}} {
		p, err := discovery.ScheduledTwitterLivePolicy(minutes, time.Second, time.Second)
		require.NoError(t, err)
		other, err := discovery.NewTwitterLiveSearch(s.AccountID, s.BaseQuery, s.EarliestTweetAt, s.StartedAt, p)
		require.NoError(t, err)
		require.Len(t, other.Windows, len(minutes))
		require.Equal(t, s.StartedAt.Add(time.Duration(minutes[len(minutes)-1])*time.Minute+2*time.Minute), other.DeadlineAt)
	}
}

// TestTwitterLiveScheduledPolicyFormsFailClosed prevents new geometry from being accepted as an old fixed policy.
func TestTwitterLiveScheduledPolicyFormsFailClosed(t *testing.T) {
	p := scheduledContractState(t).Policy
	require.Zero(t, p.Cadence)
	require.Zero(t, p.CollectionDuration)
	require.Zero(t, p.CatchupDelay)
	for _, mutate := range []func(*discovery.TwitterLivePolicy){
		func(p *discovery.TwitterLivePolicy) { p.Cadence = time.Minute },
		func(p *discovery.TwitterLivePolicy) { p.CollectionDuration = 15 * time.Minute },
		func(p *discovery.TwitterLivePolicy) { p.CatchupDelay = 3 * time.Minute },
		func(p *discovery.TwitterLivePolicy) { p.RetryCooldown = 0 },
		func(p *discovery.TwitterLivePolicy) { p.RetryCooldown = time.Millisecond },
		func(p *discovery.TwitterLivePolicy) { p.RetryCooldown = 2 * time.Minute },
		func(p *discovery.TwitterLivePolicy) { p.ScheduleMinutes = []int{} },
	} {
		invalid := p.Clone()
		mutate(&invalid)
		require.Error(t, invalid.Validate())
	}
	legacy := discovery.DefaultTwitterLivePolicy(time.Second, time.Second)
	legacy.RetryCooldown = time.Minute
	require.Error(t, legacy.Validate(), "legacy policy cannot acquire new retry semantics implicitly")
}

// TestTwitterLiveScheduledPolicyOwnership rejects mutation through factory inputs or checkpoint copies.
func TestTwitterLiveScheduledPolicyOwnership(t *testing.T) {
	minutes := []int{0, 1, 3, 15}
	p, err := discovery.ScheduledTwitterLivePolicy(minutes, time.Second, time.Second)
	require.NoError(t, err)
	minutes[1] = 2
	require.Equal(t, 1, p.ScheduleMinutes[1])
	copyPolicy := p.Clone()
	require.True(t, p.Equal(copyPolicy))
	copyPolicy.ScheduleMinutes[1] = 2
	require.False(t, p.Equal(copyPolicy))
	s := scheduledContractState(t)
	cloned := s.Clone()
	cloned.Policy.ScheduleMinutes[1] = 2
	require.Equal(t, 1, s.Policy.ScheduleMinutes[1])
	require.False(t, discovery.SameTwitterLiveImmutable(s, cloned))
	copyPolicy = p.Clone()
	copyPolicy.MaxRequests--
	require.False(t, p.Equal(copyPolicy))
	created, err := discovery.NewTwitterLiveSearch(s.AccountID, s.BaseQuery, s.EarliestTweetAt, s.StartedAt, p)
	require.NoError(t, err)
	p.ScheduleMinutes[1] = 2
	require.Equal(t, 1, created.Policy.ScheduleMinutes[1])
}

// TestTwitterLiveLegacyPolicyJSON retains the original omitted-field shape and seventeen-window interpretation.
func TestTwitterLiveLegacyPolicyJSON(t *testing.T) {
	raw := []byte(`{"cadence":60000000000,"collection_duration":900000000000,"overlap":60000000000,"catchup_delay":180000000000,"grace":120000000000,"request_timeout":35000000000,"request_interval":100000000,"max_requests":165,"max_unavailable_attempts":15,"max_pages":10,"max_page_attempts":3}`)
	var p discovery.TwitterLivePolicy
	require.NoError(t, json.Unmarshal(raw, &p))
	require.NoError(t, p.Validate())
	encoded, err := json.Marshal(p)
	require.NoError(t, err)
	require.JSONEq(t, string(raw), string(encoded))
	require.NotContains(t, string(encoded), "schedule_minutes")
	require.NotContains(t, string(encoded), "retry_cooldown")
	require.NotContains(t, string(encoded), "provider")
	s := liveContractState(t)
	rebuilt, err := discovery.NewTwitterLiveSearch(s.AccountID, s.BaseQuery, s.EarliestTweetAt, s.StartedAt, p)
	require.NoError(t, err)
	require.Equal(t, s.Windows, rebuilt.Windows)
	require.Equal(t, s.DeadlineAt, rebuilt.DeadlineAt)
	require.Len(t, rebuilt.Windows, 17)
}

// TestTwitterLiveScheduledRetryCooldown keeps one-minute error recovery independent of a four-minute head gap.
func TestTwitterLiveScheduledRetryCooldown(t *testing.T) {
	s := scheduledContractState(t)
	now := s.StartedAt.Add(12 * time.Minute)
	_, err := s.Prepare(now)
	require.NoError(t, err)
	require.Equal(t, 7, s.ActiveOrdinal)
	for i := 0; i < 3; i++ {
		reserveLivePage(t, &s, now)
		previous := s.Clone()
		s.RecordFailure("upstream", true, now)
		s.Revision++
		require.NoError(t, s.Validate())
		require.True(t, discovery.MonotonicTwitterLiveState(previous, s))
		if i < 2 {
			now = s.ActiveWindow().RetryAt
		}
	}
	require.Equal(t, now.Add(time.Minute), s.ActiveWindow().RetryAt)
	require.Equal(t, s.StartedAt.Add(16*time.Minute), s.Windows[7].DueAt)
	deferred, err := s.Prepare(now)
	require.NoError(t, err)
	require.Equal(t, now.Add(time.Minute), deferred)
}

// TestTwitterLiveScheduledMissedOffsets preserves explicit gaps instead of replaying every overdue search.
func TestTwitterLiveScheduledMissedOffsets(t *testing.T) {
	s := scheduledContractState(t)
	_, err := s.Prepare(s.StartedAt.Add(7 * time.Minute))
	require.NoError(t, err)
	require.Equal(t, 5, s.ActiveOrdinal)
	for _, w := range s.Windows[:4] {
		require.Equal(t, discovery.TwitterLiveWindowMissed, w.Status)
		require.Zero(t, w.RequestsMade)
	}
	require.NoError(t, s.Validate())
}

// TestTwitterLiveScheduledLateReceiptSettles permits owned final responses after expiry without authorizing another send.
func TestTwitterLiveScheduledLateReceiptSettles(t *testing.T) {
	for _, hasNext := range []bool{false, true} {
		s := scheduledContractState(t)
		now := s.StartedAt.Add(20 * time.Minute)
		_, err := s.Prepare(now)
		require.NoError(t, err)
		require.Equal(t, 9, s.ActiveOrdinal)
		reserveLivePage(t, &s, now)
		receiveLivePage(t, &s, s.DeadlineAt.Add(time.Second), hasNext, "next-page")
		_, err = s.Prepare(s.DeadlineAt.Add(time.Second))
		require.NoError(t, err)
		require.NotNil(t, s.Receipt, "owned intake wins over acquisition expiry")
		acknowledgeLivePage(t, &s, s.DeadlineAt.Add(time.Second))
		require.True(t, s.Stopped)
		require.Equal(t, 1, s.RequestsMade)
		require.Error(t, s.Reserve(s.DeadlineAt.Add(2*time.Second)))
		if hasNext {
			require.Equal(t, "deadline", s.FinalReason)
			require.Equal(t, discovery.TwitterLiveWindowUnresolved, s.Windows[8].Status)
		} else {
			require.Equal(t, "catchup_enumerated", s.FinalReason)
		}
	}
}
