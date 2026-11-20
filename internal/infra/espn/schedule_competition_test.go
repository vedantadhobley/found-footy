// Optional league-country tests keep public schedule acquisition usable, bounded and cancellation-aware without upstream traffic.
package espn

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	dto "github.com/prometheus/client_model/go"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// competitionLeagueDocument mirrors the verified core league identity and inline country shape.
func competitionLeagueDocument(id, slug, country string) map[string]any {
	return map[string]any{"id": id, "slug": slug, "name": "German Bundesliga", "country": map[string]any{"name": country}}
}

// competitionSummaryHandler supplies a valid header independently of optional core metadata.
func competitionSummaryHandler(t *testing.T) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/apis/site/v2/sports/soccer/all/summary" || r.URL.Query().Get("event") != "401884736" {
			t.Errorf("unexpected required acquisition route: %s", r.URL)
		}
		scheduleJSON(t, w, scheduleSummary("401884736", "720", "ger.1", "2026-11-20T19:30Z", "132", "122"))
	}
}

// competitionOutcomeCount reads the adapter-owned bounded outcome counter, not HTTP success alone.
func competitionOutcomeCount(t *testing.T, client *ScheduleClient, outcome string) float64 {
	t.Helper()
	var metric dto.Metric
	if err := client.ins.competitionMetadata.WithLabelValues(outcome).Write(&metric); err != nil {
		t.Fatal(err)
	}
	return metric.GetCounter().GetValue()
}

// TestScheduleCompetitionRefreshCachesCountry accepts the actual core shape and never follows remote references.
func TestScheduleCompetitionRefreshCachesCountry(t *testing.T) {
	var calls atomic.Int32
	client := newScheduleMock(t, competitionSummaryHandler(t), func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/v2/sports/soccer/leagues/ger.1" {
			t.Errorf("unexpected competition route: %s", r.URL)
		}
		document := competitionLeagueDocument("720", "ger.1", " Germany ")
		document["$ref"] = "https://untrusted.invalid/must-not-follow"
		scheduleJSON(t, w, document)
	})
	for range 2 {
		match, err := client.Refresh(context.Background(), football.MatchRef{Source: football.SourceESPN, ID: "401884736"})
		if err != nil || match.Competition.ID != "720" || match.Competition.Slug != "ger.1" || match.Competition.Country != "Germany" {
			t.Fatalf("country refresh = %+v, %v", match.Competition, err)
		}
	}
	if calls.Load() != 1 || competitionOutcomeCount(t, client, "available") != 1 {
		t.Fatal("cached refresh fetched or counted competition metadata again")
	}
}

// TestScheduleCompetitionDiscoverSharesOneLeagueFetch hydrates two matches and shares their cache with exact refresh.
func TestScheduleCompetitionDiscoverSharesOneLeagueFetch(t *testing.T) {
	for _, available := range []bool{true, false} {
		t.Run(fmt.Sprint("available=", available), func(t *testing.T) {
			var calls atomic.Int32
			client := newScheduleMock(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/apis/site/v2/sports/soccer/all/scoreboard":
					rows := []any{}
					if r.URL.Query().Get("dates") == "20261120" {
						rows = []any{scheduleEvent("401884736", "720", "2026-11-20T19:30Z", "132", "122"),
							scheduleEvent("401884737", "720", "2026-11-20T20:00Z", "132", "123")}
					}
					scheduleJSON(t, w, map[string]any{"events": rows})
				case "/apis/site/v2/sports/soccer/all/summary":
					id, kickoff, away := r.URL.Query().Get("event"), "2026-11-20T19:30Z", "122"
					if id == "401884737" {
						kickoff, away = "2026-11-20T20:00Z", "123"
					} else if id != "401884736" {
						t.Errorf("unexpected summary identity %q", id)
					}
					scheduleJSON(t, w, scheduleSummary(id, "720", "ger.1", kickoff, "132", away))
				default:
					t.Errorf("unexpected site route: %s", r.URL)
				}
			}, func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				if !available {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				scheduleJSON(t, w, competitionLeagueDocument("720", "ger.1", "Germany"))
			})
			wantCountry := "Germany"
			if !available {
				wantCountry = ""
			}
			from := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
			matches, err := client.Discover(context.Background(), from, from.Add(24*time.Hour), []football.TeamID{"132"})
			if err != nil || len(matches) != 2 {
				t.Fatalf("country discovery = %+v, %v", matches, err)
			}
			for _, match := range matches {
				if match.Competition.Country != wantCountry {
					t.Fatalf("same-league match lost country: %+v", match.Competition)
				}
			}
			match, err := client.Refresh(context.Background(), matches[0].Ref)
			if err != nil || match.Competition.Country != wantCountry || calls.Load() != 1 {
				t.Fatalf("discovery cache not reused by refresh: %+v, %v, calls=%d", match.Competition, err, calls.Load())
			}
			if !available && (competitionOutcomeCount(t, client, string(ScheduleAccess)) != 1 || competitionOutcomeCount(t, client, "absent") != 0) {
				t.Fatal("optional discovery refusal was counted as genuine country absence")
			}
		})
	}
}

