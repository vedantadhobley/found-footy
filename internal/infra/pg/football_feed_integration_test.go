// Native feed integration joins real Temporal ownership, fenced PostgreSQL evidence and the existing discovery spawner without a provider.
package pg_test

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	sdktemporal "go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"

	feedactivity "github.com/vedantadhobley/found-footy/internal/activity/footballfeed"
	livefeedactivity "github.com/vedantadhobley/found-footy/internal/activity/livefeed"
	"github.com/vedantadhobley/found-footy/internal/activity/monitor"
	"github.com/vedantadhobley/found-footy/internal/config"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	feedcontract "github.com/vedantadhobley/found-footy/internal/contract/footballfeed"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
	"github.com/vedantadhobley/found-footy/internal/infra/espn"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	fftemporal "github.com/vedantadhobley/found-footy/internal/infra/temporal"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
	ffwf "github.com/vedantadhobley/found-footy/internal/workflow"
)

// feedIntegrationReader emits only typed local observations and explicit
// controls. Its pulse channel exercises further ordered writes without a socket.
type feedIntegrationReader struct {
	observation football.Observation
	pulses      chan chan error
	stopped     chan struct{}
	starts      atomic.Int32
}

// Run supplies a checkpoint then a distinct caught-up boundary; cancellation
// uses the same final failure delivery as the actual acquisition adapter.
func (r *feedIntegrationReader) Run(ctx context.Context, _ espn.ReaderTopic, sink func(espn.ReaderUpdate) error) error {
	if r.starts.Add(1) != 1 {
		return fmt.Errorf("integration reader unexpectedly restarted")
	}
	defer close(r.stopped)
	update := espn.ReaderUpdate{State: espn.ReaderCatchingUp, Delivery: espn.DeliverySession,
		Continuity: 1, Baseline: true, ReceivedAt: time.Now().UTC()}
	if err := sink(update); err != nil {
		return err
	}
	update.Delivery, update.WireMID, update.CheckpointMID = espn.DeliveryCheckpoint, 10, 10
	update.ReceivedAt = time.Now().UTC()
	update.WireReceivedAt = update.ReceivedAt
	update.Snapshot = &espn.Result{Observation: r.observation}
	if err := sink(update); err != nil {
		return err
	}
	update.State, update.Delivery, update.WireMID, update.Snapshot = espn.ReaderReady, espn.DeliveryNoop, 11, nil
	update.ReceivedAt = time.Now().UTC()
	update.WireReceivedAt = update.ReceivedAt
	if err := sink(update); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			update.State, update.Delivery = espn.ReaderUnavailable, espn.DeliveryFailure
			update.ReceivedAt = time.Now().UTC()
			update.Failure = &espn.ReaderError{Reason: espn.FailureCanceled}
			_ = sink(update)
			return ctx.Err()
		case result := <-r.pulses:
			update.Delivery, update.WireMID = espn.DeliveryLive, update.WireMID+1
			update.Baseline = false
			update.ReceivedAt = time.Now().UTC()
			update.WireReceivedAt = update.ReceivedAt
			update.Snapshot = &espn.Result{Observation: r.observation}
			err := sink(update)
			result <- err
			if err != nil {
				return err
			}
			update.Snapshot = nil
		}
	}
}

// feedIntegrationEventWorkflow captures the real spawner's input through a
// normal activity, then completes successfully to test failed-only ID reuse.
func feedIntegrationEventWorkflow(ctx workflow.Context, in discoverycontract.EventWorkflowInput) (discoverycontract.EventWorkflowInput, error) {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: 5 * time.Second,
		RetryPolicy: &sdktemporal.RetryPolicy{MaximumAttempts: 1}})
	err := workflow.ExecuteActivity(ctx, "CaptureNativeFeedEvent", in).Get(ctx, nil)
	return in, err
}

