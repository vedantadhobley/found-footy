// Offline transport tests protect explicit-Latest pagination, bounded failures and credential isolation.
package twitterapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/config"
	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
	"github.com/vedantadhobley/found-footy/internal/observability/vocabulary"
)

const fixtureKey = "private-fixture-credential-not-a-live-key"

// roundTripFunc injects an offline transport while preserving the fixed URL
// and net/http redirect policy used by the production client.
type roundTripFunc func(*http.Request) (*http.Response, error)

// RoundTrip delegates a single synthetic HTTP exchange to the test.
func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// newFixtureClient never opens a network connection or reads environment keys.
func newFixtureClient(t *testing.T, transport roundTripFunc) (*Client, *logging.TestEmitter) {
	t.Helper()
	log := &logging.TestEmitter{}
	client, err := NewClient(config.TwitterAPIConfig{APIKey: fixtureKey, RequestTimeout: time.Second},
		RegisterMetrics(metrics.New(), log))
	require.NoError(t, err)
	client.http.Transport = transport
	return client, log
}

// fixtureResponse supplies a complete HTTP response without a server socket.
func fixtureResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

// fixturePage includes a native video, a nonvideo tweet and a nested video
// that must never be treated as native media owned by its quoting tweet.
func fixturePage() string {
	return `{"tweets":[
		{"id":"1790000000000000001","text":"goal","createdAt":"Sun Nov 22 20:00:00 +0000 2026",
		 "extendedEntities":{"media":[{"type":"video","video_info":{"duration_millis":12500,
		 "variants":[{"content_type":"application/x-mpegURL","url":"https://unused.invalid/stream"},
		 {"content_type":"video/mp4","url":"https://unused.invalid/PRIVATE_LOCATOR?token=PRIVATE_SIGNATURE"}]}}]}},
		{"id":"1790000000000000002","text":"ordinary tweet","createdAt":"2026-11-22T19:59:59.123Z"},
		{"id":"1790000000000000003","text":"quote","createdAt":"2026-11-22T19:59:58Z",
		 "quoted_tweet":{"extendedEntities":{"media":[{"type":"video","video_info":{"variants":[{"content_type":"video/mp4"}]}}]}}}
	],"has_next_page":true,"next_cursor":"PRIVATE_NEXT_CURSOR"}`
}

// TestSearchPageExplicitLatestKeepsNativeEvidence validates the complete
// request boundary and ensures signed locator fields cannot leave the decoder.
func TestSearchPageExplicitLatestKeepsNativeEvidence(t *testing.T) {
	const query = "PRIVATE_QUERY & player filter:videos"
	for _, cursor := range []string{"", "PRIVATE_CURRENT_CURSOR/+="} {
		t.Run(fmt.Sprintf("cursor_empty_%t", cursor == ""), func(t *testing.T) {
			calls := 0
			client, log := newFixtureClient(t, func(req *http.Request) (*http.Response, error) {
				calls++
				require.Equal(t, http.MethodGet, req.Method)
				require.Equal(t, "https", req.URL.Scheme)
				require.Equal(t, "api.twitterapi.io", req.URL.Host)
				require.Equal(t, searchPath, req.URL.Path)
				require.Equal(t, query, req.URL.Query().Get("query"))
				require.Equal(t, "Latest", req.URL.Query().Get("queryType"))
				require.True(t, req.URL.Query().Has("cursor"))
				require.Equal(t, cursor, req.URL.Query().Get("cursor"))
				require.Equal(t, fixtureKey, req.Header.Get("X-API-Key"))
				require.Equal(t, "application/json", req.Header.Get("Accept"))
				return fixtureResponse(http.StatusOK, fixturePage()), nil
			})
			page, err := client.SearchPage(context.Background(), query, cursor)
			require.NoError(t, err)
			require.Equal(t, 1, calls)
			require.True(t, page.HasNextPage)
			require.Equal(t, "PRIVATE_NEXT_CURSOR", page.NextCursor)
			require.Len(t, page.Tweets, 3)
			require.True(t, page.Tweets[0].HasVideo)
			require.Equal(t, 12.5, page.Tweets[0].DurationSeconds)
			require.Equal(t, time.Date(2026, 11, 22, 20, 0, 0, 0, time.UTC), page.Tweets[0].CreatedAt)
			require.False(t, page.Tweets[1].HasVideo)
			require.False(t, page.Tweets[2].HasVideo)
			encoded, err := json.Marshal(page)
			require.NoError(t, err)
			require.NotContains(t, string(encoded), "PRIVATE_LOCATOR")
			require.NotContains(t, string(encoded), "PRIVATE_SIGNATURE")
			require.True(t, log.HasAction(vocabulary.ModuleInfraTwitter, vocabulary.ActionTwitterSearch))
			for _, private := range []string{query, cursor, fixtureKey, page.NextCursor, client.AccountID(), "PRIVATE_SIGNATURE"} {
				if private != "" {
					require.NotContains(t, fmt.Sprint(log.Snapshot()), private)
				}
			}
		})
	}
}

