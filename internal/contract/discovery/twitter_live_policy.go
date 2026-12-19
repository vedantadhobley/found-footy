// Explicit search offsets keep operator cadence independent of durable retries and retained fixed schedules.
package discovery

import (
	"fmt"
	"slices"
	"time"
)

// ValidateTwitterLiveSchedule enforces finite whole-minute offsets without silently repairing operator input.
func ValidateTwitterLiveSchedule(minutes []int) error {
	if len(minutes) < 2 || len(minutes) > 20 || minutes[0] != 0 {
		return fmt.Errorf("twitter live-search schedule requires 2 to 20 offsets starting at zero")
	}
	for i := 1; i < len(minutes); i++ {
		if minutes[i] <= minutes[i-1] || minutes[i] > 30 {
			return fmt.Errorf("twitter live-search schedule offsets must strictly increase and be at most 30 minutes")
		}
	}
	if minutes[len(minutes)-1] < 15 {
		return fmt.Errorf("twitter live-search schedule must end at or after 15 minutes")
	}
	return nil
}

// ScheduledTwitterLivePolicy owns its offsets and leaves legacy geometry invalid to older readers.
func ScheduledTwitterLivePolicy(minutes []int, interval, timeout time.Duration) (TwitterLivePolicy, error) {
	p := DefaultTwitterLivePolicy(interval, timeout)
	p.Cadence, p.CollectionDuration, p.CatchupDelay = 0, 0, 0
	p.ScheduleMinutes = slices.Clone(minutes)
	p.RetryCooldown = time.Minute
	return p, p.Validate()
}

// Equal compares durable policy values rather than backing-array or pointer identity.
func (p TwitterLivePolicy) Equal(other TwitterLivePolicy) bool {
	return p.Provider == other.Provider && p.Cadence == other.Cadence && p.CollectionDuration == other.CollectionDuration &&
		p.Overlap == other.Overlap && p.CatchupDelay == other.CatchupDelay && p.Grace == other.Grace &&
		p.RequestTimeout == other.RequestTimeout && p.RequestInterval == other.RequestInterval &&
		p.MaxRequests == other.MaxRequests && p.MaxUnavailableAttempts == other.MaxUnavailableAttempts &&
		p.MaxPages == other.MaxPages && p.MaxPageAttempts == other.MaxPageAttempts &&
		p.RetryCooldown == other.RetryCooldown && p.GuardedFinalCutoff == other.GuardedFinalCutoff &&
		p.ESPNFinalCutoff == other.ESPNFinalCutoff &&
		(p.ScheduleMinutes == nil) == (other.ScheduleMinutes == nil) &&
		slices.Equal(p.ScheduleMinutes, other.ScheduleMinutes)
}

// SupportsGuardedFinalCutoff limits the optimization to the vendor and cadence measured together.
func (p TwitterLivePolicy) SupportsGuardedFinalCutoff() bool {
	return p.Provider.Effective() == TwitterProviderIO && slices.Equal(p.ScheduleMinutes, []int{0, 1, 2, 4, 6, 9, 12, 16, 20})
}

// Clone prevents mutable configuration or checkpoint copies from changing a pinned schedule.
func (p TwitterLivePolicy) Clone() TwitterLivePolicy {
	p.ScheduleMinutes = slices.Clone(p.ScheduleMinutes)
	return p
}

// searchOffsets preserves the exact legacy interpretation when no explicit schedule was recorded.
func (p TwitterLivePolicy) searchOffsets() []time.Duration {
	if p.ScheduleMinutes != nil {
		offsets := make([]time.Duration, len(p.ScheduleMinutes))
		for i, minutes := range p.ScheduleMinutes {
			offsets[i] = time.Duration(minutes) * time.Minute
		}
		return offsets
	}
	offsets := make([]time.Duration, 0, int(p.CollectionDuration/p.Cadence)+2)
	for offset := time.Duration(0); offset <= p.CollectionDuration; offset += p.Cadence {
		offsets = append(offsets, offset)
	}
	return append(offsets, p.CollectionDuration+p.CatchupDelay)
}

// retryCooldown keeps old retry semantics without interpreting irregular search gaps as failure delays.
func (p TwitterLivePolicy) retryCooldown() time.Duration {
	if p.ScheduleMinutes != nil {
		return p.RetryCooldown
	}
	return p.Cadence
}
