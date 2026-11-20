// Validation rejects incoherent normalized observations without turning structural validity into write authority.
package football

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// ErrInvalidObservation supports typed classification without matching error prose.
var ErrInvalidObservation = errors.New("football: invalid observation")

// Validate checks match facts without claiming incident inventory completeness.
func (m Match) Validate() error {
	if err := validateMatch(m); err != nil {
		return fmt.Errorf("%w: %s", ErrInvalidObservation, err)
	}
	return nil
}

// Validate checks ownership, nullable values and explicit collection semantics.
// A successful result does not prove a current, ordered or absence-safe sample.
func (o Observation) Validate() error {
	if err := validateMatch(o.Match); err != nil {
		return fmt.Errorf("%w: %s", ErrInvalidObservation, err)
	}
	if err := validateInventory(o.Match, o.Inventory); err != nil {
		return fmt.Errorf("%w: %s", ErrInvalidObservation, err)
	}
	return nil
}

// validateMatch permits unknown football facts while enforcing source participant ownership.
func validateMatch(m Match) error {
	if !validMatchRef(m.Ref) || !validID(string(m.Home.ID)) || !validID(string(m.Away.ID)) || m.Home.ID == m.Away.ID || !validID(string(m.Competition.ID)) || m.Kickoff.IsZero() {
		return errors.New("invalid match identity")
	}
	switch m.Phase {
	case PhaseUnknown, PhaseScheduled, PhasePlaying, PhaseInterval, PhaseShootout, PhaseFinished, PhasePostponed, PhaseSuspended, PhaseInterrupted, PhaseCancelled, PhaseAbandoned, PhaseAwarded:
	default:
		return errors.New("unknown phase enum")
	}
	switch m.FinalStage {
	case FinalStageUnknown:
	case FinalStageRegulation, FinalStageExtraTime, FinalStagePenalties:
		if m.Phase != PhaseFinished {
			return errors.New("final stage outside finished phase")
		}
	default:
		return errors.New("unknown final stage enum")
	}
	if err := validateClock(m.Clock); err != nil {
		return err
	}
	if !validScore(m.Score) || !validScore(m.Shootout) || (m.Competition.Season != nil && *m.Competition.Season <= 0) {
		return errors.New("invalid score or season")
	}
	if m.ReportedWinner != "" && m.ReportedWinner != m.Home.ID && m.ReportedWinner != m.Away.ID {
		return errors.New("reported winner outside match")
	}
	for _, text := range []string{m.Home.Name, m.Away.Name, m.Competition.Name, m.Competition.Slug, m.Competition.Round, m.Competition.Country} {
		if !validText(text) {
			return errors.New("invalid match display metadata")
		}
	}
	return nil
}

// validateInventory never converts an omitted collection into complete empty evidence.
func validateInventory(m Match, inventory IncidentInventory) error {
	switch inventory.State {
	case InventoryComplete:
		if inventory.Incidents == nil {
			return errors.New("complete incident collection missing")
		}
	case InventoryPartial:
	case InventoryUnavailable:
		if len(inventory.Incidents) != 0 {
			return errors.New("unavailable inventory contains cached incidents")
		}
	default:
		return errors.New("unknown inventory state")
	}
	seen := make(map[PlayID]struct{}, len(inventory.Incidents))
	for _, incident := range inventory.Incidents {
		if err := validateIncident(m, incident); err != nil {
			return err
		}
		if incident.Ref.PlayID != "" {
			if _, exists := seen[incident.Ref.PlayID]; exists {
				return errors.New("duplicate source play ID")
			}
			seen[incident.Ref.PlayID] = struct{}{}
		}
		if inventory.State == InventoryComplete && incident.State != IncidentWithdrawn && (incident.Kind == KindUnknown || (incident.Kind != KindOther && incident.Scope == ScopeUnknown)) {
			return errors.New("unresolved incident cannot prove complete inventory")
		}
		if inventory.State == InventoryComplete && incident.State == IncidentConfirmed && incident.Kind != KindOther && incident.TeamID == "" {
			return errors.New("confirmed incident has no affected team")
		}
	}
	return nil
}

