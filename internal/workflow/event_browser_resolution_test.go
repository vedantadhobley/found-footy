// Temporal regression coverage for first sightings, late files and recovery.
package workflow_test

import (
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	sdkworkflow "go.temporal.io/sdk/workflow"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	ddiscovery "github.com/vedantadhobley/found-footy/internal/domain/discovery"
	ffworkflow "github.com/vedantadhobley/found-footy/internal/workflow"
)

const (
	waitingTweet = "https://x.com/example/status/1790000000000000001"
	waitingPage  = "https://x.com/i/status/1790000000000000001"
	waitingFile  = "https://video.twimg.com/amplify_video/123/vid/avc1/1280x720/clip.mp4"
)

// TestBrowserLateFile exercises both uninterrupted discovery and failed-run
// recovery. A repeat cannot change identity, earn two credits or launch twice.
func TestBrowserLateFile(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		recovered, failWrite bool
	}{
		{"fresh", false, false}, {"recovered", true, false}, {"failed write", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			in := stdDiscoveryInput()
			cfg := twitterAPIWorkflowConfig()
			cfg.MaxAttempts = 3
			cfg.TwitterRoute = twitterRouteForTest(discovery.TwitterFirefox)
			first := discovery.CandidateEvidence{EventID: in.EventID, FixtureID: in.FixtureID, SearchAttempt: 1,
				Query: "(salah OR Liverpool) filter:videos", TweetURL: waitingTweet, TweetText: "original", VideoPageURL: waitingPage}
			state := discoveryactivity.LoadEventRecoveryStateOutput{TwitterRoute: cfg.TwitterRoute, BrowserSearchEnded: new(bool)}
			if tc.recovered {
				state.AttemptsCompleted = 1
				state.Candidates = []discoveryactivity.RecoveryCandidate{{State: ddiscovery.CandidateObserved, Pending: true, Evidence: first, BrowserWorkflowID: testBrowserWorkflow}}
			}
			env := twitterRouteEnv(&suite, cfg, state)
			mockBrowserAcquisition(env, in)
			first.BrowserWorkflowID = testBrowserWorkflow
			if !tc.recovered {
				env.OnActivity("SearchTweets", mock.Anything, mock.MatchedBy(func(i discoveryactivity.SearchTweetsInput) bool {
					return len(i.ExcludeURLs) == 0 && len(i.RecheckURLs) == 0
				})).Return(discoveryactivity.SearchTweetsOutput{ResultState: twittersearch.ResultRendered, Videos: []twittersearch.VideoRef{
					{TweetURL: waitingTweet, VideoPageURL: "blob:local", TweetText: "original"},
					{TweetURL: waitingTweet, VideoPageURL: waitingFile},
				}}, nil).Once()
				env.OnActivity("StoreCandidate", mock.Anything, first).Return(discoveryactivity.StoreCandidateOutput{Inserted: true}, nil).Once()
			}
			resolved := first
			resolved.VideoPageURL, resolved.DurationSeconds = waitingFile, 12.5
			repeat := twittersearch.VideoRef{TweetURL: waitingTweet, VideoPageURL: waitingFile, DurationSeconds: 12.5, TweetText: "later"}
			env.OnActivity("SearchTweets", mock.Anything, mock.MatchedBy(func(i discoveryactivity.SearchTweetsInput) bool {
				return len(i.ExcludeURLs) == 1 && i.ExcludeURLs[0] == waitingTweet && len(i.RecheckURLs) == 1 && i.RecheckURLs[0] == waitingTweet
			})).Return(discoveryactivity.SearchTweetsOutput{ResultState: twittersearch.ResultRendered, Videos: []twittersearch.VideoRef{repeat, repeat}}, nil).Once()
			if tc.failWrite {
				env.OnActivity("StoreCandidate", mock.Anything, resolved).Return(discoveryactivity.StoreCandidateOutput{}, temporal.NewNonRetryableApplicationError("write failed", "test", nil)).Once()
				env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
				require.ErrorContains(t, env.GetWorkflowError(), "persist observed candidate")
				for _, name := range []string{"DownloadAndStage", "RecordDiscoveryProgress", "EndBrowserSearch", "MarkDownstreamComplete"} {
					env.AssertNumberOfCalls(t, name, 0)
				}
				return
			}
			env.OnActivity("StoreCandidate", mock.Anything, resolved).Return(discoveryactivity.StoreCandidateOutput{}, nil).Once()
			env.OnActivity("SearchTweets", mock.Anything, mock.MatchedBy(func(i discoveryactivity.SearchTweetsInput) bool {
				return len(i.ExcludeURLs) == 1 && len(i.RecheckURLs) == 0
			})).Return(discoveryactivity.SearchTweetsOutput{ResultState: twittersearch.ResultRendered, Videos: []twittersearch.VideoRef{repeat}}, nil).Once()
			env.OnActivity("DownloadAndStage", mock.Anything, mock.MatchedBy(func(i videoactivity.DownloadAndStageInput) bool {
				return i.TwitterMP4 != nil && i.TwitterMP4.URL == waitingFile && i.TwitterMP4.DurationSeconds == 12.5
			})).Return(videoactivity.DownloadAndStageOutput{Outcome: videoactivity.OutcomeRejected, RejectReason: "test"}, nil).Once()
			resolved.BrowserWorkflowID = ""
			env.OnActivity("UpsertCandidateOutcome", mock.Anything, mock.MatchedBy(func(i discoveryactivity.UpsertCandidateOutcomeInput) bool {
				return i.Evidence == resolved
			})).Return(nil).Once()
			env.OnActivity("EndBrowserSearch", mock.Anything, mock.Anything).Return(nil).Once()
			env.OnActivity("ReleaseFirefox", mock.Anything, ownedRelease(in)).Return(nil).Once()
			env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
			requireDone(t, env)
			var out ffworkflow.EventWorkflowOutput
			require.NoError(t, env.GetWorkflowResult(&out))
			require.Equal(t, 1, out.CandidatesFound)
			require.Equal(t, 3, out.AttemptsRun)
			env.AssertExpectations(t)
		})
	}
}

