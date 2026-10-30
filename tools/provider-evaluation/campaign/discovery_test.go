// Discovery regressions keep uncertain mappings and unavailable coverage explicit.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type discoveryWire struct {
	bodies   map[string]string
	statuses map[string]int
	headers  map[string]http.Header
	calls    map[string]int
}

// RoundTrip is an in-memory endpoint model; tests never contact either source.
func (w *discoveryWire) RoundTrip(r *http.Request) (*http.Response, error) {
	key := "found"
	if r.URL.Host == "site.api.espn.com" {
		if strings.HasSuffix(r.URL.Path, "/scoreboard") {
			key = "board:" + r.URL.Query().Get("dates")
		} else {
			key = "summary:" + r.URL.Query().Get("event")
		}
	}
	w.calls[key]++
	status := w.statuses[key]
	if status == 0 {
		status = http.StatusOK
	}
	body := w.bodies[key]
	if body == "" {
		body = `{"events":[]}`
	}
	return &http.Response{StatusCode: status, Header: w.headers[key], Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

// discoveryJSON builds finite sporting fixtures without copying raw responses.
func discoveryJSON(value any) string {
	b, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// discoverySourceEvent represents one exact, oriented ESPN competition.
func discoverySourceEvent(id, kickoff, home, away string) map[string]any {
	return map[string]any{"id": id, "competitions": []any{map[string]any{
		"id": id, "date": kickoff, "competitors": []any{
			map[string]any{"homeAway": "home", "team": map[string]any{"id": "11", "displayName": home}},
			map[string]any{"homeAway": "away", "team": map[string]any{"id": "22", "displayName": away}},
		},
	}}}
}

// discoverySummaryJSON gives the summary its own competition corroboration.
func discoverySummaryJSON(event map[string]any, slug string) string {
	return discoveryJSON(map[string]any{"header": map[string]any{"id": event["id"], "league": map[string]any{"slug": slug}, "competitions": event["competitions"]}})
}

// discoveryScaffold returns one reviewed alias pair plus independently mutable
// source responses and time. Neither source's names are normalized in the pair.
func discoveryScaffold(t *testing.T) (*Discovery, *discoveryWire, FoundFixture, *time.Time) {
	t.Helper()
	now := time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
	f := FoundFixture{ID: 123, Kickoff: now.Add(6 * time.Hour), Home: Team{ID: 1, Name: "Le Havre"}, Away: Team{ID: 2, Name: "Paris Saint Germain"}, League: League{ID: 61, Name: "Ligue 1"}, State: "staging"}
	e := discoverySourceEvent("401000001", "2026-10-30T18:00Z", "Le Havre AC", "Paris Saint-Germain")
	w := &discoveryWire{bodies: map[string]string{
		"found": discoveryJSON([]FoundFixture{f}), "board:20261030": discoveryJSON(map[string]any{"events": []any{e}}), "summary:401000001": discoverySummaryJSON(e, "fra.1"),
	}, statuses: make(map[string]int), headers: make(map[string]http.Header), calls: make(map[string]int)}
	d, err := NewDiscovery("http://found.test", &http.Client{Transport: w})
	if err != nil {
		t.Fatal(err)
	}
	d.now = func() time.Time { return now }
	return d, w, f, &now
}

// TestDiscoveryVerifiedPairPreservesExactNames exercises the published entry
// point, both source IDs, exact output names and adjacent-date board discovery.
func TestDiscoveryVerifiedPairPreservesExactNames(t *testing.T) {
	d, w, f, now := discoveryScaffold(t)
	got, err := d.Discover(context.Background(), *now, now.Add(24*time.Hour))
	if err != nil || len(got.Pairs) != 1 || len(got.Gaps) != 0 {
		t.Fatalf("pair discovery: %+v %v", got, err)
	}
	p := got.Pairs[0]
	if p.Fixture != f || p.EventID != "401000001" || p.LeagueSlug != "fra.1" || p.ESPNHome != "Le Havre AC" || p.ESPNAway != "Paris Saint-Germain" {
		t.Fatalf("source identity changed: %+v", p)
	}
	if w.calls["board:20261029"] != 1 || w.calls["board:20261031"] != 1 {
		t.Fatal("adjacent discovery dates were not checked")
	}
	// ESPN lists a post-midnight UTC kickoff on the previous discovery date.
	f.Kickoff = time.Date(2026, 10, 31, 0, 30, 0, 0, time.UTC)
	e := discoverySourceEvent("401000002", "2026-10-31T00:30Z", "Le Havre AC", "Paris Saint-Germain")
	w.bodies["found"] = discoveryJSON([]FoundFixture{f})
	w.bodies["board:20261030"] = discoveryJSON(map[string]any{"events": []any{e}})
	w.bodies["summary:401000002"] = discoverySummaryJSON(e, "fra.1")
	*now = now.Add(11 * time.Minute)
	got, err = d.Discover(context.Background(), *now, now.Add(24*time.Hour))
	if err != nil || len(got.Pairs) != 1 || got.Pairs[0].EventID != "401000002" {
		t.Fatalf("previous-date match missing: %+v %v", got, err)
	}
}

// TestDiscoveryCacheDoesNotCacheFoundSnapshot verifies each scheduled cycle
// sees new canonical fixtures without repeating unchanged external requests.
func TestDiscoveryCacheDoesNotCacheFoundSnapshot(t *testing.T) {
	d, w, _, now := discoveryScaffold(t)
	from, until := *now, now.Add(24*time.Hour)
	for i := 0; i < 2; i++ {
		got, err := d.Discover(context.Background(), from, until)
		if err != nil || len(got.Pairs) != 1 {
			t.Fatalf("cached discovery: %+v %v", got, err)
		}
	}
	if w.calls["found"] != 2 || w.calls["board:20261030"] != 1 || w.calls["summary:401000001"] != 1 {
		t.Fatalf("unexpected cache requests: %+v", w.calls)
	}
	*now = now.Add(11 * time.Minute)
	_, _ = d.Discover(context.Background(), from, until)
	if w.calls["board:20261030"] != 2 || w.calls["summary:401000001"] != 1 {
		t.Fatalf("board TTL changed identity caching: %+v", w.calls)
	}
	*now = now.Add(25 * time.Hour)
	_, _ = d.Discover(context.Background(), from, until)
	if w.calls["summary:401000001"] != 2 {
		t.Fatalf("summary identity did not expire: %+v", w.calls)
	}
}

// TestDiscoveryBoardChangeInvalidatesCachedSummary makes a rescheduled source
// identity override the successful summary cache instead of waiting 24 hours.
func TestDiscoveryBoardChangeInvalidatesCachedSummary(t *testing.T) {
	d, w, f, now := discoveryScaffold(t)
	from, until := *now, now.Add(24*time.Hour)
	if got, err := d.Discover(context.Background(), from, until); err != nil || len(got.Pairs) != 1 {
		t.Fatalf("initial pair: %+v %v", got, err)
	}
	f.Kickoff = f.Kickoff.Add(time.Hour)
	e := discoverySourceEvent("401000001", "2026-10-30T19:00Z", "Le Havre AC", "Paris Saint-Germain")
	w.bodies["found"] = discoveryJSON([]FoundFixture{f})
	w.bodies["board:20261030"] = discoveryJSON(map[string]any{"events": []any{e}})
	w.bodies["summary:401000001"] = discoverySummaryJSON(e, "fra.1")
	*now = now.Add(11 * time.Minute)
	got, err := d.Discover(context.Background(), from, until)
	if err != nil || len(got.Pairs) != 1 || got.Pairs[0].Fixture.Kickoff != f.Kickoff || w.calls["summary:401000001"] != 2 {
		t.Fatalf("stale identity cache after reschedule: %+v %v %+v", got, err, w.calls)
	}
}

// TestDiscoveryRejectsManyToOnePair prevents two different canonical IDs from
// silently recording against one ESPN game even if their names/clock agree.
func TestDiscoveryRejectsManyToOnePair(t *testing.T) {
	d, w, first, now := discoveryScaffold(t)
	second := first
	second.ID++
	w.bodies["found"] = discoveryJSON([]FoundFixture{first, second})
	got, err := d.Discover(context.Background(), *now, now.Add(24*time.Hour))
	if err != nil || len(got.Pairs) != 0 || len(got.Gaps) != 2 {
		t.Fatalf("many-to-one source identity accepted: %+v %v", got, err)
	}
	for _, gap := range got.Gaps {
		if gap.Reason != "ambiguous_found_pair" {
			t.Fatalf("wrong source ownership reason: %+v", gap)
		}
	}
}

// TestDiscoverySummaryBudgetDefersInsteadOfDropping bounds new network work
// while cached successes let a subsequent cycle cover the deferred fixture.
func TestDiscoverySummaryBudgetDefersInsteadOfDropping(t *testing.T) {
	d, w, f, now := discoveryScaffold(t)
	var fixtures []FoundFixture
	var sourceRows []any
	for i := 0; i <= maxSummaryRequests; i++ {
		entry := f
		entry.ID = int64(i + 1)
		entry.Home.Name = fmt.Sprintf("Home %d", i)
		entry.Away.Name = fmt.Sprintf("Away %d", i)
		fixtures = append(fixtures, entry)
		id := fmt.Sprint(401000001 + i)
		e := discoverySourceEvent(id, "2026-10-30T18:00Z", entry.Home.Name, entry.Away.Name)
		sourceRows = append(sourceRows, e)
		w.bodies["summary:"+id] = discoverySummaryJSON(e, "fra.1")
	}
	w.bodies["found"] = discoveryJSON(fixtures)
	w.bodies["board:20261030"] = discoveryJSON(map[string]any{"events": sourceRows})
	got, err := d.Discover(context.Background(), *now, now.Add(24*time.Hour))
	if err != nil || len(got.Pairs) != maxSummaryRequests || len(got.Gaps) != 1 || got.Gaps[0].Reason != "espn_summary_budget_exhausted" {
		t.Fatalf("new-summary budget not enforced: pairs=%d gaps=%+v err=%v", len(got.Pairs), got.Gaps, err)
	}
	got, err = d.Discover(context.Background(), *now, now.Add(24*time.Hour))
	if err != nil || len(got.Pairs) != len(fixtures) || len(got.Gaps) != 0 {
		t.Fatalf("deferred fixture did not recover: pairs=%d gaps=%+v err=%v", len(got.Pairs), got.Gaps, err)
	}
}

// TestDiscoveryRefusesUncertainMappings covers ambiguity, mismatched source
// identities, unsupported competitions and orientation without fuzzy fallback.
func TestDiscoveryRefusesUncertainMappings(t *testing.T) {
	for _, tc := range []struct {
		name, reason string
		change       func(*discoveryWire, FoundFixture)
	}{
		{"unknown competition", "competition_unmapped", func(w *discoveryWire, f FoundFixture) {
			f.League.ID = 206
			w.bodies["found"] = discoveryJSON([]FoundFixture{f})
		}},
		{"duplicate found identity", "duplicate_found_fixture", func(w *discoveryWire, f FoundFixture) {
			w.bodies["found"] = discoveryJSON([]FoundFixture{f, f})
		}},
		{"no location matching", "espn_event_not_matched", func(w *discoveryWire, f FoundFixture) {
			f.Home.Name = "Havre"
			w.bodies["found"] = discoveryJSON([]FoundFixture{f})
		}},
		{"no orientation swap", "espn_event_not_matched", func(w *discoveryWire, f FoundFixture) {
			f.Home, f.Away = f.Away, f.Home
			w.bodies["found"] = discoveryJSON([]FoundFixture{f})
		}},
		{"competition mismatch", "competition_mismatch", func(w *discoveryWire, _ FoundFixture) {
			e := discoverySourceEvent("401000001", "2026-10-30T18:00Z", "Le Havre AC", "Paris Saint-Germain")
			w.bodies["summary:401000001"] = discoverySummaryJSON(e, "eng.w.1")
		}},
		{"summary identity changed", "espn_summary_identity_changed", func(w *discoveryWire, _ FoundFixture) {
			e := discoverySourceEvent("401000001", "2026-10-30T18:00Z", "Other Club", "Paris Saint-Germain")
			w.bodies["summary:401000001"] = discoverySummaryJSON(e, "fra.1")
		}},
		{"ambiguous ESPN pair", "ambiguous_espn_pair", func(w *discoveryWire, _ FoundFixture) {
			a := discoverySourceEvent("401000001", "2026-10-30T18:00Z", "Le Havre AC", "Paris Saint-Germain")
			b := discoverySourceEvent("401000002", "2026-10-30T18:00Z", "Le Havre AC", "Paris Saint-Germain")
			w.bodies["board:20261030"] = discoveryJSON(map[string]any{"events": []any{a, b}})
			w.bodies["summary:401000002"] = discoverySummaryJSON(b, "fra.1")
		}},
		{"unverified second candidate", "espn_summary_unavailable", func(w *discoveryWire, _ FoundFixture) {
			a := discoverySourceEvent("401000001", "2026-10-30T18:00Z", "Le Havre AC", "Paris Saint-Germain")
			b := discoverySourceEvent("401000002", "2026-10-30T18:00Z", "Le Havre AC", "Paris Saint-Germain")
			w.bodies["board:20261030"] = discoveryJSON(map[string]any{"events": []any{a, b}})
			w.statuses["summary:401000002"] = http.StatusServiceUnavailable
		}},
		{"truncation metadata", "espn_scoreboard_truncated", func(w *discoveryWire, _ FoundFixture) {
			w.bodies["board:20261030"] = `{"events":[],"count":1001}`
		}},
		{"limit-sized inventory", "espn_scoreboard_truncated", func(w *discoveryWire, _ FoundFixture) {
			w.bodies["board:20261030"] = discoveryJSON(map[string]any{"events": make([]any, 1000)})
		}},
		{"missing inventory is not empty", "espn_scoreboard_inventory_missing", func(w *discoveryWire, _ FoundFixture) {
			w.bodies["board:20261030"] = `{"events":null}`
		}},
		{"body cap", "espn_scoreboard_unavailable", func(w *discoveryWire, _ FoundFixture) {
			w.bodies["board:20261030"] = strings.Repeat("x", discoveryBodyLimit+1)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, w, f, now := discoveryScaffold(t)
			tc.change(w, f)
			got, err := d.Discover(context.Background(), *now, now.Add(24*time.Hour))
			if err != nil || len(got.Pairs) != 0 || len(got.Gaps) != 1 || got.Gaps[0].Reason != tc.reason {
				t.Fatalf("uncertain pair accepted or reason lost: %+v %v", got, err)
			}
			if tc.name == "unknown competition" && len(w.calls) != 1 {
				t.Fatal("unmapped competition caused an external request")
			}
		})
	}
}

// TestDiscoveryDenialsAndRetryAfterAreActionable keeps access restrictions
// distinct from missing fixtures and preserves numeric/date quota feedback.
func TestDiscoveryDenialsAndRetryAfterAreActionable(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			d, w, _, now := discoveryScaffold(t)
			w.statuses["board:20261030"] = status
			w.headers["board:20261030"] = http.Header{"Retry-After": []string{"120"}}
			_, err := d.Discover(context.Background(), *now, now.Add(24*time.Hour))
			var typed *DiscoveryHTTPError
			if !errors.As(err, &typed) || typed.StatusCode != status || typed.RetryAfter != 2*time.Minute {
				t.Fatalf("lost status/backoff: %v", err)
			}
			if errors.Is(err, ErrDiscoveryAccessRestricted) != (status != http.StatusTooManyRequests) {
				t.Fatalf("incorrect denied-access classification: %v", err)
			}
			if w.calls["board:20261031"] != 0 {
				t.Fatal("continued source requests after campaign-wide feedback")
			}
		})
	}
}

// TestDiscoveryAliasBoundary refuses semantic token removal and broad accent
// folding while accepting the particular observed, declared spelling pairs.
func TestDiscoveryAliasBoundary(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"Paris Saint Germain", "Paris Saint-Germain", true},
		{"Le Havre", "Le Havre AC", true},
		{"Atletico Madrid", "Atlético Madrid", true},
		{"Unknown Club", "Unknown Club FC", false},
		{"United", "Manchester United", false},
		{"Atletico Other", "Atlético Other", false},
		{"---", "???", false},
	} {
		if got := sameTeamName(tc.a, tc.b); got != tc.want {
			t.Errorf("name boundary %q / %q = %t", tc.a, tc.b, got)
		}
	}
	for _, slug := range []string{"eng.league_cup", "esp.copa_del_rey", "ger.dfb_pokal", "uefa.europa.conf"} {
		if !sourceLeaguePattern.MatchString(slug) {
			t.Errorf("rejected catalog slug %q", slug)
		}
	}
}
