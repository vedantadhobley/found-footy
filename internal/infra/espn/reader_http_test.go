// Reader boundary tests keep routing, redirects and retry hints independent of public network availability.
package espn

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
)

// TestReaderTopicRouting accepts reviewed cup/international slugs without accepting URL syntax.
func TestReaderTopicRouting(t *testing.T) {
	for _, league := range []string{"eng.1", "uefa.champions", "fifa.worldq.conmebol", "esp.copa_del_rey"} {
		if name, err := readerTopicName(ReaderTopic{League: league, MatchID: "401915306"}); err != nil || name != "gp-soccer-"+league+"-401915306" {
			t.Fatalf("valid topic %q: %q %v", league, name, err)
		}
	}
	for _, topic := range []ReaderTopic{
		{League: "eng.1", MatchID: "0"}, {League: "eng.1", MatchID: "01"},
		{League: "eng.1", MatchID: "1/2"}, {League: "eng.1", MatchID: "1000000000000"},
		{League: "eng/1", MatchID: "1"}, {League: "eng.1?x=y", MatchID: "1"},
		{League: "ENG.1", MatchID: "1"}, {League: "eng", MatchID: "1"},
	} {
		if _, err := readerTopicName(topic); err == nil {
			t.Fatalf("unsafe topic accepted: %+v", topic)
		}
	}
}

// TestReaderDiscoveryRouting fixes host/port/path and treats the token only as one escaped query value.
func TestReaderDiscoveryRouting(t *testing.T) {
	fields := map[string]any{"ip": "node.fastcast.semfs.engsvc.go.com", "securePort": 9573, "token": "a&other=x +/?"}
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := readerDiscoveryEndpoint(raw)
	u, parseErr := url.Parse(endpoint)
	if err != nil || parseErr != nil || u.Scheme != "wss" || u.Host != "node.fastcast.semfs.engsvc.go.com:9573" || u.Path != "/FastcastService/pubsub/profiles/12000" || len(u.Query()) != 1 || u.Query().Get("TrafficManager-Token") != fields["token"] {
		t.Fatalf("incorrect discovery routing: %v %v", err, parseErr)
	}
	for _, invalid := range []string{
		`{"ip":"localhost","securePort":9573,"token":"test"}`,
		`{"ip":"node.fastcast.semfs.engsvc.go.com.attacker.invalid","securePort":9573,"token":"test"}`,
		`{"ip":"node.fastcast.semfs.engsvc.go.com/path","securePort":9573,"token":"test"}`,
		`{"ip":"node.fastcast.semfs.engsvc.go.com","securePort":443,"token":"test"}`,
		`{"ip":"node.fastcast.semfs.engsvc.go.com","securePort":9573,"token":null}`,
		`{"ip":"node.fastcast.semfs.engsvc.go.com","securePort":9573,"token":"test\n"}`,
		`{"ip":"node.fastcast.semfs.engsvc.go.com","securePort":9573,"token":"first","token":"second"}`,
	} {
		if _, err := readerDiscoveryEndpoint([]byte(invalid)); err == nil {
			t.Fatal("unsafe discovery accepted")
		}
	}
}

// TestReaderHTTPRejectsRedirectAndInvalidBodies proves response data cannot choose a second fetch destination.
func TestReaderHTTPRejectsRedirectAndInvalidBodies(t *testing.T) {
	r, err := NewReader(RegisterMetrics(metrics.New(), nil))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var redirected atomic.Int32
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/redirect":
			http.Redirect(w, request, "/forbidden", http.StatusFound)
		case "/forbidden":
			redirected.Add(1)
		case "/duplicate":
			_, _ = w.Write([]byte(`{"n":1,"n":2}`))
		case "/oversize":
			_, _ = w.Write([]byte(strings.Repeat(" ", 33)))
		case "/array":
			_, _ = w.Write([]byte(`[]`))
		}
	}))
	defer source.Close()
	for _, path := range []string{"/redirect", "/duplicate", "/oversize", "/array"} {
		if raw, err := r.readHTTP(context.Background(), source.URL+path, "discovery", 32); err == nil || raw != nil {
			t.Fatalf("unsafe HTTP response accepted: %s", path)
		}
	}
	if redirected.Load() != 0 {
		t.Fatal("redirect target was fetched")
	}
}

// TestReaderRetryAfterBounds preserves source delay while rejecting absent, negative and overflowing hints.
func TestReaderRetryAfterBounds(t *testing.T) {
	now := time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC)
	for hint, want := range map[string]time.Duration{
		"120": 2 * time.Minute,
		now.Add(3 * time.Minute).Format(http.TimeFormat): 3 * time.Minute,
		"": 0, "-1": 0, "0": 0, "9223372036854775807": 0,
		now.Add(-time.Second).Format(http.TimeFormat): 0,
	} {
		if got := readerRetryAfter(hint, now); got != want {
			t.Fatalf("Retry-After %q: %v, want %v", hint, got, want)
		}
	}
}

// TestReaderUncaughtUpSessionsDoNotResetBackoff prevents loaded checkpoints from hiding a repeated source fault.
func TestReaderUncaughtUpSessionsDoNotResetBackoff(t *testing.T) {
	m := newReaderMock(t, func(c *websocket.Conn, _ int) { readerMockCheckpoint(c, 10) })
	stop := errors.New("bounded backoff test complete")
	var waits []time.Duration
	m.r.wait = func(_ context.Context, delay time.Duration) error {
		waits = append(waits, delay)
		if len(waits) == 4 {
			return stop
		}
		return nil
	}
	err := m.r.Run(context.Background(), readerMockTopic, func(ReaderUpdate) error { return nil })
	if !errors.Is(err, stop) || m.discoveries.Load() != 4 || m.checkpoints.Load() != 4 {
		t.Fatalf("unexpected backoff termination: %v, discoveries=%d, checkpoints=%d", err, m.discoveries.Load(), m.checkpoints.Load())
	}
	for index, delay := range waits {
		floor := readerMinReconnect * time.Duration(1<<index)
		if delay < floor || delay > floor+floor/5 {
			t.Fatalf("backoff[%d]=%v, expected %v plus bounded jitter", index, delay, floor)
		}
	}
}