// TestVendorSelectionBindsBothWireDirections proves no request borrows the other vendor's credential.
func TestVendorSelectionBindsBothWireDirections(t *testing.T) {
	ins := RegisterMetrics(metrics.New(), &logging.TestEmitter{})
	cfg := config.TwitterAPIConfig{Provider: discovery.TwitterProviderSocialData, APIKey: "legacy-only", RequestTimeout: time.Second}
	_, err := NewClient(cfg, ins)
	require.Error(t, err)
	cfg.SocialDataKey = fixtureKey
	client, err := NewClient(cfg, ins)
	require.NoError(t, err)
	calls := 0
	client.http.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, "api.socialdata.tools", req.URL.Host)
		require.Equal(t, "Bearer "+fixtureKey, req.Header.Get("Authorization"))
		require.Empty(t, req.Header.Get("X-API-Key"))
		if calls == 1 {
			return fixtureResponse(200, socialDataPage(validSocialDataTweet, `"cursor"`)), nil
		}
		return fixtureResponse(410, "private"), nil
	})
	page, err := client.SearchPage(context.Background(), "query", "")
	require.NoError(t, err)
	require.Len(t, page.Tweets, 1)
	_, err = client.SearchPage(context.Background(), "query", page.NextCursor)
	var failure *APIError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, ClassGone, failure.Class)
	require.False(t, failure.Retryable)
	require.Equal(t, 2, calls)
}

// TestSearchPage503RecoveryIsTwoExplicitCalls excludes hidden retries and
// verifies that an unavailable page does not poison a later healthy request.
func TestSearchPage503RecoveryIsTwoExplicitCalls(t *testing.T) {
	calls := 0
	client, _ := newFixtureClient(t, func(_ *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return fixtureResponse(503, `{"detail":"PRIVATE_PROVIDER_BODY"}`), nil
		}
		return fixtureResponse(200, fixturePage()), nil
	})
	page, err := client.SearchPage(context.Background(), "query", "")
	require.Empty(t, page.Tweets)
	var failure *APIError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, ClassUpstream, failure.Class)
	require.True(t, failure.Retryable)
	require.Equal(t, 1, calls)
	page, err = client.SearchPage(context.Background(), "query", "")
	require.NoError(t, err)
	require.Len(t, page.Tweets, 3)
	require.Equal(t, 2, calls)
}

