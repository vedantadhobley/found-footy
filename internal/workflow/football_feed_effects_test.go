// Native effect coordinator regressions prove deadline independence, acknowledged publication and retryable teardown.
package workflow

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	sdkworkflow "go.temporal.io/sdk/workflow"

	fleetactivity "github.com/vedantadhobley/found-footy/internal/activity/fleet"
	feedactivity "github.com/vedantadhobley/found-footy/internal/activity/footballfeed"
	livefeedactivity "github.com/vedantadhobley/found-footy/internal/activity/livefeed"
	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// footballFeedEffectsTestInput makes event identities external workflow input,
// not nondeterministic UUID generation inside a test workflow.
type footballFeedEffectsTestInput struct {
	Mode          string
	Authority     football.SourceAuthority
	SessionID     uuid.UUID
	First, Second uuid.UUID
}

// footballFeedEffectsTestOutput exposes settlement checkpoints and elapsed
// workflow time rather than relying on host sleeps or activity goroutine timing.
type footballFeedEffectsTestOutput struct {
	BlockedBeforeRetry bool
	Settled            bool
	Elapsed            time.Duration
}

// footballFeedEffectsScenario drives only the coordinator, leaving complete
// reader/owner lifecycle behavior to its separate workflow regressions.
func footballFeedEffectsScenario(ctx sdkworkflow.Context, in footballFeedEffectsTestInput) (footballFeedEffectsTestOutput, error) {
	ctx = sdkworkflow.WithActivityOptions(ctx, sdkworkflow.ActivityOptions{StartToCloseTimeout: 2 * time.Minute, RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 1}})
	started := sdkworkflow.Now(ctx)
	effects := newFootballFeedEffects(ctx, in.Authority)
	defer effects.Close()
	var out footballFeedEffectsTestOutput
	switch in.Mode {
	case "handoff", "withdraw", "withdraw pending", "removed", "retry warm":
		warm := feedactivity.ReconcileFootballFeedOutput{Ready: true, OwnedBrowser: true, WarmEventIDs: []uuid.UUID{in.First}}
		effects.Accept(warm, in.SessionID)
		if in.Mode == "withdraw pending" {
			if err := sdkworkflow.Sleep(ctx, time.Second); err != nil {
				return out, err
			}
		} else {
			for !effects.Settled() {
				selectFootballFeedEffects(ctx, effects)
			}
			effects.Accept(warm, in.SessionID)
			for !effects.Settled() {
				selectFootballFeedEffects(ctx, effects)
			}
		}
		next := feedactivity.ReconcileFootballFeedOutput{Ready: true, OwnedBrowser: true}
		switch in.Mode {
		case "handoff", "retry warm":
			next.DiscoverEventIDs = []uuid.UUID{in.First}
		case "removed":
			next.CleanupEventIDs = []uuid.UUID{in.First}
		}
		effects.Accept(next, in.SessionID)
		for !effects.Settled() {
			selectFootballFeedEffects(ctx, effects)
		}
		effects.Accept(feedactivity.ReconcileFootballFeedOutput{Stop: true, OwnedBrowser: true}, in.SessionID)
	case "warm":
		effects.Accept(feedactivity.ReconcileFootballFeedOutput{Ready: true, FleetEnabled: true, WarmEventIDs: []uuid.UUID{in.First}}, in.SessionID)
		if err := sdkworkflow.Sleep(ctx, time.Minute); err != nil {
			return out, err
		}
		effects.Accept(feedactivity.ReconcileFootballFeedOutput{Ready: true, FleetEnabled: true, DiscoverEventIDs: []uuid.UUID{in.First}}, in.SessionID)
		if err := sdkworkflow.Sleep(ctx, time.Second); err != nil {
			return out, err
		}
		effects.Accept(feedactivity.ReconcileFootballFeedOutput{Stop: true, FleetEnabled: true}, in.SessionID)
	case "publication":
		effects.Accept(feedactivity.ReconcileFootballFeedOutput{Stop: true}, in.SessionID)
		for effects.publication != nil {
			selectFootballFeedEffects(ctx, effects)
		}
		out.BlockedBeforeRetry = !effects.Settled()
		if err := sdkworkflow.Sleep(ctx, 30*time.Second); err != nil {
			return out, err
		}
		effects.RetryPending()
	case "slow terminal":
		effects.Accept(feedactivity.ReconcileFootballFeedOutput{Stop: true}, in.SessionID)
		if err := sdkworkflow.Sleep(ctx, 30*time.Second); err != nil {
			return out, err
		}
		effects.RetryPending()
	case "coalesce":
		for range 3 {
			effects.Accept(feedactivity.ReconcileFootballFeedOutput{Stop: true}, in.SessionID)
			if err := sdkworkflow.Sleep(ctx, time.Second); err != nil {
				return out, err
			}
		}
	case "deduplicate":
		state := feedactivity.ReconcileFootballFeedOutput{Ready: true, FleetEnabled: true, WarmEventIDs: []uuid.UUID{in.First}, DiscoverEventIDs: []uuid.UUID{in.First}}
		for range 3 {
			effects.Accept(state, in.SessionID)
			if err := sdkworkflow.Sleep(ctx, time.Second); err != nil {
				return out, err
			}
		}
		for !effects.Settled() {
			selectFootballFeedEffects(ctx, effects)
		}
		// Finished setup is not a permanent discovery latch. Canonical pending
		// work must continue through the shared spawner's stale-run checks.
		effects.Accept(feedactivity.ReconcileFootballFeedOutput{Ready: true, DiscoverEventIDs: []uuid.UUID{in.First}}, in.SessionID)
	case "cleanup", "cancel transient":
		effects.Accept(feedactivity.ReconcileFootballFeedOutput{Stop: true, FleetEnabled: true, CleanupEventIDs: []uuid.UUID{in.First, in.Second}}, in.SessionID)
		for len(effects.cleaning) > 0 || effects.publication != nil {
			selectFootballFeedEffects(ctx, effects)
		}
		out.BlockedBeforeRetry = !effects.Settled()
		// Failed cleanup remains required even if a later compact result no
		// longer repeats the old ID. Successful immutable removals stay done.
		effects.Accept(feedactivity.ReconcileFootballFeedOutput{Stop: true, FleetEnabled: true}, in.SessionID)
	case "cancel unknown":
		effects.Accept(feedactivity.ReconcileFootballFeedOutput{Stop: true, FleetEnabled: true, CleanupEventIDs: []uuid.UUID{in.First}}, in.SessionID)
	}
	for !effects.Settled() {
		selectFootballFeedEffects(ctx, effects)
	}
	out.Settled, out.Elapsed = true, sdkworkflow.Now(ctx).Sub(started)
	return out, nil
}

