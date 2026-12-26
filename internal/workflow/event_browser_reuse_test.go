// Exercise late attributed posts through the real event selector and ownership path.
package workflow_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	sdk "go.temporal.io/sdk/workflow"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	fleetactivity "github.com/vedantadhobley/found-footy/internal/activity/fleet"
	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	visionactivity "github.com/vedantadhobley/found-footy/internal/activity/vision"
	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	"github.com/vedantadhobley/found-footy/internal/workflow"
)

// attributedEnv enables owned scans and durable variant attribution together.
func attributedEnv(in workflow.EventWorkflowInput, enabled bool, scans ...[]twittersearch.VideoRef) *testsuite.TestWorkflowEnvironment {
	var suite testsuite.WorkflowTestSuite
	cfg := twitterAPIWorkflowConfig()
	cfg.MaxAttempts = len(scans)
	cfg.TwitterRoute = twitterRouteForTest(discovery.TwitterFirefox)
	env := baseEventEnvWithOptions(&suite, discoveryactivity.LoadEventRecoveryStateOutput{
		TwitterRoute: cfg.TwitterRoute, BrowserSearchEnded: new(bool),
	}, videoactivity.LoadEventAssetsOutput{}, true, true, true, true, true, true, cfg)
	env.RegisterActivity(&fleetactivity.Activities{})
	for _, marker := range []string{twitterAPIPageChangeIDForTest, twitterRouteChangeIDForTest, liveTwitterChangeID,
		ff034DurabilityChangeIDForTest, "ff-091-fixed-search-window"} {
		env.OnGetVersion(marker, sdk.DefaultVersion, sdk.Version(1)).Return(sdk.Version(1)).Maybe()
	}
	version := sdk.DefaultVersion
	if enabled {
		version = sdk.Version(1)
	}
	env.OnGetVersion("ff-089-attributed-browser-media-v1", sdk.DefaultVersion, sdk.Version(1)).Return(version).Once()
	mockBrowserAcquisition(env, in)
	for _, refs := range scans {
		env.OnActivity("SearchTweets", mock.Anything, mock.MatchedBy(func(input discoveryactivity.SearchTweetsInput) bool {
			return input.AllowSharedMedia == enabled && input.WorkflowID != "" && input.Window != nil
		})).Return(discoveryactivity.SearchTweetsOutput{Videos: refs, Count: len(refs), ResultState: twittersearch.ResultRendered}, nil).Once()
	}
	env.OnActivity("StoreCandidate", mock.Anything, mock.Anything).Return(discoveryactivity.StoreCandidateOutput{Inserted: true}, nil)
	env.OnActivity("EndBrowserSearch", mock.Anything, mock.Anything).Return(nil).Once()
	env.OnActivity("ReleaseFirefox", mock.Anything, ownedRelease(in)).Return(nil).Once()
	return env
}

// attributedPosts credits a single original upload on three distinct posts.
func attributedPosts() []twittersearch.VideoRef {
	refs := renditionRefs(testRendition, testRendition, testRendition)
	for i := range refs {
		refs[i].Media = &discovery.BrowserMedia{MediaID: "1234567890123456799", Decision: "shared",
			SourceStatusID: discovery.TwitterTweetID(refs[0].TweetURL)}
	}
	refs[0].Media.Decision = "matched"
	return refs
}

// TestBrowserReusePlacement proves that a later scan still earns one vote per
// new post, regardless of which step currently owns the representative.
func TestBrowserReusePlacement(t *testing.T) {
	for _, stage := range []string{"hash", "vision", "placed"} {
		t.Run(stage, func(t *testing.T) {
			refs := attributedPosts()
			event := stdDiscoveryInput()
			env := attributedEnv(event, true, refs[:1], refs)
			const digest = "abcde12345abcde12345abcde1234567"
			env.OnActivity("DownloadAndStage", mock.Anything, mock.Anything).Return(videoactivity.DownloadAndStageOutput{
				Outcome: videoactivity.OutcomePassed, MD5: digest, StagingKey: "staging/first"}, nil).Once()
			hash := env.OnActivity("HashVideo", mock.Anything, mock.Anything)
			vision := env.OnActivity("ValidateClip", mock.Anything, mock.Anything)
			switch stage {
			case "hash":
				hash.After(90 * time.Second)
			case "vision":
				vision.After(90 * time.Second)
			}
			hash.Return(videoactivity.HashVideoOutput{FrameHashes: []uint64{1, 2, 4}}, nil).Once()
			vision.Return(visionactivity.ValidateClipOutput{Outcome: "verified"}, nil).Once()
			winner := uuid.New()
			var placements []videoactivity.CommitClipPlacementInput
			env.OnActivity("CommitClipPlacement", mock.Anything, mock.Anything).Return(func(_ context.Context, in videoactivity.CommitClipPlacementInput) (videoactivity.CommitClipPlacementOutput, error) {
				placements = append(placements, in)
				return videoactivity.CommitClipPlacementOutput{WinnerAssetID: winner, WinnerCreated: in.NewWinner}, nil
			})
			env.ExecuteWorkflow(workflow.EventWorkflow, event)
			requireDone(t, env)
			env.AssertExpectations(t)
			env.AssertNumberOfCalls(t, "StoreCandidate", 3)
			if stage == "placed" {
				require.Len(t, placements, 2)
				require.True(t, placements[1].ReusedRendition)
				require.Empty(t, placements[1].StagingKey)
				require.Equal(t, winner, placements[1].WinnerAssetID)
			} else {
				require.Len(t, placements, 1)
			}
			var candidates []videoactivity.PlacementCandidateInput
			for _, in := range placements {
				candidates = append(candidates, in.Candidates...)
			}
			require.Len(t, candidates, len(refs))
			for i, candidate := range candidates {
				require.Equal(t, refs[i].TweetURL, candidate.Evidence.TweetURL)
				require.Equal(t, refs[i].Media, candidate.Evidence.BrowserMedia)
				require.Equal(t, digest, candidate.RawMD5)
				require.Equal(t, i == 0, candidate.Outcome == discovery.OutcomePromoted)
			}
		})
	}
}

