// Native schedules start paused and never rewrite an existing operator-controlled action or cadence.
package worker

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"time"

	commonpb "go.temporal.io/api/common/v1"
	enums "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/converter"
	sdktemporal "go.temporal.io/sdk/temporal"

	"github.com/vedantadhobley/found-footy/internal/config"
	ffwf "github.com/vedantadhobley/found-footy/internal/workflow"
)

const (
	footballIngestScheduleID   = "football-ingest-scheduled-daily"
	footballWatchdogScheduleID = "football-feed-watchdog-scheduled"
	footballRefreshScheduleID  = "football-schedule-refresh-scheduled"
)

// footballSchedules exposes the two SDK operations needed for idempotent
// installation. A fake can prove that installation never unpauses or updates.
type footballSchedules interface {
	Create(context.Context, client.ScheduleOptions) (client.ScheduleHandle, error)
	GetHandle(context.Context, string) client.ScheduleHandle
}

// nativeFootballSchedules preserves the existing daily/fast/slow responsibilities
// under new workflow names. Initial pause separates installation from enablement.
func nativeFootballSchedules(queue string, cfg config.WorkflowsConfig) []client.ScheduleOptions {
	daily := client.ScheduleOptions{
		ID: footballIngestScheduleID, Spec: client.ScheduleSpec{CronExpressions: []string{"5 0 * * *"}},
		Action: &client.ScheduleWorkflowAction{ID: footballIngestScheduleID, Workflow: "FootballIngestWorkflow", TaskQueue: queue,
			Args: []interface{}{ffwf.FootballIngestInput{FetchFuture: true, RunRetention: true}}},
	}
	fast := client.ScheduleOptions{
		ID: footballWatchdogScheduleID, Spec: client.ScheduleSpec{Intervals: []client.ScheduleIntervalSpec{{Every: cfg.ActiveFixturePollInterval}}},
		Action: &client.ScheduleWorkflowAction{ID: footballWatchdogScheduleID, Workflow: "FootballFeedWatchdogWorkflow", TaskQueue: queue,
			Args: []interface{}{ffwf.FootballFeedWatchdogInput{}}},
	}
	slow := client.ScheduleOptions{
		ID: footballRefreshScheduleID, Spec: client.ScheduleSpec{CronExpressions: []string{cfg.StagingPollCron}},
		Action: &client.ScheduleWorkflowAction{ID: footballRefreshScheduleID, Workflow: "FootballScheduleRefreshWorkflow", TaskQueue: queue,
			Args: []interface{}{ffwf.FootballScheduleRefreshInput{}}},
	}
	opts := []client.ScheduleOptions{daily, fast, slow}
	for i := range opts {
		opts[i].Paused = true
		opts[i].Note = "Native source installed; explicit reviewed enablement required"
		opts[i].Overlap = enums.SCHEDULE_OVERLAP_POLICY_SKIP
		opts[i].CatchupWindow = time.Minute
	}
	return opts
}

// ensureNativeFootballSchedules validates every existing action before creating
// any missing one. Partial creation is safe: newly installed schedules are paused.
func ensureNativeFootballSchedules(ctx context.Context, schedules footballSchedules, queue string, cfg config.WorkflowsConfig) error {
	if schedules == nil || queue == "" || cfg.ActiveFixturePollInterval <= 0 || cfg.StagingPollCron == "" {
		return fmt.Errorf("invalid native schedule installation")
	}
	options := nativeFootballSchedules(queue, cfg)
	missing := make([]client.ScheduleOptions, 0, len(options))
	for _, opt := range options {
		desc, err := schedules.GetHandle(ctx, opt.ID).Describe(ctx)
		var absent *serviceerror.NotFound
		if errors.As(err, &absent) {
			missing = append(missing, opt)
			continue
		}
		if err != nil {
			return fmt.Errorf("inspect native schedule %s: %w", opt.ID, err)
		}
		if err := validateNativeFootballSchedule(desc, opt); err != nil {
			return err
		}
	}
	for _, opt := range missing {
		if _, err := schedules.Create(ctx, opt); err != nil {
			if !errors.Is(err, sdktemporal.ErrScheduleAlreadyRunning) {
				return fmt.Errorf("create native schedule %s: %w", opt.ID, err)
			}
			// Another replica may have created the schedule after inspection.
			desc, err := schedules.GetHandle(ctx, opt.ID).Describe(ctx)
			if err != nil {
				return fmt.Errorf("inspect concurrent native schedule %s: %w", opt.ID, err)
			}
			if err := validateNativeFootballSchedule(desc, opt); err != nil {
				return err
			}
		}
	}
	return nil
}

// validateNativeFootballSchedule rejects incompatible source action/queue/args
// without undoing an operator's pause, cadence or supported overlap decision.
func validateNativeFootballSchedule(desc *client.ScheduleDescription, expected client.ScheduleOptions) error {
	if desc == nil {
		return fmt.Errorf("native schedule %s has no description", expected.ID)
	}
	actual, ok := desc.Schedule.Action.(*client.ScheduleWorkflowAction)
	want := expected.Action.(*client.ScheduleWorkflowAction)
	if !ok || actual == nil || actual.Workflow != want.Workflow || actual.TaskQueue != want.TaskQueue ||
		actual.ID != want.ID || !sameFootballScheduleArgs(actual.Args, want.Args) {
		return fmt.Errorf("native schedule %s has an incompatible action; explicit review required", expected.ID)
	}
	return nil
}

// sameFootballScheduleArgs compares SDK-described encoded payloads with typed
// creation arguments semantically, without treating JSON property order as data.
func sameFootballScheduleArgs(actual, expected []interface{}) bool {
	if len(actual) != len(expected) {
		return false
	}
	dc := converter.GetDefaultDataConverter()
	for i := range actual {
		decode := func(value interface{}) (interface{}, error) {
			payload, ok := value.(*commonpb.Payload)
			if !ok {
				var err error
				payload, err = dc.ToPayload(value)
				if err != nil {
					return nil, err
				}
			}
			var decoded interface{}
			if err := dc.FromPayload(payload, &decoded); err != nil {
				return nil, err
			}
			return decoded, nil
		}
		got, gotErr := decode(actual[i])
		want, wantErr := decode(expected[i])
		if gotErr != nil || wantErr != nil || !reflect.DeepEqual(got, want) {
			return false
		}
	}
	return true
}
