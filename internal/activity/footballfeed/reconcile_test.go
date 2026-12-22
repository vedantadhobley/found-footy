// Native owner activity tests cover compact work, source controls and fresh discovery dispatch without transport dependencies.
package footballfeed

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// fakeNativeSources controls durable reads independently of the activity's input identities.
type fakeNativeSources struct {
	state          football.SourceState
	stateErr       error
	reconciled     pg.NativeReconcileResult
	reconcileErr   error
	reconcileCalls int
	options        pg.NativeReconcileOptions
	event          *event.Event
	eventErr       error
	eventCalls     int
	cleanup        []uuid.UUID
	cleanupErr     error
}

// NativeSourceCleanupEventIDs retains teardown work independently of reader readiness.
func (f *fakeNativeSources) NativeSourceCleanupEventIDs(context.Context, football.SourceAuthority) ([]uuid.UUID, error) {
	return f.cleanup, f.cleanupErr
}

// CurrentSourceState supplies bounded source state without a live reader.
func (f *fakeNativeSources) CurrentSourceState(context.Context, int64) (football.SourceState, error) {
	return f.state, f.stateErr
}

// ReconcileSourceFixture records the runtime session fence passed to canonical storage.
func (f *fakeNativeSources) ReconcileSourceFixture(_ context.Context, _ football.SourceAuthority, options pg.NativeReconcileOptions) (pg.NativeReconcileResult, error) {
	f.reconcileCalls++
	f.options = options
	return f.reconciled, f.reconcileErr
}

// NativeSourceDiscoveryEvent models current canonical work rather than a captured reconcile payload.
func (f *fakeNativeSources) NativeSourceDiscoveryEvent(context.Context, football.SourceAuthority, uuid.UUID, uuid.UUID) (*event.Event, error) {
	f.eventCalls++
	return f.event, f.eventErr
}

// fakeNativeFixtures supplies processing state separately from acquisition readiness.
type fakeNativeFixtures struct {
	fixture *fixture.Fixture
	err     error
}

// Get returns the test's current processing state.
func (f fakeNativeFixtures) Get(context.Context, int64) (*fixture.Fixture, error) {
	return f.fixture, f.err
}

// fakeNativeSpawner records the exact immutable input supplied to the shared pipeline.
type fakeNativeSpawner struct {
	id    string
	input discoverycontract.EventWorkflowInput
	calls int
	err   error
}

// SpawnEvent mirrors the existing idempotent Temporal spawner boundary.
func (s *fakeNativeSpawner) SpawnEvent(_ context.Context, id string, input discoverycontract.EventWorkflowInput) error {
	s.id, s.input, s.calls = id, input, s.calls+1
	return s.err
}

// nativeActivityFixture supplies only authoritative metadata needed by these activity boundaries.
func nativeActivityFixture() (*ReconcileActivities, *fakeNativeSources, football.SourceAuthority, uuid.UUID) {
	authority := football.SourceAuthority{FixtureBinding: football.FixtureBinding{FixtureID: 41, Match: football.MatchRef{Source: football.SourceESPN, ID: "match"}}, Epoch: 1}
	session := uuid.New()
	sources := &fakeNativeSources{state: football.SourceState{Fence: football.SourceFence{Authority: authority, SessionID: session}, SourceDelivery: football.SourceDelivery{State: football.AcquisitionReady, Ordinal: 4, Observation: &football.Observation{}}}}
	activities := &ReconcileActivities{Sources: sources, Fixtures: fakeNativeFixtures{fixture: &fixture.Fixture{ID: 41, State: fixture.StateActive}}}
	return activities, sources, authority, session
}

