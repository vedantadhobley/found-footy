// dismissal_observations.go projects only unambiguous duplicate dismissal
// representations without changing provider payloads or event identity rules.
package monitor

import "github.com/vedantadhobley/found-footy/internal/infra/apifootball"

// dismissalObservationKey requires an identified actor and the exact provider
// clock. Nil/zero extra agree; elapsed and stoppage time are not interchangeable.
type dismissalObservationKey struct {
	teamID, playerID, elapsed, extra int
}

type dismissalObservationGroup struct {
	genericCount, combinedCount int
	genericIndex, combinedIndex int
}

// dismissalObservations suppresses a generic red only when exactly one generic
// and one explicit yellow-red represent the same identified actor/team/clock.
// Repeated candidates stay ambiguous. Other event types/details, missing IDs,
// different clocks and comments cannot establish this equivalence. A collapse
// copies the slice in provider order. An explicit row may inherit a missing
// player name from its same-ID companion so coalescing cannot lose attribution.
func dismissalObservations(observed []apifootball.APIFixtureEvent) []apifootball.APIFixtureEvent {
	groups := make(map[dismissalObservationKey]dismissalObservationGroup)
	for index, candidate := range observed {
		if candidate.Type != apifootball.EventTypeCard ||
			(candidate.Detail != apifootball.DetailRedCard && candidate.Detail != apifootball.DetailYellowRedCard) ||
			candidate.Team.ID <= 0 || candidate.Player.ID == nil || *candidate.Player.ID <= 0 ||
			candidate.Time.Elapsed < 0 {
			continue
		}
		extra := 0
		if candidate.Time.Extra != nil {
			extra = *candidate.Time.Extra
		}
		if extra < 0 {
			continue
		}
		key := dismissalObservationKey{candidate.Team.ID, *candidate.Player.ID, candidate.Time.Elapsed, extra}
		group := groups[key]
		if candidate.Detail == apifootball.DetailRedCard {
			group.genericCount++
			group.genericIndex = index
		} else {
			group.combinedCount++
			group.combinedIndex = index
		}
		groups[key] = group
	}
	removed := make(map[int]struct{})
	playerNames := make(map[int]*string)
	for _, group := range groups {
		if group.genericCount == 1 && group.combinedCount == 1 {
			removed[group.genericIndex] = struct{}{}
			if observed[group.combinedIndex].Player.Name == nil {
				playerNames[group.combinedIndex] = observed[group.genericIndex].Player.Name
			}
		}
	}
	if len(removed) == 0 {
		return observed
	}
	projected := make([]apifootball.APIFixtureEvent, 0, len(observed)-len(removed))
	for index, candidate := range observed {
		if _, redundant := removed[index]; !redundant {
			if name, inherited := playerNames[index]; inherited {
				candidate.Player.Name = name
			}
			projected = append(projected, candidate)
		}
	}
	return projected
}
