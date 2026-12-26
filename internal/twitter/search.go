// search.go — the twitter service's /search endpoint. Consumes JSON
// requests from Discovery workflow (via internal/infra/twitter's HTTP
// client) and navigates a headless Playwright Firefox to Twitter's
// search results, scrolls through the Latest feed, extracts tweets
// carrying video content, and returns them as VideoRef entries.
//
// Design ref: docs/design/proposals/twitter-port.md § T/c. Historical
// behavior is documented in docs/design/python-functional-spec/twitter-service.md;
// the retired source remains available through the Python-retirement decision.
//
// Search flow (top-to-bottom):
//
//  1. Validate request — POST-only, empty query rejected.
//  2. mtime check — reload cookies from shared backup file if newer
//     (reuses maybeReloadCookies from auth.go — no separate call to
//     EnsureAuthenticated on the hot path).
//  3. Build search URL — `q + " filter:videos"` appended by Discovery's
//     query builder is already in req.Query; service adds URL params
//     `src=typed_query&f=live` (Latest sort).
//  4. Navigate + combined verify — navigate directly to search URL,
//     check for SideNav_AccountSwitcher_Button as part of that page's
//     load. Present → session valid; absent + URL redirected to /login
//     → transition to StateUnauthenticated. Saves ~3-4s vs a separate
//     /home verify per the 2026-07-22 design note.
//  5. Wait for a tweet, explicit-empty selector, or known error selector.
//     A missing feed is classified from bounded DOM and timeline evidence;
//     only rendered and explicit-empty states are usable observations.
//  6. Scroll loop with four stop conditions (age / max_scrolls /
//     feed_exhausted / consecutive_already_seen). DOM extraction via a single JS
//     evaluate per scroll for IPC efficiency.
//  7. Match already rendered root players to completed timeline attachments.
//     BackupCookies on success — persists Twitter's rotated csrf
//     tokens to the shared file. Fingerprint dedupe skips no-op writes.
//  8. Return SearchResponse with a bounded result state, secret-free evidence,
//     videos, and feed/extraction diagnostics.
package twitter

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/mxschmitt/playwright-go"

	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
)

// VideoRef is the shared browser-to-worker video contract.
type VideoRef = twittercontract.VideoRef

// SearchRequest is the shared JSON body of POST /search.
type SearchRequest = twittercontract.SearchRequest

// SearchResponse is the shared classified search payload.
type SearchResponse = twittercontract.SearchResponse

// SearchErrorBody is the structured error payload. error_class is a
// stable enum so callers can branch on it without regex-matching
// error messages. Same taxonomy shape as /authenticate.
type SearchErrorBody = twittercontract.SearchErrorBody

// Stop-reason constants. Kept as an unexported enum-shape rather than
// a typed enum because the values live inside SearchResponse.StopReason
// (JSON string) — enum ceremony would just make the code noisier.
const (
	stopAge             = "age"
	stopMaxScrolls      = "max_scrolls"
	stopFeedTimeout     = "feed_timeout"
	stopExplicitEmpty   = "explicit_empty"
	stopFeedExhausted   = "feed_exhausted"
	stopConsecutiveSeen = "consecutive_seen"
	stopUpstreamError   = "upstream_error"
)

// error_class enum values.
const (
	errClassBadRequest       = "bad_request"
	errClassEmptyQuery       = "empty_query"
	errClassMethodNotAllowed = "method_not_allowed"
	errClassAuthExpired      = "auth_expired"
	errClassNavigation       = "navigation_failed"
	errClassInternal         = "internal"
)

