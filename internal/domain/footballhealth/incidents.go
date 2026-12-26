// Native occurrence dispositions explain legitimate cancellation without manufacturing player-key replacements or forgetting explicit withdrawal evidence.
package footballhealth

import (
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// observeCorrections keeps explicit negative evidence until canonical retirement.
// One recent, score-coherent goal omission retains the established VAR allowance.
func (s *State) observeCorrections(stable, pendingGoals []Play, observation football.Observation, at time.Time) {
	byID := incidentIndex(observation)
	accepted := make(map[football.PlayID]bool, len(stable)+len(pendingGoals))
	for _, p := range stable {
		accepted[p.ID] = true
	}
	for _, p := range pendingGoals {
		accepted[p.ID] = true
	}
	kept := make([]Correction, 0, len(s.Corrections))
	for _, correction := range s.Corrections {
		i, present := byID[correction.Play.ID]
		if present && i.State == football.IncidentConfirmed && i.Trackable() {
			continue
		}
		if !accepted[correction.Play.ID] && !s.causeNeeds(correction.Play.ID) {
			continue
		}
		kept = append(kept, correction)
	}
	s.Corrections = kept
	// ESPN can withdraw a goal before discovery starts. The tombstone
	// may lack a team, so use the accepted play, never a guessed scorer.
	for _, p := range pendingGoals {
		if i, ok := byID[p.ID]; ok && i.State == football.IncidentWithdrawn && (i.TeamID == "" || i.TeamID == p.TeamID) {
			s.correct(p, at)
		}
	}
	for _, p := range stable {
		i, present := byID[p.ID]
		if present && (i.State == football.IncidentWithdrawn || knownUntracked(i)) {
			s.correct(p, at)
		}
	}
	if s.Match == nil || observation.Inventory.State != football.InventoryComplete {
		return
	}
	var missing []Play
	for _, p := range stable {
		if _, present := byID[p.ID]; !present && !s.corrected(p.ID) {
			missing = append(missing, p)
		}
	}
	if len(missing) != 1 || missing[0].Kind != football.KindGoal || !recentGoal(missing[0], observation.Match) || !goalParity(observation) {
		return
	}
	play := missing[0]
	before, after := s.Match.Score, observation.Match.Score
	if !knownScores(before) || !knownScores(after) {
		return
	}
	dropHome, dropAway := *before.Home-*after.Home, *before.Away-*after.Away
	if (play.TeamID == observation.Match.Home.ID && dropHome == 1 && dropAway == 0) || (play.TeamID == observation.Match.Away.ID && dropAway == 1 && dropHome == 0) {
		s.correct(play, at)
	}
}

// correct records one immutable source disposition rather than another packet vote.
func (s *State) correct(play Play, at time.Time) {
	if !s.corrected(play.ID) {
		s.Corrections = append(s.Corrections, Correction{Play: copyPlay(play), At: at.UTC()})
	}
}

// corrected checks retained proof independently of the current source inventory.
func (s State) corrected(id football.PlayID) bool {
	for _, c := range s.Corrections {
		if c.Play.ID == id {
			return true
		}
	}
	return false
}

// causeNeeds prevents later canonical shadow removal from erasing a cause's proof.
func (s State) causeNeeds(id football.PlayID) bool {
	for _, cause := range s.Causes {
		if cause.Kind == CauseScore {
			return true
		}
		for _, p := range cause.Missing {
			if p.ID == id {
				return true
			}
		}
	}
	return false
}

// missingPlays requires complete inventory; unknown/partial input proves no omission.
func (s State) missingPlays(stable []Play, observation football.Observation) []Play {
	if observation.Inventory.State != football.InventoryComplete {
		return nil
	}
	index := incidentIndex(observation)
	var missing []Play
	for _, p := range stable {
		if _, present := index[p.ID]; !present && !s.corrected(p.ID) {
			missing = append(missing, copyPlay(p))
		}
	}
	return missing
}

// missingRestored resolves only positive return or retained explicit cancellation,
// never canonical disappearance or the mere passage of time.
func (s State) missingRestored(cause Cause, observation football.Observation) bool {
	index := incidentIndex(observation)
	for _, p := range cause.Missing {
		if s.corrected(p.ID) {
			continue
		}
		i, present := index[p.ID]
		supported := i.State == football.IncidentWithdrawn || (i.State == football.IncidentConfirmed && (i.Trackable() || knownUntracked(i)))
		if !present || !supported {
			return false
		}
	}
	return true
}

// scoreExplained consumes only relevant, unspent goal-withdrawal proof for a new
// baseline, or proof newer than a retained score cause's original onset.
func (s State) scoreExplained(before, after football.Match, since time.Time) bool {
	if !knownScores(before.Score) || !knownScores(after.Score) {
		return false
	}
	home, away := *before.Score.Home-*after.Score.Home, *before.Score.Away-*after.Score.Away
	if home < 0 || away < 0 || home+away == 0 {
		return false
	}
	var correctionHome, correctionAway int
	for _, c := range s.Corrections {
		if c.Play.Kind != football.KindGoal || (since.IsZero() && c.Applied) || (!since.IsZero() && c.At.Before(since)) {
			continue
		}
		switch c.Play.TeamID {
		case before.Home.ID:
			correctionHome++
		case before.Away.ID:
			correctionAway++
		}
	}
	return correctionHome == home && correctionAway == away
}

// incidentIndex uses source play identity, not actor names, clocks or array order.
func incidentIndex(observation football.Observation) map[football.PlayID]football.Incident {
	index := make(map[football.PlayID]football.Incident, len(observation.Inventory.Incidents))
	for _, i := range observation.Inventory.Incidents {
		index[i.Ref.PlayID] = i
	}
	return index
}

// knownUntracked excludes only explicit supported non-highlight meaning.
func knownUntracked(i football.Incident) bool {
	return i.Kind == football.KindOther || ((i.Kind == football.KindGoal || i.Kind == football.KindMissedPenalty) && i.Scope == football.ScopeShootout)
}

// recentGoal requires literal same-period clock evidence; absent minutes are not invented.
func recentGoal(p Play, m football.Match) bool {
	if p.Clock.Minute == nil || m.Clock.Minute == nil || p.Clock.Period == football.PeriodUnknown || p.Clock.Period != m.Clock.Period {
		return false
	}
	before, after := *p.Clock.Minute, *m.Clock.Minute
	if p.Clock.Extra != nil {
		before += *p.Clock.Extra
	}
	if m.Clock.Extra != nil {
		after += *m.Clock.Extra
	}
	return after >= before && after-before <= 10
}

// goalParity checks same-snapshot source score, not the mutable canonical timeline.
func goalParity(o football.Observation) bool {
	if !knownScores(o.Match.Score) {
		return false
	}
	home, away := 0, 0
	for _, i := range o.Inventory.Incidents {
		if i.Kind != football.KindGoal || i.Scope != football.ScopeMatch || i.State != football.IncidentConfirmed {
			continue
		}
		switch i.TeamID {
		case o.Match.Home.ID:
			home++
		case o.Match.Away.ID:
			away++
		}
	}
	return home == *o.Match.Score.Home && away == *o.Match.Score.Away
}

// knownScores distinguishes unavailable values from a known zero scoreline.
func knownScores(s football.Score) bool { return s.Home != nil && s.Away != nil }

// anyScore identifies whether a causal baseline imposed any scoreboard obligation.
func anyScore(s football.Score) bool { return s.Home != nil || s.Away != nil }

// knownScoresAtLeast proves restoration without treating absent side values as zero.
func knownScoresAtLeast(before, after football.Score) bool {
	known := false
	if before.Home != nil {
		known = true
		if after.Home == nil || *after.Home < *before.Home {
			return false
		}
	}
	if before.Away != nil {
		known = true
		if after.Away == nil || *after.Away < *before.Away {
			return false
		}
	}
	return known
}

// scoreDecreased compares only known side values; missing values remain unknown evidence.
func scoreDecreased(before, after football.Score) bool {
	return (before.Home != nil && after.Home != nil && *after.Home < *before.Home) || (before.Away != nil && after.Away != nil && *after.Away < *before.Away)
}
