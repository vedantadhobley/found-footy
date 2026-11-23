// Tests for the scheduled Twitter maintenance workflow.
package workflow

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"

	twittermaintenance "github.com/vedantadhobley/found-footy/internal/activity/twittermaintenance"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
)

func TestTwitterMaintenanceWorkflowUsesSafeDefaults(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterWorkflow(TwitterMaintenanceWorkflow)
	env.RegisterActivity(&twittermaintenance.Activities{})
	env.OnActivity("RunTwitterMaintenance", mock.Anything, mock.MatchedBy(func(in twittermaintenance.RunTwitterMaintenanceInput) bool {
		return in.Query == defaultTwitterCanaryQuery &&
			in.MaxAgeMinutes == defaultTwitterCanaryMaxAge &&
			in.MinTweets == defaultTwitterCanaryMinTweets &&
			in.MinVideos == defaultTwitterCanaryMinVideos
	})).Return(func(context.Context, twittermaintenance.RunTwitterMaintenanceInput) (twittermaintenance.RunTwitterMaintenanceOutput, error) {
		return twittermaintenance.RunTwitterMaintenanceOutput{
			ResultState: twittercontract.ResultRendered,
			Evidence: twittercontract.SearchEvidence{
				TimelineSeen: true, TimelineStatus: 200,
			},
			StopReason: "age", TweetsParsed: 4,
		}, nil
	})

	env.ExecuteWorkflow(TwitterMaintenanceWorkflow, TwitterMaintenanceWorkflowInput{})
	require.True(t, env.IsWorkflowCompleted())
	require.NoError(t, env.GetWorkflowError())
}

// TestTwitterMaintenanceWorkflowPreservesAPISkip keeps a scheduled no-op
// distinguishable from a successful browser authentication/search canary.
func TestTwitterMaintenanceWorkflowPreservesAPISkip(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterWorkflow(TwitterMaintenanceWorkflow)
	env.RegisterActivity(&twittermaintenance.Activities{TwitterAPIEnabled: true})
	env.ExecuteWorkflow(TwitterMaintenanceWorkflow, TwitterMaintenanceWorkflowInput{})
	require.True(t, env.IsWorkflowCompleted())
	require.NoError(t, env.GetWorkflowError())
	var out twittermaintenance.RunTwitterMaintenanceOutput
	require.NoError(t, env.GetWorkflowResult(&out))
	require.True(t, out.Skipped)
	require.Equal(t, "twitterapi_enabled", out.StopReason)
	require.Empty(t, out.ResultState)
}
