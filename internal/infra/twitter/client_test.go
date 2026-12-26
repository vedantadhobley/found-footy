// Fast-fail + happy-path tests for the internal Twitter service client.
package twitter_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vedantadhobley/found-footy/internal/config"
	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	"github.com/vedantadhobley/found-footy/internal/infra/twitter"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
	"github.com/vedantadhobley/found-footy/internal/observability/vocabulary"
)

func newFixture() (*twitter.Instruments, *logging.TestEmitter) {
	log := &logging.TestEmitter{}
	return twitter.RegisterMetrics(metrics.New(), log), log
}

// TestDedicatedTargetNeverRetriesShared keeps a transport failure in its own session.
func TestDedicatedTargetNeverRetriesShared(t *testing.T) {
	var shared atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		shared.Add(1)
		http.Error(w, "unexpected fallback", http.StatusBadGateway)
	}))
	defer srv.Close()
	ins, _ := newFixture()
	client, err := twitter.NewClient(config.TwitterConfig{BaseURL: srv.URL, SearchTimeout: time.Second}, ins)
	if err != nil {
		t.Fatal(err)
	}
	event := mockTwitter(t, twitter.SearchResponse{})
	event.Close()
	for _, addr := range []string{"", srv.URL, event.URL} {
		if _, err := client.Search(t.Context(), addr, twitter.SearchRequest{
			Query: "goal", RequireEventTarget: true,
		}); err == nil {
			t.Fatalf("accepted unavailable or shared target %q", addr)
		}
	}
	if shared.Load() != 0 {
		t.Fatal("explicit search reached shared service")
	}
	_, _ = client.Search(t.Context(), event.URL, twitter.SearchRequest{Query: "goal"})
	if shared.Load() != 1 {
		t.Fatal("legacy fallback changed")
	}
}

// mockTwitter stands up a minimal /search server.
func mockTwitter(t *testing.T, searchResp twitter.SearchResponse) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/search", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(searchResp)
	})
	return httptest.NewServer(mux)
}

func TestNewClient_DoesNotRequireLiveService(t *testing.T) {
	ins, _ := newFixture()
	c, err := twitter.NewClient(config.TwitterConfig{
		BaseURL: "http://127.0.0.1:1", SearchTimeout: 50 * time.Millisecond,
	}, ins)
	if err != nil {
		t.Fatalf("NewClient with unavailable service: %v", err)
	}
	if c == nil {
		t.Fatal("expected non-nil client")
	}
}

