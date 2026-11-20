// Schedule acquisition tests route the fixed public URLs through localhost and never contact upstream services.
package espn

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
)

// scheduleRoundTripFunc keeps destination injection in tests, outside production URL construction.
type scheduleRoundTripFunc func(*http.Request) (*http.Response, error)

// RoundTrip implements a caller-owned transport without granting source responses URL authority.
func (f scheduleRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// newScheduleMock preserves each exact requested route while rewriting only its destination to localhost.
func newScheduleMock(t *testing.T, handler http.HandlerFunc, metadata ...http.HandlerFunc) *ScheduleClient {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v2/sports/soccer/leagues/") {
			if len(metadata) == 0 {
				http.NotFound(w, r)
			} else {
				metadata[0](w, r)
			}
			return
		}
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	local, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	transport := server.Client().Transport
	client, err := NewScheduleClient(&http.Client{Transport: scheduleRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		trusted := r.URL.Host == "site.api.espn.com" ||
			(r.URL.Host == "sports.core.api.espn.com" && strings.HasPrefix(r.URL.Path, "/v2/sports/soccer/leagues/") &&
				readerLeaguePattern.MatchString(strings.TrimPrefix(r.URL.Path, "/v2/sports/soccer/leagues/")) &&
				r.URL.Query().Get("lang") == "en" && r.URL.Query().Get("region") == "us" && len(r.URL.Query()) == 2)
		if r.URL.Scheme != "https" || !trusted || r.Method != http.MethodGet || r.Header.Get("Accept") != "application/json" {
			t.Errorf("unsafe schedule request: %s %s", r.Method, r.URL.Redacted())
		}
		copy := r.Clone(r.Context())
		copy.URL.Scheme, copy.URL.Host = local.Scheme, local.Host
		return transport.RoundTrip(copy)
	})}, RegisterMetrics(metrics.New(), &logging.TestEmitter{}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	return client
}

// scheduleJSON writes only synthetic sporting fixtures, not retained private payloads.
func scheduleJSON(t *testing.T, writer http.ResponseWriter, value any) {
	t.Helper()
	if err := json.NewEncoder(writer).Encode(value); err != nil {
		t.Error(err)
	}
}

// scheduleMembers models the retained teams wrapper with ESPN-native displayName fields.
func scheduleMembers(slug string, season int) map[string]any {
	return map[string]any{"sports": []any{map[string]any{
		"id": "600", "slug": "soccer", "leagues": []any{map[string]any{
			"id": "606", "slug": slug, "season": map[string]any{"year": season},
			"teams": []any{map[string]any{"team": map[string]any{"id": "660", "displayName": "United States"}}, map[string]any{"team": map[string]any{"id": "206", "displayName": "Canada"}}},
		}},
	}}}
}

// scheduleMemberLeague selects the one synthetic membership seed for focused mutations.
func scheduleMemberLeague(document map[string]any) map[string]any {
	return document["sports"].([]any)[0].(map[string]any)["leagues"].([]any)[0].(map[string]any)
}

// scheduleEvent mirrors the audited scoreboard identity, with separate season and stage values.
func scheduleEvent(id, league, date, home, away string) map[string]any {
	return map[string]any{
		"id": id, "uid": "s:600~l:" + league + "~e:" + id, "date": date,
		"season": map[string]any{"year": 2026, "type": 14558, "slug": "first-round"},
		"competitions": []any{map[string]any{
			"id": id, "date": date, "timeValid": true,
			"competitors": []any{
				map[string]any{"id": away, "homeAway": "away", "team": map[string]any{"id": away, "displayName": "Away"}},
				map[string]any{"id": home, "homeAway": "home", "team": map[string]any{"id": home, "displayName": "Home"}},
			},
		}},
	}
}

// scheduleCompetition selects a synthetic scoreboard's single oriented contest.
func scheduleCompetition(document map[string]any) map[string]any {
	return document["competitions"].([]any)[0].(map[string]any)
}

// scheduleSummary models the inline header accepted by the audited all/summary route.
func scheduleSummary(id, league, slug, date, home, away string) map[string]any {
	document := nativeDocument(id, home, away)
	header := document["header"].(map[string]any)
	header["league"] = map[string]any{"id": league, "slug": slug, "name": "Native competition"}
	competition := nativeCompetition(document)
	competition["date"] = date
	competition["status"] = map[string]any{"displayClock": "0'", "period": 0, "type": map[string]any{"name": "STATUS_SCHEDULED"}}
	// Schedule hydration must ignore incident completeness and malformed plays.
	document["keyEvents"] = "not an incident inventory"
	delete(document, "entities")
	return document
}

