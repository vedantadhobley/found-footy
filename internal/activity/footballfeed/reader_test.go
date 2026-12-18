// Reader activity regressions use fake ports and Temporal's in-process harness, never provider or production connections.
package footballfeed

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"

	contract "github.com/vedantadhobley/found-footy/internal/contract/footballfeed"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"
	"github.com/vedantadhobley/found-footy/internal/infra/espn"
)

// fakeFootballReader delegates a bounded, serial stream without network acquisition or reconnect waits.
type fakeFootballReader struct {
	run   func(context.Context, espn.ReaderTopic, func(espn.ReaderUpdate) error) error
	calls int
}

// Run captures whether admission entered acquisition before invoking the controlled stream.
func (f *fakeFootballReader) Run(ctx context.Context, topic espn.ReaderTopic, sink func(espn.ReaderUpdate) error) error {
	f.calls++
	return f.run(ctx, topic, sink)
}

// readerStoreFake models just the ordered-store contracts required by this activity.
type readerStoreFake struct {
	state          football.SourceState
	deliveries     []football.SourceDelivery
	claims         int
	releases       int
	expected       int64
	claimedLease   time.Duration
	claimErr       error
	onClaim        func()
	persistErr     error
	releaseErr     error
	cleanupHealthy bool
	bounded        bool
}

// CurrentSourceState returns effective ownership without manufacturing a source lease.
func (f *readerStoreFake) CurrentSourceState(ctx context.Context, _ int64) (football.SourceState, error) {
	_, f.bounded = ctx.Deadline()
	return f.state, nil
}

// ClaimSourceSession records admission and returns durable held controls without acquiring a session.
func (f *readerStoreFake) ClaimSourceSession(ctx context.Context, authority football.SourceAuthority, expected int64, session uuid.UUID, lease time.Duration) (football.SourceState, error) {
	f.claims++
	f.expected, f.claimedLease = expected, lease
	if f.claimErr != nil {
		return f.state, f.claimErr
	}
	f.state.Fence = football.SourceFence{Authority: authority, Generation: expected + 1, SessionID: session}
	f.state.SourceDelivery = football.SourceDelivery{State: football.AcquisitionCatchingUp}
	if f.onClaim != nil {
		f.onClaim()
	}
	return f.state, nil
}

// PersistSourceDelivery commits an ordinal only after any injected storage failure has been excluded.
func (f *readerStoreFake) PersistSourceDelivery(ctx context.Context, fence football.SourceFence, d football.SourceDelivery, lease time.Duration) (football.SourceState, error) {
	if f.persistErr != nil {
		return football.SourceState{}, f.persistErr
	}
	if ctx.Err() != nil || fence != f.state.Fence || d.Ordinal != f.state.Ordinal+1 || lease != readerLease {
		return football.SourceState{}, football.ErrSourceFence
	}
	previous := f.state.Observation
	if d.Observation != nil && !reflect.DeepEqual(previous, d.Observation) {
		f.state.Revision++
	}
	f.deliveries = append(f.deliveries, d)
	f.state.SourceDelivery = d
	if d.Observation == nil {
		f.state.Observation = previous
	}
	if d.Failure != nil {
		f.state.LastFailure = d.Failure.Reason
		if d.Failure.RetryAfter > 0 {
			at := time.Date(2026, 11, 15, 18, 0, 0, 0, time.UTC).Add(d.Failure.RetryAfter)
			f.state.RetryNotBefore = &at
		}
		f.state.AccessRefused = d.Failure.Reason == football.SourceFailureAccess
	}
	return f.state, nil
}

// ReleaseSourceSession verifies cleanup survives cancellation and never targets another fence.
func (f *readerStoreFake) ReleaseSourceSession(ctx context.Context, fence football.SourceFence) error {
	f.releases++
	f.cleanupHealthy = ctx.Err() == nil
	if fence != f.state.Fence {
		return football.ErrSourceFence
	}
	return f.releaseErr
}

// readerFixturesFake supplies canonical parent/lifecycle data without domain inference.
type readerFixturesFake struct {
	fixture *fixture.Fixture
	err     error
}

// Get returns the selected fixture or an injected storage error.
func (f *readerFixturesFake) Get(context.Context, int64) (*fixture.Fixture, error) {
	return f.fixture, f.err
}

