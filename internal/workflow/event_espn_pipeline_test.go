// ESPN source candidates retain the normal hashing, vision, atomic placement and publication gates.
package workflow_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/testsuite"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	visionactivity "github.com/vedantadhobley/found-footy/internal/activity/vision"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	dvideo "github.com/vedantadhobley/found-footy/internal/domain/video"
	ffworkflow "github.com/vedantadhobley/found-footy/internal/workflow"
)

// TestEventESPNRetainsNormalPipeline proves native metadata does not bypass
// dHash or vision. The activity boundary already proves native identity before
// bytes; these tests exercise the existing workflow after that resolver succeeds.
func TestEventESPNRetainsNormalPipeline(t *testing.T) {
	for _, tc := range []struct {
		verdict  string
		disabled bool
	}{
		{"verified", false}, {"rejected", false},
		{"verified", true}, {"rejected", true},
	} {
		verdict := tc.verdict
		route := "legacy-outage"
		if tc.disabled {
			route = "espn-only"
		}
		t.Run(route+"/"+verdict, func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			cfg := discoveryactivity.GetDiscoveryConfigOutput{ESPNEnabled: true, MaxAttempts: 1, MaxUnavailableAttempts: 1, AttemptSpacing: time.Minute, QueryTimeout: time.Minute, MaxAgeMinutes: 3}
			var recovery discoveryactivity.LoadEventRecoveryStateOutput
			if tc.disabled {
				// Keep cleanup capability enabled as it is on existing workers.
				cfg.FleetEnabled = true
				cfg.TwitterRoute = twitterRouteForTest(discoverycontract.TwitterDisabled)
				recovery.TwitterRoute = cfg.TwitterRoute
			}
			env := baseEventEnvWithOptions(&suite, recovery, videoactivity.LoadEventAssetsOutput{}, true, true, true, true, true, true, cfg)
			env.RegisterActivity(&discoveryactivity.ESPNActivities{})
			var order []string
			env.SetOnActivityStartedListener(func(info *activity.Info, _ context.Context, _ converter.EncodedValues) {
				order = append(order, info.ActivityType.Name)
			})
			in := stdDiscoveryInput()
			evidence := discoverycontract.CandidateEvidence{
				EventID: in.EventID, FixtureID: in.FixtureID, SearchAttempt: 1,
				Query: "espn:fixture:401882799", TweetURL: discoverycontract.ESPNPageURL("50550290"),
				VideoPageURL: discoverycontract.ESPNPageURL("50550290"),
				Reference:    &discoverycontract.CandidateReference{Source: discoverycontract.CandidateSourceESPN, ID: "50550290", MatchID: "401882799", PlayID: "55461856"},
			}
			env.OnActivity("SearchESPN", mock.Anything, discoveryactivity.SearchESPNInput{EventID: in.EventID, FixtureID: in.FixtureID, Attempt: 1}).
				Return(discoveryactivity.SearchESPNOutput{Candidates: []discoverycontract.CandidateEvidence{evidence}}, nil).Once()
			if !tc.disabled {
				env.OnActivity("SearchTweets", mock.Anything, mock.Anything).
					Return(discoveryactivity.SearchTweetsOutput{ResultState: twittercontract.ResultUpstreamError}, nil).Once()
			}
			env.OnActivity("RecordESPNProgress", mock.Anything, mock.Anything).Return(nil).Once()
			env.OnActivity("StoreCandidate", mock.Anything, evidence).Return(discoveryactivity.StoreCandidateOutput{Inserted: true}, nil).Once()
			const staging = "staging/fixture/event/espn-50550290.mp4"
			const rawMD5 = "0123456789abcdef0123456789abcdef"
			var stages []string
			env.OnActivity("DownloadAndStage", mock.Anything, mock.Anything).Return(
				func(_ context.Context, download videoactivity.DownloadAndStageInput) (videoactivity.DownloadAndStageOutput, error) {
					require.Equal(t, evidence.Reference, download.Reference)
					require.Equal(t, in.EventID, download.EventID)
					require.Equal(t, in.FixtureID, download.FixtureID)
					require.Equal(t, evidence.TweetURL, download.TweetURL)
					stages = append(stages, "download")
					return videoactivity.DownloadAndStageOutput{Outcome: videoactivity.OutcomePassed, MD5: rawMD5, StagingKey: staging,
						Width: 1920, Height: 1080, DurationMS: 7000, SizeBytes: 2_000_000}, nil
				}).Once()
			env.OnActivity("HashVideo", mock.Anything, videoactivity.HashVideoInput{StagingKey: staging}).Return(
				func(context.Context, videoactivity.HashVideoInput) (videoactivity.HashVideoOutput, error) {
					stages = append(stages, "hash")
					return videoactivity.HashVideoOutput{HashVersion: dvideo.CurrentFrameHashVersion(0.1), FrameHashes: []uint64{1, 2, 4, 8, 16, 32}}, nil
				}).Once()
			env.OnActivity("ValidateClip", mock.Anything, mock.Anything).Return(
				func(_ context.Context, validate visionactivity.ValidateClipInput) (visionactivity.ValidateClipOutput, error) {
					require.Equal(t, staging, validate.StagingKey)
					require.Equal(t, in.Minute, validate.APIElapsed)
					require.Equal(t, in.EventID, validate.EventID)
					stages = append(stages, "vision")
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
						require.Len(t, placement.Candidates, 1)
						require.Equal(t, evidence, placement.Candidates[0].Evidence)
						stages = append(stages, "placement")
						return videoactivity.CommitClipPlacementOutput{WinnerAssetID: uuid.New(), ShareID: "s_espn", WinnerCreated: true, Announce: true}, nil
					}).Once()
			} else {
				env.OnActivity("DeleteStaging", mock.Anything, videoactivity.DeleteStagingInput{StagingKey: staging}).Return(nil).Once()
				env.OnActivity("UpsertCandidateOutcome", mock.Anything, mock.MatchedBy(func(outcome discoveryactivity.UpsertCandidateOutcomeInput) bool {
					return outcome.Evidence.Reference != nil && *outcome.Evidence.Reference == *evidence.Reference && outcome.Outcome == discoveryactivity.OutcomeRejected
				})).Return(nil).Once()
			}
			env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
			requireDone(t, env)
			var out ffworkflow.EventWorkflowOutput
			require.NoError(t, env.GetWorkflowResult(&out))
			env.AssertNumberOfCalls(t, "HashVideo", 1)
			env.AssertNumberOfCalls(t, "ValidateClip", 1)
			env.AssertNumberOfCalls(t, "PromoteAndPersist", 0)
			env.AssertNumberOfCalls(t, "PublishEventVideo", 0)
			if tc.disabled {
				assertNoTwitterRouteAcquisition(t, env)
				env.AssertNumberOfCalls(t, "FetchTeamAliases", 0)
			}
			complete := indexOfRouteActivity(t, order, "MarkDownstreamComplete")
			require.Less(t, indexOfRouteActivity(t, order, "RecordESPNProgress"), complete)
			if verdict == "verified" {
				firstUpdate := indexOfRouteActivity(t, order, "PublishEventUpdate")
				require.Less(t, indexOfRouteActivity(t, order, "CommitClipPlacement"), firstUpdate)
				require.Less(t, firstUpdate, complete)
				require.Equal(t, []string{"download", "hash", "vision", "placement"}, stages)
				require.Equal(t, 1, out.AssetsKept)
				env.AssertNumberOfCalls(t, "CommitClipPlacement", 1)
				env.AssertNumberOfCalls(t, "PublishEventUpdate", 2)
			} else {
				require.Less(t, indexOfRouteActivity(t, order, "UpsertCandidateOutcome"), complete)
				require.Equal(t, []string{"download", "hash", "vision"}, stages)
				require.Zero(t, out.AssetsKept)
				env.AssertNumberOfCalls(t, "CommitClipPlacement", 0)
				env.AssertNumberOfCalls(t, "PublishEventUpdate", 1)
			}
			env.AssertExpectations(t)
		})
	}
}
