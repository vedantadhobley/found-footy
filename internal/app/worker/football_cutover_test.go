// Source-cutover tests exercise read-only Temporal gates without implying visibility is distributed exclusion.
package worker

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	commonpb "go.temporal.io/api/common/v1"
	enumspb "go.temporal.io/api/enums/v1"
	schedulepb "go.temporal.io/api/schedule/v1"
	"go.temporal.io/api/serviceerror"
	workflowpb "go.temporal.io/api/workflow/v1"
	workflowservice "go.temporal.io/api/workflowservice/v1"
	"google.golang.org/grpc"

	"github.com/vedantadhobley/found-footy/internal/config"
)

// cutoverRPCFake deliberately leaves mutations unimplemented: an accidental
// schedule update or pause calls its nil embedded interface and fails the test.
type cutoverRPCFake struct {
	workflowservice.WorkflowServiceClient
	schedules    map[string]*workflowservice.DescribeScheduleResponse
	scheduleErrs map[string]error
	workflows    map[string]*workflowservice.DescribeWorkflowExecutionResponse
	workflowErrs map[string]error
	pages        map[string]*workflowservice.ListWorkflowExecutionsResponse
	listErr      error
	queries      []string
	pageTokens   []string
	described    []*commonpb.WorkflowExecution
	bounded      bool
}

// DescribeSchedule preserves raw buffer state that the public SDK description omits.
func (f *cutoverRPCFake) DescribeSchedule(ctx context.Context, in *workflowservice.DescribeScheduleRequest, _ ...grpc.CallOption) (*workflowservice.DescribeScheduleResponse, error) {
	_, f.bounded = ctx.Deadline()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := f.scheduleErrs[in.ScheduleId]; err != nil {
		return nil, err
	}
	if desc, ok := f.schedules[in.ScheduleId]; ok {
		return desc, nil
	}
	return nil, serviceerror.NewNotFound("absent")
}

// ListWorkflowExecutions returns controlled visibility pages, including stale data.
func (f *cutoverRPCFake) ListWorkflowExecutions(_ context.Context, in *workflowservice.ListWorkflowExecutionsRequest, _ ...grpc.CallOption) (*workflowservice.ListWorkflowExecutionsResponse, error) {
	f.queries = append(f.queries, in.Query)
	f.pageTokens = append(f.pageTokens, string(in.NextPageToken))
	if f.listErr != nil {
		return nil, f.listErr
	}
	if page, ok := f.pages[string(in.NextPageToken)]; ok {
		return page, nil
	}
	return &workflowservice.ListWorkflowExecutionsResponse{}, nil
}

// DescribeWorkflowExecution records that original run references are deliberately not pinned.
func (f *cutoverRPCFake) DescribeWorkflowExecution(_ context.Context, in *workflowservice.DescribeWorkflowExecutionRequest, _ ...grpc.CallOption) (*workflowservice.DescribeWorkflowExecutionResponse, error) {
	f.described = append(f.described, &commonpb.WorkflowExecution{WorkflowId: in.Execution.WorkflowId, RunId: in.Execution.RunId})
	if err := f.workflowErrs[in.Execution.WorkflowId]; err != nil {
		return nil, err
	}
	if desc, ok := f.workflows[in.Execution.WorkflowId]; ok {
		return desc, nil
	}
	return nil, serviceerror.NewNotFound("absent")
}

// cutoverClientFake supplies the namespace without implementing any worker or schedule lifecycle.
type cutoverClientFake struct{ rpc *cutoverRPCFake }

// Namespace keeps all test RPCs scoped to one application environment.
func (cutoverClientFake) Namespace() string { return "found-footy-cutover-test" }

// WorkflowService exposes only the fake's read implementations.
func (f cutoverClientFake) WorkflowService() workflowservice.WorkflowServiceClient { return f.rpc }

// newCutoverFake starts with absent schedules and no visible executions.
func newCutoverFake() (cutoverClientFake, *cutoverRPCFake) {
	f := &cutoverRPCFake{
		schedules: make(map[string]*workflowservice.DescribeScheduleResponse), scheduleErrs: make(map[string]error),
		workflows: make(map[string]*workflowservice.DescribeWorkflowExecutionResponse), workflowErrs: make(map[string]error),
		pages: make(map[string]*workflowservice.ListWorkflowExecutionsResponse),
	}
	return cutoverClientFake{rpc: f}, f
}

// pausedCutoverSchedule supplies explicit pause and buffer metadata, not inferred inactivity.
func pausedCutoverSchedule() *workflowservice.DescribeScheduleResponse {
	return &workflowservice.DescribeScheduleResponse{
		Schedule: &schedulepb.Schedule{State: &schedulepb.ScheduleState{Paused: true}}, Info: &schedulepb.ScheduleInfo{},
	}
}

