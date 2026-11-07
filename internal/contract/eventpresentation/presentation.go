// Package eventpresentation derives provider-independent event semantics for public consumers.
package eventpresentation

import (
	"sort"

	"github.com/google/uuid"

	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"
)

// Kind is the provider-independent public classification of a tracked event.
type Kind string

const (
	KindGoal          Kind = "goal"
	KindRedCard       Kind = "red_card"
	KindMissedPenalty Kind = "missed_penalty"
	KindOther         Kind = "other"
)

// DismissalType exposes explicit dismissal evidence without requiring a
// consumer to interpret provider details or use an English label as an enum.
type DismissalType string

const (
	DismissalUnspecified  DismissalType = "unspecified"
	DismissalSecondYellow DismissalType = "second_yellow"
)

// TeamSide identifies the event team without asking consumers to compare IDs.
type TeamSide string

const (
	TeamSideHome TeamSide = "home"
	TeamSideAway TeamSide = "away"
)

// State is the complete event lifecycle meaning a public consumer renders.
// It deliberately separates an event that lacks a searchable player identity
// from a known-player event still passing the confirmation debounce.
type State string

const (
	StateUnidentified State = "unidentified"
	StateConfirming   State = "confirming"
	StateSearching    State = "searching"
	StateComplete     State = "complete"
	StateRemoved      State = "removed"
)

// Score is the regulation/extra-time score at one event boundary.
type Score struct {
	Home int `json:"home"`
	Away int `json:"away"`
}

// Presentation contains semantic display inputs without frontend markup.
// Scores are provisional boundaries in the surviving event timeline, independent
// of the provider's aggregate score. Nil means the boundary itself is unknown,
// not merely that separately arriving fixture and event observations disagree.
type Presentation struct {
	Label         string         `json:"label"`
	DismissalType *DismissalType `json:"dismissal_type"` // null for non-dismissals; unspecified is not proof of a straight red
	TeamSide      *TeamSide      `json:"team_side"`
	ScoreBefore   *Score         `json:"score_before"`
	ScoreAfter    *Score         `json:"score_after"`
}

// Projection contains the football presentation that does not depend on the
// asynchronous discovery-completion lookup.
type Projection struct {
	Kind         Kind
	Presentation Presentation
}

// Basic derives the fields that do not require fixture or sibling-event context.
func Basic(e *event.Event) Projection {
	presentation := Presentation{Label: label(e.Type, e.Detail)}
	if e.Type == event.TypeCard {
		dismissal := dismissalType(e.Detail)
		presentation.DismissalType = &dismissal
	}
	return Projection{
		Kind:         kind(e.Type),
		Presentation: presentation,
	}
}

// DeriveState maps internal event/discovery facts to one complete public
// presentation state. Video presence remains an independent axis.
func DeriveState(e *event.Event, discoveryComplete bool) State {
	switch {
	case e.Removed:
		return StateRemoved
	case !e.Player.Searchable():
		return StateUnidentified
	case discoveryComplete:
		return StateComplete
	case e.DownstreamTriggered:
		return StateSearching
	default:
		return StateConfirming
	}
}

