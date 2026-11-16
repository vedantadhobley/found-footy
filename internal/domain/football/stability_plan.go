// Native incident planning separates stable source episodes from canonical generation and effect execution.
package football

import (
	"reflect"
	"time"
)

// IncidentGeneration is the current canonical generation's source facts. A
// removed generation remains history; no plan clears its removed flag or latch.
type IncidentGeneration struct {
	Incident  *Incident
	Triggered bool
	Removed   bool
}

// IncidentTransitionAction names one atomic application operation, not a source packet action.
type IncidentTransitionAction string

const (
	IncidentNoop    IncidentTransitionAction = "none"
	IncidentCreate  IncidentTransitionAction = "create"
	IncidentConfirm IncidentTransitionAction = "confirm"
	IncidentRemove  IncidentTransitionAction = "remove"
	IncidentReplace IncidentTransitionAction = "replace"
	IncidentRefine  IncidentTransitionAction = "refine"
)

// IncidentTransition describes the next operation and any pending deadline.
// Create inserts a fresh detected generation, then the caller replans that
// generation; a past deadline can therefore confirm in the same transaction.
// Replace atomically retires the current generation and creates a confirmed
// successor. Refine never changes UUID or restarts a triggered search.
type IncidentTransition struct {
	Action   IncidentTransitionAction
	Deadline *time.Time
}

// PlanIncidentTransition evaluates a previously persisted ordered episode. The
// caller must recheck current source authority/readiness/policy in its mutation
// transaction; a pure plan is never permission to replay old external effects.
func PlanIncidentTransition(current *IncidentGeneration, evidence IncidentEvidence, now time.Time, confirmationWindow, removalWindow time.Duration) (IncidentTransition, error) {
	out := IncidentTransition{Action: IncidentNoop}
	if evidence.Validate() != nil || now.IsZero() || now.Before(evidence.UpdatedAt) || confirmationWindow <= 0 || removalWindow <= 0 {
		return out, ErrInvalidStability
	}
	if current != nil && (!validStabilityIncident(current.Incident, evidence.Ref) || current.Incident.State != IncidentConfirmed) {
		return out, ErrInvalidStability
	}
	if evidence.State == EvidenceUncertain {
		return out, nil
	}
	if evidence.State != EvidencePresent {
		if current == nil || current.Removed {
			return out, nil
		}
		deadline := evidence.Since.Add(removalWindow)
		if now.Before(deadline) {
			out.Deadline = &deadline
		} else {
			out.Action = IncidentRemove
		}
		return out, nil
	}
	if evidence.Since != nil {
		deadline := evidence.Since.Add(confirmationWindow)
		out.Deadline = &deadline
	}
	if current == nil || current.Removed {
		out.Action = IncidentCreate
		return out, nil
	}
	semantic := stabilitySemanticChanged(*current.Incident, *evidence.Incident)
	if semantic {
		out.Deadline = nil
		if evidence.DestructiveSince != nil {
			deadline := evidence.DestructiveSince.Add(confirmationWindow)
			out.Deadline = &deadline
		}
		if out.Deadline != nil && !now.Before(*out.Deadline) {
			out.Action, out.Deadline = IncidentReplace, nil
		}
		return out, nil
	}
	if !current.Triggered && out.Deadline != nil && !now.Before(*out.Deadline) {
		out.Action, out.Deadline = IncidentConfirm, nil
		return out, nil
	}
	if !reflect.DeepEqual(current.Incident, evidence.Incident) {
		out.Action = IncidentRefine
	}
	if current.Triggered {
		out.Deadline = nil
	}
	return out, nil
}
