// Source health correlates authority-scoped onsets and requires fresh whole-coverage recovery rather than counting one busy fixture's packets.
package footballhealth

import (
	"sort"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
)

// Coverage is one current active native authority, including unobserved readers.
type Coverage struct {
	FixtureID int64
	Epoch     int64
	Ready     bool
	// AcceptedAt advances only for a committed ordered source delivery, never a
	// DB-only health assessment. LastAt is deliberately not upstream evidence.
	AcceptedAt time.Time
	State      State
}

// Episode is one fixture/authority integrity-family onset, never a packet count.
type Episode struct {
	FixtureID int64
	Epoch     int64
	Since     time.Time
}

// Probe is a time-spaced, fresh observation of every current active authority.
type Probe struct{ At time.Time }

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
		if p.At.IsZero() || p.At.After(s.LastAt) || (!before.IsZero() && p.At.Sub(before) < RoundInterval) {
			return ErrInvalid
		}
		before = p.At
	}
	return nil
}

// AssessSource advances at most one thirty-second assessment. Recovery probes
// also require new accepted evidence from every covered authority since the
// prior probe, so a busy stream or a DB-only safety tick cannot certify peers.
func AssessSource(previous SourceState, at time.Time, coverage []Coverage) (SourceState, bool, error) {
	if previous.Validate() != nil || at.IsZero() || len(coverage) > MaxFixtures || at.Before(previous.LastAt) {
		return SourceState{}, false, ErrInvalid
	}
	seen := make(map[int64]int64, len(coverage))
	for _, c := range coverage {
		if c.FixtureID < 1 || c.Epoch < 1 || seen[c.FixtureID] != 0 || c.State.Validate() != nil || c.State.LastAt.After(at) || c.AcceptedAt.After(at) || (c.Ready && (c.State.Version == 0 || c.AcceptedAt.IsZero())) {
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
	complete := len(coverage) > 0
	fresh := true
	newConflict := false
	var lastProbe time.Time
	if len(next.Probes) > 0 {
		lastProbe = next.Probes[len(next.Probes)-1].At
	}
	for _, c := range coverage {
		ready := c.Ready && c.State.Ready && c.State.Known && c.State.Version == Version && at.Sub(c.AcceptedAt) <= providerintegrity.ObservationGapLimit
		if ready {
			next.Ready++
		}
		complete = complete && ready && c.State.Complete
		fresh = fresh && c.AcceptedAt.After(lastProbe)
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
	if len(next.Recent) >= 2 && newConflict {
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
		if !complete || newConflict {
			next.Probes = nil
		} else if fresh {
			if len(next.Probes) > 0 && at.Sub(next.Probes[len(next.Probes)-1].At) > providerintegrity.ObservationGapLimit {
				next.Probes = nil
			}
			next.Probes = append(next.Probes, Probe{At: at.UTC()})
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
