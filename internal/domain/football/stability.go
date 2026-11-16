// Incident stability retains bounded source episodes so coalesced owner reads cannot overlook a contradiction.
package football

import (
	"errors"
	"strings"
	"time"
)

// ErrInvalidStability rejects malformed, foreign or backward-time evidence before a timer can earn credit.
var ErrInvalidStability = errors.New("football: invalid incident stability evidence")

// IncidentEvidenceState separates positive presence from three distinct destructive source facts.
type IncidentEvidenceState string

const (
	EvidencePresent      IncidentEvidenceState = "present"
	EvidenceWithdrawn    IncidentEvidenceState = "withdrawn"
	EvidenceOmitted      IncidentEvidenceState = "omitted"
	EvidenceReclassified IncidentEvidenceState = "reclassified"
	EvidenceUncertain    IncidentEvidenceState = "uncertain"
)

// IncidentEvidence is one latest-only source episode, not a packet journal or
// canonical generation. Since is earned only under qualifying current evidence.
// Incident retains positive tracked facts across uncertainty or withdrawal;
// those retained facts never authorize a timer while State is uncertain.
type IncidentEvidence struct {
	Ref      OccurrenceRef         `json:"ref"`
	Incident *Incident             `json:"incident"`
	State    IncidentEvidenceState `json:"state"`
	// FirstSeenAt is local receipt of the current positive/search-context
	// candidate, not its provider clock or its later confirmation time. Trusted
	// negative evidence ends that candidate while retaining diagnostic Incident.
	FirstSeenAt *time.Time `json:"first_seen_at"`
	Since       *time.Time `json:"since"`
	// DestructiveSince qualifies a positive candidate for replacing a live
	// generation. Ordinary positive confirmation need not wait for this policy.
	DestructiveSince *time.Time `json:"destructive_since"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// IncidentEvidenceInput supplies one ordered acquisition observation and explicit
// semantic permissions. A quiet control message must reuse its retained source
// snapshot; Incident=nil means the play is absent from this supplied inventory.
// OmissionAllowed is the caller's same-snapshot score/completeness protection;
// DestructiveAllowed gates all negative timer credit independently of readiness.
type IncidentEvidenceInput struct {
	Match              Match
	Incident           *Incident
	Inventory          InventoryState
	Ready              bool
	ContinuityChanged  bool
	DestructiveAllowed bool
	OmissionAllowed    bool
	At                 time.Time
}

// Trackable describes supported incident meaning, not actor availability,
// source confirmation, transport health or permission to create/search an event.
func (i Incident) Trackable() bool {
	switch i.Kind {
	case KindGoal, KindMissedPenalty:
		return i.Scope == ScopeMatch
	case KindDismissal:
		return i.Scope == ScopeMatch || i.Scope == ScopeShootout
	default:
		return false
	}
}

// AdvanceIncidentEvidence must run for every accepted source delivery, before
// coalescing owner notifications. It resets positive/removal credit on a relevant
// contradiction, policy hold or coverage gap while preserving proven facts.
// It has no local clock, persistence, generation allocator or external effects.
func AdvanceIncidentEvidence(previous IncidentEvidence, ref OccurrenceRef, in IncidentEvidenceInput) (IncidentEvidence, error) {
	if !ref.Valid() || ref.Match.Source != SourceESPN || in.Match.Ref != ref.Match || in.At.IsZero() ||
		(in.Inventory != InventoryComplete && in.Inventory != InventoryPartial && in.Inventory != InventoryUnavailable) {
		return IncidentEvidence{}, ErrInvalidStability
	}
	if err := in.Match.Validate(); err != nil {
		return IncidentEvidence{}, err
	}
	if previous.State != "" {
		if previous.Ref != ref || previous.Validate() != nil || in.At.Before(previous.UpdatedAt) {
			return IncidentEvidence{}, ErrInvalidStability
		}
		if previous.Incident != nil && validateIncident(in.Match, *previous.Incident) != nil {
			return IncidentEvidence{}, ErrInvalidStability
		}
	} else if previous.Ref != (OccurrenceRef{}) || previous.Incident != nil || previous.FirstSeenAt != nil || previous.Since != nil || previous.DestructiveSince != nil || !previous.UpdatedAt.IsZero() {
		return IncidentEvidence{}, ErrInvalidStability
	}
	if in.Incident != nil && (in.Incident.Ref != ref || in.Inventory == InventoryUnavailable || validateIncident(in.Match, *in.Incident) != nil) {
		return IncidentEvidence{}, ErrInvalidStability
	}
	at := in.At.UTC()
	next := IncidentEvidence{Ref: ref, Incident: cloneStabilityIncident(previous.Incident), State: EvidenceUncertain,
		FirstSeenAt: cloneStabilityTime(previous.FirstSeenAt), UpdatedAt: at}
	// Older negative envelopes retained a cutoff. Do not carry that retired
	// candidate into an uncertainty gap before the same play returns.
	if previous.State == EvidenceOmitted || previous.State == EvidenceWithdrawn || previous.State == EvidenceReclassified {
		next.FirstSeenAt = nil
	}
	if !in.Ready {
		// A catching-up checkpoint can establish the first local sighting of
		// typed positive facts, but it cannot earn confirmation time or create
		// a canonical event until current source readiness is established.
		if i := in.Incident; i != nil && i.State != IncidentWithdrawn && i.Trackable() && validID(string(i.TeamID)) &&
			(previous.Incident == nil || !previous.Incident.Actor.Searchable() || i.Actor.Searchable()) {
			setStabilityCandidate(previous, &next, i, at)
		}
		return next, nil
	}
	if in.Incident == nil {
		if in.Inventory == InventoryComplete && in.DestructiveAllowed && in.OmissionAllowed {
			next.State = EvidenceOmitted
			next.FirstSeenAt = nil
			next.Since = evidenceEpisodeSince(previous, next.State, in.ContinuityChanged, at)
		}
		return next, nil
	}
	i := *in.Incident
	if i.State == IncidentWithdrawn {
		if in.DestructiveAllowed {
			next.State = EvidenceWithdrawn
			next.FirstSeenAt = nil
			next.Since = evidenceEpisodeSince(previous, next.State, in.ContinuityChanged, at)
		}
		return next, nil
	}
	if i.State == IncidentProvisional {
		if i.Trackable() && validID(string(i.TeamID)) &&
			(previous.Incident == nil || !previous.Incident.Actor.Searchable() || i.Actor.Searchable()) {
			setStabilityCandidate(previous, &next, &i, at)
		}
		return next, nil
	}
	if confidentlyUntracked(i) {
		if in.DestructiveAllowed {
			next.State = EvidenceReclassified
			next.FirstSeenAt = nil
			next.Since = evidenceEpisodeSince(previous, next.State, in.ContinuityChanged, at)
		}
		return next, nil
	}
	if !i.Trackable() || !validID(string(i.TeamID)) {
		return next, nil
	}
	// Losing a previously usable name does not authorize replacing it with an
	// anonymous actor. A genuinely unidentified first observation remains valid
	// detected evidence but cannot acquire positive search credit.
	if previous.Incident != nil && previous.Incident.Actor.Searchable() && !i.Actor.Searchable() {
		return next, nil
	}
	setStabilityCandidate(previous, &next, &i, at)
	next.State = EvidencePresent
	if next.Incident.HasSearchInputs() {
		continuous := previous.State == EvidencePresent && previous.Since != nil && previous.Incident != nil &&
			!in.ContinuityChanged && !stabilitySemanticChanged(*previous.Incident, *next.Incident)
		if continuous {
			next.Since = cloneStabilityTime(previous.Since)
		} else {
			next.Since = &at
		}
		if in.DestructiveAllowed {
			if continuous && previous.DestructiveSince != nil {
				next.DestructiveSince = cloneStabilityTime(previous.DestructiveSince)
			} else {
				next.DestructiveSince = &at
			}
		}
	}
	return next, nil
}

// Validate checks the serializable episode shape without claiming source
// freshness, fixture ownership or current semantic permission.
func (e IncidentEvidence) Validate() error {
	if !e.Ref.Valid() || e.Ref.Match.Source != SourceESPN || e.UpdatedAt.IsZero() ||
		(e.Since != nil && (e.Since.IsZero() || e.Since.After(e.UpdatedAt))) ||
		(e.FirstSeenAt != nil && (e.FirstSeenAt.IsZero() || e.FirstSeenAt.After(e.UpdatedAt))) ||
		(e.FirstSeenAt != nil && e.Since != nil && e.Since.Before(*e.FirstSeenAt)) ||
		(e.DestructiveSince != nil && (e.State != EvidencePresent || e.Since == nil || e.DestructiveSince.IsZero() ||
			e.DestructiveSince.After(e.UpdatedAt) || e.DestructiveSince.Before(*e.Since))) ||
		(e.FirstSeenAt != nil && e.Incident == nil) {
		return ErrInvalidStability
	}
	if e.Incident != nil {
		i := e.Incident
		if !validStabilityIncident(i, e.Ref) {
			return ErrInvalidStability
		}
	}
	switch e.State {
	case EvidencePresent:
		if e.Incident == nil || e.FirstSeenAt == nil || e.Incident.State != IncidentConfirmed || ((e.Since != nil) != e.Incident.HasSearchInputs()) {
			return ErrInvalidStability
		}
	case EvidenceWithdrawn, EvidenceOmitted, EvidenceReclassified:
		if e.Since == nil {
			return ErrInvalidStability
		}
	case EvidenceUncertain:
		if e.Since != nil {
			return ErrInvalidStability
		}
	default:
		return ErrInvalidStability
	}
	return nil
}

// validStabilityIncident bounds retained positive facts without guessing their
// membership in a match; the reducer separately validates against the real Match.
func validStabilityIncident(i *Incident, ref OccurrenceRef) bool {
	if i == nil || i.Ref != ref || (i.State != IncidentConfirmed && i.State != IncidentProvisional) || !i.Trackable() || !validID(string(i.TeamID)) ||
		!validActor(i.Actor) || !validActor(i.Assist) || validateClock(i.Clock) != nil ||
		!validScore(i.ScoreAfter) || (i.SourceOrder != nil && *i.SourceOrder < 0) || !validText(i.RawType) {
		return false
	}
	if i.GoalType != GoalUnspecified && i.GoalType != GoalNormal && i.GoalType != GoalPenalty && i.GoalType != GoalOwn {
		return false
	}
	if i.DismissalType != DismissalUnspecified && i.DismissalType != DismissalSecondYellow {
		return false
	}
	if i.Scope == ScopeMatch && i.Clock.Period == PeriodShootout {
		return false
	}
	if i.Scope == ScopeShootout && i.Clock.Period != PeriodUnknown && i.Clock.Period != PeriodShootout {
		return false
	}
	return (i.Kind == KindGoal || i.GoalType == GoalUnspecified) && (i.Kind == KindDismissal || i.DismissalType == DismissalUnspecified)
}

// setStabilityCandidate preserves the first local sighting across metadata or
// source confirmation changes, but resets it for a genuine new search context.
func setStabilityCandidate(previous IncidentEvidence, next *IncidentEvidence, incoming *Incident, at time.Time) {
	next.Incident = cloneStabilityIncident(incoming)
	retainActorIdentity(previous.Incident, next.Incident)
	newCandidate := previous.Incident == nil || previous.FirstSeenAt == nil || previous.State == EvidenceWithdrawn || previous.State == EvidenceOmitted ||
		previous.State == EvidenceReclassified || stabilitySemanticChanged(*previous.Incident, *next.Incident)
	if newCandidate {
		next.FirstSeenAt = &at
	}
}

// evidenceEpisodeSince preserves credit only for the same uninterrupted negative cause.
func evidenceEpisodeSince(previous IncidentEvidence, state IncidentEvidenceState, reset bool, at time.Time) *time.Time {
	if !reset && previous.State == state && previous.Since != nil {
		return cloneStabilityTime(previous.Since)
	}
	return &at
}

// confidentlyUntracked requires explicit known meaning, never an unsupported type or unknown scope.
func confidentlyUntracked(i Incident) bool {
	return i.Kind == KindOther || ((i.Kind == KindGoal || i.Kind == KindMissedPenalty) && i.Scope == ScopeShootout)
}

// stabilitySemanticChanged treats ambiguous changed names as fresh search
// context, not guessed same-person enrichment or a different source occurrence.
func stabilitySemanticChanged(before, after Incident) bool {
	change, err := CompareIncident(before, after)
	return err != nil || change.SemanticChanged || change.Actor == ActorAmbiguous
}

// retainActorIdentity keeps an omitted source ID only when current name evidence
// still agrees. It never copies a prior ID onto a changed name-only actor.
func retainActorIdentity(previous, next *Incident) {
	if previous == nil || previous.Actor == nil || next.Actor == nil || next.Actor.ID != "" ||
		!strings.EqualFold(strings.TrimSpace(previous.Actor.Name), strings.TrimSpace(next.Actor.Name)) {
		return
	}
	next.Actor.ID = previous.Actor.ID
	if next.Actor.TeamID == "" {
		next.Actor.TeamID = previous.Actor.TeamID
	}
}

// cloneStabilityTime prevents reducer outputs from aliasing input episode state.
func cloneStabilityTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copy := value.UTC()
	return &copy
}

// cloneStabilityIncident owns every nullable mutable fact without retaining caller pointers.
func cloneStabilityIncident(value *Incident) *Incident {
	if value == nil {
		return nil
	}
	copy := *value
	if value.Actor != nil {
		actor := *value.Actor
		copy.Actor = &actor
	}
	if value.Assist != nil {
		assist := *value.Assist
		copy.Assist = &assist
	}
	copy.Clock.Minute, copy.Clock.Extra = cloneStabilityInt(value.Clock.Minute), cloneStabilityInt(value.Clock.Extra)
	copy.SourceOrder = cloneStabilityInt(value.SourceOrder)
	copy.ScoreAfter = Score{Home: cloneStabilityInt(value.ScoreAfter.Home), Away: cloneStabilityInt(value.ScoreAfter.Away)}
	return &copy
}

// cloneStabilityInt preserves unknown versus known zero without aliasing source facts.
func cloneStabilityInt(value *int) *int {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}
