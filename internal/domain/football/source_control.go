// Source recovery controls preserve bounded acquisition refusals and retry hints across reader and worker replacement.
package football

import (
	"errors"
	"time"
)

// ErrSourceRecoveryHeld prevents a fresh reader from bypassing a durable source
// refusal or database-owned retry deadline. It is distinct from a stale fence.
var ErrSourceRecoveryHeld = errors.New("football: source recovery held")

// SourceFailureReason is bounded acquisition evidence, never provider prose,
// URLs or exception strings. It does not describe semantic football health.
type SourceFailureReason string

const (
	SourceFailureNone        SourceFailureReason = ""
	SourceFailureTransport   SourceFailureReason = "transport"
	SourceFailureHTTP        SourceFailureReason = "http"
	SourceFailureRateLimited SourceFailureReason = "rate_limited"
	SourceFailureAccess      SourceFailureReason = "access_denied"
	SourceFailureProtocol    SourceFailureReason = "protocol"
	SourceFailureSequence    SourceFailureReason = "sequence_gap"
	SourceFailurePayload     SourceFailureReason = "payload"
	SourceFailureDocument    SourceFailureReason = "document"
	SourceFailureIdle        SourceFailureReason = "idle_timeout"
	SourceFailureCatchUp     SourceFailureReason = "catch_up_timeout"
	SourceFailureMaintenance SourceFailureReason = "maintenance"
	SourceFailureCanceled    SourceFailureReason = "canceled"
)

// SourceFailure carries an optional nonnegative delay, not a caller-owned
// absolute deadline. Persistence anchors that delay to the database clock.
type SourceFailure struct {
	Reason     SourceFailureReason `json:"reason"`
	RetryAfter time.Duration       `json:"retry_after,omitempty"`
}

// Valid rejects unknown reasons and negative hints without shortening a valid
// source-mandated delay to a reader lease or nominal reconnect bound.
func (f SourceFailure) Valid() bool {
	if f.RetryAfter < 0 {
		return false
	}
	switch f.Reason {
	case SourceFailureTransport, SourceFailureHTTP, SourceFailureRateLimited, SourceFailureAccess,
		SourceFailureProtocol, SourceFailureSequence, SourceFailurePayload, SourceFailureDocument,
		SourceFailureIdle, SourceFailureCatchUp, SourceFailureMaintenance, SourceFailureCanceled:
		return true
	default:
		return false
	}
}
