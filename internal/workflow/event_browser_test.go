// Operation-owned browser regressions run complete Temporal workflows offline.
package workflow_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	fleetactivity "github.com/vedantadhobley/found-footy/internal/activity/fleet"
	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	ffworkflow "github.com/vedantadhobley/found-footy/internal/workflow"
)

const browserOwnershipVersion = "ff-109-browser-ownership-v1"
const testBrowserWorkflow = "default-test-workflow-id"

// browserEnv restores the durable search decision, independently of the
// current worker's API selection and the candidate download state.
func browserEnv(s *testsuite.WorkflowTestSuite, state discoveryactivity.LoadEventRecoveryStateOutput) *testsuite.TestWorkflowEnvironment {
	cfg := twitterAPIWorkflowConfig()
	state.TwitterRoute = twitterRouteForTest(discoverycontract.TwitterFirefox)
	if state.BrowserSearchEnded == nil {
		state.BrowserSearchEnded = new(bool)
	}
	cfg.TwitterRoute = twitterRouteForTest(discoverycontract.TwitterAPI)
	return twitterRouteEnv(s, cfg, state)
}

// TestBrowserRecoveryAfterLastCheckpoint never creates another browser to
// close an exhausted operation. An existing end receipt skips even teardown.
func TestBrowserRecoveryAfterLastCheckpoint(t *testing.T) {
	ended := true
	for _, tc := range []struct {
		name   string
		state  discoveryactivity.LoadEventRecoveryStateOutput
		outage bool
	}{
		{"marker", discoveryactivity.LoadEventRecoveryStateOutput{BrowserSearchEnded: &ended}, false},
		{"marker after recovery", discoveryactivity.LoadEventRecoveryStateOutput{BrowserSearchEnded: &ended,
			AttemptsCompleted: 1, UnavailableAttempts: 1, LastSearchState: twittercontract.ResultExplicitEmpty}, false},
		{"marker after outage with increased budget", discoveryactivity.LoadEventRecoveryStateOutput{BrowserSearchEnded: &ended,
			UnavailableAttempts: 2, LastSearchState: twittercontract.ResultUnknownTimeout}, true},
		{"marker after partial refusal", discoveryactivity.LoadEventRecoveryStateOutput{BrowserSearchEnded: &ended,
			UnavailableAttempts: 1, LastSearchState: twittercontract.ResultRendered, LastSearchEvidence: twittercontract.SearchEvidence{TimelineStatus: 429}}, true},
		{"attempts", discoveryactivity.LoadEventRecoveryStateOutput{AttemptsCompleted: 1}, false},
		{"outage", discoveryactivity.LoadEventRecoveryStateOutput{UnavailableAttempts: 3}, true},
		{"refusal", discoveryactivity.LoadEventRecoveryStateOutput{UnavailableAttempts: 1, LastSearchEvidence: twittercontract.SearchEvidence{TimelineStatus: 429}}, true},
		{"shared stop", discoveryactivity.LoadEventRecoveryStateOutput{UnavailableAttempts: 1, LastSearchEvidence: twittercontract.SearchEvidence{AccountStopped: true}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			env := browserEnv(&suite, tc.state)
			in := stdDiscoveryInput()
			if tc.state.BrowserSearchEnded == nil {
				env.OnActivity("EndBrowserSearch", mock.Anything, mock.Anything).Return(nil).Once()
				env.OnActivity("ReleaseFirefox", mock.Anything, fleetactivity.ReleaseFirefoxInput{EventID: in.EventID, WorkflowID: testBrowserWorkflow}).Return(nil).Once()
			}
			env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
			requireDone(t, env)
			var out ffworkflow.EventWorkflowOutput
			require.NoError(t, env.GetWorkflowResult(&out))
			require.Equal(t, tc.outage, out.SearchOutageExhausted)
			if tc.outage {
				require.Equal(t, "twitter_unavailable", out.OutcomeClass)
			} else {
				require.Equal(t, "no_candidates", out.OutcomeClass)
			}
			for _, name := range []string{"ProvisionFirefox", "SearchTweets", "FetchTeamAliases", "StartTwitterAPISearch"} {
				env.AssertNumberOfCalls(t, name, 0)
			}
			if tc.state.BrowserSearchEnded != nil {
				env.AssertNumberOfCalls(t, "ReleaseFirefox", 0)
				env.AssertNumberOfCalls(t, "EndBrowserSearch", 0)
			}
			env.AssertExpectations(t)
		})
	}
}

