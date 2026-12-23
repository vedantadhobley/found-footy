// Tests for the scheduled Twitter maintenance workflow.
package workflow

import (
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"
	sdkworkflow "go.temporal.io/sdk/workflow"

	twittermaintenance "github.com/vedantadhobley/found-footy/internal/activity/twittermaintenance"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
)

// TestTwitterMaintenanceWorkflowScope pins the empty schedule input and the pre-change command.
func TestTwitterMaintenanceWorkflowScope(t *testing.T) {
	for _, tc := range []struct {
		name             string
		version          sdkworkflow.Version
		query, wantQuery string
	}{
		{"scheduled", 1, "", ""},
		{"explicit search", 1, "football", "football"},
		{"retained history", sdkworkflow.DefaultVersion, "", defaultTwitterCanaryQuery},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			env := suite.NewTestWorkflowEnvironment()
			env.RegisterWorkflow(TwitterMaintenanceWorkflow)
			env.RegisterActivity(&twittermaintenance.Activities{})
			env.OnGetVersion(sessionOnlyMaintenanceChangeID, sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).Return(tc.version).Once()
			want := twittermaintenance.RunTwitterMaintenanceInput{}
			result := twittermaintenance.RunTwitterMaintenanceOutput{StopReason: "session_verified"}
			if tc.wantQuery != "" {
				want = twittermaintenance.RunTwitterMaintenanceInput{
					Query: tc.wantQuery, MaxAgeMinutes: defaultTwitterCanaryMaxAge,
					MinTweets: defaultTwitterCanaryMinTweets, MinVideos: defaultTwitterCanaryMinVideos,
				}
				result = twittermaintenance.RunTwitterMaintenanceOutput{
					ResultState: twittercontract.ResultRendered, StopReason: "age", TweetsParsed: 4,
					Evidence: twittercontract.SearchEvidence{TimelineSeen: true, TimelineStatus: 200},
				}
			}
			env.OnActivity("RunTwitterMaintenance", mock.Anything, want).Return(result, nil).Once()
			env.ExecuteWorkflow(TwitterMaintenanceWorkflow, TwitterMaintenanceWorkflowInput{Query: tc.query})
			require.NoError(t, env.GetWorkflowError())
			var out twittermaintenance.RunTwitterMaintenanceOutput
			require.NoError(t, env.GetWorkflowResult(&out))
			require.Equal(t, result, out)
			env.AssertExpectations(t)
		})
	}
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
