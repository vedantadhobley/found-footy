// ESPN bracket slots can describe opponents, but cannot establish tracked membership.
package espn

import (
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// TestMembershipOmitsSlotsAfterInventoryValidation preserves complete-roster checks
// and never turns an all-placeholder response into a successful empty replacement.
func TestMembershipOmitsSlotsAfterInventoryValidation(t *testing.T) {
	doc := scheduleMembers("fifa.world", 2026)
	league := scheduleMemberLeague(doc)
	member := func(id, name string) any {
		return map[string]any{"team": map[string]any{"id": id, "displayName": name}}
	}
	slots := []any{member("131556", "Home"), member("131554", "Away"), member("999", " tBd  home ")}
	league["teams"] = append(slots, member("660", "TBD United"))
	doc["count"] = 4
	decode := func() ([]football.Team, error) {
		return decodeScheduleMembership(nativeBytes(t, doc), "fifa.world", 2026)
	}
	got, err := decode()
	if err != nil || !reflect.DeepEqual(got, []football.Team{{ID: "660", Name: "TBD United"}}) {
		t.Fatalf("eligible roster: %v, %v", got, err)
	}
	league["teams"] = slots
	doc["count"] = 3
	if _, err := decode(); err == nil {
		t.Fatal("accepted an all-slot membership")
	}
	league["teams"] = []any{member("660", "United States"), member("999", "TBD"), member("999", "TBD")}
	if _, err := decode(); err == nil {
		t.Fatal("ignored duplicate IDs in source inventory")
	}
}

// TestDiscoverRequiresARealTrackedSide supplies polluted tracked IDs as a cached
// roster would. No slot-only match should reach hydration or import.
func TestDiscoverRequiresARealTrackedSide(t *testing.T) {
	const date = "2026-12-05T12:00Z"
	from := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, home, away, boardHome, summaryHome string
		summaryRequests, matches                 int
	}{
		{"incident: slot versus untracked", "131556", "123", "Home", "Home", 0, 0},
		{"incident: two slots", "131556", "131554", "Home", "Home", 0, 0},
		{"slot label with unfamiliar ID", "999", "123", "TBD Away", "Home", 0, 0},
		{"slot label only in summary", "999", "123", "Home", "TBD", 1, 0},
		{"tracked away versus slot", "131556", "660", "TBD Home", "TBD Home", 1, 1},
		{"tracked home versus slot", "660", "131554", "United States", "United States", 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setHome := func(competition map[string]any, name string) {
				for _, item := range competition["competitors"].([]any) {
					c := item.(map[string]any)
					if c["homeAway"] == "home" {
						c["team"].(map[string]any)["displayName"] = name
					}
				}
			}
			hydrated := 0
			client := newScheduleMock(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/apis/site/v2/sports/soccer/all/scoreboard":
					event := scheduleEvent("401937674", "3923", date, tc.home, tc.away)
					if r.URL.Query().Get("dates") == "20261205" {
						setHome(scheduleCompetition(event), tc.boardHome)
					}
					scheduleJSON(t, w, map[string]any{"events": []any{event}})
				case "/apis/site/v2/sports/soccer/all/summary":
					hydrated++
					doc := scheduleSummary("401937674", "3923", "fifa.friendly.w", date, tc.home, tc.away)
					setHome(nativeCompetition(doc), tc.summaryHome)
					scheduleJSON(t, w, doc)
				default:
					t.Errorf("unexpected request: %s", r.URL.Path)
				}
			})
			got, err := client.Discover(t.Context(), from, from.Add(24*time.Hour), []football.TeamID{"131556", "131554", "999", "660"})
			if err != nil || got == nil || len(got) != tc.matches || hydrated != tc.summaryRequests {
				t.Fatalf("admitted %d, summary requests %d, error %v", len(got), hydrated, err)
			}
		})
	}
}