// readerIdentitiesFake exposes only explicit reviewed mappings and counts per-Run cache reads.
type readerIdentitiesFake struct {
	teams       map[football.TeamID]int
	league      int
	teamCalls   int
	leagueCalls int
	err         error
}

// ResolveTeam never joins by a display name.
func (f *readerIdentitiesFake) ResolveTeam(_ context.Context, _ football.Source, id football.TeamID) (int, error) {
	f.teamCalls++
	if f.err != nil {
		return 0, f.err
	}
	idValue, ok := f.teams[id]
	if !ok {
		return 0, football.ErrSourceNotFound
	}
	return idValue, nil
}

// ResolveCompetition records a typed lookup independent of fixture ordering.
func (f *readerIdentitiesFake) ResolveCompetition(context.Context, football.Source, football.CompetitionID) (int, error) {
	f.leagueCalls++
	return f.league, f.err
}

// readerNotifierFake records compact owner signals and can prove failures are advisory.
type readerNotifierFake struct {
	wakes  []contract.Wake
	runIDs []string
	err    error
}

// SignalWorkflow captures only the shared wake contract.
func (f *readerNotifierFake) SignalWorkflow(_ context.Context, _, runID, signal string, argument any) error {
	if signal != contract.ChangedSignal {
		return errors.New("unexpected signal contract")
	}
	f.wakes = append(f.wakes, argument.(contract.Wake))
	f.runIDs = append(f.runIDs, runID)
	return f.err
}

// readerFixture builds one coherent native match, source owner and fake dependency set.
func readerFixture() (*ReaderActivities, ReadFootballFeedInput, *readerStoreFake, *espn.Result) {
	ref := football.MatchRef{Source: football.SourceESPN, ID: "401915306"}
	in := ReadFootballFeedInput{Authority: football.SourceAuthority{
		FixtureBinding: football.FixtureBinding{FixtureID: 9711, Match: ref}, Epoch: 1},
		League: "eng.1", SessionID: uuid.New(), RetryDelay: 5 * time.Second}
	store := &readerStoreFake{state: football.SourceState{Fence: football.SourceFence{Authority: in.Authority},
		SourceDelivery: football.SourceDelivery{State: football.AcquisitionUnavailable}}}
	result := &espn.Result{Observation: football.Observation{Match: football.Match{
		Ref: ref, Kickoff: time.Date(2026, 11, 15, 18, 0, 0, 0, time.UTC),
		Home: football.Team{ID: "home", Name: "Home"}, Away: football.Team{ID: "away", Name: "Away"},
		Competition: football.Competition{ID: "league"}, Phase: football.PhasePlaying},
		Inventory: football.IncidentInventory{State: football.InventoryComplete, Incidents: []football.Incident{}}}}
	acts := &ReaderActivities{Reader: &fakeFootballReader{}, Sources: store,
		Fixtures: &readerFixturesFake{fixture: &fixture.Fixture{ID: 9711, State: fixture.StateActive,
			Home: fixture.Team{ID: 40}, Away: fixture.Team{ID: 42}, League: fixture.League{ID: 39}}},
		Identities: &readerIdentitiesFake{teams: map[football.TeamID]int{"home": 40, "away": 42}, league: 39},
		Notifier:   &readerNotifierFake{}}
	return acts, in, store, result
}

// readerUpdate supplies explicit native lineage without asserting source freshness from its timestamp.
func readerUpdate(state espn.ReaderState, delivery espn.ReaderDelivery, wire int64, snapshot *espn.Result) espn.ReaderUpdate {
	return espn.ReaderUpdate{State: state, Delivery: delivery, Continuity: 1, WireMID: wire,
		CheckpointMID: min(wire, 10), ReceivedAt: time.Now().UTC(), Snapshot: snapshot}
}

