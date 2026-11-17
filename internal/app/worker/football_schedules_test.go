// Native schedule tests keep creation paused, preserve operator choices and reject incompatible retained actions.
package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/converter"
	sdktemporal "go.temporal.io/sdk/temporal"

	"github.com/vedantadhobley/found-footy/internal/config"
)

// nativeScheduleHandle exposes only Describe; an accidental update/unpause panics in tests.
type nativeScheduleHandle struct {
	client.ScheduleHandle
	description *client.ScheduleDescription
	err         error
}

// Describe supplies authoritative current schedule metadata without modifying it.
func (h nativeScheduleHandle) Describe(context.Context) (*client.ScheduleDescription, error) {
	return h.description, h.err
}

// nativeScheduleFake records only the installation operations allowed during startup.
type nativeScheduleFake struct {
	handles   map[string]nativeScheduleHandle
	created   []client.ScheduleOptions
	createErr error
	onCreate  func(client.ScheduleOptions)
}

// GetHandle preserves explicit not-found versus unavailable schedule state.
func (f *nativeScheduleFake) GetHandle(_ context.Context, id string) client.ScheduleHandle {
	if h, ok := f.handles[id]; ok {
		return h
	}
	return nativeScheduleHandle{err: serviceerror.NewNotFound("absent")}
}

// Create lets tests emulate a competing replica without granting update/unpause methods.
func (f *nativeScheduleFake) Create(_ context.Context, opt client.ScheduleOptions) (client.ScheduleHandle, error) {
	f.created = append(f.created, opt)
	if f.onCreate != nil {
		f.onCreate(opt)
	}
	return nativeScheduleHandle{}, f.createErr
}

// nativeScheduleDescription models SDK-deserialized JSON arguments, including property-order independence.
func nativeScheduleDescription(t *testing.T, opt client.ScheduleOptions) *client.ScheduleDescription {
	t.Helper()
	action := *opt.Action.(*client.ScheduleWorkflowAction)
	action.Args = append([]interface{}(nil), action.Args...)
	for i, arg := range action.Args {
		payload, err := converter.GetDefaultDataConverter().ToPayload(arg)
		require.NoError(t, err)
		action.Args[i] = payload
	}
	return &client.ScheduleDescription{Schedule: client.Schedule{
		Action: &action, Spec: &opt.Spec, State: &client.ScheduleState{Paused: opt.Paused},
	}}
}

// nativeSchedulePolicy retains the existing fast/slow cadence configuration.
func nativeSchedulePolicy() config.WorkflowsConfig {
	return config.WorkflowsConfig{ActiveFixturePollInterval: 30 * time.Second, StagingPollCron: "*/15 * * * *"}
}

// TestNativeFootballSchedulesInstallPaused proves startup cannot kick off source acquisition or retention.
func TestNativeFootballSchedulesInstallPaused(t *testing.T) {
	fake := &nativeScheduleFake{}
	require.NoError(t, ensureNativeFootballSchedules(context.Background(), fake, "footy", nativeSchedulePolicy()))
	require.Len(t, fake.created, 3)
	for _, opt := range fake.created {
		require.True(t, opt.Paused)
		require.False(t, opt.TriggerImmediately)
		require.Empty(t, opt.ScheduleBackfill)
		require.Equal(t, "footy", opt.Action.(*client.ScheduleWorkflowAction).TaskQueue)
	}
	first := fake.created[0].Action.(*client.ScheduleWorkflowAction)
	require.True(t, sameFootballScheduleArgs(first.Args, nativeFootballSchedules("footy", nativeSchedulePolicy())[0].Action.(*client.ScheduleWorkflowAction).Args))
}

// TestNativeFootballSchedulesPreserveExistingOperatorState validates, but never resets cadence or pause.
func TestNativeFootballSchedulesPreserveExistingOperatorState(t *testing.T) {
	fake := &nativeScheduleFake{handles: map[string]nativeScheduleHandle{}}
	for _, opt := range nativeFootballSchedules("footy", nativeSchedulePolicy()) {
		desc := nativeScheduleDescription(t, opt)
		desc.Schedule.State.Paused = false
		desc.Schedule.Spec = &client.ScheduleSpec{CronExpressions: []string{"7 * * * *"}}
		fake.handles[opt.ID] = nativeScheduleHandle{description: desc}
	}
	require.NoError(t, ensureNativeFootballSchedules(context.Background(), fake, "footy", nativeSchedulePolicy()))
	require.Empty(t, fake.created)
}

// TestNativeFootballSchedulesRejectDriftBeforeCreating prevents partial installation on an already incompatible runtime.
func TestNativeFootballSchedulesRejectDriftBeforeCreating(t *testing.T) {
	for _, scenario := range []string{"workflow", "queue", "identity", "arguments", "unavailable", "nil"} {
		t.Run(scenario, func(t *testing.T) {
			opts := nativeFootballSchedules("footy", nativeSchedulePolicy())
			desc := nativeScheduleDescription(t, opts[2])
			action := desc.Schedule.Action.(*client.ScheduleWorkflowAction)
			handle := nativeScheduleHandle{description: desc}
			switch scenario {
			case "workflow":
				action.Workflow = "StagingPollWorkflow"
			case "queue":
				action.TaskQueue = "elsewhere"
			case "identity":
				action.ID = "foreign"
			case "arguments":
				action.Args = []interface{}{map[string]interface{}{"unreviewed": true}}
			case "unavailable":
				handle.err = errors.New("unavailable")
			case "nil":
				handle.description = nil
			}
			fake := &nativeScheduleFake{handles: map[string]nativeScheduleHandle{opts[2].ID: handle}}
			require.Error(t, ensureNativeFootballSchedules(context.Background(), fake, "footy", nativeSchedulePolicy()))
			require.Empty(t, fake.created)
		})
	}
}

// TestNativeFootballSchedulesConcurrentCreationRevalidates rejects a competing incompatible action instead of ignoring it.
func TestNativeFootballSchedulesConcurrentCreationRevalidates(t *testing.T) {
	for _, incompatible := range []bool{false, true} {
		fake := &nativeScheduleFake{handles: map[string]nativeScheduleHandle{}, createErr: sdktemporal.ErrScheduleAlreadyRunning}
		fake.onCreate = func(opt client.ScheduleOptions) {
			desc := nativeScheduleDescription(t, opt)
			if incompatible {
				desc.Schedule.Action.(*client.ScheduleWorkflowAction).TaskQueue = "foreign"
			}
			fake.handles[opt.ID] = nativeScheduleHandle{description: desc}
		}
		err := ensureNativeFootballSchedules(context.Background(), fake, "footy", nativeSchedulePolicy())
		if incompatible {
			require.ErrorContains(t, err, "incompatible action")
		} else {
			require.NoError(t, err)
		}
	}
}
