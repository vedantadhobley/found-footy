// Observation workflow tests keep shared waits durable without changing legacy evaluation or source completion.
package workflow

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	sdkworkflow "go.temporal.io/sdk/workflow"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	livefeedactivity "github.com/vedantadhobley/found-footy/internal/activity/livefeed"
	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	visionactivity "github.com/vedantadhobley/found-footy/internal/activity/vision"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	ddiscovery "github.com/vedantadhobley/found-footy/internal/domain/discovery"
	dvideo "github.com/vedantadhobley/found-footy/internal/domain/video"
	dvision "github.com/vedantadhobley/found-footy/internal/domain/vision"
)

// observationWorkflowFixture creates complete, inert evidence without media, database or model I/O.
func observationWorkflowFixture(t *testing.T) (EventWorkflowInput, clip, discoverycontract.CandidateEvidence, dvision.ObservationBinding) {
	t.Helper()
	policy := dvision.ObservationPolicy{
		Version: 1, Enabled: true, Namespace: "offline-test", Model: "test-model", ModelRevision: "test-revision",
		Prompt: "observe these frames", Schema: `{"type":"object"}`, SchemaName: "observations", SchemaStrict: true,
		SamplerVersion: dvision.ObservationSamplerVersion, DecoderVersion: dvision.ObservationDecoderVersion,
		FrameFractions: []float64{.25, .5, .75}, FrameQuality: 3, Evaluator: dvision.EvaluatorVersion,
		ToleranceMinutes: 1, RequestTimeout: 10 * time.Second, ReuseTTL: 15 * time.Minute,
		LeaseDuration: 30 * time.Second, RetryInitial: time.Second, PollInterval: time.Second,
		FailureCooldown: time.Minute, MaxModelAttempts: 3,
	}
	require.NoError(t, policy.Validate())
	in := EventWorkflowInput{EventID: uuid.New(), FixtureID: 1, Minute: 23, PlayerName: "Scorer", TeamName: "Team"}
	c := clip{tweetURL: "https://x.com/i/status/1111111111111111111", md5: strings.Repeat("ab", 16),
		stagingKey: "staging/test/clip.mp4", hashVersion: dvideo.CurrentFrameHashVersion(.1), frameHashes: []uint64{1, 2, 3},
		width: 1280, height: 720, durationMS: 8000, fileSizeBytes: 1000, popularity: 1}
	evidence := discoverycontract.CandidateEvidence{EventID: in.EventID, FixtureID: in.FixtureID,
		SearchAttempt: 1, Query: "goal", TweetURL: c.tweetURL, VideoPageURL: c.tweetURL}
	contract, err := policy.Contract()
	require.NoError(t, err)
	manifest := dvision.ObservationManifest{Version: 1, MediaIdentity: "raw-md5:" + c.md5, Contract: contract,
		Images: []dvision.ObservationImage{{SHA256: strings.Repeat("a", 64), MIMEType: "image/jpeg"},
			{SHA256: strings.Repeat("b", 64), MIMEType: "image/jpeg"}, {SHA256: strings.Repeat("c", 64), MIMEType: "image/jpeg"}}}
	key, err := manifest.Key()
	require.NoError(t, err)
	binding := dvision.ObservationBinding{Version: 1, EventID: in.EventID, FixtureID: in.FixtureID, TweetURL: c.tweetURL,
		ObservationID: uuid.New(), Key: key, Policy: policy, Manifest: manifest, Clip: c.observationClip(),
		FramePositions: []float64{2, 4, 6}, Expected: dvision.Expected{Elapsed: in.Minute}}
	require.NoError(t, binding.Validate())
	return in, c, evidence, binding
}

// observationTestPipeline owns the same candidate/follower state as ordinary hash completion.
func observationTestPipeline(ctx sdkworkflow.Context, in EventWorkflowInput, c clip, evidence discoverycontract.CandidateEvidence, policy *dvision.ObservationPolicy) *pipeline {
	p := newPipeline(ctx, in, pipelineConfig{isolatedVision: true, durableCandidates: true,
		deferExactFollowerOutcomes: true, observationPolicy: policy}, sdkworkflow.GetLogger(ctx))
	p.candidates[c.tweetURL] = candidateOwnership{evidence: evidence, state: ddiscovery.CandidateInFlight}
	p.pending = append(p.pending, c)
	return p
}

