// Native health types retain bounded causal evidence independently of transport claims and canonical event generations.
package footballhealth

import (
	"errors"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
)

const (
	Version       = 1
	MaxFixtures   = 1024
	MaxPlays      = 4096
	MaxRecent     = 32
	RoundInterval = 30 * time.Second
)

// ErrInvalid rejects unsupported persisted versions, malformed facts and backwards evidence.
var ErrInvalid = errors.New("football health: invalid evidence")

// Play identifies a canonical source occurrence without relying on player attribution.
type Play struct {
	ID     football.PlayID
	TeamID football.TeamID
	Kind   football.Kind
	Clock  football.Clock
}

// Input uses database receipt time and the exact persisted reader lineage.
// Observation=nil is quiet control traffic, not an empty incident collection.
type Input struct {
	At          time.Time
	Ready       bool
	Generation  int64
	Continuity  int64
	Observation *football.Observation
	Stable      []Play
	// PendingGoals can explain an explicit withdrawal but their absence
	// is neither a stable-play loss nor evidence of cancellation.
	PendingGoals []Play
	// AssessmentOnly permits elapsed-time checks but cannot turn a retained
	// snapshot into another upstream recovery probe.
	AssessmentOnly bool
}

// CauseKind names independent restrictions; a boundary warning is diagnostic only.
type CauseKind string

const (
	CauseUnavailable CauseKind = "unavailable"
	CauseMissing     CauseKind = "missing_plays"
	CauseScore       CauseKind = "score_regressed"
	CausePhase       CauseKind = "phase_regressed"
	CauseTerminal    CauseKind = "terminal_regressed"
	CauseClock       CauseKind = "clock_regressed"
	CauseStalled     CauseKind = "clock_stalled"
	CauseBoundary    CauseKind = "boundary_warning"
)

// Recovery stores only time-spaced clock/phase probes, not every source packet.
type Recovery struct {
	At           time.Time
	ProgressAt   time.Time
	High         *football.Match
	Advances     int
	PhaseSamples int
}

// Cause retains its original comparison baseline through later shadow writes.
type Cause struct {
	Kind     CauseKind
	Since    time.Time
	Baseline *football.Match
	Missing  []Play
	Recovery Recovery
}

// Correction remembers explicit/reviewed cancellation evidence until its old
// canonical play retires. A later omission cannot erase an earlier withdrawal.
type Correction struct {
	Play    Play
	At      time.Time
	Applied bool
}

// State belongs to one authority. Claims reset continuity, not unresolved causes.
type State struct {
	Version         int
	LastAt          time.Time
	Generation      int64
	Continuity      int64
	Ready           bool
	Known           bool
	Complete        bool
	Match           *football.Match
	ObservedPhase   football.Phase
	ObservedPeriod  football.Period
	ContinuousSince time.Time
	ProgressAt      time.Time
	Causes          []Cause
	Corrections     []Correction
}

// Policy composes acquisition, observation availability and independent causes.
// Partial data cannot prove omission but does not invalidate explicit withdrawal.
func (s State) Policy() providerintegrity.MutationPolicy {
	if !s.Ready {
		return providerintegrity.PolicyRejected
	}
	if !s.Known || s.Match == nil {
		return providerintegrity.PolicyPositiveOnly
	}
	for _, cause := range s.Causes {
		if cause.Kind != CauseBoundary {
			return providerintegrity.PolicyPositiveOnly
		}
	}
	return providerintegrity.PolicyTrusted
}

// Validate refuses malformed stored evidence instead of silently resetting trust.
func (s State) Validate() error {
	if s.Version == 0 {
		if s.LastAt.IsZero() && s.Generation == 0 && s.Continuity == 0 && !s.Ready && !s.Known && !s.Complete && s.Match == nil && s.ObservedPhase == "" && s.ObservedPeriod == "" && s.ContinuousSince.IsZero() && s.ProgressAt.IsZero() && len(s.Causes) == 0 && len(s.Corrections) == 0 {
			return nil
		}
		return ErrInvalid
	}
	if s.Version != Version || s.LastAt.IsZero() || s.Generation < 1 || s.Continuity < 0 ||
		len(s.Causes) > 8 || len(s.Corrections) > MaxPlays || s.ContinuousSince.After(s.LastAt) || s.ProgressAt.After(s.LastAt) {
		return ErrInvalid
	}
	if s.Match != nil && (s.Match.Validate() != nil || s.Match.Ref.Source != football.SourceESPN) {
		return ErrInvalid
	}
	if s.Known && (s.Match == nil || s.Match.Phase == football.PhaseUnknown) {
		return ErrInvalid
	}
	seen := make(map[CauseKind]bool, len(s.Causes))
	for _, cause := range s.Causes {
		if !validCause(cause.Kind) || seen[cause.Kind] || cause.Since.IsZero() || cause.Since.After(s.LastAt) ||
			len(cause.Missing) > MaxPlays || cause.Recovery.At.After(s.LastAt) || cause.Recovery.ProgressAt.After(s.LastAt) ||
			cause.Recovery.Advances < 0 || cause.Recovery.Advances > 2 || cause.Recovery.PhaseSamples < 0 || cause.Recovery.PhaseSamples > 3 {
			return ErrInvalid
		}
		seen[cause.Kind] = true
		if cause.Kind != CauseUnavailable && cause.Baseline == nil {
			return ErrInvalid
		}
		if cause.Baseline != nil && cause.Baseline.Validate() != nil {
			return ErrInvalid
		}
		if cause.Recovery.High != nil && cause.Recovery.High.Validate() != nil {
			return ErrInvalid
		}
		for _, m := range []*football.Match{cause.Baseline, cause.Recovery.High} {
			if m != nil && s.Match != nil && (m.Ref != s.Match.Ref || m.Home.ID != s.Match.Home.ID || m.Away.ID != s.Match.Away.ID || m.Competition.ID != s.Match.Competition.ID) {
				return ErrInvalid
			}
		}
		if !validPlays(cause.Missing, s.Match) {
			return ErrInvalid
		}
	}
	seenCorrection := make(map[football.PlayID]bool, len(s.Corrections))
	for _, c := range s.Corrections {
		if c.At.IsZero() || c.At.After(s.LastAt) || seenCorrection[c.Play.ID] || !validPlays([]Play{c.Play}, s.Match) {
			return ErrInvalid
		}
		seenCorrection[c.Play.ID] = true
	}
	return nil
}

// validCause rejects unrecognized persistent policy meaning.
func validCause(kind CauseKind) bool {
	switch kind {
	case CauseUnavailable, CauseMissing, CauseScore, CausePhase, CauseTerminal, CauseClock, CauseStalled, CauseBoundary:
		return true
	}
	return false
}

// validPlays bounds accepted keys and checks clock/team facts without actor requirements.
func validPlays(plays []Play, match *football.Match) bool {
	if len(plays) > MaxPlays {
		return false
	}
	seen := make(map[football.PlayID]bool, len(plays))
	for _, p := range plays {
		if p.ID == "" || len(p.ID) > 200 || seen[p.ID] || p.TeamID == "" ||
			(p.Kind != football.KindGoal && p.Kind != football.KindDismissal && p.Kind != football.KindMissedPenalty) || p.Clock.Validate() != nil {
			return false
		}
		if match != nil && p.TeamID != match.Home.ID && p.TeamID != match.Away.ID {
			return false
		}
		seen[p.ID] = true
	}
	return true
}