// selectFootballFeedEffects advances a finite in-flight test step without
// mixing effect readiness into source reconciliation flags.
func selectFootballFeedEffects(ctx sdkworkflow.Context, effects *footballFeedEffects) {
	effects.Poll()
	if len(effects.warming) == 0 && len(effects.withdrawing) == 0 && len(effects.discovering) == 0 && len(effects.cleaning) == 0 && effects.publication == nil {
		return
	}
	selector := sdkworkflow.NewSelector(ctx)
	effects.AddToSelector(selector)
	selector.Select(ctx)
	effects.Poll()
}

// newFootballFeedEffectsEnvironment registers only the existing activity
// boundaries; each test supplies explicit results, never real infrastructure.
func newFootballFeedEffectsEnvironment(t *testing.T) (*testsuite.TestWorkflowEnvironment, footballFeedEffectsTestInput) {
	t.Helper()
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterWorkflow(footballFeedEffectsScenario)
	env.RegisterActivity(&fleetactivity.Activities{})
	env.RegisterActivity(&feedactivity.ReconcileActivities{})
	env.RegisterActivity(&videoactivity.PersistActivities{})
	env.RegisterActivity(&livefeedactivity.Activities{})
	in := footballFeedEffectsTestInput{Authority: football.SourceAuthority{FixtureBinding: football.FixtureBinding{FixtureID: 1, Match: football.MatchRef{Source: football.SourceESPN, ID: "match"}}, Epoch: 1}, SessionID: uuid.New(), First: uuid.New(), Second: uuid.New()}
	return env, in
}