// TestSharedObservationPipelineLegacyLeavesValidateClipUntouched guards the nil-policy branch.
func TestSharedObservationPipelineLegacyLeavesValidateClipUntouched(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterActivity(&visionactivity.Activities{})
	env.RegisterActivity(&videoactivity.PersistActivities{})
	env.RegisterActivity(&discoveryactivity.Activities{})
	in, c, evidence, _ := observationWorkflowFixture(t)
	env.OnActivity("ValidateClip", mock.Anything, mock.Anything).Return(
		func(_ context.Context, input visionactivity.ValidateClipInput) (visionactivity.ValidateClipOutput, error) {
			require.Empty(t, input.MD5)
			require.False(t, input.CaptureEvidence)
			return visionactivity.ValidateClipOutput{Outcome: "rejected", Reason: "not soccer"}, nil
		}).Once()
	env.OnActivity("UpsertCandidateOutcome", mock.Anything, mock.Anything).Return(nil).Once()
	env.OnActivity("DeleteStaging", mock.Anything, mock.Anything).Return(nil).Once()
	env.ExecuteWorkflow(func(ctx sdkworkflow.Context) error {
		p := observationTestPipeline(ctx, in, c, evidence, nil)
		p.fireVision(c)
		p.finishSearch(nil)
		return p.run()
	})
	require.NoError(t, env.GetWorkflowError())
	env.AssertNotCalled(t, "ObserveClip", mock.Anything, mock.Anything)
	env.AssertNotCalled(t, "ReadClipObservation", mock.Anything, mock.Anything)
}

// TestSharedObservationPipelineReadyAndJoinDrain requires source completion to wait for evaluation and followers.
func TestSharedObservationPipelineReadyAndJoinDrain(t *testing.T) {
	for _, join := range []bool{false, true} {
		t.Run(map[bool]string{false: "ready", true: "joined"}[join], func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			env := suite.NewTestWorkflowEnvironment()
			env.SetStartTime(time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC))
			env.RegisterActivity(&visionactivity.Activities{})
			env.RegisterActivity(&videoactivity.PersistActivities{})
			env.RegisterActivity(&discoveryactivity.Activities{})
			in, c, evidence, binding := observationWorkflowFixture(t)
			verdict := &visionactivity.ValidateClipOutput{Outcome: "rejected", Reason: "not soccer",
				Observation: &dvision.ObservationProvenance{Reused: join,
					Observation: dvision.ObservationResult{ID: binding.ObservationID}}}
			env.OnActivity("ObserveClip", mock.Anything, mock.Anything).Return(
				func(ctx context.Context, input visionactivity.ObserveClipInput) (visionactivity.ObserveClipOutput, error) {
					require.Equal(t, discoverycontract.VisionTaskQueue("default-test-taskqueue"), activity.GetInfo(ctx).TaskQueue)
					require.Nil(t, input.Binding)
					require.True(t, input.Validate.CaptureEvidence)
					require.Equal(t, c.md5, input.Validate.MD5)
					if !join {
						return visionactivity.ObserveClipOutput{Validation: verdict}, nil
					}
					return visionactivity.ObserveClipOutput{Binding: &binding, NotBefore: env.Now().Add(time.Second)}, nil
				}).Once()
			reads := 0
			if join {
				env.OnActivity("ReadClipObservation", mock.Anything, mock.Anything).Return(
					func(ctx context.Context, input visionactivity.ObserveClipInput) (visionactivity.ObserveClipOutput, error) {
						reads++
						require.Equal(t, "default-test-taskqueue", activity.GetInfo(ctx).TaskQueue)
						require.Equal(t, &binding, input.Binding)
						if reads == 1 {
							return visionactivity.ObserveClipOutput{Binding: &binding, NotBefore: env.Now().Add(time.Second)}, nil
						}
						return visionactivity.ObserveClipOutput{Validation: verdict}, nil
					}).Twice()
			}
			outcomes := 0
			env.OnActivity("UpsertCandidateOutcome", mock.Anything, mock.Anything).Return(
				func(_ context.Context, input discoveryactivity.UpsertCandidateOutcomeInput) error {
					outcomes++
					var detail map[string]json.RawMessage
					require.NoError(t, json.Unmarshal(input.Detail, &detail))
					require.Contains(t, detail, "observation")
					return nil
				}).Twice()
			env.OnActivity("DeleteStaging", mock.Anything, mock.Anything).Return(nil).Once()
			env.ExecuteWorkflow(func(ctx sdkworkflow.Context) error {
				p := observationTestPipeline(ctx, in, c, evidence, &binding.Policy)
				follower := evidence
				follower.TweetURL += "2"
				p.candidates[follower.TweetURL] = candidateOwnership{evidence: follower, state: ddiscovery.CandidateInFlight}
				p.pending[0].exactFollowers = []string{follower.TweetURL}
				p.pending[0].popularity = 2
				p.fireVision(c)
				p.finishSearch(nil)
				if join {
					sdkworkflow.Go(ctx, func(gctx sdkworkflow.Context) {
						require.NoError(t, sdkworkflow.Sleep(gctx, time.Second/2))
						require.Len(t, p.pending, 1)
						require.Equal(t, 2, p.pending[0].popularity)
						require.Equal(t, ddiscovery.CandidateInFlight, p.candidates[c.tweetURL].state)
					})
				}
				err := p.run()
				require.Empty(t, p.pending)
				require.Zero(t, p.inFlight)
				return err
			})
			require.NoError(t, env.GetWorkflowError())
			require.Equal(t, 2, outcomes)
			env.AssertNotCalled(t, "ValidateClip", mock.Anything, mock.Anything)
			env.AssertExpectations(t)
		})
	}
}

