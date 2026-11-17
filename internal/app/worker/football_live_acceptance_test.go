// Explicit live acceptance connects only an approved ESPN topic to disposable application state and fake downstream effects.
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/moby/moby/api/types/container"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"go.temporal.io/sdk/activity"
	sdktemporal "go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"

	fleetactivity "github.com/vedantadhobley/found-footy/internal/activity/fleet"
	feedactivity "github.com/vedantadhobley/found-footy/internal/activity/footballfeed"
	livefeedactivity "github.com/vedantadhobley/found-footy/internal/activity/livefeed"
	"github.com/vedantadhobley/found-footy/internal/activity/monitor"
	"github.com/vedantadhobley/found-footy/internal/config"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	feedcontract "github.com/vedantadhobley/found-footy/internal/contract/footballfeed"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
	"github.com/vedantadhobley/found-footy/internal/infra/espn"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	fftemporal "github.com/vedantadhobley/found-footy/internal/infra/temporal"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
	ffwf "github.com/vedantadhobley/found-footy/internal/workflow"
	"github.com/vedantadhobley/found-footy/test/harness"
)

// footballAcceptanceReport retains safe normalized outcomes, never source bodies, socket URLs or source session tokens.
type footballAcceptanceReport struct {
	Status, Stage, Baseline, Route, Error string
	MatchID                               football.MatchID
	FixtureID, AuthorityEpoch             int64
	StartedAt, FinishedAt                 time.Time
	FirstFence, RestartFence              football.SourceFence
	LastState                             football.AcquisitionState
	LastFailure                           football.SourceFailureReason
	DestructiveAllowed                    bool
	Publications                          int
	Captured                              map[uuid.UUID]int
	DiscoveryRuns                         map[uuid.UUID]string
	StableWindowsSeconds                  []float64
	StableWindowsByEventSeconds           map[uuid.UUID]float64
	CanonicalGenerations                  map[uuid.UUID]int64
	InitialInventoryState                 football.InventoryState
	InitialInventoryCount                 int
	InitialPhase                          football.Phase
	InitialClock                          football.Clock
	InitialScore                          football.Score
	BaselineEligibleIDs                   []football.PlayID
	BaselineEligibleCount                 int
	InitialExclusions                     map[football.PlayID]string
	InitialExcludedCount                  int
	BaselineChanges                       map[football.PlayID]string
	DispatchedBaseline                    map[football.PlayID]uuid.UUID
	BaselineDispatchedCount               int
	PendingBaseline                       []football.PlayID
}

// footballAcceptanceEvent records through an activity so workflow replay cannot duplicate a Go-side effect.
func footballAcceptanceEvent(ctx workflow.Context, in discoverycontract.EventWorkflowInput) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: 5 * time.Second,
		RetryPolicy: &sdktemporal.RetryPolicy{MaximumAttempts: 1}})
	return workflow.ExecuteActivity(ctx, "CaptureFootballAcceptanceEvent", in).Get(ctx, nil)
}

