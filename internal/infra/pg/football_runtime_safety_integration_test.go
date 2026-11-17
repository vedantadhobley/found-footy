// Offline runtime safety joins real native ownership, enforced health, canonical generations and durable cleanup with fake acquisition/media.
package pg_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/moby/moby/api/types/container"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	sdktemporal "go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	fleetactivity "github.com/vedantadhobley/found-footy/internal/activity/fleet"
	feedactivity "github.com/vedantadhobley/found-footy/internal/activity/footballfeed"
	livefeedactivity "github.com/vedantadhobley/found-footy/internal/activity/livefeed"
	"github.com/vedantadhobley/found-footy/internal/activity/monitor"
	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	"github.com/vedantadhobley/found-footy/internal/config"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	feedcontract "github.com/vedantadhobley/found-footy/internal/contract/footballfeed"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
	dvideo "github.com/vedantadhobley/found-footy/internal/domain/video"
	"github.com/vedantadhobley/found-footy/internal/infra/espn"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	fftemporal "github.com/vedantadhobley/found-footy/internal/infra/temporal"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
	ffwf "github.com/vedantadhobley/found-footy/internal/workflow"
)

// runtimeSafetyDelivery hands immutable typed observations to the reader's serial sink.
type runtimeSafetyDelivery struct {
	observation football.Observation
	done        chan error
}

// runtimeSafetyReader replaces only acquisition, not admission, persistence, health or reconciliation.
type runtimeSafetyReader struct {
	initial football.Observation
	updates chan runtimeSafetyDelivery
	stopped chan struct{}
	starts  atomic.Int32
}

// Run supplies ordered checkpoint/ready/live controls and the ordinary cancellation delivery without a network connection.
func (r *runtimeSafetyReader) Run(ctx context.Context, _ espn.ReaderTopic, sink func(espn.ReaderUpdate) error) error {
	if r.starts.Add(1) != 1 {
		return errors.New("runtime safety reader unexpectedly restarted")
	}
	defer close(r.stopped)
	update := espn.ReaderUpdate{State: espn.ReaderCatchingUp, Delivery: espn.DeliverySession,
		Continuity: 1, Baseline: true, ReceivedAt: time.Now().UTC()}
	if err := sink(update); err != nil {
		return err
	}
	update.Delivery, update.WireMID, update.CheckpointMID = espn.DeliveryCheckpoint, 10, 10
	update.Snapshot = &espn.Result{Observation: r.initial}
	if err := sink(update); err != nil {
		return err
	}
	update.State, update.Delivery, update.WireMID, update.Snapshot = espn.ReaderReady, espn.DeliveryNoop, 11, nil
	update.ReceivedAt = time.Now().UTC()
	if err := sink(update); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			update.State, update.Delivery, update.Snapshot = espn.ReaderUnavailable, espn.DeliveryFailure, nil
			update.ReceivedAt = time.Now().UTC()
			update.Failure = &espn.ReaderError{Reason: espn.FailureCanceled}
			_ = sink(update)
			return ctx.Err()
		case next := <-r.updates:
			update.Delivery, update.WireMID, update.Baseline = espn.DeliveryLive, update.WireMID+1, false
			update.ReceivedAt = time.Now().UTC()
			update.Snapshot = &espn.Result{Observation: next.observation}
			err := sink(update)
			next.done <- err
			if err != nil {
				return err
			}
		}
	}
}

// runtimeSafetyEventWorkflow keeps discovery genuinely running until cancellation or explicit simulated completion.
func runtimeSafetyEventWorkflow(ctx workflow.Context, in discoverycontract.EventWorkflowInput) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: 5 * time.Second,
		RetryPolicy: &sdktemporal.RetryPolicy{MaximumAttempts: 1}})
	if err := workflow.ExecuteActivity(ctx, "CaptureRuntimeSafetyEvent", in).Get(ctx, nil); err != nil {
		return err
	}
	var complete bool
	completion := workflow.GetSignalChannel(ctx, "runtime-safety-complete")
	// A bare SDK channel Receive does not observe workflow cancellation.
	// Await is cancellation-aware; receive only after a signal is available.
	if err := workflow.Await(ctx, func() bool { return completion.Len() > 0 }); err != nil {
		return err
	}
	completion.Receive(ctx, &complete)
	return workflow.ExecuteActivity(ctx, "MarkDownstreamComplete", discoveryactivity.MarkDownstreamCompleteInput{
		EventID: in.EventID, WorkflowType: "discovery", WorkflowID: workflow.GetInfo(ctx).WorkflowExecution.ID,
		OutcomeClass: "runtime_safety_complete",
	}).Get(ctx, nil)
}