// validateIncident allows sparse explicit withdrawals but rejects foreign match/side references.
func validateIncident(m Match, i Incident) error {
	if i.Ref.Match != m.Ref || (i.Ref.PlayID == "" && m.Ref.Source == SourceESPN) || (i.Ref.PlayID != "" && !validID(string(i.Ref.PlayID))) {
		return errors.New("invalid incident occurrence ownership")
	}
	if i.State != IncidentProvisional && i.State != IncidentConfirmed && i.State != IncidentWithdrawn {
		return errors.New("unknown incident lifecycle")
	}
	if i.Kind != KindUnknown && i.Kind != KindGoal && i.Kind != KindDismissal && i.Kind != KindMissedPenalty && i.Kind != KindOther {
		return errors.New("unknown incident kind enum")
	}
	if i.Scope != ScopeUnknown && i.Scope != ScopeMatch && i.Scope != ScopeShootout {
		return errors.New("unknown incident scope enum")
	}
	if (i.Scope == ScopeMatch && i.Clock.Period == PeriodShootout) || (i.Scope == ScopeShootout && i.Clock.Period != PeriodUnknown && i.Clock.Period != PeriodShootout) {
		return errors.New("incident scope and period disagree")
	}
	if i.TeamID != "" && i.TeamID != m.Home.ID && i.TeamID != m.Away.ID {
		return errors.New("incident team outside match")
	}
	if i.GoalType != GoalUnspecified && i.GoalType != GoalNormal && i.GoalType != GoalPenalty && i.GoalType != GoalOwn {
		return errors.New("unknown goal subtype")
	}
	if i.DismissalType != DismissalUnspecified && i.DismissalType != DismissalSecondYellow {
		return errors.New("unknown dismissal subtype")
	}
	if (i.Kind != KindGoal && i.GoalType != GoalUnspecified) || (i.Kind != KindDismissal && i.DismissalType != DismissalUnspecified) {
		return errors.New("incident subtype belongs to another kind")
	}
	if !validActor(i.Actor) || !validActor(i.Assist) || !validText(i.RawType) {
		return errors.New("invalid incident attribution")
	}
	if !validScore(i.ScoreAfter) || (i.SourceOrder != nil && *i.SourceOrder < 0) {
		return errors.New("invalid incident score context or source order")
	}
	return validateClock(i.Clock)
}

// Validate applies the same canonical clock rules to source observations and stored events.
func (c Clock) Validate() error {
	if err := validateClock(c); err != nil {
		return fmt.Errorf("%w: %s", ErrInvalidObservation, err)
	}
	return nil
}

// validateClock keeps unknown and zero distinct and never derives period from elapsed time.
func validateClock(c Clock) error {
	if c.Period != PeriodUnknown && c.Period != PeriodFirstHalf && c.Period != PeriodSecondHalf && c.Period != PeriodExtraFirst && c.Period != PeriodExtraSecond && c.Period != PeriodShootout {
		return errors.New("unknown period enum")
	}
	if (c.Minute != nil && *c.Minute < 0) || (c.Extra != nil && (*c.Extra < 0 || c.Minute == nil)) {
		return errors.New("negative clock or added time without base minute")
	}
	if c.Extra != nil && *c.Extra > 0 && c.Period != PeriodUnknown {
		end := map[Period]int{PeriodFirstHalf: 45, PeriodSecondHalf: 90, PeriodExtraFirst: 105, PeriodExtraSecond: 120}
		if boundary, ok := end[c.Period]; !ok || *c.Minute != boundary {
			return errors.New("added time disagrees with normalized period boundary")
		}
	}
	return nil
}

// validMatchRef accepts the two migration sources without a dynamic registry.
func validMatchRef(ref MatchRef) bool {
	return (ref.Source == SourceESPN || ref.Source == SourceAPIFootball) && validID(string(ref.ID))
}

// validID preserves opaque source values while rejecting absent or unsafe identity tokens.
func validID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	return !strings.ContainsFunc(id, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
}

// validText bounds diagnostic/display fields without treating a missing name as a fake identity.
func validText(value string) bool {
	return len(value) <= 256 && !strings.ContainsFunc(value, unicode.IsControl)
}

// validActor permits name-only or ID-only attribution; association need not equal the beneficiary.
func validActor(a *Actor) bool {
	return a == nil || ((a.ID == "" || validID(string(a.ID))) && (a.TeamID == "" || validID(string(a.TeamID))) && validText(a.Name))
}

// validScore keeps unknown sides valid without accepting negative reported values.
func validScore(s Score) bool {
	return (s.Home == nil || *s.Home >= 0) && (s.Away == nil || *s.Away >= 0)
}
