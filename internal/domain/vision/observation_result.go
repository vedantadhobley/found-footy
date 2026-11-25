// Successful generic observations retain original inference provenance independently of event verdicts.
package vision

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

const (
	// MaxObservationResultBytes bounds an immutable generic result without retaining model images.
	MaxObservationResultBytes = 32 * 1024
	// MaxObservationFramesBytes bounds raw observations before they enter shared storage.
	MaxObservationFramesBytes = 8 * 1024
)

// ObservationResult is a successful model response, including those rejected by a later event evaluation.
// It deliberately has no expected event clock, accepted verdict, asset identity or support credit.
type ObservationResult struct {
	Version    int                 `json:"version"`
	ID         uuid.UUID           `json:"id"`
	Key        string              `json:"key"`
	Manifest   ObservationManifest `json:"manifest"`
	Frames     []FrameObservation  `json:"frames"`
	ObservedAt time.Time           `json:"observed_at"`
	Model      string              `json:"model"`
	Origin     EvaluationOrigin    `json:"origin"`
	RequestID  string              `json:"request_id"`
}

// Validate refuses partial or misattributed observations while preserving an honestly absent reported model/request ID.
func (r ObservationResult) Validate() error {
	if r.Version != ObservationVersion || r.ID == uuid.Nil || r.ObservedAt.IsZero() {
		return fmt.Errorf("invalid observation result identity or time")
	}
	key, err := r.Manifest.Key()
	if err != nil || r.Key != key {
		return fmt.Errorf("observation result does not describe its exact inputs")
	}
	if err := ValidateObservationFrames(r.Frames); err != nil {
		return err
	}
	if !validObservationOrigin(r.Origin) || r.Model != "" && !observationText(r.Model, 256, false) ||
		!validObservationRequestID(r.RequestID) {
		return fmt.Errorf("invalid observation inference provenance")
	}
	if r.Model != "" && r.Model != r.Manifest.Contract.Model {
		return fmt.Errorf("observation reported model differs from its effective contract")
	}
	return observationJSONBound(r, MaxObservationResultBytes)
}

// ObservationProvenance records whether this event evaluated a real call or reused its generic observations.
type ObservationProvenance struct {
	Observation ObservationResult `json:"observation"`
	Reused      bool              `json:"reused"`
}

// Validate delegates to the original successful observation, never to another event's verdict.
func (p ObservationProvenance) Validate() error { return p.Observation.Validate() }

// ValidateObservationFrames accepts only complete current observations and never a retired normalized period.
func ValidateObservationFrames(frames []FrameObservation) error {
	if len(frames) != 3 {
		return fmt.Errorf("observation requires exactly three complete frames")
	}
	for _, frame := range frames {
		if frame.Period != nil {
			return fmt.Errorf("observation contains a retired normalized period")
		}
		for _, value := range []*string{frame.Clock, frame.PeriodLabel, frame.Added, frame.StoppageClock} {
			if value != nil && (!observationText(*value, 1024, false) && *value != "") {
				return fmt.Errorf("invalid raw observation text")
			}
		}
	}
	return observationJSONBound(frames, MaxObservationFramesBytes)
}

// validObservationOrigin requires the real acknowledged inference attempt, not an invented cache-hit call.
func validObservationOrigin(origin EvaluationOrigin) bool {
	return observationText(origin.WorkflowID, 255, false) && observationText(origin.RunID, 128, false) &&
		observationText(origin.ActivityID, 255, false) && origin.Attempt > 0
}

// validObservationRequestID mirrors public correlation tokens without importing the model adapter.
func validObservationRequestID(value string) bool {
	if len(value) > 128 {
		return false
	}
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.' {
			continue
		}
		return false
	}
	return true
}
