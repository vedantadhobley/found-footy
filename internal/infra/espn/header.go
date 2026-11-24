// Match-header decoding uses explicit home/away and status evidence, never entity order or a live leader.
package espn

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// decodeMatch requires one matching competition and two explicitly oriented sides.
func (d *decoder) decodeMatch() (football.Match, error) {
	var m football.Match
	header, err := asObject(d.root["header"])
	if err != nil {
		return m, err
	}
	id, err := text(header["id"])
	if err != nil || !safeID(id) {
		return m, errors.New("missing match identity")
	}
	m.Ref = football.MatchRef{Source: football.SourceESPN, ID: football.MatchID(id)}
	league, err := asObject(header["league"])
	if err != nil {
		return m, err
	}
	leagueID, err := text(league["id"])
	if err != nil || !safeID(leagueID) {
		return m, errors.New("missing league identity")
	}
	m.Competition.ID = football.CompetitionID(leagueID)
	if m.Competition.Slug, err = text(league["slug"]); err != nil {
		return m, err
	}
	if m.Competition.Name, err = text(league["name"]); err != nil {
		return m, err
	}
	if !absent(header["season"]) {
		season, err := asObject(header["season"])
		if err != nil {
			return m, err
		}
		if m.Competition.Season, err = number(season["year"], false); err != nil {
			return m, err
		}
		m.Competition.Round = decodeSeasonStage(season["name"], m.Competition.Season, m.Competition.Name)
	}
	// groups and season.type cannot establish a fixture's round or season year.
	competition, err := matchingCompetition(header["competitions"], id)
	if err != nil {
		return m, err
	}
	date, err := text(competition["date"])
	if err != nil {
		return m, err
	}
	m.Kickoff, err = time.Parse(time.RFC3339, date)
	if err != nil {
		m.Kickoff, err = time.Parse("2006-01-02T15:04Z07:00", date)
	}
	if err != nil {
		return m, errors.New("invalid kickoff")
	}
	var competitors []json.RawMessage
	if err := json.Unmarshal(competition["competitors"], &competitors); err != nil || len(competitors) != 2 {
		return m, errors.New("invalid competitors")
	}
	seen := map[string]bool{}
	for _, raw := range competitors {
		c, _, err := d.resolve(raw, "competitors")
		if err != nil {
			return m, err
		}
		side, err := text(c["homeAway"])
		if err != nil || (side != "home" && side != "away") || seen[side] {
			return m, errors.New("ambiguous competitor orientation")
		}
		seen[side] = true
		team, teamID, err := d.resolve(c["team"], "teams")
		if err != nil {
			return m, err
		}
		competitorID, err := text(c["id"])
		if err != nil || competitorID != teamID {
			return m, errors.New("competitor identity mismatch")
		}
		name, err := text(team["displayName"])
		if err != nil {
			return m, err
		}
		score, err := number(c["score"], true)
		if err != nil {
			return m, err
		}
		// Explicit shootout totals are supported separately; absence is not 0–0.
		shootout, err := number(c["shootoutScore"], true)
		if err != nil {
			return m, err
		}
		winner, err := boolean(c["winner"])
		if err != nil {
			return m, err
		}
		if winner != nil && *winner {
			if m.ReportedWinner != "" {
				return m, errors.New("multiple reported winners")
			}
			m.ReportedWinner = football.TeamID(teamID)
		}
		participant := football.Team{ID: football.TeamID(teamID), Name: name}
		if side == "home" {
			m.Home = participant
			m.Score.Home = score
			m.Shootout.Home = shootout
		} else {
			m.Away = participant
			m.Score.Away = score
			m.Shootout.Away = shootout
		}
	}
	if absent(competition["status"]) {
		m.Phase = football.PhaseUnknown
		d.add(ReasonPhase, "")
		return m, nil
	}
	status, err := asObject(competition["status"])
	if err != nil {
		return m, err
	}
	var statusType object
	if !absent(status["type"]) {
		statusType, err = asObject(status["type"])
		if err != nil {
			return m, err
		}
	}
	name, err := text(statusType["name"])
	if err != nil {
		return m, err
	}
	m.Phase = decodePhase(name)
	m.FinalStage = decodeFinalStage(name)
	if m.Phase == football.PhaseUnknown {
		d.add(ReasonPhase, "")
	}
	period, err := decodePeriod(status["period"])
	if err != nil {
		d.add(ReasonClock, "")
		period = football.PeriodUnknown
	}
	// A named half is explicit period evidence, but a contradictory numeric
	// period is not silently overridden. No period is derived from the clock.
	namedPeriod := football.PeriodUnknown
	if name == "STATUS_FIRST_HALF" {
		namedPeriod = football.PeriodFirstHalf
	}
	if name == "STATUS_SECOND_HALF" {
		namedPeriod = football.PeriodSecondHalf
	}
	if namedPeriod != football.PeriodUnknown {
		if period == football.PeriodUnknown && absent(status["period"]) {
			period = namedPeriod
		} else if period != namedPeriod {
			period = football.PeriodUnknown
			d.add(ReasonClock, "")
		}
	}
	if period != football.PeriodUnknown && !finalPeriodConsistent(m.FinalStage, period) {
		// Final status remains explicit even when optional clock metadata
		// conflicts. Discard the contradicted period, never invent a new one.
		period = football.PeriodUnknown
		d.add(ReasonClock, "")
	}
	m.Clock = d.clock(status["displayClock"], period, "")
	return m, nil
}