// TestSharedObservationPipelineRetryRetainsGeneration returns retry admission to the capped vision queue.
func TestSharedObservationPipelineRetryRetainsGeneration(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.SetStartTime(time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC))
	env.RegisterActivity(&visionactivity.Activities{})
	env.RegisterActivity(&videoactivity.PersistActivities{})
	env.RegisterActivity(&discoveryactivity.Activities{})
	in, c, evidence, binding := observationWorkflowFixture(t)
	calls := 0
	env.OnActivity("ObserveClip", mock.Anything, mock.Anything).Return(
		func(_ context.Context, input visionactivity.ObserveClipInput) (visionactivity.ObserveClipOutput, error) {
			calls++
			if calls == 1 {
				return visionactivity.ObserveClipOutput{Binding: &binding, NotBefore: env.Now().Add(time.Second), Retry: true}, nil
			}
			require.Equal(t, &binding, input.Binding)
			require.Equal(t, binding.Policy, input.Policy)
			return visionactivity.ObserveClipOutput{Validation: &visionactivity.ValidateClipOutput{Outcome: "rejected", Reason: "not soccer"}}, nil
		}).Twice()
	env.OnActivity("UpsertCandidateOutcome", mock.Anything, mock.Anything).Return(nil).Once()
	env.OnActivity("DeleteStaging", mock.Anything, mock.Anything).Return(nil).Once()
	env.ExecuteWorkflow(func(ctx sdkworkflow.Context) error {
		p := observationTestPipeline(ctx, in, c, evidence, &binding.Policy)
		p.fireVision(c)
		p.finishSearch(nil)
		return p.run()
	})
	require.NoError(t, env.GetWorkflowError())
	env.AssertNotCalled(t, "ReadClipObservation", mock.Anything, mock.Anything)
	env.AssertExpectations(t)
}

