// Football startup checks detect opposite-source work without mutating schedules or claiming distributed exclusion.
package worker

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	commonpb "go.temporal.io/api/common/v1"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	workflowservice "go.temporal.io/api/workflowservice/v1"

	"github.com/vedantadhobley/found-footy/internal/config"
)

const footballCutoverExecutionLimit = 1000

// footballCutoverClient exposes namespace-scoped read RPCs. The raw schedule
// response is necessary because the SDK description drops Info.BufferSize.
type footballCutoverClient interface {
	Namespace() string
	WorkflowService() workflowservice.WorkflowServiceClient
}

// verifyFootballSourceCutover must run before any poller starts. It rejects
// detected opposite-source schedules, buffered actions and live executions.
// Operators must first stop/drain old replicas and exclude manual starts:
// visibility is eventually consistent and cannot prove process absence or
// prevent a new producer racing this read-only check. This is not a DB fence.
func verifyFootballSourceCutover(ctx context.Context, c footballCutoverClient, selected config.FootballProvider) error {
	if c == nil || c.Namespace() == "" || c.WorkflowService() == nil {
		return fmt.Errorf("football source cutover: missing Temporal reader")
	}
	var schedules, kinds []string
	switch selected {
	case config.FootballProviderESPN:
		schedules = []string{"ingest-scheduled-daily", "active-poll-scheduled", "staging-poll-scheduled"}
		kinds = []string{"IngestWorkflow", "ActivePollWorkflow", "StagingPollWorkflow"}
	case config.FootballProviderAPIFootball:
		schedules = []string{footballIngestScheduleID, footballWatchdogScheduleID, footballRefreshScheduleID}
		kinds = []string{"FootballIngestWorkflow", "FootballFeedWatchdogWorkflow", "FootballScheduleRefreshWorkflow", "FootballFeedWorkflow"}
	default:
		return fmt.Errorf("football source cutover: invalid selected provider")
	}
	checkCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	rpc := c.WorkflowService()
	checked := make(map[string]bool)
	for _, id := range schedules {
		desc, err := rpc.DescribeSchedule(checkCtx, &workflowservice.DescribeScheduleRequest{Namespace: c.Namespace(), ScheduleId: id})
		var absent *serviceerror.NotFound
		if errors.As(err, &absent) {
			continue
		}
		if err != nil {
			return fmt.Errorf("football source cutover: describe opposite schedule %s: %w", id, err)
		}
		if desc == nil || desc.Schedule == nil || desc.Schedule.State == nil || desc.Info == nil {
			return fmt.Errorf("football source cutover: incomplete opposite schedule %s", id)
		}
		if !desc.Schedule.State.Paused || desc.Info.BufferSize != 0 {
			return fmt.Errorf("football source cutover: opposite schedule %s must be paused with no buffered actions", id)
		}
		for _, execution := range desc.Info.RunningWorkflows {
			if err := verifyFootballExecutionClosed(checkCtx, rpc, c.Namespace(), execution, checked); err != nil {
				return err
			}
		}
		for _, action := range desc.Info.RecentActions {
			if action == nil {
				return fmt.Errorf("football source cutover: malformed recent action for %s", id)
			}
			if err := verifyFootballExecutionClosed(checkCtx, rpc, c.Namespace(), action.StartWorkflowResult, checked); err != nil {
				return err
			}
		}
	}
	// Visibility finds manually started source workflows as well as scheduled
	// actions. Describe latest execution, not a historical original run: retries,
	// resets and Continue-As-New may still own live work under the same ID.
	filters := make([]string, len(kinds))
	for i, kind := range kinds {
		filters[i] = "WorkflowType = '" + kind + "'"
	}
	request := &workflowservice.ListWorkflowExecutionsRequest{Namespace: c.Namespace(), PageSize: 100,
		Query: "ExecutionStatus = 'Running' AND (" + strings.Join(filters, " OR ") + ")"}
	seenPages := make(map[string]bool)
	for page := 0; page < 100; page++ {
		response, err := rpc.ListWorkflowExecutions(checkCtx, request)
		if err != nil {
			return fmt.Errorf("football source cutover: list opposite-source executions: %w", err)
		}
		if response == nil {
			return fmt.Errorf("football source cutover: incomplete workflow visibility response")
		}
		for _, info := range response.Executions {
			if info == nil {
				return fmt.Errorf("football source cutover: malformed workflow visibility entry")
			}
			if err := verifyFootballExecutionClosed(checkCtx, rpc, c.Namespace(), info.Execution, checked); err != nil {
				return err
			}
		}
		if len(response.NextPageToken) == 0 {
			return nil
		}
		token := string(response.NextPageToken)
		if seenPages[token] {
			return fmt.Errorf("football source cutover: repeated workflow visibility page")
		}
		seenPages[token] = true
		request.NextPageToken = append([]byte(nil), response.NextPageToken...)
	}
	return fmt.Errorf("football source cutover: workflow visibility page limit exceeded")
}

// verifyFootballExecutionClosed tolerates stale schedule/visibility references
// only after the authoritative latest execution is absent or demonstrably closed.
func verifyFootballExecutionClosed(ctx context.Context, rpc workflowservice.WorkflowServiceClient, namespace string, execution *commonpb.WorkflowExecution, checked map[string]bool) error {
	if execution == nil || execution.WorkflowId == "" {
		return fmt.Errorf("football source cutover: malformed workflow execution reference")
	}
	id := execution.WorkflowId
	if checked[id] {
		return nil
	}
	if len(checked) >= footballCutoverExecutionLimit {
		return fmt.Errorf("football source cutover: workflow inspection limit exceeded")
	}
	desc, err := rpc.DescribeWorkflowExecution(ctx, &workflowservice.DescribeWorkflowExecutionRequest{
		Namespace: namespace, Execution: &commonpb.WorkflowExecution{WorkflowId: id},
	})
	var absent *serviceerror.NotFound
	if errors.As(err, &absent) {
		checked[id] = true
		return nil
	}
	if err != nil {
		return fmt.Errorf("football source cutover: describe execution %s: %w", id, err)
	}
	if desc == nil || desc.WorkflowExecutionInfo == nil || desc.WorkflowExecutionInfo.Execution.GetWorkflowId() != id {
		return fmt.Errorf("football source cutover: incomplete workflow description for %s", id)
	}
	switch desc.WorkflowExecutionInfo.Status {
	case enumspb.WORKFLOW_EXECUTION_STATUS_COMPLETED, enumspb.WORKFLOW_EXECUTION_STATUS_FAILED,
		enumspb.WORKFLOW_EXECUTION_STATUS_CANCELED, enumspb.WORKFLOW_EXECUTION_STATUS_TERMINATED,
		enumspb.WORKFLOW_EXECUTION_STATUS_TIMED_OUT:
		if len(desc.PendingActivities) > 0 || desc.PendingWorkflowTask != nil {
			return fmt.Errorf("football source cutover: execution %s retains pending work", id)
		}
		checked[id] = true
		return nil
	default:
		return fmt.Errorf("football source cutover: opposite-source execution %s is not drained", id)
	}
}
