// Event-level sharing must save transfers without losing tweet attribution.
package workflow_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	sdkworkflow "go.temporal.io/sdk/workflow"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	visionactivity "github.com/vedantadhobley/found-footy/internal/activity/vision"
	"github.com/vedantadhobley/found-footy/internal/infra/twitter"
	"github.com/vedantadhobley/found-footy/internal/workflow"
)

const testRendition = "https://video.twimg.com/amplify_video/123/vid/avc1/1280x720/test.mp4"

// renditionEnv sends successive scans through durable intake and atomic placement.
func renditionEnv(scans ...[]twitter.VideoRef) *testsuite.TestWorkflowEnvironment {
	var s testsuite.WorkflowTestSuite
	env := baseEventEnvWithOptions(&s, discoveryactivity.LoadEventRecoveryStateOutput{},
		videoactivity.LoadEventAssetsOutput{}, true, true, true, true, true, true,
		discoveryactivity.GetDiscoveryConfigOutput{MaxAttempts: len(scans), AttemptSpacing: time.Minute,
			MaxAgeMinutes: 3, QueryTimeout: 2 * time.Minute})
	for _, refs := range scans {
		env.OnActivity("SearchTweets", mock.Anything, mock.Anything).
			Return(discoveryactivity.SearchTweetsOutput{Videos: refs, Count: len(refs), StopReason: "age"}, nil).Once()
	}
	env.OnActivity("StoreCandidate", mock.Anything, mock.Anything).
		Return(discoveryactivity.StoreCandidateOutput{Inserted: true}, nil)
	return env
}

// renditionRefs gives each sighting a different tweet identity.
func renditionRefs(files ...string) []twitter.VideoRef {
	refs := make([]twitter.VideoRef, len(files))
	for i, file := range files {
		refs[i] = twitter.VideoRef{TweetURL: fmt.Sprintf("https://x.com/u/status/123456789012345678%d", i),
			VideoPageURL: file, DurationSeconds: 7}
	}
	return refs
}

// TestSharedRenditionPlacement merges two groups both before and after hash completion.
func TestSharedRenditionPlacement(t *testing.T) {
	for _, delay := range []time.Duration{time.Second, 3 * time.Second} {
		t.Run(delay.String(), func(t *testing.T) {
			const other = testRendition + "?tag=1"
			refs := renditionRefs(testRendition, testRendition, other, other)
			env := renditionEnv(refs)
			const digest = "0123456789abcdef0123456789abcdef"
			for _, i := range []int{0, 2} {
				env.OnActivity("DownloadAndStage", mock.Anything, downloadTweetIs(refs[i].TweetURL)).
					After(time.Duration(i/2)*delay).
					Return(videoactivity.DownloadAndStageOutput{
						Outcome: videoactivity.OutcomePassed, MD5: digest, StagingKey: fmt.Sprintf("staging/%d", i),
						Width: 1280, Height: 720, DurationMS: 7000, SizeBytes: 900_000,
					}, nil).Once()
			}
			env.OnActivity("HashVideo", mock.Anything, mock.Anything).After(2*time.Second).
				Return(videoactivity.HashVideoOutput{FrameHashes: []uint64{1, 2, 4, 8}}, nil).Once()
			env.OnActivity("ValidateClip", mock.Anything, mock.Anything).After(3*time.Second).
				Return(visionactivity.ValidateClipOutput{Outcome: "verified", MatchedMinute: pInt(71)}, nil).Once()
			env.OnActivity("DeleteStaging", mock.Anything, videoactivity.DeleteStagingInput{StagingKey: "staging/2"}).
				Return(nil).Once()
			var placement videoactivity.CommitClipPlacementInput
			env.OnActivity("CommitClipPlacement", mock.Anything, mock.Anything).
				Return(func(_ context.Context, in videoactivity.CommitClipPlacementInput) (videoactivity.CommitClipPlacementOutput, error) {
					placement = in
					return videoactivity.CommitClipPlacementOutput{WinnerAssetID: uuid.New(), WinnerCreated: true}, nil
				}).Once()
			env.ExecuteWorkflow(workflow.EventWorkflow, stdDiscoveryInput())
			requireDone(t, env)
			require.Len(t, placement.Candidates, len(refs))
			for i, candidate := range placement.Candidates {
				require.Equal(t, refs[i].TweetURL, candidate.Evidence.TweetURL)
				require.Equal(t, refs[i].VideoPageURL, candidate.Evidence.VideoPageURL)
				require.Equal(t, digest, candidate.RawMD5)
				want := discoveryactivity.OutcomeDuplicate
				if i == 0 {
					want = discoveryactivity.OutcomePromoted
				}
				require.Equal(t, want, candidate.Outcome)
			}
			env.AssertNumberOfCalls(t, "StoreCandidate", 4)
			env.AssertNumberOfCalls(t, "DownloadAndStage", 2)
			env.AssertNumberOfCalls(t, "HashVideo", 1)
			env.AssertNumberOfCalls(t, "ValidateClip", 1)
			env.AssertNumberOfCalls(t, "DeleteStaging", 1)
		})
	}
}

