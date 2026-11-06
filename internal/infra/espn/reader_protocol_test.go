// Additional localhost reader regressions pin control-frame liveness, baseline deadlines and native replacement ordering.
package espn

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

	"github.com/gorilla/websocket"
)

// readerProtocolPeer bypasses the normal mock C/S exchange only for deliberately invalid acknowledgement tests.
func readerProtocolPeer(t *testing.T, m *readerMock, script func(*websocket.Conn)) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
		c, err := upgrader.Upgrade(w, request, nil)
		if err != nil {
			return
		}
		m.connectionsMu.Lock()
		m.connections = append(m.connections, c)
		m.handlers.Add(1)
		m.connectionsMu.Unlock()
		defer m.handlers.Done()
		defer c.Close()
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		var command struct {
			Op string `json:"op"`
		}
		if err := c.ReadJSON(&command); err != nil {
			t.Errorf("read initial command: %v", err)
			return
		}
		if command.Op != "C" {
			t.Errorf("initial command=%q, want C", command.Op)
			return
		}
		script(c)
	}))
	t.Cleanup(server.Close)
	m.r.dial = func(ctx context.Context, _ string) (*websocket.Conn, *http.Response, error) {
		m.dials.Add(1)
		return websocket.DefaultDialer.DialContext(ctx, "ws"+strings.TrimPrefix(server.URL, "http"), nil)
	}
}

