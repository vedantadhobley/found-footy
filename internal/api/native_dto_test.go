// Native DTO regressions retain name-only actors and unknown match clocks without frontend inference.
package api

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/contract/eventpresentation"
	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// TestNativeDTONameOnlyActorsAndClockNullability leaves identity unknown while preserving available names.
func TestNativeDTONameOnlyActorsAndClockNullability(t *testing.T) {
	name, assist := "Mbappé", "Assister"
	at := time.Date(2026, 11, 7, 15, 0, 0, 0, time.UTC)
	e := &event.Event{Type: event.TypeGoal, Player: event.Player{Name: &name}, Assist: event.Player{Name: &assist}, Period: football.PeriodSecondHalf, FirstSeenAt: at}
	dto := toEventDTO(e, nil, false, eventpresentation.Basic(e))
	require.NotNil(t, dto.Player)
	require.Nil(t, dto.Player.ID)
	require.Equal(t, name, dto.Player.Name)
	require.NotNil(t, dto.Assist)
	require.Nil(t, dto.Assist.ID)
	require.Nil(t, dto.Minute)
	require.Equal(t, football.PeriodSecondHalf, dto.Period)
	require.Equal(t, eventpresentation.StateConfirming, dto.PresentationState)
	require.Equal(t, &at, deriveLastActivity(&fixture.Fixture{}, []*event.Event{e}))
	raw, err := json.Marshal(dto)
	require.NoError(t, err)
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &fields))
	require.Equal(t, "null", string(fields["minute"]))
	var player map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(fields["player"], &player))
	require.Equal(t, "null", string(player["id"]))
}
