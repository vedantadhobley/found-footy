// Observation activity contracts keep durable exact-media work separate from each event's verdict.
package vision

import (
	"time"

	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	dvision "github.com/vedantadhobley/found-footy/internal/domain/vision"
)

// ObserveClipInput carries one owned candidate and either new preparation or an exact durable binding.
type ObserveClipInput struct {
	Validate   ValidateClipInput
	Evidence   discoverycontract.CandidateEvidence
	WorkflowID string
	Binding    *dvision.ObservationBinding
	Policy     dvision.ObservationPolicy
	Clip       dvision.ObservationClip
}

// ObserveClipOutput returns finished evaluation or a durable wait without occupying an activity slot.
type ObserveClipOutput struct {
	Validation *ValidateClipOutput
	Binding    *dvision.ObservationBinding
	NotBefore  time.Time
	Retry      bool
}

// ReadClipObservationInput preserves the caller's own context during a shared observation wait.
type ReadClipObservationInput = ObserveClipInput
