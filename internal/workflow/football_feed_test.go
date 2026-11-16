// Native owner regressions exercise exact deadlines, missed signals, durable recovery and cancellation with Temporal's virtual clock.
package workflow

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	sdkworkflow "go.temporal.io/sdk/workflow"

	fleetactivity "github.com/vedantadhobley/found-footy/internal/activity/fleet"
	feedactivity "github.com/vedantadhobley/found-footy/internal/activity/footballfeed"
	livefeedactivity "github.com/vedantadhobley/found-footy/internal/activity/livefeed"
	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	feedcontract "github.com/vedantadhobley/found-footy/internal/contract/footballfeed"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// footballOwnerTestEnv registers existing activity names but never opens adapters.
func footballOwnerTestEnv(t *testing.T) (*testsuite.TestWorkflowEnvironment, FootballFeedWorkflowInput) {
	t.Helper()
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	in := FootballFeedWorkflowInput{Authority: football.SourceAuthority{FixtureBinding: football.FixtureBinding{
		FixtureID: 41, Match: football.MatchRef{Source: football.SourceESPN, ID: "native-match"}}, Epoch: 1}, League: "esp.1"}
	env.SetStartWorkflowOptions(client.StartWorkflowOptions{ID: feedcontract.FeedWorkflowID(in.Authority), TaskQueue: "owner-test"})
	env.RegisterWorkflow(FootballFeedWorkflow)
	env.RegisterActivity(&feedactivity.ReaderActivities{})
	env.RegisterActivity(&feedactivity.ReconcileActivities{})
	env.RegisterActivity(&fleetactivity.Activities{})
	env.RegisterActivity(&videoactivity.PersistActivities{})
	env.RegisterActivity(&livefeedactivity.Activities{})
	env.OnActivity("PublishFixtureBatch", mock.Anything, mock.Anything).Return(nil).Maybe()
	env.OnActivity("ProvisionFirefox", mock.Anything, mock.Anything).Return(fleetactivity.ProvisionFirefoxOutput{}, nil).Maybe()
	env.OnActivity("ReleaseFirefox", mock.Anything, mock.Anything).Return(nil).Maybe()
	env.OnActivity("DestroyEvent", mock.Anything, mock.Anything).Return(nil).Maybe()
	env.OnRequestCancelExternalWorkflow(mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	return env, in
}

// ownerReadyState correlates the activity's current session without fabricating a provider snapshot.
func ownerReadyState(in feedactivity.ReconcileFootballFeedInput) feedactivity.ReconcileFootballFeedOutput {
	return feedactivity.ReconcileFootballFeedOutput{Ready: true,
		Fence: football.SourceFence{Authority: in.Authority, SessionID: in.SessionID, Generation: 1}, Ordinal: 1}
}

// TestFootballOwnerExactDeadlineAndLostSignal proves the safety reread does not
// round a sixty-one-second deadline to the next thirty-second safety tick.
func TestFootballOwnerExactDeadlineAndLostSignal(t *testing.T) {
	env, in := footballOwnerTestEnv(t)
	start := env.Now()
	goal := uuid.New()
	var discovered []time.Time
	env.OnActivity("ReadFootballFeed", mock.Anything, mock.Anything).
		Return(feedactivity.ReadFootballFeedOutput{}, nil).After(4 * time.Hour)
	env.OnActivity("ReconcileFootballFeed", mock.Anything, mock.Anything).
		Return(func(_ context.Context, input feedactivity.ReconcileFootballFeedInput) (feedactivity.ReconcileFootballFeedOutput, error) {
			out := ownerReadyState(input)
			elapsed := env.Now().Sub(start)
			switch {
			case elapsed >= 91*time.Second:
				out.Stop, out.Ready = true, false
			case elapsed >= 61*time.Second:
				out.DiscoverEventIDs = []uuid.UUID{goal}
			default:
				deadline := start.Add(61 * time.Second)
				out.Pending, out.NextDeadline = true, &deadline
			}
			return out, nil
		})
	env.OnActivity("EnsureFootballEventDiscovery", mock.Anything, mock.Anything).
		Return(func(context.Context, feedactivity.EnsureFootballEventDiscoveryInput) (feedactivity.EnsureFootballEventDiscoveryOutput, error) {
			discovered = append(discovered, env.Now())
			return feedactivity.EnsureFootballEventDiscoveryOutput{Started: true}, nil
		})
	env.ExecuteWorkflow(FootballFeedWorkflow, in)
	require.NoError(t, env.GetWorkflowError())
	require.NotEmpty(t, discovered)
	require.Equal(t, start.Add(61*time.Second), discovered[0])
	require.Equal(t, start.Add(91*time.Second), env.Now())
}

// TestFootballOwnerSignalsRespectSession makes stale hints harmless and new evidence immediate.
func TestFootballOwnerSignalsRespectSession(t *testing.T) {
	env, in := footballOwnerTestEnv(t)
	start := env.Now()
	var lock sync.Mutex
	var token uuid.UUID
	var reads []time.Time
	env.SetOnActivityStartedListener(func(info *activity.Info, _ context.Context, args converter.EncodedValues) {
		if info.ActivityType.Name == "ReadFootballFeed" {
			var input feedactivity.ReadFootballFeedInput
			require.NoError(t, args.Get(&input))
			lock.Lock()
			token = input.SessionID
			lock.Unlock()
			require.Equal(t, feedcontract.ReaderTaskQueue("owner-test"), info.TaskQueue)
			require.Equal(t, 30*time.Second, info.HeartbeatTimeout)
		}
	})
	env.OnActivity("ReadFootballFeed", mock.Anything, mock.Anything).
		Return(feedactivity.ReadFootballFeedOutput{}, nil).After(time.Hour)
	env.OnActivity("ReconcileFootballFeed", mock.Anything, mock.Anything).
		Return(func(_ context.Context, input feedactivity.ReconcileFootballFeedInput) (feedactivity.ReconcileFootballFeedOutput, error) {
			reads = append(reads, env.Now())
			out := ownerReadyState(input)
			out.Ordinal = 2
			out.Stop = env.Now().Sub(start) >= 10*time.Second
			return out, nil
		})
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(feedcontract.ChangedSignal, feedcontract.Wake{SessionID: uuid.New(), Ordinal: 99})
	}, 5*time.Second)
	env.RegisterDelayedCallback(func() {
		lock.Lock()
		id := token
		lock.Unlock()
		env.SignalWorkflow(feedcontract.ChangedSignal, feedcontract.Wake{SessionID: id, Ordinal: 3})
	}, 10*time.Second)
	env.ExecuteWorkflow(FootballFeedWorkflow, in)
	require.NoError(t, env.GetWorkflowError())
	require.Equal(t, []time.Time{start, start.Add(10 * time.Second)}, reads)
}

