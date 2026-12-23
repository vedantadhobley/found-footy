// Terminal site/Core contract regressions use synthetic, deliberately reordered participants.
package espn

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
)

const terminalTestPlay = "sports.core.api.espn.com/v2/sports/soccer/leagues/uefa.champions/events/123/competitions/123/plays/71"
const terminalTestSeason = "http://sports.core.api.espn.com/v2/sports/soccer/leagues/uefa.champions/seasons/2026"

// terminalSiteFixture mirrors the inline, role-free site response; the first player is NOT the scorer.
func terminalSiteFixture() (map[string]any, map[string]any) {
	doc := nativeDocument("123", "10", "20")
	nativeCompetition(doc)["status"] = map[string]any{"type": map[string]any{"name": "STATUS_FULL_TIME"}}
	play := nativePlay("71", "70", "goal", "10", "39'", 1, true)
	play["team"] = map[string]any{"id": "10"}
	play["participants"] = []any{
		map[string]any{"athlete": map[string]any{"id": "33", "displayName": "Assist"}},
		map[string]any{"athlete": map[string]any{"id": "44", "displayName": "Scorer"}},
	}
	doc["keyEvents"] = []any{play}
	return doc, play
}

// terminalCoreFixture pairs explicit roles and affiliations with independently scoped identities.
func terminalCoreFixture() string {
	return `{"$ref":"http://` + terminalTestPlay + `?lang=en&region=us","id":"71","type":{"id":"70"},
	"valid":true,"period":{"number":1},"clock":{"displayValue":"39'"},
	"team":{"$ref":"` + terminalTestSeason + `/teams/10"},"homeScore":1,"awayScore":0,
	"participants":[{"type":"scorer","athlete":{"$ref":"` + terminalTestSeason + `/athletes/44"},"team":{"$ref":"` + terminalTestSeason + `/teams/10"}},
	{"type":"assister","athlete":{"$ref":"` + terminalTestSeason + `/athletes/33"},"team":{"$ref":"` + terminalTestSeason + `/teams/10"}}]}`
}

// readTerminalFixture rejects any unexpected destination or request count without using the network.
func readTerminalFixture(t *testing.T, doc map[string]any, detail string, status int) (Result, error) {
	t.Helper()
	r, err := NewReader(RegisterMetrics(metrics.New(), &logging.TestEmitter{}))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	calls := 0
	r.http.Transport = scheduleRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		body, code := string(nativeBytes(t, doc)), http.StatusOK
		want := scheduleSiteBase + "all/summary?event=123"
		if calls == 1 && status != 0 {
			body, code = detail, status
			want = "https://" + terminalTestPlay + "?lang=en&region=us"
		}
		if calls > 1 || req.Method != http.MethodGet || req.URL.String() != want {
			t.Fatalf("unexpected request %d: %s", calls, req.URL)
		}
		calls++
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Retry-After": {"900"}}}, nil
	})
	result, err := r.ReadTerminalSummary(t.Context(), ReaderTopic{MatchID: "123", League: "uefa.champions"})
	if (status == 0 && calls != 1) || (status != 0 && calls != 2) {
		t.Fatalf("unexpected requests: %d", calls)
	}
	return result, err
}

// TestTerminalRoleJoin requires exact role IDs, team affiliation and historical score, not just a successful request.
func TestTerminalRoleJoin(t *testing.T) {
	doc, _ := terminalSiteFixture()
	result, err := readTerminalFixture(t, doc, terminalCoreFixture(), 200)
	if err != nil {
		t.Fatal(err)
	}
	i := nativeOnlyIncident(t, result)
	if i.Actor == nil || i.Actor.ID != "44" || i.Actor.TeamID != "10" || i.Assist == nil || i.Assist.ID != "33" ||
		i.ScoreAfter.Home == nil || *i.ScoreAfter.Home != 1 || i.ScoreAfter.Away == nil || *i.ScoreAfter.Away != 0 {
		t.Fatalf("incorrect joined facts: %+v", i)
	}
}

