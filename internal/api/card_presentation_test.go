// Card DTO regressions keep provider interpretation in the producer, not React.
package api

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/vedantadhobley/found-footy/internal/contract/eventpresentation"
	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"
)

// TestCardWireDetailReachesPublicLabel covers the documented explicit variant
// end to end. Generic reds, including the verified Elliott/Prass shape, never
// become inferred second yellows or straight reds from foul-reason comments.
func TestCardWireDetailReachesPublicLabel(t *testing.T) {
	for _, tc := range []struct {
		name, detail, comments, label string
	}{
		{"documented combined card", "Yellow-Red Card", `null`, "Second Yellow Card"},
		{"combined card case folding", "YELLOW-RED CARD", `null`, "Second Yellow Card"},
		{"Elliott/Prass generic dismissal", "Red Card", `null`, "Red Card"},
		{"violent conduct is not a subtype flag", "Red Card", `"Violent Conduct"`, "Red Card"},
		{"serious foul is not a subtype flag", "Red Card", `"Serious foul"`, "Red Card"},
		{"free text is not an explicit detail", "Red Card", `"Second Yellow Card"`, "Red Card"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := `{"time":{"elapsed":89,"extra":null},"team":{"id":532,"name":"Valencia"},"player":{"id":19035,"name":"Harvey Elliott"},"type":"Card","detail":"` + tc.detail + `","comments":` + tc.comments + `}`
			var observed apifootball.APIFixtureEvent
			if err := json.Unmarshal([]byte(raw), &observed); err != nil {
				t.Fatal(err)
			}
			comments := ""
			if observed.Comments != nil {
				comments = *observed.Comments
			}
			kind, tracked := event.TrackableEventType(observed.Type, observed.Detail, comments)
			if !tracked || kind != event.TypeCard {
				t.Fatal("explicit dismissal was not tracked")
			}
			stored := event.New(1570432, event.Team{ID: observed.Team.ID, Name: observed.Team.Name},
				event.Player{ID: observed.Player.ID, Name: observed.Player.Name}, kind, observed.Detail,
				observed.Time.Elapsed, observed.Time.Extra, 1, time.Unix(0, 0))
			dto := toEventDTO(stored, nil, false, eventpresentation.Basic(stored))
			if dto.Kind != eventpresentation.KindRedCard || dto.Presentation.Label != tc.label || dto.Detail != string(observed.Detail) {
				t.Fatalf("public card projection changed identity/class or lost detail: %+v", dto)
			}
			if dto.Presentation.ScoreBefore != nil || dto.Presentation.ScoreAfter != nil {
				t.Fatal("card acquired goal score context")
			}
		})
	}
}