// TestSearchPageStatusFailures preserves policy and Retry-After without
// decoding, returning or logging any provider error message.
func TestSearchPageStatusFailures(t *testing.T) {
	now := time.Date(2026, 11, 22, 20, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name       string
		status     int
		class      ErrorClass
		retryable  bool
		retryAfter string
		wantWait   time.Duration
	}{
		{"rate_delta", 429, ClassRateLimited, true, "17", 17 * time.Second},
		{"rate_date", 429, ClassRateLimited, true, now.Add(25 * time.Second).Format(http.TimeFormat), 25 * time.Second},
		{"rate_long", 429, ClassRateLimited, true, "259200", 72 * time.Hour},
		{"rate_long_date", 429, ClassRateLimited, true, now.Add(72 * time.Hour).Format(http.TimeFormat), 72 * time.Hour},
		{"rate_overflow", 429, ClassRateLimited, true, "9223372036854775807", 0},
		{"rate_overflow_date", 429, ClassRateLimited, true, "Fri, 31 Dec 9999 23:59:59 GMT", 0},
		{"rate_negative", 429, ClassRateLimited, true, "-1", 0},
		{"rate_past", 429, ClassRateLimited, true, now.Add(-time.Minute).Format(http.TimeFormat), 0},
		{"rate_invalid", 429, ClassRateLimited, true, "invalid", 0},
		{"unauthorized", 401, ClassUnauthorized, false, "", 0},
		{"credits", 402, ClassCreditsExhausted, false, "", 0},
		{"forbidden", 403, ClassUnauthorized, false, "", 0},
		{"bad_query", 400, ClassInvalidRequest, false, "", 0},
		{"timeout", 408, ClassTimeout, true, "", 0},
		{"upstream", 503, ClassUpstream, true, "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, log := newFixtureClient(t, func(_ *http.Request) (*http.Response, error) {
				resp := fixtureResponse(tc.status, "PRIVATE_PROVIDER_BODY")
				resp.Header.Set("Retry-After", tc.retryAfter)
				return resp, nil
			})
			client.now = func() time.Time { return now }
			_, err := client.SearchPage(context.Background(), "PRIVATE_QUERY", "PRIVATE_CURSOR")
			var failure *APIError
			require.ErrorAs(t, err, &failure)
			require.Equal(t, tc.class, failure.Class)
			require.Equal(t, tc.status, failure.StatusCode)
			require.Equal(t, tc.retryable, failure.Retryable)
			require.Equal(t, tc.wantWait, failure.RetryAfter)
			for _, private := range []string{"PRIVATE_PROVIDER_BODY", "PRIVATE_QUERY", "PRIVATE_CURSOR", fixtureKey, client.AccountID()} {
				require.NotContains(t, err.Error(), private)
				require.NotContains(t, fmt.Sprint(log.Snapshot()), private)
			}
		})
	}
}

// TestSearchPageTransportFailureNeverLeaksURL keeps request identity out of
// both returned errors and audit fields even when net/http wraps it in url.Error.
func TestSearchPageTransportFailureNeverLeaksURL(t *testing.T) {
	client, log := newFixtureClient(t, func(req *http.Request) (*http.Response, error) {
		return nil, &url.Error{Op: "Get", URL: req.URL.String(), Err: errors.New("PRIVATE_TRANSPORT_BODY")}
	})
	_, err := client.SearchPage(context.Background(), "PRIVATE_QUERY", "PRIVATE_CURSOR")
	var failure *APIError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, ClassTransport, failure.Class)
	require.True(t, failure.Retryable)
	require.Nil(t, errors.Unwrap(err))
	for _, private := range []string{"PRIVATE_QUERY", "PRIVATE_CURSOR", "PRIVATE_TRANSPORT_BODY", fixtureKey} {
		require.NotContains(t, err.Error(), private)
		require.NotContains(t, fmt.Sprint(log.Snapshot()), private)
	}
}

