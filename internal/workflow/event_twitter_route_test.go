// Explicit route tests keep X acquisition separate from recovery, ESPN and browser cleanup capability.
package workflow_test

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	sdkworkflow "go.temporal.io/sdk/workflow"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	fleetactivity "github.com/vedantadhobley/found-footy/internal/activity/fleet"
	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	ddiscovery "github.com/vedantadhobley/found-footy/internal/domain/discovery"
	ffworkflow "github.com/vedantadhobley/found-footy/internal/workflow"
)

const twitterRouteChangeIDForTest = "ff-109-twitter-route-v1"

// twitterRouteForTest supplies a complete pin without borrowing a worker's vendor default.
func twitterRouteForTest(mode discoverycontract.TwitterMode) *discoverycontract.TwitterRoute {
	route := &discoverycontract.TwitterRoute{Version: discoverycontract.TwitterRouteVersion, Mode: mode}
	if mode == discoverycontract.TwitterAPI {
		route.Provider = discoverycontract.TwitterProviderIO
	}
	return route
}

// twitterRouteEnv reuses the direct durable candidate harness and opts into route recovery.
func twitterRouteEnv(s *testsuite.WorkflowTestSuite, cfg discoveryactivity.GetDiscoveryConfigOutput,
	recovery discoveryactivity.LoadEventRecoveryStateOutput,
) *testsuite.TestWorkflowEnvironment {
	env := twitterAPIWorkflowEnv(s, cfg, recovery, sdkworkflow.Version(1))
	env.OnGetVersion(twitterRouteChangeIDForTest, sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).Return(sdkworkflow.Version(1)).Once()
	env.OnGetVersion(liveTwitterChangeID, sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).Return(sdkworkflow.Version(1)).Once()
	env.RegisterActivity(&discoveryactivity.ESPNActivities{})
	env.RegisterActivity(&fleetactivity.Activities{})
	return env
}

// assertNoTwitterRouteAcquisition guards every X entry point, including lifecycle side effects.
func assertNoTwitterRouteAcquisition(t *testing.T, env *testsuite.TestWorkflowEnvironment) {
	t.Helper()
	for _, name := range []string{
		"SearchTweets", "StartTwitterAPISearch", "FetchTwitterAPIPage", "AckTwitterAPIPage",
		"StartTwitterLiveSearch", "FetchTwitterLivePage", "AckTwitterLivePage", "ProvisionFirefox", "ReleaseFirefox",
	} {
		env.AssertNumberOfCalls(t, name, 0)
	}
}

