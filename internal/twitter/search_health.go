// Search-availability audits remain independent of successful login verification.
package twitter

import (
	"time"

	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
)

// searchHealthObservation holds only the current search outage under Service.mu.
// Repeated failed probes preserve the first failure time rather than restarting it.
type searchHealthObservation struct {
	unavailable      bool
	unavailableSince time.Time
}

// RecordSearchObservation emits availability transitions from classified searches,
// never from authentication state. Unknown/legacy results prove neither failure nor
// recovery. The emitter runs after releasing the service lock, as SetState does.
// This is process-local evidence, not shared admission or an outage retry policy.
func (s *Service) RecordSearchObservation(result twittercontract.ResultState, timelineStatus int) {
	if !result.Known() {
		return
	}
	if timelineStatus < 100 || timelineStatus > 599 {
		timelineStatus = 0
	}
	// A known upstream rejection must not become a recovery audit merely because
	// a caller supplied a contradictory rendered/empty classification.
	if timelineStatus >= 400 && result.Usable() {
		result = twittercontract.ResultUpstreamError
	}

	s.mu.Lock()
	if s.state == StateFailed {
		s.mu.Unlock()
		return
	}
	now := time.Now().UTC()
	previous := s.searchHealth
	action := ""
	switch {
	case !result.Usable() && !previous.unavailable:
		s.searchHealth = searchHealthObservation{unavailable: true, unavailableSince: now}
		action = "twitter.search_unavailable"
	case result.Usable() && previous.unavailable:
		s.searchHealth = searchHealthObservation{}
		action = "twitter.search_recovered"
	}
	s.mu.Unlock()

	if action == "" || s.auditEmit == nil {
		return
	}
	fields := map[string]any{
		"result_state": string(result),
		"observed_at":  now.Format(time.RFC3339Nano),
	}
	if timelineStatus != 0 {
		fields["timeline_status"] = timelineStatus
	}
	if previous.unavailable {
		fields["unavailable_since"] = previous.unavailableSince.Format(time.RFC3339Nano)
		fields["unavailable_ms"] = max(now.Sub(previous.unavailableSince).Milliseconds(), 0)
	} else {
		fields["unavailable_since"] = now.Format(time.RFC3339Nano)
	}
	s.auditEmit(action, fields)
}
