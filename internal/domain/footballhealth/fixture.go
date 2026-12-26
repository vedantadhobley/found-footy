// Ordered native health observations preserve causal baselines while separating source silence, explicit corrections and missing inventories.
package footballhealth

import (
	"slices"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
)

// Observe consumes one database-ordered delivery. Ordinary packets never count
// as recovery votes, and unavailable time never earns continuity credit.
func Observe(previous State, in Input) (State, error) {
	if in.At.IsZero() || in.Generation < 1 || in.Continuity < 0 || len(in.Stable)+len(in.PendingGoals) > MaxPlays {
		return State{}, ErrInvalid
	}
	if previous.Validate() != nil {
		return State{}, ErrInvalid
	}
	if previous.Version != 0 {
		if previous.Validate() != nil || in.At.Before(previous.LastAt) || in.Generation < previous.Generation ||
			(in.Generation == previous.Generation && in.Continuity < previous.Continuity) {
			return State{}, ErrInvalid
		}
	} else if previous.LastAt != (time.Time{}) || previous.Match != nil || len(previous.Causes) != 0 {
		return State{}, ErrInvalid
	}
	if in.Observation != nil && in.Observation.Validate() != nil {
		return State{}, ErrInvalid
	}
	var match *football.Match
	if in.Observation != nil {
		match = &in.Observation.Match
	} else {
		match = previous.Match
	}
	if (in.Ready && match == nil) || (match != nil && match.Ref.Source != football.SourceESPN) {
		return State{}, ErrInvalid
	}
	plays := in.Stable
	if len(in.PendingGoals) > 0 {
		for _, p := range in.PendingGoals {
			if p.Kind != football.KindGoal {
				return State{}, ErrInvalid
			}
		}
		plays = slices.Concat(in.Stable, in.PendingGoals)
	}
	if !validPlays(plays, match) {
		return State{}, ErrInvalid
	}
	if previous.Match != nil && match != nil && (previous.Match.Ref != match.Ref || previous.Match.Home.ID != match.Home.ID || previous.Match.Away.ID != match.Away.ID || previous.Match.Competition.ID != match.Competition.ID) {
		return State{}, ErrInvalid
	}
	next := cloneState(previous)
	next.Version, next.LastAt, next.Generation, next.Continuity = Version, in.At.UTC(), in.Generation, in.Continuity
	gap := !previous.Ready || in.Generation != previous.Generation || in.Continuity != previous.Continuity || in.At.Sub(previous.LastAt) > providerintegrity.ObservationGapLimit
	next.Ready = in.Ready
	if !in.Ready || match == nil {
		next.Known, next.Complete = false, false
		next.ContinuousSince = time.Time{}
		for i := range next.Causes {
			next.Causes[i].Recovery = Recovery{}
		}
		next.open(CauseUnavailable, nil, nil, in.At)
		return next, next.Validate()
	}
	next.Known = match.Phase != football.PhaseUnknown && (match.Phase != football.PhaseFinished || match.FinalStage != football.FinalStageUnknown)
	if in.Observation != nil {
		next.Complete = in.Observation.Inventory.State == football.InventoryComplete
		next.Known = next.Known && in.Observation.Inventory.State != football.InventoryUnavailable
	}
	if gap || previous.ObservedPhase != match.Phase || previous.ObservedPeriod != match.Clock.Period || next.ContinuousSince.IsZero() {
		next.ContinuousSince = in.At.UTC()
	}
	next.ObservedPhase, next.ObservedPeriod = match.Phase, match.Clock.Period
	before := previous.Match
	if before == nil {
		before = match
		next.Match = cloneMatch(match)
		next.ProgressAt = in.At.UTC()
	}
	if in.Observation != nil {
		next.observeCorrections(in.Stable, in.PendingGoals, *in.Observation, in.At)
	}
	kept := make([]Cause, 0, len(next.Causes))
	for _, cause := range next.Causes {
		resolved := false
		switch cause.Kind {
		case CauseUnavailable:
			resolved = true
		case CauseMissing:
			resolved = in.Observation != nil && next.missingRestored(cause, *in.Observation)
		case CauseScore:
			ordinary := (!anyScore(cause.Baseline.Score) || knownScoresAtLeast(cause.Baseline.Score, match.Score) || next.scoreExplained(*cause.Baseline, *match, cause.Since))
			penalties := !anyScore(cause.Baseline.Shootout) || knownScoresAtLeast(cause.Baseline.Shootout, match.Shootout)
			resolved = ordinary && penalties
		case CausePhase, CauseTerminal:
			resolved = next.Known && !phaseBackward(*cause.Baseline, *match) && restoresPhase(*cause.Baseline, *match)
		case CauseClock, CauseStalled, CauseBoundary:
			if gap {
				cause.Recovery = Recovery{}
			}
			if !in.AssessmentOnly {
				resolved = advanceRecovery(&cause, *match, in.At, next.Known)
			}
		}
		if !resolved {
			kept = append(kept, cause)
		}
	}
	next.Causes = kept
	if next.Known {
		if terminal(before.Phase) && !terminal(match.Phase) {
			next.open(CauseTerminal, before, nil, in.At)
		} else if phaseBackward(*before, *match) {
			next.open(CausePhase, before, nil, in.At)
		}
		if materialClockBackward(*before, *match) {
			next.open(CauseClock, before, nil, in.At)
		}
	}
	if (scoreDecreased(before.Score, match.Score) && !next.scoreExplained(*before, *match, time.Time{})) || scoreDecreased(before.Shootout, match.Shootout) {
		next.open(CauseScore, before, nil, in.At)
	}
	if in.Observation != nil && in.Observation.Inventory.State == football.InventoryComplete {
		missing := next.missingPlays(in.Stable, *in.Observation)
		if len(missing) > 0 {
			next.open(CauseMissing, before, missing, in.At)
		}
	}
	progress := forwardPhase(*before, *match) || clockForward(*before, *match)
	if progress {
		next.ProgressAt = in.At.UTC()
	}
	explained := scoreDecreased(before.Score, match.Score) && next.scoreExplained(*before, *match, time.Time{})
	next.Match = next.mergeHigh(*before, *match)
	if explained {
		for i := range next.Corrections {
			next.Corrections[i].Applied = true
		}
	}
	if next.Known && match.Phase == football.PhasePlaying && match.Clock.Period != football.PeriodUnknown && match.Clock.Minute != nil && sameClockRegime(*next.Match, *match) {
		start := next.ProgressAt
		if next.ContinuousSince.After(start) {
			start = next.ContinuousSince
		}
		if !start.IsZero() {
			threshold := providerintegrity.InteriorStaleAfter
			kind := CauseStalled
			if boundary(*match) {
				threshold = providerintegrity.BoundaryStaleAfter
				kind = CauseBoundary
			}
			if in.At.Sub(start) >= threshold {
				next.open(kind, next.Match, nil, in.At)
			}
		}
	}
	return next, next.Validate()
}