// requireRuntimeDiscoveryCancelled bounds diagnostics instead of exhausting the entire fixture budget on a stuck fake.
func requireRuntimeDiscoveryCancelled(t *testing.T, ctx context.Context, c *fftemporal.Client, eventID uuid.UUID) {
	t.Helper()
	workflowID := "event-" + eventID.String()
	waitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	resultErr := c.GetWorkflow(waitCtx, workflowID, "").Get(waitCtx, nil)
	cancel()
	describeCtx, stop := context.WithTimeout(ctx, 5*time.Second)
	description, describeErr := c.DescribeWorkflowExecution(describeCtx, workflowID, "")
	stop()
	require.NoError(t, describeErr, "describe cancelled discovery; result=%v", resultErr)
	require.True(t, sdktemporal.IsCanceledError(resultErr), "cleanup must cancel real running discovery; result=%v status=%s", resultErr, description.WorkflowExecutionInfo.Status)
}

// runtimeSafetyObjects substitutes only object I/O; real DestroyEvent owns share revocation and reclaim receipts.
type runtimeSafetyObjects struct {
	mu       sync.Mutex
	attempts map[string]int
	failed   chan string
	retry    chan struct{}
}

// Copy is forbidden because this scenario seeds disposable media through existing repository APIs.
func (*runtimeSafetyObjects) Copy(context.Context, string, string) error {
	return errors.New("unexpected object copy in runtime safety test")
}

