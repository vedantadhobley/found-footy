// Native-event domain regressions separate source identity and searchable names from legacy player-key conventions.
package event_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// TestPlayerSearchabilityDoesNotRequireIdentity preserves the legacy Known predicate without hiding names.
func TestPlayerSearchabilityDoesNotRequireIdentity(t *testing.T) {
	name, blank := " Mbappé ", " \t "
	nameOnly := event.Player{Name: &name}
	require.True(t, nameOnly.Searchable())
	require.False(t, nameOnly.Known())
	require.False(t, event.Player{Name: &blank}.Searchable())
	require.False(t, event.Player{}.Searchable())
}

// TestNativeEventIdentityAndNullableClock rejects mixed keys without inventing missing minute precision.
func TestNativeEventIdentityAndNullableClock(t *testing.T) {
	e := &event.Event{Type: event.TypeGoal, Native: &event.SourceBinding{OccurrenceID: uuid.New(), Generation: 1}}
	require.NoError(t, e.ValidateInvariants())
	e.NaturalKey = "legacy"
	require.Error(t, e.ValidateInvariants())
	e.NaturalKey, e.Native.Generation = "", 0
	require.Error(t, e.ValidateInvariants())
	e.Native.Generation = 1
	ex := 2
	e.Extra = &ex
	require.Error(t, e.ValidateInvariants(), "added time needs a reported base minute")
	e.Extra, e.Period = nil, football.PeriodSecondHalf
	require.NoError(t, e.ValidateInvariants(), "period evidence need not fabricate a minute")
	fresh := *e
	fresh.Minute = eventMinute(60)
	require.True(t, e.MutableFieldsChanged(&fresh))
	require.Nil(t, e.Minute)
	require.Equal(t, e.Native, fresh.Native)
}

// TestNativeAddedTimeUsesCanonicalPeriodBoundary shares the observation rule instead of inferring period from minute.
func TestNativeAddedTimeUsesCanonicalPeriodBoundary(t *testing.T) {
	minute, extra := 45, 2
	e := &event.Event{Type: event.TypeGoal, Native: &event.SourceBinding{OccurrenceID: uuid.New(), Generation: 1}, Minute: &minute, Extra: &extra, Period: football.PeriodFirstHalf}
	require.NoError(t, e.ValidateInvariants())
	minute = 47
	require.ErrorIs(t, e.ValidateInvariants(), football.ErrInvalidObservation)
	minute, e.Period = 90, football.PeriodSecondHalf
	require.NoError(t, e.ValidateInvariants())
}