// open keeps one onset/baseline per independent cause and extends only genuinely missing keys.
func (s *State) open(kind CauseKind, baseline *football.Match, missing []Play, at time.Time) {
	for i := range s.Causes {
		if s.Causes[i].Kind != kind {
			continue
		}
		for _, play := range missing {
			found := false
			for _, old := range s.Causes[i].Missing {
				found = found || old.ID == play.ID
			}
			if !found {
				s.Causes[i].Missing = append(s.Causes[i].Missing, copyPlay(play))
			}
		}
		return
	}
	cause := Cause{Kind: kind, Since: at.UTC(), Baseline: cloneMatch(baseline)}
	for _, play := range missing {
		cause.Missing = append(cause.Missing, copyPlay(play))
	}
	s.Causes = append(s.Causes, cause)
}

// restoresPhase requires supported meaning, not an unknown status interpreted as forward progress.
func restoresPhase(before, after football.Match) bool {
	if terminal(before.Phase) {
		return terminal(after.Phase)
	}
	if before.Phase == after.Phase && before.Clock.Period == after.Clock.Period {
		return true
	}
	return forwardPhase(before, after)
}

// mergeHigh preserves known score/clock/phase baselines under shadow regression.
func (s State) mergeHigh(before, observed football.Match) *football.Match {
	out := cloneMatch(&observed)
	if observed.Phase == football.PhaseUnknown || phaseBackward(before, observed) || (!terminal(observed.Phase) && unranked(observed) && !unranked(before)) {
		out.Phase, out.FinalStage, out.Clock = before.Phase, before.FinalStage, before.Clock
		out.Clock.Minute, out.Clock.Extra = copyInt(before.Clock.Minute), copyInt(before.Clock.Extra)
	} else if observed.Clock.Minute == nil || (sameClockRegime(before, observed) && clockCompare(observed.Clock, before.Clock) < 0) {
		out.Clock = before.Clock
		out.Clock.Minute, out.Clock.Extra = copyInt(before.Clock.Minute), copyInt(before.Clock.Extra)
	}
	if observed.Score.Home == nil {
		out.Score.Home = copyInt(before.Score.Home)
	}
	if observed.Score.Away == nil {
		out.Score.Away = copyInt(before.Score.Away)
	}
	if scoreDecreased(before.Score, observed.Score) && !s.scoreExplained(before, observed, time.Time{}) {
		out.Score = football.Score{Home: copyInt(before.Score.Home), Away: copyInt(before.Score.Away)}
	}
	if observed.Shootout.Home == nil {
		out.Shootout.Home = copyInt(before.Shootout.Home)
	}
	if observed.Shootout.Away == nil {
		out.Shootout.Away = copyInt(before.Shootout.Away)
	}
	if scoreDecreased(before.Shootout, observed.Shootout) {
		out.Shootout = football.Score{Home: copyInt(before.Shootout.Home), Away: copyInt(before.Shootout.Away)}
	}
	return out
}

