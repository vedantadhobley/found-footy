// Native active projection keeps nullable source facts and canonical identities separate from reader health and completion.
package fixture

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"
)

// ErrFootballStatusUnavailable lets an owner retain its last fixture projection
// while still reconciling valid incidents from an unresolved source status.
var ErrFootballStatusUnavailable = errors.New("fixture: native football status unavailable")

// StalledRegulationEnd is a prefilter for archive verification, never proof
// of full time. Only a stale active 2H clock at the regulation boundary qualifies.
func (f *Fixture) StalledRegulationEnd(now time.Time) bool {
	return f.State == StateActive && f.APIStatus.Short == apifootball.StatusSecondHalf &&
		f.TerminalObservedAt == nil && f.APIElapsed != nil && *f.APIElapsed >= 90 &&
		f.LastPolledAt != nil && now.Sub(*f.LastPolledAt) >= 6*time.Hour
}

// RefreshFootballMatch projects an already-owned active fixture after the
// storage boundary proves source identity/orientation. It never remaps IDs,
// changes processing state or decides completion. Untrusted observations may
// advance facts but cannot lower known scores, clocks or football progress.
func RefreshFootballMatch(current *Fixture, match football.Match, at time.Time, allowRegression bool) (*Fixture, error) {
	if err := match.Validate(); err != nil {
		return nil, err
	}
	if current == nil || current.State != StateActive || current.ValidateInvariants() != nil ||
		match.Ref.Source != football.SourceESPN || (match.Competition.Season != nil && *match.Competition.Season > math.MaxInt32) ||
		at.IsZero() || (current.LastPolledAt != nil && at.Before(*current.LastPolledAt)) {
		return nil, fmt.Errorf("%w: invalid native active projection", football.ErrSourceConflict)
	}
	status, err := footballStatus(match)
	if err != nil {
		return nil, ErrFootballStatusUnavailable
	}
	if match.Phase == football.PhasePlaying && match.Clock.Period == football.PeriodUnknown && footballKnownPlayingStatus(current.APIStatus.Short) {
		// Generic in-play evidence does not erase a previously established
		// running stage. No clock arithmetic supplies a missing new period.
		status = current.APIStatus
	}
	next := cloneFootballFixture(current)
	statusHeld := !allowRegression && footballStatusRegresses(current.APIStatus, status)
	if statusHeld {
		status = current.APIStatus
	}
	elapsed, extra := next.APIElapsed, next.APIExtra
	if !statusHeld && match.Clock.Minute != nil && (allowRegression || !footballClockRegresses(current, match.Clock)) {
		elapsed = cloneInt(match.Clock.Minute)
		// An absent added-time field cannot erase a known extension of the
		// same base minute. Advancing the base minute starts a new clock slot.
		if current.APIElapsed == nil || *current.APIElapsed != *match.Clock.Minute || match.Clock.Extra != nil {
			extra = cloneInt(match.Clock.Extra)
		} else if match.Clock.Period != football.PeriodUnknown &&
			(football.Clock{Minute: elapsed, Extra: extra, Period: match.Clock.Period}).Validate() != nil {
			// A newly explicit half can start at the same base minute; do not
			// carry first-half 45+extra into an explicitly second-half 45.
			extra = nil
		}
	}
	home := mergeFootballScore(current.HomeScore, match.Score.Home, allowRegression)
	away := mergeFootballScore(current.AwayScore, match.Score.Away, allowRegression)
	next.UpdateFromPoll(status, elapsed, extra, home, away, at)
	next.UpdatePenalty(mergeFootballScore(current.HomePenalty, match.Shootout.Home, allowRegression),
		mergeFootballScore(current.AwayPenalty, match.Shootout.Away, allowRegression))
	var homeWinner, awayWinner *bool
	if !statusHeld && match.ReportedWinner != "" {
		home, away := match.ReportedWinner == match.Home.ID, match.ReportedWinner == match.Away.ID
		homeWinner, awayWinner = &home, &away
	} else if statusHeld || current.APIStatus.Short == status.Short {
		// A missing native winner is unavailable evidence, not an explicit
		// retraction of the same exceptional result. A rejected status change
		// cannot revise its winner either; accepted new outcomes start unknown.
		switch status.Short {
		case apifootball.StatusCancelled, apifootball.StatusAbandoned,
			apifootball.StatusTechnicalLoss, apifootball.StatusWalkover:
			homeWinner, awayWinner = current.HomeWinner, current.AwayWinner
		}
	}
	next.UpdateResult(homeWinner, awayWinner)
	next.Kickoff = match.Kickoff.UTC()
	if strings.TrimSpace(match.Home.Name) != "" {
		next.Home.Name = match.Home.Name
	}
	if strings.TrimSpace(match.Away.Name) != "" {
		next.Away.Name = match.Away.Name
	}
	if strings.TrimSpace(match.Competition.Name) != "" {
		next.League.Name = match.Competition.Name
	}
	if match.Competition.Season != nil {
		next.League.Season = *match.Competition.Season
	}
	if strings.TrimSpace(match.Competition.Round) != "" {
		next.League.Round = match.Competition.Round
	}
	if strings.TrimSpace(match.Competition.Country) != "" {
		next.League.Country = match.Competition.Country
	}
	return next, next.ValidateInvariants()
}