// TestScheduleCompetitionRespectsRetryAfter keeps optional enrichment from
// evading an upstream cooldown when required fixture acquisition remains usable.
func TestScheduleCompetitionRespectsRetryAfter(t *testing.T) {
	client := newScheduleMock(t, competitionSummaryHandler(t), func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "900")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	started := time.Now()
	match, err := client.Refresh(context.Background(), football.MatchRef{Source: football.SourceESPN, ID: "401884736"})
	if err != nil || match.Competition.Country != "" {
		t.Fatalf("optional cooldown rejected fixture: %+v, %v", match, err)
	}
	client.competitionMu.Lock()
	defer client.competitionMu.Unlock()
	entry := client.competitions[competitionMetadataKey{slug: "ger.1", id: "720"}]
	if entry == nil || entry.expires.Before(started.Add(15*time.Minute)) {
		t.Fatal("optional enrichment ignored Retry-After")
	}
}

// TestScheduleCompetitionAbsentCountryIsCached distinguishes genuine absence from optional acquisition failure.
func TestScheduleCompetitionAbsentCountryIsCached(t *testing.T) {
	for _, absentCountry := range []string{"missing", "null"} {
		t.Run(absentCountry, func(t *testing.T) {
			var calls atomic.Int32
			client := newScheduleMock(t, competitionSummaryHandler(t), func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				document := competitionLeagueDocument("720", "ger.1", "Germany")
				if absentCountry == "missing" {
					delete(document, "country")
				} else {
					document["country"] = nil
				}
				scheduleJSON(t, w, document)
			})
			for range 2 {
				match, err := client.Refresh(context.Background(), football.MatchRef{Source: football.SourceESPN, ID: "401884736"})
				if err != nil || match.Competition.Country != "" {
					t.Fatalf("genuine absent country failed required refresh: %+v, %v", match, err)
				}
			}
			if calls.Load() != 1 || competitionOutcomeCount(t, client, "absent") != 1 || competitionOutcomeCount(t, client, string(ScheduleDocument)) != 0 {
				t.Fatal("country absence was retried or counted as a failed document")
			}
		})
	}
}

