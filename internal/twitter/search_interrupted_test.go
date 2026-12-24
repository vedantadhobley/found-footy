// Interrupted-search tests preserve candidates without counting partial scans as usable.
package twitter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mxschmitt/playwright-go"
	"github.com/stretchr/testify/require"

	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
)

// interruptedBrowser exercises the real handler without cookies or upstream traffic.
type interruptedBrowser struct {
	fakeBrowser
	page *interruptedPage
	url  string
}

// Navigate installs the real listeners before a successful synthetic first page.
func (b *interruptedBrowser) Navigate(_ context.Context, url string, _ time.Duration, observe func(playwright.Page) error) (playwright.Page, error) {
	b.url = url
	if err := observe(b.page); err != nil {
		return nil, err
	}
	b.page.respond(http.StatusOK)
	return b.page, nil
}

// interruptedPage fails pagination after one real scroll-loop candidate extraction.
type interruptedPage struct {
	windowHTTPPage
	observers        accountingPage
	navigated        func(playwright.Frame)
	redirect         playwright.Frame
	statuses         []int
	exhaustOnScroll  bool
	transportFailure bool
	scrollError      bool
	closed           bool
	bodyText         string
	routeErr         error
}

// Route models page setup without issuing media requests.
func (p *interruptedPage) Route(any, func(playwright.Route), ...int) error { return p.routeErr }

// Close records per-search cleanup, never shared browser cleanup.
func (p *interruptedPage) Close(...playwright.PageCloseOptions) error { p.closed = true; return nil }

// Locator supplies rendered tweet text without treating its words as an interstitial.
func (p *interruptedPage) Locator(selector string, options ...playwright.PageLocatorOptions) playwright.Locator {
	if selector == "body" {
		return &interruptedTextLocator{text: p.bodyText}
	}
	return p.windowHTTPPage.Locator(selector, options...)
}

// interruptedTextLocator exposes a body substring without adding a real error selector.
type interruptedTextLocator struct {
	windowHTTPLocator
	text string
}

// InnerText returns ordinary rendered content that may mention upstream error phrases.
func (l *interruptedTextLocator) InnerText(...playwright.LocatorInnerTextOptions) (string, error) {
	return l.text, nil
}

// OnRequest captures only passive browser notifications.
func (p *interruptedPage) OnRequest(fn func(playwright.Request)) { p.observers.request = fn }

// OnFrameNavigated lets a test redirect the page after initial verification.
func (p *interruptedPage) OnFrameNavigated(fn func(playwright.Frame)) { p.navigated = fn }

// OnResponse captures observed status and bounded quota evidence.
func (p *interruptedPage) OnResponse(fn func(playwright.Response)) { p.observers.response = fn }

// OnRequestFinished captures successful transport completion independently of HTTP status.
func (p *interruptedPage) OnRequestFinished(fn func(playwright.Request)) { p.observers.finished = fn }

// OnRequestFailed captures the failed timeline transport without request-body access.
func (p *interruptedPage) OnRequestFailed(fn func(playwright.Request)) { p.observers.failed = fn }

// respond supplies distinct request identity and status/header/finish notifications.
func (p *interruptedPage) respond(status int) {
	remaining := "49"
	if status >= 400 {
		remaining = "0"
	}
	p.respondWithRemaining(status, remaining)
}

// respondWithRemaining separates quota evidence from HTTP status.
func (p *interruptedPage) respondWithRemaining(status int, remaining string) {
	request := &accountingRequest{url: accountingTimelineURL}
	p.observers.request(request)
	p.observers.response(&accountingResponse{request: request, status: status,
		headers: map[string]string{"x-rate-limit-remaining": remaining}})
	p.observers.finished(request)
}

// Evaluate injects a pagination failure only after the initial candidate was extracted.
func (p *interruptedPage) Evaluate(expression string, args ...any) (any, error) {
	if expression != `() => window.scrollBy(0, window.innerHeight)` {
		return p.windowPage.Evaluate(expression, args...)
	}
	p.Scrolls++
	if p.exhaustOnScroll {
		p.respondWithRemaining(http.StatusOK, "0")
	}
	if p.redirect != nil {
		p.navigated(p.redirect)
	}
	if p.transportFailure {
		request := &accountingRequest{url: accountingTimelineURL}
		p.observers.request(request)
		p.observers.failed(request)
	}
	for _, status := range p.statuses {
		p.respond(status)
	}
	if p.scrollError {
		return nil, errors.New("synthetic scroll failed after timeline failure")
	}
	return nil, nil
}