// TestFootballFeedIntegrationDispatchesOneNativeGeneration proves a real owner
// and dedicated reader lane preserve the continuous-window and event identity
// contract across source deliveries, duplicate dispatch and cancellation.
func TestFootballFeedIntegrationDispatchesOneNativeGeneration(t *testing.T) {
	ctx, pool, _, initialFence, command := nativeEventSetup(t)
	sources, err := pg.NewFootballSourceRepoWithHealth(pool, providerintegrity.EnforcementEnforce)
	require.NoError(t, err)
	identities := pg.NewFootballIdentityRepo(pool)
	require.NoError(t, identities.BindCompetition(ctx, football.SourceESPN, "league", 39))
	initial, err := sources.CurrentSourceState(ctx, initialFence.Authority.FixtureID)
	require.NoError(t, err)
	require.NotNil(t, initial.Observation)
	observation := *initial.Observation
	observation.Match.Competition.Slug = "eng.1"

	server, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image: "temporalio/temporal:1.5.1", ExposedPorts: []string{"7233/tcp"},
			Cmd: []string{"server", "start-dev", "--headless", "--ip", "0.0.0.0", "--dynamic-config-value", "frontend.enableServerVersionCheck=false"},
			Env: map[string]string{"GOMEMLIMIT": "384MiB", "GOMAXPROCS": "2"},
			HostConfigModifier: func(h *container.HostConfig) {
				h.Memory, h.MemorySwap = 512<<20, 512<<20
			},
			WaitingFor: wait.ForListeningPort("7233/tcp").WithStartupTimeout(time.Minute),
		}, Started: true,
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, testcontainers.TerminateContainer(server)) })
	endpoint, err := server.Endpoint(ctx, "")
	require.NoError(t, err)
	ins := fftemporal.RegisterMetrics(metrics.New(), &logging.TestEmitter{})
	c, err := fftemporal.NewClient(ctx, config.TemporalConfig{HostPort: endpoint, Namespace: "default",
		TaskQueue: "native-feed-integration", ConnectTimeout: 10 * time.Second, WorkerShutdownTimeout: 5 * time.Second}, ins)
	require.NoError(t, err)
	t.Cleanup(c.Close)

	const confirmation = 100 * time.Millisecond
	reader := &feedIntegrationReader{observation: observation, pulses: make(chan chan error), stopped: make(chan struct{})}
	readerActs := &feedactivity.ReaderActivities{Reader: reader, Sources: sources,
		Fixtures: pg.NewFixtureRepo(pool), Identities: identities, Notifier: c}
	reconcileActs := &feedactivity.ReconcileActivities{Sources: sources, Health: sources, Fixtures: pg.NewFixtureRepo(pool),
		Events:  pg.NewEventRepo(pool),
		Spawner: monitor.NewTemporalSpawner(c, 5*time.Second, time.Minute),
		Options: pg.NativeReconcileOptions{ConfirmationWindow: confirmation, RemovalWindow: confirmation, LifecycleEnabled: true}}
	var captured, ensured, published atomic.Int32
	captures := make(chan discoverycontract.EventWorkflowInput, 4)
	general := fftemporal.NewWorker(c, ins, worker.Options{MaxConcurrentActivityExecutionSize: 8, MaxConcurrentWorkflowTaskExecutionSize: 4})
	general.RegisterWorkflow(ffwf.FootballFeedWorkflow)
	general.RegisterWorkflowWithOptions(feedIntegrationEventWorkflow, workflow.RegisterOptions{Name: "EventWorkflow"})
	general.RegisterActivityWithOptions(reconcileActs.ReconcileFootballFeed, activity.RegisterOptions{Name: "ReconcileFootballFeed"})
	general.RegisterActivityWithOptions(func(ctx context.Context, in feedactivity.EnsureFootballEventDiscoveryInput) (feedactivity.EnsureFootballEventDiscoveryOutput, error) {
		out, err := reconcileActs.EnsureFootballEventDiscovery(ctx, in)
		if err == nil {
			ensured.Add(1)
		}
		return out, err
	}, activity.RegisterOptions{Name: "EnsureFootballEventDiscovery"})
	general.RegisterActivityWithOptions(func(ctx context.Context, in discoverycontract.EventWorkflowInput) error {
		captured.Add(1)
		select {
		case captures <- in:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}, activity.RegisterOptions{Name: "CaptureNativeFeedEvent"})
	general.RegisterActivityWithOptions(func(_ context.Context, in livefeedactivity.FixtureBatchInput) error {
		if len(in.UpdateIDs) != 1 || in.UpdateIDs[0] != initialFence.Authority.FixtureID {
			return fmt.Errorf("unexpected fixture invalidation")
		}
		published.Add(1)
		return nil
	}, activity.RegisterOptions{Name: "PublishFixtureBatch"})
	require.NoError(t, general.Start(ctx))
	t.Cleanup(general.Stop)
	lane := fftemporal.NewWorkerForQueue(c, ins, feedcontract.ReaderTaskQueue(c.TaskQueue()),
		worker.Options{MaxConcurrentActivityExecutionSize: 1, MaxConcurrentWorkflowTaskExecutionSize: 2})
	lane.RegisterActivity(readerActs)
	require.NoError(t, lane.Start(ctx))
	t.Cleanup(lane.Stop)

	owner, err := c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: feedcontract.FeedWorkflowID(initialFence.Authority),
		TaskQueue: c.TaskQueue()}, ffwf.FootballFeedWorkflow,
		ffwf.FootballFeedWorkflowInput{Authority: initialFence.Authority, League: "eng.1"})
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		_ = c.CancelWorkflow(cleanup, owner.GetID(), owner.GetRunID())
		_ = owner.Get(cleanup, nil)
	})
	var input discoverycontract.EventWorkflowInput
	select {
	case input = <-captures:
	case <-time.After(25 * time.Second):
		t.Fatal("native confirmation did not reach the existing Temporal spawner")
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	require.NotEqual(t, command.EventID, input.EventID, "owner allocates its own canonical UUID, not a caller's proposed one")
	require.Equal(t, initialFence.Authority.FixtureID, input.FixtureID)
	require.Equal(t, "Named scorer", input.PlayerName)
	require.Equal(t, observation.Match.Home.Name, input.TeamName, "search uses the current canonical native fixture projection")
	require.EqualValues(t, 40, input.TeamID)
	require.Zero(t, input.Minute, "missing source clock uses the existing unverified video boundary")
	require.Nil(t, input.Extra)

	ev, err := pg.NewEventRepo(pool).Get(ctx, input.EventID)
	require.NoError(t, err)
	require.NotNil(t, ev.Native)
	require.Equal(t, command.OccurrenceID, ev.Native.OccurrenceID)
	require.EqualValues(t, 1, ev.Native.Generation)
	require.Nil(t, ev.Player.ID, "a usable name does not invent provider identification")
	require.Nil(t, ev.Minute)
	require.True(t, ev.DownstreamTriggered)
	require.Zero(t, ev.DebounceCount, "native confirmation must not fabricate old poll votes")
	require.True(t, ev.FirstSeenAt.Equal(input.FirstSeenAt))
	var since, confirmed time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT (payload->>'since')::timestamptz,(payload->>'confirmed_at')::timestamptz
		FROM event_log WHERE event_id=$1 AND event_type='event.stable'`, input.EventID).Scan(&since, &confirmed))
	require.GreaterOrEqual(t, confirmed.Sub(since), confirmation, "dispatch cannot precede the qualified source window")
	require.False(t, input.FirstSeenAt.After(since), "local first observation is independent of later confirmation eligibility")
	var echoed discoverycontract.EventWorkflowInput
	eventRun := c.GetWorkflow(ctx, "event-"+input.EventID.String(), "")
	require.NoError(t, eventRun.Get(ctx, &echoed))
	require.Equal(t, input, echoed)
	require.Eventually(t, func() bool { return ensured.Load() >= 1 }, 5*time.Second, 10*time.Millisecond)

	// Further byte-identical typed observations advance delivery order. Explicit
	// owner hints prove repeated canonical/checklist reads cannot start a second run.
	for range 3 {
		before := ensured.Load()
		result := make(chan error, 1)
		select {
		case reader.pulses <- result:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		select {
		case err := <-result:
			require.NoError(t, err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		state, err := sources.CurrentSourceState(ctx, input.FixtureID)
		require.NoError(t, err)
		require.NoError(t, c.SignalWorkflow(ctx, owner.GetID(), owner.GetRunID(), feedcontract.ChangedSignal,
			feedcontract.Wake{SessionID: state.Fence.SessionID, Ordinal: state.Ordinal}))
		require.Eventually(t, func() bool { return ensured.Load() > before }, 5*time.Second, 10*time.Millisecond)
		description, err := c.DescribeWorkflowExecution(ctx, eventRun.GetID(), "")
		require.NoError(t, err)
		require.Equal(t, eventRun.GetRunID(), description.WorkflowExecutionInfo.Execution.RunId)
	}
	require.EqualValues(t, 1, captured.Load())
	require.EqualValues(t, 1, reader.starts.Load())
	require.Positive(t, published.Load())

	require.NoError(t, c.CancelWorkflow(ctx, owner.GetID(), owner.GetRunID()))
	require.True(t, sdktemporal.IsCanceledError(owner.Get(ctx, nil)))
	select {
	case <-reader.stopped:
	default:
		t.Fatal("owner closed before its reader stopped")
	}
	state, err := sources.CurrentSourceState(ctx, input.FixtureID)
	require.NoError(t, err)
	require.Equal(t, football.AcquisitionUnavailable, state.State)
	require.Nil(t, state.Observation)
	var live bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT lease_until>clock_timestamp() FROM fixture_source_state WHERE fixture_id=$1`, input.FixtureID).Scan(&live))
	require.False(t, live, "owner cancellation releases the exact reader claim")
	var events, pending, detectedAudits, stableAudits int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM events WHERE fixture_id=$1`, input.FixtureID).Scan(&events))
	require.Equal(t, 1, events)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_downstream_workflows WHERE event_id=$1
		AND workflow_type='discovery' AND workflow_id=$2 AND completed_at IS NULL`, input.EventID, eventRun.GetID()).Scan(&pending))
	require.Equal(t, 1, pending, "test workflow completion must not fabricate discovery checklist settlement")
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FILTER(WHERE event_type='event.detected'),
		count(*) FILTER(WHERE event_type='event.stable') FROM event_log WHERE event_id=$1`, input.EventID).Scan(&detectedAudits, &stableAudits))
	require.Equal(t, 1, detectedAudits)
	require.Equal(t, 1, stableAudits)
}