// TestScheduleCompetitionFailuresRemainOptional refuses malformed enrichment without rejecting a healthy header or calling it absent.
func TestScheduleCompetitionFailuresRemainOptional(t *testing.T) {
	for _, scenario := range []struct {
		name, body string
		status     int
		outcome    ScheduleFailure
	}{
		{"malformed JSON", `{`, 200, ScheduleDocument},
		{"duplicate field", `{"id":"720","id":"720","slug":"ger.1"}`, 200, ScheduleDocument},
		{"wrong id", `{"id":"721","slug":"ger.1","country":{"name":"Germany"}}`, 200, ScheduleConflict},
		{"numeric id", `{"id":720,"slug":"ger.1","country":{"name":"Germany"}}`, 200, ScheduleConflict},
		{"missing id", `{"slug":"ger.1","country":{"name":"Germany"}}`, 200, ScheduleConflict},
		{"wrong slug", `{"id":"720","slug":"fra.1","country":{"name":"Germany"}}`, 200, ScheduleConflict},
		{"invalid slug", `{"id":"720","slug":"../ger.1","country":{"name":"Germany"}}`, 200, ScheduleConflict},
		{"malformed country", `{"id":"720","slug":"ger.1","country":"Germany"}`, 200, ScheduleDocument},
		{"missing name", `{"id":"720","slug":"ger.1","country":{}}`, 200, ScheduleDocument},
		{"null name", `{"id":"720","slug":"ger.1","country":{"name":null}}`, 200, ScheduleDocument},
		{"numeric name", `{"id":"720","slug":"ger.1","country":{"name":42}}`, 200, ScheduleDocument},
		{"blank name", `{"id":"720","slug":"ger.1","country":{"name":" "}}`, 200, ScheduleDocument},
		{"control name", `{"id":"720","slug":"ger.1","country":{"name":"Ger\nmany"}}`, 200, ScheduleDocument},
		{"long name", `{"id":"720","slug":"ger.1","country":{"name":"` + strings.Repeat("x", 257) + `"}}`, 200, ScheduleDocument},
		{"body bound", `{"id":"720","slug":"ger.1","country":{"name":"Germany"},"padding":"` + strings.Repeat("x", competitionMetadataBodyLimit) + `"}`, 200, ScheduleDocument},
		{"access refused", `{}`, 403, ScheduleAccess},
		{"redirect", `{}`, 302, ScheduleHTTP},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			var calls atomic.Int32
			client := newScheduleMock(t, competitionSummaryHandler(t), func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.Header().Set("Location", "https://untrusted.invalid/do-not-follow")
				w.WriteHeader(scenario.status)
				_, _ = w.Write([]byte(scenario.body))
			})
			for range 2 {
				match, err := client.Refresh(context.Background(), football.MatchRef{Source: football.SourceESPN, ID: "401884736"})
				if err != nil || match.Ref.ID != "401884736" || match.Competition.Country != "" {
					t.Fatalf("optional metadata rejected valid match: %+v, %v", match, err)
				}
			}
			if calls.Load() != 1 || competitionOutcomeCount(t, client, string(scenario.outcome)) != 1 || competitionOutcomeCount(t, client, "absent") != 0 {
				t.Fatal("optional failure retried immediately, followed a redirect, or was counted as absent")
			}
		})
	}
}