// TestFootballFeedEffectsOwnedWarmup verifies one successful provisional
// acquisition, independent discovery handoff and scoped withdrawal.
func TestFootballFeedEffectsOwnedWarmup(t *testing.T) {
	for _, mode := range []string{"handoff", "withdraw", "withdraw pending", "removed", "retry warm"} {
		t.Run(mode, func(t *testing.T) {
			env, in := newFootballFeedEffectsEnvironment(t)
			in.Mode = mode
			owner := "event-" + in.First.String()
			provision := fleetactivity.ProvisionFirefoxInput{EventID: in.First, WorkflowID: owner, Warmup: true}
			release := fleetactivity.ReleaseFirefoxInput{EventID: in.First, WorkflowID: owner, ContainerID: "warm-id"}
			env.OnActivity("PublishFixtureBatch", mock.Anything, mock.Anything).Return(nil)
			if mode == "retry warm" {
				env.OnActivity("ProvisionFirefox", mock.Anything, provision).Return(fleetactivity.ProvisionFirefoxOutput{}, errors.New("local failure")).Once()
			}
			warm := env.OnActivity("ProvisionFirefox", mock.Anything, provision).Return(fleetactivity.ProvisionFirefoxOutput{ContainerID: "warm-id"}, nil).Once()
			if mode == "withdraw pending" {
				warm.After(time.Minute)
				release.ContainerID = ""
			}
			if mode == "removed" {
				env.OnRequestCancelExternalWorkflow(mock.Anything, owner, "").Return(nil).Once()
				env.OnActivity("DestroyEvent", mock.Anything, videoactivity.DestroyEventInput{EventID: in.First}).Return(nil).Once()
			}
			if mode == "handoff" || mode == "retry warm" {
				env.OnActivity("EnsureFootballEventDiscovery", mock.Anything, mock.Anything).Return(feedactivity.EnsureFootballEventDiscoveryOutput{Started: true}, nil).Once()
			} else {
				env.OnActivity("ReleaseFirefox", mock.Anything, release).Return(nil).Once()
			}
			env.ExecuteWorkflow(footballFeedEffectsScenario, in)
			require.NoError(t, env.GetWorkflowError())
			if mode == "handoff" || mode == "retry warm" {
				env.AssertNumberOfCalls(t, "ReleaseFirefox", 0)
			}
			if mode != "removed" {
				env.AssertNumberOfCalls(t, "DestroyEvent", 0)
			}
			env.AssertExpectations(t)
		})
	}
}

// TestFootballFeedEffectsOlderWorkerIgnoresNewWarmup preserves commands when
// a previous workflow worker consumed the new activity result during rollout.
func TestFootballFeedEffectsOlderWorkerIgnoresNewWarmup(t *testing.T) {
	env, in := newFootballFeedEffectsEnvironment(t)
	in.Mode = "withdraw"
	env.OnGetVersion(footballFeedBrowserChangeID, sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).Return(sdkworkflow.DefaultVersion)
	env.OnActivity("PublishFixtureBatch", mock.Anything, mock.Anything).Return(nil)
	env.ExecuteWorkflow(footballFeedEffectsScenario, in)
	require.NoError(t, env.GetWorkflowError())
	env.AssertNumberOfCalls(t, "ProvisionFirefox", 0)
	env.AssertNumberOfCalls(t, "ReleaseFirefox", 0)
	env.AssertExpectations(t)
}

