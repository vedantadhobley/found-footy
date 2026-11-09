// Schedule failure tests prevent uncertain inventories, malformed identities and denied requests from becoming usable empty results.
package espn

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
)

// requireScheduleFailure checks typed failures and rejects accidentally usable partial data.
func requireScheduleFailure(t *testing.T, err error, stage string, reason ScheduleFailure) {
	t.Helper()
	var failure *ScheduleError
	if !errors.As(err, &failure) || failure.Stage != stage || failure.Reason != reason {
		t.Fatalf("wanted %s/%s, got %v", stage, reason, err)
	}
}

// TestScheduleMembershipRefusesUncertainSeeds prevents partial rosters and automatic season substitution.
func TestScheduleMembershipRefusesUncertainSeeds(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"missing sports", func(document map[string]any) { delete(document, "sports") }},
		{"wrong sport", func(document map[string]any) { document["sports"].([]any)[0].(map[string]any)["id"] = "700" }},
		{"missing roster", func(document map[string]any) { delete(scheduleMemberLeague(document), "teams") }},
		{"null roster", func(document map[string]any) { scheduleMemberLeague(document)["teams"] = nil }},
		{"empty roster", func(document map[string]any) { scheduleMemberLeague(document)["teams"] = []any{} }},
		{"wrong slug", func(document map[string]any) { scheduleMemberLeague(document)["slug"] = "fifa.wwc" }},
		{"wrong season", func(document map[string]any) { scheduleMemberLeague(document)["season"] = map[string]any{"year": 2025} }},
		{"truncated count", func(document map[string]any) { document["count"] = 48 }},
		{"extra page", func(document map[string]any) { document["pageCount"] = 2 }},
		{"wrong page", func(document map[string]any) { document["pageIndex"] = 2 }},
		{"duplicate source team", func(document map[string]any) {
			league := scheduleMemberLeague(document)
			teams := league["teams"].([]any)
			league["teams"] = []any{teams[0], teams[0]}
		}},
		{"invalid team name", func(document map[string]any) {
			scheduleMemberLeague(document)["teams"].([]any)[0].(map[string]any)["team"].(map[string]any)["displayName"] = ""
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			document := scheduleMembers("fifa.world", 2026)
			test.mutate(document)
			client := newScheduleMock(t, func(w http.ResponseWriter, _ *http.Request) { scheduleJSON(t, w, document) })
			got, err := client.Membership(context.Background(), "fifa.world", 2026)
			if err == nil || got != nil {
				t.Fatalf("uncertain membership succeeded: %+v, %v", got, err)
			}
		})
	}
}

// TestScheduleBoardRefusesMissingTruncatedAndAmbiguousInventories covers the retained audit's fail-closed rules.
func TestScheduleBoardRefusesMissingTruncatedAndAmbiguousInventories(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]any, map[string]any)
	}{
		{"missing events", func(board, _ map[string]any) { delete(board, "events") }},
		{"null events", func(board, _ map[string]any) { board["events"] = nil }},
		{"full cap", func(board, _ map[string]any) { board["events"] = make([]any, scheduleInventoryLimit) }},
		{"total mismatch", func(board, _ map[string]any) { board["total"] = 2 }},
		{"negative count", func(board, _ map[string]any) { board["count"] = -1 }},
		{"extra page", func(board, _ map[string]any) { board["pageCount"] = 2 }},
		{"duplicate row", func(board, event map[string]any) { board["events"] = []any{event, event} }},
		{"UID mismatch", func(_, event map[string]any) { event["uid"] = "s:600~l:3922~e:401999999" }},
		{"missing competition id", func(_, event map[string]any) { event["uid"] = "s:600~e:401905188" }},
		{"unsafe match id", func(_, event map[string]any) { event["id"] = "../secret" }},
		{"missing season", func(_, event map[string]any) { delete(event, "season") }},
		{"date disagreement", func(_, event map[string]any) { event["date"] = "2026-10-08T00:00Z" }},
		{"wrong competition", func(_, event map[string]any) { scheduleCompetition(event)["id"] = "401999999" }},
		{"missing kickoff", func(_, event map[string]any) { delete(scheduleCompetition(event), "date") }},
		{"ambiguous side", func(_, event map[string]any) {
			scheduleCompetition(event)["competitors"].([]any)[0].(map[string]any)["homeAway"] = "home"
		}},
		{"foreign team id", func(_, event map[string]any) {
			scheduleCompetition(event)["competitors"].([]any)[0].(map[string]any)["id"] = "999"
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			event := scheduleEvent("401905188", "3922", "2026-10-07T00:00Z", "660", "206")
			board := map[string]any{"events": []any{event}}
			test.mutate(board, event)
			got, err := decodeScheduleBoard(nativeBytes(t, board))
			if err == nil || got != nil {
				t.Fatalf("uncertain board succeeded: %+v, %v", got, err)
			}
		})
	}
}