// decodeFinalStage accepts only explicit result names, not period, clock,
// completed flags, score equality or the presence of shootout totals.
func decodeFinalStage(name string) football.FinalStage {
	switch name {
	case "STATUS_FULL_TIME":
		return football.FinalStageRegulation
	case "STATUS_FINAL_AET":
		return football.FinalStageExtraTime
	case "STATUS_FINAL_PEN":
		return football.FinalStagePenalties
	default:
		return football.FinalStageUnknown
	}
}

// finalPeriodConsistent detects contradictory clock evidence without requiring
// a clock period to establish the separately reported final-result stage.
func finalPeriodConsistent(stage football.FinalStage, period football.Period) bool {
	switch stage {
	case football.FinalStageRegulation:
		return period == football.PeriodSecondHalf
	case football.FinalStageExtraTime:
		return period == football.PeriodExtraFirst || period == football.PeriodExtraSecond
	case football.FinalStagePenalties:
		return period == football.PeriodShootout
	default:
		return true
	}
}

// matchingCompetition never treats the first array element as match identity.
func matchingCompetition(raw json.RawMessage, id string) (object, error) {
	var competitions []json.RawMessage
	if err := json.Unmarshal(raw, &competitions); err != nil {
		return nil, err
	}
	var match object
	for _, raw := range competitions {
		c, err := asObject(raw)
		if err != nil {
			return nil, err
		}
		candidate, err := text(c["id"])
		if err != nil {
			return nil, err
		}
		if candidate != id {
			continue
		}
		if match != nil {
			return nil, errors.New("duplicate matching competition")
		}
		match = c
	}
	if match == nil {
		return nil, errors.New("matching competition missing")
	}
	return match, nil
}

// decodePhase maps explicit soccer status names; completed/state/detail are not guesses.
func decodePhase(name string) football.Phase {
	switch name {
	case "STATUS_SCHEDULED":
		return football.PhaseScheduled
	case "STATUS_FIRST_HALF", "STATUS_SECOND_HALF", "STATUS_IN_PROGRESS", "STATUS_EXTRA_TIME":
		return football.PhasePlaying
	case "STATUS_HALFTIME":
		return football.PhaseInterval
	case "STATUS_SHOOTOUT":
		return football.PhaseShootout
	case "STATUS_FULL_TIME", "STATUS_FINAL_AET", "STATUS_FINAL_PEN":
		return football.PhaseFinished
	case "STATUS_POSTPONED":
		return football.PhasePostponed
	case "STATUS_SUSPENDED":
		return football.PhaseSuspended
	case "STATUS_DELAYED":
		return football.PhaseInterrupted
	case "STATUS_CANCELED", "STATUS_CANCELLED":
		return football.PhaseCancelled
	case "STATUS_ABANDONED":
		return football.PhaseAbandoned
	case "STATUS_AWARDED":
		return football.PhaseAwarded
	default:
		return football.PhaseUnknown
	}
}

// decodePeriod accepts explicit numeric periods, with 0/missing remaining unknown.
func decodePeriod(raw json.RawMessage) (football.Period, error) {
	n, err := number(raw, false)
	if err != nil {
		return football.PeriodUnknown, err
	}
	if n == nil || *n == 0 {
		return football.PeriodUnknown, nil
	}
	switch *n {
	case 1:
		return football.PeriodFirstHalf, nil
	case 2:
		return football.PeriodSecondHalf, nil
	case 3:
		return football.PeriodExtraFirst, nil
	case 4:
		return football.PeriodExtraSecond, nil
	case 5:
		return football.PeriodShootout, nil
	default:
		return football.PeriodUnknown, errors.New("unsupported period")
	}
}

// clock retains period evidence when the optional display is missing or unusable.
func (d *decoder) clock(raw json.RawMessage, period football.Period, id string) football.Clock {
	display, err := text(raw)
	if err == nil {
		var clock football.Clock
		clock, err = decodeDisplayClock(display, period)
		if err == nil {
			return clock
		}
	}
	d.add(ReasonClock, id)
	return football.Clock{Period: period}
}