// TestFootballFeedEffectsSlowWarmDoesNotDelayDiscovery confirms that a second
// source state launches discovery at sixty seconds while warming is still busy.
func TestFootballFeedEffectsSlowWarmDoesNotDelayDiscovery(t *testing.T) {
	env, in := newFootballFeedEffectsEnvironment(t)
	in.Mode = "warm"
	started := env.Now()
	var discoveryAt time.Duration
	env.OnActivity("ProvisionFirefox", mock.Anything, mock.Anything).After(90*time.Second).Return(fleetactivity.ProvisionFirefoxOutput{}, nil).Once()
	env.OnActivity("EnsureFootballEventDiscovery", mock.Anything, mock.Anything).Return(func(context.Context, feedactivity.EnsureFootballEventDiscoveryInput) (feedactivity.EnsureFootballEventDiscoveryOutput, error) {
		discoveryAt = env.Now().Sub(started)
		return feedactivity.EnsureFootballEventDiscoveryOutput{Started: true}, nil
	}).Once()
	env.OnActivity("PublishFixtureBatch", mock.Anything, mock.Anything).Return(nil)
	env.ExecuteWorkflow(footballFeedEffectsScenario, in)
	require.NoError(t, env.GetWorkflowError())
	var out footballFeedEffectsTestOutput
	require.NoError(t, env.GetWorkflowResult(&out))
	require.Equal(t, time.Minute, discoveryAt)
	require.Less(t, out.Elapsed, 90*time.Second, "terminal stop cancels optional warmup instead of waiting for it")
	require.True(t, out.Settled)
	env.AssertExpectations(t)
}

// TestFootballFeedEffectsPublicationFailureBlocksTerminalSettlement requires a
// successful dirty-signal acknowledgement before the terminal owner can finish.
func TestFootballFeedEffectsPublicationFailureBlocksTerminalSettlement(t *testing.T) {
	env, in := newFootballFeedEffectsEnvironment(t)
	in.Mode = "publication"
	env.OnActivity("PublishFixtureBatch", mock.Anything, mock.Anything).Return(errors.New("publisher unavailable")).Once()
	env.OnActivity("PublishFixtureBatch", mock.Anything, mock.Anything).Return(nil).Once()
	env.ExecuteWorkflow(footballFeedEffectsScenario, in)
	require.NoError(t, env.GetWorkflowError())
	var out footballFeedEffectsTestOutput
	require.NoError(t, env.GetWorkflowResult(&out))
	require.True(t, out.BlockedBeforeRetry)
	require.True(t, out.Settled)
	env.AssertExpectations(t)
}

// TestFootballFeedEffectsTerminalRetryDoesNotExtendSlowPublication avoids an
// endless dirty-request backlog when publication exceeds the safety interval.
func TestFootballFeedEffectsTerminalRetryDoesNotExtendSlowPublication(t *testing.T) {
	env, in := newFootballFeedEffectsEnvironment(t)
	in.Mode = "slow terminal"
	env.OnActivity("PublishFixtureBatch", mock.Anything, mock.Anything).After(time.Minute).Return(nil).Once()
	env.ExecuteWorkflow(footballFeedEffectsScenario, in)
	require.NoError(t, env.GetWorkflowError())
	var out footballFeedEffectsTestOutput
	require.NoError(t, env.GetWorkflowResult(&out))
	require.True(t, out.Settled)
	require.Equal(t, time.Minute, out.Elapsed)
	env.AssertExpectations(t)
}

// TestFootballFeedEffectsCoalescesPublication preserves a queued terminal dirty
// request without starting duplicate publishers for every accepted state.
func TestFootballFeedEffectsCoalescesPublication(t *testing.T) {
	env, in := newFootballFeedEffectsEnvironment(t)
	in.Mode = "coalesce"
	env.OnActivity("PublishFixtureBatch", mock.Anything, mock.Anything).After(10 * time.Second).Return(nil).Twice()
	env.ExecuteWorkflow(footballFeedEffectsScenario, in)
	require.NoError(t, env.GetWorkflowError())
	var out footballFeedEffectsTestOutput
	require.NoError(t, env.GetWorkflowResult(&out))
	require.True(t, out.Settled)
	require.Equal(t, 20*time.Second, out.Elapsed)
	env.AssertExpectations(t)
}

