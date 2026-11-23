// Scoped replay tests require durable source agreement before any browser, API or candidate work.
package workflow_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/testsuite"
	sdkworkflow "go.temporal.io/sdk/workflow"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	ffworkflow "github.com/vedantadhobley/found-footy/internal/workflow"
)

const replaySourceChangeIDForTest = "ff-109-replay-search-source-v1"

// TestEventReplaySourceRejectsUnpreparedOrChangedChoice forbids workflow input from granting API access itself.
func TestEventReplaySourceRejectsUnpreparedOrChangedChoice(t *testing.T) {
	api := discoverycontract.ReplaySearchSourceTwitterAPI
	for _, tc := range []struct {
		name          string
		input, stored discoverycontract.ReplaySearchSource
		version       sdkworkflow.Version
		apiVersion    sdkworkflow.Version
		suppressed    bool
	}{
		{"unprepared", api, "", 1, 1, false},
		{"dropped-input", "", api, 1, 1, false},
		{"suppressed-discovery", api, api, 1, 1, true},
		{"legacy-source-history", api, api, sdkworkflow.DefaultVersion, 1, false},
		{"legacy-browser-history", api, api, 1, sdkworkflow.DefaultVersion, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			cfg := twitterAPIWorkflowConfig()
			cfg.TwitterAPIEnabled = false
			env := twitterAPIWorkflowEnv(&suite, cfg, discoveryactivity.LoadEventRecoveryStateOutput{
				ReplaySearchSource: tc.stored, SuppressDiscovery: tc.suppressed,
			}, tc.apiVersion)
			env.OnGetVersion(replaySourceChangeIDForTest, sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).Return(tc.version).Once()
			read := false
			env.SetOnActivityStartedListener(func(info *activity.Info, _ context.Context, args converter.EncodedValues) {
				if info.ActivityType.Name != "LoadEventRecoveryState" {
					return
				}
				var recovery discoveryactivity.LoadEventRecoveryStateInput
				require.NoError(t, args.Get(&recovery))
				require.Equal(t, tc.version != sdkworkflow.DefaultVersion, recovery.LoadReplaySearchSource)
				read = true
			})
			in := stdDiscoveryInput()
			in.ReplaySearchSource = tc.input
			env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
			require.True(t, env.IsWorkflowCompleted())
			require.ErrorContains(t, env.GetWorkflowError(), "replay search")
			require.True(t, read)
			for _, name := range []string{"StartTwitterAPISearch", "FetchTwitterAPIPage", "SearchTweets", "SearchESPN", "StoreCandidate", "DownloadAndStage", "MarkDownstreamComplete", "ReleaseFirefox"} {
				env.AssertNumberOfCalls(t, name, 0)
			}
			env.AssertExpectations(t)
		})
	}
}

// TestEventReplaySourceDoesNotEnableOtherEvents keeps global-off ordinary and historical browser paths unchanged.
func TestEventReplaySourceDoesNotEnableOtherEvents(t *testing.T) {
	for _, version := range []sdkworkflow.Version{sdkworkflow.DefaultVersion, 1} {
		t.Run(fmt.Sprintf("version_%d", version), func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			cfg := twitterAPIWorkflowConfig()
			cfg.TwitterAPIEnabled, cfg.FleetEnabled = false, false
			env := twitterAPIWorkflowEnv(&suite, cfg, discoveryactivity.LoadEventRecoveryStateOutput{}, 1)
			env.OnGetVersion(replaySourceChangeIDForTest, sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).Return(version).Once()
			env.SetOnActivityStartedListener(func(info *activity.Info, _ context.Context, args converter.EncodedValues) {
				if info.ActivityType.Name == "LoadEventRecoveryState" {
					var in discoveryactivity.LoadEventRecoveryStateInput
					require.NoError(t, args.Get(&in))
					require.Equal(t, version != sdkworkflow.DefaultVersion, in.LoadReplaySearchSource)
				}
			})
			env.OnActivity("SearchTweets", mock.Anything, mock.Anything).
				Return(discoveryactivity.SearchTweetsOutput{ResultState: twittercontract.ResultRendered, StopReason: "age"}, nil).Once()
			env.ExecuteWorkflow(ffworkflow.EventWorkflow, stdDiscoveryInput())
			requireDone(t, env)
			env.AssertNumberOfCalls(t, "StartTwitterAPISearch", 0)
			env.AssertNumberOfCalls(t, "FetchTwitterAPIPage", 0)
			env.AssertExpectations(t)
		})
	}
}