// TestBrowserReuseBoundary distinguishes deterministic content from failures
// and pins the old command path when the new version marker is absent.
func TestBrowserReuseBoundary(t *testing.T) {
	for _, scenario := range []string{"rejection", "failure", "legacy", "different id", "different file", "different duration"} {
		t.Run(scenario, func(t *testing.T) {
			refs := attributedPosts()
			switch scenario {
			case "different id":
				refs[1].Media.MediaID = "1234567890123456788"
			case "different file":
				refs[1].VideoPageURL = testRendition + "?tag=2"
			case "different duration":
				refs[1].DurationSeconds++
			case "legacy":
				refs[0].Media, refs[1].Media = nil, nil
			}
			event := stdDiscoveryInput()
			env := attributedEnv(event, scenario != "legacy", refs[:1], refs[1:2])
			capture := captureCandidateOutcomes(env)
			env.OnActivity("DownloadAndStage", mock.Anything, mock.Anything).Return(videoactivity.DownloadAndStageOutput{
				Outcome: videoactivity.OutcomePassed, MD5: "first", StagingKey: "staging/first"}, nil).Once()
			hash := env.OnActivity("HashVideo", mock.Anything, mock.Anything)
			if scenario == "failure" {
				hash.Return(videoactivity.HashVideoOutput{}, temporal.NewNonRetryableApplicationError("unavailable", "test", nil)).Once()
			} else {
				hash.Return(videoactivity.HashVideoOutput{Outcome: videoactivity.OutcomeRejected, RejectReason: videoactivity.RejectInsufficientHashFrames}, nil).Once()
			}
			if scenario != "rejection" {
				env.OnActivity("DownloadAndStage", mock.Anything, mock.Anything).Return(videoactivity.DownloadAndStageOutput{
					Outcome: videoactivity.OutcomeRejected, RejectReason: "second"}, nil).Once()
			}
			env.OnActivity("DeleteStaging", mock.Anything, mock.Anything).Return(nil).Once()
			env.ExecuteWorkflow(workflow.EventWorkflow, event)
			requireDone(t, env)
			env.AssertExpectations(t)
			rows := capture.snapshot()
			require.Len(t, rows, 2)
			want := "second"
			if scenario == "rejection" {
				want = videoactivity.RejectInsufficientHashFrames
			}
			require.Equal(t, want, rows[refs[1].TweetURL].reason)
		})
	}
}

// TestBrowserReuseProbe treats a technical rejection as a verdict, never a
// successful placement. Corrupt or inaccessible media can still be retried.
func TestBrowserReuseProbe(t *testing.T) {
	for _, tc := range []struct {
		reason, digest string
		attempts       int
	}{
		{"short_edge_too_small_240", "downloaded", 1},
		{"corrupt", "incomplete", 2},
		{videoactivity.RejectCDNGeoRestricted, "", 2},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			event := stdDiscoveryInput()
			refs := attributedPosts()
			env := attributedEnv(event, true, refs[:1], refs[1:2])
			capture := captureCandidateOutcomes(env)
			env.OnActivity("DownloadAndStage", mock.Anything, mock.Anything).Return(videoactivity.DownloadAndStageOutput{
				Outcome: videoactivity.OutcomeRejected, MD5: tc.digest, RejectReason: tc.reason}, nil).Times(tc.attempts)
			env.ExecuteWorkflow(workflow.EventWorkflow, event)
			requireDone(t, env)
			env.AssertExpectations(t)
			rows := capture.snapshot()
			require.Len(t, rows, 2)
			require.Equal(t, tc.reason, rows[refs[1].TweetURL].reason)
		})
	}
}

// TestBrowserRecheckConflict rejects a changed attribution but leaves the
// pending permalink eligible for a later, consistent match.
func TestBrowserRecheckConflict(t *testing.T) {
	event := stdDiscoveryInput()
	ref := attributedPosts()[1]
	first, conflict := ref, ref
	first.VideoPageURL = discovery.TwitterTweetURL(discovery.TwitterTweetID(first.TweetURL))
	first.Media = &discovery.BrowserMedia{Decision: "no_mp4", MediaID: ref.Media.MediaID, SourceStatusID: ref.Media.SourceStatusID}
	other := *ref.Media
	other.MediaID = "1234567890123456798"
	conflict.Media = &other
	env := attributedEnv(event, true, []twittersearch.VideoRef{first}, []twittersearch.VideoRef{conflict}, []twittersearch.VideoRef{ref})
	env.OnActivity("DownloadAndStage", mock.Anything, mock.Anything).Return(videoactivity.DownloadAndStageOutput{
		Outcome: videoactivity.OutcomeRejected, RejectReason: "test"}, nil).Once()
	env.OnActivity("UpsertCandidateOutcome", mock.Anything, mock.MatchedBy(func(i discoveryactivity.UpsertCandidateOutcomeInput) bool {
		return i.Evidence.SearchAttempt == 1 && i.Evidence.BrowserMedia.MediaID == ref.Media.MediaID
	})).Return(nil).Once()
	env.ExecuteWorkflow(workflow.EventWorkflow, event)
	requireDone(t, env)
	env.AssertNumberOfCalls(t, "StoreCandidate", 2)
	env.AssertExpectations(t)
}
