// Reader results separate source catch-up, delivery lineage and bounded failure evidence from application authority.
package espn

import (
	"errors"
	"fmt"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// ReaderState describes acquisition readiness, not semantic trust or confirmation.
type ReaderState string

const (
	ReaderCatchingUp  ReaderState = "catching_up"
	ReaderReady       ReaderState = "ready"
	ReaderUnavailable ReaderState = "unavailable"
)

// ReaderDelivery distinguishes protocol data from connection-only liveness.
type ReaderDelivery string

const (
	DeliverySession    ReaderDelivery = "session"
	DeliveryCheckpoint ReaderDelivery = "checkpoint"
	DeliveryReplay     ReaderDelivery = "replay"
	DeliveryLive       ReaderDelivery = "live"
	DeliveryNoop       ReaderDelivery = "noop"
	DeliveryHeartbeat  ReaderDelivery = "heartbeat"
	DeliveryFailure    ReaderDelivery = "failure"
)

// ReaderFailure is bounded diagnostic vocabulary, never upstream error text.
type ReaderFailure string

const (
	FailureTransport   ReaderFailure = "transport"
	FailureHTTP        ReaderFailure = "http"
	FailureRateLimited ReaderFailure = "rate_limited"
	FailureAccess      ReaderFailure = "access_denied"
	FailureProtocol    ReaderFailure = "protocol"
	FailureSequence    ReaderFailure = "sequence_gap"
	FailurePayload     ReaderFailure = "payload"
	FailureDocument    ReaderFailure = "document"
	FailureIdle        ReaderFailure = "idle_timeout"
	FailureCatchUp     ReaderFailure = "catch_up_timeout"
	FailureMaintenance ReaderFailure = "maintenance"
	FailureCanceled    ReaderFailure = "canceled"
)

// ErrReaderUnavailable supports transport classification without matching prose.
var ErrReaderUnavailable = errors.New("espn: reader unavailable")

// ErrReaderAccess marks access refusal; Run reports it once and does not retry.
var ErrReaderAccess = errors.New("espn: reader access denied")

// ReaderError never retains endpoints, tokens, bodies, pointers or raw library errors.
type ReaderError struct {
	Reason     ReaderFailure `json:"reason"`
	HTTPStatus int           `json:"http_status,omitempty"`
	ProtocolRC int           `json:"protocol_rc,omitempty"`
	RetryAfter time.Duration `json:"retry_after,omitempty"`
}

// Error renders only bounded application-owned metadata.
func (e *ReaderError) Error() string {
	return fmt.Sprintf("espn reader: %s (HTTP %d, protocol %d)", e.Reason, e.HTTPStatus, e.ProtocolRC)
}

// Unwrap distinguishes terminal access refusal from recoverable acquisition failure.
func (e *ReaderError) Unwrap() error {
	if e.Reason == FailureAccess {
		return ErrReaderAccess
	}
	return ErrReaderUnavailable
}

// ReaderTopic pins a competition route and one source match, never a canonical fixture ID.
type ReaderTopic struct {
	League  string
	MatchID football.MatchID
}

// ReaderUpdate is immutable acquisition evidence. Continuity numbers are local
// to one Run; they are NOT durable ownership/session fences. Baseline retains
// replay provenance even when its last frame establishes ReaderReady. Nil
// Snapshot on heartbeats/failures does not mean complete empty football data.
// Readiness alone never authorizes a debounce vote or canonical mutation.
type ReaderUpdate struct {
	State          ReaderState    `json:"state"`
	Delivery       ReaderDelivery `json:"delivery"`
	Continuity     uint64         `json:"continuity"`
	WireMID        int64          `json:"wire_mid"`
	CheckpointMID  int64          `json:"checkpoint_mid"`
	ReceivedAt     time.Time      `json:"received_at"`
	WireReceivedAt time.Time      `json:"wire_received_at"`
	Baseline       bool           `json:"baseline"`
	Snapshot       *Result        `json:"snapshot,omitempty"`
	Failure        *ReaderError   `json:"failure,omitempty"`
}