// TestEventTwitterRouteModesKeepESPNIndependent covers complete command sequences for each explicit choice.
func TestEventTwitterRouteModesKeepESPNIndependent(t *testing.T) {
	for _, mode := range []discoverycontract.TwitterMode{discoverycontract.TwitterDisabled, discoverycontract.TwitterAPI, discoverycontract.TwitterFirefox} {
		for _, espn := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/espn_%t", mode, espn), func(t *testing.T) {
				var suite testsuite.WorkflowTestSuite
				cfg := twitterAPIWorkflowConfig()
				cfg.TwitterRoute, cfg.ESPNEnabled = twitterRouteForTest(mode), espn
				cfg.TwitterAPIEnabled = mode == discoverycontract.TwitterAPI
				recovery := discoveryactivity.LoadEventRecoveryStateOutput{TwitterRoute: twitterRouteForTest(mode)}
				if mode == discoverycontract.TwitterDisabled {
					// A disabled operation needs no valid search window at all.
					recovery.Window = &twittercontract.SearchWindow{}
				}
				env := twitterRouteEnv(&suite, cfg, recovery)
				in := stdDiscoveryInput()
				var order []string
				env.SetOnActivityStartedListener(func(info *activity.Info, _ context.Context, args converter.EncodedValues) {
					order = append(order, info.ActivityType.Name)
					if info.ActivityType.Name == "LoadEventRecoveryState" {
						var load discoveryactivity.LoadEventRecoveryStateInput
						require.NoError(t, args.Get(&load))
						require.Equal(t, cfg.TwitterRoute, load.TwitterRoute)
						require.True(t, load.LoadTwitterAPIState)
						require.True(t, load.LoadTwitterLiveState)
						require.True(t, load.LoadReplaySearchSource)
					}
				})
				if espn {
					env.OnActivity("SearchESPN", mock.Anything, mock.Anything).After(2*time.Second).
						Return(discoveryactivity.SearchESPNOutput{}, nil).Once()
					env.OnActivity("RecordESPNProgress", mock.Anything, mock.Anything).Return(nil).Once()
				}
				switch mode {
				case discoverycontract.TwitterAPI:
					var state discoverycontract.TwitterAPISearchState
					env.OnActivity("StartTwitterAPISearch", mock.Anything, mock.Anything).Return(func(_ context.Context, start discoveryactivity.TwitterAPISearchInput) (discoveryactivity.TwitterAPISearchOutput, error) {
						state = twitterAPIWorkflowState(t, start)
						return discoveryactivity.TwitterAPISearchOutput{State: state}, nil
					}).Once()
					env.OnActivity("FetchTwitterAPIPage", mock.Anything, mock.Anything).Return(func(_ context.Context, fetch discoveryactivity.FetchTwitterAPIPageInput) (discoveryactivity.FetchTwitterAPIPageOutput, error) {
						require.Equal(t, state.Revision, fetch.ExpectedRevision)
						state.Revision++
						state.CompletedAttempts, state.RequestsMade, state.Stopped = 1, 1, true
						return discoveryactivity.FetchTwitterAPIPageOutput{State: state}, nil
					}).Once()
				case discoverycontract.TwitterFirefox:
					// Preserve the pre-ownership history and its finalizer.
					env.OnGetVersion(browserOwnershipVersion, sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).Return(sdkworkflow.DefaultVersion).Once()
					env.OnActivity("SearchTweets", mock.Anything, mock.Anything).Return(func(_ context.Context, search discoveryactivity.SearchTweetsInput) (discoveryactivity.SearchTweetsOutput, error) {
						require.Equal(t, fleetactivity.InstanceAddr(in.EventID), search.InstanceAddr)
						require.True(t, search.RequireEventTarget)
						require.Equal(t, "(salah OR Liverpool) filter:videos", search.Query)
						require.NotNil(t, search.Window)
						require.False(t, search.Window.AllowSeenStop)
						require.NotContains(t, search.Query, "since:")
						require.NotContains(t, search.Query, "until:")
						return discoveryactivity.SearchTweetsOutput{ResultState: twittercontract.ResultRendered, StopReason: "age"}, nil
					}).Once()
					env.OnActivity("ReleaseFirefox", mock.Anything, fleetactivity.ReleaseFirefoxInput{EventID: in.EventID}).Return(nil).Once()
				}
				env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
				requireDone(t, env)
				var out ffworkflow.EventWorkflowOutput
				require.NoError(t, env.GetWorkflowResult(&out))
				require.True(t, out.Completed)
				require.Zero(t, out.UnavailableAttempts)
				require.False(t, out.SearchOutageExhausted)
				require.Equal(t, "no_candidates", out.OutcomeClass)
				env.AssertNumberOfCalls(t, "MarkDownstreamComplete", 1)
				env.AssertNumberOfCalls(t, "ProvisionFirefox", 0)
				env.AssertNumberOfCalls(t, "SearchESPN", map[bool]int{false: 0, true: 1}[espn])
				if mode == discoverycontract.TwitterDisabled {
					require.Zero(t, out.AttemptsRun)
					env.AssertNumberOfCalls(t, "FetchTeamAliases", 0)
					env.AssertNumberOfCalls(t, "RecordDiscoveryProgress", 0)
					assertNoTwitterRouteAcquisition(t, env)
				} else {
					require.Equal(t, 1, out.AttemptsRun)
					require.Less(t, indexOfRouteActivity(t, order, "LoadEventRecoveryState"), indexOfRouteActivity(t, order, "FetchTeamAliases"))
					if mode == discoverycontract.TwitterAPI {
						env.AssertNumberOfCalls(t, "SearchTweets", 0)
						env.AssertNumberOfCalls(t, "ReleaseFirefox", 0)
					} else {
						env.AssertNumberOfCalls(t, "StartTwitterAPISearch", 0)
						env.AssertNumberOfCalls(t, "StartTwitterLiveSearch", 0)
					}
				}
				if espn {
					require.Less(t, indexOfRouteActivity(t, order, "RecordESPNProgress"), indexOfRouteActivity(t, order, "MarkDownstreamComplete"))
				}
				env.AssertExpectations(t)
			})
		}
	}
}