// executeReader invokes the public activity through a real in-process Temporal activity context.
func executeReader(t *testing.T, acts *ReaderActivities, in ReadFootballFeedInput, workflowID string, stop chan struct{}) (ReadFootballFeedOutput, error) {
	t.Helper()
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.SetStartWorkflowOptions(client.StartWorkflowOptions{ID: workflowID})
	if stop != nil {
		env.SetWorkerStopChannel(stop)
	}
	env.RegisterActivity(acts.ReadFootballFeed)
	env.ExecuteWorkflow(func(ctx workflow.Context) (ReadFootballFeedOutput, error) {
		ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
			StartToCloseTimeout: 6 * time.Hour, HeartbeatTimeout: 30 * time.Second,
			RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 1}})
		var output ReadFootballFeedOutput
		err := workflow.ExecuteActivity(ctx, acts.ReadFootballFeed, in).Get(ctx, &output)
		return output, err
	})
	require.True(t, env.IsWorkflowCompleted())
	if err := env.GetWorkflowError(); err != nil {
		return ReadFootballFeedOutput{}, err
	}
	var output ReadFootballFeedOutput
	require.NoError(t, env.GetWorkflowResult(&output))
	return output, nil
}

// TestExpiredFinalReaderParksAfterDurableFailure verifies the existing
// watchdog hold is committed before the owner releases its reader lane.
func TestExpiredFinalReaderParksAfterDurableFailure(t *testing.T) {
	for _, tc := range []struct {
		name            string
		reason          espn.ReaderFailure
		age, hint, want time.Duration
		terminal, park  bool
	}{
		{"expired", espn.FailureProtocol, time.Hour, 0, time.Hour, true, true},
		{"longer hint", espn.FailureCatchUp, 2 * time.Hour, 3 * time.Hour, 3 * time.Hour, true, true},
		{"in grace", espn.FailureProtocol, 59 * time.Minute, 0, 5 * time.Second, true, false},
		{"unaccepted", espn.FailureProtocol, 2 * time.Hour, 0, 5 * time.Second, false, false},
		{"access", espn.FailureAccess, 2 * time.Hour, 0, 0, true, false},
		{"cancellation", espn.FailureCanceled, 2 * time.Hour, 0, 0, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, in, store, _ := readerFixture()
			a.TerminalGracePeriod = time.Hour
			now := time.Date(2026, 11, 15, 18, 0, 0, 0, time.UTC)
			a.Now = func() time.Time { return now }
			at := now.Add(-tc.age)
			store.state.TerminalSince = &at
			if tc.terminal {
				f := a.Fixtures.(*readerFixturesFake).fixture
				f.APIStatus.Short = apifootball.StatusFullTime
				f.TerminalObservedAt = &at
			}
			a.Reader.(*fakeFootballReader).run = func(_ context.Context, _ espn.ReaderTopic, sink func(espn.ReaderUpdate) error) error {
				failure := readerUpdate(espn.ReaderUnavailable, espn.DeliveryFailure, 0, nil)
				failure.Failure = &espn.ReaderError{Reason: tc.reason, RetryAfter: tc.hint}
				return sink(failure)
			}
			out, err := executeReader(t, a, in, contract.FeedWorkflowID(in.Authority), nil)
			require.NoError(t, err)
			require.Equal(t, tc.park, out.Stop)
			require.Equal(t, tc.want, store.deliveries[0].Failure.RetryAfter)
			require.Equal(t, store.state.RetryNotBefore, out.RetryNotBefore)
			require.Equal(t, 1, store.releases)
		})
	}
}