// cutoverExecution describes the authoritative latest run under a known workflow identity.
func cutoverExecution(id string, status enumspb.WorkflowExecutionStatus) *workflowservice.DescribeWorkflowExecutionResponse {
	return &workflowservice.DescribeWorkflowExecutionResponse{WorkflowExecutionInfo: &workflowpb.WorkflowExecutionInfo{
		Execution: &commonpb.WorkflowExecution{WorkflowId: id, RunId: "latest-run"}, Status: status,
	}}
}

// TestFootballCutoverChecksOnlyOppositeSource keeps selected-source restarts and shared media workflows available.
func TestFootballCutoverChecksOnlyOppositeSource(t *testing.T) {
	for _, provider := range []config.FootballProvider{config.FootballProviderESPN, config.FootballProviderAPIFootball} {
		t.Run(string(provider), func(t *testing.T) {
			client, rpc := newCutoverFake()
			require.NoError(t, verifyFootballSourceCutover(context.Background(), client, provider))
			require.True(t, rpc.bounded)
			require.Len(t, rpc.queries, 1)
			if provider == config.FootballProviderESPN {
				require.Contains(t, rpc.queries[0], "WorkflowType = 'IngestWorkflow'")
				require.NotContains(t, rpc.queries[0], "FootballFeedWorkflow")
			} else {
				require.Contains(t, rpc.queries[0], "WorkflowType = 'FootballFeedWorkflow'")
				require.NotContains(t, rpc.queries[0], "WorkflowType = 'IngestWorkflow'")
			}
			require.NotContains(t, rpc.queries[0], "EventWorkflow")
			require.NotContains(t, rpc.queries[0], "VideoWorkflow")
		})
	}
}

// TestFootballCutoverRequiresPauseAndEmptyBuffer rejects a paused schedule that can still dispatch buffered work.
func TestFootballCutoverRequiresPauseAndEmptyBuffer(t *testing.T) {
	for _, scenario := range []string{"unpaused", "buffered", "missing state", "missing info", "nil response", "unavailable"} {
		t.Run(scenario, func(t *testing.T) {
			client, rpc := newCutoverFake()
			desc := pausedCutoverSchedule()
			switch scenario {
			case "unpaused":
				desc.Schedule.State.Paused = false
			case "buffered":
				desc.Info.BufferSize = 1
			case "missing state":
				desc.Schedule.State = nil
			case "missing info":
				desc.Info = nil
			case "nil response":
				desc = nil
			case "unavailable":
				rpc.scheduleErrs["ingest-scheduled-daily"] = serviceerror.NewUnavailable("offline")
			}
			rpc.schedules["ingest-scheduled-daily"] = desc
			require.Error(t, verifyFootballSourceCutover(context.Background(), client, config.FootballProviderESPN))
			require.Empty(t, rpc.queries)
		})
	}
}

// TestFootballCutoverDescribesScheduleReferences follows current runs after retries or Continue-As-New.
func TestFootballCutoverDescribesScheduleReferences(t *testing.T) {
	for _, status := range []enumspb.WorkflowExecutionStatus{enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING, enumspb.WORKFLOW_EXECUTION_STATUS_COMPLETED} {
		t.Run(status.String(), func(t *testing.T) {
			client, rpc := newCutoverFake()
			desc := pausedCutoverSchedule()
			ref := &commonpb.WorkflowExecution{WorkflowId: "scheduled-old", RunId: "original-run"}
			desc.Info.RunningWorkflows = []*commonpb.WorkflowExecution{ref}
			desc.Info.RecentActions = []*schedulepb.ScheduleActionResult{{StartWorkflowResult: ref}}
			rpc.schedules["active-poll-scheduled"] = desc
			rpc.workflows[ref.WorkflowId] = cutoverExecution(ref.WorkflowId, status)
			err := verifyFootballSourceCutover(context.Background(), client, config.FootballProviderESPN)
			if status == enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING {
				require.ErrorContains(t, err, "not drained")
			} else {
				require.NoError(t, err, "stale running references need not prevent a proven drain")
			}
			require.Len(t, rpc.described, 1, "the same execution is inspected once across references")
			require.Empty(t, rpc.described[0].RunId, "an original closed run cannot hide a live successor")
		})
	}
}

// TestFootballCutoverRecentActionCatchesMissingRunningReference checks server schedule metadata beyond visibility.
func TestFootballCutoverRecentActionCatchesMissingRunningReference(t *testing.T) {
	client, rpc := newCutoverFake()
	desc := pausedCutoverSchedule()
	desc.Info.RecentActions = []*schedulepb.ScheduleActionResult{{StartWorkflowResult: &commonpb.WorkflowExecution{WorkflowId: "recent-action"}}}
	rpc.schedules["staging-poll-scheduled"] = desc
	rpc.workflows["recent-action"] = cutoverExecution("recent-action", enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING)
	require.ErrorContains(t, verifyFootballSourceCutover(context.Background(), client, config.FootballProviderESPN), "not drained")
}