// indexOfRouteActivity makes ordering assertions fail if a required command never ran.
func indexOfRouteActivity(t *testing.T, names []string, want string) int {
	t.Helper()
	for i, name := range names {
		if name == want {
			return i
		}
	}
	require.FailNow(t, "required activity did not run", "%s", want)
	return -1
}

// TestEventTwitterRouteDisabledDrainsBeforeCompletion bypasses X-only input guards without losing owned work.
func TestEventTwitterRouteDisabledDrainsBeforeCompletion(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	cfg := twitterAPIWorkflowConfig()
	cfg.TwitterRoute, cfg.TwitterAPIEnabled = twitterRouteForTest(discoverycontract.TwitterDisabled), false
	in := stdDiscoveryInput()
	in.PlayerName = "" // The legacy early return must not bypass explicit recovery.
	evidence := discoverycontract.CandidateEvidence{EventID: in.EventID, FixtureID: in.FixtureID, SearchAttempt: 1,
		Query: "previous query", TweetURL: discoverycontract.TwitterTweetURL("1111111111111111111")}
	recovery := discoveryactivity.LoadEventRecoveryStateOutput{TwitterRoute: cfg.TwitterRoute,
		Candidates: []discoveryactivity.RecoveryCandidate{{Evidence: evidence, State: ddiscovery.CandidateObserved}}}
	env := twitterRouteEnv(&suite, cfg, recovery)
	var terminal atomic.Bool
	env.OnActivity("DownloadAndStage", mock.Anything, mock.MatchedBy(func(download videoactivity.DownloadAndStageInput) bool {
		return download.TweetURL == evidence.TweetURL
	})).After(2*time.Second).Return(videoactivity.DownloadAndStageOutput{Outcome: videoactivity.OutcomeRejected, RejectReason: "test"}, nil).Once()
	env.OnActivity("UpsertCandidateOutcome", mock.Anything, mock.Anything).Return(func(_ context.Context, outcome discoveryactivity.UpsertCandidateOutcomeInput) error {
		require.Equal(t, evidence, outcome.Evidence)
		terminal.Store(true)
		return nil
	}).Once()
	env.SetOnActivityStartedListener(func(info *activity.Info, _ context.Context, _ converter.EncodedValues) {
		if info.ActivityType.Name == "MarkDownstreamComplete" {
			require.True(t, terminal.Load(), "intake closed before the recovered candidate reached a durable outcome")
		}
	})
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
	requireDone(t, env)
	var out ffworkflow.EventWorkflowOutput
	require.NoError(t, env.GetWorkflowResult(&out))
	require.Equal(t, 1, out.CandidatesFound)
	require.Equal(t, "candidates_no_assets", out.OutcomeClass)
	assertNoTwitterRouteAcquisition(t, env)
	env.AssertNumberOfCalls(t, "FetchTeamAliases", 0)
	env.AssertNumberOfCalls(t, "StoreCandidate", 0)
	env.AssertNumberOfCalls(t, "MarkDownstreamComplete", 1)
	env.AssertExpectations(t)
}

// TestEventTwitterRouteRecoveryWinsBeforeFirstRequest never substitutes the current source for a pinned API operation.
func TestEventTwitterRouteRecoveryWinsBeforeFirstRequest(t *testing.T) {
	for _, mode := range []discoverycontract.TwitterMode{discoverycontract.TwitterDisabled, discoverycontract.TwitterFirefox} {
		t.Run(string(mode), func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			cfg := twitterAPIWorkflowConfig()
			cfg.TwitterRoute, cfg.TwitterAPIEnabled = twitterRouteForTest(mode), false
			env := twitterRouteEnv(&suite, cfg, discoveryactivity.LoadEventRecoveryStateOutput{TwitterRoute: twitterRouteForTest(discoverycontract.TwitterAPI)})
			env.OnActivity("StartTwitterAPISearch", mock.Anything, mock.Anything).Return(func(_ context.Context, start discoveryactivity.TwitterAPISearchInput) (discoveryactivity.TwitterAPISearchOutput, error) {
				require.Empty(t, start.ExpectedOwnerRunID, "a route is pinned even before the first API state exists")
				return discoveryactivity.TwitterAPISearchOutput{}, temporal.NewNonRetryableApplicationError("pinned provider unavailable", "test", nil)
			}).Once()
			env.ExecuteWorkflow(ffworkflow.EventWorkflow, stdDiscoveryInput())
			require.True(t, env.IsWorkflowCompleted())
			require.ErrorContains(t, env.GetWorkflowError(), "pinned provider unavailable")
			env.AssertNumberOfCalls(t, "SearchTweets", 0)
			env.AssertNumberOfCalls(t, "StartTwitterLiveSearch", 0)
			env.AssertNumberOfCalls(t, "ProvisionFirefox", 0)
			env.AssertNumberOfCalls(t, "ReleaseFirefox", 0)
			env.AssertNumberOfCalls(t, "MarkDownstreamComplete", 0)
			env.AssertExpectations(t)
		})
	}
}