func TestSearch_HappyPath(t *testing.T) {
	srv := mockTwitter(t, twitter.SearchResponse{
		Status:      "success",
		ResultState: twittercontract.ResultRendered,
		Evidence: twittercontract.SearchEvidence{
			FinalURL: "https://x.com/search", TimelineSeen: true, TimelineStatus: 200,
			Timeline: &twittercontract.TimelineAccounting{ScanID: "fixture-scan", Requests: 2, Responses: 2},
		},
		Count:           2,
		StopReason:      "age",
		Scrolls:         3,
		InitialArticles: 4,
		TweetsParsed:    7,
		VideoTweets:     5,
		Media:           &twittercontract.MediaDiagnostics{Outcomes: map[string]int{"matched": 1, "private-url": 1}},
		Videos: []twitter.VideoRef{
			{TweetURL: "https://x.com/a/status/1790000000000000001", VideoPageURL: "https://video.twimg.com/amplify_video/123/vid/avc1/1280x720/clip.mp4", DurationSeconds: 15.5},
			{TweetURL: "https://x.com/b/status/1790000000000000002", VideoPageURL: "https://x.com/i/status/1790000000000000002", DurationSeconds: 22.0},
		},
	})
	defer srv.Close()

	ins, log := newFixture()
	c, err := twitter.NewClient(config.TwitterConfig{
		BaseURL: srv.URL, SearchTimeout: 5 * time.Second,
	}, ins)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	res, err := c.Search(context.Background(), "", twitter.SearchRequest{Query: "goal salah"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if res.Count != 2 || len(res.Videos) != 2 {
		t.Errorf("Search result count = %d, videos = %d", res.Count, len(res.Videos))
	}
	if res.StopReason != "age" || res.Scrolls != 3 || res.InitialArticles != 4 ||
		res.TweetsParsed != 7 || res.VideoTweets != 5 {
		t.Errorf("Search diagnostics were not preserved: %+v", res)
	}
	if res.ResultState != twittercontract.ResultRendered ||
		res.Evidence.TimelineStatus != 200 {
		t.Errorf("Search classification was not preserved: %+v", res)
	}
	if res.Evidence.Timeline == nil || res.Evidence.Timeline.ScanID != "fixture-scan" || res.Evidence.Timeline.Requests != 2 {
		t.Fatalf("timeline accounting was not preserved: %+v", res.Evidence)
	}
	foundAccounting := false
	foundDirect := false
	foundMedia := false
	for _, entry := range log.Snapshot() {
		for _, field := range entry.Fields {
			if field.Key == "media" {
				m, ok := field.Value.(*twittercontract.MediaDiagnostics)
				foundMedia = ok && len(m.Outcomes) == 1 && m.Outcomes["matched"] == 1
			}
			if field.Key == "direct_mp4s" && field.Value == 1 {
				foundDirect = true
			}
			if field.Key == "timeline" {
				accounting, ok := field.Value.(*twittercontract.TimelineAccounting)
				foundAccounting = ok && accounting.ScanID == "fixture-scan" && accounting.Requests == 2
			}
		}
	}
	if !foundDirect {
		t.Fatal("missing validated direct-file count")
	}
	if !foundMedia {
		t.Fatal("missing or unfiltered attachment diagnostics")
	}
	if !foundAccounting {
		t.Fatal("timeline accounting missing from the existing search log")
	}
	if !log.HasAction(vocabulary.ModuleInfraTwitter, vocabulary.ActionTwitterSearch) {
		t.Errorf("expected ActionTwitterSearch; got %+v", log.Snapshot())
	}
}

// TestSearch_AttributionBoundary keeps unusable evidence out of Temporal
// while tolerating older browsers that omit per-result attribution.
func TestSearch_AttributionBoundary(t *testing.T) {
	shared := &discovery.BrowserMedia{MediaID: "1790000000000000014", SourceStatusID: "1790000000000000013", Decision: "shared"}
	for _, tc := range []struct {
		name   string
		optIn  bool
		media  *discovery.BrowserMedia
		reject bool
	}{
		{"shared", true, shared, false},
		{"legacy response", true, nil, false},
		{"unexpected", false, shared, true},
		{"unproven", true, &discovery.BrowserMedia{Decision: "shared"}, true},
		{"unknown", true, &discovery.BrowserMedia{Decision: "private-payload"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := mockTwitter(t, twitter.SearchResponse{
				ResultState: twittercontract.ResultRendered,
				Count:       1,
				Videos: []twitter.VideoRef{{
					TweetURL:     "https://x.com/example/status/1790000000000000001",
					VideoPageURL: "https://video.twimg.com/amplify_video/123/vid/avc1/1280x720/clip.mp4",
					Media:        tc.media,
				}},
				Media: &twittercontract.MediaDiagnostics{Outcomes: map[string]int{"shared": 1, "private-payload": 1}},
			})
			defer srv.Close()
			ins, _ := newFixture()
			client, err := twitter.NewClient(config.TwitterConfig{BaseURL: srv.URL, SearchTimeout: 5 * time.Second}, ins)
			if err != nil {
				t.Fatal(err)
			}
			result, err := client.Search(t.Context(), "", twitter.SearchRequest{Query: "fixture", AllowSharedMedia: tc.optIn})
			if tc.reject {
				if err == nil || result != nil || strings.Contains(err.Error(), "private-payload") {
					t.Fatal("invalid media attribution must fail without returning private values")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Media.Outcomes) != 1 || result.Media.Outcomes["shared"] != 1 {
				t.Fatal("wrong attribution diagnostics")
			}
			if (result.Videos[0].Media != nil) != (tc.media != nil) {
				t.Fatal("unexpected change in media evidence")
			}
		})
	}
}

func TestSearch_RecoversAfterServiceBecomesReady(t *testing.T) {
	var ready atomic.Bool
	var calls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/search", func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		if !ready.Load() {
			http.Error(w, `{"status":"starting"}`, http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(twitter.SearchResponse{Status: "success"})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ins, _ := newFixture()
	c, err := twitter.NewClient(config.TwitterConfig{
		BaseURL: srv.URL, SearchTimeout: time.Second,
	}, ins)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("construction made %d remote calls, want 0", got)
	}

	if _, err := c.Search(context.Background(), "", twitter.SearchRequest{Query: "goal"}); err == nil {
		t.Fatal("Search while service is starting = nil error")
	}
	ready.Store(true)
	if _, err := c.Search(context.Background(), "", twitter.SearchRequest{Query: "goal"}); err != nil {
		t.Fatalf("Search after service recovery: %v", err)
	}
}

func TestSearch_PreservesClassifiedNon2xxEvidence(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/search", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(twittercontract.SearchErrorBody{
			Status:      "error",
			ErrorClass:  "auth_expired",
			Message:     strings.Repeat("session unauthenticated ", 256),
			ResultState: twittercontract.ResultLogin,
			Evidence: twittercontract.SearchEvidence{
				FinalURL: "https://x.com/i/flow/login", AppShell: false,
			},
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ins, _ := newFixture()
	c, err := twitter.NewClient(config.TwitterConfig{
		BaseURL: srv.URL, SearchTimeout: time.Second,
	}, ins)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	_, err = c.Search(context.Background(), "", twitter.SearchRequest{Query: "goal"})
	var searchErr *twitter.SearchError
	if !errors.As(err, &searchErr) {
		t.Fatalf("Search error = %T %v, want *SearchError", err, err)
	}
	if searchErr.ResultState != twittercontract.ResultLogin ||
		searchErr.Evidence.FinalURL != "https://x.com/i/flow/login" {
		t.Fatalf("classified error = %+v", searchErr)
	}
}

func TestSearch_LogsClassifiedHTTP200OutageAsFailure(t *testing.T) {
	srv := mockTwitter(t, twitter.SearchResponse{
		Status:      "unavailable",
		ResultState: twittercontract.ResultUnknownTimeout,
		Evidence: twittercontract.SearchEvidence{
			AppShell: true,
		},
		StopReason: "feed_timeout",
	})
	defer srv.Close()

	ins, log := newFixture()
	c, err := twitter.NewClient(config.TwitterConfig{
		BaseURL: srv.URL, SearchTimeout: time.Second,
	}, ins)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if _, err := c.Search(context.Background(), "", twitter.SearchRequest{Query: "goal"}); err != nil {
		t.Fatalf("Search: %v", err)
	}
	if !log.HasAction(vocabulary.ModuleInfraTwitter, vocabulary.ActionTwitterSearchFailed) {
		t.Fatalf("expected ActionTwitterSearchFailed; got %+v", log.Snapshot())
	}
}

func TestVerifyPostsToForcedAuthEndpoint(t *testing.T) {
	var calls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/auth/verify", func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ins, log := newFixture()
	c, err := twitter.NewClient(config.TwitterConfig{BaseURL: srv.URL, SearchTimeout: time.Second}, ins)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if err := c.Verify(context.Background()); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("verify calls = %d, want 1", calls.Load())
	}
	if !log.HasAction(vocabulary.ModuleInfraTwitter, vocabulary.ActionTwitterVerify) {
		t.Fatalf("expected ActionTwitterVerify; got %+v", log.Snapshot())
	}
}

// TestVerifyAccountStop distinguishes local denial from transient upstream failure.
func TestVerifyAccountStop(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusLocked) }))
	defer srv.Close()
	ins, _ := newFixture()
	c, err := twitter.NewClient(config.TwitterConfig{BaseURL: srv.URL, SearchTimeout: time.Second}, ins)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Verify(context.Background()); !errors.Is(err, twitter.ErrAccountStopped) {
		t.Fatalf("Verify = %v", err)
	}
}

func TestVerifyReturnsNon2xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "expired", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	ins, _ := newFixture()
	c, err := twitter.NewClient(config.TwitterConfig{BaseURL: srv.URL, SearchTimeout: time.Second}, ins)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if err := c.Verify(context.Background()); err == nil {
		t.Fatal("Verify = nil, want non-2xx error")
	}
}

func TestNewClient_FastFailGuards(t *testing.T) {
	ins, _ := newFixture()
	if _, err := twitter.NewClient(
		config.TwitterConfig{BaseURL: "http://x"}, nil); err == nil {
		t.Fatal("nil ins should error")
	}
	if _, err := twitter.NewClient(
		config.TwitterConfig{BaseURL: ""}, ins); err == nil {
		t.Fatal("empty base URL should error")
	}
}