// TestFootballLiveAcceptance is never part of ordinary tests. One approved
// source identity is mandatory; no alternate topic or endpoint is attempted.
func TestFootballLiveAcceptance(t *testing.T) {
	id := football.MatchID(os.Getenv("ESPN_ACCEPTANCE_MATCH_ID"))
	if testing.Short() || id == "" {
		t.Skip("set ESPN_ACCEPTANCE_MATCH_ID and ESPN_ACCEPTANCE_REPORT for explicit live acceptance")
	}
	reportPath := os.Getenv("ESPN_ACCEPTANCE_REPORT")
	require.NotEmpty(t, reportPath, "live evidence must survive a failed attempt")
	reportFile, err := os.OpenFile(reportPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	require.NoError(t, err, "reserve a fresh private report before any source request")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	report := footballAcceptanceReport{Status: "running", Stage: "header", MatchID: id, StartedAt: time.Now().UTC(),
		Captured: make(map[uuid.UUID]int), DiscoveryRuns: make(map[uuid.UUID]string)}
	var mu sync.Mutex
	var sources *pg.FootballSourceRepo
	t.Cleanup(func() {
		defer func() { require.NoError(t, reportFile.Close()) }()
		mu.Lock()
		defer mu.Unlock()
		report.FinishedAt = time.Now().UTC()
		if t.Failed() {
			report.Status = "failed"
			if report.Error == "" {
				report.Error = "acceptance assertion failed at " + report.Stage
			}
		} else {
			report.Status = "passed"
		}
		body, err := json.MarshalIndent(report, "", "  ")
		if err == nil {
			_, err = reportFile.Write(append(body, '\n'))
		}
		require.NoError(t, err, "write private acceptance evidence")
	})
	check := func(err error) {
		t.Helper()
		if err != nil {
			report.Error = err.Error()
		}
		require.NoError(t, err)
	}
	reg, log := metrics.New(), &logging.TestEmitter{}
	espnIns := espn.RegisterMetrics(reg, log)
	schedule, err := espn.NewScheduleClient(nil, espnIns)
	check(err)
	t.Cleanup(schedule.Close)
	match, err := schedule.Refresh(ctx, football.MatchRef{Source: football.SourceESPN, ID: id})
	check(err)
	report.Route = match.Competition.Slug
	pool, _ := harness.SetupPG(ctx, t)
	sources, err = pg.NewFootballSourceRepoWithHealth(pool, providerintegrity.EnforcementShadow)
	check(err)
	report.Stage = "import"
	imported, err := sources.ImportFixture(ctx, football.FixtureImport{Match: match, CompetitionPriority: 100,
		ObservedAt: time.Now().UTC(), ActivationWindow: 5 * time.Minute})
	check(err)
	report.FixtureID = imported.Binding.FixtureID
	fixtures := pg.NewFixtureRepo(pool)
	f, err := fixtures.Get(ctx, report.FixtureID)
	check(err)
	report.Baseline = "existing_live_topic_baseline_not_new_event_latency"
	if f.State == fixture.StateCompleted {
		// This disposable enrollment represents an already-tracked fixture at
		// full time. The original source phase/score/incidents remain untouched.
		// It is not a test of fresh historical ingestion or new-goal latency.
		_, err := pool.Exec(ctx, `UPDATE fixtures SET state='active',completed_at=NULL,terminal_observed_at=NULL WHERE id=$1`, report.FixtureID)
		check(err)
		report.Baseline = "historical_terminal_topic_in_disposable_active_enrollment"
	}
	target, err := sources.PrepareFixtureFeed(ctx, imported.Binding, football.FeedPolicy{
		At: time.Now().UTC(), ActivationWindow: 5 * time.Minute, UnstartedGrace: 6 * time.Hour})
	check(err)
	require.NotNil(t, target, "selected topic must be eligible for isolated tracking")
	report.AuthorityEpoch = target.Authority.Epoch

	report.Stage = "temporal"
	server, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{ContainerRequest: testcontainers.ContainerRequest{
		Image: "temporalio/temporal:1.5.1", ExposedPorts: []string{"7233/tcp"},
		Cmd:                []string{"server", "start-dev", "--headless", "--ip", "0.0.0.0", "--dynamic-config-value", "frontend.enableServerVersionCheck=false"},
		Env:                map[string]string{"GOMEMLIMIT": "384MiB", "GOMAXPROCS": "2"},
		HostConfigModifier: func(h *container.HostConfig) { h.Memory, h.MemorySwap = 512<<20, 512<<20 },
		WaitingFor:         wait.ForListeningPort("7233/tcp").WithStartupTimeout(time.Minute),
	}, Started: true})
	check(err)
	t.Cleanup(func() { require.NoError(t, testcontainers.TerminateContainer(server)) })
	endpoint, err := server.Endpoint(ctx, "")
	check(err)
	tempIns := fftemporal.RegisterMetrics(reg, log)
	c, err := fftemporal.NewClient(ctx, config.TemporalConfig{HostPort: endpoint, Namespace: "default",
		TaskQueue: "football-live-acceptance", ConnectTimeout: 10 * time.Second, WorkerShutdownTimeout: 5 * time.Second}, tempIns)
	check(err)
	t.Cleanup(c.Close)
	reader, err := espn.NewReader(espnIns)
	check(err)
	t.Cleanup(reader.Close)
	reconcile := &feedactivity.ReconcileActivities{Sources: sources, Management: sources, Health: sources, Fixtures: fixtures,
		Events: pg.NewEventRepo(pool), Spawner: monitor.NewTemporalSpawner(c, 5*time.Second, time.Minute), FleetEnabled: true,
		Options: pg.NativeReconcileOptions{DestructiveAllowed: false, LifecycleEnabled: true, TerminalGracePeriod: time.Hour}}
	general := fftemporal.NewWorker(c, tempIns, worker.Options{MaxConcurrentActivityExecutionSize: 8, MaxConcurrentWorkflowTaskExecutionSize: 4})
	general.RegisterWorkflow(ffwf.FootballFeedWorkflow)
	general.RegisterWorkflowWithOptions(footballAcceptanceEvent, workflow.RegisterOptions{Name: "EventWorkflow"})
	general.RegisterActivity(reconcile)
	general.RegisterActivityWithOptions(func(ctx context.Context, in discoverycontract.EventWorkflowInput) error {
		mu.Lock()
		defer mu.Unlock()
		report.Captured[in.EventID]++
		report.DiscoveryRuns[in.EventID] = activity.GetInfo(ctx).WorkflowExecution.RunID
		return nil // The fake deliberately leaves the real discovery checklist pending.
	}, activity.RegisterOptions{Name: "CaptureFootballAcceptanceEvent"})
	general.RegisterActivityWithOptions(func(context.Context, fleetactivity.ProvisionFirefoxInput) (fleetactivity.ProvisionFirefoxOutput, error) {
		return fleetactivity.ProvisionFirefoxOutput{}, nil
	}, activity.RegisterOptions{Name: "ProvisionFirefox"})
	general.RegisterActivityWithOptions(func(context.Context, fleetactivity.ReleaseFirefoxInput) error { return nil }, activity.RegisterOptions{Name: "ReleaseFirefox"})
	general.RegisterActivityWithOptions(func(context.Context, livefeedactivity.FixtureBatchInput) error {
		mu.Lock()
		defer mu.Unlock()
		report.Publications++
		return nil
	}, activity.RegisterOptions{Name: "PublishFixtureBatch"})
	check(general.Start(ctx))
	t.Cleanup(general.Stop)
	newLane := func() *fftemporal.Worker {
		lane := fftemporal.NewWorkerForQueue(c, tempIns, feedcontract.ReaderTaskQueue(c.TaskQueue()), footballReaderWorkerOptions(1))
		lane.RegisterActivity(&feedactivity.ReaderActivities{Reader: reader, Sources: sources, Management: sources,
			Fixtures: fixtures, Identities: pg.NewFootballIdentityRepo(pool), Notifier: c})
		return lane
	}
	lane := newLane()
	check(lane.Start(ctx))
	t.Cleanup(func() { lane.Stop() })
	check(fftemporal.NewFootballFeedStarter(c, c.TaskQueue()).EnsureFootballFeed(ctx, *target))
	owner := c.GetWorkflow(ctx, feedcontract.FeedWorkflowID(target.Authority), "")
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 20*time.Second)
		defer stop()
		_ = c.CancelWorkflow(cleanup, owner.GetID(), "")
		_ = owner.Get(cleanup, nil)
	})

	await := func(stage string, limit time.Duration, condition func(football.SourceState) bool) {
		t.Helper()
		report.Stage = stage
		until, ticker := time.NewTimer(limit), time.NewTicker(250*time.Millisecond)
		defer until.Stop()
		defer ticker.Stop()
		for {
			state, err := sources.CurrentSourceState(ctx, report.FixtureID)
			check(err)
			report.LastState, report.LastFailure, report.DestructiveAllowed = state.State, state.LastFailure, state.DestructiveAllowed
			require.False(t, state.DestructiveAllowed, "native destructive cap must remain false")
			require.False(t, state.AccessRefused, "an upstream refusal ends this acceptance attempt")
			if condition(state) {
				return
			}
			select {
			case <-ctx.Done():
				check(ctx.Err())
			case <-until.C:
				check(fmt.Errorf("acceptance deadline at %s; acquisition=%s failure=%s", stage, state.State, state.LastFailure))
			case <-ticker.C:
			}
		}
	}
	baseline := make(map[football.PlayID]football.Incident)
	await("initial_ready", 80*time.Second, func(state football.SourceState) bool {
		if state.State != football.AcquisitionReady || state.Observation == nil {
			return false
		}
		require.Equal(t, match.Ref, state.Observation.Match.Ref)
		require.Equal(t, match.Home.ID, state.Observation.Match.Home.ID)
		require.Equal(t, match.Away.ID, state.Observation.Match.Away.ID)
		report.FirstFence = state.Fence
		observation := state.Observation
		report.InitialInventoryState, report.InitialInventoryCount = observation.Inventory.State, len(observation.Inventory.Incidents)
		report.InitialPhase, report.InitialClock, report.InitialScore = observation.Match.Phase, observation.Match.Clock, observation.Match.Score
		report.InitialExclusions = make(map[football.PlayID]string)
		for _, incident := range observation.Inventory.Incidents {
			if reason := footballAcceptanceExclusion(incident); reason != "" {
				report.InitialExclusions[incident.Ref.PlayID] = reason
				continue
			}
			baseline[incident.Ref.PlayID] = incident
			report.BaselineEligibleIDs = append(report.BaselineEligibleIDs, incident.Ref.PlayID)
		}
		sort.Slice(report.BaselineEligibleIDs, func(i, j int) bool { return report.BaselineEligibleIDs[i] < report.BaselineEligibleIDs[j] })
		report.BaselineEligibleCount, report.InitialExcludedCount = len(baseline), len(report.InitialExclusions)
		report.PendingBaseline = append([]football.PlayID(nil), report.BaselineEligibleIDs...)
		return true
	})
	require.NotEmpty(t, baseline, "decoded baseline must contain searchable supported incidents to test dispatch")
	await("production_minute_confirmation", 95*time.Second, func(state football.SourceState) bool {
		if state.State != football.AcquisitionReady || state.Observation == nil {
			return false
		}
		current := make(map[football.PlayID]football.Incident)
		for _, incident := range state.Observation.Inventory.Incidents {
			current[incident.Ref.PlayID] = incident
		}
		report.BaselineChanges = make(map[football.PlayID]string)
		report.DispatchedBaseline = make(map[football.PlayID]uuid.UUID)
		report.PendingBaseline = nil
		for _, id := range report.BaselineEligibleIDs {
			incident, present := current[id]
			if !present {
				report.BaselineChanges[id] = "missing_from_later_inventory_not_proven_cancelled"
				check(fmt.Errorf("baseline play %s disappeared; acceptance is inconclusive", id))
			}
			change, err := football.CompareIncident(baseline[id], incident)
			check(err)
			if change.SemanticChanged || change.Actor == football.ActorAmbiguous || !incident.HasSearchInputs() {
				report.BaselineChanges[id] = "source_correction_or_lost_eligibility:" + footballAcceptanceExclusion(incident)
				check(fmt.Errorf("baseline play %s changed eligibility or meaning; acceptance is inconclusive", id))
			}
			occurrence, err := sources.ResolveSourceOccurrence(ctx, incident.Ref)
			if err != nil && !errors.Is(err, football.ErrSourceNotFound) {
				check(err)
			}
			dispatched := false
			if err == nil && occurrence.CurrentEventID != nil {
				mu.Lock()
				dispatched = report.Captured[*occurrence.CurrentEventID] > 0
				mu.Unlock()
				if dispatched {
					report.DispatchedBaseline[id] = *occurrence.CurrentEventID
				}
			}
			if !dispatched {
				report.PendingBaseline = append(report.PendingBaseline, id)
			}
		}
		report.BaselineDispatchedCount = len(report.DispatchedBaseline)
		return len(report.PendingBaseline) == 0
	})
	require.Len(t, report.DispatchedBaseline, len(baseline), "every eligible decoded baseline play must dispatch")
	rows, err := pool.Query(ctx, `SELECT event_id,EXTRACT(EPOCH FROM ((payload->>'confirmed_at')::timestamptz-(payload->>'since')::timestamptz))
		FROM event_log WHERE fixture_id=$1 AND event_type='event.stable'`, report.FixtureID)
	check(err)
	defer rows.Close() // Fatal assertions must not strand a connection before report cleanup.
	report.StableWindowsByEventSeconds = make(map[uuid.UUID]float64)
	for rows.Next() {
		var id uuid.UUID
		var seconds float64
		check(rows.Scan(&id, &seconds))
		require.GreaterOrEqual(t, seconds, float64(60), "no shortened qualification or backdated evidence")
		require.NotContains(t, report.StableWindowsByEventSeconds, id, "one confirmation audit per event")
		report.StableWindowsByEventSeconds[id] = seconds
		report.StableWindowsSeconds = append(report.StableWindowsSeconds, seconds)
	}
	check(rows.Err())
	rows.Close()
	for _, id := range report.DispatchedBaseline {
		require.Contains(t, report.StableWindowsByEventSeconds, id, "each dispatched baseline event needs its own full-minute audit")
	}
	mu.Lock()
	before := make(map[uuid.UUID]string, len(report.DiscoveryRuns))
	for id, runID := range report.DiscoveryRuns {
		before[id] = runID
	}
	mu.Unlock()
	report.CanonicalGenerations = make(map[uuid.UUID]int64, len(before))
	for id := range before {
		var generation int64
		check(pool.QueryRow(ctx, `SELECT source_generation FROM events WHERE id=$1`, id).Scan(&generation))
		report.CanonicalGenerations[id] = generation
	}
	report.Stage = "graceful_reader_lane_restart"
	lane.Stop()
	lane = newLane()
	check(lane.Start(ctx))
	await("replacement_ready", 80*time.Second, func(state football.SourceState) bool {
		if state.State != football.AcquisitionReady || state.Observation == nil || state.Fence.Generation <= report.FirstFence.Generation || state.Fence.SessionID == report.FirstFence.SessionID {
			return false
		}
		require.Equal(t, target.Authority, state.Fence.Authority)
		report.RestartFence = state.Fence
		return true
	})
	// Wait one real owner safety interval, without issuing another source probe.
	report.Stage = "post_restart_idempotency"
	select {
	case <-time.After(35 * time.Second):
	case <-ctx.Done():
		check(ctx.Err())
	}
	for id, runID := range before {
		mu.Lock()
		count, latestRun := report.Captured[id], report.DiscoveryRuns[id]
		mu.Unlock()
		require.Equal(t, 1, count, "same native event cannot start a second discovery run")
		require.Equal(t, runID, latestRun)
		var generation int64
		var currentEvent uuid.UUID
		check(pool.QueryRow(ctx, `SELECT e.source_generation,o.current_event_id FROM events e
			JOIN source_occurrences o ON o.id=e.source_occurrence_id WHERE e.id=$1`, id).Scan(&generation, &currentEvent))
		require.Equal(t, id, currentEvent)
		require.Equal(t, report.CanonicalGenerations[id], generation)
	}
	check(c.CancelWorkflow(ctx, owner.GetID(), ""))
	require.True(t, sdktemporal.IsCanceledError(owner.Get(ctx, nil)))
	await("cancelled_and_drained", 10*time.Second, func(state football.SourceState) bool {
		return state.State == football.AcquisitionUnavailable && state.Observation == nil
	})
	var liveLease bool
	check(pool.QueryRow(ctx, `SELECT COALESCE(lease_until>clock_timestamp(),false) FROM fixture_source_state WHERE fixture_id=$1`, report.FixtureID).Scan(&liveLease))
	require.False(t, liveLease)
	report.Stage = "complete_graceful_restart_not_crash_failover"
}

// footballAcceptanceExclusion delegates eligibility to the domain and records
// why other decoded rows cannot search; it never reinterprets the provider score.
func footballAcceptanceExclusion(incident football.Incident) string {
	if incident.HasSearchInputs() {
		return ""
	}
	if incident.State == football.IncidentWithdrawn {
		return "explicitly_withdrawn"
	}
	if !incident.Trackable() {
		return "untracked_kind_or_scope"
	}
	if incident.State == football.IncidentProvisional {
		return "provisional_not_confirmed"
	}
	if !incident.Actor.Searchable() {
		return "unidentified_actor"
	}
	return "incomplete_search_context"
}
