// Synthetic account tests use separate session directories and one local permit.
package twitter

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mxschmitt/playwright-go"
	"github.com/stretchr/testify/require"
)

// syntheticPermit creates only test-owned, credential-free account state.
func syntheticPermit(t *testing.T) string {
	t.Helper()
	path := t.TempDir() + "/browser.permit"
	require.NoError(t, os.WriteFile(path, []byte("enabled\n"), 0600))
	return path
}

// redirectFrame models a committed navigation without opening a real browser.
type redirectFrame struct {
	playwright.Frame
	parent playwright.Frame
	url    string
}

// ParentFrame distinguishes a main-page redirect from an embedded login.
func (f *redirectFrame) ParentFrame() playwright.Frame { return f.parent }

// URL returns only the synthetic route that triggered the navigation.
func (f *redirectFrame) URL() string { return f.url }

// TestLateLoginStopsAccount protects the shared session even after initial
// authentication succeeded and a useful candidate has already been observed.
func TestLateLoginStopsAccount(t *testing.T) {
	for _, tc := range []struct {
		name  string
		frame *redirectFrame
		stop  bool
	}{
		{"main", &redirectFrame{url: "https://x.com/i/flow/login"}, true},
		{"embedded", &redirectFrame{url: "https://x.com/login", parent: &redirectFrame{}}, false},
		{"query", &redirectFrame{url: "https://x.com/search?q=/login"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := &interruptedPage{redirect: tc.frame, windowHTTPPage: windowHTTPPage{
				windowPage: windowPage{Batches: []windowBatch{
					{At: windowAnchor(), Tweets: []extractedTweet{windowTweet(1, 0)}},
					{At: windowAnchor()},
				}},
			}}
			b := &interruptedBrowser{page: page}
			s := guardedService(t, syntheticPermit(t), b, false)
			w := guardedPOST(s, "/search")
			require.Equal(t, http.StatusOK, w.Code)
			var result SearchResponse
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
			require.Len(t, result.Videos, 1)
			require.Equal(t, tc.stop, result.Evidence.AccountStopped)
			require.Equal(t, !tc.stop, result.ResultState.Usable())
			if tc.stop {
				require.Equal(t, 1, page.Scrolls)
				require.Equal(t, 1, page.Extractions)
				require.Zero(t, b.getCalls)
				require.Equal(t, http.StatusLocked, guardedPOST(s, "/auth/verify").Code)
				require.Zero(t, b.verifyCalls)
			}
		})
	}
}

// TestGuardedReloadFailureDropsHealth rejects invalid snapshots before
// replacing the browser's session or sending it upstream.
func TestGuardedReloadFailureDropsHealth(t *testing.T) {
	for _, route := range []string{"/auth/verify", "/search"} {
		t.Run(route, func(t *testing.T) {
			b := &fakeBrowser{}
			s := guardedService(t, syntheticPermit(t), b, false)
			require.NoError(t, s.VerifyAuthenticated(t.Context()))
			snapshot := CookieBackup{Cookies: validCookies()}
			snapshot.Cookies[0].Domain = ".notx.com"
			body, err := json.Marshal(snapshot)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(s.cookieFile, body, 0600))
			require.GreaterOrEqual(t, guardedPOST(s, route).Code, 500)
			require.Equal(t, int64(1), b.replaceCalls)
			require.Equal(t, int64(1), b.verifyCalls)
			require.False(t, s.accountStopped(), "a local error is not a provider refusal")
			w := httptest.NewRecorder()
			s.handleHealth(w, httptest.NewRequest(http.MethodGet, "/health", nil))
			require.Equal(t, http.StatusServiceUnavailable, w.Code)
			require.NoError(t, WriteBackup(s.cookieFile, validCookies(), time.Now()))
			require.NoError(t, s.VerifyAuthenticated(t.Context()))
			state, _ := s.State()
			require.Equal(t, StateHealthy, state)
		})
	}
}

