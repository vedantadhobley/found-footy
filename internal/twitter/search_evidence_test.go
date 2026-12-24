// Search endpoint evidence tests cover reviewed routes and new-operation failure accounting without upstream I/O.
package twitter

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mxschmitt/playwright-go"
	"github.com/stretchr/testify/require"

	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
)

const rawQueryTimelineURL = "https://x.com/i/api/graphql/fixture/SearchByRawQuery?variables=private-cursor"

// TestSearchTimelineURLMatchesReviewedEndpoints rejects substring false positives while preserving known endpoint families.
func TestSearchTimelineURLMatchesReviewedEndpoints(t *testing.T) {
	for _, raw := range []string{
		accountingTimelineURL, rawQueryTimelineURL,
		"https://twitter.com/i/api/graphql/hash/SearchByRawQuery",
		"https://www.x.com/i/api/graphql/hash/SearchTimeline",
		"HTTPS://X.COM:443/i/api/graphql/hash/SearchByRawQuery",
		"https://api.x.com/graphql/hash/SearchByRawQuery",
		"https://api.twitter.com/graphql/hash/SearchTimeline",
		"https://x.com/i/search/adaptive.json?q=goal",
		"https://twitter.com/i/api/2/search/adaptive.json?q=goal",
		"https://api.twitter.com/2/search/adaptive.json?q=goal",
	} {
		t.Run(raw, func(t *testing.T) { require.True(t, isSearchTimelineURL(raw)) })
	}
	for _, raw := range []string{
		"", "not-a-url", "/i/api/graphql/hash/SearchByRawQuery",
		"http://x.com/i/api/graphql/hash/SearchByRawQuery",
		"https://x.com:8443/i/api/graphql/hash/SearchByRawQuery",
		"https://x.com.evil.test/i/api/graphql/hash/SearchByRawQuery",
		"https://notx.com/i/api/graphql/hash/SearchTimeline",
		"https://evil.test/i/search/adaptive.json",
		"https://x.com@evil.test/i/api/graphql/hash/SearchByRawQuery",
		"https://user@x.com/i/api/graphql/hash/SearchByRawQuery",
		"https://x.com/home?operation=SearchTimeline",
		"https://x.com/home#SearchByRawQuery",
		"https://x.com/i/api/graphql/hash/HomeTimeline?query=SearchTimeline",
		"https://x.com/i/api/graphql/hash/NotSearchTimeline",
		"https://x.com/i/api/graphql/hash/SearchByRawQuerySuffix",
		"https://x.com/i/api/graphql//SearchByRawQuery",
		"https://x.com/i/api/graphql/hash/SearchByRawQuery/extra",
		"https://x.com/i/api/graphql/hash/SearchByRawQuery/",
		"https://x.com/unrelated/search/adaptive.json",
		"https://x.com/i/search/adaptive.json/extra",
		"https://x.com/i/api/graphql/hash%2FSearchTimeline/HomeTimeline",
	} {
		t.Run(raw, func(t *testing.T) { require.False(t, isSearchTimelineURL(raw)) })
	}
}

// TestRawQueryEvidenceKeepsQuotaAndFailure joins the new operation's request lifecycle without copying private request data.
func TestRawQueryEvidenceKeepsQuotaAndFailure(t *testing.T) {
	page := &accountingPage{}
	collector := &searchEvidenceCollector{accounting: newTimelineAccounting()}
	collector.observe(page)
	failed := &accountingRequest{url: rawQueryTimelineURL}
	page.request(failed)
	page.response(&accountingResponse{request: failed, status: http.StatusTooManyRequests,
		headers: map[string]string{"x-rate-limit-limit": "50", "x-rate-limit-remaining": "0", "x-rate-limit-reset": "2000000000"}})
	page.finished(failed)
	unrelated := &accountingRequest{url: "https://unrelated.test/i/api/graphql/hash/SearchByRawQuery"}
	page.request(unrelated)
	page.response(&accountingResponse{request: unrelated, status: http.StatusServiceUnavailable})
	page.failed(unrelated)
	later := &accountingRequest{url: rawQueryTimelineURL}
	page.request(later)
	page.response(&accountingResponse{request: later, status: http.StatusOK,
		headers: map[string]string{"x-rate-limit-remaining": "49"}})
	page.finished(later)
	evidence := collector.networkSnapshot()
	require.True(t, collector.upstreamFailed())
	require.True(t, evidence.TimelineSeen)
	require.Equal(t, http.StatusTooManyRequests, evidence.TimelineStatus)
	require.Equal(t, "0", evidence.RateLimitRemain)
	require.Equal(t, "50", evidence.RateLimitLimit)
	require.Equal(t, "2000000000", evidence.RateLimitReset)
	require.Equal(t, 2, evidence.Timeline.Requests)
	require.Equal(t, 2, evidence.Timeline.Responses)
	require.Equal(t, 2, evidence.Timeline.Finished)
	require.Zero(t, evidence.Timeline.Failed)
	require.Zero(t, evidence.Timeline.ServerErrors)
	require.Zero(t, evidence.Timeline.UnmatchedEvents)
	require.Equal(t, 1, evidence.Timeline.RateLimited)
	require.Equal(t, int64(0), *evidence.Timeline.Records[0].RateLimitRemain)
	encoded, err := json.Marshal(evidence.Timeline)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "private-cursor")
	require.NotContains(t, string(encoded), "https://")
}

