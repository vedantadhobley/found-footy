// Source control tests pin bounded failure vocabulary and omitted-field delivery compatibility.
package football

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// TestSourceFailureRequiresBoundedReasonAndNonnegativeDelay accepts source hints
// longer than a reader lease without treating unknown or missing reasons as facts.
func TestSourceFailureRequiresBoundedReasonAndNonnegativeDelay(t *testing.T) {
	for _, reason := range []SourceFailureReason{SourceFailureTransport, SourceFailureHTTP, SourceFailureRateLimited,
		SourceFailureAccess, SourceFailureProtocol, SourceFailureSequence, SourceFailurePayload, SourceFailureDocument,
		SourceFailureIdle, SourceFailureCatchUp, SourceFailureMaintenance, SourceFailureCanceled} {
		for _, delay := range []time.Duration{0, time.Nanosecond, 10 * time.Minute, time.Duration(1<<63 - 1)} {
			if !(SourceFailure{Reason: reason, RetryAfter: delay}).Valid() {
				t.Fatalf("valid source failure rejected: %s/%v", reason, delay)
			}
		}
	}
	for _, failure := range []SourceFailure{{}, {Reason: "unknown"}, {Reason: SourceFailureHTTP, RetryAfter: -time.Nanosecond}} {
		if failure.Valid() {
			t.Fatalf("invalid source failure accepted: %+v", failure)
		}
	}
}

// TestSourceFailureOmissionPreservesDeliveryHashShape keeps optional controls
// absent on old deliveries; adding a failure remains explicit hash input.
func TestSourceFailureOmissionPreservesDeliveryHashShape(t *testing.T) {
	delivery := SourceDelivery{Ordinal: 1, Continuity: 1, State: AcquisitionUnavailable, ReceivedAt: stabilityStart()}
	raw, err := json.Marshal(delivery)
	if err != nil || strings.Contains(string(raw), `"failure"`) || strings.Contains(string(raw), `"destructive_allowed"`) {
		t.Fatalf("nil controls changed existing delivery shape: %s, %v", raw, err)
	}
	delivery.Failure = &SourceFailure{Reason: SourceFailureRateLimited, RetryAfter: 10 * time.Minute}
	raw, err = json.Marshal(delivery)
	if err != nil || !strings.Contains(string(raw), `"failure":{"reason":"rate_limited","retry_after":600000000000}`) {
		t.Fatalf("failure is not explicit immutable delivery evidence: %s, %v", raw, err)
	}
}
