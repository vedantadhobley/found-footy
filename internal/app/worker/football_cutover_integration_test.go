// Disposable real-Temporal acceptance verifies schedule serialization and source gates without production or provider work.
package worker

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	commonpb "go.temporal.io/api/common/v1"
	enums "go.temporal.io/api/enums/v1"
	workflowservice "go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
	sdktemporal "go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"

	"github.com/vedantadhobley/found-footy/internal/config"
	"github.com/vedantadhobley/found-footy/internal/infra/temporal"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
)

// footballCutoverProbe only rotates once and waits: no application activity or external read can run.
func footballCutoverProbe(ctx workflow.Context, rotate bool) error {
	if rotate {
		return workflow.NewContinueAsNewError(ctx, "IngestWorkflow", false)
	}
	return workflow.Await(ctx, func() bool { return false })
}

// TestFootballCutoverRealTemporal proves paused installation, exact action
// serialization and authoritative execution checks against an isolated server.
func TestFootballCutoverRealTemporal(t *testing.T) {
	if testing.Short() {
		t.Skip("real Temporal integration requires Docker")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	server, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image: "temporalio/temporal:1.5.1", ExposedPorts: []string{"7233/tcp"},
			Cmd:                []string{"server", "start-dev", "--headless", "--ip", "0.0.0.0", "--dynamic-config-value", "frontend.enableServerVersionCheck=false"},
			Env:                map[string]string{"GOMEMLIMIT": "384MiB", "GOMAXPROCS": "2"},
			HostConfigModifier: func(h *container.HostConfig) { h.Memory, h.MemorySwap = 512<<20, 512<<20 },
			WaitingFor:         wait.ForListeningPort("7233/tcp").WithStartupTimeout(time.Minute),
		}, Started: true,
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, testcontainers.TerminateContainer(server)) })
	endpoint, err := server.Endpoint(ctx, "")
	require.NoError(t, err)
	ins := temporal.RegisterMetrics(metrics.New(), &logging.TestEmitter{})
	c, err := temporal.NewClient(ctx, config.TemporalConfig{HostPort: endpoint, Namespace: "default",
		TaskQueue: "football-cutover-test", ConnectTimeout: 10 * time.Second, WorkerShutdownTimeout: time.Second}, ins)
	require.NoError(t, err)
	t.Cleanup(c.Close)
	cfg := config.WorkflowsConfig{ActiveFixturePollInterval: 30 * time.Second, StagingPollCron: "*/15 * * * *"}
	require.NoError(t, verifyFootballSourceCutover(ctx, c, config.FootballProviderESPN))
	require.NoError(t, ensureNativeFootballSchedules(ctx, c.ScheduleClient(), c.TaskQueue(), cfg))
	for _, opt := range nativeFootballSchedules(c.TaskQueue(), cfg) {
		desc, err := c.ScheduleClient().GetHandle(ctx, opt.ID).Describe(ctx)
		require.NoError(t, err)
		require.True(t, desc.Schedule.State.Paused)
		require.Zero(t, desc.Info.NumActions)
		require.IsType(t, &commonpb.Payload{}, desc.Schedule.Action.(*client.ScheduleWorkflowAction).Args[0])
	}
	visible, err := c.ListWorkflow(ctx, &workflowservice.ListWorkflowExecutionsRequest{Namespace: c.Namespace(), PageSize: 1})
	require.NoError(t, err)
	require.Empty(t, visible.Executions)
	fast := c.ScheduleClient().GetHandle(ctx, footballWatchdogScheduleID)
	require.NoError(t, fast.Update(ctx, client.ScheduleUpdateOptions{DoUpdate: func(in client.ScheduleUpdateInput) (*client.ScheduleUpdate, error) {
		schedule := in.Description.Schedule
		schedule.State.Paused, schedule.State.Note = false, "operator-owned"
		schedule.Spec = &client.ScheduleSpec{Intervals: []client.ScheduleIntervalSpec{{Every: time.Hour}}, StartAt: time.Now().Add(24 * time.Hour)}
		return &client.ScheduleUpdate{Schedule: &schedule}, nil
	}}))
	require.NoError(t, ensureNativeFootballSchedules(ctx, c.ScheduleClient(), c.TaskQueue(), cfg))
	desc, err := fast.Describe(ctx)
	require.NoError(t, err)
	require.False(t, desc.Schedule.State.Paused)
	require.Equal(t, "operator-owned", desc.Schedule.State.Note)
	require.Equal(t, time.Hour, desc.Schedule.Spec.Intervals[0].Every)
	require.NoError(t, fast.Pause(ctx, client.SchedulePauseOptions{Note: "acceptance pause"}))
	require.NoError(t, verifyFootballSourceCutover(ctx, c, config.FootballProviderAPIFootball))

	w := temporal.NewWorker(c, ins, worker.Options{MaxConcurrentWorkflowTaskExecutionSize: 2})
	w.RegisterWorkflowWithOptions(footballCutoverProbe, workflow.RegisterOptions{Name: "IngestWorkflow"})
	require.NoError(t, w.Start(ctx))
	t.Cleanup(w.Stop)
	legacy, err := c.ScheduleClient().Create(ctx, client.ScheduleOptions{
		ID: "ingest-scheduled-daily", Paused: true,
		Spec:    client.ScheduleSpec{Intervals: []client.ScheduleIntervalSpec{{Every: time.Hour}}, StartAt: time.Now().Add(24 * time.Hour)},
		Action:  &client.ScheduleWorkflowAction{ID: "legacy-probe", Workflow: "IngestWorkflow", TaskQueue: c.TaskQueue(), Args: []interface{}{true}},
		Overlap: enums.SCHEDULE_OVERLAP_POLICY_BUFFER_ALL,
	})
	require.NoError(t, err)
	require.NoError(t, legacy.Unpause(ctx, client.ScheduleUnpauseOptions{}))
	require.ErrorContains(t, verifyFootballSourceCutover(ctx, c, config.FootballProviderESPN), "must be paused")
	require.NoError(t, legacy.Pause(ctx, client.SchedulePauseOptions{}))
	run, err := c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "manual-legacy-probe", TaskQueue: c.TaskQueue()}, "IngestWorkflow", false)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		err := verifyFootballSourceCutover(ctx, c, config.FootballProviderESPN)
		return err != nil && strings.Contains(err.Error(), "manual-legacy-probe is not drained")
	}, 10*time.Second, 100*time.Millisecond, "manual executions must eventually be visible")
	require.NoError(t, c.CancelWorkflow(ctx, run.GetID(), run.GetRunID()))
	require.True(t, sdktemporal.IsCanceledError(run.Get(ctx, nil)))
	require.NoError(t, verifyFootballSourceCutover(ctx, c, config.FootballProviderESPN))

	// Manual triggers bypass pause. A continued-as-new probe proves schedule
	// references retain the original run while the source gate follows the latest.
	raw := func() (*workflowservice.DescribeScheduleResponse, error) {
		return c.WorkflowService().DescribeSchedule(ctx, &workflowservice.DescribeScheduleRequest{Namespace: c.Namespace(), ScheduleId: legacy.GetID()})
	}
	require.NoError(t, legacy.Trigger(ctx, client.ScheduleTriggerOptions{}))
	var original *commonpb.WorkflowExecution
	require.Eventually(t, func() bool {
		current, err := raw()
		if err != nil {
			return false
		}
		info := current.Info
		if len(info.RunningWorkflows) == 0 {
			return false
		}
		original = info.RunningWorkflows[0]
		latest, err := c.DescribeWorkflowExecution(ctx, original.WorkflowId, "")
		return err == nil && latest.WorkflowExecutionInfo.Status == enums.WORKFLOW_EXECUTION_STATUS_RUNNING && latest.WorkflowExecutionInfo.Execution.RunId != original.RunId
	}, 10*time.Second, 100*time.Millisecond)
	require.ErrorContains(t, verifyFootballSourceCutover(ctx, c, config.FootballProviderESPN), "not drained")
	require.NoError(t, legacy.Trigger(ctx, client.ScheduleTriggerOptions{}))
	require.Eventually(t, func() bool {
		current, err := raw()
		return err == nil && current.Info.BufferSize == 1
	}, 10*time.Second, 100*time.Millisecond)
	current, err := raw()
	require.NoError(t, err)
	require.True(t, current.Schedule.State.Paused)
	require.ErrorContains(t, verifyFootballSourceCutover(ctx, c, config.FootballProviderESPN), "buffered actions")
	// Remaining probe/buffer state belongs only to this disposable server. Its
	// destruction below cannot affect an application namespace or production.
}