// TestReaderActivityPersistsBeforeYieldAndCoalescesSignals pins the normal document/control/failure bridge.
func TestReaderActivityPersistsBeforeYieldAndCoalescesSignals(t *testing.T) {
	a, in, store, snapshot := readerFixture()
	in.RetryDelay = time.Minute
	notifier := a.Notifier.(*readerNotifierFake)
	notifier.err = errors.New("notification unavailable")
	readyAt := time.Now()
	clock := readyAt
	a.Now = func() time.Time { return clock }
	continued := false
	a.Reader.(*fakeFootballReader).run = func(_ context.Context, topic espn.ReaderTopic, sink func(espn.ReaderUpdate) error) error {
		if topic.League != in.League || topic.MatchID != in.Authority.Match.ID {
			return errors.New("wrong route")
		}
		for _, update := range []espn.ReaderUpdate{
			readerUpdate(espn.ReaderCatchingUp, espn.DeliverySession, 0, nil),
			readerUpdate(espn.ReaderCatchingUp, espn.DeliveryCheckpoint, 10, snapshot),
			readerUpdate(espn.ReaderReady, espn.DeliveryReplay, 11, nil),
			readerUpdate(espn.ReaderReady, espn.DeliveryHeartbeat, 11, nil),
			readerUpdate(espn.ReaderReady, espn.DeliveryNoop, 12, nil),
		} {
			if err := sink(update); err != nil {
				return err
			}
		}
		clock = readyAt.Add(time.Minute)
		failure := readerUpdate(espn.ReaderUnavailable, espn.DeliveryFailure, 12, nil)
		failure.Failure = &espn.ReaderError{Reason: espn.FailureRateLimited, RetryAfter: 20 * time.Second}
		if err := sink(failure); err != nil {
			return err
		}
		continued = true
		return nil
	}
	out, err := executeReader(t, a, in, contract.FeedWorkflowID(in.Authority), nil)
	require.NoError(t, err)
	require.False(t, continued, "failure must leave Run before internal reconnect/backoff")
	require.True(t, out.Stable)
	require.Equal(t, football.SourceFailureRateLimited, out.Failure)
	require.Equal(t, store.state.RetryNotBefore, out.RetryNotBefore)
	require.Len(t, store.deliveries, 6)
	for index, delivery := range store.deliveries {
		require.EqualValues(t, index+1, delivery.Ordinal)
		require.False(t, delivery.DestructiveAllowed)
	}
	require.Equal(t, 20*time.Second, store.deliveries[5].Failure.RetryAfter)
	require.Nil(t, store.deliveries[3].Observation, "heartbeats must not manufacture another observation")
	require.Equal(t, readerLease, store.claimedLease)
	require.True(t, store.bounded)
	require.Equal(t, 1, store.releases)
	require.True(t, store.cleanupHealthy)
	require.Len(t, notifier.wakes, 4, "claim, changed snapshot, readiness and failure only")
	require.EqualValues(t, 6, notifier.wakes[3].Ordinal)
	for _, runID := range notifier.runIDs {
		require.Equal(t, "default-test-run-id", runID, "dirty signals must not target a later owner run")
	}
}

// TestReaderActivityHealthyRunResetsPersistedBackoff drops stale owner backoff before setting the durable source deadline.
func TestReaderActivityHealthyRunResetsPersistedBackoff(t *testing.T) {
	a, in, store, snapshot := readerFixture()
	in.RetryDelay = time.Minute
	clock := time.Now()
	a.Now = func() time.Time { return clock }
	a.Reader.(*fakeFootballReader).run = func(_ context.Context, _ espn.ReaderTopic, sink func(espn.ReaderUpdate) error) error {
		for _, update := range []espn.ReaderUpdate{
			readerUpdate(espn.ReaderCatchingUp, espn.DeliverySession, 0, nil),
			readerUpdate(espn.ReaderCatchingUp, espn.DeliveryCheckpoint, 10, snapshot),
			readerUpdate(espn.ReaderReady, espn.DeliveryReplay, 11, nil),
		} {
			if err := sink(update); err != nil {
				return err
			}
		}
		clock = clock.Add(2 * time.Hour)
		failure := readerUpdate(espn.ReaderUnavailable, espn.DeliveryFailure, 11, nil)
		failure.Failure = &espn.ReaderError{Reason: espn.FailureTransport, RetryAfter: time.Second}
		return sink(failure)
	}
	out, err := executeReader(t, a, in, contract.FeedWorkflowID(in.Authority), nil)
	require.NoError(t, err)
	require.True(t, out.Stable)
	require.Equal(t, 5*time.Second, store.deliveries[3].Failure.RetryAfter)
}