// TestFootballCutoverPaginatesManualExecutions rejects source work even when it was not scheduled.
func TestFootballCutoverPaginatesManualExecutions(t *testing.T) {
	client, rpc := newCutoverFake()
	rpc.pages[""] = &workflowservice.ListWorkflowExecutionsResponse{NextPageToken: []byte("page-two")}
	rpc.pages["page-two"] = &workflowservice.ListWorkflowExecutionsResponse{Executions: []*workflowpb.WorkflowExecutionInfo{{
		Execution: &commonpb.WorkflowExecution{WorkflowId: "manual-ingest"},
	}}}
	rpc.workflows["manual-ingest"] = cutoverExecution("manual-ingest", enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING)
	require.ErrorContains(t, verifyFootballSourceCutover(context.Background(), client, config.FootballProviderESPN), "not drained")
	require.Equal(t, []string{"", "page-two"}, rpc.pageTokens)
}

// TestFootballCutoverAllowsStaleVisibilityAfterAuthoritativeDrain distinguishes visibility lag from live work.
func TestFootballCutoverAllowsStaleVisibilityAfterAuthoritativeDrain(t *testing.T) {
	client, rpc := newCutoverFake()
	rpc.pages[""] = &workflowservice.ListWorkflowExecutionsResponse{Executions: []*workflowpb.WorkflowExecutionInfo{{Execution: &commonpb.WorkflowExecution{WorkflowId: "old-manual"}}}}
	rpc.workflows["old-manual"] = cutoverExecution("old-manual", enumspb.WORKFLOW_EXECUTION_STATUS_COMPLETED)
	require.NoError(t, verifyFootballSourceCutover(context.Background(), client, config.FootballProviderESPN))
	rpc.workflows["old-manual"].PendingActivities = []*workflowpb.PendingActivityInfo{{}}
	require.ErrorContains(t, verifyFootballSourceCutover(context.Background(), client, config.FootballProviderESPN), "retains pending work")
}

// TestFootballCutoverLegacyRollbackRequiresNativeOwnersDrained does not confuse stopping controllers with stopping readers.
func TestFootballCutoverLegacyRollbackRequiresNativeOwnersDrained(t *testing.T) {
	client, rpc := newCutoverFake()
	rpc.pages[""] = &workflowservice.ListWorkflowExecutionsResponse{Executions: []*workflowpb.WorkflowExecutionInfo{{Execution: &commonpb.WorkflowExecution{WorkflowId: "football-feed-41-1"}}}}
	rpc.workflows["football-feed-41-1"] = cutoverExecution("football-feed-41-1", enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING)
	require.ErrorContains(t, verifyFootballSourceCutover(context.Background(), client, config.FootballProviderAPIFootball), "not drained")
	require.Contains(t, rpc.queries[0], "FootballFeedWorkflow")
}

// TestFootballCutoverFailsClosedOnUnavailableOrMalformedReads avoids treating uncertainty as absence.
func TestFootballCutoverFailsClosedOnUnavailableOrMalformedReads(t *testing.T) {
	for _, scenario := range []string{"list error", "nil page", "nil entry", "missing ID", "describe error", "nil description", "unknown status", "repeated page"} {
		t.Run(scenario, func(t *testing.T) {
			client, rpc := newCutoverFake()
			rpc.pages[""] = &workflowservice.ListWorkflowExecutionsResponse{Executions: []*workflowpb.WorkflowExecutionInfo{{Execution: &commonpb.WorkflowExecution{WorkflowId: "manual"}}}}
			rpc.workflows["manual"] = cutoverExecution("manual", enumspb.WORKFLOW_EXECUTION_STATUS_COMPLETED)
			switch scenario {
			case "list error":
				rpc.listErr = errors.New("visibility unavailable")
			case "nil page":
				rpc.pages[""] = nil
			case "nil entry":
				rpc.pages[""].Executions = []*workflowpb.WorkflowExecutionInfo{nil}
			case "missing ID":
				rpc.pages[""].Executions[0].Execution = nil
			case "describe error":
				rpc.workflowErrs["manual"] = serviceerror.NewUnavailable("offline")
			case "nil description":
				rpc.workflows["manual"] = nil
			case "unknown status":
				rpc.workflows["manual"].WorkflowExecutionInfo.Status = enumspb.WORKFLOW_EXECUTION_STATUS_UNSPECIFIED
			case "repeated page":
				rpc.pages[""] = &workflowservice.ListWorkflowExecutionsResponse{NextPageToken: []byte("repeat")}
				rpc.pages["repeat"] = &workflowservice.ListWorkflowExecutionsResponse{NextPageToken: []byte("repeat")}
			}
			require.Error(t, verifyFootballSourceCutover(context.Background(), client, config.FootballProviderESPN))
		})
	}
}