// TestSharedObservationPipelineRecoveryUsesBinding skips redownload and restores the original generation and event clock.
func TestSharedObservationPipelineRecoveryUsesBinding(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterActivity(&visionactivity.Activities{})
	env.RegisterActivity(&videoactivity.PersistActivities{})
	env.RegisterActivity(&discoveryactivity.Activities{})
	in, _, evidence, binding := observationWorkflowFixture(t)
	in.Minute++ // A later monitor projection cannot replace the bound evaluation context.
	env.OnActivity("ReadClipObservation", mock.Anything, mock.Anything).Return(
		func(_ context.Context, input visionactivity.ObserveClipInput) (visionactivity.ObserveClipOutput, error) {
			require.Equal(t, &binding, input.Binding)
			require.Equal(t, binding.Policy, input.Policy)
			require.Equal(t, binding.Expected.Elapsed, input.Validate.APIElapsed)
			return visionactivity.ObserveClipOutput{Validation: &visionactivity.ValidateClipOutput{Outcome: "rejected", Reason: "not soccer"}}, nil
		}).Once()
	env.OnActivity("UpsertCandidateOutcome", mock.Anything, mock.Anything).Return(nil).Once()
	env.OnActivity("DeleteStaging", mock.Anything, mock.Anything).Return(nil).Once()
	env.ExecuteWorkflow(func(ctx sdkworkflow.Context) error {
		p := newPipeline(ctx, in, pipelineConfig{isolatedVision: true, durableCandidates: true, observationPolicy: &binding.Policy}, sdkworkflow.GetLogger(ctx))
		if err := p.restoreObservationCandidate(discoveryactivity.RecoveryCandidate{Evidence: evidence,
			State: ddiscovery.CandidateObserved, ObservationBinding: &binding}); err != nil {
			return err
		}
		p.finishSearch(nil)
		return p.run()
	})
	require.NoError(t, env.GetWorkflowError())
	env.AssertNotCalled(t, "ObserveClip", mock.Anything, mock.Anything)
	env.AssertNotCalled(t, "ValidateClip", mock.Anything, mock.Anything)
	env.AssertNotCalled(t, "DownloadAndStage", mock.Anything, mock.Anything)
	env.AssertNotCalled(t, "HashVideo", mock.Anything, mock.Anything)
}

// TestSharedObservationPipelineCancellationReleasesOnlyOwnCandidates persists cancellation without touching shared work.
func TestSharedObservationPipelineCancellationReleasesOnlyOwnCandidates(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.SetStartTime(time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC))
	env.RegisterActivity(&visionactivity.Activities{})
	env.RegisterActivity(&discoveryactivity.Activities{})
	in, c, evidence, binding := observationWorkflowFixture(t)
	env.OnActivity("ObserveClip", mock.Anything, mock.Anything).Return(
		visionactivity.ObserveClipOutput{Binding: &binding, NotBefore: env.Now().Add(time.Hour)}, nil).Once()
	// The primary placement committed but its acknowledgement was lost; only
	// the follower remains pending in storage when cancellation reaches us.
	follower := evidence
	follower.TweetURL += "2"
	durable := map[string]discoveryactivity.CandidateOutcome{evidence.TweetURL: discoveryactivity.OutcomePromoted, follower.TweetURL: ""}
	env.OnActivity("UpsertCandidateOutcome", mock.Anything, mock.Anything).Return(
		func(_ context.Context, input discoveryactivity.UpsertCandidateOutcomeInput) error {
			require.Equal(t, evidence.EventID, input.Evidence.EventID)
			require.Equal(t, discoveryactivity.OutcomeFailed, input.Outcome)
			require.Equal(t, "canceled", input.RejectReason)
			require.True(t, input.OnlyIfPending)
			if !input.OnlyIfPending || durable[input.Evidence.TweetURL] == "" {
				durable[input.Evidence.TweetURL] = input.Outcome
			}
			return nil
		}).Twice()
	env.RegisterDelayedCallback(env.CancelWorkflow, time.Second)
	env.ExecuteWorkflow(func(ctx sdkworkflow.Context) error {
		p := observationTestPipeline(ctx, in, c, evidence, &binding.Policy)
		p.candidates[follower.TweetURL] = candidateOwnership{evidence: follower, state: ddiscovery.CandidateInFlight}
		p.fireVision(c)
		p.finishSearch(nil)
		err := p.run()
		if temporal.IsCanceledError(err) {
			require.NoError(t, p.cancelObservationCandidates())
			require.Equal(t, ddiscovery.CandidateTerminal, p.candidates[c.tweetURL].state)
			require.Nil(t, p.candidates[c.tweetURL].observationBinding)
		}
		return err
	})
	require.Error(t, env.GetWorkflowError())
	require.Equal(t, discoveryactivity.OutcomePromoted, durable[evidence.TweetURL], "lost placement acknowledgement must not erase committed credit")
	require.Equal(t, discoveryactivity.OutcomeFailed, durable[follower.TweetURL])
	env.AssertNotCalled(t, "ReadClipObservation", mock.Anything, mock.Anything)
	env.AssertExpectations(t)
}