// TestFootballFeedEffectsDeduplicatesOnlyInflightWork prevents duplicate setup
// attempts while retaining periodic recovery of a still-pending discovery row.
func TestFootballFeedEffectsDeduplicatesOnlyInflightWork(t *testing.T) {
	env, in := newFootballFeedEffectsEnvironment(t)
	in.Mode = "deduplicate"
	env.OnActivity("ProvisionFirefox", mock.Anything, mock.Anything).After(10*time.Second).Return(fleetactivity.ProvisionFirefoxOutput{}, nil).Once()
	env.OnActivity("EnsureFootballEventDiscovery", mock.Anything, mock.Anything).After(10*time.Second).Return(feedactivity.EnsureFootballEventDiscoveryOutput{Started: true}, nil).Twice()
	env.OnActivity("PublishFixtureBatch", mock.Anything, mock.Anything).Return(nil)
	env.ExecuteWorkflow(footballFeedEffectsScenario, in)
	require.NoError(t, env.GetWorkflowError())
	var out footballFeedEffectsTestOutput
	require.NoError(t, env.GetWorkflowResult(&out))
	require.True(t, out.Settled)
	env.AssertExpectations(t)
}

// TestFootballFeedEffectsCleanupFailureStillReleasesAndRunsOtherEvents isolates
// teardown per ID and retries only the failed obligation on the next state.
func TestFootballFeedEffectsCleanupFailureStillReleasesAndRunsOtherEvents(t *testing.T) {
	env, in := newFootballFeedEffectsEnvironment(t)
	in.Mode = "cleanup"
	env.OnRequestCancelExternalWorkflow(mock.Anything, mock.Anything, mock.Anything).Return(nil)
	env.OnActivity("DestroyEvent", mock.Anything, videoactivity.DestroyEventInput{EventID: in.First}).Return(errors.New("garage unavailable")).Once()
	env.OnActivity("DestroyEvent", mock.Anything, videoactivity.DestroyEventInput{EventID: in.First}).Return(nil).Once()
	env.OnActivity("DestroyEvent", mock.Anything, videoactivity.DestroyEventInput{EventID: in.Second}).Return(nil).Once()
	env.OnActivity("ReleaseFirefox", mock.Anything, fleetactivity.ReleaseFirefoxInput{EventID: in.First}).Return(nil).Twice()
	env.OnActivity("ReleaseFirefox", mock.Anything, fleetactivity.ReleaseFirefoxInput{EventID: in.Second}).Return(nil).Once()
	env.OnActivity("PublishFixtureBatch", mock.Anything, mock.Anything).Return(nil).Twice()
	env.ExecuteWorkflow(footballFeedEffectsScenario, in)
	require.NoError(t, env.GetWorkflowError())
	var out footballFeedEffectsTestOutput
	require.NoError(t, env.GetWorkflowResult(&out))
	require.True(t, out.BlockedBeforeRetry)
	require.True(t, out.Settled)
	env.AssertExpectations(t)
}

// TestFootballFeedEffectsExternalCancelClassification ignores completed/missing
// workflows but retains genuine cancellation-service failures for retry.
func TestFootballFeedEffectsExternalCancelClassification(t *testing.T) {
	for _, mode := range []string{"cancel unknown", "cancel transient"} {
		t.Run(mode, func(t *testing.T) {
			env, in := newFootballFeedEffectsEnvironment(t)
			in.Mode = mode
			if mode == "cancel unknown" {
				env.OnRequestCancelExternalWorkflow(mock.Anything, mock.Anything, mock.Anything).Return(&temporal.UnknownExternalWorkflowExecutionError{}).Once()
			} else {
				env.OnRequestCancelExternalWorkflow(mock.Anything, "event-"+in.First.String(), mock.Anything).Return(errors.New("temporal unavailable")).Once()
				env.OnRequestCancelExternalWorkflow(mock.Anything, mock.Anything, mock.Anything).Return(nil)
			}
			env.OnActivity("DestroyEvent", mock.Anything, mock.Anything).Return(nil)
			env.OnActivity("ReleaseFirefox", mock.Anything, mock.Anything).Return(nil)
			env.OnActivity("PublishFixtureBatch", mock.Anything, mock.Anything).Return(nil)
			env.ExecuteWorkflow(footballFeedEffectsScenario, in)
			require.NoError(t, env.GetWorkflowError())
			var out footballFeedEffectsTestOutput
			require.NoError(t, env.GetWorkflowResult(&out))
			require.Equal(t, mode == "cancel transient", out.BlockedBeforeRetry)
			require.True(t, out.Settled)
			env.AssertExpectations(t)
		})
	}
}
