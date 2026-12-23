// Source health correlates authority-scoped onsets and requires independent live documents for recovery.
package footballhealth

import (
	"sort"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
)

// Coverage is one current active native authority, including unobserved readers.
type Coverage struct {
	FixtureID int64
	Epoch     int64
	Ready     bool
	// TerminalEpisode follows the ordered phase, not the clock high-water
	// mark, which can still say finished after a held resumption.
	TerminalEpisode bool
	// AcceptedAt advances only for a committed ordered source delivery, never a
	// DB-only health assessment. LastAt is deliberately not upstream evidence.
	AcceptedAt time.Time
	// DocumentAt excludes transport-only deliveries, including ready heartbeats.
	DocumentAt time.Time
	State      State
}

// Episode is one fixture/authority integrity-family onset, never a packet count.
type Episode struct {
	FixtureID int64
	Epoch     int64
	Since     time.Time
}

// Probe retains the witness count so old heartbeat-based probes cannot carry over.
type Probe struct {
	At        time.Time
	Witnesses int
}

// Opening and clearing a provider incident both require independent matches.
const minimumPeers = 2

// An abandoned clock is not a live outage forever. Require a recorded stall
// AND no subsequent progress for six hours, not just an old kickoff.
const isolatedStallAge = 6 * time.Hour

// blocksRecovery keeps an unavailable active peer in scope unless ordered
// evidence already established a final or a prolonged independent stall.
// This does not authorize any change to that match's score or lifecycle.
func (c Coverage) blocksRecovery(at time.Time) bool {
	if c.TerminalEpisode {
		return false
	}
	return !c.State.longStall(at, CauseBoundary) && !c.State.longStall(at, CauseStalled)
}

// longStall requires both an old warning and no progress since the cutoff.
func (s State) longStall(at time.Time, kind CauseKind) bool {
	if s.ProgressAt.IsZero() || at.Sub(s.ProgressAt) < isolatedStallAge {
		return false
	}
	for _, cause := range s.Causes {
		if cause.Kind == kind && !cause.Since.IsZero() && at.Sub(cause.Since) >= isolatedStallAge {
			return true
		}
	}
	return false
}

// StalledRegulationEnd corroborates the canonical clock with durable native
// evidence. An interior stall or a fresh disconnect cannot establish a final.
func (s State) StalledRegulationEnd(at time.Time) bool {
	return !s.Ready && s.ObservedPhase == football.PhasePlaying && s.ObservedPeriod == football.PeriodSecondHalf &&
		s.Match != nil && s.Match.Phase == football.PhasePlaying && s.Match.Clock.Period == football.PeriodSecondHalf &&
		boundary(*s.Match) && s.longStall(at, CauseBoundary) && s.longStall(at, CauseUnavailable)
}

// SourceState is one provider's bounded recommendation, separate from its legacy singleton.
type SourceState struct {
	Version    int
	Generation int64
	LastAt     time.Time
	Policy     providerintegrity.MutationPolicy
	Requested  int
	Ready      int
	IncidentAt time.Time
	Recent     []Episode
	Probes     []Probe
}

// Validate distinguishes the empty initializer from corrupt persisted evidence.
func (s SourceState) Validate() error {
	if s.Version == 0 {
		if s.Generation == 0 && s.LastAt.IsZero() && s.Policy == "" && s.Requested == 0 && s.Ready == 0 && s.IncidentAt.IsZero() && len(s.Recent) == 0 && len(s.Probes) == 0 {
			return nil
		}
		return ErrInvalid
	}
	if s.Version != Version || s.Generation < 0 || s.LastAt.IsZero() || !s.Policy.Valid() || s.Requested < 0 || s.Requested > MaxFixtures || s.Ready < 0 || s.Ready > s.Requested || s.IncidentAt.After(s.LastAt) || len(s.Recent) > MaxRecent || len(s.Probes) > 3 {
		return ErrInvalid
	}
	if (s.Policy == providerintegrity.PolicyPositiveOnly && s.IncidentAt.IsZero()) || (s.Policy == providerintegrity.PolicyTrusted && (!s.IncidentAt.IsZero() || len(s.Probes) > 0)) {
		return ErrInvalid
	}
	keys := make(map[[2]int64]bool, len(s.Recent))
	for _, e := range s.Recent {
		key := [2]int64{e.FixtureID, e.Epoch}
		if e.FixtureID < 1 || e.Epoch < 1 || e.Since.IsZero() || e.Since.After(s.LastAt) || keys[key] {
			return ErrInvalid
		}
		keys[key] = true
	}
	var before time.Time
	for _, p := range s.Probes {
		if p.Witnesses < 0 || p.Witnesses > MaxFixtures || p.At.IsZero() || p.At.After(s.LastAt) || (!before.IsZero() && p.At.Sub(before) < RoundInterval) {
			return ErrInvalid
		}
		before = p.At
	}
	return nil
}

// recoveryWitness requires new football evidence, not a fresh connection to
// a frozen score. A local restriction survives recovery by unrelated peers.
func (c Coverage) recoveryWitness(at, after time.Time) bool {
	return !c.TerminalEpisode && c.State.Complete && c.State.ObservedPhase == football.PhasePlaying &&
		len(c.State.Causes) == 0 && c.DocumentAt.After(after) &&
		at.Sub(c.DocumentAt) <= providerintegrity.ObservationGapLimit
}