// TestReconcileFootballFeedReturnsCompactCurrentWork preserves recovery work even
// when this retry made no new canonical mutation.
func TestReconcileFootballFeedReturnsCompactCurrentWork(t *testing.T) {
	a, sources, authority, session := nativeActivityFixture()
	a.FleetEnabled = true
	warm, discover, cleanup := uuid.New(), uuid.New(), uuid.New()
	deadline := time.Now().Add(time.Minute)
	sources.reconciled = pg.NativeReconcileResult{Fence: sources.state.Fence, Ordinal: 4, EventsToWarm: []*event.Event{{ID: warm}}, EventsToDiscover: []*event.Event{{ID: discover}}, CleanupEventIDs: []uuid.UUID{cleanup}, NextDeadline: &deadline, Pending: true}
	out, err := a.ReconcileFootballFeed(context.Background(), ReconcileFootballFeedInput{Authority: authority, SessionID: session})
	require.NoError(t, err)
	require.True(t, out.Ready)
	require.True(t, out.FleetEnabled)
	require.False(t, out.Stop)
	require.True(t, out.Pending)
	require.False(t, out.PublicChanged)
	require.Equal(t, []uuid.UUID{warm}, out.WarmEventIDs)
	require.Equal(t, []uuid.UUID{discover}, out.DiscoverEventIDs)
	require.Equal(t, []uuid.UUID{cleanup}, out.CleanupEventIDs)
	require.Equal(t, &deadline, out.NextDeadline)
	require.Equal(t, session, sources.options.ExpectedSessionID)
	require.False(t, sources.options.DestructiveAllowed, "native enforcement is not silently enabled")
}

// TestReconcileBrowserOwnershipProtocol keeps explicit browser work out of
// legacy dispatch even when the reader is unavailable during removal.
func TestReconcileBrowserOwnershipProtocol(t *testing.T) {
	a, sources, authority, session := nativeActivityFixture()
	a.FleetEnabled, a.OwnedBrowser = true, true
	in := ReconcileFootballFeedInput{Authority: authority, SessionID: session}
	for _, state := range []football.AcquisitionState{football.AcquisitionReady, football.AcquisitionUnavailable} {
		sources.state.State = state
		out, err := a.ReconcileFootballFeed(t.Context(), in)
		require.NoError(t, err)
		require.True(t, out.OwnedBrowser)
		require.False(t, out.FleetEnabled)
	}
	a.FleetEnabled = false
	out, err := a.ReconcileFootballFeed(t.Context(), in)
	require.NoError(t, err)
	require.False(t, out.OwnedBrowser)
	require.False(t, out.FleetEnabled)
}

// TestReconcileFootballFeedWaitsForQueuedOrRecoveringReader never stops an owner
// merely because its next reader has not claimed yet or is in a recovery hold.
func TestReconcileFootballFeedWaitsForQueuedOrRecoveringReader(t *testing.T) {
	for _, scenario := range []string{"queued", "catchup", "refusal", "retry"} {
		t.Run(scenario, func(t *testing.T) {
			a, sources, authority, session := nativeActivityFixture()
			sources.cleanup = []uuid.UUID{uuid.New()}
			switch scenario {
			case "queued":
				sources.state.Fence.SessionID = uuid.New()
			case "catchup":
				sources.state.State = football.AcquisitionCatchingUp
			case "refusal":
				sources.state.AccessRefused = true
			case "retry":
				sources.state.State = football.AcquisitionUnavailable
				until := time.Now().Add(time.Hour)
				sources.state.RetryNotBefore = &until
			}
			out, err := a.ReconcileFootballFeed(context.Background(), ReconcileFootballFeedInput{Authority: authority, SessionID: session})
			require.NoError(t, err)
			require.False(t, out.Ready)
			require.False(t, out.Stop)
			require.Equal(t, sources.state.RetryNotBefore, out.RetryNotBefore)
			require.Equal(t, sources.state.AccessRefused, out.AccessRefused)
			require.Equal(t, sources.cleanup, out.CleanupEventIDs, "readiness gaps cannot lose committed removals")
			require.Zero(t, sources.reconcileCalls)
		})
	}
}

// TestReconcileFootballFeedStopsBeforeReadiness checks fixture and authority
// terminal conditions even when no ready source observation is available.
func TestReconcileFootballFeedStopsBeforeReadiness(t *testing.T) {
	for _, scenario := range []string{"inactive", "missing fixture", "missing authority", "changed authority"} {
		t.Run(scenario, func(t *testing.T) {
			a, sources, authority, session := nativeActivityFixture()
			sources.cleanup = []uuid.UUID{uuid.New()}
			sources.state.State = football.AcquisitionUnavailable
			switch scenario {
			case "inactive":
				a.Fixtures = fakeNativeFixtures{fixture: &fixture.Fixture{State: fixture.StateCompleted}}
			case "missing fixture":
				a.Fixtures = fakeNativeFixtures{err: fixture.ErrNotFound}
			case "missing authority":
				sources.stateErr = football.ErrSourceNotFound
			case "changed authority":
				sources.state.Fence.Authority.Epoch++
			}
			out, err := a.ReconcileFootballFeed(context.Background(), ReconcileFootballFeedInput{Authority: authority, SessionID: session})
			require.NoError(t, err)
			require.True(t, out.Stop)
			require.False(t, out.Ready)
			require.Equal(t, sources.cleanup, out.CleanupEventIDs, "shutdown still returns historical teardown work")
			require.Zero(t, sources.reconcileCalls)
		})
	}
}

