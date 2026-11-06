// Reader instrumentation regressions verify bounded series, drained gauges and secret-free transition logs.
package espn

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/gorilla/websocket"

	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
	"github.com/vedantadhobley/found-footy/internal/observability/vocabulary"
)

// TestReaderInstrumentsDrainAndProtectSecrets observes an actual local protocol session rather than synthetic counters.
func TestReaderInstrumentsDrainAndProtectSecrets(t *testing.T) {
	empty := readerMockPatch(t, []any{})
	m := newReaderMock(t, func(c *websocket.Conn, _ int) {
		if readerMockCheckpoint(c, 10) && readerMockFrame(c, "R", 11, empty, true) {
			readerMockPark(c)
		}
	})
	reg, log := metrics.New(), &logging.TestEmitter{}
	m.r.ins = RegisterMetrics(reg, log)
	ctx, cancel := readerTestContext(t)
	err := m.r.Run(ctx, readerMockTopic, func(update ReaderUpdate) error {
		if update.State == ReaderReady {
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	families, err := reg.PrometheusRegistry().Gather()
	if err != nil {
		t.Fatal(err)
	}
	readerFamily := false
	for _, family := range families {
		if !strings.HasPrefix(family.GetName(), "found_footy_espn_") {
			continue
		}
		for _, sample := range family.Metric {
			for _, label := range sample.Label {
				switch label.GetName() {
				case "state", "delivery", "reason", "stage", "outcome":
				default:
					t.Fatalf("unbounded metric dimension %q", label.GetName())
				}
			}
			if family.GetName() == "found_footy_espn_readers" {
				readerFamily = true
				if sample.Gauge.GetValue() != 0 {
					t.Fatal("reader gauge leaked after cancellation")
				}
			}
		}
	}
	if !readerFamily || !log.HasAction(vocabulary.ModuleInfraESPN, vocabulary.ActionESPNReaderState) || !log.HasAction(vocabulary.ModuleInfraESPN, vocabulary.ActionESPNReaderFailure) {
		t.Fatal("reader transition instrumentation missing")
	}
	raw, err := json.Marshal(log.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"localhost-test-token", "local-session", "TrafficManager-Token", m.server.URL} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("source secret or test endpoint leaked into logs")
		}
	}
}

// TestReaderConstructorDoesNotConnect requires instrumentation but no external readiness dependency.
func TestReaderConstructorDoesNotConnect(t *testing.T) {
	if _, err := NewReader(nil); err == nil {
		t.Fatal("nil instruments accepted")
	}
	r, err := NewReader(RegisterMetrics(metrics.New(), &logging.TestEmitter{}))
	if err != nil {
		t.Fatal(err)
	}
	r.Close()
}
