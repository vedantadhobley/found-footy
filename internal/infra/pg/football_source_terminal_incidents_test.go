// Archive comparison must preserve history without equating different plays.
package pg

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// TestTerminalArchiveOffsetsAndSpelling exercises the two observed site/live
// differences and proves they cannot mask a change in match facts.
func TestTerminalArchiveOffsetsAndSpelling(t *testing.T) {
	for _, scenario := range []string{"shift", "reversal", "tie", "missing order", "player", "team", "missing ID", "missing name", "assist", "minute", "score"} {
		t.Run(scenario, func(t *testing.T) {
			ref := football.MatchRef{Source: football.SourceESPN, ID: "123"}
			a, b, c, d := 11, 13, 13, 15
			first := football.Incident{Ref: football.OccurrenceRef{Match: ref, PlayID: "11"}, SourceOrder: &a,
				Actor:  &football.Actor{ID: "1", TeamID: "10", Name: "Stored scorer"},
				Assist: &football.Actor{ID: "2", TeamID: "10", Name: "Stored assist"}}
			second := football.Incident{Ref: football.OccurrenceRef{Match: ref, PlayID: "12"}, SourceOrder: &b}
			settled := map[football.PlayID]football.Incident{"11": first, "12": second}
			observed := []football.Incident{first, second}
			observed[0].Actor = &football.Actor{ID: "1", TeamID: "10", Name: "Updated scorer"}
			observed[0].Assist = &football.Actor{ID: "2", TeamID: "10", Name: "Updated assist"}
			observed[0].SourceOrder, observed[1].SourceOrder = &c, &d
			switch scenario {
			case "reversal":
				c, d = 15, 13
			case "tie":
				d = c
			case "missing order":
				observed[1].SourceOrder = nil
			case "player":
				observed[0].Actor.ID = "3"
			case "team":
				observed[0].Actor.TeamID = "20"
			case "missing ID":
				observed[0].Actor.ID = ""
				first.Actor.ID = ""
			case "missing name":
				observed[0].Actor.Name = ""
			case "assist":
				observed[0].Assist.ID = "3"
			case "minute":
				observed[0].Clock.Minute = &a
			case "score":
				observed[0].ScoreAfter.Home = &a
			}
			if scenario == "shift" {
				require.True(t, corroborateTerminalIncidents(observed, settled))
				require.Equal(t, []football.Incident{first, second}, observed)
			} else {
				require.False(t, corroborateTerminalIncidents(observed, settled))
			}
		})
	}
}