// TestReaderActivityRejectsInvalidInputsAndParents prevents acquisition or persistence under the wrong identity.
func TestReaderActivityRejectsInvalidInputsAndParents(t *testing.T) {
	for _, name := range []string{"workflow", "league", "session", "source", "delay", "match", "orientation", "competition", "missing mapping", "mapping and cleanup"} {
		t.Run(name, func(t *testing.T) {
			a, in, store, snapshot := readerFixture()
			workflowID := contract.FeedWorkflowID(in.Authority)
			switch name {
			case "workflow":
				workflowID = "wrong-owner"
			case "league":
				in.League = "https://source.invalid/eng.1"
			case "session":
				in.SessionID = uuid.Nil
			case "source":
				in.Authority.Match.Source = football.SourceAPIFootball
			case "delay":
				in.RetryDelay = time.Second
			case "match":
				snapshot.Observation.Match.Ref.ID = "401915307"
			case "orientation":
				snapshot.Observation.Match.Home.ID, snapshot.Observation.Match.Away.ID = "away", "home"
			case "competition":
				a.Identities.(*readerIdentitiesFake).league = 99
			case "missing mapping":
				a.Identities.(*readerIdentitiesFake).err = football.ErrSourceNotFound
			case "mapping and cleanup":
				a.Identities.(*readerIdentitiesFake).err = football.ErrSourceNotFound
				store.releaseErr = errors.New("cleanup unavailable")
			}
			a.Reader.(*fakeFootballReader).run = func(_ context.Context, _ espn.ReaderTopic, sink func(espn.ReaderUpdate) error) error {
				return sink(readerUpdate(espn.ReaderCatchingUp, espn.DeliveryCheckpoint, 10, snapshot))
			}
			_, err := executeReader(t, a, in, workflowID, nil)
			var app *temporal.ApplicationError
			require.ErrorAs(t, err, &app)
			require.True(t, app.NonRetryable())
			require.Empty(t, store.deliveries)
		})
	}
}

// TestReaderActivityPreservesFailurePolicy covers the source hint floor and cancellation/access exceptions without reconnecting.
func TestReaderActivityPreservesFailurePolicy(t *testing.T) {
	for _, reason := range []espn.ReaderFailure{espn.FailureTransport, espn.FailureHTTP, espn.FailureRateLimited,
		espn.FailureAccess, espn.FailureProtocol, espn.FailureSequence, espn.FailurePayload, espn.FailureDocument,
		espn.FailureIdle, espn.FailureCatchUp, espn.FailureMaintenance, espn.FailureCanceled} {
		t.Run(string(reason), func(t *testing.T) {
			a, in, store, _ := readerFixture()
			// A repeated claim may resume only before its first durable packet.
			store.state.Fence.SessionID, store.state.Fence.Generation = in.SessionID, 1
			a.Reader.(*fakeFootballReader).run = func(_ context.Context, _ espn.ReaderTopic, sink func(espn.ReaderUpdate) error) error {
				if err := sink(readerUpdate(espn.ReaderCatchingUp, espn.DeliverySession, 0, nil)); err != nil {
					return err
				}
				failure := readerUpdate(espn.ReaderUnavailable, espn.DeliveryFailure, 0, nil)
				failure.Failure = &espn.ReaderError{Reason: reason, RetryAfter: time.Second}
				return sink(failure)
			}
			out, err := executeReader(t, a, in, contract.FeedWorkflowID(in.Authority), nil)
			require.NoError(t, err)
			require.False(t, out.Stable)
			require.Equal(t, football.SourceFailureReason(reason), out.Failure)
			require.EqualValues(t, 0, store.expected)
			wantDelay := in.RetryDelay
			if reason == espn.FailureAccess || reason == espn.FailureCanceled {
				wantDelay = 0
			}
			require.Equal(t, wantDelay, store.deliveries[1].Failure.RetryAfter)
			require.Equal(t, reason == espn.FailureAccess, out.AccessRefused)
			require.Equal(t, 1, store.releases)
		})
	}
}