// TestScheduleSummaryRequiresTheSelectedIdentity rejects orientation, competition and reschedule disagreements.
func TestScheduleSummaryRequiresTheSelectedIdentity(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"wrong match", func(d map[string]any) { d["header"].(map[string]any)["id"] = "401999999" }},
		{"wrong competition", func(d map[string]any) { d["header"].(map[string]any)["league"].(map[string]any)["id"] = "999" }},
		{"unsafe competition slug", func(d map[string]any) {
			d["header"].(map[string]any)["league"].(map[string]any)["slug"] = "../fifa.friendly"
		}},
		{"wrong year", func(d map[string]any) { d["header"].(map[string]any)["season"] = map[string]any{"year": 2027} }},
		{"kickoff correction", func(d map[string]any) { nativeCompetition(d)["date"] = "2026-10-07T00:15Z" }},
		{"orientation reversed", func(d map[string]any) {
			for _, raw := range nativeCompetition(d)["competitors"].([]any) {
				competitor := raw.(map[string]any)
				if competitor["homeAway"] == "home" {
					competitor["homeAway"] = "away"
				} else {
					competitor["homeAway"] = "home"
				}
			}
		}},
		{"remote reference", func(d map[string]any) {
			nativeCompetition(d)["competitors"].([]any)[0].(map[string]any)["team"] = map[string]any{"$ref": "https://example.invalid/secret"}
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			document := scheduleSummary("401905188", "3922", "fifa.friendly", "2026-10-07T00:00Z", "660", "206")
			test.mutate(document)
			expected := scheduleIdentity{id: "401905188", competition: "3922", home: "660", away: "206", kickoff: time.Date(2026, 10, 7, 0, 0, 0, 0, time.UTC), season: 2026}
			got, err := decodeScheduleSummary(nativeBytes(t, document), expected)
			if err == nil || got.Ref.ID != "" {
				t.Fatalf("conflicting summary succeeded: %+v, %v", got, err)
			}
		})
	}
}

// TestScheduleHTTPFailuresStayTypedBoundedAndUnretried also proves redirect targets never receive requests.
func TestScheduleHTTPFailuresStayTypedBoundedAndUnretried(t *testing.T) {
	for _, code := range []int{http.StatusFound, http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			var calls atomic.Int32
			client := newScheduleMock(t, func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.Header().Set("Retry-After", "120")
				w.Header().Set("Location", "https://example.invalid/secret")
				w.WriteHeader(code)
				_, _ = io.WriteString(w, "private upstream body")
			})
			got, err := client.Membership(context.Background(), "fifa.world", 2026)
			reason := ScheduleHTTP
			switch code {
			case http.StatusUnauthorized, http.StatusForbidden:
				reason = ScheduleAccess
			case http.StatusTooManyRequests:
				reason = ScheduleRateLimited
			}
			requireScheduleFailure(t, err, "membership", reason)
			var failure *ScheduleError
			if !errors.As(err, &failure) || failure.HTTPStatus != code || failure.RetryAfter != 2*time.Minute || got != nil || calls.Load() != 1 || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "example") {
				t.Fatalf("lost bounded status/backoff: %v, calls=%d", err, calls.Load())
			}
		})
	}
}

// TestScheduleHTTPRejectsUnsafeJSON uses the acquisition boundary, not just permissive typed unmarshalling.
func TestScheduleHTTPRejectsUnsafeJSON(t *testing.T) {
	for _, body := range []string{`{"sports":[],"sports":[]}`, `{} {}`, `null`, `[]`, string([]byte{0xff}), strings.Repeat("x", scheduleBodyLimit+1)} {
		client := newScheduleMock(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) })
		got, err := client.Membership(context.Background(), "fifa.world", 2026)
		requireScheduleFailure(t, err, "membership", ScheduleDocument)
		if got != nil {
			t.Fatal("invalid JSON became a usable roster")
		}
	}
}

