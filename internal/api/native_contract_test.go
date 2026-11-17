// Native contract regressions keep nullable actor/clock facts and producer-owned lifecycle identical across public reads.
package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/contract/eventpresentation"
	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// nativeContractRead preserves raw event fields so an omitted key cannot pass as an explicit nullable value.
func nativeContractRead(t *testing.T, h *Handlers, route string) (eventDTO, map[string]json.RawMessage) {
	t.Helper()
	response := get(h, route)
	require.Equal(t, http.StatusOK, response.Code, "%s: %s", route, response.Body.String())
	var resources []json.RawMessage
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &resources), route)
	require.Len(t, resources, 1, route)
	payload := resources[0]
	if !strings.HasPrefix(route, "/api/v1/events?") {
		var parent struct {
			Events []json.RawMessage `json:"events"`
		}
		require.NoError(t, json.Unmarshal(payload, &parent), route)
		require.Len(t, parent.Events, 1, route)
		payload = parent.Events[0]
	}
	var dto eventDTO
	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(payload, &dto), route)
	require.NoError(t, json.Unmarshal(payload, &raw), route)
	return dto, raw
}

// TestNativeEventContractAcrossReadEndpoints keeps confirmation semantic rather than reconstructing legacy poll progress.
func TestNativeEventContractAcrossReadEndpoints(t *testing.T) {
	for _, tc := range []struct {
		name                             string
		legacy, unknown, triggered, done bool
		counter, clips                   int
		want                             eventpresentation.State
	}{
		{name: "name_only_confirming_zero", want: eventpresentation.StateConfirming},
		{name: "confirming_with_clip", clips: 1, want: eventpresentation.StateConfirming},
		{name: "searching_without_clip", triggered: true, want: eventpresentation.StateSearching},
		{name: "searching_with_clip", triggered: true, clips: 1, want: eventpresentation.StateSearching},
		{name: "complete_without_clip", triggered: true, done: true, want: eventpresentation.StateComplete},
		{name: "complete_with_clip", triggered: true, done: true, clips: 1, want: eventpresentation.StateComplete},
		{name: "unidentified_actor", unknown: true, want: eventpresentation.StateUnidentified},
		{name: "legacy_numeric_fields", legacy: true, counter: 2, want: eventpresentation.StateConfirming},
		{name: "legacy_searching_counter_one", legacy: true, triggered: true, counter: 1, want: eventpresentation.StateSearching},
		{name: "legacy_searching_counter_three", legacy: true, triggered: true, counter: 3, clips: 1, want: eventpresentation.StateSearching},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, fixtureID, eventID := scaffold()
			e := h.Events.(*fakeEvents).byID[eventID]
			e.Native = &event.SourceBinding{OccurrenceID: uuid.New(), Generation: 1}
			e.Player = event.Player{Name: sp("Mbappé")}
			e.Assist = event.Player{Name: sp("Álvarez")}
			e.Minute, e.Extra, e.Period = nil, nil, football.PeriodSecondHalf
			e.DebounceCount, e.DownstreamTriggered = tc.counter, tc.triggered
			if tc.unknown {
				e.Player = event.Player{}
			}
			if tc.legacy {
				e.Native = nil
				e.Minute, e.Period = ip(23), football.PeriodUnknown
				e.Player.ID, e.Assist.ID = ip(9), ip(10)
			}
			h.Events.(*fakeEvents).discoveryDone = map[uuid.UUID]bool{eventID: tc.done}
			if tc.clips == 0 {
				h.Videos.(*fakeVideos).byEvent[eventID] = nil
			}
			// A known aggregate is deliberately unrelated to the unclocked goal.
			// Missing event chronology must not borrow this current/final score.
			fixture := h.Fixtures.(*fakeFixtures).byID[fixtureID]
			fixture.HomeScore, fixture.AwayScore = ip(5), ip(4)
			for _, route := range []string{
				"/api/v1/fixtures", fmt.Sprintf("/api/v1/fixtures?ids=%d", fixtureID),
				"/api/v1/search?q=alpha", "/api/v1/events?ids=" + eventID.String(),
			} {
				t.Run(route, func(t *testing.T) {
					dto, raw := nativeContractRead(t, h, route)
					require.Equal(t, eventID.String(), dto.ID)
					require.Equal(t, fixtureID, dto.FixtureID)
					require.Equal(t, tc.want, dto.PresentationState)
					require.Equal(t, tc.counter, dto.DebounceCount, "compatibility counter must not select the presentation state")
					require.Len(t, dto.Videos, tc.clips, "clip presence is independent of presentation state")
					require.Equal(t, e.Period, dto.Period)
					require.Equal(t, e.Minute, dto.Minute)
					require.Contains(t, raw, "period")
					require.Equal(t, "null", string(raw["extra"]))
					if tc.unknown {
						require.Nil(t, dto.Player)
						require.Equal(t, "null", string(raw["player"]))
					} else {
						require.NotNil(t, dto.Player)
						require.Equal(t, "Mbappé", dto.Player.Name)
						require.Equal(t, e.Player.ID, dto.Player.ID)
					}
					require.NotNil(t, dto.Assist)
					require.Equal(t, "Álvarez", dto.Assist.Name)
					require.Equal(t, e.Assist.ID, dto.Assist.ID)
					for _, actor := range []string{"player", "assist"} {
						if actor == "player" && tc.unknown {
							continue
						}
						var fields map[string]json.RawMessage
						require.NoError(t, json.Unmarshal(raw[actor], &fields))
						if tc.legacy {
							want := "9"
							if actor == "assist" {
								want = "10"
							}
							require.Equal(t, want, string(fields["id"]), "legacy IDs must remain JSON numbers")
						} else {
							require.Equal(t, "null", string(fields["id"]), "name-only IDs must be explicit null, not zero or omitted")
						}
					}
					if tc.legacy {
						require.Equal(t, "23", string(raw["minute"]), "legacy minute must remain a JSON number")
					} else {
						require.Equal(t, "null", string(raw["minute"]))
						require.Nil(t, dto.Presentation.ScoreBefore)
						require.Nil(t, dto.Presentation.ScoreAfter)
						var presentation map[string]json.RawMessage
						require.NoError(t, json.Unmarshal(raw["presentation"], &presentation))
						require.Equal(t, "null", string(presentation["score_before"]))
						require.Equal(t, "null", string(presentation["score_after"]))
					}
				})
			}
		})
	}
}