// TestReaderActivityHonorsDurableAdmissionAndLifecycle proves restart cannot bypass existing holds or ownership.
func TestReaderActivityHonorsDurableAdmissionAndLifecycle(t *testing.T) {
	for _, name := range []string{"retry", "access", "finished", "authority", "used token"} {
		t.Run(name, func(t *testing.T) {
			a, in, store, _ := readerFixture()
			switch name {
			case "retry", "access":
				at := time.Now().Add(time.Minute).UTC()
				store.state.RetryNotBefore = &at
				store.state.AccessRefused = name == "access"
				store.state.LastFailure = football.SourceFailureRateLimited
				store.claimErr = football.ErrSourceRecoveryHeld
			case "finished":
				a.Fixtures.(*readerFixturesFake).fixture.State = fixture.StateCompleted
			case "authority":
				store.state.Fence.Authority.Epoch++
			case "used token":
				store.state.Fence.SessionID = in.SessionID
				store.state.Fence.Generation = 1
				store.state.Ordinal = 2
			}
			out, err := executeReader(t, a, in, contract.FeedWorkflowID(in.Authority), nil)
			if name == "used token" {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Equal(t, name == "finished" || name == "authority", out.Stop)
				require.Equal(t, store.state.RetryNotBefore, out.RetryNotBefore)
				require.Equal(t, store.state.AccessRefused, out.AccessRefused)
			}
			require.Zero(t, a.Reader.(*fakeFootballReader).calls)
			require.Zero(t, store.releases, "a held or preexisting claim must not be released")
		})
	}
}

// TestReaderActivityCachesProvenParentsAndJoinsCleanupFailures distinguishes durable failure from notification loss.
func TestReaderActivityCachesProvenParentsAndJoinsCleanupFailures(t *testing.T) {
	a, in, store, snapshot := readerFixture()
	store.releaseErr = errors.New("cleanup storage unavailable")
	a.Reader.(*fakeFootballReader).run = func(_ context.Context, _ espn.ReaderTopic, sink func(espn.ReaderUpdate) error) error {
		for index := int64(10); index <= 11; index++ {
			if err := sink(readerUpdate(espn.ReaderReady, espn.DeliveryLive, index, snapshot)); err != nil {
				return err
			}
		}
		failure := readerUpdate(espn.ReaderUnavailable, espn.DeliveryFailure, 11, nil)
		failure.Failure = &espn.ReaderError{Reason: espn.FailureAccess, RetryAfter: time.Hour}
		return sink(failure)
	}
	_, err := executeReader(t, a, in, contract.FeedWorkflowID(in.Authority), nil)
	require.ErrorContains(t, err, "cleanup storage unavailable")
	require.Equal(t, 2, a.Identities.(*readerIdentitiesFake).teamCalls)
	require.Equal(t, 1, a.Identities.(*readerIdentitiesFake).leagueCalls)
	require.True(t, store.state.AccessRefused)
	require.Equal(t, time.Duration(0), store.deliveries[2].Failure.RetryAfter)
	require.Equal(t, 1, store.releases)
}

// TestReaderActivityStorageFailureAndWorkerStopInvalidateClaim covers both sink failure and cooperative shutdown.
func TestReaderActivityStorageFailureAndWorkerStopInvalidateClaim(t *testing.T) {
	for _, name := range []string{"store", "worker stop", "source error"} {
		t.Run(name, func(t *testing.T) {
			a, in, store, _ := readerFixture()
			stop := make(chan struct{})
			a.Reader.(*fakeFootballReader).run = func(ctx context.Context, _ espn.ReaderTopic, sink func(espn.ReaderUpdate) error) error {
				if name == "source error" {
					return errors.New("https://untrusted.invalid/?secret=never-return")
				}
				if name == "store" {
					return sink(readerUpdate(espn.ReaderCatchingUp, espn.DeliverySession, 0, nil))
				}
				if err := sink(readerUpdate(espn.ReaderCatchingUp, espn.DeliverySession, 0, nil)); err != nil {
					return err
				}
				close(stop)
				<-ctx.Done()
				failure := readerUpdate(espn.ReaderUnavailable, espn.DeliveryFailure, 0, nil)
				failure.Failure = &espn.ReaderError{Reason: espn.FailureCanceled}
				_ = sink(failure)
				return ctx.Err()
			}
			if name == "store" {
				store.persistErr = errors.New("ordered storage unavailable")
			}
			_, err := executeReader(t, a, in, contract.FeedWorkflowID(in.Authority), stop)
			require.Error(t, err)
			require.NotContains(t, err.Error(), "untrusted.invalid")
			require.Equal(t, 1, store.releases)
			require.True(t, store.cleanupHealthy)
			if name == "store" {
				require.Empty(t, store.deliveries)
			}
			if name == "worker stop" {
				require.Equal(t, football.SourceFailureCanceled, store.state.LastFailure)
			}
		})
	}
}