// TestScheduleCancellationAndDeadlinesAreUsable preserves errors.Is without exposing underlying transport text.
func TestScheduleCancellationAndDeadlinesAreUsable(t *testing.T) {
	for _, duringBody := range []bool{false, true} {
		t.Run(map[bool]string{false: "transport", true: "body"}[duringBody], func(t *testing.T) {
			client := newScheduleMock(t, func(w http.ResponseWriter, r *http.Request) {
				if duringBody {
					w.WriteHeader(http.StatusOK)
					w.(http.Flusher).Flush()
				}
				<-r.Context().Done()
			})
			client.http.Timeout = 20 * time.Millisecond
			got, err := client.Membership(context.Background(), "fifa.world", 2026)
			if got != nil || !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("deadline cause lost duringBody=%t: %v", duringBody, err)
			}
		})
	}
	client := newScheduleMock(t, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.Membership(ctx, "fifa.world", 2026); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation cause lost: %v", err)
	}
}

// TestSchedulePartialHydrationNeverEscapes prevents successful early rows from masking a later source failure.
func TestSchedulePartialHydrationNeverEscapes(t *testing.T) {
	client := newScheduleMock(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/scoreboard") {
			scheduleJSON(t, w, map[string]any{"events": []any{
				scheduleEvent("401905188", "3922", "2026-10-07T00:00Z", "660", "206"),
				scheduleEvent("401905189", "3922", "2026-10-07T00:30Z", "660", "206"),
			}})
		} else if r.URL.Query().Get("event") == "401905188" {
			scheduleJSON(t, w, scheduleSummary("401905188", "3922", "fifa.friendly", "2026-10-07T00:00Z", "660", "206"))
		} else {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	})
	from := time.Date(2026, 10, 7, 0, 0, 0, 0, time.UTC)
	got, err := client.Discover(context.Background(), from, from.Add(time.Hour), []football.TeamID{"660"})
	if got != nil || err == nil {
		t.Fatalf("partial hydration escaped: %+v, %v", got, err)
	}
	requireScheduleFailure(t, err, "summary", ScheduleHTTP)
}

// TestScheduleConflictingDateCopiesFailBeforeHydration refuses a reschedule observed midway through discovery.
func TestScheduleConflictingDateCopiesFailBeforeHydration(t *testing.T) {
	client := newScheduleMock(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/scoreboard") {
			t.Error("conflicting date copies triggered hydration")
			return
		}
		kickoff := "2026-10-07T00:00Z"
		if r.URL.Query().Get("dates") == "20261007" {
			kickoff = "2026-10-07T00:15Z"
		}
		scheduleJSON(t, w, map[string]any{"events": []any{scheduleEvent("401905188", "3922", kickoff, "660", "206")}})
	})
	from := time.Date(2026, 10, 7, 0, 0, 0, 0, time.UTC)
	got, err := client.Discover(context.Background(), from, from.Add(time.Hour), []football.TeamID{"660"})
	if got != nil {
		t.Fatalf("conflicting inventory escaped: %+v", got)
	}
	requireScheduleFailure(t, err, "scoreboard", ScheduleConflict)
}

// TestScheduleConstructorAndInputsDoNotStartWork keeps invalid source routing away from HTTP.
func TestScheduleConstructorAndInputsDoNotStartWork(t *testing.T) {
	if _, err := NewScheduleClient(nil, nil); err == nil {
		t.Fatal("missing instruments accepted")
	}
	original := &http.Client{Timeout: time.Hour, CheckRedirect: func(*http.Request, []*http.Request) error { return nil }}
	client, err := NewScheduleClient(original, RegisterMetrics(metrics.New(), &logging.TestEmitter{}))
	if err != nil || client.http.Timeout != readerHTTPTimeout || original.Timeout != time.Hour {
		t.Fatalf("constructor mutated caller or lost bounds: %v", err)
	}
	t.Cleanup(client.Close)
	client.http.Transport = scheduleRoundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Error("invalid input reached network")
		return nil, errors.New("private transport failure")
	})
	for _, slug := range []string{"../eng.1", "https://example.invalid", "eng.1?key=secret", "eng", ""} {
		if _, err := client.Membership(context.Background(), slug, 2026); err == nil {
			t.Errorf("unsafe slug accepted %q", slug)
		}
	}
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	for _, until := range []time.Time{from, from.Add(-time.Hour), from.Add(scheduleWindowLimit + time.Nanosecond)} {
		if _, err := client.Discover(context.Background(), from, until, []football.TeamID{"660"}); err == nil {
			t.Error("invalid discovery window accepted")
		}
	}
	for _, ids := range [][]football.TeamID{nil, {"../660"}, make([]football.TeamID, scheduleTrackedLimit+1)} {
		if _, err := client.Discover(context.Background(), from, from.Add(time.Hour), ids); err == nil {
			t.Error("invalid tracked-team input accepted")
		}
	}
}
