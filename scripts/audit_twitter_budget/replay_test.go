// Offline handler replays check that research findings follow production extraction and stopping rules.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/mxschmitt/playwright-go"
	contract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	"github.com/vedantadhobley/found-footy/internal/twitter"
)

// replayBrowser supplies a recorded page without loading credentials or contacting X.
type replayBrowser struct {
	*twitter.Browser
	page *replayPage
}

// Done disables process monitoring for this in-memory browser.
func (*replayBrowser) Done() <-chan struct{} { return nil }

// GetCookies prevents the real handler's backup path from writing a cookie file.
func (*replayBrowser) GetCookies() ([]twitter.Cookie, error) { return nil, nil }

// Navigate bypasses browser/network behavior; the actual handler still classifies the synthetic page.
func (b *replayBrowser) Navigate(context.Context, string, time.Duration, func(playwright.Page)) (playwright.Page, error) {
	return b.page, nil
}

// replayPage exposes just the DOM/metadata operations used by production search.
type replayPage struct {
	playwright.Page
	batches []any
	next    int
}

// Evaluate advances extraction batches and treats scrolling as a no-op.
func (p *replayPage) Evaluate(expression string, _ ...any) (any, error) {
	if !strings.Contains(expression, "tweet_url: statusLink.href") {
		return nil, nil
	}
	if p.next >= len(p.batches) {
		return []any{}, nil
	}
	out := p.batches[p.next]
	p.next++
	return out, nil
}

// URL supplies a non-login location for inline session checks.
func (*replayPage) URL() string { return "https://x.com/search" }

// Title returns synthetic evidence, not a saved page title.
func (*replayPage) Title() (string, error) { return "Offline research replay", nil }

// Close owns no external resource.
func (*replayPage) Close(...playwright.PageCloseOptions) error { return nil }

// Locator presents a rendered feed and logged-in shell without an error banner.
func (*replayPage) Locator(selector string, _ ...playwright.PageLocatorOptions) playwright.Locator {
	count := 0
	if selector == `article[data-testid='tweet']` || selector == `[data-testid='primaryColumn'], [data-testid='SideNav_AccountSwitcher_Button']` {
		count = 1
	}
	return &replayLocator{count: count}
}

// locatorBase avoids colliding with the interface's own Locator method.
type locatorBase = playwright.Locator

// replayLocator implements only readiness and evidence operations, failing loudly on new dependencies.
type replayLocator struct {
	locatorBase
	count int
}

// Count returns synthetic app/feed presence.
func (l *replayLocator) Count() (int, error) { return l.count, nil }

// First preserves this readiness stub.
func (l *replayLocator) First() playwright.Locator { return l }

// WaitFor makes retained data immediately ready; this is not a rendering simulation.
func (*replayLocator) WaitFor(...playwright.LocatorWaitForOptions) error { return nil }

// InnerText supplies no rate-limit or error text.
func (*replayLocator) InnerText(...playwright.LocatorInnerTextOptions) (string, error) {
	return "", nil
}

// replaySearch runs the production HTTP handler with no browser, network, quota, or real cookies.
func replaySearch(t *testing.T, batches []any, maxScrolls int, req contract.SearchRequest) *httptest.ResponseRecorder {
	t.Helper()
	svc := twitter.NewService(&replayBrowser{page: &replayPage{batches: batches}}, twitter.ServiceOptions{
		CookieFile: t.TempDir() + "/absent-cookies.json", MaxScrolls: maxScrolls,
		ScrollJitterMin: time.Nanosecond, ScrollJitterMax: time.Nanosecond,
	})
	mux := http.NewServeMux()
	svc.RegisterHandlers(mux)
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/search", bytes.NewReader(body)))
	return w
}