// TestEventTwitterRouteRecoveredBrowserNeverBecomesAPI keeps a prior browser binding despite a paid default.
func TestEventTwitterRouteRecoveredBrowserNeverBecomesAPI(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	cfg := twitterAPIWorkflowConfig()
	cfg.TwitterRoute = twitterRouteForTest(discoverycontract.TwitterAPI)
	cfg.FleetEnabled = false // Current cleanup capability cannot change the recorded owner.
	env := twitterRouteEnv(&suite, cfg, discoveryactivity.LoadEventRecoveryStateOutput{TwitterRoute: twitterRouteForTest(discoverycontract.TwitterFirefox), BrowserSearchEnded: new(bool)})
	in := stdDiscoveryInput()
	mockBrowserAcquisition(env, in)
	env.OnActivity("EndBrowserSearch", mock.Anything, mock.Anything).Return(nil).Once()
	env.OnActivity("SearchTweets", mock.Anything, mock.Anything).Return(func(_ context.Context, search discoveryactivity.SearchTweetsInput) (discoveryactivity.SearchTweetsOutput, error) {
		require.Equal(t, fleetactivity.InstanceAddr(in.EventID), search.InstanceAddr)
		require.True(t, search.RequireEventTarget)
		require.Equal(t, "(salah OR Liverpool) filter:videos", search.Query)
		return discoveryactivity.SearchTweetsOutput{ResultState: twittercontract.ResultRendered, StopReason: "age"}, nil
	}).Once()
	env.OnActivity("ReleaseFirefox", mock.Anything, ownedRelease(in)).Return(nil).Once()
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
	requireDone(t, env)
	env.AssertNumberOfCalls(t, "StartTwitterAPISearch", 0)
	env.AssertNumberOfCalls(t, "StartTwitterLiveSearch", 0)
	env.AssertNumberOfCalls(t, "ProvisionFirefox", 1)
	env.AssertExpectations(t)
}

// TestEventTwitterRouteRecoveredVendorWinsBeforeFirstRequest keeps a vendor and live policy pinned without a prior cursor.
func TestEventTwitterRouteRecoveredVendorWinsBeforeFirstRequest(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	pinned := discoverycontract.DefaultTwitterLivePolicy(100*time.Millisecond, 35*time.Second)
	pinned.Provider = discoverycontract.TwitterProviderIO
	replacement := pinned
	replacement.Provider = discoverycontract.TwitterProviderSocialData
	cfg := twitterAPIWorkflowConfig()
	cfg.TwitterRoute = &discoverycontract.TwitterRoute{Version: 1, Mode: discoverycontract.TwitterAPI, Provider: replacement.Provider}
	cfg.TwitterLivePolicy = &replacement
	env := twitterRouteEnv(&suite, cfg, discoveryactivity.LoadEventRecoveryStateOutput{
		TwitterRoute: twitterRouteForTest(discoverycontract.TwitterAPI), TwitterLivePolicy: &pinned,
	})
	env.OnActivity("StartTwitterLiveSearch", mock.Anything, mock.Anything).Return(func(_ context.Context, start discoveryactivity.TwitterLiveSearchInput) (discoveryactivity.TwitterLiveSearchOutput, error) {
		require.Equal(t, pinned, start.Policy)
		require.Empty(t, start.ExpectedOwnerRunID)
		state, err := discoverycontract.NewTwitterLiveSearch(strings.Repeat("a", 64), start.Query, start.Window.EarliestTweetAt,
			time.Date(2026, 9, 9, 20, 0, 0, 0, time.UTC), start.Policy)
		require.NoError(t, err)
		state.OwnerRunID = start.RunID
		_, err = state.Prepare(state.DeadlineAt)
		require.NoError(t, err)
		return discoveryactivity.TwitterLiveSearchOutput{State: state}, nil
	}).Once()
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, stdDiscoveryInput())
	requireDone(t, env)
	env.AssertNumberOfCalls(t, "StartTwitterAPISearch", 0)
	env.AssertNumberOfCalls(t, "SearchTweets", 0)
	env.AssertNumberOfCalls(t, "ReleaseFirefox", 0)
	env.AssertExpectations(t)
}

