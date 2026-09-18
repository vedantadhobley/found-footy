// Browser wrappers record sanitized DOM batches and enforce a small research-only request budget.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mxschmitt/playwright-go"
	"github.com/vedantadhobley/found-footy/internal/twitter"
)

// captureBudget is a research safety stop, not a production scheduler or quota estimator.
type captureBudget struct {
	mu    sync.Mutex
	sent  int
	stop  bool
	limit int
}

// admit reserves one actual timeline call before Playwright sends it.
func (b *captureBudget) admit() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	limit := b.limit
	if limit == 0 {
		limit = 20
	}
	if b.stop || b.sent >= limit {
		b.stop = true
		return false
	}
	b.sent++
	return true
}

// observe stops immediately on throttling or a low reported balance; no reset retry runs.
func (b *captureBudget) observe(status int, remaining string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n, err := strconv.Atoi(remaining)
	if status == 429 || (err == nil && n <= 10) {
		b.stop = true
	}
}

// stopped snapshots safety state without racing browser callbacks.
func (b *captureBudget) stopped() bool { b.mu.Lock(); defer b.mu.Unlock(); return b.stop }

// count returns issued timeline requests, not viewport scrolls.
func (b *captureBudget) count() int { b.mu.Lock(); defer b.mu.Unlock(); return b.sent }

// scanTrace stores allowlisted public metadata only; mutex state is not serialized.
type scanTrace struct {
	mu         sync.Mutex
	Kind       string          `json:"kind"`
	Index      int             `json:"index"`
	Label      string          `json:"label"`
	StartedAt  time.Time       `json:"started_at"`
	FinishedAt time.Time       `json:"finished_at"`
	MaxScrolls int             `json:"max_scrolls"`
	HTTPStatus int             `json:"http_status"`
	State      string          `json:"state"`
	Stop       string          `json:"stop"`
	Scrolls    int             `json:"scrolls"`
	Returned   int             `json:"returned"`
	Responses  []quotaResponse `json:"responses"`
	Batches    []tweetBatch    `json:"batches"`
	Blocked    int             `json:"blocked_requests"`
	Failures   int             `json:"failed_requests"`
	ErrorClass string          `json:"error_class,omitempty"`
	ErrorKind  string          `json:"error_kind,omitempty"`
}

// quotaResponse deliberately omits request URLs, response bodies, and all non-quota headers.
type quotaResponse struct {
	At        time.Time `json:"at"`
	Status    int       `json:"status"`
	Limit     string    `json:"limit"`
	Remaining string    `json:"remaining"`
	Reset     string    `json:"reset"`
}

// tweetBatch is one unchanged production extraction, prior to filtering or early stopping.
type tweetBatch struct {
	At     time.Time     `json:"at"`
	Tweets []publicTweet `json:"tweets"`
}

// publicTweet excludes captions, usernames, media URLs, and credentials.
type publicTweet struct {
	ID       string `json:"id"`
	Datetime string `json:"datetime"`
	HasVideo bool   `json:"has_video"`
	Promoted bool   `json:"promoted"`
}

// captureBrowser embeds the real browser and intercepts only the observation seam.
type captureBrowser struct {
	*twitter.Browser
	trace  *scanTrace
	budget *captureBudget
}

// Navigate installs safety routing before the original collector or navigation can issue requests.
func (b *captureBrowser) Navigate(ctx context.Context, target string, timeout time.Duration, before func(playwright.Page)) (playwright.Page, error) {
	var setupErr error
	p, err := b.Browser.Navigate(ctx, target, timeout, func(p playwright.Page) {
		setupErr = p.Route(regexp.MustCompile(`(?i)searchtimeline|/search/adaptive\.json`), func(r playwright.Route) {
			if !b.budget.admit() {
				b.trace.mu.Lock()
				b.trace.Blocked++
				b.trace.mu.Unlock()
				_ = r.Abort()
				return
			}
			_ = r.Continue()
		})
		if setupErr != nil {
			_ = p.Close()
			return
		}
		p.OnResponse(func(r playwright.Response) {
			if !timelineURL(r.URL()) {
				return
			}
			h := r.Headers()
			q := quotaResponse{time.Now().UTC(), r.Status(), bounded(h["x-rate-limit-limit"]), bounded(h["x-rate-limit-remaining"]), bounded(h["x-rate-limit-reset"])}
			b.budget.observe(q.Status, q.Remaining)
			b.trace.mu.Lock()
			b.trace.Responses = append(b.trace.Responses, q)
			b.trace.mu.Unlock()
		})
		p.OnRequestFailed(func(r playwright.Request) {
			if timelineURL(r.URL()) {
				b.trace.mu.Lock()
				b.trace.Failures++
				b.trace.mu.Unlock()
			}
		})
		if before != nil {
			before(p)
		}
	})
	if setupErr != nil {
		return nil, fmt.Errorf("research request guard setup failed")
	}
	if err != nil {
		return nil, err
	}
	return &capturePage{Page: p, trace: b.trace}, nil
}

// capturePage forwards the exact extraction code and records only its allowlisted fields.
type capturePage struct {
	playwright.Page
	trace *scanTrace
}

// Evaluate does not replace JavaScript, selectors, hydration timing, or production filtering.
func (p *capturePage) Evaluate(expression string, args ...any) (any, error) {
	raw, err := p.Page.Evaluate(expression, args...)
	if err == nil && strings.Contains(expression, "tweet_url: statusLink.href") {
		batch, decodeErr := sanitizeTweets(raw)
		if decodeErr != nil {
			return nil, decodeErr
		}
		p.trace.mu.Lock()
		p.trace.Batches = append(p.trace.Batches, tweetBatch{time.Now().UTC(), batch})
		p.trace.mu.Unlock()
	}
	return raw, err
}

// sanitizeTweets drops unknown fields even if the production extractor later expands its output.
func sanitizeTweets(raw any) ([]publicTweet, error) {
	// Ignore non-finite duration values in unrelated fields. The original
	// production decoder still receives raw and owns its own failure behavior.
	var projected []map[string]any
	if rows, ok := raw.([]any); ok {
		for _, row := range rows {
			if value, ok := row.(map[string]any); ok {
				projected = append(projected, map[string]any{"tweet_url": value["tweet_url"], "datetime": value["datetime"], "has_video": value["has_video"], "is_promoted": value["is_promoted"]})
			}
		}
		raw = projected
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		URL      string `json:"tweet_url"`
		Datetime string `json:"datetime"`
		HasVideo bool   `json:"has_video"`
		Promoted bool   `json:"is_promoted"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, err
	}
	out := make([]publicTweet, 0, len(rows))
	for _, r := range rows {
		u, err := url.Parse(r.URL)
		if err != nil {
			continue
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) < 2 || parts[len(parts)-2] != "status" {
			continue
		}
		id := parts[len(parts)-1]
		if _, err := strconv.ParseUint(id, 10, 64); err != nil {
			continue
		}
		out = append(out, publicTweet{id, r.Datetime, r.HasVideo, r.Promoted})
	}
	return out, nil
}

// timelineURL limits observations to the same endpoint family as the production collector.
func timelineURL(raw string) bool {
	lower := strings.ToLower(raw)
	return strings.Contains(lower, "searchtimeline") || strings.Contains(lower, "/search/adaptive.json")
}

// bounded prevents arbitrary header content from inflating the evidence artifact.
func bounded(s string) string {
	if len(s) > 160 {
		return s[:160]
	}
	return s
}