// Delete forces one failed first attempt and holds its retry until the test inspects durable revocation.
func (s *runtimeSafetyObjects) Delete(ctx context.Context, key string) error {
	s.mu.Lock()
	firstKey := len(s.attempts) == 0
	s.attempts[key]++
	s.mu.Unlock()
	if firstKey {
		s.failed <- key
		return errors.New("forced first object deletion failure")
	}
	select {
	case <-s.retry:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// TestFootballRuntimeSafetyRemovalReturnCorrectionAndCompletion uses shortened explicit test windows, not default-minute timing evidence.
func TestFootballRuntimeSafetyRemovalReturnCorrectionAndCompletion(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	sources, err := pg.NewFootballSourceRepoWithHealth(pool, providerintegrity.EnforcementEnforce)
	require.NoError(t, err)
	command := nativeFixtureImport()
	command.ObservedAt = time.Now().UTC()
	command.Match.Kickoff = command.ObservedAt.Add(-time.Hour)
	command.Match.Phase = football.PhasePlaying
	command.Match.Clock = football.Clock{Minute: lifecycleInt(60), Period: football.PeriodSecondHalf}
	command.Match.Score = football.Score{Home: lifecycleInt(1), Away: lifecycleInt(0)}
	imported, err := sources.ImportFixture(ctx, command)
	require.NoError(t, err)
	target, err := sources.PrepareFixtureFeed(ctx, imported.Binding, football.FeedPolicy{
		At: command.ObservedAt, ActivationWindow: command.ActivationWindow, UnstartedGrace: 6 * time.Hour})
	require.NoError(t, err)
	require.NotNil(t, target)
	goal := football.Incident{Ref: football.OccurrenceRef{Match: command.Match.Ref, PlayID: "runtime-goal"}, State: football.IncidentConfirmed,
		Kind: football.KindGoal, Scope: football.ScopeMatch, TeamID: command.Match.Home.ID, Actor: &football.Actor{Name: "Original scorer"},
		Clock: command.Match.Clock, GoalType: football.GoalNormal}
	observation := football.Observation{Match: command.Match, Inventory: football.IncidentInventory{State: football.InventoryComplete, Incidents: []football.Incident{goal}}}
	reader := &runtimeSafetyReader{initial: observation, updates: make(chan runtimeSafetyDelivery), stopped: make(chan struct{})}
	server, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{ContainerRequest: testcontainers.ContainerRequest{
		Image: "temporalio/temporal:1.5.1", ExposedPorts: []string{"7233/tcp"},
		Cmd:                []string{"server", "start-dev", "--headless", "--ip", "0.0.0.0", "--dynamic-config-value", "frontend.enableServerVersionCheck=false"},
		Env:                map[string]string{"GOMEMLIMIT": "384MiB", "GOMAXPROCS": "2"},
		HostConfigModifier: func(h *container.HostConfig) { h.Memory, h.MemorySwap = 512<<20, 512<<20 },
		WaitingFor:         wait.ForListeningPort("7233/tcp").WithStartupTimeout(time.Minute),
	}, Started: true})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, testcontainers.TerminateContainer(server)) })
	endpoint, err := server.Endpoint(ctx, "")
	require.NoError(t, err)
	ins := fftemporal.RegisterMetrics(metrics.New(), &logging.TestEmitter{})
	c, err := fftemporal.NewClient(ctx, config.TemporalConfig{HostPort: endpoint, Namespace: "default", TaskQueue: "runtime-safety",
		ConnectTimeout: 10 * time.Second, WorkerShutdownTimeout: 5 * time.Second}, ins)
	require.NoError(t, err)
	t.Cleanup(c.Close)
	const qualification = 100 * time.Millisecond
	const grace = 200 * time.Millisecond
	events, assets, shares := pg.NewEventRepo(pool), pg.NewAssetRepo(pool), pg.NewShareRepo(pool)
	objects := &runtimeSafetyObjects{attempts: make(map[string]int), failed: make(chan string, 1), retry: make(chan struct{})}
	destroy := &videoactivity.PersistActivities{S3: objects, Assets: assets, Shares: shares}
	completion := &discoveryactivity.Activities{Downstream: events}
	reconcile := &feedactivity.ReconcileActivities{Sources: sources, Health: sources, Management: sources, Fixtures: fixtures, Events: events,
		Spawner: monitor.NewTemporalSpawner(c, 5*time.Second, time.Minute), FleetEnabled: true,
		Options: pg.NativeReconcileOptions{DestructiveAllowed: true, LifecycleEnabled: true,
			ConfirmationWindow: qualification, RemovalWindow: qualification, TerminalGracePeriod: grace}}
	general := fftemporal.NewWorker(c, ins, worker.Options{MaxConcurrentActivityExecutionSize: 8, MaxConcurrentWorkflowTaskExecutionSize: 4})
	general.RegisterWorkflow(ffwf.FootballFeedWorkflow)
	general.RegisterWorkflowWithOptions(runtimeSafetyEventWorkflow, workflow.RegisterOptions{Name: "EventWorkflow"})
	var reconciledOrdinal atomic.Int64
	general.RegisterActivityWithOptions(func(ctx context.Context, in feedactivity.ReconcileFootballFeedInput) (feedactivity.ReconcileFootballFeedOutput, error) {
		out, err := reconcile.ReconcileFootballFeed(ctx, in)
		if err == nil && out.Ready {
			reconciledOrdinal.Store(out.Ordinal)
		}
		return out, err
	}, activity.RegisterOptions{Name: "ReconcileFootballFeed"})
	general.RegisterActivityWithOptions(reconcile.EnsureFootballEventDiscovery, activity.RegisterOptions{Name: "EnsureFootballEventDiscovery"})
	general.RegisterActivityWithOptions(completion.MarkDownstreamComplete, activity.RegisterOptions{Name: "MarkDownstreamComplete"})
	general.RegisterActivityWithOptions(destroy.DestroyEvent, activity.RegisterOptions{Name: "DestroyEvent"})
	captures := make(chan discoverycontract.EventWorkflowInput, 8)
	var mediaMu sync.Mutex
	media := make(map[uuid.UUID]*dvideo.Share)
	general.RegisterActivityWithOptions(func(ctx context.Context, in discoverycontract.EventWorkflowInput) error {
		asset := newAsset(in.EventID, in.FixtureID, in.EventID.String(), []uint64{1, 2, 3}, 1_000_000)
		asset.S3Key = "runtime/" + in.EventID.String() + ".mp4"
		_, err := assets.InsertAsset(ctx, asset)
		if err != nil {
			return err
		}
		share, err := dvideo.NewShare(asset.ID, in.EventID, false, nil, 1, time.Now().UTC())
		if err != nil {
			return err
		}
		if err := shares.Insert(ctx, share); err != nil {
			return err
		}
		mediaMu.Lock()
		media[in.EventID] = share
		mediaMu.Unlock()
		select {
		case captures <- in:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}, activity.RegisterOptions{Name: "CaptureRuntimeSafetyEvent"})
	general.RegisterActivityWithOptions(func(context.Context, fleetactivity.ProvisionFirefoxInput) (fleetactivity.ProvisionFirefoxOutput, error) {
		return fleetactivity.ProvisionFirefoxOutput{}, nil
	}, activity.RegisterOptions{Name: "ProvisionFirefox"})
	var releaseMu sync.Mutex
	released := make(map[uuid.UUID]int)
	general.RegisterActivityWithOptions(func(_ context.Context, in fleetactivity.ReleaseFirefoxInput) error {
		releaseMu.Lock()
		released[in.EventID]++
		releaseMu.Unlock()
		return nil
	}, activity.RegisterOptions{Name: "ReleaseFirefox"})
	publicationStarted, publicationRelease := make(chan struct{}), make(chan struct{})
	var publicationOnce sync.Once
	var publications atomic.Int32
	general.RegisterActivityWithOptions(func(ctx context.Context, in livefeedactivity.FixtureBatchInput) error {
		if len(in.UpdateIDs) > 0 && (len(in.UpdateIDs) != 1 || in.UpdateIDs[0] != imported.Binding.FixtureID) {
			return errors.New("unexpected canonical publication identity")
		}
		f, err := fixtures.Get(ctx, imported.Binding.FixtureID)
		if err != nil {
			return err
		}
		if f.APIStatus.Terminal() {
			publicationOnce.Do(func() { close(publicationStarted) })
			select {
			case <-publicationRelease:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		publications.Add(1)
		return nil
	}, activity.RegisterOptions{Name: "PublishFixtureBatch"})
	require.NoError(t, general.Start(ctx))
	t.Cleanup(general.Stop)
	lane := fftemporal.NewWorkerForQueue(c, ins, feedcontract.ReaderTaskQueue(c.TaskQueue()), worker.Options{DisableWorkflowWorker: true, MaxConcurrentActivityExecutionSize: 1})
	lane.RegisterActivity(&feedactivity.ReaderActivities{Reader: reader, Sources: sources, Management: sources, Fixtures: fixtures,
		Identities: pg.NewFootballIdentityRepo(pool), Notifier: c, DestructiveAllowed: true})
	require.NoError(t, lane.Start(ctx))
	t.Cleanup(lane.Stop)
	owner, err := c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: feedcontract.FeedWorkflowID(target.Authority), TaskQueue: c.TaskQueue()}, ffwf.FootballFeedWorkflow, *target)
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_ = c.CancelWorkflow(cleanup, owner.GetID(), "")
		_ = owner.Get(cleanup, nil)
	})
	awaitCapture := func(name string) discoverycontract.EventWorkflowInput {
		t.Helper()
		select {
		case in := <-captures:
			require.Equal(t, name, in.PlayerName)
			return in
		case <-time.After(15 * time.Second):
			t.Fatal("missing runtime discovery for " + name)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		return discoverycontract.EventWorkflowInput{}
	}
	send := func(next football.Observation) int64 {
		t.Helper()
		delivery := runtimeSafetyDelivery{observation: next, done: make(chan error, 1)}
		select {
		case reader.updates <- delivery:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		select {
		case err := <-delivery.done:
			require.NoError(t, err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		state, err := sources.CurrentSourceState(ctx, imported.Binding.FixtureID)
		require.NoError(t, err)
		require.NoError(t, c.SignalWorkflow(ctx, owner.GetID(), owner.GetRunID(), feedcontract.ChangedSignal, feedcontract.Wake{SessionID: state.Fence.SessionID, Ordinal: state.Ordinal}))
		return state.Ordinal
	}
	first := awaitCapture("Original scorer")
	firstEvent, err := events.Get(ctx, first.EventID)
	require.NoError(t, err)
	require.EqualValues(t, 1, firstEvent.Native.Generation)
	withdrawn := observation
	negative := goal
	negative.State = football.IncidentWithdrawn
	withdrawn.Inventory.Incidents = []football.Incident{negative}
	withdrawn.Match.Score.Home = lifecycleInt(0)
	send(withdrawn)
	select {
	case <-objects.failed:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	requireRuntimeDiscoveryCancelled(t, ctx, c, first.EventID)
	mediaMu.Lock()
	firstShare := media[first.EventID]
	mediaMu.Unlock()
	resolved, err := shares.ResolveShare(ctx, firstShare.ID)
	require.NoError(t, err)
	require.Equal(t, dvideo.ShareStateRemoved, resolved.State)
	unreclaimed, err := assets.ListUnreclaimedObjectsByEvent(ctx, first.EventID)
	require.NoError(t, err)
	require.Len(t, unreclaimed, 1, "failed object deletion must not fabricate a reclaim receipt")
	close(objects.retry)
	require.Eventually(t, func() bool {
		rows, err := assets.ListUnreclaimedObjectsByEvent(ctx, first.EventID)
		return err == nil && len(rows) == 0
	}, 5*time.Second, 10*time.Millisecond)
	retired, err := events.Get(ctx, first.EventID)
	require.NoError(t, err)
	require.True(t, retired.Removed)
	send(observation)
	returned := awaitCapture("Original scorer")
	returnedEvent, err := events.Get(ctx, returned.EventID)
	require.NoError(t, err)
	require.NotEqual(t, first.EventID, returned.EventID)
	require.Equal(t, firstEvent.Native.OccurrenceID, returnedEvent.Native.OccurrenceID)
	require.EqualValues(t, 2, returnedEvent.Native.Generation)
	require.True(t, returned.FirstSeenAt.After(first.FirstSeenAt), "a returned play needs a new tweet cutoff")
	corrected := observation
	correctedGoal := goal
	correctedGoal.Actor = &football.Actor{Name: "Corrected scorer"}
	corrected.Inventory.Incidents = []football.Incident{correctedGoal}
	send(corrected)
	successor := awaitCapture("Corrected scorer")
	correctedEvent, err := events.Get(ctx, successor.EventID)
	require.NoError(t, err)
	require.NotEqual(t, returned.EventID, successor.EventID)
	require.Equal(t, returnedEvent.Native.OccurrenceID, correctedEvent.Native.OccurrenceID)
	require.EqualValues(t, 3, correctedEvent.Native.Generation)
	requireRuntimeDiscoveryCancelled(t, ctx, c, returned.EventID)
	require.Eventually(t, func() bool {
		rows, err := assets.ListUnreclaimedObjectsByEvent(ctx, returned.EventID)
		return err == nil && len(rows) == 0
	}, 5*time.Second, 10*time.Millisecond)
	terminal := corrected
	terminal.Match.Phase, terminal.Match.FinalStage = football.PhaseFinished, football.FinalStageRegulation
	terminal.Match.Clock.Minute = lifecycleInt(90)
	send(terminal)
	select {
	case <-publicationStarted:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	time.Sleep(2 * grace) // Real elapsed test grace; no evidence or timestamps are edited.
	// A stored active row alone cannot prove the completion gate ran after
	// grace. Revisit real source state and await that exact owner's receipt.
	postGraceOrdinal := send(terminal)
	require.Eventually(t, func() bool { return reconciledOrdinal.Load() >= postGraceOrdinal }, 5*time.Second, 10*time.Millisecond)
	f, err := fixtures.Get(ctx, imported.Binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, fixture.StateActive, f.State, "unfinished discovery blocks retirement after terminal grace")
	require.NotNil(t, f.TerminalObservedAt)
	terminalAt := *f.TerminalObservedAt
	require.NoError(t, c.SignalWorkflow(ctx, "event-"+successor.EventID.String(), "", "runtime-safety-complete", true))
	require.NoError(t, c.GetWorkflow(ctx, "event-"+successor.EventID.String(), "").Get(ctx, nil))
	send(terminal)
	require.Eventually(t, func() bool {
		f, err := fixtures.Get(ctx, imported.Binding.FixtureID)
		return err == nil && f.State == fixture.StateCompleted
	}, 5*time.Second, 10*time.Millisecond)
	// The real reader receives cancellation through its heartbeat contract:
	// allow the thirty-second heartbeat timeout plus scheduling allowance.
	select {
	case <-reader.stopped:
	case <-time.After(35 * time.Second):
		t.Fatal("reader did not stop after fixture completion")
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	status, err := c.DescribeWorkflowExecution(ctx, owner.GetID(), owner.GetRunID())
	require.NoError(t, err)
	var publicationPending bool
	require.Eventually(t, func() bool {
		inspect, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		status, err = c.DescribeWorkflowExecution(inspect, owner.GetID(), owner.GetRunID())
		if err != nil {
			return false
		}
		readerPending := false
		publicationPending = false
		for _, pending := range status.PendingActivities {
			if pending.ActivityType != nil {
				readerPending = readerPending || pending.ActivityType.Name == "ReadFootballFeed"
				publicationPending = publicationPending || pending.ActivityType.Name == "PublishFixtureBatch"
			}
		}
		return !readerPending
	}, 5*time.Second, 10*time.Millisecond, "wait for the real reader activity to finish, not merely its fake source loop")
	require.Nil(t, status.WorkflowExecutionInfo.CloseTime, "owner must await its in-flight final presentation publication")
	require.True(t, publicationPending, "final publication must still be pending after reader cancellation drains")
	close(publicationRelease)
	var output ffwf.FootballFeedWorkflowOutput
	require.NoError(t, owner.Get(ctx, &output))
	require.True(t, output.Stopped)
	select {
	case <-reader.stopped:
	default:
		t.Fatal("owner exited before canceling its reader")
	}
	state, err := sources.CurrentSourceState(ctx, imported.Binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, football.AcquisitionUnavailable, state.State)
	require.Nil(t, state.Observation)
	require.False(t, state.DestructiveAllowed)
	var leaseLive bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT COALESCE(lease_until>clock_timestamp(),false) FROM fixture_source_state WHERE fixture_id=$1`, imported.Binding.FixtureID).Scan(&leaseLive))
	require.False(t, leaseLive, "normal completion must release the exact reader claim")
	f, err = fixtures.Get(ctx, imported.Binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, terminalAt, *f.TerminalObservedAt, "retirement cannot rebump final-whistle recency")
	require.Positive(t, publications.Load())
	require.EqualValues(t, 1, reader.starts.Load())
	for _, old := range []uuid.UUID{first.EventID, returned.EventID} {
		retired, err := events.Get(ctx, old)
		require.NoError(t, err)
		require.True(t, retired.Removed)
		releaseMu.Lock()
		releases := released[old]
		releaseMu.Unlock()
		require.Positive(t, releases)
	}
	var generations, pending, completions int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM events WHERE fixture_id=$1`, imported.Binding.FixtureID).Scan(&generations))
	require.Equal(t, 3, generations)
	objects.mu.Lock()
	deleteAttempts := objects.attempts["runtime/"+first.EventID.String()+".mp4"]
	objects.mu.Unlock()
	require.GreaterOrEqual(t, deleteAttempts, 2, "failed deletion must actually retry before reclamation")
	var stableAudits, removalAudits int
	var shortestQualification float64
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*),min(EXTRACT(EPOCH FROM ((payload->>'confirmed_at')::timestamptz-(payload->>'since')::timestamptz)))
		FROM event_log WHERE fixture_id=$1 AND event_type='event.stable'`, imported.Binding.FixtureID).Scan(&stableAudits, &shortestQualification))
	require.Equal(t, 3, stableAudits)
	require.GreaterOrEqual(t, shortestQualification, qualification.Seconds(), "each test generation must earn its configured positive window")
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_log WHERE fixture_id=$1 AND event_type='event.removed'`, imported.Binding.FixtureID).Scan(&removalAudits))
	require.Equal(t, 2, removalAudits)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_downstream_workflows d JOIN events e ON e.id=d.event_id WHERE e.fixture_id=$1 AND d.completed_at IS NULL`, imported.Binding.FixtureID).Scan(&pending))
	require.Zero(t, pending)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_log WHERE fixture_id=$1 AND event_type='fixture.completed'`, imported.Binding.FixtureID).Scan(&completions))
	require.Equal(t, 1, completions)
}
