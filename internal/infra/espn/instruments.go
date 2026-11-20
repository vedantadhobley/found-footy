// Instruments follow the shared adapter pattern with bounded acquisition metrics and typed state/failure logs.
package espn

import (
	"context"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
	"github.com/vedantadhobley/found-footy/internal/observability/vocabulary"
)

// Instruments are shared by concurrent readers; metric labels never contain source IDs, URLs or tokens.
type Instruments struct {
	log                 logging.Emitter
	readers             *prometheus.GaugeVec
	updates             *prometheus.CounterVec
	failures            *prometheus.CounterVec
	httpRequests        *prometheus.CounterVec
	httpDuration        *prometheus.HistogramVec
	competitionMetadata *prometheus.CounterVec
}

// RegisterMetrics creates acquisition-only metrics; no application subscription or runtime wiring is installed.
func RegisterMetrics(reg *metrics.Registry, log logging.Emitter) *Instruments {
	ins := &Instruments{
		log:          log,
		readers:      prometheus.NewGaugeVec(prometheus.GaugeOpts{Namespace: "found_footy", Subsystem: "espn", Name: "readers", Help: "Current reader runs by acquisition readiness."}, []string{"state"}),
		updates:      prometheus.NewCounterVec(prometheus.CounterOpts{Namespace: "found_footy", Subsystem: "espn", Name: "reader_updates_total", Help: "Delivered acquisition updates, not confirmation votes."}, []string{"delivery", "state"}),
		failures:     prometheus.NewCounterVec(prometheus.CounterOpts{Namespace: "found_footy", Subsystem: "espn", Name: "reader_failures_total", Help: "Bounded native reader failures."}, []string{"reason"}),
		httpRequests: prometheus.NewCounterVec(prometheus.CounterOpts{Namespace: "found_footy", Subsystem: "espn", Name: "http_requests_total", Help: "Discovery/checkpoint GET attempts by stage and bounded outcome."}, []string{"stage", "outcome"}),
		httpDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{Namespace: "found_footy", Subsystem: "espn", Name: "http_request_duration_seconds", Help: "Discovery/checkpoint GET duration.", Buckets: prometheus.ExponentialBuckets(.01, 2, 12)}, []string{"stage", "outcome"}),
	}
	ins.competitionMetadata = prometheus.NewCounterVec(prometheus.CounterOpts{Namespace: "found_footy", Subsystem: "espn", Name: "competition_metadata_total", Help: "Optional competition metadata fetches by bounded decoding outcome."}, []string{"outcome"})
	reg.PrometheusRegistry().MustRegister(ins.readers, ins.updates, ins.failures, ins.httpRequests, ins.httpDuration, ins.competitionMetadata)
	return ins
}

// observe records state transitions without turning heartbeats into progress logs or high-cardinality series.
func (ins *Instruments) observe(ctx context.Context, topic ReaderTopic, previous ReaderState, update ReaderUpdate) {
	if previous != update.State {
		if previous != "" {
			ins.readers.WithLabelValues(string(previous)).Dec()
		}
		ins.readers.WithLabelValues(string(update.State)).Inc()
	}
	ins.updates.WithLabelValues(string(update.Delivery), string(update.State)).Inc()
	if update.Failure != nil {
		ins.failures.WithLabelValues(string(update.Failure.Reason)).Inc()
	}
	if ins.log == nil || (previous == update.State && update.Failure == nil) {
		return
	}
	action, level := vocabulary.ActionESPNReaderState, logging.LevelInfo
	fields := []logging.Field{logging.String("source_match_id", string(topic.MatchID)), logging.String("competition_slug", topic.League), logging.String("state", string(update.State)), logging.String("delivery", string(update.Delivery)), logging.Int64("wire_mid", update.WireMID), logging.Int64("checkpoint_mid", update.CheckpointMID), logging.Bool("baseline", update.Baseline)}
	if update.Failure != nil {
		action, level = vocabulary.ActionESPNReaderFailure, logging.LevelWarn
		if update.Failure.Reason == FailureCanceled {
			level = logging.LevelInfo
		}
		fields = append(fields, logging.String("failure_reason", string(update.Failure.Reason)), logging.Int("http_status", update.Failure.HTTPStatus), logging.Int("protocol_rc", update.Failure.ProtocolRC), logging.Int64("retry_after_ms", update.Failure.RetryAfter.Milliseconds()))
	}
	ins.log.Emit(ctx, level, vocabulary.ModuleInfraESPN, action, "ESPN reader acquisition state", fields...)
}