// handleSearch is the POST /search handler. See file-level docstring
// for the full flow.
func (s *Service) handleSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeSearchError(w, http.StatusMethodNotAllowed, errClassMethodNotAllowed, "POST required")
		return
	}

	var req SearchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeSearchError(w, http.StatusBadRequest, errClassBadRequest, "invalid JSON: "+err.Error())
		return
	}
	req.Query = strings.TrimSpace(req.Query)
	if req.Query == "" {
		writeSearchError(w, http.StatusBadRequest, errClassEmptyQuery, "query is required")
		return
	}
	if err := req.ValidateWindow(); err != nil {
		writeSearchError(w, http.StatusBadRequest, errClassBadRequest, err.Error())
		return
	}
	if req.AllowSharedMedia && (s.accountPermit == "" || req.Window == nil) {
		writeSearchError(w, http.StatusBadRequest, errClassBadRequest, "shared media requires a guarded fixed-window search")
		return
	}

	maxAgeMinutes := req.MaxAgeMinutes
	if maxAgeMinutes <= 0 {
		maxAgeMinutes = defaultMaxAgeMinutes
	}

	excludeIDs := normalizeExcludeIDs(req.ExcludeURLs)
	recheck := make(map[string]struct{}, len(req.RecheckURLs))
	if s.accountPermit != "" && req.Window != nil {
		for _, u := range req.RecheckURLs {
			recheck[u] = struct{}{}
		}
	}
	s.authMu.Lock()
	defer s.authMu.Unlock()
	if s.accountStopped() {
		writeAccountStop(w)
		return
	}

	// Mark busy for /status visibility. Held for the whole search (nav +
	// scroll + backup). /status reflects this via `busy: true`.
	s.setBusy(true)
	defer s.setBusy(false)

	// Reload the current session under the same lock as explicit verification.
	s.mu.RLock()
	lastLoadedMtime := s.lastLoadedMtime
	s.mu.RUnlock()
	// A guarded browser cannot fall back to its cached profile.
	if _, err := s.maybeReloadCookies(r.Context(), lastLoadedMtime); err != nil {
		writeSearchError(w, http.StatusInternalServerError, errClassInternal, "reload cookies: "+err.Error())
		return
	}

	start := time.Now()
	searchURL := buildSearchURL(req.Query)

	evidenceCollector := &searchEvidenceCollector{accounting: newTimelineAccounting()}
	if s.accountPermit != "" {
		evidenceCollector.stopped, evidenceCollector.stop = s.accountStopped, s.stopAccount
		evidenceCollector.attachments = &timelineAttachments{allowShared: req.AllowSharedMedia}
	}
	var page playwright.Page
	defer func() {
		if page != nil {
			_ = page.Close()
		}
	}()
	// LIFO snapshots before cleanup, without waiting for unfinished requests.
	// Separate defers preserve page cleanup even if a diagnostic sink panics.
	var stats searchStats
	defer func() { s.emitTimelineAccounting(evidenceCollector, stats) }()
	if s.accountStopped() {
		writeAccountStop(w)
		return
	}
	page, err := s.browser.Navigate(r.Context(), searchURL, s.pageLoadTimeout, evidenceCollector.prepareSearch)
	if err != nil {
		s.SetState(StateDegraded, "search navigation failed")
		evidence := evidenceCollector.networkSnapshot()
		evidence.TimelineFailure = "navigation_failed"
		s.RecordSearchObservation(twittercontract.ResultUnknownTimeout, evidence.TimelineStatus)
		writeSearchClassifiedError(w, http.StatusBadGateway, errClassNavigation,
			"navigate: "+err.Error(), twittercontract.ResultUnknownTimeout,
			evidence)
		return
	}

	// Combined verify+search: check for the logged-in indicator on this
	// same page load. Timeout is short (5s) — the SPA shell renders
	// quickly if the session is valid; a longer wait means we're either
	// dealing with a slow page or an auth redirect.
	if !verifyOnSearchPage(page) {
		s.stopAccount("login")
		s.SetState(StateUnauthenticated, "search navigation redirected to login/flow")
		evidence := evidenceCollector.snapshot(page)
		s.RecordSearchObservation(twittercontract.ResultLogin, evidence.TimelineStatus)
		writeSearchClassifiedError(w, http.StatusServiceUnavailable, errClassAuthExpired,
			"session unauthenticated", twittercontract.ResultLogin, evidence)
		return
	}
	articles := page.Locator(`article[data-testid='tweet']`)
	// Wait for the first classified DOM state. Explicit empty and known error
	// states return as soon as X renders them instead of burning the full feed
	// timeout waiting only for a tweet article.
	stateErr := page.Locator(
		`article[data-testid='tweet'], [data-testid='emptyState'], [data-testid='empty_state'], [data-testid='error-detail'], [data-testid='errorDetail']`,
	).First().WaitFor(
		playwright.LocatorWaitForOptions{Timeout: playwright.Float(float64(s.tweetFeedTimeout / time.Millisecond))},
	)
	if stateErr != nil && !errors.Is(stateErr, playwright.ErrTimeout) {
		s.SetState(StateDegraded, "search feed locator failed")
		writeSearchClassifiedError(w, http.StatusInternalServerError, errClassInternal,
			"wait for search state: "+stateErr.Error(), "", evidenceCollector.networkSnapshot())
		return
	}
	initialArticles, _ := articles.Count()
	if initialArticles == 0 {
		// Authentication was proven on this navigation. Preserve any cookie
		// refresh even when the feed did not render. The explicit page/upstream
		// state below decides whether this is a usable empty observation.
		_ = s.BackupCookies(r.Context())
		evidence := evidenceCollector.snapshot(page)
		resultState := classifyMissingFeed(evidence)
		stopReason := stopFeedTimeout
		status := "unavailable"
		if resultState == twittercontract.ResultExplicitEmpty {
			stopReason = stopExplicitEmpty
			status = "success"
			s.SetState(StateHealthy, "verified inline with explicit empty search")
		} else {
			s.SetState(StateDegraded, "search feed unavailable: "+string(resultState))
		}
		s.RecordSearchObservation(resultState, evidence.TimelineStatus)
		writeSearchOK(w, SearchResponse{
			Window:      req.Window,
			Status:      status,
			ResultState: resultState,
			Evidence:    evidence,
			Videos:      nil,
			Count:       0,
			Query:       req.Query,
			StopReason:  stopReason,
			Scrolls:     0,
			Elapsed:     time.Since(start).String(),
		})
		return
	}
	s.SetState(StateHealthy, "verified inline with rendered search")

	// Let the first rendered tweet finish painting before extraction. The feed
	// itself is already proven present above; this short, best-effort wait only
	// reduces partial-DOM reads and must not redefine what counts as a result.
	_ = page.Locator(
		`article[data-testid='tweet'] [data-testid='tweetText']`,
	).First().WaitFor(playwright.LocatorWaitForOptions{
		Timeout: playwright.Float(2000),
	})

	videos, stopReason, scrolls, stats, extractErr := s.scrollAndExtract(
		r.Context(), page, excludeIDs, recheck, maxAgeMinutes, req.Window, evidenceCollector.upstreamFailed,
	)
	if extractErr != nil && !evidenceCollector.upstreamFailed() {
		writeSearchClassifiedError(w, http.StatusInternalServerError, errClassInternal,
			"extract: "+extractErr.Error(), "", evidenceCollector.networkSnapshot())
		return
	}

	// Persist any rotated csrf tokens to the shared file. Fingerprint
	// dedupe means no-op writes when nothing rotated.
	_ = s.BackupCookies(r.Context())

	// Read only completed responses, outside the driver callbacks. Recheck
	// scan health after this local work before changing any candidate.
	matches := evidenceCollector.matchAttachments(r.Context(), videos, stats.media)
	evidence := evidenceCollector.snapshot(page)
	resultState := twittercontract.ResultRendered
	status := "success"
	// Missing-feed body heuristics can also match ordinary tweet text. Only
	// observed timeline failures interrupt an otherwise rendered search.
	if evidence.AccountStopped || evidence.TimelineFailure != "" || timelineStatusFailed(evidence.TimelineStatus) {
		resultState = twittercontract.ResultUpstreamError
		status = "unavailable"
		stopReason = stopUpstreamError
		s.SetState(StateDegraded, "search scan interrupted by upstream failure")
	}
	usable := resultState.Usable() && r.Context().Err() == nil
	if usable {
		stats.attachmentMP4s = matches.apply(videos)
	}
	videos = stats.finalizeMedia(videos, usable, req.AllowSharedMedia && evidenceCollector.attachments != nil)
	s.RecordSearchObservation(resultState, evidence.TimelineStatus)

	writeSearchOK(w, SearchResponse{
		Window:          req.Window,
		Status:          status,
		ResultState:     resultState,
		Evidence:        evidence,
		Videos:          videos,
		Count:           len(videos),
		Query:           req.Query,
		StopReason:      stopReason,
		Scrolls:         scrolls,
		InitialArticles: initialArticles,
		TweetsParsed:    stats.tweetsParsed,
		VideoTweets:     stats.videoTweets,
		Media:           stats.diagnostics,
		Elapsed:         time.Since(start).String(),
	})
}