// guardedService isolates each synthetic browser's session, just like dev and prod.
func guardedService(t *testing.T, permit string, b sessionBrowser, readOnly bool) *Service {
	t.Helper()
	file := t.TempDir() + "/cookies.json"
	require.NoError(t, WriteBackup(file, validCookies(), time.Now()))
	return NewService(b, ServiceOptions{AccountPermit: permit, CookieFile: file, SessionReadOnly: readOnly,
		MaxScrolls: 5, ScrollWait: time.Nanosecond})
}

// guardedPOST exercises actual HTTP handlers without a live browser.
func guardedPOST(s *Service, path string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	s.RegisterHandlers(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"query":"fixture"}`)))
	return w
}

// TestSharedAccountStop persists across processes without losing extracted candidates.
func TestSharedAccountStop(t *testing.T) {
	for _, tc := range []struct {
		name     string
		statuses []int
		stop     bool
	}{
		{"unauthorized", []int{401}, true},
		{"forbidden", []int{403}, true},
		{"late refusal", []int{503, 429, 200}, true},
		{"ordinary outage", []int{503}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			permit := syntheticPermit(t)
			sibling := &fakeBrowser{}
			static := guardedService(t, permit, sibling, false)
			require.NoError(t, static.EnsureAuthenticated(context.Background()))
			page := &interruptedPage{statuses: tc.statuses, windowHTTPPage: windowHTTPPage{
				windowPage: windowPage{Batches: windowFeed(time.Minute, windowTweet(1, 0)).Batches},
			}}
			b := &interruptedBrowser{page: page}
			event := guardedService(t, permit, b, true)
			w := guardedPOST(event, "/search")
			require.Equal(t, http.StatusOK, w.Code)
			var result SearchResponse
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
			require.Len(t, result.Videos, 1)
			require.Equal(t, tc.statuses[0], result.Evidence.TimelineStatus)
			require.Equal(t, tc.stop, result.Evidence.AccountStopped)
			require.Zero(t, b.getCalls)
			require.Equal(t, tc.stop, static.accountStopped())
			if !tc.stop {
				return
			}
			require.ErrorIs(t, static.EnsureAuthenticated(context.Background()), errAccountStopped)
			require.Equal(t, http.StatusLocked, guardedPOST(static, "/auth/verify").Code)
			require.Equal(t, int64(1), sibling.verifyCalls)
			restarted := guardedService(t, permit, &fakeBrowser{}, true)
			denied := guardedPOST(restarted, "/search")
			require.Equal(t, http.StatusLocked, denied.Code)
			var refusal SearchErrorBody
			require.NoError(t, json.Unmarshal(denied.Body.Bytes(), &refusal))
			require.True(t, refusal.Evidence.AccountStopped)
			require.Zero(t, refusal.Evidence.TimelineStatus)
		})
	}
}

// TestLastRequestStopsPeers keeps extracted candidates but never spends a
// second request, even if another in-flight response reports older capacity.
func TestLastRequestStopsPeers(t *testing.T) {
	permit := syntheticPermit(t)
	peer := guardedService(t, permit, &fakeBrowser{}, false)
	page := &interruptedPage{exhaustOnScroll: true, statuses: []int{http.StatusOK}, windowHTTPPage: windowHTTPPage{
		windowPage: windowPage{Batches: []windowBatch{
			{At: windowAnchor(), Tweets: []extractedTweet{windowTweet(1, 0)}},
			{At: windowAnchor()},
		}},
	}}
	event := guardedService(t, permit, &interruptedBrowser{page: page}, true)
	w := guardedPOST(event, "/search")
	require.Equal(t, http.StatusOK, w.Code)
	var result SearchResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
	require.True(t, result.Evidence.AccountStopped)
	require.Equal(t, http.StatusOK, result.Evidence.TimelineStatus)
	require.Equal(t, "0", result.Evidence.RateLimitRemain)
	require.False(t, result.ResultState.Usable())
	require.Len(t, result.Videos, 1)
	require.Equal(t, 1, page.Scrolls)
	require.Equal(t, 1, page.Extractions)
	require.Equal(t, http.StatusLocked, guardedPOST(peer, "/auth/verify").Code)
	require.Equal(t, http.StatusLocked, guardedPOST(peer, "/search").Code)
}

// TestQuotaStopRequiresEvidence checks each response before error aggregation.
func TestQuotaStopRequiresEvidence(t *testing.T) {
	s := guardedService(t, syntheticPermit(t), &fakeBrowser{}, true)
	p := &interruptedPage{}
	c := &searchEvidenceCollector{stop: s.stopAccount, stopped: s.accountStopped}
	c.observe(p)
	for _, raw := range []string{"", "1", "unknown", "-1", "0.0", "999999999999999999999"} {
		p.respondWithRemaining(http.StatusOK, raw)
		require.False(t, s.accountStopped(), raw)
	}
	p.respondWithRemaining(http.StatusServiceUnavailable, "0")
	require.False(t, s.accountStopped())
	p.respondWithRemaining(http.StatusOK, " 0 ")
	require.True(t, s.accountStopped())
	require.Equal(t, http.StatusServiceUnavailable, c.networkSnapshot().TimelineStatus)
}

// TestGuardAdmissionFailsClosed distinguishes local session errors from an actual login refusal.
func TestGuardAdmissionFailsClosed(t *testing.T) {
	path := t.TempDir() + "/permit"
	b := &fakeBrowser{verifyErr: ErrUnauthenticated}
	s := guardedService(t, path, b, false)
	require.ErrorIs(t, s.VerifyAuthenticated(context.Background()), errAccountStopped)
	require.NoError(t, os.WriteFile(path, []byte("invalid\n"), 0600))
	require.Equal(t, http.StatusLocked, guardedPOST(s, "/search").Code)
	require.Zero(t, b.replaceCalls)
	require.Zero(t, b.verifyCalls)
	require.NoError(t, os.WriteFile(path, []byte("enabled\n"), 0600))
	require.NoError(t, os.WriteFile(s.cookieFile, []byte("bad snapshot"), 0600))
	require.Error(t, s.VerifyAuthenticated(context.Background()))
	require.Zero(t, b.verifyCalls)
	require.False(t, s.accountStopped())
	require.NoError(t, WriteBackup(s.cookieFile, validCookies(), time.Now()))
	require.Equal(t, http.StatusLocked, guardedPOST(s, "/auth/verify").Code)
	require.Equal(t, int64(1), b.verifyCalls)
	require.True(t, s.accountStopped())
}

// TestRefusalDuringStorageFailure cannot claim the stop reached another process.
func TestRefusalDuringStorageFailure(t *testing.T) {
	permit := syntheticPermit(t)
	s := guardedService(t, permit, &fakeBrowser{}, true)
	var observed bool
	s.auditEmit = func(action string, fields map[string]any) {
		require.Equal(t, "twitter.account_stopped", action)
		require.Equal(t, false, fields["persisted"])
		observed = true
	}
	require.NoError(t, os.Rename(permit, permit+".offline"))
	s.stopAccount("timeline_refusal")
	require.True(t, observed)
	require.NoError(t, os.Rename(permit+".offline", permit))
	require.True(t, s.accountStopped(), "a local failure must stay blocked after storage recovery")
}

// TestOperatorRefreshWins keeps a delayed static refresh from rolling back a login.
func TestOperatorRefreshWins(t *testing.T) {
	b := &fakeBrowser{}
	s := guardedService(t, syntheticPermit(t), b, false)
	require.NoError(t, s.VerifyAuthenticated(context.Background()))
	next := validCookies()
	next[0].Value = "operator"
	require.NoError(t, WriteBackup(s.cookieFile, next, time.Now()))
	old := time.Unix(1, 0)
	require.NoError(t, os.Chtimes(s.cookieFile, old, old))
	b.getCookiesResult = validCookies()
	b.getCookiesResult[0].Value = "delayed"
	require.ErrorIs(t, s.BackupCookies(context.Background()), ErrBackupChanged)
	b.getCookiesResult = nil
	require.NoError(t, s.VerifyAuthenticated(context.Background()))
	require.Equal(t, Fingerprint(next), Fingerprint(b.lastReplacedSet))
}
