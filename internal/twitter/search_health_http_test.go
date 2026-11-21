// Search-handler regressions distinguish final usable feeds from authentication and partial scans.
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

// healthHTTPBrowser provides a page without opening an upstream browser.
type healthHTTPBrowser struct {
	fakeBrowser
	page playwright.Page
}

// Navigate returns only the synthetic feed used by handler availability tests.
func (b *healthHTTPBrowser) Navigate(context.Context, string, time.Duration, func(playwright.Page)) (playwright.Page, error) {
	return b.page, nil
}

// healthMissingPage supplies an authenticated shell without a feed or empty marker.
type healthMissingPage struct{ windowHTTPPage }

// Locator hides the explicit-empty selector while retaining the synthetic app shell.
func (p *healthMissingPage) Locator(selector string, options ...playwright.PageLocatorOptions) playwright.Locator {
	if selector == `[data-testid='emptyState'], [data-testid='empty_state']` {
		return &windowHTTPLocator{}
	}
	return p.windowHTTPPage.Locator(selector, options...)
}

// TestSearchHandlerAuditsFinalAvailability proves recovery requires the final feed outcome.
func TestSearchHandlerAuditsFinalAvailability(t *testing.T) {
	for _, test := range []struct {
		name      string
		page      playwright.Page
		previous  bool
		wantState twittercontract.ResultState
		wantAudit string
	}{
		{"rendered", &windowHTTPPage{windowPage: windowPage{Batches: windowFeed(time.Minute, windowTweet(1, 0)).Batches}}, true, twittercontract.ResultRendered, "twitter.search_recovered"},
		{"explicit-empty", &windowHTTPPage{empty: true}, true, twittercontract.ResultExplicitEmpty, "twitter.search_recovered"},
		{"missing-feed", &healthMissingPage{windowHTTPPage: windowHTTPPage{empty: true}}, false, twittercontract.ResultUnknownTimeout, "twitter.search_unavailable"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var audits []string
			svc := NewService(&healthHTTPBrowser{page: test.page}, ServiceOptions{
				CookieFile: t.TempDir() + "/cookies.json", MaxScrolls: 1,
				ScrollJitterMin: time.Nanosecond, ScrollJitterMax: time.Nanosecond,
				AuditEmit: func(action string, _ map[string]any) {
					if action == "twitter.search_unavailable" || action == "twitter.search_recovered" {
						audits = append(audits, action)
					}
				},
			})
			if test.previous {
				svc.RecordSearchObservation(twittercontract.ResultUpstreamError, http.StatusNotFound)
				audits = nil
			}
			body, err := json.Marshal(SearchRequest{Query: "player filter:videos"})
			require.NoError(t, err)
			response := httptest.NewRecorder()
			svc.handleSearch(response, httptest.NewRequest(http.MethodPost, "/search", bytes.NewReader(body)))
			require.Equal(t, http.StatusOK, response.Code)
			var result SearchResponse
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
			require.Equal(t, test.wantState, result.ResultState)
			require.Equal(t, []string{test.wantAudit}, audits)
		})
	}
}

// TestInterruptedScanNeverAuditsRecovery keeps a rendered-then-failed scan unavailable.
func TestInterruptedScanNeverAuditsRecovery(t *testing.T) {
	page := &rawQueryInterruptedPage{status: http.StatusTooManyRequests, interruptedPage: interruptedPage{
		windowHTTPPage: windowHTTPPage{windowPage: windowPage{Batches: windowFeed(time.Minute, windowTweet(1, 0)).Batches}},
	}}
	var audits []string
	svc := NewService(&rawQueryInterruptedBrowser{page: page}, ServiceOptions{
		CookieFile: t.TempDir() + "/cookies.json", MaxScrolls: 5,
		ScrollJitterMin: time.Nanosecond, ScrollJitterMax: time.Nanosecond,
		AuditEmit: func(action string, _ map[string]any) {
			if action == "twitter.search_unavailable" || action == "twitter.search_recovered" {
				audits = append(audits, action)
			}
		},
	})
	svc.RecordSearchObservation(twittercontract.ResultUpstreamError, http.StatusNotFound)
	audits = nil
	body, err := json.Marshal(SearchRequest{Query: "player filter:videos"})
	require.NoError(t, err)
	response := httptest.NewRecorder()
	svc.handleSearch(response, httptest.NewRequest(http.MethodPost, "/search", bytes.NewReader(body)))
	var result SearchResponse
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
	require.Equal(t, twittercontract.ResultUpstreamError, result.ResultState)
	require.Len(t, result.Videos, 1, "partial candidates remain usable for processing")
	require.Empty(t, audits, "neither auth verification nor partial rendering proves search recovery")
}