// TestSearchPageCancellationAndTimeout distinguish cancellation controlled by
// the caller from the adapter's bounded request timeout.
func TestSearchPageCancellationAndTimeout(t *testing.T) {
	t.Run("already_canceled", func(t *testing.T) {
		client, _ := newFixtureClient(t, func(_ *http.Request) (*http.Response, error) {
			t.Fatal("canceled caller must not issue a request")
			return nil, context.Canceled
		})
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := client.SearchPage(ctx, "query", "")
		require.ErrorIs(t, err, context.Canceled)
	})
	t.Run("canceled_during_request", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		client, _ := newFixtureClient(t, func(req *http.Request) (*http.Response, error) {
			cancel()
			return nil, req.Context().Err()
		})
		_, err := client.SearchPage(ctx, "query", "")
		require.ErrorIs(t, err, context.Canceled)
	})
	t.Run("request_timeout", func(t *testing.T) {
		client, _ := newFixtureClient(t, func(req *http.Request) (*http.Response, error) {
			<-req.Context().Done()
			return nil, req.Context().Err()
		})
		client.timeout = time.Millisecond
		_, err := client.SearchPage(context.Background(), "query", "")
		var failure *APIError
		require.ErrorAs(t, err, &failure)
		require.Equal(t, ClassTimeout, failure.Class)
		require.True(t, failure.Retryable)
	})
}

// TestSearchPageRejectsRedirect ensures no second request can deliver the
// credential to an attacker-controlled destination or an alternate API route.
func TestSearchPageRejectsRedirect(t *testing.T) {
	calls := 0
	client, log := newFixtureClient(t, func(_ *http.Request) (*http.Response, error) {
		calls++
		resp := fixtureResponse(302, "PRIVATE_REDIRECT_BODY")
		resp.Header.Set("Location", "https://private.invalid/PRIVATE_REDIRECT?credential=PRIVATE_VALUE")
		return resp, nil
	})
	_, err := client.SearchPage(context.Background(), "query", "")
	var failure *APIError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, ClassRedirect, failure.Class)
	require.False(t, failure.Retryable)
	require.Equal(t, 1, calls)
	require.NotContains(t, err.Error(), "PRIVATE_")
	require.NotContains(t, fmt.Sprint(log.Snapshot()), "PRIVATE_")
}

// TestSearchPageBodyLimit rejects both advertised and streamed oversize bodies.
func TestSearchPageBodyLimit(t *testing.T) {
	for _, declared := range []bool{true, false} {
		t.Run(fmt.Sprint(declared), func(t *testing.T) {
			client, _ := newFixtureClient(t, func(_ *http.Request) (*http.Response, error) {
				resp := fixtureResponse(200, strings.Repeat(" ", maxPageBodyBytes+1))
				if declared {
					resp.ContentLength = maxPageBodyBytes + 1
				}
				return resp, nil
			})
			_, err := client.SearchPage(context.Background(), "query", "")
			var failure *APIError
			require.ErrorAs(t, err, &failure)
			require.Equal(t, ClassBodyLimit, failure.Class)
		})
	}
}

// TestNewClientValidationAndAccountScope proves construction is local and
// account scope is stable without returning the configured credential.
func TestNewClientValidationAndAccountScope(t *testing.T) {
	client, _ := newFixtureClient(t, func(_ *http.Request) (*http.Response, error) {
		t.Fatal("construction and account identity must not make HTTP requests")
		return nil, context.Canceled
	})
	want := sha256.Sum256([]byte(fixtureKey))
	require.Equal(t, hex.EncodeToString(want[:]), client.AccountID())
	for _, cfg := range []config.TwitterAPIConfig{
		{APIKey: "", RequestTimeout: time.Second},
		{APIKey: fixtureKey, RequestTimeout: 0},
		{APIKey: "\nPRIVATE_KEY", RequestTimeout: time.Second},
	} {
		_, err := NewClient(cfg, client.ins)
		require.Error(t, err)
		require.NotContains(t, err.Error(), "PRIVATE_KEY")
	}
	_, err := NewClient(config.TwitterAPIConfig{APIKey: fixtureKey, RequestTimeout: time.Second}, nil)
	require.Error(t, err)
}
