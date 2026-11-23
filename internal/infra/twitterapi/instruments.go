// TwitterAPI.io instruments report one bounded outcome per page request without account labels.
package twitterapi

import (
	"context"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
	"github.com/vedantadhobley/found-footy/internal/observability/vocabulary"
)

// Instruments follows the adapter metric/logger bundle without retaining any
// request, response, credential or private account fingerprint.
type Instruments struct {
	log          logging.Emitter
	calls        *prometheus.CounterVec
	callDuration prometheus.Histogram
}

// RegisterMetrics registers page request counts and latency once per binary.
func RegisterMetrics(reg *metrics.Registry, log logging.Emitter) *Instruments {
	calls := prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "found_footy", Subsystem: "twitterapi", Name: "calls_total",
		Help: "TwitterAPI.io page requests by bounded outcome.",
	}, []string{"outcome"})
	duration := prometheus.NewHistogram(prometheus.HistogramOpts{
		Namespace: "found_footy", Subsystem: "twitterapi", Name: "call_duration_seconds",
		Help:    "TwitterAPI.io page request duration in seconds.",
		Buckets: prometheus.ExponentialBuckets(0.1, 2, 11),
	})
	reg.PrometheusRegistry().MustRegister(calls, duration)
	return &Instruments{log: log, calls: calls, callDuration: duration}
}

// observe excludes raw errors and all request identity from both log fields
// and metric labels, including when the caller cancels a request.
func (ins *Instruments) observe(ctx context.Context, elapsed time.Duration, outcome string, status int) {
	ins.calls.WithLabelValues(outcome).Inc()
	ins.callDuration.Observe(elapsed.Seconds())
	level, action := logging.LevelInfo, vocabulary.ActionTwitterSearch
	if outcome != "success" {
		level, action = logging.LevelWarn, vocabulary.ActionTwitterSearchFailed
	}
	ins.log.Emit(ctx, level, vocabulary.ModuleInfraTwitter, action, "TwitterAPI.io search page observed",
		logging.String("provider", "twitterapi"), logging.String("outcome", outcome),
		logging.Int("status", status), logging.Int64("elapsed_ms", elapsed.Milliseconds()))
}