// TestSharedRenditionRelease ensures the key expires and one rejected file is cleaned up only once.
func TestSharedRenditionRelease(t *testing.T) {
	refs := renditionRefs(testRendition, testRendition, testRendition)
	env := renditionEnv(refs[:2], refs[2:])
	capture := captureCandidateOutcomes(env)
	env.OnActivity("DownloadAndStage", mock.Anything, downloadTweetIs(refs[0].TweetURL)).
		Return(videoactivity.DownloadAndStageOutput{Outcome: videoactivity.OutcomePassed, MD5: "short", StagingKey: "staging/first"}, nil).Once()
	env.OnActivity("HashVideo", mock.Anything, mock.Anything).
		Return(videoactivity.HashVideoOutput{Outcome: videoactivity.OutcomeRejected, RejectReason: videoactivity.RejectInsufficientHashFrames}, nil).Once()
	env.OnActivity("DeleteStaging", mock.Anything, mock.Anything).Return(nil).Once()
	env.OnActivity("DownloadAndStage", mock.Anything, downloadTweetIs(refs[2].TweetURL)).
		Return(videoactivity.DownloadAndStageOutput{Outcome: videoactivity.OutcomeRejected, RejectReason: "duration"}, nil).Once()
	env.ExecuteWorkflow(workflow.EventWorkflow, stdDiscoveryInput())
	requireDone(t, env)
	rows := capture.snapshot()
	require.Equal(t, videoactivity.RejectInsufficientHashFrames, rows[refs[0].TweetURL].reason)
	require.Equal(t, videoactivity.RejectInsufficientHashFrames, rows[refs[1].TweetURL].reason)
	require.Equal(t, "duration", rows[refs[2].TweetURL].reason)
	env.AssertNumberOfCalls(t, "DeleteStaging", 1)
}

// TestSharedRenditionScope proves prefilters, legacy histories and metadata remain independent.
func TestSharedRenditionScope(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		t.Run(fmt.Sprintf("legacy=%t", legacy), func(t *testing.T) {
			refs := renditionRefs(testRendition, testRendition, testRendition, "vp", "vp")
			refs[2].DurationSeconds++
			env := renditionEnv(refs)
			calls := 4
			if legacy {
				env.OnGetVersion("ff-089-share-in-flight-rendition-v1", sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).
					Return(sdkworkflow.DefaultVersion).Once()
				calls++
			}
			capture := captureCandidateOutcomes(env)
			env.OnActivity("DownloadAndStage", mock.Anything, mock.Anything).
				Return(videoactivity.DownloadAndStageOutput{Outcome: videoactivity.OutcomeRejected, RejectReason: "duration"}, nil)
			env.ExecuteWorkflow(workflow.EventWorkflow, stdDiscoveryInput())
			requireDone(t, env)
			env.AssertNumberOfCalls(t, "DownloadAndStage", calls)
			requireOutcomeCounts(t, capture.snapshot(), map[discoveryactivity.CandidateOutcome]int{discoveryactivity.OutcomeRejected: 5})
		})
	}
}

