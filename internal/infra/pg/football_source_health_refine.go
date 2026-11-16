// Restricted native refinements fill missing metadata without overwriting already accepted facts during source degradation.
package pg

import "github.com/vedantadhobley/found-footy/internal/domain/football"

// positiveNativeRefinement is used only after the native planner proved that
// this is the same generation. Semantic replacements remain separately gated.
func positiveNativeRefinement(accepted, observed football.Incident) football.Incident {
	next := accepted
	if accepted.Clock.Minute == nil {
		clock := observed.Clock
		if clock.Period == football.PeriodUnknown {
			clock.Period = accepted.Clock.Period
		}
		if clock.Validate() == nil {
			next.Clock = clock
		}
	}
	next.Actor = positiveNativeActor(accepted.Actor, observed.Actor)
	next.Assist = positiveNativeActor(accepted.Assist, observed.Assist)
	if next.GoalType == football.GoalUnspecified {
		next.GoalType = observed.GoalType
	}
	if next.DismissalType == football.DismissalUnspecified {
		next.DismissalType = observed.DismissalType
	}
	return next
}

// positiveNativeActor enriches only absent identity/display fields; a missing
// observation cannot clear a known name or overwrite an accepted provider ID.
func positiveNativeActor(accepted, observed *football.Actor) *football.Actor {
	if accepted == nil {
		return observed
	}
	if observed == nil {
		return accepted
	}
	if accepted.ID != "" && observed.ID != "" && accepted.ID != observed.ID {
		return accepted
	}
	if accepted.ID == "" && observed.ID != "" && accepted.Searchable() && accepted.Name != observed.Name {
		return accepted
	}
	if accepted.ID != "" && observed.ID == "" && !accepted.Searchable() {
		return accepted
	}
	next := *accepted
	if next.ID == "" {
		next.ID = observed.ID
	}
	if !next.Searchable() {
		next.Name = observed.Name
	}
	return &next
}