// TestFootballOwnerDurableRecoveryUsesExactDeadline keeps long waits in Temporal and gives every physical reader a fresh token.
func TestFootballOwnerDurableRecoveryUsesExactDeadline(t *testing.T) {
	env, in := footballOwnerTestEnv(t)
	start := env.Now()
	deadline := start.Add(10 * time.Minute)
	var starts []time.Time
	var tokens []uuid.UUID
	env.OnActivity("ReadFootballFeed", mock.Anything, mock.Anything).
		Return(func(_ context.Context, input feedactivity.ReadFootballFeedInput) (feedactivity.ReadFootballFeedOutput, error) {
			starts = append(starts, env.Now())
			tokens = append(tokens, input.SessionID)
			if len(starts) == 1 {
				return feedactivity.ReadFootballFeedOutput{RetryNotBefore: &deadline, Failure: football.SourceFailureRateLimited}, nil
			}
			return feedactivity.ReadFootballFeedOutput{Stop: true}, nil
		})
	env.OnActivity("ReconcileFootballFeed", mock.Anything, mock.Anything).
		Return(feedactivity.ReconcileFootballFeedOutput{RetryNotBefore: &deadline}, nil)
	env.ExecuteWorkflow(FootballFeedWorkflow, in)
	require.NoError(t, env.GetWorkflowError())
	require.Equal(t, []time.Time{start, deadline}, starts)
	require.NotEqual(t, tokens[0], tokens[1])
}