// footballStatusRegresses compares explicit compatibility progress, not minute
// thresholds. Deferred states can resume; a terminal result cannot reopen or
// lose its explicitly established knockout stage without trusted permission.
func footballStatusRegresses(before, after APIStatus) bool {
	if before.Terminal() {
		if !after.Terminal() {
			return true
		}
		if before.Short == after.Short {
			return false
		}
		b, bok := footballFinalOrder(before.Short)
		a, aok := footballFinalOrder(after.Short)
		return !bok || !aok || a < b
	}
	if after.Terminal() {
		return false
	}
	if before.Short == apifootball.StatusLive && (after.Short == apifootball.StatusNotStarted || after.Short == apifootball.StatusTBD) {
		return true
	}
	b, bok := footballPlayingOrder(before.Short)
	a, aok := footballPlayingOrder(after.Short)
	return bok && aok && a < b
}

// footballPlayingOrder orders explicit playing stages. BT is deliberately
// unranked: a generic unknown-period interval must not assert extra-time progress.
func footballPlayingOrder(code apifootball.APIStatusCode) (int, bool) {
	switch code {
	case apifootball.StatusNotStarted, apifootball.StatusTBD:
		return 0, true
	case apifootball.StatusFirstHalf:
		return 1, true
	case apifootball.StatusHalftime:
		return 2, true
	case apifootball.StatusSecondHalf:
		return 3, true
	case apifootball.StatusExtraTime:
		return 4, true
	case apifootball.StatusPenaltyPlay:
		return 5, true
	default:
		return 0, false
	}
}

// footballKnownPlayingStatus retains only a previously known running stage;
// intervals/deferred states cannot remain paused after explicit play resumes.
func footballKnownPlayingStatus(code apifootball.APIStatusCode) bool {
	switch code {
	case apifootball.StatusFirstHalf, apifootball.StatusSecondHalf, apifootball.StatusExtraTime, apifootball.StatusPenaltyPlay:
		return true
	default:
		return false
	}
}

// footballFinalOrder keeps known regulation, extra-time and penalty finishes
// ordered independently from optional source clock metadata.
func footballFinalOrder(code apifootball.APIStatusCode) (int, bool) {
	switch code {
	case apifootball.StatusFullTime:
		return 0, true
	case apifootball.StatusAfterExtra:
		return 1, true
	case apifootball.StatusPenaltyDone:
		return 2, true
	default:
		return 0, false
	}
}

// footballClockRegresses compares base/extra lexicographically. Adding extra
// to the base would incorrectly reject 45+4 to a valid second-half 46 clock.
func footballClockRegresses(current *Fixture, incoming football.Clock) bool {
	if current.APIElapsed == nil || incoming.Minute == nil {
		return false
	}
	if *incoming.Minute != *current.APIElapsed {
		return *incoming.Minute < *current.APIElapsed
	}
	return current.APIExtra != nil && incoming.Extra != nil && *incoming.Extra < *current.APIExtra
}

// mergeFootballScore preserves unavailable facts and admits corrections only
// under the caller's separately fenced semantic permission.
func mergeFootballScore(before, incoming *int, allowRegression bool) *int {
	if incoming == nil || (!allowRegression && before != nil && *incoming < *before) {
		return cloneInt(before)
	}
	return cloneInt(incoming)
}

// cloneFootballFixture detaches every mutable nullable field from the stored
// fixture so a rejected or later-mutated projection cannot alter its inputs.
func cloneFootballFixture(current *Fixture) *Fixture {
	next := *current
	next.APIElapsed, next.APIExtra = cloneInt(current.APIElapsed), cloneInt(current.APIExtra)
	next.HomeScore, next.AwayScore = cloneInt(current.HomeScore), cloneInt(current.AwayScore)
	next.HomePenalty, next.AwayPenalty = cloneInt(current.HomePenalty), cloneInt(current.AwayPenalty)
	next.HomeWinner, next.AwayWinner = cloneBool(current.HomeWinner), cloneBool(current.AwayWinner)
	next.ActivatedAt, next.CompletedAt = cloneFootballTime(current.ActivatedAt), cloneFootballTime(current.CompletedAt)
	next.TerminalObservedAt = cloneFootballTime(current.TerminalObservedAt)
	next.LastActivityAt, next.LastPolledAt = cloneFootballTime(current.LastActivityAt), cloneFootballTime(current.LastPolledAt)
	return &next
}

// cloneFootballTime preserves instants without sharing caller-owned pointers.
func cloneFootballTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	next := value.UTC()
	return &next
}