// AssessSource keeps every authority in detection and readiness diagnostics.
// Expired finals cannot vote for recovery or veto fresh live evidence.
func AssessSource(previous SourceState, at time.Time, coverage []Coverage) (SourceState, bool, error) {
	if previous.Validate() != nil || at.IsZero() || len(coverage) > MaxFixtures || at.Before(previous.LastAt) {
		return SourceState{}, false, ErrInvalid
	}
	seen := make(map[int64]int64, len(coverage))
	for _, c := range coverage {
		if c.FixtureID < 1 || c.Epoch < 1 || seen[c.FixtureID] != 0 || c.State.Validate() != nil || c.State.LastAt.After(at) || c.AcceptedAt.After(at) || c.DocumentAt.After(c.AcceptedAt) || (c.Ready && (c.State.Version == 0 || c.AcceptedAt.IsZero())) {
			return SourceState{}, false, ErrInvalid
		}
		seen[c.FixtureID] = c.Epoch
	}
	if previous.Version != 0 && at.Sub(previous.LastAt) < RoundInterval {
		return previous, false, nil
	}
	next := previous
	next.Version, next.LastAt, next.Requested, next.Ready = Version, at.UTC(), len(coverage), 0
	if next.Policy == "" {
		next.Policy = providerintegrity.PolicyTrusted
	}
	next.Recent = nil
	next.Probes = append([]Probe(nil), previous.Probes...)
	for _, episode := range previous.Recent {
		if seen[episode.FixtureID] == episode.Epoch && at.Sub(episode.Since) <= providerintegrity.CorrelationWindow && coverageHasIntegrity(coverage, episode.FixtureID, episode.Epoch) {
			next.Recent = append(next.Recent, episode)
		}
	}
	witnesses := 0
	liveOutage := false
	newConflict := false
	lastProbe := previous.LastAt
	if len(next.Probes) > 0 && (next.Probes[0].Witnesses < minimumPeers || at.Sub(next.Probes[len(next.Probes)-1].At) > providerintegrity.ObservationGapLimit) {
		next.Probes = nil
	}
	if len(next.Probes) > 0 {
		lastProbe = next.Probes[len(next.Probes)-1].At
	}
	for _, c := range coverage {
		ready := c.Ready && c.State.Ready && c.State.Known && c.State.Version == Version && at.Sub(c.AcceptedAt) <= providerintegrity.ObservationGapLimit
		if ready {
			next.Ready++
			if c.recoveryWitness(at, lastProbe) {
				witnesses++
			}
		} else if c.blocksRecovery(at) {
			// Never shrink a live outage down to its surviving connections.
			liveOutage = true
		}
		onset := integritySince(c.State)
		if onset.IsZero() || at.Sub(onset) > providerintegrity.CorrelationWindow {
			continue
		}
		found := false
		for _, old := range next.Recent {
			found = found || (old.FixtureID == c.FixtureID && old.Epoch == c.Epoch)
		}
		if !found {
			if len(next.Recent) < MaxRecent {
				next.Recent = append(next.Recent, Episode{FixtureID: c.FixtureID, Epoch: c.Epoch, Since: onset})
			}
			if onset.After(previous.LastAt) || previous.Version == 0 {
				newConflict = true
			}
		}
	}
	if len(next.Recent) >= minimumPeers && newConflict {
		if next.Policy != providerintegrity.PolicyPositiveOnly {
			next.Generation++
			next.IncidentAt = at.UTC()
		}
		next.Policy = providerintegrity.PolicyPositiveOnly
		next.Probes = nil
	}
	sort.Slice(next.Recent, func(i, j int) bool {
		if next.Recent[i].FixtureID != next.Recent[j].FixtureID {
			return next.Recent[i].FixtureID < next.Recent[j].FixtureID
		}
		return next.Recent[i].Epoch < next.Recent[j].Epoch
	})
	if next.Policy == providerintegrity.PolicyPositiveOnly {
		if liveOutage || newConflict {
			next.Probes = nil
		} else if witnesses >= minimumPeers {
			next.Probes = append(next.Probes, Probe{At: at.UTC(), Witnesses: witnesses})
			if len(next.Probes) >= 3 {
				next.Policy = providerintegrity.PolicyTrusted
				next.Generation++
				next.Probes = nil
				next.IncidentAt = time.Time{}
			}
		}
	}
	return next, true, next.Validate()
}

// integritySince gives multiple causes in one fixture one immutable family onset.
func integritySince(state State) time.Time {
	var onset time.Time
	for _, cause := range state.Causes {
		switch cause.Kind {
		case CauseMissing, CauseScore, CausePhase, CauseTerminal, CauseClock:
			if onset.IsZero() || cause.Since.Before(onset) {
				onset = cause.Since
			}
		}
	}
	return onset
}

// coverageHasIntegrity removes resolved and obsolete-authority correlation entries.
func coverageHasIntegrity(coverage []Coverage, fixtureID, epoch int64) bool {
	for _, c := range coverage {
		if c.FixtureID == fixtureID && c.Epoch == epoch {
			return !integritySince(c.State).IsZero()
		}
	}
	return false
}
