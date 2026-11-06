// Reader integration tests use localhost HTTP/WebSocket peers and hand-authored documents, never public services.
package espn

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
)

var readerMockTopic = ReaderTopic{League: "uefa.champions", MatchID: "401915306"}

// readerMock owns one isolated public-protocol substitute and joins its upgraded handlers on cleanup.
type readerMock struct {
	t             *testing.T
	r             *Reader
	server        *httptest.Server
	document      []byte
	script        func(*websocket.Conn, int)
	stage         string
	status        int
	retryAfter    string
	discoveries   atomic.Int32
	checkpoints   atomic.Int32
	dials         atomic.Int32
	connectionsMu sync.Mutex
	connections   []*websocket.Conn
	handlers      sync.WaitGroup
}

// newReaderMock rewrites injected destinations to localhost while source checkpoint directives stay canonical.
func newReaderMock(t *testing.T, script func(*websocket.Conn, int)) *readerMock {
	t.Helper()
	r, err := NewReader(RegisterMetrics(metrics.New(), &logging.TestEmitter{}))
	if err != nil {
		t.Fatal(err)
	}
	m := &readerMock{t: t, r: r, document: nativeBytes(t, nativeDocument(string(readerMockTopic.MatchID), "home", "away")), script: script}
	m.server = httptest.NewServer(http.HandlerFunc(m.serveHTTP))
	r.discover = m.server.URL + "/discovery"
	r.checkpoint = func(_ string, mid int64) string { return m.server.URL + "/checkpoint/" + strconv.FormatInt(mid, 10) }
	r.dial = func(ctx context.Context, _ string) (*websocket.Conn, *http.Response, error) {
		m.dials.Add(1)
		return websocket.DefaultDialer.DialContext(ctx, "ws"+strings.TrimPrefix(m.server.URL, "http")+"/socket", nil)
	}
	r.wait = func(context.Context, time.Duration) error { return errors.New("unexpected mock reconnect") }
	t.Cleanup(func() {
		m.connectionsMu.Lock()
		for _, c := range m.connections {
			_ = c.Close()
		}
		m.connectionsMu.Unlock()
		m.server.Close()
		m.handlers.Wait()
		r.Close()
	})
	return m
}

// serveHTTP exposes only discovery, bounded checkpoint data and an actual gorilla handshake.
func (m *readerMock) serveHTTP(w http.ResponseWriter, request *http.Request) {
	stage := ""
	switch {
	case request.URL.Path == "/discovery":
		m.discoveries.Add(1)
		stage = "discovery"
	case strings.HasPrefix(request.URL.Path, "/checkpoint/"):
		m.checkpoints.Add(1)
		stage = "checkpoint"
	case request.URL.Path == "/socket":
		stage = "websocket"
	default:
		http.NotFound(w, request)
		return
	}
	if m.stage == stage {
		if m.retryAfter != "" {
			w.Header().Set("Retry-After", m.retryAfter)
		}
		w.WriteHeader(m.status)
		return
	}
	switch stage {
	case "discovery":
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ip": "mock.fastcast.semfs.engsvc.go.com", "token": "localhost-test-token", "securePort": 9573})
	case "checkpoint":
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(m.document)
	case "websocket":
		upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
		c, err := upgrader.Upgrade(w, request, nil)
		if err != nil {
			return
		}
		m.connectionsMu.Lock()
		m.connections = append(m.connections, c)
		number := len(m.connections)
		m.handlers.Add(1)
		m.connectionsMu.Unlock()
		defer m.handlers.Done()
		defer c.Close()
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		if !readerMockSubscribe(m.t, c) {
			return
		}
		m.script(c, number)
	}
}

// readerMockSubscribe verifies the C/S protocol before any sporting frames are published.
func readerMockSubscribe(t *testing.T, c *websocket.Conn) bool {
	t.Helper()
	var message struct {
		Op    string `json:"op"`
		SID   string `json:"sid"`
		Topic string `json:"tc"`
	}
	if err := c.ReadJSON(&message); err != nil {
		t.Errorf("read mock connect: %v", err)
		return false
	}
	if message.Op != "C" {
		t.Errorf("first client command=%q, want C", message.Op)
		return false
	}
	if c.WriteJSON(map[string]any{"op": "C", "rc": 200, "sid": "local-session", "hbi": 30}) != nil {
		return false
	}
	if err := c.ReadJSON(&message); err != nil {
		t.Errorf("read mock subscription: %v", err)
		return false
	}
	if message.Op != "S" || message.SID != "local-session" || message.Topic != "gp-soccer-uefa.champions-401915306" {
		t.Errorf("unexpected subscription op/topic: %q/%q", message.Op, message.Topic)
		return false
	}
	return c.WriteJSON(map[string]any{"op": "S", "rc": 200, "tc": message.Topic}) == nil
}