// TestFootballOwnerExpiredHoldCannotBypassErrorBackoff pins the catch-up/storage-failure case after an old hold expired.
func TestFootballOwnerExpiredHoldCannotBypassErrorBackoff(t *testing.T) {
	env, in := footballOwnerTestEnv(t)
	start := env.Now()
	expired := start.Add(-time.Minute)
	var starts []time.Time
	env.OnActivity("ReadFootballFeed", mock.Anything, mock.Anything).
		Return(func(context.Context, feedactivity.ReadFootballFeedInput) (feedactivity.ReadFootballFeedOutput, error) {
			starts = append(starts, env.Now())
			if len(starts) == 1 {
				return feedactivity.ReadFootballFeedOutput{RetryNotBefore: &expired}, errors.New("storage failed before ready")
			}
			return feedactivity.ReadFootballFeedOutput{Stop: true}, nil
		})
	env.OnActivity("ReconcileFootballFeed", mock.Anything, mock.Anything).
		Return(feedactivity.ReconcileFootballFeedOutput{RetryNotBefore: &expired}, nil)
	env.ExecuteWorkflow(FootballFeedWorkflow, in)
	require.NoError(t, env.GetWorkflowError())
	require.Len(t, starts, 2)
	require.GreaterOrEqual(t, starts[1].Sub(starts[0]), 5*time.Second)
}

// TestFootballOwnerRefusalAndInvalidIdentity do not turn terminal source or contract failures into automatic reconnects.
func TestFootballOwnerRefusalAndInvalidIdentity(t *testing.T) {
	t.Run("refused", func(t *testing.T) {
		env, in := footballOwnerTestEnv(t)
		env.OnActivity("ReadFootballFeed", mock.Anything, mock.Anything).
			Return(feedactivity.ReadFootballFeedOutput{AccessRefused: true}, nil).Once()
		env.OnActivity("ReconcileFootballFeed", mock.Anything, mock.Anything).
			Return(feedactivity.ReconcileFootballFeedOutput{AccessRefused: true}, nil)
		env.ExecuteWorkflow(FootballFeedWorkflow, in)
		require.NoError(t, env.GetWorkflowError())
		var out FootballFeedWorkflowOutput
		require.NoError(t, env.GetWorkflowResult(&out))
		require.True(t, out.AccessRefused)
	})
	t.Run("invalid", func(t *testing.T) {
		env, in := footballOwnerTestEnv(t)
		in.Authority.Epoch++
		env.ExecuteWorkflow(FootballFeedWorkflow, in)
		require.Error(t, env.GetWorkflowError())
		var app *temporal.ApplicationError
		require.ErrorAs(t, env.GetWorkflowError(), &app)
		require.True(t, app.NonRetryable())
	})
}

// TestFootballOwnerHardHistoryBound also rotates pathological pending state or
// storage failure; a soft settled-only threshold must not grow history forever.
func TestFootballOwnerHardHistoryBound(t *testing.T) {
	for _, failing := range []bool{false, true} {
		name := "pending"
		if failing {
			name = "storage failure"
		}
		t.Run(name, func(t *testing.T) {
			env, in := footballOwnerTestEnv(t)
			calls := 0
			env.OnActivity("ReadFootballFeed", mock.Anything, mock.Anything).
				Return(feedactivity.ReadFootballFeedOutput{}, nil).After(12 * time.Hour).Maybe()
			env.OnActivity("ReconcileFootballFeed", mock.Anything, mock.Anything).
				Return(func(context.Context, feedactivity.ReconcileFootballFeedInput) (feedactivity.ReconcileFootballFeedOutput, error) {
					calls++
					if failing {
						return feedactivity.ReconcileFootballFeedOutput{}, errors.New("storage unavailable")
					}
					return feedactivity.ReconcileFootballFeedOutput{Pending: true}, nil
				})
			env.ExecuteWorkflow(FootballFeedWorkflow, in)
			var next *sdkworkflow.ContinueAsNewError
			require.ErrorAs(t, env.GetWorkflowError(), &next)
			require.GreaterOrEqual(t, calls, footballFeedHistoryCycles)
			require.LessOrEqual(t, calls, 3*footballFeedHardCycles)
		})
	}
}

// TestFootballOwnerRetryDelayIsBounded covers large valid canonical identities
// without signed-overflow jitter shortening the minimum retry delay.
func TestFootballOwnerRetryDelayIsBounded(t *testing.T) {
	in := football.SourceAuthority{FixtureBinding: football.FixtureBinding{FixtureID: 1<<63 - 1}, Epoch: 1<<63 - 1}
	for attempt := 0; attempt < 20; attempt++ {
		delay := footballFeedRetryDelay(in, attempt)
		require.GreaterOrEqual(t, delay, 5*time.Second)
		require.LessOrEqual(t, delay, 72*time.Second)
	}
}