// TestSharedObservationWorkflowVersionAndPinnedRecovery guards the real entrypoint's command and policy boundaries.
func TestSharedObservationWorkflowVersionAndPinnedRecovery(t *testing.T) {
	for _, mode := range []string{"legacy", "disabled", "replacement"} {
		t.Run(mode, func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			env := suite.NewTestWorkflowEnvironment()
			env.RegisterWorkflow(EventWorkflow)
			env.RegisterActivity(&discoveryactivity.Activities{})
			env.RegisterActivity(&visionactivity.Activities{})
			env.RegisterActivity(&videoactivity.PersistActivities{})
			env.RegisterActivity(&livefeedactivity.Activities{})
			in, _, evidence, binding := observationWorkflowFixture(t)
			version := sdkworkflow.Version(1)
			if mode == "legacy" {
				version = sdkworkflow.DefaultVersion
			}
			env.OnGetVersion(sharedVisionObservationChangeID, sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).Return(version).Once()
			cfg := discoveryactivity.GetDiscoveryConfigOutput{MaxAttempts: 1, MaxUnavailableAttempts: 1,
				AttemptSpacing: time.Minute, MaxAgeMinutes: 3, QueryTimeout: time.Minute}
			if mode == "legacy" {
				cfg.ObservationPolicy = &binding.Policy
			}
			// A disabled current setting must still recover a prior enabled policy.
			env.OnActivity("GetDiscoveryConfig", mock.Anything, mock.Anything).Return(cfg, nil).Once()
			env.OnActivity("FetchTeamAliases", mock.Anything, mock.Anything).Return(discoveryactivity.FetchTeamAliasesOutput{CanonicalName: "Team"}, nil).Once()
			env.OnActivity("LoadEventAssets", mock.Anything, mock.Anything).Return(videoactivity.LoadEventAssetsOutput{}, nil).Once()
			env.OnActivity("LoadEventRecoveryState", mock.Anything, mock.Anything).Return(
				func(_ context.Context, input discoveryactivity.LoadEventRecoveryStateInput) (discoveryactivity.LoadEventRecoveryStateOutput, error) {
					require.Equal(t, mode != "legacy", input.LoadObservationState)
					require.Nil(t, input.ObservationPolicy)
					out := discoveryactivity.LoadEventRecoveryStateOutput{AttemptsCompleted: 1,
						Window: &twittercontract.SearchWindow{EarliestTweetAt: time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)}}
					if mode == "replacement" {
						out.ObservationPolicy = &binding.Policy
						out.Candidates = []discoveryactivity.RecoveryCandidate{{Evidence: evidence,
							State: ddiscovery.CandidateObserved, Pending: true, TweetURL: evidence.TweetURL, ObservationBinding: &binding}}
					}
					return out, nil
				}).Once()
			if mode == "replacement" {
				env.OnActivity("ReadClipObservation", mock.Anything, mock.Anything).Return(
					func(_ context.Context, input visionactivity.ObserveClipInput) (visionactivity.ObserveClipOutput, error) {
						require.Equal(t, &binding, input.Binding)
						require.Equal(t, binding.Policy, input.Policy)
						return visionactivity.ObserveClipOutput{Validation: &visionactivity.ValidateClipOutput{Outcome: "rejected", Reason: "not soccer"}}, nil
					}).Once()
				env.OnActivity("UpsertCandidateOutcome", mock.Anything, mock.Anything).Return(nil).Once()
				env.OnActivity("DeleteStaging", mock.Anything, mock.Anything).Return(nil).Once()
			}
			env.OnActivity("MarkDownstreamComplete", mock.Anything, mock.Anything).Return(discoveryactivity.MarkDownstreamCompleteOutput{RowsUpdated: 1}, nil).Once()
			env.OnActivity("PublishEventUpdate", mock.Anything, mock.Anything).Return(nil).Once()
			env.ExecuteWorkflow(EventWorkflow, in)
			require.NoError(t, env.GetWorkflowError())
			env.AssertNotCalled(t, "ObserveClip", mock.Anything, mock.Anything)
			env.AssertNotCalled(t, "ValidateClip", mock.Anything, mock.Anything)
			env.AssertNotCalled(t, "DownloadAndStage", mock.Anything, mock.Anything)
			env.AssertExpectations(t)
		})
	}
}
