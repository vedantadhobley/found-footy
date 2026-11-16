// Shared discovery-input regressions preserve legacy eligibility while supporting native names and explicit clock uncertainty.
package monitor

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// TestEventDiscoveryInputEligibility retains the legacy ID requirement without
// excluding native source observations that legitimately supply only a name.
func TestEventDiscoveryInputEligibility(t *testing.T) {
	name, id := "Scorer", 7
	for _, tc := range []struct {
		name   string
		native bool
		player event.Player
		want   bool
	}{
		{"legacy identified", false, event.Player{ID: &id, Name: &name}, true},
		{"legacy name only", false, event.Player{Name: &name}, false},
		{"native name only", true, event.Player{Name: &name}, true},
		{"native unknown", true, event.Player{}, false},
		{"native id only", true, event.Player{ID: &id}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ev := &event.Event{Player: tc.player}
			if tc.native {
				ev.Native = &event.SourceBinding{OccurrenceID: uuid.New(), Generation: 1}
			}
			_, eligible := EventDiscoveryInput(ev)
			require.Equal(t, tc.want, eligible)
		})
	}
	_, eligible := EventDiscoveryInput(nil)
	require.False(t, eligible)
}

// TestEventDiscoveryInputNativeClockCompatibility never reinterprets an explicit
// period as the different half inferred by the existing integer-only boundary.
func TestEventDiscoveryInputNativeClockCompatibility(t *testing.T) {
	name := "Scorer"
	for _, tc := range []struct {
		name       string
		minute     *int
		extra      *int
		period     football.Period
		wantMinute int
		wantExtra  *int
	}{
		{"unknown", nil, nil, football.PeriodUnknown, 0, nil},
		{"unknown period", discoveryMinute(62), nil, football.PeriodUnknown, 0, nil},
		{"first half", discoveryMinute(30), nil, football.PeriodFirstHalf, 30, nil},
		{"first half stoppage", discoveryMinute(45), discoveryMinute(2), football.PeriodFirstHalf, 45, discoveryMinute(2)},
		{"second half", discoveryMinute(73), nil, football.PeriodSecondHalf, 73, nil},
		{"second half stoppage", discoveryMinute(90), discoveryMinute(7), football.PeriodSecondHalf, 90, discoveryMinute(7)},
		{"extra first", discoveryMinute(105), discoveryMinute(2), football.PeriodExtraFirst, 105, discoveryMinute(2)},
		{"extra second", discoveryMinute(118), nil, football.PeriodExtraSecond, 118, nil},
		{"relative later-period ordinal", discoveryMinute(15), nil, football.PeriodSecondHalf, 0, nil},
		{"shootout dismissal", discoveryMinute(120), nil, football.PeriodShootout, 0, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ev := &event.Event{ID: uuid.New(), FixtureID: 9, Native: &event.SourceBinding{OccurrenceID: uuid.New(), Generation: 1}, Player: event.Player{Name: &name}, Team: event.Team{ID: 4, Name: "Team"}, Minute: tc.minute, Extra: tc.extra, Period: tc.period, FirstSeenAt: time.Now().UTC()}
			in, eligible := EventDiscoveryInput(ev)
			require.True(t, eligible)
			require.Equal(t, ev.ID, in.EventID)
			require.Equal(t, ev.FirstSeenAt, in.FirstSeenAt)
			require.Equal(t, tc.wantMinute, in.Minute)
			require.Equal(t, tc.wantExtra, in.Extra)
			require.Equal(t, tc.minute, ev.Minute, "the compatibility input must not rewrite canonical clocks")
		})
	}
}

// discoveryMinute keeps nullable-clock fixtures explicit without sharing writable pointers.
func discoveryMinute(value int) *int { return &value }