// readerProtocolCDN encodes the observed replacement instruction, not a guessed latest-state URL.
func readerProtocolCDN(t *testing.T, mid int64) string {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"useCDN":  true,
		"edgeUrl": readerCheckpointURL("gp-soccer-uefa.champions-401915306", mid),
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestReaderQuietReadyControlsRefreshLivenessWithoutInventingSnapshots exercises both native WebSocket ping and pong frames.
func TestReaderQuietReadyControlsRefreshLivenessWithoutInventingSnapshots(t *testing.T) {
	empty := readerMockPatch(t, []any{})
	var pings, pongs atomic.Int32
	m := newReaderMock(t, func(c *websocket.Conn, _ int) {
		if !readerMockCheckpoint(c, 10) || !readerMockFrame(c, "R", 11, empty, true) {
			return
		}
		c.SetPongHandler(func(string) error { pongs.Add(1); return nil })
		readDone := make(chan struct{})
		go func() { readerMockPark(c); close(readDone) }()
		defer func() { _ = c.Close(); <-readDone }()
		ticker := time.NewTicker(15 * time.Millisecond)
		defer ticker.Stop()
		for range ticker.C {
			deadline := time.Now().Add(time.Second)
			if c.WriteControl(websocket.PingMessage, []byte("local-ping"), deadline) != nil {
				return
			}
			pings.Add(1)
			if c.WriteControl(websocket.PongMessage, []byte("local-pong"), deadline) != nil {
				return
			}
		}
	})
	m.r.idleTimeout = 100 * time.Millisecond
	ctx, cancel := readerTestContext(t)
	var readyAt time.Time
	var updates []ReaderUpdate
	err := m.r.Run(ctx, readerMockTopic, func(update ReaderUpdate) error {
		updates = append(updates, update)
		if update.State == ReaderReady && update.Snapshot != nil && readyAt.IsZero() {
			readyAt = time.Now()
		}
		if update.Delivery == DeliveryHeartbeat && !readyAt.IsZero() && time.Since(readyAt) >= 250*time.Millisecond {
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) || readyAt.IsZero() || time.Since(readyAt) < 250*time.Millisecond {
		t.Fatalf("control-only ready interval did not survive idle timeout: %v, %+v", err, updates)
	}
	var heartbeat ReaderUpdate
	for _, update := range updates {
		if update.Delivery != DeliveryHeartbeat {
			continue
		}
		heartbeat = update
		if update.State != ReaderReady || update.Snapshot != nil || update.WireMID != 11 || update.CheckpointMID != 10 || update.Continuity != 1 {
			t.Fatalf("control frame changed sporting lineage: %+v", update)
		}
	}
	last := updates[len(updates)-1]
	if pings.Load() < 2 || pongs.Load() < 1 || heartbeat.Delivery != DeliveryHeartbeat || last.State != ReaderUnavailable || last.Snapshot != nil || last.Failure == nil || last.Failure.Reason != FailureCanceled || m.checkpoints.Load() != 1 {
		t.Fatalf("lost pong replies/control liveness or fabricated data: pings=%d pongs=%d updates=%+v", pings.Load(), pongs.Load(), updates)
	}
}

// TestReaderInitialAnchorTrafficCannotExtendCatchUpDeadline keeps repeated H and heartbeat messages inside one absolute catch-up budget.
func TestReaderInitialAnchorTrafficCannotExtendCatchUpDeadline(t *testing.T) {
	var anchors atomic.Int32
	m := newReaderMock(t, func(c *websocket.Conn, _ int) {
		ticker := time.NewTicker(3 * time.Millisecond)
		defer ticker.Stop()
		mid := int64(10)
		for range ticker.C {
			if !readerMockCheckpoint(c, mid) || c.WriteJSON(map[string]any{"op": "B"}) != nil {
				return
			}
			anchors.Add(1)
			mid++
		}
	})
	m.r.catchUpTimeout = 90 * time.Millisecond
	m.r.idleTimeout = 400 * time.Millisecond
	ctx, cancel := readerTestContext(t)
	m.r.wait = func(ctx context.Context, _ time.Duration) error { cancel(); return ctx.Err() }
	started := time.Now()
	var updates []ReaderUpdate
	err := m.r.Run(ctx, readerMockTopic, func(update ReaderUpdate) error { updates = append(updates, update); return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run=%v", err)
	}
	for _, update := range updates {
		if update.State == ReaderReady {
			t.Fatalf("initial anchors manufactured readiness: %+v", update)
		}
	}
	last := updates[len(updates)-1]
	if anchors.Load() < 3 || m.checkpoints.Load() < 2 || time.Since(started) > time.Second || last.State != ReaderUnavailable || last.Snapshot != nil || last.Failure == nil || last.Failure.Reason != FailureCatchUp {
		t.Fatalf("anchor traffic renewed catch-up: anchors=%d updates=%+v", anchors.Load(), updates)
	}
}

// TestReaderCDNReplacesDocumentAndRejectsDuplicateOrSkippedFetches distinguishes checkpoint target MID from wire continuity.
func TestReaderCDNReplacesDocumentAndRejectsDuplicateOrSkippedFetches(t *testing.T) {
	replay := readerMockPatch(t, []any{map[string]any{"op": "replace", "path": "/header/competitions/0/competitors/0/score", "value": "1"}})
	replaced := readerMockPatch(t, []any{
		map[string]any{"op": "test", "path": "/header/competitions/0/competitors/0/score", "value": "0"},
		map[string]any{"op": "replace", "path": "/header/competitions/0/competitors/0/score", "value": "2"},
	})
	cdn := readerProtocolCDN(t, 10)
	m := newReaderMock(t, func(c *websocket.Conn, _ int) {
		if !readerMockCheckpoint(c, 10) || !readerMockFrame(c, "R", 11, replay, true) {
			return
		}
		for range 2 {
			if !readerMockFrame(c, "P", 12, cdn, false) {
				return
			}
		}
		if !readerMockFrame(c, "P", 13, replaced, false) || !readerMockFrame(c, "P", 15, cdn, false) {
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
	var replayed, replacement, final ReaderUpdate
	replacements := 0
	for _, update := range updates {
		if update.Snapshot == nil {
			continue
		}
		switch update.WireMID {
		case 11:
			replayed = update
		case 12:
			replacement = update
			replacements++
		case 13:
			final = update
		default:
			if update.Delivery != DeliveryCheckpoint {
				t.Fatalf("unexpected candidate data: %+v", update)
			}
		}
	}
	if replayed.Snapshot == nil || *replayed.Snapshot.Observation.Match.Score.Home != 1 || replacement.Snapshot == nil || *replacement.Snapshot.Observation.Match.Score.Home != 0 || final.Snapshot == nil || *final.Snapshot.Observation.Match.Score.Home != 2 {
		t.Fatalf("CDN was merged/ignored instead of replacing raw state: %+v", updates)
	}
	if replacements != 1 || replacement.CheckpointMID != 10 || replacement.WireMID != 12 || replacement.State != ReaderReady || replacement.Baseline || final.CheckpointMID != 10 || final.WireMID != 13 {
		t.Fatalf("replacement reused target MID as wire cursor: %+v", updates)
	}
	last := updates[len(updates)-1]
	if last.State != ReaderUnavailable || last.Failure == nil || last.Failure.Reason != FailureSequence || last.Snapshot != nil || m.checkpoints.Load() != 2 || m.discoveries.Load() != 1 {
		t.Fatalf("duplicate/discontinuous CDN caused a fetch or retained readiness: checkpoints=%d updates=%+v", m.checkpoints.Load(), updates)
	}
}

// TestReaderDataFrameAccessCodeCannotPublishAReadySnapshot processes explicit refusal before the sporting payload.
func TestReaderDataFrameAccessCodeCannotPublishAReadySnapshot(t *testing.T) {
	empty := readerMockPatch(t, []any{})
	m := newReaderMock(t, func(c *websocket.Conn, _ int) {
		if !readerMockCheckpoint(c, 10) {
			return
		}
		if c.WriteJSON(map[string]any{"op": "P", "tc": "gp-soccer-uefa.champions-401915306", "mid": 11, "pl": empty, "rc": 401}) != nil {
			return
		}
		readerMockPark(c)
	})
	ctx, cancel := readerTestContext(t)
	m.r.wait = func(ctx context.Context, _ time.Duration) error { cancel(); return ctx.Err() }
	var updates []ReaderUpdate
	err := m.r.Run(ctx, readerMockTopic, func(update ReaderUpdate) error {
		updates = append(updates, update)
		if update.State == ReaderReady {
			cancel()
		}
		return nil
	})
	for _, update := range updates {
		if update.State == ReaderReady || (update.Snapshot != nil && update.WireMID == 11) {
			t.Fatalf("refused data frame reached ready: %+v", update)
		}
	}
	last := updates[len(updates)-1]
	if last.State != ReaderUnavailable || last.Snapshot != nil || last.Failure == nil || (last.Failure.Reason != FailureAccess && last.Failure.Reason != FailureProtocol) || m.checkpoints.Load() != 1 || m.discoveries.Load() != 1 {
		t.Fatalf("data refusal did not stop acquisition: %v, %+v", err, updates)
	}
	if last.Failure.ProtocolRC != 401 || last.Failure.HTTPStatus != 0 || (last.Failure.Reason == FailureAccess && !errors.Is(err, ErrReaderAccess)) {
		t.Fatalf("native refusal was lost or mislabeled as HTTP: %v, %+v", err, last)
	}
}

// TestReaderMalformedOrOutOfOrderAcknowledgementsCannotPublishData verifies control validation with a real socket.
func TestReaderMalformedOrOutOfOrderAcknowledgementsCannotPublishData(t *testing.T) {
	for _, tc := range []struct {
		name               string
		beforeSubscription bool
		frame              string
	}{
		{"subscription before connection", false, `{"op":"S","rc":200,"tc":"gp-soccer-uefa.champions-401915306"}`},
		{"subscription acknowledgement wrong SID", true, `{"op":"S","rc":200,"sid":"wrong-session","tc":"gp-soccer-uefa.champions-401915306"}`},
		{"checkpoint before subscription", true, `{"op":"H","tc":"gp-soccer-uefa.champions-401915306","mid":10,"pl":"` + readerCheckpointURL("gp-soccer-uefa.champions-401915306", 10) + `"}`},
		{"null acknowledgement code", false, `{"op":"C","rc":null,"sid":"local-session"}`},
		{"null session identity", false, `{"op":"C","rc":200,"sid":null}`},
		{"string acknowledgement code", false, `{"op":"C","rc":"200","sid":"local-session"}`},
		{"duplicate control field", false, `{"op":"C","op":"S","rc":200,"sid":"local-session"}`},
		{"truncated control JSON", false, `{"op":`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newReaderMock(t, func(*websocket.Conn, int) {})
			readerProtocolPeer(t, m, func(c *websocket.Conn) {
				if tc.beforeSubscription {
					if c.WriteJSON(map[string]any{"op": "C", "rc": 200, "sid": "local-session"}) != nil {
						return
					}
					var subscription struct {
						Op string `json:"op"`
					}
					if err := c.ReadJSON(&subscription); err != nil {
						t.Errorf("read subscription: %v", err)
						return
					}
					if subscription.Op != "S" {
						t.Errorf("wanted subscription, got %q", subscription.Op)
						return
					}
				}
				if c.WriteMessage(websocket.TextMessage, []byte(tc.frame)) != nil {
					return
				}
				// A forged S must not allow the following canonical checkpoint through.
				if tc.beforeSubscription && strings.HasPrefix(tc.frame, `{"op":"S"`) && !readerMockCheckpoint(c, 10) {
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
			for _, update := range updates {
				if update.State == ReaderReady || update.Snapshot != nil {
					t.Fatalf("invalid control reached sporting data: %+v", update)
				}
			}
			last := updates[len(updates)-1]
			if last.State != ReaderUnavailable || last.Failure == nil || last.Failure.Reason != FailureProtocol || m.checkpoints.Load() != 0 || m.discoveries.Load() != 1 {
				t.Fatalf("invalid acknowledgement retained/fetched state: %+v", updates)
			}
		})
	}
}

// TestReaderResumedReplayRevokesReadyUntilItsLastFrame preserves historical provenance across a new replay phase.
func TestReaderResumedReplayRevokesReadyUntilItsLastFrame(t *testing.T) {
	empty := readerMockPatch(t, []any{})
	m := newReaderMock(t, func(c *websocket.Conn, _ int) {
		if !readerMockCheckpoint(c, 10) || !readerMockFrame(c, "R", 11, empty, true) || !readerMockFrame(c, "R", 12, empty, false) {
			return
		}
		if c.WriteJSON(map[string]any{"op": "B"}) != nil || !readerMockFrame(c, "R", 13, empty, true) {
			return
		}
		readerMockPark(c)
	})
	ctx, cancel := readerTestContext(t)
	var updates []ReaderUpdate
	err := m.r.Run(ctx, readerMockTopic, func(update ReaderUpdate) error {
		updates = append(updates, update)
		if update.Delivery == DeliveryReplay && update.WireMID == 13 {
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run=%v", err)
	}
	firstReady, revoke, resumed, secondReady := -1, -1, -1, -1
	for index, update := range updates {
		if update.State == ReaderReady && update.Delivery == DeliveryReplay && update.WireMID == 11 {
			firstReady = index
		}
		if firstReady >= 0 && update.State == ReaderCatchingUp && update.Delivery == DeliverySession {
			revoke = index
			if update.Snapshot != nil {
				t.Fatalf("replay revocation retained data: %+v", update)
			}
		}
		if update.Delivery == DeliveryReplay && update.WireMID == 12 {
			resumed = index
			if update.State != ReaderCatchingUp || !update.Baseline || update.Snapshot == nil {
				t.Fatalf("unfinished replay stayed ready: %+v", update)
			}
		}
		if update.Delivery == DeliveryHeartbeat && update.WireMID == 12 {
			if update.State != ReaderCatchingUp || update.Snapshot != nil {
				t.Fatalf("replay heartbeat restored ready: %+v", update)
			}
		}
		if update.Delivery == DeliveryReplay && update.WireMID == 13 {
			secondReady = index
			if update.State != ReaderReady || !update.Baseline || update.Snapshot == nil || update.Continuity != 1 {
				t.Fatalf("last replay lost ready/baseline semantics: %+v", update)
			}
		}
	}
	if firstReady < 0 || revoke <= firstReady || resumed <= revoke || secondReady <= resumed || m.checkpoints.Load() != 1 {
		t.Fatalf("replay readiness ordering wrong: %+v", updates)
	}
	for _, update := range updates[firstReady+1 : secondReady] {
		if update.State == ReaderReady {
			t.Fatalf("ready leaked across unfinished replay: %+v", update)
		}
	}
}