// TestReconcileFootballFeedReadinessRace returns controls rather than an old
// success result when storage rejects the runtime reader token.
func TestReconcileFootballFeedReadinessRace(t *testing.T) {
	a, sources, authority, session := nativeActivityFixture()
	sources.reconcileErr = football.ErrSourceFence
	out, err := a.ReconcileFootballFeed(context.Background(), ReconcileFootballFeedInput{Authority: authority, SessionID: session})
	require.NoError(t, err)
	require.False(t, out.Ready)
	require.False(t, out.Stop)
	require.Equal(t, 1, sources.reconcileCalls)
	sources.reconcileErr = errors.New("database failed")
	_, err = a.ReconcileFootballFeed(context.Background(), ReconcileFootballFeedInput{Authority: authority, SessionID: session})
	require.EqualError(t, err, "database failed")
}

// TestReconcileFootballFeedCleanupFailureCannotFinishOwner requires the owner
// to retry teardown discovery rather than silently completing its stop path.
func TestReconcileFootballFeedCleanupFailureCannotFinishOwner(t *testing.T) {
	a, sources, authority, session := nativeActivityFixture()
	a.Fixtures = fakeNativeFixtures{fixture: &fixture.Fixture{State: fixture.StateCompleted}}
	sources.cleanupErr = errors.New("cleanup read failed")
	_, err := a.ReconcileFootballFeed(context.Background(), ReconcileFootballFeedInput{Authority: authority, SessionID: session})
	require.EqualError(t, err, "cleanup read failed")
}

// TestEnsureFootballEventDiscoveryLoadsCurrentFacts supports name-only actors
// and uses the fresh canonical target rather than earlier owner state.
func TestEnsureFootballEventDiscoveryLoadsCurrentFacts(t *testing.T) {
	a, sources, authority, session := nativeActivityFixture()
	name, minute := "Current scorer", 73
	eventID := uuid.New()
	sources.event = &event.Event{ID: eventID, FixtureID: 41, Native: &event.SourceBinding{OccurrenceID: uuid.New(), Generation: 2}, Player: event.Player{Name: &name}, Team: event.Team{ID: 12, Name: "Current team"}, Minute: &minute, Period: football.PeriodSecondHalf, DownstreamTriggered: true}
	spawner := &fakeNativeSpawner{}
	a.Spawner = spawner
	out, err := a.EnsureFootballEventDiscovery(context.Background(), EnsureFootballEventDiscoveryInput{Authority: authority, SessionID: session, EventID: eventID})
	require.NoError(t, err)
	require.True(t, out.Started)
	require.Equal(t, "event-"+eventID.String(), spawner.id)
	require.Equal(t, name, spawner.input.PlayerName)
	require.Equal(t, minute, spawner.input.Minute)
	require.Equal(t, 1, sources.eventCalls)
	spawner.err = errors.New("temporal failed")
	_, err = a.EnsureFootballEventDiscovery(context.Background(), EnsureFootballEventDiscoveryInput{Authority: authority, SessionID: session, EventID: eventID})
	require.EqualError(t, err, "temporal failed")
}

// TestEnsureFootballEventDiscoveryRejectsStaleWork does not spawn obsolete work
// after a source fence, removal or completed-checklist eligibility change.
func TestEnsureFootballEventDiscoveryRejectsStaleWork(t *testing.T) {
	a, sources, authority, session := nativeActivityFixture()
	spawner := &fakeNativeSpawner{}
	a.Spawner = spawner
	for _, err := range []error{nil, football.ErrSourceFence, football.ErrSourceNotFound} {
		sources.eventErr = err
		out, gotErr := a.EnsureFootballEventDiscovery(context.Background(), EnsureFootballEventDiscoveryInput{Authority: authority, SessionID: session, EventID: uuid.New()})
		require.NoError(t, gotErr)
		require.False(t, out.Started)
	}
	require.Zero(t, spawner.calls)
}