// TestTerminalCoreRoleAliases mirrors Augsburg–Paderborn's own goal and
// second yellow. Core's labels alone are insufficient in a live document.
func TestTerminalCoreRoleAliases(t *testing.T) {
	for _, tc := range []struct {
		name, playType, slug, role, team string
		wantOK                           bool
	}{
		{"own-goal", "97", "own-goal", "scorer", "20", true},
		{"own-goal-credited-side", "97", "own-goal", "scorer", "10", false},
		{"own-goal-unrelated-side", "97", "own-goal", "scorer", "30", false},
		{"own-goal-wrong-role", "97", "own-goal", "carded", "20", false},
		{"second-yellow", "93", "red-card", "carded", "10", true},
		{"dismissal-other-side", "93", "red-card", "carded", "20", false},
		{"dismissal-wrong-role", "93", "red-card", "scorer", "10", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, play := terminalSiteFixture()
			play["type"] = map[string]any{"id": tc.playType, "slug": tc.slug}
			play["scoringPlay"] = tc.playType == "97"
			if tc.playType == "93" {
				play["text"] = "Second yellow card to Player (Home)."
			}
			participant := map[string]any{"athlete": map[string]any{"id": "44", "displayName": "Player"}}
			play["participants"] = []any{participant}
			detail := `{"$ref":"http://` + terminalTestPlay + `","id":"71","type":{"id":"` + tc.playType + `"},
				"valid":true,"period":{"number":1},"clock":{"displayValue":"39'"},
				"team":{"$ref":"` + terminalTestSeason + `/teams/10"},"homeScore":1,"awayScore":0,
				"participants":[{"type":"` + tc.role + `","athlete":{"$ref":"` + terminalTestSeason + `/athletes/44"},
				"team":{"$ref":"` + terminalTestSeason + `/teams/` + tc.team + `"}}]}`
			result, err := readTerminalFixture(t, doc, detail, http.StatusOK)
			if !tc.wantOK {
				var failure *ReaderError
				if !errors.As(err, &failure) || failure.Reason != FailureDocument {
					t.Fatalf("accepted conflicting actor: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			i := nativeOnlyIncident(t, result)
			if i.TeamID != "10" || i.Actor == nil || i.Actor.ID != "44" || string(i.Actor.TeamID) != tc.team {
				t.Fatalf("wrong credited team or actor: %+v", i)
			}
			if tc.playType == "97" && i.GoalType != football.GoalOwn ||
				tc.playType == "93" && i.DismissalType != football.DismissalSecondYellow {
				t.Fatalf("lost incident subtype: %+v", i)
			}
			athlete := participant["athlete"].(map[string]any)
			athlete["team"] = map[string]any{"id": "30"}
			if _, err := readTerminalFixture(t, doc, detail, http.StatusOK); err == nil {
				t.Fatal("Core affiliation overrode a conflicting site affiliation")
			}
			athlete["team"] = map[string]any{"id": tc.team}
			participant["type"] = tc.role
			if !nativeHasIssue(nativeDecode(t, doc), ReasonActor, "71") {
				t.Fatal("Core-only role leaked into native decoding")
			}
		})
	}
}

// TestTerminalRoleConflicts protects the fixed origin, role join and classified refusal path.
func TestTerminalRoleConflicts(t *testing.T) {
	for _, tc := range []struct{ name, before, after string }{
		{"wrong-play", "/plays/71", "/plays/72"},
		{"different-team", "/teams/10", "/teams/20"},
		{"other-host", "sports.core.api.espn.com", "example.org"},
		{"other-season", "/seasons/2026", "/seasons/2025"},
		{"duplicate-athlete", "/athletes/44", "/athletes/33"},
		{"missing-athlete", "/athletes/44", "/athletes/55"},
		{"no-scorer", "scorer", "assister"},
		{"other-type", `"id":"70"`, `"id":"97"`},
		{"invalid", `"valid":true`, `"valid":false`},
		{"period", `"number":1`, `"number":2`},
		{"clock", "39'", "40'"},
		{"score-conflict", `"homeScore":1`, `"homeScore":0`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, play := terminalSiteFixture()
			play["homeScore"] = 1
			_, err := readTerminalFixture(t, doc, strings.Replace(terminalCoreFixture(), tc.before, tc.after, 1), 200)
			var failure *ReaderError
			if !errors.As(err, &failure) || failure.Reason != FailureDocument {
				t.Fatalf("accepted contradictory evidence: %v", err)
			}
		})
	}
	for status, reason := range map[int]ReaderFailure{403: FailureAccess, 429: FailureRateLimited} {
		doc, _ := terminalSiteFixture()
		_, err := readTerminalFixture(t, doc, "", status)
		var failure *ReaderError
		if !errors.As(err, &failure) || failure.Reason != reason || (status == 429 && failure.RetryAfter <= 0) {
			t.Fatalf("lost HTTP classification: %+v", failure)
		}
	}
}

// TestTerminalRoleRequestBudget verifies early rejection before any play requests.
func TestTerminalRoleRequestBudget(t *testing.T) {
	for _, name := range []string{"already-labeled", "live", "other-league", "mixed", "over-limit"} {
		t.Run(name, func(t *testing.T) {
			doc, play := terminalSiteFixture()
			p := play["participants"].([]any)
			switch name {
			case "already-labeled":
				p[0].(map[string]any)["type"] = "assister"
				p[1].(map[string]any)["type"] = "scorer"
			case "live":
				nativeCompetition(doc)["status"] = nativeCompetition(nativeDocument("123", "10", "20"))["status"]
			case "other-league":
				doc["header"].(map[string]any)["league"].(map[string]any)["slug"] = "ita.1"
			case "mixed":
				p[1].(map[string]any)["type"] = "scorer"
			case "over-limit":
				for n := range maxTerminalRoleLookups {
					_, additional := terminalSiteFixture()
					additional["id"] = strconv.Itoa(100 + n)
					doc["keyEvents"] = append(doc["keyEvents"].([]any), additional)
				}
			}
			_, err := readTerminalFixture(t, doc, "", 0)
			if (err == nil) != (name == "already-labeled") {
				t.Fatalf("unexpected result: %v", err)
			}
		})
	}
}