// TestRemovedNativeTargetKeepsNullableContext preserves historical target access without restoring public membership.
func TestRemovedNativeTargetKeepsNullableContext(t *testing.T) {
	h, fixtureID, eventID := scaffold()
	e := h.Events.(*fakeEvents).byID[eventID]
	e.Native = &event.SourceBinding{OccurrenceID: uuid.New(), Generation: 1}
	e.Player = event.Player{Name: sp("Mbappé")}
	e.Assist = event.Player{Name: sp("Álvarez")}
	e.Minute, e.Extra, e.Period = nil, nil, football.PeriodUnknown
	e.Removed, e.DownstreamTriggered = true, true
	h.Events.(*fakeEvents).discoveryDone = map[uuid.UUID]bool{eventID: true}
	h.Events.(*fakeEvents).byFixture[fixtureID] = nil
	h.Videos.(*fakeVideos).byEvent[eventID] = nil
	for _, route := range []string{"/api/v1/fixtures", fmt.Sprintf("/api/v1/fixtures?ids=%d", fixtureID), "/api/v1/search?q=alpha"} {
		response := get(h, route)
		require.Equal(t, http.StatusOK, response.Code)
		var fixtures []fixtureDTO
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &fixtures))
		require.Len(t, fixtures, 1)
		require.Empty(t, fixtures[0].Events, "removed event must not rejoin ordinary fixture projections")
	}
	dto, raw := nativeContractRead(t, h, "/api/v1/events?ids="+eventID.String())
	require.Equal(t, eventpresentation.StateRemoved, dto.PresentationState)
	require.Equal(t, "removed", dto.Phase)
	require.Equal(t, fixtureID, dto.FixtureID)
	require.Equal(t, "null", string(raw["minute"]))
	require.Equal(t, `""`, string(raw["period"]), "unknown period stays explicit and is not inferred")
	require.NotNil(t, dto.Player)
	require.Equal(t, "Mbappé", dto.Player.Name)
	require.Nil(t, dto.Player.ID)
	require.NotNil(t, dto.Assist)
	require.Equal(t, "Álvarez", dto.Assist.Name)
	require.Nil(t, dto.Assist.ID)
	require.Nil(t, dto.Presentation.ScoreBefore)
	require.Nil(t, dto.Presentation.ScoreAfter)
}