// TestEventTwitterRouteCandidateOnlySuppressesEveryDefault ignores remaining search counters and Docker capability.
func TestEventTwitterRouteCandidateOnlySuppressesEveryDefault(t *testing.T) {
	for _, mode := range []discoverycontract.TwitterMode{discoverycontract.TwitterDisabled, discoverycontract.TwitterAPI, discoverycontract.TwitterFirefox} {
		t.Run(string(mode), func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			cfg := twitterAPIWorkflowConfig()
			cfg.TwitterRoute, cfg.ESPNEnabled = twitterRouteForTest(mode), true
			env := twitterRouteEnv(&suite, cfg, discoveryactivity.LoadEventRecoveryStateOutput{
				TwitterRoute: twitterRouteForTest(discoverycontract.TwitterDisabled), SuppressDiscovery: true,
			})
			env.ExecuteWorkflow(ffworkflow.EventWorkflow, stdDiscoveryInput())
			requireDone(t, env)
			assertNoTwitterRouteAcquisition(t, env)
			env.AssertNumberOfCalls(t, "SearchESPN", 0)
			env.AssertNumberOfCalls(t, "FetchTeamAliases", 0)
			env.AssertNumberOfCalls(t, "RecordDiscoveryProgress", 0)
			env.AssertNumberOfCalls(t, "RecordESPNProgress", 0)
			env.AssertNumberOfCalls(t, "MarkDownstreamComplete", 1)
			env.AssertExpectations(t)
		})
	}
}

// TestEventTwitterRouteRejectsMissingOrConflictingPins fails before alias lookup or restoring candidates.
func TestEventTwitterRouteRejectsMissingOrConflictingPins(t *testing.T) {
	policy := discoverycontract.DefaultTwitterLivePolicy(100*time.Millisecond, 35*time.Second)
	for _, tc := range []struct {
		name     string
		recovery discoveryactivity.LoadEventRecoveryStateOutput
	}{
		{"missing", discoveryactivity.LoadEventRecoveryStateOutput{}},
		{"unbound", discoveryactivity.LoadEventRecoveryStateOutput{TwitterRoute: &discoverycontract.TwitterRoute{Version: 1}}},
		{"disabled-api-state", discoveryactivity.LoadEventRecoveryStateOutput{TwitterRoute: twitterRouteForTest(discoverycontract.TwitterDisabled), TwitterAPI: &discoverycontract.TwitterAPISearchState{}}},
		{"firefox-live-policy", discoveryactivity.LoadEventRecoveryStateOutput{TwitterRoute: twitterRouteForTest(discoverycontract.TwitterFirefox), TwitterLivePolicy: &policy}},
		{"changed-vendor", discoveryactivity.LoadEventRecoveryStateOutput{TwitterRoute: &discoverycontract.TwitterRoute{Version: 1, Mode: discoverycontract.TwitterAPI, Provider: discoverycontract.TwitterProviderSocialData}}},
		{"mixed-api-generations", discoveryactivity.LoadEventRecoveryStateOutput{TwitterRoute: twitterRouteForTest(discoverycontract.TwitterAPI), TwitterLivePolicy: &policy, TwitterAPI: &discoverycontract.TwitterAPISearchState{}}},
		{"suppressed-api", discoveryactivity.LoadEventRecoveryStateOutput{TwitterRoute: twitterRouteForTest(discoverycontract.TwitterAPI), SuppressDiscovery: true}},
		{"suppressed-firefox", discoveryactivity.LoadEventRecoveryStateOutput{TwitterRoute: twitterRouteForTest(discoverycontract.TwitterFirefox), SuppressDiscovery: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			cfg := twitterAPIWorkflowConfig()
			cfg.TwitterRoute, cfg.ESPNEnabled = twitterRouteForTest(discoverycontract.TwitterDisabled), true
			in := stdDiscoveryInput()
			tc.recovery.Candidates = []discoveryactivity.RecoveryCandidate{{State: ddiscovery.CandidateObserved,
				Evidence: discoverycontract.CandidateEvidence{EventID: in.EventID, FixtureID: in.FixtureID, SearchAttempt: 1,
					Query: "stored", TweetURL: discoverycontract.TwitterTweetURL("1111111111111111111")}}}
			env := twitterRouteEnv(&suite, cfg, tc.recovery)
			env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
			require.True(t, env.IsWorkflowCompleted())
			require.Error(t, env.GetWorkflowError())
			assertNoTwitterRouteAcquisition(t, env)
			for _, name := range []string{"FetchTeamAliases", "SearchESPN", "DownloadAndStage", "UpsertCandidateOutcome", "MarkDownstreamComplete"} {
				env.AssertNumberOfCalls(t, name, 0)
			}
			env.AssertExpectations(t)
		})
	}
}