// buildSearchURL composes the Twitter search URL. Query is
// URL-encoded; `filter:videos` is expected to be in req.Query already
// (Discovery's query builder appends it per D1). URL params
// src=typed_query + f=live are the service's concern.
func buildSearchURL(query string) string {
	return fmt.Sprintf(
		"https://x.com/search?q=%s&src=typed_query&f=live",
		url.QueryEscape(query),
	)
}

// verifyOnSearchPage decides whether the loaded search page is an
// authenticated session, leaning on the RELIABLE signal (the login
// redirect) rather than the presence of a specific decorative element.
//
// X always redirects logged-out users to /login or /i/flow/…, so a
// redirect is the authoritative "unauthenticated". A logged-in page is
// confirmed by any app-shell element — primaryColumn (the main content
// column, present on every authed page incl. search and painted early),
// with the sidebar AccountSwitcher kept as a fallback. If NEITHER positive
// element appears but there is ALSO no login redirect, the session is
// almost certainly valid (X would have redirected), so we proceed rather
// than fail. The feed classifier then distinguishes an explicit empty state
// from an unavailable page instead of manufacturing a spurious 500.
//
// The old code required the AccountSwitcher button specifically, which
// does not reliably render on the search page under headless — ~17% of
// searches false-failed to HTTP 500 with a perfectly valid session
// (decisions.md 2026-08-12).
func verifyOnSearchPage(page playwright.Page) bool {
	// Authoritative negative: a login/flow redirect (may already have
	// happened during Navigate).
	if isLoginURL(page.URL()) {
		return false
	}
	// Positive: any logged-in app-shell element. Short timeout — the shell
	// paints quickly when the session is valid.
	_ = page.Locator(
		`[data-testid='primaryColumn'], [data-testid='SideNav_AccountSwitcher_Button']`,
	).First().WaitFor(playwright.LocatorWaitForOptions{Timeout: playwright.Float(5000)})
	// Re-check even after a successful wait: the shell can precede a redirect.
	// No shell element AND no login redirect: logged-out users always get
	// redirected, so the session is valid — proceed. A broken page falls
	// through to the feed classifier and becomes unknown_timeout rather than
	// either an authentication failure or a usable empty observation.
	return !isLoginURL(page.URL())
}

// scrollAndExtract implements the scroll loop with four stop conditions
// (age / max_scrolls / feed_exhausted / consecutive_already_seen). Returns the
// videos collected, the stop reason that terminated the loop, and the
// scroll count actually performed.
//
// DOM extraction happens in a single JS block per scroll (see
// extractTweetsJS) rather than per-tweet Playwright locators to
// minimize IPC round-trips.
