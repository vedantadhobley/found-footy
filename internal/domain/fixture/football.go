// Native match projection keeps source identities outside canonical fixtures and reuses existing result/lifecycle policy.
package fixture

import (
	"fmt"
	"math"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"
)

// FromFootballMatch builds an initial ESPN fixture after explicit canonical ID
// resolution. It does not transfer authority or reconcile an existing fixture.
// The stored status codes retain the public compatibility vocabulary; no fake
// API-Football wire response or provider-ID conversion is involved.
func FromFootballMatch(id int64, match football.Match, homeID, awayID, competitionID, priority int, observedAt time.Time, activationWindow time.Duration) (*Fixture, error) {
	if err := (football.FixtureImport{Match: match, CompetitionPriority: priority, ObservedAt: observedAt, ActivationWindow: activationWindow}).Validate(); err != nil {
		return nil, err
	}
	if id < 1 || homeID < 1 || awayID < 1 || homeID == awayID || competitionID < 1 || priority < 1 ||
		homeID > math.MaxInt32 || awayID > math.MaxInt32 || competitionID > math.MaxInt32 {
		return nil, fmt.Errorf("%w: incomplete native fixture import", football.ErrSourceConflict)
	}
	status, err := footballStatus(match)
	if err != nil {
		return nil, err
	}
	at := observedAt.UTC()
	f := New(id, status, match.Kickoff.UTC(), Team{ID: homeID, Name: match.Home.Name}, Team{ID: awayID, Name: match.Away.Name},
		League{ID: competitionID, Name: match.Competition.Name, Season: *match.Competition.Season, Priority: priority, Round: match.Competition.Round, Country: match.Competition.Country})
	f.OriginSource = football.SourceESPN
	f.CreatedAt, f.UpdatedAt = at, at
	f.LastPolledAt = &at
	f.APIElapsed, f.APIExtra = cloneInt(match.Clock.Minute), cloneInt(match.Clock.Extra)
	f.HomeScore, f.AwayScore = cloneInt(match.Score.Home), cloneInt(match.Score.Away)
	f.UpdatePenalty(match.Shootout.Home, match.Shootout.Away)
	var homeWinner, awayWinner *bool
	if match.ReportedWinner != "" {
		home, away := match.ReportedWinner == match.Home.ID, match.ReportedWinner == match.Away.ID
		homeWinner, awayWinner = &home, &away
	}
	f.UpdateResult(homeWinner, awayWinner)
	switch {
	case f.APIStatus.Terminal():
		// Fresh historical terminal imports retain the established direct-complete
		// path. This is not completion policy for an already-tracked live match.
		if err := f.Activate(f.Kickoff); err != nil {
			return nil, err
		}
		if err := f.Complete(at); err != nil {
			return nil, err
		}
	case football.MatchProvesPlay(match) ||
		match.Phase == football.PhaseSuspended || match.Phase == football.PhaseInterrupted ||
		(football.FeedPolicy{At: at, ActivationWindow: activationWindow, UnstartedGrace: football.DefaultUnstartedGrace}).UnstartedDue(f.Kickoff):
		if err := f.Activate(at); err != nil {
			return nil, err
		}
	}
	return f, f.ValidateInvariants()
}

// footballStatus maps known football meaning, never elapsed thresholds, to the
// compatibility display vocabulary. Unknown source phases are not scheduled.
func footballStatus(match football.Match) (APIStatus, error) {
	switch match.Phase {
	case football.PhaseScheduled:
		return APIStatus{Short: apifootball.StatusNotStarted, Long: "Not Started"}, nil
	case football.PhasePlaying:
		switch match.Clock.Period {
		case football.PeriodFirstHalf:
			return APIStatus{Short: apifootball.StatusFirstHalf, Long: "First Half"}, nil
		case football.PeriodSecondHalf:
			return APIStatus{Short: apifootball.StatusSecondHalf, Long: "Second Half"}, nil
		case football.PeriodExtraFirst, football.PeriodExtraSecond:
			return APIStatus{Short: apifootball.StatusExtraTime, Long: "Extra Time"}, nil
		case football.PeriodUnknown:
			return APIStatus{Short: apifootball.StatusLive, Long: "In Play"}, nil
		}
	case football.PhaseInterval:
		if match.Clock.Period == football.PeriodFirstHalf {
			return APIStatus{Short: apifootball.StatusHalftime, Long: "Half Time"}, nil
		}
		return APIStatus{Short: apifootball.StatusBreakTime, Long: "Break Time"}, nil
	case football.PhaseShootout:
		return APIStatus{Short: apifootball.StatusPenaltyPlay, Long: "Penalty Shootout"}, nil
	case football.PhaseFinished:
		switch match.FinalStage {
		case football.FinalStagePenalties:
			return APIStatus{Short: apifootball.StatusPenaltyDone, Long: "After Penalties"}, nil
		case football.FinalStageExtraTime:
			return APIStatus{Short: apifootball.StatusAfterExtra, Long: "After Extra Time"}, nil
		case football.FinalStageRegulation:
			return APIStatus{Short: apifootball.StatusFullTime, Long: "Full Time"}, nil
		}
	case football.PhasePostponed:
		return APIStatus{Short: apifootball.StatusPostponed, Long: "Postponed"}, nil
	case football.PhaseSuspended:
		return APIStatus{Short: apifootball.StatusSuspended, Long: "Suspended"}, nil
	case football.PhaseInterrupted:
		return APIStatus{Short: apifootball.StatusInterrupted, Long: "Interrupted"}, nil
	case football.PhaseCancelled:
		return APIStatus{Short: apifootball.StatusCancelled, Long: "Cancelled"}, nil
	case football.PhaseAbandoned:
		return APIStatus{Short: apifootball.StatusAbandoned, Long: "Abandoned"}, nil
	case football.PhaseAwarded:
		return APIStatus{Short: apifootball.StatusWalkover, Long: "Awarded"}, nil
	}
	return APIStatus{}, fmt.Errorf("%w: unsupported native fixture phase/period", football.ErrSourceConflict)
}
