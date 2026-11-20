// Existing native schedule projections preserve known optional facts without changing fresh-import policy.
package fixture

import (
	"fmt"
	"strings"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// RefreshFootballSchedule projects an eligible existing row after its caller
// verifies source parents, freshness and ownership. Missing optional facts do
// not withdraw known data; explicit values, including zero, replace it. The
// caller still owns tracked-terminal conversion and lifecycle/authority fences.
func RefreshFootballSchedule(current *Fixture, match football.Match, observedAt time.Time, activationWindow time.Duration) (*Fixture, error) {
	if current == nil || (current.State != StateStaging && current.State != StateActive) || current.ValidateInvariants() != nil {
		return nil, fmt.Errorf("%w: invalid existing schedule projection", football.ErrSourceConflict)
	}
	if err := match.Validate(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(match.Home.Name) == "" {
		match.Home.Name = current.Home.Name
	}
	if strings.TrimSpace(match.Away.Name) == "" {
		match.Away.Name = current.Away.Name
	}
	if strings.TrimSpace(match.Competition.Name) == "" {
		match.Competition.Name = current.League.Name
	}
	if match.Competition.Season == nil && current.League.Season > 0 {
		season := current.League.Season
		match.Competition.Season = &season
	}
	if strings.TrimSpace(match.Competition.Round) == "" {
		match.Competition.Round = current.League.Round
	}
	if match.Clock.Minute == nil {
		match.Clock.Minute = current.APIElapsed
	}
	if match.Clock.Extra == nil && match.Clock.Minute != nil && current.APIElapsed != nil && *match.Clock.Minute == *current.APIElapsed {
		match.Clock.Extra = current.APIExtra
		// An explicit new half can reuse the base minute without carrying its
		// predecessor's added time. Advancing the minute already clears extra.
		if match.Clock.Validate() != nil {
			match.Clock.Extra = nil
		}
	}
	if match.Score.Home == nil {
		match.Score.Home = current.HomeScore
	}
	if match.Score.Away == nil {
		match.Score.Away = current.AwayScore
	}
	if match.Shootout.Home == nil {
		match.Shootout.Home = current.HomePenalty
	}
	if match.Shootout.Away == nil {
		match.Shootout.Away = current.AwayPenalty
	}
	next, err := FromFootballMatch(current.ID, match, current.Home.ID, current.Away.ID,
		current.League.ID, current.League.Priority, observedAt, activationWindow)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(next.League.Country) == "" {
		next.League.Country = current.League.Country
	}
	next.OriginSource, next.CreatedAt = current.OriginSource, current.CreatedAt
	next.LastActivityAt = cloneFootballTime(current.LastActivityAt)
	return next, nil
}
