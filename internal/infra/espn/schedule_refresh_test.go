// Exact-match refresh tests prove route validation and rescheduling without incident acquisition or live services.
package espn

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// TestScheduleRefreshUsesOnlyExactHeader accepts a corrected kickoff and ignores malformed incident data.
func TestScheduleRefreshUsesOnlyExactHeader(t *testing.T) {
	want := time.Date(2026, 11, 17, 21, 0, 0, 0, time.UTC)
	var calls int
	client := newScheduleMock(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/apis/site/v2/sports/soccer/all/summary" || r.URL.Query().Get("event") != "401905188" || len(r.URL.Query()) != 1 {
			t.Errorf("unexpected refresh route: %s", r.URL)
		}
		document := scheduleSummary("401905188", "3922", "fifa.friendly", "2026-11-17T22:00+01:00", "660", "206")
		nativeCompetition(document)["status"] = map[string]any{"type": map[string]any{"name": "STATUS_POSTPONED"}}
		scheduleJSON(t, w, document)
	})
	got, err := client.Refresh(context.Background(), football.MatchRef{Source: football.SourceESPN, ID: "401905188"})
	if err != nil || calls != 1 || !got.Kickoff.Equal(want) || got.Kickoff.Location() != time.UTC || got.Phase != football.PhasePostponed || got.Competition.Slug != "fifa.friendly" {
		t.Fatalf("Refresh = %+v, %v; calls=%d", got, err, calls)
	}
}

// TestScheduleRefreshRejectsUnverifiedHeaders refuses identity/route uncertainty instead of inventing schedule facts.
func TestScheduleRefreshRejectsUnverifiedHeaders(t *testing.T) {
	for _, scenario := range []string{"wrong match", "unsafe route", "missing season", "invalid season", "unknown phase", "blank team", "blank league"} {
		t.Run(scenario, func(t *testing.T) {
			document := scheduleSummary("401905188", "3922", "fifa.friendly", "2026-11-17T21:00Z", "660", "206")
			header := document["header"].(map[string]any)
			switch scenario {
			case "wrong match":
				header["id"] = "401905189"
				nativeCompetition(document)["id"] = "401905189"
			case "unsafe route":
				header["league"].(map[string]any)["slug"] = "https://other.invalid/path"
			case "missing season":
				delete(header, "season")
			case "invalid season":
				header["season"] = map[string]any{"year": -1}
			case "unknown phase":
				nativeCompetition(document)["status"] = map[string]any{"type": map[string]any{"name": "STATUS_UNRECOGNIZED"}}
			case "blank team":
				nativeCompetition(document)["competitors"].([]any)[0].(map[string]any)["team"].(map[string]any)["displayName"] = " "
			case "blank league":
				header["league"].(map[string]any)["name"] = ""
			}
			client := newScheduleMock(t, func(w http.ResponseWriter, _ *http.Request) { scheduleJSON(t, w, document) })
			got, err := client.Refresh(context.Background(), football.MatchRef{Source: football.SourceESPN, ID: "401905188"})
			if err == nil || got.Ref != (football.MatchRef{}) {
				t.Fatalf("unsafe refresh succeeded: %+v, %v", got, err)
			}
		})
	}
}

// TestScheduleRefreshValidatesBeforeHTTP keeps caller input out of arbitrary endpoint paths.
func TestScheduleRefreshValidatesBeforeHTTP(t *testing.T) {
	client := newScheduleMock(t, func(http.ResponseWriter, *http.Request) { t.Error("invalid refresh reached HTTP") })
	for _, ref := range []football.MatchRef{{Source: football.SourceESPN, ID: "../secret"}, {Source: football.SourceAPIFootball, ID: "401905188"}, {Source: football.SourceESPN}} {
		_, err := client.Refresh(context.Background(), ref)
		requireScheduleFailure(t, err, "summary", ScheduleInvalidRequest)
	}
}