// Build derives event team sides and provisional score boundaries for one
// fixture. Input order is irrelevant. Removed goals receive their tentative
// score boundary but never advance the score seen by later surviving events.
func Build(f *fixture.Fixture, events []*event.Event) map[uuid.UUID]Projection {
	ordered := append([]*event.Event(nil), events...)
	sort.SliceStable(ordered, func(i, j int) bool {
		left, right := ordered[i], ordered[j]
		if left.Minute == nil || right.Minute == nil {
			if left.Minute != nil || right.Minute != nil {
				return left.Minute != nil
			}
		} else if *left.Minute != *right.Minute {
			return *left.Minute < *right.Minute
		}
		leftExtra, rightExtra := intValue(left.Extra), intValue(right.Extra)
		if leftExtra != rightExtra {
			return leftExtra < rightExtra
		}
		if !left.FirstSeenAt.Equal(right.FirstSeenAt) {
			return left.FirstSeenAt.Before(right.FirstSeenAt)
		}
		return left.ID.String() < right.ID.String()
	})

	projections := make(map[uuid.UUID]Projection, len(ordered))
	for _, e := range ordered {
		projection := Basic(e)
		projection.Presentation.TeamSide = teamSide(f, e.Team.ID)
		projections[e.ID] = projection
	}

	home, away := 0, 0
	boundaryKnown := true
	for _, e := range ordered {
		// An unclocked surviving goal could precede any known-clock goal.
		// Unknown chronology is not permission to place it at minute zero.
		if e.Type == event.TypeGoal && !e.Removed && e.Minute == nil {
			boundaryKnown = false
		}
	}
	for start := 0; start < len(ordered); {
		end := start + 1
		for end < len(ordered) && sameClock(ordered[start], ordered[end]) {
			end++
		}
		goals := make([]*event.Event, 0, end-start)
		survivingGoals := 0
		for _, e := range ordered[start:end] {
			if e.Type == event.TypeGoal {
				goals = append(goals, e)
				if !e.Removed {
					survivingGoals++
				}
			}
		}

		// The provider array is chronological, but its position is not retained.
		// Multiple surviving goals at one clock have no durable relative
		// order. Suppress their individual boundaries rather than assigning them
		// by observation timestamp or UUID. Their aggregate still advances the
		// baseline used by later, unambiguous goals.
		for _, e := range goals {
			orderedBoundary := survivingGoals == 1 && e.Minute != nil
			if e.Removed {
				// Removed history is tentative and cannot make a surviving
				// same-clock goal ambiguous in a targeted event response.
				orderedBoundary = len(goals) == 1 && e.Minute != nil
			}
			if !boundaryKnown || !orderedBoundary {
				continue
			}
			projection := projections[e.ID]
			if projection.Presentation.TeamSide != nil {
				before := Score{Home: home, Away: away}
				after := before
				if *projection.Presentation.TeamSide == TeamSideHome {
					after.Home++
				} else {
					after.Away++
				}
				projection.Presentation.ScoreBefore = &before
				projection.Presentation.ScoreAfter = &after
				projections[e.ID] = projection
			}
		}
		for _, e := range goals {
			if e.Removed {
				continue
			}
			side := projections[e.ID].Presentation.TeamSide
			if side == nil {
				// Unlike an aggregate-score mismatch, an unassignable surviving
				// goal prevents knowing the score on either side of later goals.
				boundaryKnown = false
				continue
			}
			if *side == TeamSideHome {
				home++
			} else {
				away++
			}
		}
		start = end
	}
	return projections
}

func sameClock(left, right *event.Event) bool {
	if left.Minute == nil || right.Minute == nil {
		return left.Minute == nil && right.Minute == nil
	}
	return *left.Minute == *right.Minute && intValue(left.Extra) == intValue(right.Extra)
}

func kind(t event.Type) Kind {
	switch t {
	case event.TypeGoal:
		return KindGoal
	case event.TypeCard:
		return KindRedCard
	case event.TypeMissedPenalty:
		return KindMissedPenalty
	default:
		return KindOther
	}
}

func label(t event.Type, detail apifootball.APIEventDetail) string {
	switch t {
	case event.TypeCard:
		if dismissalType(detail) == DismissalSecondYellow {
			return "Second Yellow Card"
		}
		return "Red Card"
	case event.TypeMissedPenalty:
		return "Penalty Miss"
	case event.TypeGoal:
		switch detail {
		case apifootball.DetailPenalty:
			return "Penalty Goal"
		case apifootball.DetailOwnGoal:
			return "Own Goal"
		default:
			return "Goal"
		}
	default:
		return "Event"
	}
}

// dismissalType classifies only explicit provider detail. A generic or unknown
// detail remains unspecified, never an inferred direct or second-yellow red.
func dismissalType(detail apifootball.APIEventDetail) DismissalType {
	if detail == apifootball.DetailYellowRedCard {
		return DismissalSecondYellow
	}
	return DismissalUnspecified
}

func teamSide(f *fixture.Fixture, teamID int) *TeamSide {
	var side TeamSide
	switch teamID {
	case f.Home.ID:
		side = TeamSideHome
	case f.Away.ID:
		side = TeamSideAway
	default:
		return nil
	}
	return &side
}

func intValue(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}
