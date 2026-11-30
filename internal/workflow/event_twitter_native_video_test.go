// Native-video query tests protect fresh API filtering and the exact query pinned to recovered paid work.
package workflow_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"
	sdkworkflow "go.temporal.io/sdk/workflow"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	ffworkflow "github.com/vedantadhobley/found-footy/internal/workflow"
)

const nativeTwitterVideoChangeID = "ff-114-twitter-native-video-query-v1"

// TestEventTwitterNativeVideoQuerySelection changes fresh media predicates without rewriting saved v1/v2 queries.
func TestEventTwitterNativeVideoQuerySelection(t *testing.T) {
	const legacy = "(salah OR Liverpool) filter:videos"
	const native = "(salah OR Liverpool) filter:native_video"
	const savedLegacy = "(saved-scorer OR saved-team) filter:videos"
	const savedNative = "(saved-scorer OR saved-team) filter:native_video"
	for _, tc := range []struct {
		name, savedQuery, want string
		version                sdkworkflow.Version
		live                   bool
	}{
		{"fresh-v1", "", native, 1, false},
		{"old-marker-v1", "", legacy, sdkworkflow.DefaultVersion, false},
		{"fresh-v2", "", native, 1, true},
		{"old-marker-v2", "", legacy, sdkworkflow.DefaultVersion, true},
		{"saved-v1-legacy", savedLegacy, savedLegacy, 1, false},
		{"saved-v1-native", savedNative, savedNative, 1, false},
		{"saved-v2-legacy", savedLegacy, savedLegacy, 1, true},
		{"saved-v2-native", savedNative, savedNative, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			cfg := twitterAPIWorkflowConfig()
			started := time.Date(2026, 9, 9, 20, 0, 0, 0, time.UTC)
			window := twittercontract.SearchWindow{EarliestTweetAt: started.Add(-3 * time.Minute)}
			recovery := discoveryactivity.LoadEventRecoveryStateOutput{Window: &window}
			policy := discoverycontract.DefaultTwitterLivePolicy(cfg.TwitterAPIInterval, cfg.TwitterAPIRequestTimeout)
			if tc.live {
				cfg.TwitterLivePolicy, recovery.TwitterLivePolicy = &policy, &policy
			}
			if tc.savedQuery != "" {
				if tc.live {
					saved, err := discoverycontract.NewTwitterLiveSearch(strings.Repeat("a", 64), tc.savedQuery, window.EarliestTweetAt, started, policy)
					require.NoError(t, err)
					saved.OwnerRunID, saved.Revision = "prior-run", 7
					_, err = saved.Prepare(saved.DeadlineAt)
					require.NoError(t, err)
					require.NoError(t, saved.Validate())
					recovery.TwitterLive = &saved
				} else {
					saved := twitterAPIWorkflowState(t, discoveryactivity.TwitterAPISearchInput{
						RunID: "prior-run", WorkflowID: "prior-workflow", Query: tc.savedQuery, Window: window,
						Policy: discoverycontract.TwitterAPISearchPolicy{MaxAttempts: 1, MaxUnavailableAttempts: 3, AttemptSpacing: time.Minute,
							MaxPages: 3, MaxPageAttempts: 2, RequestTimeout: 35 * time.Second, RequestInterval: 6 * time.Second, MaxDuration: 12 * time.Minute},
					}, tc.savedQuery)
					saved.Revision, saved.CompletedAttempts, saved.Stopped = 7, 1, true
					require.NoError(t, saved.Validate())
					recovery.TwitterAPI = &saved
				}
				cfg.TwitterAPIEnabled = false // Recovery, not the current source flag, owns this paid operation.
			}
			env := twitterAPIWorkflowEnv(&suite, cfg, recovery, sdkworkflow.Version(1))
			env.SetStartTime(started.Add(time.Minute))
			env.OnGetVersion(nativeTwitterVideoChangeID, sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).Return(tc.version).Once()
			env.OnGetVersion(liveTwitterChangeID, sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).Return(sdkworkflow.Version(1)).Once()
			if tc.live {
				env.OnActivity("StartTwitterLiveSearch", mock.Anything, mock.Anything).Return(func(_ context.Context, in discoveryactivity.TwitterLiveSearchInput) (discoveryactivity.TwitterLiveSearchOutput, error) {
					require.Equal(t, tc.want, in.Query)
					var state discoverycontract.TwitterLiveSearchState
					if recovery.TwitterLive != nil {
						require.Equal(t, recovery.TwitterLive.OwnerRunID, in.ExpectedOwnerRunID)
						require.Equal(t, recovery.TwitterLive.Revision, in.ExpectedRevision)
						state = recovery.TwitterLive.Clone()
					} else {
						var err error
						state, err = discoverycontract.NewTwitterLiveSearch(strings.Repeat("a", 64), in.Query, in.Window.EarliestTweetAt, started, in.Policy)
						require.NoError(t, err)
						_, err = state.Prepare(state.DeadlineAt)
						require.NoError(t, err)
					}
					state.OwnerRunID, state.Revision = in.RunID, state.Revision+1
					return discoveryactivity.TwitterLiveSearchOutput{State: state}, nil
				}).Once()
			} else {
				env.OnActivity("StartTwitterAPISearch", mock.Anything, mock.Anything).Return(func(_ context.Context, in discoveryactivity.TwitterAPISearchInput) (discoveryactivity.TwitterAPISearchOutput, error) {
					require.Equal(t, tc.want, in.Query)
					var state discoverycontract.TwitterAPISearchState
					if recovery.TwitterAPI != nil {
						require.Equal(t, recovery.TwitterAPI.OwnerRunID, in.ExpectedOwnerRunID)
						require.Equal(t, recovery.TwitterAPI.Revision, in.ExpectedRevision)
						state = *recovery.TwitterAPI
					} else {
						state = twitterAPIWorkflowState(t, in, tc.want)
						state.Stopped, state.CompletedAttempts = true, state.Policy.MaxAttempts
					}
					state.OwnerRunID, state.Revision = in.RunID, state.Revision+1
					return discoveryactivity.TwitterAPISearchOutput{State: state}, nil
				}).Once()
			}
			env.ExecuteWorkflow(ffworkflow.EventWorkflow, stdDiscoveryInput())
			requireDone(t, env)
			env.AssertNotCalled(t, "SearchTweets", mock.Anything, mock.Anything)
			env.AssertNotCalled(t, "FetchTwitterAPIPage", mock.Anything, mock.Anything)
			env.AssertNotCalled(t, "FetchTwitterLivePage", mock.Anything, mock.Anything)
			env.AssertExpectations(t)
		})
	}
}

// TestEventTwitterNativeVideoLeavesBrowserQueryUnchanged keeps retained browser source commands independent of the API filter.
func TestEventTwitterNativeVideoLeavesBrowserQueryUnchanged(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	cfg := twitterAPIWorkflowConfig()
	cfg.FleetEnabled = false
	env := twitterAPIWorkflowEnv(&suite, cfg, discoveryactivity.LoadEventRecoveryStateOutput{}, sdkworkflow.DefaultVersion)
	env.OnActivity("SearchTweets", mock.Anything, mock.Anything).Return(func(_ context.Context, in discoveryactivity.SearchTweetsInput) (discoveryactivity.SearchTweetsOutput, error) {
		require.Equal(t, "(salah OR Liverpool) filter:videos", in.Query)
		return discoveryactivity.SearchTweetsOutput{ResultState: twittercontract.ResultRendered, StopReason: "age"}, nil
	}).Once()
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, stdDiscoveryInput())
	requireDone(t, env)
	env.AssertNotCalled(t, "StartTwitterAPISearch", mock.Anything, mock.Anything)
	env.AssertNotCalled(t, "StartTwitterLiveSearch", mock.Anything, mock.Anything)
	env.AssertExpectations(t)
}