// TestBrowserClosedSighting keeps the result classification after a crash
// between closing the browser and marking the operation complete.
func TestBrowserClosedSighting(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	ended := true
	env := browserEnv(&suite, discoveryactivity.LoadEventRecoveryStateOutput{
		BrowserSearchEnded: &ended, AttemptsCompleted: 1,
		Candidates: []discoveryactivity.RecoveryCandidate{{
			State:    ddiscovery.CandidateTerminal,
			Evidence: discovery.CandidateEvidence{TweetURL: waitingTweet, VideoPageURL: waitingPage},
		}},
	})
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, stdDiscoveryInput())
	requireDone(t, env)
	var out ffworkflow.EventWorkflowOutput
	require.NoError(t, env.GetWorkflowResult(&out))
	require.Equal(t, "candidates_no_assets", out.OutcomeClass)
	env.AssertNumberOfCalls(t, "SearchTweets", 0)
	env.AssertNumberOfCalls(t, "DownloadAndStage", 0)
}

// TestBrowserUnresolvedHistory keeps old commands on replay. New histories
// finish missing files in EndBrowserSearch without contacting metadata.
func TestBrowserUnresolvedHistory(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		var suite testsuite.WorkflowTestSuite
		in := stdDiscoveryInput()
		env := browserEnv(&suite, discoveryactivity.LoadEventRecoveryStateOutput{})
		mockBrowserAcquisition(env, in)
		owner := testBrowserWorkflow
		if legacy {
			owner = ""
			env.OnGetVersion("ff-089-browser-public-files-v1", sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).Return(sdkworkflow.DefaultVersion).Once()
			env.OnActivity("DownloadAndStage", mock.Anything, mock.Anything).Return(videoactivity.DownloadAndStageOutput{Outcome: videoactivity.OutcomeRejected, RejectReason: "metadata_forbidden"}, nil).Once()
			env.OnActivity("UpsertCandidateOutcome", mock.Anything, mock.Anything).Return(nil).Once()
		}
		env.OnActivity("SearchTweets", mock.Anything, mock.Anything).Return(discoveryactivity.SearchTweetsOutput{ResultState: twittersearch.ResultRendered, Videos: []twittersearch.VideoRef{{TweetURL: waitingTweet, VideoPageURL: waitingPage}}}, nil).Once()
		env.OnActivity("StoreCandidate", mock.Anything, mock.MatchedBy(func(e discovery.CandidateEvidence) bool { return e.BrowserWorkflowID == owner })).Return(discoveryactivity.StoreCandidateOutput{Inserted: true}, nil).Once()
		env.OnActivity("EndBrowserSearch", mock.Anything, mock.Anything).Return(nil).Once()
		env.OnActivity("ReleaseFirefox", mock.Anything, ownedRelease(in)).Return(nil).Once()
		env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
		requireDone(t, env)
		var out ffworkflow.EventWorkflowOutput
		require.NoError(t, env.GetWorkflowResult(&out))
		require.Equal(t, "candidates_no_assets", out.OutcomeClass)
		if !legacy {
			env.AssertNumberOfCalls(t, "DownloadAndStage", 0)
		}
		env.AssertExpectations(t)
	}
}