// TestCapturedPrefixHandlerRecoversHydratedVideos pins the FF-095 fix against the retained live DOM.
// The historical Python model intentionally keeps its pre-fix 13-versus-15 baseline.
func TestCapturedPrefixHandlerRecoversHydratedVideos(t *testing.T) {
	f, err := os.Open("testdata/reference.ndjson")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var meta struct {
		Scans []captureSpec `json:"scans"`
	}
	var scans []*scanTrace
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 65536), 1<<20)
	for scanner.Scan() {
		var row scanTrace
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		if row.Kind == "start" {
			if err := json.Unmarshal(scanner.Bytes(), &meta); err != nil {
				t.Fatal(err)
			}
		}
		if row.Kind == "scan" && strings.HasPrefix(row.Label, "gallagher_reference_") {
			scans = append(scans, &row)
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if len(scans) != 6 {
		t.Fatalf("reference scans=%d", len(scans))
	}
	for _, tc := range []struct {
		name    string
		indices []int
		useSeen bool
		want    int
	}{
		{"all", []int{0, 1, 2, 3, 4, 5}, true, 15},
		{"alternate", []int{0, 2, 4, 5}, true, 15},
		{"all_without_seen_stop", []int{0, 1, 2, 3, 4, 5}, false, 15},
		{"alternate_without_seen_stop", []int{0, 2, 4, 5}, false, 15},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seen, allow := make(map[string]bool), false
			for _, index := range tc.indices {
				scan := scans[index]
				var batches []any
				for _, batch := range scan.Batches {
					rows := make([]any, 0, len(batch.Tweets))
					for _, tweet := range batch.Tweets {
						rows = append(rows, map[string]any{"tweet_url": "https://x.com/i/status/" + tweet.ID, "datetime": tweet.Datetime, "has_video": tweet.HasVideo, "is_promoted": tweet.Promoted})
					}
					batches = append(batches, rows)
				}
				var excluded []string
				for id := range seen {
					excluded = append(excluded, "https://x.com/i/status/"+id)
				}
				sort.Strings(excluded)
				w := replaySearch(t, batches, scan.MaxScrolls, contract.SearchRequest{Query: "recorded reference", ExcludeURLs: excluded,
					Window: &contract.SearchWindow{EarliestTweetAt: meta.Scans[scan.Index].EarliestTweetAt, AllowSeenStop: tc.useSeen && allow}})
				if w.Code != http.StatusOK {
					t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
				}
				var out contract.SearchResponse
				if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
					t.Fatal(err)
				}
				for _, video := range out.Videos {
					id := video.TweetURL[strings.LastIndex(video.TweetURL, "/")+1:]
					if seen[id] {
						t.Fatalf("duplicate candidate %s", id)
					}
					seen[id] = true
				}
				if index == 0 && (!seen["2099987113278116053"] || !seen["2099987394518741356"]) {
					t.Fatal("first scan failed to recover both hydrated videos")
				}
				allow = out.StopReason == "age" || out.StopReason == "consecutive_seen"
				t.Logf("scan=%d stop=%s added=%d total=%d", index, out.StopReason, len(out.Videos), len(seen))
			}
			if len(seen) != tc.want {
				t.Fatalf("found=%d want=%d", len(seen), tc.want)
			}
		})
	}
}

// TestNonfiniteDurationPreservesSearch pins HTTP success and earlier candidates without hiding true feed errors.
func TestNonfiniteDurationPreservesSearch(t *testing.T) {
	for _, duration := range []float64{math.Inf(1), math.Inf(-1), math.NaN(), -3} {
		batches := []any{
			[]any{map[string]any{"tweet_url": "https://x.com/i/status/1234567890123456789", "has_video": true}},
			[]any{map[string]any{"tweet_url": "https://x.com/i/status/2234567890123456789", "has_video": true, "duration_seconds": duration}},
		}
		w := replaySearch(t, batches, 2, contract.SearchRequest{Query: "synthetic failure", Window: &contract.SearchWindow{EarliestTweetAt: time.Now().Add(-time.Hour)}})
		if w.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		var out contract.SearchResponse
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if len(out.Videos) != 2 || out.Videos[1].DurationSeconds != 0 || out.ResultState != contract.ResultRendered || out.StopReason != "max_scrolls" {
			t.Fatalf("unexpected search result: %+v", out)
		}
	}
}

// TestMalformedExtractionStillFails prevents optional metadata normalization from hiding a broken feed contract.
func TestMalformedExtractionStillFails(t *testing.T) {
	batches := []any{
		[]any{map[string]any{"tweet_url": "https://x.com/i/status/1234567890123456789", "has_video": true}},
		[]any{map[string]any{"tweet_url": "https://x.com/i/status/2234567890123456789", "has_video": "not a boolean", "duration_seconds": math.Inf(1)}},
	}
	w := replaySearch(t, batches, 2, contract.SearchRequest{Query: "synthetic malformed feed"})
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var failure contract.SearchErrorBody
	if err := json.Unmarshal(w.Body.Bytes(), &failure); err != nil {
		t.Fatal(err)
	}
	if failure.ErrorClass != "internal" || !strings.HasPrefix(failure.Message, "extract:") {
		t.Fatalf("unexpected failure: %+v", failure)
	}
}