// unranked describes unavailable phase precision, not a reason to erase a known high-water mark.
func unranked(m football.Match) bool { _, known := rank(m); return !known }

// cloneState detaches all retained nullable facts from input and returned values.
func cloneState(previous State) State {
	next := previous
	next.Match = cloneMatch(previous.Match)
	next.Causes = make([]Cause, len(previous.Causes))
	for i, cause := range previous.Causes {
		cause.Baseline = cloneMatch(cause.Baseline)
		cause.Recovery.High = cloneMatch(cause.Recovery.High)
		cause.Missing = append([]Play(nil), cause.Missing...)
		for j := range cause.Missing {
			cause.Missing[j] = copyPlay(cause.Missing[j])
		}
		next.Causes[i] = cause
	}
	next.Corrections = append([]Correction(nil), previous.Corrections...)
	for i := range next.Corrections {
		next.Corrections[i].Play = copyPlay(next.Corrections[i].Play)
	}
	return next
}

// advanceRecovery requires real progress or a forward phase plus later compatible thirty-second samples.
func advanceRecovery(cause *Cause, observed football.Match, at time.Time, known bool) bool {
	if !known || cause.Baseline == nil {
		cause.Recovery = Recovery{}
		return false
	}
	high := cause.Recovery.High
	if high == nil {
		high = cause.Baseline
	}
	if phaseBackward(*high, observed) || (sameClockRegime(*high, observed) && observed.Clock.Minute != nil && high.Clock.Minute != nil && clockCompare(observed.Clock, high.Clock) < 0) {
		cause.Recovery = Recovery{}
		return false
	}
	if !cause.Recovery.At.IsZero() && at.Sub(cause.Recovery.At) < RoundInterval {
		return false
	}
	if !cause.Recovery.At.IsZero() && at.Sub(cause.Recovery.At) > providerintegrity.ObservationGapLimit {
		cause.Recovery = Recovery{}
		high = cause.Baseline
	}
	if observed.Phase == football.PhasePlaying && observed.Clock.Minute == nil {
		cause.Recovery = Recovery{}
		return false
	}
	if forwardPhase(*high, observed) {
		cause.Recovery = Recovery{At: at.UTC(), ProgressAt: at.UTC(), High: cloneMatch(&observed), PhaseSamples: 1}
		return false
	}
	if observed.Phase != high.Phase || observed.Clock.Period != high.Clock.Period {
		cause.Recovery = Recovery{}
		return false
	}
	cause.Recovery.At = at.UTC()
	if cause.Recovery.PhaseSamples > 0 && cause.Recovery.PhaseSamples < 3 {
		cause.Recovery.PhaseSamples++
	}
	if clockForward(*high, observed) {
		if cause.Recovery.Advances > 0 && !cause.Recovery.ProgressAt.IsZero() && at.Sub(cause.Recovery.ProgressAt) < providerintegrity.InteriorStaleAfter {
			cause.Recovery.Advances = 2
		} else {
			cause.Recovery.Advances = 1
		}
		cause.Recovery.ProgressAt = at.UTC()
		cause.Recovery.High = cloneMatch(&observed)
	}
	return (cause.Recovery.Advances >= 2 || cause.Recovery.PhaseSamples >= 3) && !cause.Recovery.ProgressAt.IsZero() && at.Sub(cause.Recovery.ProgressAt) < providerintegrity.InteriorStaleAfter
}