// TestEventTwitterRouteLegacyNilConfigPreservesCompleteCommandOrder keeps absence distinct from disabled.
func TestEventTwitterRouteLegacyNilConfigPreservesCompleteCommandOrder(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	cfg := twitterAPIWorkflowConfig()
	cfg.TwitterAPIEnabled, cfg.FleetEnabled = false, false
	env := twitterAPIWorkflowEnv(&suite, cfg, discoveryactivity.LoadEventRecoveryStateOutput{}, sdkworkflow.Version(1))
	var order []string
	env.SetOnActivityStartedListener(func(info *activity.Info, _ context.Context, args converter.EncodedValues) {
		order = append(order, info.ActivityType.Name)
		if info.ActivityType.Name == "LoadEventRecoveryState" {
			var load discoveryactivity.LoadEventRecoveryStateInput
			require.NoError(t, args.Get(&load))
			require.Nil(t, load.TwitterRoute)
			require.Empty(t, load.ExpectedReplaySearchSource)
		}
	})
	env.OnActivity("SearchTweets", mock.Anything, mock.Anything).Return(func(_ context.Context, search discoveryactivity.SearchTweetsInput) (discoveryactivity.SearchTweetsOutput, error) {
		require.Empty(t, search.InstanceAddr)
		require.False(t, search.RequireEventTarget)
		return discoveryactivity.SearchTweetsOutput{ResultState: twittercontract.ResultRendered, StopReason: "age"}, nil
	}).Once()
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, stdDiscoveryInput())
	requireDone(t, env)
	require.Equal(t, []string{"GetDiscoveryConfig", "FetchTeamAliases", "LoadEventAssets", "LoadEventRecoveryState", "SearchTweets", "RecordDiscoveryProgress", "MarkDownstreamComplete"}, order)
	env.AssertNumberOfCalls(t, "ReleaseFirefox", 0)
	env.AssertExpectations(t)
}

// TestEventTwitterRouteRequiresVersionedRecovery refuses to dispatch explicit config through old history commands.
func TestEventTwitterRouteRequiresVersionedRecovery(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	cfg := twitterAPIWorkflowConfig()
	cfg.TwitterRoute = twitterRouteForTest(discoverycontract.TwitterDisabled)
	env := twitterAPIWorkflowEnv(&suite, cfg, discoveryactivity.LoadEventRecoveryStateOutput{}, sdkworkflow.Version(1))
	env.OnGetVersion(twitterRouteChangeIDForTest, sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).Return(sdkworkflow.DefaultVersion).Once()
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, stdDiscoveryInput())
	require.True(t, env.IsWorkflowCompleted())
	require.ErrorContains(t, env.GetWorkflowError(), "requires versioned recovery")
	assertNoTwitterRouteAcquisition(t, env)
	env.AssertNumberOfCalls(t, "LoadEventRecoveryState", 0)
	env.AssertNumberOfCalls(t, "FetchTeamAliases", 0)
	env.AssertNumberOfCalls(t, "MarkDownstreamComplete", 0)
	env.AssertExpectations(t)
}
