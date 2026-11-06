// Native reader supervision reconnects from fresh baselines without turning packets or cached documents into confirmation votes.
package espn

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
)

const (
	readerDiscoveryURL   = "https://fastcast.semfs.engsvc.go.com/public/websockethost"
	readerCheckpointBase = "https://fcast.espncdn.com/FastcastService/pubsub/profiles/12000/topic/"
	readerMaxFrameBytes  = 2 << 20
	readerHTTPTimeout    = 15 * time.Second
	readerCatchUpTimeout = time.Minute
	readerIdleTimeout    = 90 * time.Second
	readerMinReconnect   = 5 * time.Second
	readerMaxReconnect   = time.Minute
)

// Reader owns only immutable dependencies. Concurrent Run calls have separate
// socket/document state; the caller bounds their admission and owns persistence.
type Reader struct {
	ins            *Instruments
	http           *http.Client
	discover       string
	checkpoint     func(string, int64) string
	dial           func(context.Context, string) (*websocket.Conn, *http.Response, error)
	idleTimeout    time.Duration
	catchUpTimeout time.Duration
	wait           func(context.Context, time.Duration) error
}

// NewReader constructs a bounded client without connecting or registering any
// application worker. Caller cancellation closes owned sockets; Close drains
// idle HTTP connections after all Run calls have stopped.
func NewReader(ins *Instruments) (*Reader, error) {
	if ins == nil {
		return nil, errors.New("espn: reader instruments required")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = 32
	transport.MaxIdleConnsPerHost = 8
	transport.IdleConnTimeout = time.Minute
	client := &http.Client{Transport: transport, Timeout: readerHTTPTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirect refused") }}
	dialer := &websocket.Dialer{HandshakeTimeout: readerHTTPTimeout, ReadBufferSize: 4096, WriteBufferSize: 1024}
	return &Reader{ins: ins, http: client, discover: readerDiscoveryURL, checkpoint: readerCheckpointURL,
		dial: func(ctx context.Context, endpoint string) (*websocket.Conn, *http.Response, error) {
			return dialer.DialContext(ctx, endpoint, http.Header{"Origin": []string{"https://www.espn.com"}})
		},
		idleTimeout: readerIdleTimeout, catchUpTimeout: readerCatchUpTimeout, wait: waitReader}, nil
}

// Close releases idle HTTP connections; the owning context cancels active Runs.
func (r *Reader) Close() { r.http.CloseIdleConnections() }

// Run follows one source topic until cancellation, sink failure or access
// refusal. Transient failures invalidate readiness before bounded backoff and
// fresh discovery. Sinks run serially and must return promptly; sink failure
// stops delivery rather than pretending evidence was persisted. This method
// starts no discovery/video workflow and implements no confirmation policy.
func (r *Reader) Run(ctx context.Context, topic ReaderTopic, sink func(ReaderUpdate) error) error {
	name, err := readerTopicName(topic)
	if err != nil || sink == nil {
		return errors.New("espn: invalid reader topic or sink")
	}
	state := ReaderState("")
	defer func() {
		if state != "" {
			r.ins.readers.WithLabelValues(string(state)).Dec()
		}
	}()
	emit := func(update ReaderUpdate) error {
		r.ins.observe(ctx, topic, state, update)
		state = update.State
		return sink(update)
	}
	var continuity uint64
	delay := readerMinReconnect
	for ctx.Err() == nil {
		continuity++
		if err := emit(ReaderUpdate{State: ReaderCatchingUp, Delivery: DeliverySession, Continuity: continuity, ReceivedAt: time.Now().UTC(), Baseline: true}); err != nil {
			return err
		}
		last, stable, err := r.session(ctx, topic, name, continuity, emit)
		var sinkErr readerSinkError
		if errors.As(err, &sinkErr) {
			return sinkErr.err
		}
		var failure *ReaderError
		if !errors.As(err, &failure) {
			failure = &ReaderError{Reason: FailureTransport}
		}
		if ctx.Err() != nil {
			failure = &ReaderError{Reason: FailureCanceled}
		}
		last.State, last.Delivery, last.Snapshot, last.Failure = ReaderUnavailable, DeliveryFailure, nil, failure
		last.Continuity, last.ReceivedAt = continuity, time.Now().UTC()
		if emitErr := emit(last); emitErr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return emitErr
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(failure, ErrReaderAccess) {
			return failure
		}
		if stable {
			delay = readerMinReconnect
		}
		wait := delay + time.Duration(rand.Int64N(int64(delay/5)+1)) //nolint:gosec // Reconnect jitter is not security-sensitive.
		if failure.RetryAfter > wait {
			wait = failure.RetryAfter
		}
		if err := r.wait(ctx, wait); err != nil {
			return err
		}
		delay = min(delay*2, readerMaxReconnect)
	}
	return ctx.Err()
}

// readerSinkError preserves caller cancellation/fencing errors without logging their text.
type readerSinkError struct{ err error }

// Error intentionally omits arbitrary sink error details.
func (e readerSinkError) Error() string { return "espn: reader sink stopped" }

// waitReader is cancelable; Retry-After is never shortened to the nominal reconnect cap.
func waitReader(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