// TestSharedRenditionRateLimit protects the shared retry budget, independent
// failure evidence, and the old one-budget-per-tweet command sequence.
func TestSharedRenditionRateLimit(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		t.Run(fmt.Sprintf("legacy=%t", legacy), func(t *testing.T) {
			refs := renditionRefs(testRendition, testRendition, testRendition)
			env := renditionEnv(refs)
			if legacy {
				env.OnGetVersion("ff-089-share-cdn-rate-limit-v1", sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).
					Return(sdkworkflow.DefaultVersion).Once()
			}
			capture := captureCandidateOutcomes(env)
			failure := videoactivity.DownloadFailureDetail{
				Stage: videoactivity.DownloadFailureCDNDownload, Class: videoactivity.DownloadFailureRateLimited,
			}
			env.OnActivity("DownloadAndStage", mock.Anything, mock.Anything).
				Return(videoactivity.DownloadAndStageOutput{}, temporal.NewApplicationErrorWithOptions(
					"rate limited", videoactivity.DownloadFailureErrorType,
					temporal.ApplicationErrorOptions{Details: []any{failure}}))
			env.ExecuteWorkflow(workflow.EventWorkflow, stdDiscoveryInput())
			requireDone(t, env)
			attempts := videoDownloadAttemptsForTest
			if legacy {
				attempts *= len(refs)
			}
			env.AssertNumberOfCalls(t, "DownloadAndStage", attempts)
			env.AssertNumberOfCalls(t, "UpsertCandidateOutcome", len(refs))
			env.AssertNumberOfCalls(t, "HashVideo", 0)
			env.AssertNumberOfCalls(t, "ValidateClip", 0)
			rows := capture.snapshot()
			for _, ref := range refs {
				row := rows[ref.TweetURL]
				require.Equal(t, discoveryactivity.OutcomeFailed, row.outcome)
				require.Equal(t, string(workflow.VideoFailureDownload), row.reason)
				require.JSONEq(t, `{"failure":{"stage":"cdn_download","class":"rate_limited"}}`, string(row.detail))
			}
			env.AssertExpectations(t)
		})
	}
}

// TestSharedRenditionFallback gives the second tweet a fresh staging attempt on infrastructure failure.
func TestSharedRenditionFallback(t *testing.T) {
	for _, stage := range []string{"download", "hash"} {
		t.Run(stage, func(t *testing.T) {
			refs := renditionRefs(testRendition, testRendition)
			env := renditionEnv(refs)
			capture := captureCandidateOutcomes(env)
			failure := temporal.NewNonRetryableApplicationError("failed", stage, errors.New("unavailable"))
			first := env.OnActivity("DownloadAndStage", mock.Anything, downloadTweetIs(refs[0].TweetURL)).Once()
			if stage == "download" {
				first.Return(videoactivity.DownloadAndStageOutput{}, failure)
			} else {
				first.Return(videoactivity.DownloadAndStageOutput{Outcome: videoactivity.OutcomePassed, MD5: "test", StagingKey: "staging/first"}, nil)
				env.OnActivity("HashVideo", mock.Anything, mock.Anything).Return(videoactivity.HashVideoOutput{}, failure).Once()
				env.OnActivity("DeleteStaging", mock.Anything, mock.Anything).Return(nil).Once()
			}
			env.OnActivity("DownloadAndStage", mock.Anything, downloadTweetIs(refs[1].TweetURL)).
				Return(videoactivity.DownloadAndStageOutput{Outcome: videoactivity.OutcomeRejected, RejectReason: "duration"}, nil).Once()
			env.ExecuteWorkflow(workflow.EventWorkflow, stdDiscoveryInput())
			requireDone(t, env)
			rows := capture.snapshot()
			require.Equal(t, discoveryactivity.OutcomeFailed, rows[refs[0].TweetURL].outcome)
			require.Equal(t, discoveryactivity.OutcomeRejected, rows[refs[1].TweetURL].outcome)
			env.AssertNumberOfCalls(t, "StoreCandidate", 2)
		})
	}
}