// TestRawQueryEvidenceCapturesTransportFailure keeps a body failure unavailable even after later successful headers.
func TestRawQueryEvidenceCapturesTransportFailure(t *testing.T) {
	page := &accountingPage{}
	collector := &searchEvidenceCollector{accounting: newTimelineAccounting()}
	collector.observe(page)
	request := &accountingRequest{url: rawQueryTimelineURL}
	page.request(request)
	page.response(&accountingResponse{request: request, status: http.StatusOK})
	page.failed(request)
	later := &accountingRequest{url: rawQueryTimelineURL}
	page.request(later)
	page.response(&accountingResponse{request: later, status: http.StatusOK})
	page.finished(later)
	evidence := collector.networkSnapshot()
	require.True(t, collector.upstreamFailed())
	require.Equal(t, twittercontract.ResultUpstreamError, classifyMissingFeed(evidence))
	require.NotEmpty(t, evidence.TimelineFailure)
	require.Equal(t, 2, evidence.Timeline.Requests)
	require.Equal(t, 2, evidence.Timeline.Responses)
	require.Equal(t, 1, evidence.Timeline.Failed)
	require.Equal(t, 1, evidence.Timeline.Finished)
}

// rawQueryInterruptedPage reuses existing rendered-feed fixtures while changing only the observed timeline operation.
type rawQueryInterruptedPage struct {
	interruptedPage
	status int
}

// respondRawQuery emits the new operation's passive request, header and completion notifications.
func (p *rawQueryInterruptedPage) respondRawQuery(status int) {
	request := &accountingRequest{url: rawQueryTimelineURL}
	p.observers.request(request)
	p.observers.response(&accountingResponse{request: request, status: status,
		headers: map[string]string{"x-rate-limit-remaining": "0"}})
	p.observers.finished(request)
}

// Evaluate fails pagination only after the real scroll loop has extracted its first candidate.
func (p *rawQueryInterruptedPage) Evaluate(expression string, args ...any) (any, error) {
	if expression != `() => window.scrollBy(0, window.innerHeight)` {
		return p.interruptedPage.Evaluate(expression, args...)
	}
	p.Scrolls++
	p.respondRawQuery(p.status)
	return nil, nil
}

// rawQueryInterruptedBrowser installs the actual observer on an existing offline page fixture.
type rawQueryInterruptedBrowser struct {
	fakeBrowser
	page *rawQueryInterruptedPage
}

// Navigate starts a successful new-operation scan without authenticating or contacting X.
func (b *rawQueryInterruptedBrowser) Navigate(_ context.Context, _ string, _ time.Duration, observe func(playwright.Page) error) (playwright.Page, error) {
	if err := observe(b.page); err != nil {
		return nil, err
	}
	b.page.respondRawQuery(http.StatusOK)
	return b.page, nil
}

// TestRawQueryInterruptedPaginationPreservesCandidates proves a new-operation failure cannot discard an extracted clip or count as usable.
func TestRawQueryInterruptedPaginationPreservesCandidates(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			page := &rawQueryInterruptedPage{status: status, interruptedPage: interruptedPage{
				windowHTTPPage: windowHTTPPage{windowPage: windowPage{Batches: windowFeed(time.Minute, windowTweet(1, 0)).Batches}},
			}}
			service := NewService(&rawQueryInterruptedBrowser{page: page}, ServiceOptions{
				CookieFile: t.TempDir() + "/cookies.json", MaxScrolls: 5,
				ScrollWait: time.Nanosecond,
			})
			body, err := json.Marshal(SearchRequest{Query: "player filter:videos",
				Window: &twittercontract.SearchWindow{EarliestTweetAt: time.Now().UTC().Add(-3 * time.Minute)}})
			require.NoError(t, err)
			recorder := httptest.NewRecorder()
			service.handleSearch(recorder, httptest.NewRequest(http.MethodPost, "/search", bytes.NewReader(body)))
			require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
			var result SearchResponse
			require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &result))
			require.Equal(t, twittercontract.ResultUpstreamError, result.ResultState)
			require.False(t, result.ResultState.Usable())
			require.Equal(t, stopUpstreamError, result.StopReason)
			require.Equal(t, status, result.Evidence.TimelineStatus)
			require.Len(t, result.Videos, 1)
			require.Equal(t, windowURL(1), result.Videos[0].TweetURL)
			require.Equal(t, 1, page.Scrolls)
			require.Equal(t, 1, page.Extractions)
			require.True(t, page.closed)
			require.Equal(t, 2, result.Evidence.Timeline.Requests)
			require.Equal(t, 2, result.Evidence.Timeline.Responses)
			require.Equal(t, 2, result.Evidence.Timeline.Finished)
		})
	}
}