// TestBrowserRefusalStopsAndReleaseFailureDoesNotFailProcessing refuses
// retries through another browser, even if the results page partially rendered.
func TestBrowserRefusalStopsAndReleaseFailureDoesNotFailProcessing(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := browserEnv(&suite, discoveryactivity.LoadEventRecoveryStateOutput{})
	in := stdDiscoveryInput()
	mockBrowserAcquisition(env, in)
	env.OnActivity("SearchTweets", mock.Anything, mock.Anything).Return(discoveryactivity.SearchTweetsOutput{
		ResultState: twittercontract.ResultRendered, Evidence: twittercontract.SearchEvidence{TimelineStatus: 429},
	}, nil).Once()
	env.OnActivity("EndBrowserSearch", mock.Anything, discoveryactivity.EndBrowserSearchInput{
		Owner: discoverycontract.BrowserOwner{EventID: in.EventID, WorkflowID: testBrowserWorkflow}, Unavailable: 1,
	}).Return(nil).Once()
	env.OnActivity("ReleaseFirefox", mock.Anything, ownedRelease(in)).Return(errors.New("Docker unavailable")).Twice()
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
	requireDone(t, env)
	env.AssertNumberOfCalls(t, "MarkDownstreamComplete", 1)
	env.AssertExpectations(t)
}

// TestBrowserCheckpointFailureLeavesOperationOpen makes failed persistence
// recoverable; cleanup must not implicitly turn failure into completion.
func TestBrowserCheckpointFailureLeavesOperationOpen(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := browserEnv(&suite, discoveryactivity.LoadEventRecoveryStateOutput{})
	in := stdDiscoveryInput()
	mockBrowserAcquisition(env, in)
	env.OnActivity("SearchTweets", mock.Anything, mock.Anything).Return(discoveryactivity.SearchTweetsOutput{
		ResultState: twittercontract.ResultExplicitEmpty,
	}, nil).Once()
	env.OnActivity("EndBrowserSearch", mock.Anything, mock.Anything).
		Return(temporal.NewNonRetryableApplicationError("conflicting progress", "test", nil)).Once()
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
	require.ErrorContains(t, env.GetWorkflowError(), "conflicting progress")
	env.AssertNumberOfCalls(t, "ReleaseFirefox", 0)
	env.AssertNumberOfCalls(t, "MarkDownstreamComplete", 0)
	env.AssertExpectations(t)
}

// ownedRelease checks the exact container receipt, not just the event.
func ownedRelease(in ffworkflow.EventWorkflowInput) fleetactivity.ReleaseFirefoxInput {
	return fleetactivity.ReleaseFirefoxInput{EventID: in.EventID, WorkflowID: testBrowserWorkflow, ContainerID: "physical-id"}
}

// TestBrowserCancellationWithdrawsOnlyTheOperation leaves the final decision
// to the demand check: cancellation alone must not close a successor's search.
func TestBrowserCancellationWithdrawsOnlyTheOperation(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := browserEnv(&suite, discoveryactivity.LoadEventRecoveryStateOutput{})
	in := stdDiscoveryInput()
	env.OnActivity("ProvisionFirefox", mock.Anything, mock.Anything).After(20*time.Second).
		Return(fleetactivity.ProvisionFirefoxOutput{ContainerID: "late"}, nil).Once()
	env.OnActivity("ReleaseFirefox", mock.Anything, fleetactivity.ReleaseFirefoxInput{
		EventID: in.EventID, WorkflowID: testBrowserWorkflow,
	}).Return(nil).Once()
	env.RegisterDelayedCallback(env.CancelWorkflow, time.Second)
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
	require.True(t, temporal.IsCanceledError(env.GetWorkflowError()))
	for _, name := range []string{"SearchTweets", "EndBrowserSearch", "MarkDownstreamComplete"} {
		env.AssertNumberOfCalls(t, name, 0)
	}
	env.AssertExpectations(t)
}