// readerMockFrame writes native frame field names without retaining real connection credentials.
func readerMockFrame(c *websocket.Conn, op string, mid int64, payload string, last bool) bool {
	return c.WriteJSON(map[string]any{"op": op, "tc": "gp-soccer-uefa.champions-401915306", "mid": mid, "pl": payload, "lt": last}) == nil
}

// readerMockCheckpoint keeps the source URL invariant even though the injected HTTP fetch stays local.
func readerMockCheckpoint(c *websocket.Conn, mid int64) bool {
	return readerMockFrame(c, "H", mid, readerCheckpointURL("gp-soccer-uefa.champions-401915306", mid), false)
}

// readerMockPatch supplies the observed inner envelope with an actual RFC6902 array.
func readerMockPatch(t *testing.T, operations []any) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"pl": operations})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// readerMockPark waits for reader-owned cancellation/closure rather than ending a healthy source session.
func readerMockPark(c *websocket.Conn) {
	for {
		if _, _, err := c.ReadMessage(); err != nil {
			return
		}
	}
}

// readerTestContext gives every offline protocol test a bounded failure path.
func readerTestContext(t *testing.T) (context.Context, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	t.Cleanup(cancel)
	return ctx, cancel
}

// TestReaderCheckpointReplayLiveNoopAndHeartbeatPreserveLineage ignores duplicate/older frames before decoding or fetching.
func TestReaderCheckpointReplayLiveNoopAndHeartbeatPreserveLineage(t *testing.T) {
	replay := readerMockPatch(t, []any{map[string]any{"op": "replace", "path": "/header/competitions/0/competitors/0/score", "value": "1"}})
	live := readerMockPatch(t, []any{map[string]any{"op": "replace", "path": "/header/competitions/0/competitors/0/score", "value": "2"}})
	m := newReaderMock(t, func(c *websocket.Conn, _ int) {
		if !readerMockCheckpoint(c, 10) || !readerMockFrame(c, "R", 11, replay, true) {
			return
		}
		if !readerMockFrame(c, "P", 11, "invalid duplicate payload", false) || !readerMockCheckpoint(c, 9) {
			return
		}
		if !readerMockFrame(c, "P", 12, live, false) || !readerMockFrame(c, "I", 13, "0", false) {
			return
		}
		if c.WriteJSON(map[string]any{"op": "B"}) != nil {
			return
		}
		readerMockPark(c)
	})
	ctx, cancel := readerTestContext(t)
	var updates []ReaderUpdate
	err := m.r.Run(ctx, readerMockTopic, func(update ReaderUpdate) error {
		updates = append(updates, update)
		if update.Delivery == DeliveryHeartbeat {
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run=%v; updates=%+v", err, updates)
	}
	want := []ReaderDelivery{DeliverySession, DeliveryCheckpoint, DeliveryReplay, DeliveryLive, DeliveryNoop, DeliveryHeartbeat, DeliveryFailure}
	if len(updates) != len(want) {
		t.Fatalf("unexpected delivery count: %+v", updates)
	}
	for index, delivery := range want {
		if updates[index].Delivery != delivery || updates[index].Continuity != 1 {
			t.Fatalf("delivery %d=%+v", index, updates[index])
		}
	}
	checkpoint, replayed, current, noop, heartbeat, last := updates[1], updates[2], updates[3], updates[4], updates[5], updates[6]
	if checkpoint.State != ReaderCatchingUp || !checkpoint.Baseline || checkpoint.Snapshot == nil || checkpoint.WireMID != 10 || checkpoint.CheckpointMID != 10 {
		t.Fatalf("checkpoint lineage=%+v", checkpoint)
	}
	if replayed.State != ReaderReady || !replayed.Baseline || replayed.WireMID != 11 || replayed.CheckpointMID != 10 || replayed.Snapshot == nil || *replayed.Snapshot.Observation.Match.Score.Home != 1 {
		t.Fatalf("last replay=%+v", replayed)
	}
	if current.State != ReaderReady || current.Baseline || current.WireMID != 12 || current.CheckpointMID != 10 || current.Snapshot == nil || *current.Snapshot.Observation.Match.Score.Home != 2 {
		t.Fatalf("live lineage=%+v", current)
	}
	if *checkpoint.Snapshot.Observation.Match.Score.Home != 0 || *replayed.Snapshot.Observation.Match.Score.Home != 1 {
		t.Fatal("later patches mutated emitted snapshots")
	}
	if noop.State != ReaderReady || noop.WireMID != 13 || noop.Snapshot != nil || noop.Baseline {
		t.Fatalf("noop supplied fake sporting data: %+v", noop)
	}
	if heartbeat.State != ReaderReady || heartbeat.Snapshot != nil || heartbeat.WireMID != 13 {
		t.Fatalf("heartbeat became a snapshot: %+v", heartbeat)
	}
	if last.State != ReaderUnavailable || last.Snapshot != nil || last.Failure == nil || last.Failure.Reason != FailureCanceled {
		t.Fatalf("cancellation retained readiness: %+v", last)
	}
	if m.discoveries.Load() != 1 || m.checkpoints.Load() != 1 || m.dials.Load() != 1 {
		t.Fatalf("duplicates caused source work: discovery=%d checkpoint=%d dial=%d", m.discoveries.Load(), m.checkpoints.Load(), m.dials.Load())
	}
}

// TestReaderSequenceGapInvalidatesBeforeFreshSession prevents a reconnected baseline from inheriting readiness or cached data.
func TestReaderSequenceGapInvalidatesBeforeFreshSession(t *testing.T) {
	empty := readerMockPatch(t, []any{})
	m := newReaderMock(t, func(c *websocket.Conn, number int) {
		if number == 1 {
			if !readerMockCheckpoint(c, 10) || !readerMockFrame(c, "R", 11, empty, true) || !readerMockFrame(c, "P", 13, empty, false) {
				return
			}
		} else if !readerMockCheckpoint(c, 20) {
			return
		}
		readerMockPark(c)
	})
	m.r.wait = func(context.Context, time.Duration) error { return nil }
	ctx, cancel := readerTestContext(t)
	var updates []ReaderUpdate
	err := m.r.Run(ctx, readerMockTopic, func(update ReaderUpdate) error {
		updates = append(updates, update)
		if update.Continuity == 2 && update.Delivery == DeliveryCheckpoint {
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run=%v", err)
	}
	failureIndex, sessionIndex := -1, -1
	for index, update := range updates {
		if update.Failure != nil && update.Failure.Reason == FailureSequence {
			failureIndex = index
			if update.State != ReaderUnavailable || update.Snapshot != nil {
				t.Fatalf("gap left data ready: %+v", update)
			}
		}
		if update.Continuity == 2 && update.Delivery == DeliverySession {
			sessionIndex = index
			if update.State != ReaderCatchingUp || update.Snapshot != nil || !update.Baseline {
				t.Fatalf("session reused readiness: %+v", update)
			}
		}
		if update.Continuity == 2 && update.Delivery == DeliveryCheckpoint {
			if update.State != ReaderCatchingUp || !update.Baseline || update.WireMID != 20 || update.CheckpointMID != 20 {
				t.Fatalf("new baseline=%+v", update)
			}
		}
	}
	if failureIndex < 0 || sessionIndex <= failureIndex || m.discoveries.Load() != 2 || m.checkpoints.Load() != 2 {
		t.Fatalf("gap/reconnect ordering or source counts wrong: %+v", updates)
	}
}

// TestReaderFatalLiveDocumentDropsReadinessWithoutPublishingCandidate preserves the last valid observation until explicit failure.
func TestReaderFatalLiveDocumentDropsReadinessWithoutPublishingCandidate(t *testing.T) {
	empty := readerMockPatch(t, []any{})
	invalid := readerMockPatch(t, []any{map[string]any{"op": "replace", "path": "/header/id", "value": "wrong-match"}})
	m := newReaderMock(t, func(c *websocket.Conn, _ int) {
		if !readerMockCheckpoint(c, 10) || !readerMockFrame(c, "R", 11, empty, true) || !readerMockFrame(c, "P", 12, invalid, false) {
			return
		}
		readerMockPark(c)
	})
	ctx, cancel := readerTestContext(t)
	m.r.wait = func(ctx context.Context, _ time.Duration) error { cancel(); return ctx.Err() }
	var updates []ReaderUpdate
	err := m.r.Run(ctx, readerMockTopic, func(update ReaderUpdate) error { updates = append(updates, update); return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run=%v", err)
	}
	ready := 0
	for _, update := range updates {
		if update.State == ReaderReady {
			ready++
			if update.WireMID != 11 || update.Snapshot == nil || update.Snapshot.Observation.Match.Ref.ID != readerMockTopic.MatchID {
				t.Fatalf("invalid candidate was published: %+v", update)
			}
		}
	}
	last := updates[len(updates)-1]
	if ready != 1 || last.State != ReaderUnavailable || last.Snapshot != nil || last.Failure == nil || last.Failure.Reason != FailureDocument {
		t.Fatalf("invalid document did not invalidate readiness: %+v", updates)
	}
}

// TestReaderPartialInventoryCanBeTransportReady leaves absence eligibility to the canonical integration boundary.
func TestReaderPartialInventoryCanBeTransportReady(t *testing.T) {
	empty := readerMockPatch(t, []any{})
	m := newReaderMock(t, func(c *websocket.Conn, _ int) {
		if readerMockCheckpoint(c, 10) && readerMockFrame(c, "R", 11, empty, true) {
			readerMockPark(c)
		}
	})
	document := nativeDocument(string(readerMockTopic.MatchID), "home", "away")
	nativeStorePlay(document, nativePlay("unknown", "9999", "future-source-type", "home", "12'", 1, false), true)
	m.document = nativeBytes(t, document)
	ctx, cancel := readerTestContext(t)
	var ready ReaderUpdate
	err := m.r.Run(ctx, readerMockTopic, func(update ReaderUpdate) error {
		if update.State == ReaderReady {
			ready = update
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) || ready.Snapshot == nil || ready.Snapshot.Observation.Inventory.State != football.InventoryPartial {
		t.Fatalf("partial facts were mislabeled as transport failure: %+v, %v", ready, err)
	}
}

// TestReaderAccessRefusalStopsAtEveryHTTPBoundary preserves terminal handshake/status evidence without retrying.
func TestReaderAccessRefusalStopsAtEveryHTTPBoundary(t *testing.T) {
	for _, stage := range []string{"discovery", "websocket", "checkpoint"} {
		for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
			t.Run(stage+"/"+strconv.Itoa(status), func(t *testing.T) {
				m := newReaderMock(t, func(c *websocket.Conn, _ int) {
					if readerMockCheckpoint(c, 10) {
						readerMockPark(c)
					}
				})
				m.stage, m.status = stage, status
				var waits int
				m.r.wait = func(context.Context, time.Duration) error { waits++; return errors.New("access refusal retried") }
				ctx, _ := readerTestContext(t)
				var updates []ReaderUpdate
				err := m.r.Run(ctx, readerMockTopic, func(update ReaderUpdate) error { updates = append(updates, update); return nil })
				if !errors.Is(err, ErrReaderAccess) || waits != 0 || m.discoveries.Load() != 1 {
					t.Fatalf("access refusal retried/lost status: %v, waits=%d, updates=%+v", err, waits, updates)
				}
				last := updates[len(updates)-1]
				if last.State != ReaderUnavailable || last.Snapshot != nil || last.Failure == nil || last.Failure.Reason != FailureAccess || last.Failure.HTTPStatus != status {
					t.Fatalf("terminal access evidence=%+v", last)
				}
			})
		}
	}
}

// TestReaderRetryAfterHonorsHTTPAndHandshakeBackoffWithoutSleeping proves cancellation during a minimum-delay wait.
func TestReaderRetryAfterHonorsHTTPAndHandshakeBackoffWithoutSleeping(t *testing.T) {
	for _, stage := range []string{"discovery", "websocket", "checkpoint"} {
		for _, status := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
			t.Run(stage+"/"+strconv.Itoa(status), func(t *testing.T) {
				m := newReaderMock(t, func(c *websocket.Conn, _ int) {
					if readerMockCheckpoint(c, 10) {
						readerMockPark(c)
					}
				})
				m.stage, m.status, m.retryAfter = stage, status, "125"
				ctx, cancel := readerTestContext(t)
				var waited time.Duration
				var waits int
				m.r.wait = func(ctx context.Context, delay time.Duration) error {
					waits++
					waited = delay
					cancel()
					return ctx.Err()
				}
				var updates []ReaderUpdate
				err := m.r.Run(ctx, readerMockTopic, func(update ReaderUpdate) error { updates = append(updates, update); return nil })
				if !errors.Is(err, context.Canceled) || waits != 1 || waited < 125*time.Second || m.discoveries.Load() != 1 {
					t.Fatalf("Retry-After shortened/retried: err=%v waits=%d delay=%v", err, waits, waited)
				}
				last := updates[len(updates)-1]
				want := FailureHTTP
				if status == http.StatusTooManyRequests {
					want = FailureRateLimited
				}
				if last.State != ReaderUnavailable || last.Failure == nil || last.Failure.Reason != want || last.Failure.HTTPStatus != status || last.Failure.RetryAfter != 125*time.Second {
					t.Fatalf("bounded HTTP/backoff evidence=%+v", last)
				}
			})
		}
	}
}

// TestReaderCatchUpDeadlineIsAbsoluteDespiteContinuousHeartbeats prevents liveness from extending an unfinished baseline forever.
func TestReaderCatchUpDeadlineIsAbsoluteDespiteContinuousHeartbeats(t *testing.T) {
	var heartbeats atomic.Int32
	m := newReaderMock(t, func(c *websocket.Conn, _ int) {
		if !readerMockCheckpoint(c, 10) {
			return
		}
		ticker := time.NewTicker(2 * time.Millisecond)
		defer ticker.Stop()
		for range ticker.C {
			if c.WriteJSON(map[string]any{"op": "B"}) != nil {
				return
			}
			heartbeats.Add(1)
		}
	})
	m.r.catchUpTimeout = 60 * time.Millisecond
	m.r.idleTimeout = 300 * time.Millisecond
	ctx, cancel := readerTestContext(t)
	m.r.wait = func(ctx context.Context, _ time.Duration) error { cancel(); return ctx.Err() }
	var updates []ReaderUpdate
	err := m.r.Run(ctx, readerMockTopic, func(update ReaderUpdate) error { updates = append(updates, update); return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run=%v", err)
	}
	last := updates[len(updates)-1]
	for _, update := range updates {
		if update.State == ReaderReady {
			t.Fatalf("heartbeat manufactured ready state: %+v", update)
		}
	}
	if heartbeats.Load() < 2 || last.State != ReaderUnavailable || last.Failure == nil || last.Failure.Reason != FailureCatchUp {
		t.Fatalf("catch-up deadline was renewed by heartbeats: %+v", updates)
	}
}

// TestReaderSinkFailureStopsBeforeAnyAdditionalSourceWork preserves the caller's exact persistence/fencing error.
func TestReaderSinkFailureStopsBeforeAnyAdditionalSourceWork(t *testing.T) {
	for _, stopAt := range []ReaderDelivery{DeliverySession, DeliveryReplay} {
		t.Run(string(stopAt), func(t *testing.T) {
			empty := readerMockPatch(t, []any{})
			m := newReaderMock(t, func(c *websocket.Conn, _ int) {
				if readerMockCheckpoint(c, 10) && readerMockFrame(c, "R", 11, empty, true) {
					readerMockPark(c)
				}
			})
			ctx, _ := readerTestContext(t)
			sinkErr := errors.New("mock persistence rejected")
			var updates []ReaderUpdate
			err := m.r.Run(ctx, readerMockTopic, func(update ReaderUpdate) error {
				updates = append(updates, update)
				if update.Delivery == stopAt {
					return sinkErr
				}
				return nil
			})
			if !errors.Is(err, sinkErr) || updates[len(updates)-1].Delivery != stopAt {
				t.Fatalf("sink failure caused source/failure delivery: %v, %+v", err, updates)
			}
			want := int32(1)
			if stopAt == DeliverySession {
				want = 0
			}
			if m.discoveries.Load() != want || m.checkpoints.Load() != want || m.dials.Load() != want {
				t.Fatalf("source continued after sink failure: discovery=%d checkpoint=%d dial=%d", m.discoveries.Load(), m.checkpoints.Load(), m.dials.Load())
			}
		})
	}
}
