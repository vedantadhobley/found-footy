// Search-page evidence collection and unavailable-state classification.
package twitter

import (
	"net/url"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/mxschmitt/playwright-go"

	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
)

const (
	maxEvidenceURLLength     = 512
	maxEvidenceTitleLength   = 160
	maxEvidenceFailureLength = 160
)

// searchEvidenceCollector observes login redirects and X search timeline
// requests. Evidence retains status and rate headers, never bodies or auth
// headers. Optional attachment processing is private to this page.
type searchEvidenceCollector struct {
	mu          sync.Mutex
	evidence    twittercontract.SearchEvidence
	accounting  *timelineAccountingCollector
	attachments *timelineAttachments
	stopped     func() bool
	stop        func(string)

	playbackBlocked atomic.Uint64
	playbackErrors  atomic.Uint64
}

func (c *searchEvidenceCollector) observe(page playwright.Page) {
	if c.stop != nil {
		// The app shell can render before a login redirect. Keep observing
		// through feed waits and pagination, ignoring embedded frames.
		page.OnFrameNavigated(func(frame playwright.Frame) {
			if frame.ParentFrame() == nil && isLoginURL(frame.URL()) {
				c.stop("login")
			}
		})
	}
	page.OnRequest(func(request playwright.Request) {
		if isSearchTimelineURL(request.URL()) && c.accounting != nil {
			c.accounting.request(request)
		}
	})
	page.OnResponse(func(response playwright.Response) {
		if !isSearchTimelineURL(response.URL()) {
			return
		}
		status, headers := response.Status(), response.Headers()
		// Stop before aggregation: even a late successful response can prove
		// the last request was spent. A 5xx alone is not a quota signal.
		if c.stop != nil {
			if twittercontract.RefusesAccount(status) {
				c.stop("timeline_refusal")
			} else if timelineExhausted(status, headers["x-rate-limit-remaining"]) {
				c.stop("timeline_quota_exhausted")
			}
		}
		if c.accounting != nil {
			c.accounting.response(response)
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.attachments != nil {
			c.attachments.observe(response, headers)
		}
		c.evidence.TimelineSeen = true
		// Keep the first failure. Otherwise retain exhaustion over a stale
		// success arriving out of order; never synthesize a 429.
		if timelineStatusFailed(c.evidence.TimelineStatus) {
			return
		}
		if !timelineStatusFailed(status) && (c.evidence.TimelineFailure != "" ||
			timelineExhausted(c.evidence.TimelineStatus, c.evidence.RateLimitRemain)) {
			return
		}
		c.evidence.TimelineStatus = status
		c.evidence.RateLimitLimit = boundedEvidence(headers["x-rate-limit-limit"], maxEvidenceFailureLength)
		c.evidence.RateLimitRemain = boundedEvidence(headers["x-rate-limit-remaining"], maxEvidenceFailureLength)
		c.evidence.RateLimitReset = boundedEvidence(headers["x-rate-limit-reset"], maxEvidenceFailureLength)
	})
	page.OnRequestFinished(func(request playwright.Request) {
		if !isSearchTimelineURL(request.URL()) {
			return
		}
		if c.accounting != nil {
			c.accounting.end(request, false)
		}
		if c.attachments != nil {
			c.mu.Lock()
			c.attachments.finish(request)
			c.mu.Unlock()
		}
	})
	page.OnRequestFailed(func(request playwright.Request) {
		if !isSearchTimelineURL(request.URL()) {
			return
		}
		if c.accounting != nil {
			c.accounting.end(request, true)
		}
		failure := "request_failed"
		if err := request.Failure(); err != nil {
			if detail := boundedEvidence(err.Error(), maxEvidenceFailureLength); detail != "" {
				failure = detail
			}
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		c.evidence.TimelineSeen = true
		if c.evidence.TimelineFailure == "" {
			c.evidence.TimelineFailure = boundedEvidence(failure, maxEvidenceFailureLength)
		}
	})
}

// timelineExhausted requires an explicit zero, not a missing or invalid header.
func timelineExhausted(status int, remaining string) bool {
	return status >= 200 && status < 300 && strings.TrimSpace(remaining) == "0"
}

// upstreamFailed stops pagination without another DOM read or driver request.
func (c *searchEvidenceCollector) upstreamFailed() bool {
	if c.stopped != nil && c.stopped() {
		return true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.evidence.TimelineFailure != "" || timelineStatusFailed(c.evidence.TimelineStatus)
}

func (c *searchEvidenceCollector) snapshot(page playwright.Page) twittercontract.SearchEvidence {
	pageEvidence := twittercontract.SearchEvidence{
		FinalURL: boundedPageURL(page.URL()),
	}
	if title, err := page.Title(); err == nil {
		pageEvidence.PageTitle = boundedEvidence(title, maxEvidenceTitleLength)
	}
	pageEvidence.AppShell = locatorPresent(page,
		`[data-testid='primaryColumn'], [data-testid='SideNav_AccountSwitcher_Button']`)
	pageEvidence.EmptyState = locatorPresent(page,
		`[data-testid='emptyState'], [data-testid='empty_state']`)
	pageEvidence.ErrorState = locatorPresent(page,
		`[data-testid='error-detail'], [data-testid='errorDetail']`)
	if !pageEvidence.ErrorState {
		if body, err := page.Locator("body").InnerText(); err == nil {
			body = strings.ToLower(body)
			pageEvidence.ErrorState = strings.Contains(body, "something went wrong") ||
				strings.Contains(body, "try reloading") ||
				strings.Contains(body, "rate limit exceeded")
		}
	}
	// Copy network evidence last so a timeline response that lands while the
	// DOM signals are read is retained.
	evidence := c.networkSnapshot()
	evidence.FinalURL = pageEvidence.FinalURL
	evidence.PageTitle = pageEvidence.PageTitle
	evidence.AppShell = pageEvidence.AppShell
	evidence.EmptyState = pageEvidence.EmptyState
	evidence.ErrorState = pageEvidence.ErrorState
	return evidence
}

// networkSnapshot preserves passive evidence on paths that have no usable page.
func (c *searchEvidenceCollector) networkSnapshot() twittercontract.SearchEvidence {
	c.mu.Lock()
	evidence := c.evidence
	c.mu.Unlock()
	evidence.AccountStopped = c.stopped != nil && c.stopped()
	if c.accounting != nil {
		evidence.Timeline = c.accounting.snapshot()
	}
	return evidence
}

func locatorPresent(page playwright.Page, selector string) bool {
	count, err := page.Locator(selector).Count()
	return err == nil && count > 0
}

func classifyMissingFeed(evidence twittercontract.SearchEvidence) twittercontract.ResultState {
	switch {
	case evidence.AccountStopped, evidence.ErrorState,
		evidence.TimelineFailure != "",
		timelineStatusFailed(evidence.TimelineStatus):
		return twittercontract.ResultUpstreamError
	case evidence.EmptyState:
		return twittercontract.ResultExplicitEmpty
	default:
		return twittercontract.ResultUnknownTimeout
	}
}

// timelineStatusFailed shares the scan-failure boundary with missing-feed classification.
func timelineStatusFailed(status int) bool { return status >= 400 && status <= 599 }

// isSearchTimelineURL recognizes reviewed search operations, not operation names
// embedded in an unrelated URL's host, query, fragment or path segment.
func isSearchTimelineURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.User != nil ||
		(parsed.Port() != "" && parsed.Port() != "443") {
		return false
	}
	switch strings.ToLower(parsed.Hostname()) {
	case "x.com", "www.x.com", "api.x.com", "twitter.com", "www.twitter.com", "api.twitter.com":
	default:
		return false
	}
	path := parsed.EscapedPath()
	switch path {
	case "/i/search/adaptive.json", "/i/api/2/search/adaptive.json", "/2/search/adaptive.json":
		return true
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	var operation string
	switch {
	case len(parts) == 5 && parts[0] == "i" && parts[1] == "api" && parts[2] == "graphql" && parts[3] != "":
		operation = parts[4]
	case len(parts) == 3 && parts[0] == "graphql" && parts[1] != "":
		operation = parts[2]
	}
	return operation == "SearchTimeline" || operation == "SearchByRawQuery"
}

func boundedPageURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err == nil {
		// The workflow already retains the query. Keeping only route parameters
		// avoids duplicating player names in durable browser evidence.
		parsed.RawQuery = ""
		parsed.Fragment = ""
		raw = parsed.String()
	}
	return boundedEvidence(raw, maxEvidenceURLLength)
}

func boundedEvidence(value string, maximum int) string {
	value = strings.TrimSpace(value)
	if len(value) <= maximum {
		return value
	}
	return value[:maximum]
}