// TestSearchInterruptedPaginationPreservesCandidates pins both the failed scan and its useful work.
func TestSearchInterruptedPaginationPreservesCandidates(t *testing.T) {
	for _, test := range []struct {
		name             string
		statuses         []int
		transportFailure bool
		scrollError      bool
		wantStatus       int
	}{
		{name: "429", statuses: []int{429}, wantStatus: 429},
		{name: "503", statuses: []int{503}, wantStatus: 503},
		{name: "429_then_200", statuses: []int{429, 200}, wantStatus: 429},
		{name: "503_then_200", statuses: []int{503, 200}, wantStatus: 503},
		{name: "429_then_503_then_200", statuses: []int{429, 503, 200}, wantStatus: 429},
		{name: "transport_failure", transportFailure: true, wantStatus: 200},
		{name: "transport_failure_then_200", transportFailure: true, statuses: []int{200}, wantStatus: 200},
		{name: "failed_scroll_preserves_extracted_candidate", statuses: []int{503}, scrollError: true, wantStatus: 503},
	} {
		t.Run(test.name, func(t *testing.T) {
			page := &interruptedPage{statuses: test.statuses, transportFailure: test.transportFailure,
				scrollError: test.scrollError, windowHTTPPage: windowHTTPPage{
					windowPage: windowPage{Batches: windowFeed(time.Minute, windowTweet(1, 0)).Batches},
				}}
			browser := &interruptedBrowser{page: page}
			service := NewService(browser, ServiceOptions{CookieFile: t.TempDir() + "/cookies.json", MaxScrolls: 5,
				ScrollWait: time.Second})
			window := &twittercontract.SearchWindow{EarliestTweetAt: time.Now().UTC().Add(-3 * time.Minute)}
			request := SearchRequest{Query: "player filter:videos", Window: window}
			body, err := json.Marshal(request)
			require.NoError(t, err)
			recorder := httptest.NewRecorder()
			service.handleSearch(recorder, httptest.NewRequest(http.MethodPost, "/search", bytes.NewReader(body)))
			require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
			var result SearchResponse
			require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &result))
			require.Equal(t, "unavailable", result.Status)
			require.Equal(t, twittercontract.ResultUpstreamError, result.ResultState)
			require.False(t, result.ResultState.Usable())
			require.Equal(t, stopUpstreamError, result.StopReason)
			require.Len(t, result.Videos, 1)
			require.Equal(t, windowURL(1), result.Videos[0].TweetURL)
			require.Equal(t, 1, result.Count)
			require.Equal(t, 1, result.InitialArticles)
			require.Equal(t, 1, result.TweetsParsed)
			require.Equal(t, 1, result.VideoTweets)
			require.True(t, window.Equal(*result.Window))
			require.Equal(t, buildSearchURL(request.Query), browser.url)
			require.Equal(t, test.wantStatus, result.Evidence.TimelineStatus)
			require.Equal(t, test.transportFailure, result.Evidence.TimelineFailure != "")
			if test.wantStatus >= 400 {
				require.Equal(t, "0", result.Evidence.RateLimitRemain)
			}
			require.Equal(t, 1, page.Scrolls, "failed pagination must not trigger another scroll")
			require.Equal(t, 1, page.Extractions)
			require.True(t, page.closed)
			state, _ := service.State()
			require.Equal(t, StateDegraded, state)
			require.NotNil(t, result.Evidence.Timeline)
			require.Equal(t, 1+len(test.statuses), result.Evidence.Timeline.Responses)
		})
	}
}

// TestSearchEvidenceFailureRemainsSticky covers body failures after headers and later successes.
func TestSearchEvidenceFailureRemainsSticky(t *testing.T) {
	page := &accountingPage{}
	collector := &searchEvidenceCollector{accounting: newTimelineAccounting()}
	collector.observe(page)
	request := &accountingRequest{url: accountingTimelineURL}
	page.request(request)
	page.response(&accountingResponse{request: request, status: 200})
	page.failed(request)
	later := &accountingRequest{url: accountingTimelineURL}
	page.request(later)
	page.response(&accountingResponse{request: later, status: 503,
		headers: map[string]string{"x-rate-limit-remaining": "0"}})
	page.finished(later)
	successful := &accountingRequest{url: accountingTimelineURL}
	page.request(successful)
	page.response(&accountingResponse{request: successful, status: 200,
		headers: map[string]string{"x-rate-limit-remaining": "49"}})
	evidence := collector.networkSnapshot()
	require.True(t, collector.upstreamFailed())
	require.Equal(t, 503, evidence.TimelineStatus)
	require.NotEmpty(t, evidence.TimelineFailure)
	require.Equal(t, "0", evidence.RateLimitRemain)
	require.Equal(t, twittercontract.ResultUpstreamError, classifyMissingFeed(evidence))
	require.Equal(t, 3, evidence.Timeline.Responses)
	require.Equal(t, 1, evidence.Timeline.Failed)
}

// TestRenderedTweetErrorWordsRemainUsable keeps missing-feed heuristics out of healthy scans.
func TestRenderedTweetErrorWordsRemainUsable(t *testing.T) {
	page := &interruptedPage{bodyText: "tweet: something went wrong; try reloading; rate limit exceeded",
		windowHTTPPage: windowHTTPPage{
			windowPage: windowPage{Batches: windowFeed(time.Minute, windowTweet(1, 0)).Batches},
		}}
	service := NewService(&interruptedBrowser{page: page}, ServiceOptions{
		CookieFile: t.TempDir() + "/cookies.json", MaxScrolls: 1,
		ScrollWait: time.Nanosecond,
	})
	recorder := httptest.NewRecorder()
	service.handleSearch(recorder, httptest.NewRequest(http.MethodPost, "/search",
		bytes.NewBufferString(`{"query":"fixture filter:videos"}`)))
	require.Equal(t, http.StatusOK, recorder.Code)
	var result SearchResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &result))
	require.True(t, result.Evidence.ErrorState, "fixture must exercise the existing body-text fallback")
	require.Equal(t, twittercontract.ResultRendered, result.ResultState)
	require.True(t, result.ResultState.Usable())
	require.Equal(t, "success", result.Status)
	require.Len(t, result.Videos, 1)
	state, _ := service.State()
	require.Equal(t, StateHealthy, state)
}