// TestScheduleMembershipPreservesNativeParticipants verifies source names, season routing and deterministic order.
func TestScheduleMembershipPreservesNativeParticipants(t *testing.T) {
	var calls int
	client := newScheduleMock(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/apis/site/v2/sports/soccer/fifa.world/teams" || r.URL.Query().Get("season") != "2026" || r.URL.Query().Get("limit") != "1000" || len(r.URL.Query()) != 2 {
			t.Errorf("wrong membership route: %s", r.URL)
		}
		scheduleJSON(t, w, scheduleMembers("fifa.world", 2026))
	})
	got, err := client.Membership(context.Background(), "fifa.world", 2026)
	want := []football.Team{{ID: "206", Name: "Canada"}, {ID: "660", Name: "United States"}}
	if err != nil || !reflect.DeepEqual(got, want) || calls != 1 {
		t.Fatalf("Membership = %+v, %v; calls=%d", got, err, calls)
	}
}

// TestScheduleDiscoverUsesMembershipAcrossCompetitions preserves national friendlies, cups and adjacent UTC dates.
func TestScheduleDiscoverUsesMembershipAcrossCompetitions(t *testing.T) {
	from := time.Date(2026, 10, 7, 0, 0, 0, 0, time.UTC)
	friend := scheduleEvent("401905188", "3922", "2026-10-07T00:00Z", "660", "206")
	cup := scheduleEvent("401928527", "3951", "2026-10-07T18:00Z", "133837", "1538")
	// A postponed nominal time stays source metadata, not an inferred start.
	scheduleCompetition(cup)["timeValid"] = false
	var mu sync.Mutex
	calls := make(map[string]int)
	client := newScheduleMock(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls[r.URL.Path+"?"+r.URL.RawQuery]++
		mu.Unlock()
		switch r.URL.Path {
		case "/apis/site/v2/sports/soccer/all/scoreboard":
			if r.URL.Query().Get("limit") != "1000" || len(r.URL.Query()) != 2 {
				t.Error("unbounded scoreboard query")
			}
			rows := []any{}
			switch r.URL.Query().Get("dates") {
			case "20261006":
				rows = []any{friend}
			case "20261007":
				rows = []any{friend, cup,
					scheduleEvent("401900000", "999", "2026-10-07T12:00Z", "100", "200"),
					scheduleEvent("401900001", "3922", "2026-10-08T00:00Z", "660", "206")}
			case "20261008":
			default:
				t.Errorf("unexpected source date %s", r.URL.Query().Get("dates"))
			}
			scheduleJSON(t, w, map[string]any{"leagues": []any{map[string]any{"calendar": []any{}}}, "events": rows})
		case "/apis/site/v2/sports/soccer/all/summary":
			switch r.URL.Query().Get("event") {
			case "401905188":
				scheduleJSON(t, w, scheduleSummary("401905188", "3922", "fifa.friendly", "2026-10-07T00:00Z", "660", "206"))
			case "401928527":
				document := scheduleSummary("401928527", "3951", "esp.copa_del_rey", "2026-10-07T18:00Z", "133837", "1538")
				nativeCompetition(document)["status"] = map[string]any{"type": map[string]any{"name": "STATUS_POSTPONED", "state": "post", "completed": false}}
				scheduleJSON(t, w, document)
			default:
				t.Errorf("hydrated an unselected event: %s", r.URL)
			}
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
		}
	})
	got, err := client.Discover(context.Background(), from, from.Add(24*time.Hour), []football.TeamID{"660", "1538"})
	if err != nil || len(got) != 2 {
		t.Fatalf("Discover = %+v, %v", got, err)
	}
	if got[0].Ref != (football.MatchRef{Source: football.SourceESPN, ID: "401905188"}) || got[0].Home.ID != "660" || got[0].Away.ID != "206" || got[0].Competition.Slug != "fifa.friendly" || *got[0].Competition.Season != 2026 || got[1].Phase != football.PhasePostponed {
		t.Fatalf("wrong native projection: %+v", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 5 {
		t.Fatalf("expected three date and two unique summary requests, got %v", calls)
	}
	for _, count := range calls {
		if count != 1 {
			t.Fatalf("duplicate source GET: %v", calls)
		}
	}
}

// TestScheduleFinishedVariants uses retained final-status names without inferring from completed/state flags.
func TestScheduleFinishedVariants(t *testing.T) {
	for _, name := range []string{"STATUS_FULL_TIME", "STATUS_FINAL_AET", "STATUS_FINAL_PEN"} {
		t.Run(name, func(t *testing.T) {
			document := scheduleSummary("401931660", "4002", "usa.usl.1", "2026-10-30T23:00Z", "9729", "22164")
			competition := nativeCompetition(document)
			period, display := 2, "90'+3'"
			if name == "STATUS_FINAL_AET" {
				period, display = 4, "120'+3'"
			}
			if name == "STATUS_FINAL_PEN" {
				period, display = 5, "120'"
			}
			competition["status"] = map[string]any{"displayClock": display, "period": period, "type": map[string]any{"name": name, "state": "post", "completed": true}}
			for index, raw := range competition["competitors"].([]any) {
				competitor := raw.(map[string]any)
				competitor["score"] = "1"
				if name == "STATUS_FINAL_PEN" {
					competitor["shootoutScore"] = 5 - index
					competitor["winner"] = index == 0
				}
			}
			expected := scheduleIdentity{id: "401931660", competition: "4002", home: "9729", away: "22164", kickoff: time.Date(2026, 10, 30, 23, 0, 0, 0, time.UTC), season: 2026}
			match, err := decodeScheduleSummary(nativeBytes(t, document), expected)
			if err != nil || match.Phase != football.PhaseFinished || match.Score.Home == nil || *match.Score.Home != 1 {
				t.Fatalf("final state: %+v, %v", match, err)
			}
			if name == "STATUS_FINAL_PEN" && (match.Shootout.Home == nil || *match.Shootout.Home != 5 || *match.Shootout.Away != 4 || match.ReportedWinner != "9729" || match.Clock.Period != football.PeriodShootout) {
				t.Fatalf("lost separate shootout result: %+v", match)
			}
		})
	}
}

// TestScheduleFinalNamesRetainStageWithoutPeriods accepts explicit knockout
// finals without inventing a clock period or downgrading their result to FT.
func TestScheduleFinalNamesRetainStageWithoutPeriods(t *testing.T) {
	for _, name := range []string{"STATUS_FINAL_AET", "STATUS_FINAL_PEN"} {
		for _, period := range []any{nil, 0, 1, 2, 99} {
			document := scheduleSummary("401931660", "4002", "usa.usl.1", "2026-10-30T23:00Z", "9729", "22164")
			nativeCompetition(document)["status"] = map[string]any{"displayClock": "120'", "period": period, "type": map[string]any{"name": name}}
			expected := scheduleIdentity{id: "401931660", competition: "4002", home: "9729", away: "22164", kickoff: time.Date(2026, 10, 30, 23, 0, 0, 0, time.UTC), season: 2026}
			match, err := decodeScheduleSummary(nativeBytes(t, document), expected)
			stage := football.FinalStageExtraTime
			if name == "STATUS_FINAL_PEN" {
				stage = football.FinalStagePenalties
			}
			if err != nil || match.Ref.ID != expected.id || match.FinalStage != stage || match.Clock.Period != football.PeriodUnknown {
				t.Fatalf("explicit final stage lost without a reliable period: %+v, %v", match, err)
			}
		}
	}
}

// TestScheduleDateAndHydrationBudgets bounds work before any selected-match hydration begins.
func TestScheduleDateAndHydrationBudgets(t *testing.T) {
	from := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	var boards, summaries int
	rows := []any{}
	client := newScheduleMock(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/apis/site/v2/sports/soccer/all/summary" {
			summaries++
			t.Error("hydration exceeded the selection budget")
			return
		}
		boards++
		scheduleJSON(t, w, map[string]any{"events": rows})
	})
	got, err := client.Discover(context.Background(), from, from.Add(scheduleWindowLimit), []football.TeamID{"660"})
	if err != nil || got == nil || len(got) != 0 || boards != 17 {
		t.Fatalf("maximum date query = %v, %v, boards=%d", got, err, boards)
	}
	boards = 0
	for index := range scheduleHydrateLimit + 1 {
		rows = append(rows, scheduleEvent(strconv.Itoa(401000000+index), "3922", "2026-11-01T18:00Z", "660", "206"))
	}
	got, err = client.Discover(context.Background(), from, from.Add(time.Hour*24), []football.TeamID{"660"})
	if got != nil || err == nil || summaries != 0 || boards != 4 {
		t.Fatalf("selection budget returned partial data: %v, %v, boards=%d summaries=%d", got, err, boards, summaries)
	}
}
