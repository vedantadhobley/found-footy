// Multi-source workflow tests keep ESPN progress and candidate ownership independent of X.
package workflow_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	ffworkflow "github.com/vedantadhobley/found-footy/internal/workflow"
)

// TestEventESPNProcessesDuringXOutage deduplicates repeated scans and drains both producers.
func TestEventESPNProcessesDuringXOutage(t *testing.T) {
	var s testsuite.WorkflowTestSuite
	cfg := discoveryactivity.GetDiscoveryConfigOutput{ESPNEnabled: true, MaxAttempts: 2, MaxUnavailableAttempts: 2, AttemptSpacing: time.Minute, QueryTimeout: time.Minute, MaxAgeMinutes: 3}
	env := baseEventEnvWithOptions(&s, discoveryactivity.LoadEventRecoveryStateOutput{}, videoactivity.LoadEventAssetsOutput{}, true, true, false, false, false, false, cfg)
	env.RegisterActivity(&discoveryactivity.ESPNActivities{})
	in := stdDiscoveryInput()
	evidence := discoverycontract.CandidateEvidence{EventID: in.EventID, FixtureID: in.FixtureID, SearchAttempt: 1, Query: "espn:fixture:401882799",
		TweetURL: discoverycontract.ESPNPageURL("50550290"), VideoPageURL: discoverycontract.ESPNPageURL("50550290"),
		Reference: &discoverycontract.CandidateReference{Source: discoverycontract.CandidateSourceESPN, ID: "50550290", MatchID: "401882799", PlayID: "55461856"}}
	env.OnActivity("SearchESPN", mock.Anything, mock.Anything).Return(func(_ context.Context, search discoveryactivity.SearchESPNInput) (discoveryactivity.SearchESPNOutput, error) {
		copy := evidence
		copy.SearchAttempt = search.Attempt
		return discoveryactivity.SearchESPNOutput{Candidates: []discoverycontract.CandidateEvidence{copy}}, nil
	})
	env.OnActivity("SearchTweets", mock.Anything, mock.Anything).Return(discoveryactivity.SearchTweetsOutput{ResultState: twittercontract.ResultUpstreamError}, nil)
	env.OnActivity("RecordESPNProgress", mock.Anything, mock.Anything).Return(nil)
	env.OnActivity("StoreCandidate", mock.Anything, mock.Anything).Return(discoveryactivity.StoreCandidateOutput{Inserted: true}, nil)
	env.OnActivity("DownloadAndStage", mock.Anything, mock.MatchedBy(func(download videoactivity.DownloadAndStageInput) bool {
		return download.Reference != nil && download.Reference.ID == "50550290"
	})).Return(videoactivity.DownloadAndStageOutput{Outcome: videoactivity.OutcomeRejected, RejectReason: "test-terminal"}, nil)
	env.OnActivity("UpsertCandidateOutcome", mock.Anything, mock.Anything).Return(nil)
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
	require.NoError(t, env.GetWorkflowError())
	var out ffworkflow.EventWorkflowOutput
	require.NoError(t, env.GetWorkflowResult(&out))
	require.True(t, out.Completed)
	require.Equal(t, 1, out.CandidatesFound)
	env.AssertNumberOfCalls(t, "DownloadAndStage", 1)
	env.AssertNumberOfCalls(t, "StoreCandidate", 1)
	env.AssertNumberOfCalls(t, "RecordESPNProgress", 2)
	env.AssertNumberOfCalls(t, "SearchESPN", 2)
}

// TestEventESPNRecoveryKeepsItsOwnBudget avoids restarting a completed media window.
func TestEventESPNRecoveryKeepsItsOwnBudget(t *testing.T) {
	var s testsuite.WorkflowTestSuite
	cfg := discoveryactivity.GetDiscoveryConfigOutput{ESPNEnabled: true, MaxAttempts: 1, MaxUnavailableAttempts: 1, AttemptSpacing: time.Minute, QueryTimeout: time.Minute, MaxAgeMinutes: 3}
	env := baseEventEnvWithOptions(&s, discoveryactivity.LoadEventRecoveryStateOutput{ESPNPollsCompleted: 1}, videoactivity.LoadEventAssetsOutput{}, true, true, false, false, false, false, cfg)
	env.RegisterActivity(&discoveryactivity.ESPNActivities{})
	env.OnActivity("SearchTweets", mock.Anything, mock.Anything).Return(discoveryactivity.SearchTweetsOutput{}, nil)
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, stdDiscoveryInput())
	require.NoError(t, env.GetWorkflowError())
	env.AssertNumberOfCalls(t, "SearchESPN", 0)
	env.AssertNumberOfCalls(t, "RecordESPNProgress", 0)
	env.AssertNumberOfCalls(t, "SearchTweets", 1)
}

// TestEventESPNRetryOnlyReplayNeverSearches preserves explicit operator scope.
func TestEventESPNRetryOnlyReplayNeverSearches(t *testing.T) {
	var s testsuite.WorkflowTestSuite
	cfg := discoveryactivity.GetDiscoveryConfigOutput{ESPNEnabled: true, MaxAttempts: 1, MaxUnavailableAttempts: 1, AttemptSpacing: time.Minute, QueryTimeout: time.Minute, MaxAgeMinutes: 3}
	env := baseEventEnvWithOptions(&s, discoveryactivity.LoadEventRecoveryStateOutput{SuppressDiscovery: true}, videoactivity.LoadEventAssetsOutput{}, true, true, false, false, false, false, cfg)
	env.RegisterActivity(&discoveryactivity.ESPNActivities{})
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, stdDiscoveryInput())
	require.NoError(t, env.GetWorkflowError())
	env.AssertNumberOfCalls(t, "SearchESPN", 0)
	env.AssertNumberOfCalls(t, "SearchTweets", 0)
	env.AssertNumberOfCalls(t, "RecordESPNProgress", 0)
}

// TestEventRetryOnlyReplayWithESPNOffNeverSearches honors operator scope even
// when the current X attempt limit exceeds the replay's original checkpoint.
func TestEventRetryOnlyReplayWithESPNOffNeverSearches(t *testing.T) {
	var s testsuite.WorkflowTestSuite
	cfg := discoveryactivity.GetDiscoveryConfigOutput{MaxAttempts: 15, MaxUnavailableAttempts: 15, AttemptSpacing: time.Minute, QueryTimeout: time.Minute, MaxAgeMinutes: 3}
	env := baseEventEnvWithOptions(&s, discoveryactivity.LoadEventRecoveryStateOutput{AttemptsCompleted: 10, SuppressDiscovery: true}, videoactivity.LoadEventAssetsOutput{}, true, true, false, false, false, false, cfg)
	env.RegisterActivity(&discoveryactivity.ESPNActivities{})
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, stdDiscoveryInput())
	require.NoError(t, env.GetWorkflowError())
	env.AssertNumberOfCalls(t, "SearchESPN", 0)
	env.AssertNumberOfCalls(t, "SearchTweets", 0)
	env.AssertNumberOfCalls(t, "RecordESPNProgress", 0)
	env.AssertNumberOfCalls(t, "RecordDiscoveryProgress", 0)
}
