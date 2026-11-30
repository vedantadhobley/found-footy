// API-produced candidates retain the existing hashing, vision, atomic placement and publication gates.
package workflow_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/testsuite"
	sdkworkflow "go.temporal.io/sdk/workflow"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	livefeedactivity "github.com/vedantadhobley/found-footy/internal/activity/livefeed"
	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	visionactivity "github.com/vedantadhobley/found-footy/internal/activity/vision"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	dvideo "github.com/vedantadhobley/found-footy/internal/domain/video"
	ffworkflow "github.com/vedantadhobley/found-footy/internal/workflow"
)

// TestEventTwitterAPIRetainsNormalPipeline requires API evidence to survive the
// same hash/vision gates as browser or ESPN evidence before public placement.
func TestEventTwitterAPIRetainsNormalPipeline(t *testing.T) {
	for _, tc := range []struct {
		name, verdict string
		replay        bool
		live          bool
	}{
		{"global-verified", "verified", false, false},
		{"global-rejected", "rejected", false, false},
		{"scoped-replay-verified", "verified", true, false},
		{"scoped-replay-rejected", "rejected", true, false},
		{"live-window-verified", "verified", false, true},
		{"live-window-rejected", "rejected", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			verdict := tc.verdict
			var suite testsuite.WorkflowTestSuite
			cfg := twitterAPIWorkflowConfig()
			recovery := discoveryactivity.LoadEventRecoveryStateOutput{}
			if tc.live {
				policy := discoverycontract.DefaultTwitterLivePolicy(cfg.TwitterAPIInterval, cfg.TwitterAPIRequestTimeout)
				cfg.TwitterLivePolicy, recovery.TwitterLivePolicy = &policy, &policy
			}
			if tc.replay {
				cfg.TwitterAPIEnabled = false
				recovery.ReplaySearchSource = discoverycontract.ReplaySearchSourceTwitterAPI
			}
			env := baseEventEnvWithOptions(&suite, recovery, videoactivity.LoadEventAssetsOutput{},
				true, true, true, true, true, true, cfg)
			env.OnGetVersion(twitterAPIPageChangeIDForTest, sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).Return(sdkworkflow.Version(1)).Once()
			in := stdDiscoveryInput()
			if tc.replay {
				in.ReplaySearchSource = discoverycontract.ReplaySearchSourceTwitterAPI
			}
			const tweetID = "7777777777777777777"
			tweetURL := discoverycontract.TwitterTweetURL(tweetID)
			evidence := discoverycontract.CandidateEvidence{
				EventID: in.EventID, FixtureID: in.FixtureID, SearchAttempt: 1,
				Query: "(salah OR Liverpool) filter:native_video", TweetURL: tweetURL, VideoPageURL: tweetURL,
				TweetText: "goal clip", DurationSeconds: 9,
			}
			var state discoverycontract.TwitterAPISearchState
			if tc.live {
				env.SetStartTime(time.Date(2026, 9, 9, 20, 0, 0, 0, time.UTC))
				env.OnGetVersion(liveTwitterChangeID, sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).Return(sdkworkflow.Version(1)).Once()
				mockTwitterLivePipelineCandidate(t, env, in, *cfg.TwitterLivePolicy, &evidence)
			} else {
				env.OnActivity("StartTwitterAPISearch", mock.Anything, mock.Anything).Return(
					func(_ context.Context, start discoveryactivity.TwitterAPISearchInput) (discoveryactivity.TwitterAPISearchOutput, error) {
						state = twitterAPIWorkflowState(t, start)
						return discoveryactivity.TwitterAPISearchOutput{State: state}, nil
					}).Once()
				env.OnActivity("FetchTwitterAPIPage", mock.Anything, mock.Anything).Return(
					func(_ context.Context, fetch discoveryactivity.FetchTwitterAPIPageInput) (discoveryactivity.FetchTwitterAPIPageOutput, error) {
						require.Equal(t, state.Revision, fetch.ExpectedRevision)
						state = twitterAPIWorkflowPage(state, in, "", tweetID)
						require.Equal(t, evidence, state.Receipt.Candidates[0])
						return discoveryactivity.FetchTwitterAPIPageOutput{State: state}, nil
					}).Once()
				env.OnActivity("AckTwitterAPIPage", mock.Anything, mock.Anything).Return(
					func(_ context.Context, ack discoveryactivity.AckTwitterAPIPageInput) (discoveryactivity.TwitterAPISearchOutput, error) {
						require.Equal(t, state.Revision, ack.ExpectedRevision)
						state = twitterAPIWorkflowAck(state)
						return discoveryactivity.TwitterAPISearchOutput{State: state}, nil
					}).Once()
			}
			env.OnActivity("StoreCandidate", mock.Anything, evidence).Return(discoveryactivity.StoreCandidateOutput{Inserted: true}, nil).Once()
			var stageMu sync.Mutex
			var stages []string
			recordStage := func(stage string) {
				stageMu.Lock()
				defer stageMu.Unlock()
				stages = append(stages, stage)
			}
			env.SetOnActivityStartedListener(func(info *activity.Info, _ context.Context, args converter.EncodedValues) {
				if info.ActivityType.Name == "PublishEventUpdate" {
					var update livefeedactivity.EventUpdateInput
					require.NoError(t, args.Get(&update))
					require.Equal(t, in.EventID, update.EventID)
					require.Equal(t, in.FixtureID, update.FixtureID)
					recordStage("publication")
				}
			})
			const staging = "staging/fixture/event/twitterapi-7777777777777777777.mp4"
			const rawMD5 = "0123456789abcdef0123456789abcdef"
			frames := []uint64{1, 2, 4, 8, 16, 32}
			env.OnActivity("DownloadAndStage", mock.Anything, mock.Anything).Return(
				func(_ context.Context, download videoactivity.DownloadAndStageInput) (videoactivity.DownloadAndStageOutput, error) {
					require.Nil(t, download.Reference, "API search must use the retained X media-resolution boundary")
					require.Equal(t, in.EventID, download.EventID)
					require.Equal(t, in.FixtureID, download.FixtureID)
					require.Equal(t, tweetURL, download.TweetURL)
					recordStage("download")
					return videoactivity.DownloadAndStageOutput{Outcome: videoactivity.OutcomePassed, MD5: rawMD5, StagingKey: staging,
						Width: 1920, Height: 1080, DurationMS: 9000, SizeBytes: 2_000_000}, nil
				}).Once()
			env.OnActivity("HashVideo", mock.Anything, videoactivity.HashVideoInput{StagingKey: staging}).Return(
				func(context.Context, videoactivity.HashVideoInput) (videoactivity.HashVideoOutput, error) {
					recordStage("hash")
					return videoactivity.HashVideoOutput{HashVersion: dvideo.CurrentFrameHashVersion(0.1), FrameHashes: frames}, nil
				}).Once()
			env.OnActivity("ValidateClip", mock.Anything, mock.Anything).Return(
				func(_ context.Context, validate visionactivity.ValidateClipInput) (visionactivity.ValidateClipOutput, error) {
					require.Equal(t, staging, validate.StagingKey)
					require.Equal(t, in.EventID, validate.EventID)
					require.Equal(t, in.Minute, validate.APIElapsed)
					recordStage("vision")
					return visionactivity.ValidateClipOutput{Outcome: verdict, MatchedMinute: pInt(in.Minute - 1), Reason: "synthetic verdict"}, nil
				}).Once()
			if verdict == "verified" {
				env.OnActivity("CommitClipPlacement", mock.Anything, mock.Anything).Return(
					func(_ context.Context, placement videoactivity.CommitClipPlacementInput) (videoactivity.CommitClipPlacementOutput, error) {
						require.True(t, placement.NewWinner)
						require.True(t, placement.CaptureVariant)
						require.True(t, placement.Verified)
						require.Equal(t, rawMD5, placement.MD5)
						require.Equal(t, staging, placement.StagingKey)
						require.Equal(t, frames, placement.FrameHashes)
						require.Equal(t, dvideo.CurrentFrameHashVersion(0.1), placement.HashVersion)
						require.Len(t, placement.Candidates, 1)
						require.Equal(t, evidence, placement.Candidates[0].Evidence)
						recordStage("placement")
						return videoactivity.CommitClipPlacementOutput{WinnerAssetID: uuid.New(), ShareID: "s_twitterapi", WinnerCreated: true, Announce: true}, nil
					}).Once()
			} else {
				env.OnActivity("DeleteStaging", mock.Anything, videoactivity.DeleteStagingInput{StagingKey: staging}).Return(nil).Once()
				env.OnActivity("UpsertCandidateOutcome", mock.Anything, mock.MatchedBy(func(outcome discoveryactivity.UpsertCandidateOutcomeInput) bool {
					return outcome.Evidence == evidence && outcome.Outcome == discoveryactivity.OutcomeRejected
				})).Return(nil).Once()
			}
			env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
			requireDone(t, env)
			var out ffworkflow.EventWorkflowOutput
			require.NoError(t, env.GetWorkflowResult(&out))
			require.True(t, out.Completed)
			require.Equal(t, 1, out.CandidatesFound)
			require.Equal(t, 1, out.AttemptsRun)
			stageMu.Lock()
			gotStages := append([]string(nil), stages...)
			stageMu.Unlock()
			if verdict == "verified" {
				require.Equal(t, []string{"download", "hash", "vision", "placement", "publication", "publication"}, gotStages)
				require.Equal(t, 1, out.AssetsKept)
				env.AssertNumberOfCalls(t, "CommitClipPlacement", 1)
				env.AssertNumberOfCalls(t, "PublishEventUpdate", 2)
			} else {
				require.Equal(t, []string{"download", "hash", "vision", "publication"}, gotStages)
				require.Zero(t, out.AssetsKept)
				env.AssertNumberOfCalls(t, "CommitClipPlacement", 0)
				// Rejected clips still publish the event's final completion update.
				env.AssertNumberOfCalls(t, "PublishEventUpdate", 1)
			}
			env.AssertNumberOfCalls(t, "SearchTweets", 0)
			env.AssertNumberOfCalls(t, "ReleaseFirefox", 0)
			env.AssertNumberOfCalls(t, "PromoteAndPersist", 0)
			env.AssertNumberOfCalls(t, "PublishEventVideo", 0)
			env.AssertExpectations(t)
		})
	}
}
