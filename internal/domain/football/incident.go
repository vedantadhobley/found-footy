// Incident observations separate source occurrence, actor attribution and discovery input completeness.
package football

import "strings"

// OccurrenceRef identifies a source play within its source match. Legacy
// API-Football observations may omit PlayID; that never establishes identity.
type OccurrenceRef struct {
	Match  MatchRef `json:"match"`
	PlayID PlayID   `json:"play_id"`
}

// IncidentState retains explicit source lifecycle evidence, not application debounce state.
type IncidentState string

const (
	IncidentProvisional IncidentState = "provisional"
	IncidentConfirmed   IncidentState = "confirmed"
	IncidentWithdrawn   IncidentState = "withdrawn"
)

// Kind distinguishes tracked football meanings from confidently untracked or unresolved source rows.
type Kind string

const (
	KindUnknown       Kind = ""
	KindGoal          Kind = "goal"
	KindDismissal     Kind = "dismissal"
	KindMissedPenalty Kind = "missed_penalty"
	KindOther         Kind = "other" // Only confidently untracked incidents, never a catch-all decoder fallback.
)

// Scope keeps shootout attempts out of ordinary goal/penalty discovery. A
// dismissal during a shootout remains a tracked disciplinary incident.
type Scope string

const (
	ScopeUnknown  Scope = ""
	ScopeMatch    Scope = "match"
	ScopeShootout Scope = "shootout"
)

// GoalType refines a goal without guessing a subtype from an absent field.
type GoalType string

const (
	GoalUnspecified GoalType = ""
	GoalNormal      GoalType = "normal"
	GoalPenalty     GoalType = "penalty"
	GoalOwn         GoalType = "own"
)

// DismissalType requires explicit evidence; generic red never means a straight red.
type DismissalType string

const (
	DismissalUnspecified  DismissalType = ""
	DismissalSecondYellow DismissalType = "second_yellow"
)

// Actor is source attribution, not an event key. TeamID is optional reported
// association and must never be substituted for the incident's credited team.
type Actor struct {
	ID     PlayerID `json:"id"`
	Name   string   `json:"name"`
	TeamID TeamID   `json:"team_id"`
}

// Searchable reports usable name evidence independently of provider identification.
func (a *Actor) Searchable() bool {
	return a != nil && strings.TrimSpace(a.Name) != "" && validText(a.Name)
}

// Incident records source semantics. TeamID is the credited beneficiary for a
// goal and the affected side for a dismissal or missed penalty. An own-goal
// actor can belong to the opposing team. Clock is ordinal minute/extra, not an
// OCR reading. RawType is a bounded diagnostic label, never dispatch authority.
type Incident struct {
	Ref    OccurrenceRef `json:"ref"`
	State  IncidentState `json:"state"`
	Kind   Kind          `json:"kind"`
	Scope  Scope         `json:"scope"`
	TeamID TeamID        `json:"team_id"`
	Actor  *Actor        `json:"actor"`
	Assist *Actor        `json:"assist"`
	Clock  Clock         `json:"clock"`
	// SourceOrder is a position in this source collection, not durable identity
	// or a claim that source play IDs encode chronology. Outside-list lifecycle
	// markers have no order. ScoreAfter is optional reported score context.
	SourceOrder   *int          `json:"source_order"`
	ScoreAfter    Score         `json:"score_after"`
	GoalType      GoalType      `json:"goal_type"`
	DismissalType DismissalType `json:"dismissal_type"`
	RawType       string        `json:"raw_type"`
}

// HasSearchInputs checks search context independently of clock availability.
// It is not a debounce vote, permission to search, a freshness judgment or a
// replacement for Validate. Missing-clock footage remains eligible for the
// existing unverified validation path; shootout penalty attempts stay excluded.
func (i Incident) HasSearchInputs() bool {
	if i.State != IncidentConfirmed || !validID(string(i.TeamID)) || !validActor(i.Actor) || !i.Actor.Searchable() {
		return false
	}
	switch i.Kind {
	case KindGoal, KindMissedPenalty:
		return i.Scope == ScopeMatch
	case KindDismissal:
		return i.Scope == ScopeMatch || i.Scope == ScopeShootout
	default:
		return false
	}
}

// HasClockTarget reports an explicit, coherent minute/period target. It neither
// gates searching nor changes the OCR evaluator's acceptance rules.
func (i Incident) HasClockTarget() bool {
	return i.Scope == ScopeMatch && i.Clock.Minute != nil && i.Clock.Period != PeriodUnknown && i.Clock.Period != PeriodShootout && validateClock(i.Clock) == nil
}
