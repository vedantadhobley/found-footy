// Native progress comparisons use explicit phase and period rather than compatibility status strings or inferred halves.
package footballhealth

import (
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// terminal recognizes known end states independently of processing retirement.
func terminal(phase football.Phase) bool {
	return phase == football.PhaseFinished || phase == football.PhaseCancelled || phase == football.PhaseAbandoned || phase == football.PhaseAwarded
}

// rank leaves generic intervals/deferred states unknown instead of equating BT with ET.
func rank(m football.Match) (int, bool) {
	switch m.Phase {
	case football.PhaseScheduled:
		return 0, true
	case football.PhasePlaying:
		switch m.Clock.Period {
		case football.PeriodFirstHalf:
			return 1, true
		case football.PeriodSecondHalf:
			return 3, true
		case football.PeriodExtraFirst:
			return 5, true
		case football.PeriodExtraSecond:
			return 7, true
		}
	case football.PhaseInterval:
		switch m.Clock.Period {
		case football.PeriodFirstHalf:
			return 2, true
		case football.PeriodSecondHalf:
			return 4, true
		case football.PeriodExtraFirst:
			return 6, true
		case football.PeriodExtraSecond:
			return 8, true
		}
	case football.PhaseShootout:
		return 9, true
	case football.PhaseFinished:
		switch m.FinalStage {
		case football.FinalStageRegulation:
			return 10, true
		case football.FinalStageExtraTime:
			return 11, true
		case football.FinalStagePenalties:
			return 12, true
		}
	}
	return 0, false
}

// phaseBackward compares known progress without treating absent precision as regression.
func phaseBackward(before, after football.Match) bool {
	if after.Phase == football.PhaseUnknown {
		return false
	}
	if terminal(before.Phase) && !terminal(after.Phase) {
		return true
	}
	a, ak := rank(before)
	b, bk := rank(after)
	return ak && bk && b < a
}

// forwardPhase requires explicit evidence except for a known pause resuming play.
func forwardPhase(before, after football.Match) bool {
	a, ak := rank(before)
	b, bk := rank(after)
	if ak && bk {
		return b > a
	}
	if !terminal(before.Phase) && terminal(after.Phase) {
		return true
	}
	return before.Phase == football.PhaseInterval && before.Clock.Period == football.PeriodUnknown && after.Phase == football.PhasePlaying
}

// sameClockRegime permits only clocks that share explicit period and phase meaning.
func sameClockRegime(a, b football.Match) bool {
	return a.Phase == b.Phase && a.Clock.Period != football.PeriodUnknown && a.Clock.Period == b.Clock.Period && a.Phase == football.PhasePlaying
}

// clockCompare orders base/extra lexicographically, avoiding 45+7 versus second-half 46 arithmetic.
func clockCompare(a, b football.Clock) int {
	if a.Minute == nil || b.Minute == nil {
		return 0
	}
	if *a.Minute < *b.Minute {
		return -1
	}
	if *a.Minute > *b.Minute {
		return 1
	}
	left, right := 0, 0
	if a.Extra != nil {
		left = *a.Extra
	}
	if b.Extra != nil {
		right = *b.Extra
	}
	if left < right {
		return -1
	}
	if left > right {
		return 1
	}
	return 0
}

// clockForward ignores metadata, scores and equal repeated observations.
func clockForward(before, after football.Match) bool {
	return sameClockRegime(before, after) && before.Clock.Minute != nil && after.Clock.Minute != nil && clockCompare(after.Clock, before.Clock) > 0
}

// materialClockBackward retains the existing strictly-greater-than-two-minute allowance.
func materialClockBackward(before, after football.Match) bool {
	if !sameClockRegime(before, after) || before.Clock.Minute == nil || after.Clock.Minute == nil {
		return false
	}
	if *before.Clock.Minute == *after.Clock.Minute && after.Clock.Extra == nil {
		return false
	}
	a, b := *before.Clock.Minute, *after.Clock.Minute
	if before.Clock.Extra != nil {
		a += *before.Clock.Extra
	}
	if after.Clock.Extra != nil {
		b += *after.Clock.Extra
	}
	return b+2 < a
}

// boundary requires a known period; minute alone never determines a half.
func boundary(m football.Match) bool {
	if m.Clock.Minute == nil {
		return false
	}
	switch m.Clock.Period {
	case football.PeriodFirstHalf:
		return *m.Clock.Minute >= 45
	case football.PeriodSecondHalf:
		return *m.Clock.Minute >= 90
	case football.PeriodExtraFirst:
		return *m.Clock.Minute >= 105
	case football.PeriodExtraSecond:
		return *m.Clock.Minute >= 120
	}
	return false
}

// cloneMatch detaches nullable facts before retaining a caller-owned observation.
func cloneMatch(m *football.Match) *football.Match {
	if m == nil {
		return nil
	}
	out := *m
	out.Clock.Minute, out.Clock.Extra = copyInt(m.Clock.Minute), copyInt(m.Clock.Extra)
	out.Score.Home, out.Score.Away = copyInt(m.Score.Home), copyInt(m.Score.Away)
	out.Shootout.Home, out.Shootout.Away = copyInt(m.Shootout.Home), copyInt(m.Shootout.Away)
	out.Competition.Season = copyInt(m.Competition.Season)
	return &out
}

// copyInt prevents later source-buffer mutation from rewriting retained evidence.
func copyInt(v *int) *int {
	if v == nil {
		return nil
	}
	n := *v
	return &n
}

// copyPlay retains independent nullable clocks for correction and missing baselines.
func copyPlay(v Play) Play {
	v.Clock.Minute = copyInt(v.Clock.Minute)
	v.Clock.Extra = copyInt(v.Clock.Extra)
	return v
}