// TestScheduleCompetitionCancellationIsNotSwallowed keeps caller cancellation distinct from optional enrichment failure.
func TestScheduleCompetitionCancellationIsNotSwallowed(t *testing.T) {
	started := make(chan struct{})
	client := newScheduleMock(t, competitionSummaryHandler(t), func(_ http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		match, err := client.Refresh(ctx, football.MatchRef{Source: football.SourceESPN, ID: "401884736"})
		if match.Ref != (football.MatchRef{}) {
			t.Error("canceled refresh returned usable partial metadata")
		}
		done <- err
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("optional metadata request did not start")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("refresh swallowed cancellation: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("competition cancellation did not return promptly")
	}
	if competitionOutcomeCount(t, client, string(ScheduleTransport)) != 1 || competitionOutcomeCount(t, client, "absent") != 0 {
		t.Fatal("canceled acquisition was counted as genuine absence")
	}
}

// TestScheduleCompetitionCallerDeadlineIsNotOptional exercises timeout with a short caller context, not the two-second enrichment cap.
func TestScheduleCompetitionCallerDeadlineIsNotOptional(t *testing.T) {
	client := newScheduleMock(t, competitionSummaryHandler(t), func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	match, err := client.Refresh(ctx, football.MatchRef{Source: football.SourceESPN, ID: "401884736"})
	if !errors.Is(err, context.DeadlineExceeded) || match.Ref != (football.MatchRef{}) {
		t.Fatalf("caller deadline became optional success: %+v, %v", match, err)
	}
}

// TestScheduleCompetitionRequestTimeoutRemainsOptional separates an enrichment timeout from cancellation of the owning schedule operation.
func TestScheduleCompetitionRequestTimeoutRemainsOptional(t *testing.T) {
	client := newScheduleMock(t, competitionSummaryHandler(t), func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	client.http.Timeout = 25 * time.Millisecond
	match, err := client.Refresh(context.Background(), football.MatchRef{Source: football.SourceESPN, ID: "401884736"})
	if err != nil || match.Ref.ID != "401884736" || match.Competition.Country != "" {
		t.Fatalf("optional request timeout rejected a healthy header: %+v, %v", match, err)
	}
	if competitionOutcomeCount(t, client, string(ScheduleTransport)) != 1 || competitionOutcomeCount(t, client, "absent") != 0 {
		t.Fatal("optional request timeout was counted as country absence")
	}
}

// TestScheduleCompetitionConcurrentMissesCoalesce allows independent keys and canceled waiters to finish while one fetch is blocked.
func TestScheduleCompetitionConcurrentMissesCoalesce(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(release) })
	var germanCalls, frenchCalls atomic.Int32
	client := newScheduleMock(t, competitionSummaryHandler(t), func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/ger.1") {
			if germanCalls.Add(1) == 1 {
				close(started)
			}
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
			scheduleJSON(t, w, competitionLeagueDocument("720", "ger.1", "Germany"))
			return
		}
		frenchCalls.Add(1)
		scheduleJSON(t, w, competitionLeagueDocument("710", "fra.1", "France"))
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	key := competitionMetadataKey{slug: "ger.1", id: "720"}
	results := make(chan string, 9)
	go func() { results <- client.competitionCountry(ctx, key) }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("owning country fetch did not start")
	}
	for range 8 {
		go func() { results <- client.competitionCountry(ctx, key) }()
	}
	waitCtx, stopWaiter := context.WithTimeout(ctx, 25*time.Millisecond)
	defer stopWaiter()
	if country := client.competitionCountry(waitCtx, key); country != "" || !errors.Is(waitCtx.Err(), context.DeadlineExceeded) {
		t.Fatalf("canceled waiter stole the owning fetch: %q, %v", country, waitCtx.Err())
	}
	if country := client.competitionCountry(ctx, competitionMetadataKey{slug: "fra.1", id: "710"}); country != "France" {
		t.Fatalf("unrelated key blocked behind in-flight German metadata: %q", country)
	}
	releaseOnce.Do(func() { close(release) })
	for range 9 {
		select {
		case country := <-results:
			if country != "Germany" {
				t.Fatalf("coalesced caller lost country: %q", country)
			}
		case <-ctx.Done():
			t.Fatal("coalesced country fetch did not finish")
		}
	}
	if germanCalls.Load() != 1 || frenchCalls.Load() != 1 || competitionOutcomeCount(t, client, "available") != 2 {
		t.Fatal("concurrent cache misses duplicated requests or canceled the owner")
	}
}

// TestScheduleCompetitionCacheExpiryAndRetryBounds forces expiry under the mutex instead of sleeping through cache lifetimes.
func TestScheduleCompetitionCacheExpiryAndRetryBounds(t *testing.T) {
	for _, initiallyFailing := range []bool{false, true} {
		t.Run(fmt.Sprint("failure=", initiallyFailing), func(t *testing.T) {
			var calls atomic.Int32
			client := newScheduleMock(t, competitionSummaryHandler(t), func(w http.ResponseWriter, _ *http.Request) {
				if calls.Add(1) == 1 && initiallyFailing {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				scheduleJSON(t, w, competitionLeagueDocument("720", "ger.1", "Germany"))
			})
			key := competitionMetadataKey{slug: "ger.1", id: "720"}
			country := client.competitionCountry(context.Background(), key)
			if (country == "") != initiallyFailing {
				t.Fatalf("wrong initial fetch result: %q", country)
			}
			client.competitionMu.Lock()
			expires := client.competitions[key].expires
			client.competitionMu.Unlock()
			wantTTL := competitionMetadataTTL
			if initiallyFailing {
				wantTTL = competitionMetadataRetry
			}
			if remaining := time.Until(expires); remaining < wantTTL-time.Second || remaining > wantTTL {
				t.Fatalf("cache lifetime = %s, want approximately %s", remaining, wantTTL)
			}
			if got := client.competitionCountry(context.Background(), key); got != country || calls.Load() != 1 {
				t.Fatal("unexpired metadata was fetched again")
			}
			client.competitionMu.Lock()
			client.competitions[key].expires = time.Now().Add(-time.Second)
			client.competitionMu.Unlock()
			if got := client.competitionCountry(context.Background(), key); got != "Germany" || calls.Load() != 2 {
				t.Fatalf("expired entry did not refresh/recover: %q, calls=%d", got, calls.Load())
			}
		})
	}
}

// TestScheduleCompetitionCacheCapacityBounds evicts completed entries but never starts work beyond the concurrent-entry cap.
func TestScheduleCompetitionCacheCapacityBounds(t *testing.T) {
	if competitionMetadataLimit != 128 {
		t.Fatalf("competition metadata entry budget changed: %d", competitionMetadataLimit)
	}
	for _, allInFlight := range []bool{false, true} {
		t.Run(fmt.Sprint("in-flight=", allInFlight), func(t *testing.T) {
			var calls atomic.Int32
			client := newScheduleMock(t, competitionSummaryHandler(t), func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				scheduleJSON(t, w, competitionLeagueDocument("720", "ger.1", "Germany"))
			})
			client.competitionMu.Lock()
			for i := range competitionMetadataLimit {
				entry := &competitionMetadataEntry{country: "Cached", expires: time.Now().Add(time.Duration(i+1) * time.Hour)}
				if allInFlight {
					entry.ready = make(chan struct{})
				}
				client.competitions[competitionMetadataKey{slug: fmt.Sprintf("test.%d", i), id: football.CompetitionID(fmt.Sprint(i + 1))}] = entry
			}
			client.competitionMu.Unlock()
			country := client.competitionCountry(context.Background(), competitionMetadataKey{slug: "ger.1", id: "720"})
			client.competitionMu.Lock()
			size := len(client.competitions)
			_, oldestPresent := client.competitions[competitionMetadataKey{slug: "test.0", id: "1"}]
			client.competitionMu.Unlock()
			if size != competitionMetadataLimit {
				t.Fatalf("country cache escaped entry cap: %d", size)
			}
			if allInFlight {
				if country != "" || calls.Load() != 0 || competitionOutcomeCount(t, client, string(ScheduleLimit)) != 1 || competitionOutcomeCount(t, client, "absent") != 0 {
					t.Fatal("full in-flight cache started extra work or counted capacity refusal as absence")
				}
			} else if country != "Germany" || calls.Load() != 1 || oldestPresent {
				t.Fatal("bounded cache did not evict its oldest completed entry")
			}
		})
	}
}

// TestScheduleCompetitionCapacityPreservesRetryAfter keeps cache pressure from
// turning a stored upstream cooldown into an immediate retry of the same key.
func TestScheduleCompetitionCapacityPreservesRetryAfter(t *testing.T) {
	var germanCalls, frenchCalls atomic.Int32
	client := newScheduleMock(t, competitionSummaryHandler(t), func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/ger.1") {
			germanCalls.Add(1)
			w.Header().Set("Retry-After", "900")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		frenchCalls.Add(1)
		scheduleJSON(t, w, competitionLeagueDocument("710", "fra.1", "France"))
	})
	ctx := context.Background()
	german := competitionMetadataKey{slug: "ger.1", id: "720"}
	started := time.Now()
	if country := client.competitionCountry(ctx, german); country != "" || germanCalls.Load() != 1 {
		t.Fatalf("initial rate limit = %q, requests=%d", country, germanCalls.Load())
	}
	client.competitionMu.Lock()
	for index := range competitionMetadataLimit - 1 {
		client.competitions[competitionMetadataKey{slug: fmt.Sprintf("test.%d", index), id: football.CompetitionID(fmt.Sprint(index + 1))}] = &competitionMetadataEntry{
			country: "Cached", expires: time.Now().Add(competitionMetadataTTL + time.Duration(index)*time.Second),
		}
	}
	client.competitionMu.Unlock()
	if country := client.competitionCountry(ctx, competitionMetadataKey{slug: "fra.1", id: "710"}); country != "France" || frenchCalls.Load() != 1 {
		t.Fatalf("available cache eviction candidate blocked new league: %q, requests=%d", country, frenchCalls.Load())
	}
	client.competitionMu.Lock()
	entry := client.competitions[german]
	size := len(client.competitions)
	var expires time.Time
	if entry != nil {
		expires = entry.expires
	}
	client.competitionMu.Unlock()
	if entry == nil || expires.Before(started.Add(15*time.Minute)) || size != competitionMetadataLimit {
		t.Fatal("capacity eviction lost an unexpired Retry-After entry or escaped its entry cap")
	}
	if country := client.competitionCountry(ctx, german); country != "" || germanCalls.Load() != 1 {
		t.Fatalf("capacity pressure bypassed the upstream cooldown: %q, requests=%d", country, germanCalls.Load())
	}
}

