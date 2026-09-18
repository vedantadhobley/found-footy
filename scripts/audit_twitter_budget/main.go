// Bounded research capture uses the production search handler without changing runtime policy.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"time"

	contract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	"github.com/vedantadhobley/found-footy/internal/twitter"
)

// captureSpec describes one reference scan; schedules are absolute offsets, not post-search sleeps.
type captureSpec struct {
	Label           string    `json:"label"`
	OffsetSeconds   int       `json:"offset_seconds"`
	Query           string    `json:"query"`
	EarliestTweetAt time.Time `json:"earliest_tweet_at"`
	MaxScrolls      int       `json:"max_scrolls"`
}

// main requires explicit network opt-in and reports completion independently of process disappearance.
func main() {
	manifest := flag.String("manifest", "", "JSON array of up to eight reference scans")
	output := flag.String("output", "", "new NDJSON evidence file")
	cookies := flag.String("cookies", "", "read-only existing cookie snapshot")
	live := flag.Bool("live", false, "authorize bounded X searches")
	maxRequests := flag.Int("max-requests", 20, "maximum timeline requests, 1–20")
	flag.Parse()
	if !*live || *manifest == "" || *output == "" || *cookies == "" || *maxRequests < 1 || *maxRequests > 20 {
		fmt.Fprintln(os.Stderr, "capture requires --live --manifest --output --cookies")
		os.Exit(2)
	}
	if err := capture(*manifest, *output, *cookies, *maxRequests); err != nil {
		// Browser errors may contain URLs; the artifact records only classified outcomes.
		fmt.Fprintln(os.Stderr, "capture failed:", err)
		os.Exit(1)
	}
}

// capture retains only public tweet metadata and quota headers, never response bodies or auth values.
func capture(manifest, output, cookies string, maxRequests int) error {
	raw, err := os.ReadFile(manifest)
	if err != nil {
		return fmt.Errorf("read manifest: %w", err)
	}
	var specs []captureSpec
	if err := json.Unmarshal(raw, &specs); err != nil {
		return err
	}
	if err := validateSpecs(specs); err != nil {
		return err
	}
	f, err := os.OpenFile(output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	enc := json.NewEncoder(f)
	started := time.Now().UTC()
	if err := enc.Encode(map[string]any{"kind": "start", "started_at": started, "scans": specs, "request_cap": maxRequests, "stop_remaining": 10, "routing_disables_http_cache": true}); err != nil {
		return err
	}
	b, err := twitter.NewBrowser(twitter.NewBrowserOptions{ProfileDir: "/data/research-profile", Headless: true,
		FirefoxUserPrefs: map[string]any{"browser.cache.disk.enable": false, "browser.cache.memory.capacity": 51200, "image.mem.surface_cache.max_size_kb": 102400, "media.cache_size": 32768, "media.autoplay.default": 5}})
	if err != nil {
		return fmt.Errorf("browser launch failed")
	}
	defer func() { _ = b.Close() }()
	if _, err := b.LoadCookies(cookies); err != nil {
		return fmt.Errorf("read-only cookie load failed")
	}
	loaded, err := b.GetCookies()
	if err != nil {
		return fmt.Errorf("private cookie snapshot failed")
	}
	if err := twitter.WriteBackup("/data/research-cookies.json", loaded, time.Now().UTC()); err != nil {
		return fmt.Errorf("private cookie initialization failed")
	}
	budget := &captureBudget{limit: maxRequests}
	for i, spec := range specs {
		if budget.stopped() {
			break
		}
		if wait := time.Until(started.Add(time.Duration(spec.OffsetSeconds) * time.Second)); wait > 0 {
			time.Sleep(wait)
		}
		trace := &scanTrace{Kind: "scan", Index: i, Label: spec.Label, StartedAt: time.Now().UTC(), MaxScrolls: spec.MaxScrolls}
		browser := &captureBrowser{Browser: b, trace: trace, budget: budget}
		svc := twitter.NewService(browser, twitter.ServiceOptions{CookieFile: "/data/research-cookies.json", MaxScrolls: spec.MaxScrolls})
		mux := http.NewServeMux()
		svc.RegisterHandlers(mux)
		body, _ := json.Marshal(contract.SearchRequest{Query: spec.Query, Window: &contract.SearchWindow{EarliestTweetAt: spec.EarliestTweetAt}})
		req := httptest.NewRequest(http.MethodPost, "/search", bytes.NewReader(body))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		trace.FinishedAt = time.Now().UTC()
		trace.HTTPStatus = w.Code
		if w.Code == http.StatusOK {
			var resp contract.SearchResponse
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				return fmt.Errorf("decode search result")
			}
			trace.State, trace.Stop, trace.Scrolls = string(resp.ResultState), resp.StopReason, resp.Scrolls
			trace.Returned = resp.Count
		} else {
			trace.State = "handler_error"
			var failure contract.SearchErrorBody
			if json.Unmarshal(w.Body.Bytes(), &failure) == nil {
				trace.ErrorClass = failure.ErrorClass
				switch {
				case strings.Contains(failure.Message, "unsupported value: +Inf"), strings.Contains(failure.Message, "unsupported value: NaN"), strings.Contains(failure.Message, "unsupported value: -Inf"):
					trace.ErrorKind = "non_finite_json"
				case strings.HasPrefix(failure.Message, "extract:"):
					trace.ErrorKind = "extraction_error"
				default:
					trace.ErrorKind = "other_handler_error"
				}
			}
		}
		// All pages have closed before serializing: callbacks cannot keep appending.
		trace.mu.Lock()
		err = enc.Encode(trace)
		responseCount := len(trace.Responses)
		trace.mu.Unlock()
		if err != nil {
			return err
		}
		if err := f.Sync(); err != nil {
			return err
		}
		fmt.Printf("scan=%d label=%s state=%s stop=%s requests=%d tweets=%d\n", i, spec.Label, trace.State, trace.Stop, responseCount, trace.Returned)
		if trace.State != "rendered" && trace.State != "explicit_empty" {
			break
		}
	}
	if err := enc.Encode(map[string]any{"kind": "complete", "finished_at": time.Now().UTC(), "timeline_requests": budget.count(), "budget_stopped": budget.stopped()}); err != nil {
		return err
	}
	return f.Sync()
}

// validateSpecs prevents an accidentally unbounded live capture.
func validateSpecs(specs []captureSpec) error {
	if len(specs) == 0 || len(specs) > 8 {
		return fmt.Errorf("require 1–8 scans")
	}
	previous := -1
	for _, s := range specs {
		if s.Query == "" || s.EarliestTweetAt.IsZero() || s.MaxScrolls < 1 || s.MaxScrolls > 40 || s.OffsetSeconds < 0 || s.OffsetSeconds > 600 || s.OffsetSeconds < previous {
			return fmt.Errorf("invalid capture bounds")
		}
		previous = s.OffsetSeconds
	}
	return nil
}