// mockBrowserAcquisition covers the handoff when no feed warm-up ran.
func mockBrowserAcquisition(env *testsuite.TestWorkflowEnvironment, in ffworkflow.EventWorkflowInput) {
	env.OnActivity("ProvisionFirefox", mock.Anything, fleetactivity.ProvisionFirefoxInput{
		EventID: in.EventID, WorkflowID: testBrowserWorkflow,
	}).Return(fleetactivity.ProvisionFirefoxOutput{ContainerID: "physical-id"}, nil).Once()
}

// TestBrowserEndsBeforeOtherProducersAndCandidates holds the independent
// ESPN producer and the video pipeline open after the final browser scan.
func TestBrowserEndsBeforeOtherProducersAndCandidates(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	cfg := twitterAPIWorkflowConfig()
	cfg.TwitterRoute, cfg.ESPNEnabled = twitterRouteForTest(discoverycontract.TwitterFirefox), true
	env := twitterRouteEnv(&suite, cfg, discoveryactivity.LoadEventRecoveryStateOutput{
		TwitterRoute: cfg.TwitterRoute, BrowserSearchEnded: new(bool),
	})
	in := stdDiscoveryInput()
	mockBrowserAcquisition(env, in)
	env.OnActivity("SearchTweets", mock.Anything, mock.MatchedBy(func(req discoveryactivity.SearchTweetsInput) bool {
		return req.WorkflowID == testBrowserWorkflow && req.ContainerID == "physical-id" &&
			req.RequireEventTarget && req.Query == "(salah OR Liverpool) filter:videos" && req.Window != nil
	})).Return(discoveryactivity.SearchTweetsOutput{ResultState: twittercontract.ResultRendered,
		Videos: []twittercontract.VideoRef{{TweetURL: discoverycontract.TwitterTweetURL("1111111111111111111"), VideoPageURL: waitingFile}},
	}, nil).Once()
	env.OnActivity("StoreCandidate", mock.Anything, mock.Anything).Return(discoveryactivity.StoreCandidateOutput{Inserted: true}, nil).Once()
	env.OnActivity("DownloadAndStage", mock.Anything, mock.Anything).After(time.Minute).
		Return(videoactivity.DownloadAndStageOutput{Outcome: videoactivity.OutcomeRejected, RejectReason: "test"}, nil).Once()
	env.OnActivity("UpsertCandidateOutcome", mock.Anything, mock.Anything).Return(nil).Once()
	env.OnActivity("SearchESPN", mock.Anything, mock.Anything).After(30*time.Second).Return(discoveryactivity.SearchESPNOutput{}, nil).Once()
	env.OnActivity("RecordESPNProgress", mock.Anything, mock.Anything).Return(nil).Once()
	env.OnActivity("EndBrowserSearch", mock.Anything, discoveryactivity.EndBrowserSearchInput{
		Owner: discoverycontract.BrowserOwner{EventID: in.EventID, WorkflowID: testBrowserWorkflow}, Attempts: 1,
	}).Return(nil).Once()
	env.OnActivity("ReleaseFirefox", mock.Anything, ownedRelease(in)).Return(nil).Once()
	var order []string
	env.SetOnActivityStartedListener(func(info *activity.Info, _ context.Context, _ converter.EncodedValues) {
		order = append(order, info.ActivityType.Name)
	})
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
	requireDone(t, env)
	want := []string{"StoreCandidate", "RecordDiscoveryProgress", "EndBrowserSearch", "ReleaseFirefox", "RecordESPNProgress", "UpsertCandidateOutcome", "MarkDownstreamComplete"}
	for i := 1; i < len(want); i++ {
		require.Less(t, indexOfRouteActivity(t, order, want[i-1]), indexOfRouteActivity(t, order, want[i]), "%v", order)
	}
	env.AssertExpectations(t)
}