// TestScheduleCompetitionFullCooldownCacheRefusesNewWork preserves bounded
// memory and upstream cooldowns together by leaving new enrichment unknown.
func TestScheduleCompetitionFullCooldownCacheRefusesNewWork(t *testing.T) {
	var calls atomic.Int32
	client := newScheduleMock(t, competitionSummaryHandler(t), func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "900")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	ctx := context.Background()
	for index := range competitionMetadataLimit {
		key := competitionMetadataKey{slug: fmt.Sprintf("test.%d", index), id: football.CompetitionID(fmt.Sprint(index + 1))}
		if country := client.competitionCountry(ctx, key); country != "" {
			t.Fatalf("rate-limited metadata invented country %q", country)
		}
	}
	if calls.Load() != int32(competitionMetadataLimit) {
		t.Fatalf("initial cooldown requests=%d, want %d", calls.Load(), competitionMetadataLimit)
	}
	newKey := competitionMetadataKey{slug: "fra.1", id: "710"}
	if country := client.competitionCountry(ctx, newKey); country != "" || calls.Load() != int32(competitionMetadataLimit) {
		t.Fatalf("full cooldown cache performed extra optional acquisition: %q, requests=%d", country, calls.Load())
	}
	if competitionOutcomeCount(t, client, string(ScheduleLimit)) != 1 {
		t.Fatal("full cooldown cache refusal was not counted as a bounded capacity limit")
	}
	client.competitionMu.Lock()
	size := len(client.competitions)
	_, newPresent := client.competitions[newKey]
	_, firstPresent := client.competitions[competitionMetadataKey{slug: "test.0", id: "1"}]
	client.competitionMu.Unlock()
	if size != competitionMetadataLimit || newPresent || !firstPresent {
		t.Fatal("full cooldown cache evicted a protected failure or exceeded its capacity")
	}
	if country := client.competitionCountry(ctx, competitionMetadataKey{slug: "test.0", id: "1"}); country != "" || calls.Load() != int32(competitionMetadataLimit) {
		t.Fatalf("capacity refusal lost an existing upstream cooldown: %q, requests=%d", country, calls.Load())
	}
}
