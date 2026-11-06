// Incident comparison describes source changes without allocating application generations or mutating history.
package football

import (
	"errors"
	"reflect"
	"strings"
)

// ErrDifferentOccurrence forbids clock/name guessing or matching two legacy missing IDs.
var ErrDifferentOccurrence = errors.New("football: incident occurrence not proven identical")

// ActorChange distinguishes identification refinement, real replacement and insufficient evidence.
type ActorChange string

const (
	ActorUnchanged   ActorChange = "unchanged"
	ActorRefined     ActorChange = "refined"
	ActorReplaced    ActorChange = "replaced"
	ActorAmbiguous   ActorChange = "ambiguous"
	ActorUnavailable ActorChange = "unavailable"
)

// IncidentChange preserves simultaneous lifecycle and semantic changes.
// MetadataChanged covers every non-lifecycle fact delta, including enrichment
// or evidence loss; it can also be true alongside SemanticChanged.
// It does not authorize retirement, revival, field clearing or another search.
type IncidentChange struct {
	LifecycleChanged bool
	Actor            ActorChange
	SemanticChanged  bool
	MetadataChanged  bool
}

// CompareIncident requires a proven same source match/play. Sparse withdrawals
// expose missing metadata without pretending that the scorer was replaced.
func CompareIncident(before, after Incident) (IncidentChange, error) {
	if !validMatchRef(before.Ref.Match) || before.Ref != after.Ref || !validID(string(before.Ref.PlayID)) {
		return IncidentChange{}, ErrDifferentOccurrence
	}
	actor := compareActor(before.Actor, after.Actor)
	return IncidentChange{
		LifecycleChanged: before.State != after.State,
		Actor:            actor,
		SemanticChanged: actor == ActorReplaced ||
			(before.Kind != KindUnknown && after.Kind != KindUnknown && before.Kind != after.Kind) ||
			(before.Scope != ScopeUnknown && after.Scope != ScopeUnknown && before.Scope != after.Scope) ||
			(before.TeamID != "" && after.TeamID != "" && before.TeamID != after.TeamID),
		MetadataChanged: before.Kind != after.Kind || before.Scope != after.Scope || before.TeamID != after.TeamID ||
			!reflect.DeepEqual(before.Actor, after.Actor) || !reflect.DeepEqual(before.Assist, after.Assist) ||
			!reflect.DeepEqual(before.Clock, after.Clock) || before.GoalType != after.GoalType ||
			before.DismissalType != after.DismissalType || before.RawType != after.RawType ||
			!reflect.DeepEqual(before.SourceOrder, after.SourceOrder) || !reflect.DeepEqual(before.ScoreAfter, after.ScoreAfter),
	}, nil
}

// compareActor never equates a name-only identity change with a proven spelling correction.
func compareActor(before, after *Actor) ActorChange {
	if reflect.DeepEqual(before, after) {
		return ActorUnchanged
	}
	if before == nil || (before.ID == "" && strings.TrimSpace(before.Name) == "") {
		if after == nil || (after.ID == "" && strings.TrimSpace(after.Name) == "") {
			return ActorUnchanged
		}
		return ActorRefined
	}
	if after == nil || (after.ID == "" && strings.TrimSpace(after.Name) == "") {
		return ActorUnavailable
	}
	if before.ID != "" && after.ID != "" {
		if before.ID != after.ID {
			return ActorReplaced
		}
		if before.Searchable() && !after.Searchable() {
			return ActorUnavailable
		}
		return ActorRefined
	}
	if strings.EqualFold(strings.TrimSpace(before.Name), strings.TrimSpace(after.Name)) {
		if before.ID != "" && after.ID == "" {
			return ActorUnavailable
		}
		return ActorRefined
	}
	return ActorAmbiguous
}
