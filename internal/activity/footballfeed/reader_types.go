// Reader activity ports keep native acquisition separate from canonical reconciliation and effect dispatch.
package footballfeed

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/espn"
)

// ReadFootballFeedInput pins one owner and one logical activity token; retries cannot invent another source session.
type ReadFootballFeedInput struct {
	Authority  football.SourceAuthority
	League     string
	SessionID  uuid.UUID
	RetryDelay time.Duration
}

// ReadFootballFeedOutput returns durable recovery controls, never vendor error strings or packet bodies.
type ReadFootballFeedOutput struct {
	RetryNotBefore *time.Time
	AccessRefused  bool
	Failure        football.SourceFailureReason
	Stable         bool
	Stop           bool
}

// FootballReader owns serial native updates until the sink or its owning context stops the run.
type FootballReader interface {
	Run(context.Context, espn.ReaderTopic, func(espn.ReaderUpdate) error) error
}

// ReaderSourceStore keeps acquisition admission, recovery controls and ordered evidence in one durable adapter.
type ReaderSourceStore interface {
	CurrentSourceState(context.Context, int64) (football.SourceState, error)
	ClaimSourceSession(context.Context, football.SourceAuthority, int64, uuid.UUID, time.Duration) (football.SourceState, error)
	PersistSourceDelivery(context.Context, football.SourceFence, football.SourceDelivery, time.Duration) (football.SourceState, error)
	ReleaseSourceSession(context.Context, football.SourceFence) error
}

// ReaderFixtureStore supplies canonical parent identity without permitting fixture mutation.
type ReaderFixtureStore interface {
	Get(context.Context, int64) (*fixture.Fixture, error)
}

// ReaderIdentityStore proves orientation and competition through reviewed source references, never names.
type ReaderIdentityStore interface {
	ResolveTeam(context.Context, football.Source, football.TeamID) (int, error)
	ResolveCompetition(context.Context, football.Source, football.CompetitionID) (int, error)
}

// ReaderNotifier sends advisory dirty-state signals; the owner's DB watchdog remains the recovery path.
type ReaderNotifier interface {
	SignalWorkflow(context.Context, string, string, string, any) error
}

// FeedManagement reads current eligibility and the durable reviewed reader route.
// Narrow component tests may omit it; production composition supplies it.
type FeedManagement interface {
	CurrentFixtureFeed(context.Context, football.SourceAuthority) (*football.FeedTarget, error)
}

// ReaderActivities owns no shared mutable session state and never performs canonical or downstream work.
type ReaderActivities struct {
	Reader     FootballReader
	Sources    ReaderSourceStore
	Fixtures   ReaderFixtureStore
	Identities ReaderIdentityStore
	Notifier   ReaderNotifier
	Management FeedManagement
	// DestructiveAllowed is the application's default-off cap, not source trust.
	// SQL intersects ready delivery credit with current enforced health.
	DestructiveAllowed bool
	// TerminalGracePeriod limits slow retries to already-finished matches.
	TerminalGracePeriod time.Duration
	// Now measures retry timing only, not event confirmation or source leases.
	Now func() time.Time
}
