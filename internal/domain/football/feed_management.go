// Feed management separates reviewed source ownership and tracking eligibility from transport sessions.
package football

import (
	"context"
	"regexp"
	"time"
)

// DefaultUnstartedGrace keeps delayed kickoffs at live cadence for six hours.
// Older never-started fixtures remain discoverable at the staging cadence.
const DefaultUnstartedGrace = 6 * time.Hour

// MaximumManagedFixtures bounds complete controller inventories at both storage and activity boundaries.
const MaximumManagedFixtures = 1000

var feedLeaguePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,15}(?:\.[a-z0-9_]{1,32}){1,3}$`)
var feedMatchPattern = regexp.MustCompile(`^[1-9][0-9]{0,11}$`)

// ValidFeedRoute accepts only the reviewed ESPN topic identifiers, never URLs.
func ValidFeedRoute(ref MatchRef, league string) bool {
	return ref.Source == SourceESPN && len(league) <= 64 && feedLeaguePattern.MatchString(league) && feedMatchPattern.MatchString(string(ref.ID))
}

// FeedPolicy supplies one explicit eligibility clock and bounded product windows.
type FeedPolicy struct {
	At               time.Time
	ActivationWindow time.Duration
	UnstartedGrace   time.Duration
}

// Validate rejects missing policy rather than silently interpreting zero as immediate retirement.
func (p FeedPolicy) Validate() error {
	if p.At.IsZero() || p.ActivationWindow < 0 || p.ActivationWindow > 24*time.Hour || p.UnstartedGrace <= 0 || p.UnstartedGrace > 24*time.Hour {
		return ErrSourceConflict
	}
	return nil
}

// UnstartedDue bounds expensive tracking without treating postponement as deletion or completion.
func (p FeedPolicy) UnstartedDue(kickoff time.Time) bool {
	return !kickoff.After(p.At.Add(p.ActivationWindow)) && !p.At.After(kickoff.Add(p.UnstartedGrace))
}

// FeedTarget identifies one durable owner and its verified competition route.
type FeedTarget struct {
	Authority SourceAuthority
	League    string
}

// FixtureTransfer requires a per-fixture operator review, not a global provider toggle.
// Match proves oriented canonical parents and route; the attestation covers
// never-played history that a current NS or 0–0 observation cannot establish.
type FixtureTransfer struct {
	Binding             FixtureBinding
	ExpectedEpoch       int64
	Match               Match
	ObservedAt          time.Time
	NeverPlayedReviewed bool
}

// FeedManager is the native onboarding boundary; it performs no network or workflow effects.
type FeedManager interface {
	PrepareFixtureFeed(context.Context, FixtureBinding, FeedPolicy) (*FeedTarget, error)
	ReviewFixtureTransfer(context.Context, FixtureTransfer, FeedPolicy) (*FeedTarget, error)
	ListFixtureFeedCandidates(context.Context, time.Time, time.Duration) ([]FixtureBinding, error)
	CurrentFixtureFeed(context.Context, SourceAuthority) (*FeedTarget, error)
	ListFixtureScheduleRefresh(context.Context, time.Time) ([]FixtureBinding, error)
	RefreshFixtureSchedule(context.Context, Match, time.Time, FeedPolicy) (FixtureImportResult, error)
}

// MatchProvesPlay retains affirmative history independently of later status regressions.
func MatchProvesPlay(match Match) bool {
	switch match.Phase {
	case PhasePlaying, PhaseInterval, PhaseShootout, PhaseFinished:
		return true
	}
	return positiveFeedFact(match.Clock.Minute) || positiveFeedFact(match.Clock.Extra) ||
		positiveFeedFact(match.Score.Home) || positiveFeedFact(match.Score.Away) ||
		positiveFeedFact(match.Shootout.Home) || positiveFeedFact(match.Shootout.Away)
}

// ObservationProvesPlay includes positive tracked incidents even while the header lags.
func ObservationProvesPlay(observation Observation) bool {
	if MatchProvesPlay(observation.Match) {
		return true
	}
	for _, incident := range observation.Inventory.Incidents {
		if incident.Trackable() && incident.State != IncidentWithdrawn {
			return true
		}
	}
	return false
}

// positiveFeedFact distinguishes an explicitly positive fact from known zero or unavailable data.
func positiveFeedFact(value *int) bool { return value != nil && *value > 0 }
