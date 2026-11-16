// Native publication regressions classify acknowledged projections and repair stale in-flight updates without extra public contracts.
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

	feedactivity "github.com/vedantadhobley/found-footy/internal/activity/footballfeed"
	livefeedactivity "github.com/vedantadhobley/found-footy/internal/activity/livefeed"
	"github.com/vedantadhobley/found-footy/internal/contract/fixturepresentation"
	feedcontract "github.com/vedantadhobley/found-footy/internal/contract/footballfeed"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// footballPublicationStep separates accepting current state from retrying an already accepted terminal obligation.
type footballPublicationStep struct {
	Publication *feedcontract.Publication
	Stop        bool
	Wait        time.Duration
	Await       bool
	Retry       bool
}

// footballPublicationInput supplies deterministic projection sequences to the workflow harness.
type footballPublicationInput struct {
	Authority football.SourceAuthority
	Steps     []footballPublicationStep
}

// footballPublicationOutput records settlement after each step and after the final in-flight drain.
type footballPublicationOutput struct {
	Checkpoints []bool
	Settled     bool
	Elapsed     time.Duration
}

// footballPublicationScenario drives one publisher without starting readers, discovery, or canonical reconciliation.
func footballPublicationScenario(ctx sdkworkflow.Context, in footballPublicationInput) (footballPublicationOutput, error) {
	ctx = sdkworkflow.WithActivityOptions(ctx, sdkworkflow.ActivityOptions{
		StartToCloseTimeout: 2 * time.Minute, RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 1}})
	started := sdkworkflow.Now(ctx)
	effects := newFootballFeedEffects(ctx, in.Authority)
	defer effects.Close()
	var out footballPublicationOutput
	for _, step := range in.Steps {
		if step.Retry {
			effects.RetryPending()
		} else {
			effects.Accept(feedactivity.ReconcileFootballFeedOutput{Publication: step.Publication, Stop: step.Stop}, uuid.Nil)
		}
		if step.Wait > 0 {
			if err := sdkworkflow.Sleep(ctx, step.Wait); err != nil {
				return out, err
			}
		}
		if step.Await {
			for effects.publication != nil {
				selectFootballFeedEffects(ctx, effects)
			}
		}
		out.Checkpoints = append(out.Checkpoints, effects.Settled())
	}
	for effects.publication != nil {
		selectFootballFeedEffects(ctx, effects)
	}
	out.Settled, out.Elapsed = effects.Settled(), sdkworkflow.Now(ctx).Sub(started)
	return out, nil
}

// publicationProjection supplies distinct pointer instances with equal semantic clock values.
func publicationProjection(hash string, minute int, short string) *feedcontract.Publication {
	p := fixturepresentation.Projection{PresentationState: fixturepresentation.StatePlaying,
		Clock: fixturepresentation.Clock{Minute: &minute}, Status: fixturepresentation.Status{Short: short, Long: short},
		Display: fixturepresentation.DisplayClock}
	if short == "HT" {
		p.Display = fixturepresentation.DisplayStatus
	}
	return &feedcontract.Publication{StructuralHash: hash, Presentation: p}
}

// publicationEnvironment reuses the real existing publisher activity boundary with test-owned acknowledgements.
func publicationEnvironment(t *testing.T) (*testsuite.TestWorkflowEnvironment, footballPublicationInput) {
	t.Helper()
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterWorkflow(footballPublicationScenario)
	env.RegisterActivity(&livefeedactivity.Activities{})
	return env, footballPublicationInput{Authority: football.SourceAuthority{
		FixtureBinding: football.FixtureBinding{FixtureID: 9711, Match: football.MatchRef{Source: football.SourceESPN, ID: "401915306"}}, Epoch: 1}}
}

// requirePublicationResult checks the finite workflow drain before inspecting typed results.
func requirePublicationResult(t *testing.T, env *testsuite.TestWorkflowEnvironment) footballPublicationOutput {
	t.Helper()
	require.NoError(t, env.GetWorkflowError())
	var output footballPublicationOutput
	require.NoError(t, env.GetWorkflowResult(&output))
	env.AssertExpectations(t)
	return output
}

// TestFootballFeedPublicationClassifiesCurrentProjection keeps clock/halftime inline and unchanged safety reads quiet.
func TestFootballFeedPublicationClassifiesCurrentProjection(t *testing.T) {
	env, in := publicationEnvironment(t)
	in.Steps = []footballPublicationStep{
		{Publication: publicationProjection("score-and-events-a", 44, "1H"), Await: true},
		{Publication: publicationProjection("score-and-events-a", 45, "1H"), Await: true},
		{Publication: publicationProjection("score-and-events-a", 45, "HT"), Await: true},
		{Publication: publicationProjection("score-and-events-a", 45, "HT"), Await: true},
		{Publication: publicationProjection("score-and-events-b", 45, "HT"), Await: true},
		{Publication: publicationProjection("score-and-events-b", 45, "HT"), Await: true},
	}
	var requests []livefeedactivity.FixtureBatchInput
	env.OnActivity("PublishFixtureBatch", mock.Anything, mock.Anything).Return(func(_ context.Context, input livefeedactivity.FixtureBatchInput) error {
		requests = append(requests, input)
		return nil
	}).Times(4)
	env.ExecuteWorkflow(footballPublicationScenario, in)
	out := requirePublicationResult(t, env)
	require.True(t, out.Settled)
	require.Len(t, requests, 4)
	require.Equal(t, []int64{in.Authority.FixtureID}, requests[0].UpdateIDs)
	require.Empty(t, requests[0].Statuses)
	for index, step := range []int{1, 2} {
		require.Empty(t, requests[index+1].UpdateIDs)
		require.Len(t, requests[index+1].Statuses, 1)
		require.Equal(t, in.Authority.FixtureID, requests[index+1].Statuses[0].FixtureID)
		require.True(t, requests[index+1].Statuses[0].Equal(in.Steps[step].Publication.Presentation))
	}
	require.Equal(t, []int64{in.Authority.FixtureID}, requests[3].UpdateIDs)
	require.Empty(t, requests[3].Statuses)
}

// TestFootballFeedPublicationInflightRollback repairs A after a successful in-flight B, even when desired returned to acknowledged A.
func TestFootballFeedPublicationInflightRollback(t *testing.T) {
	for _, structural := range []bool{false, true} {
		name := "status"
		if structural {
			name = "structural"
		}
		t.Run(name, func(t *testing.T) {
			env, in := publicationEnvironment(t)
			a, b := publicationProjection("a", 61, "2H"), publicationProjection("a", 62, "2H")
			if structural {
				b.StructuralHash = "b"
			}
			in.Steps = []footballPublicationStep{{Publication: a, Await: true},
				{Publication: b, Wait: time.Second}, {Publication: a, Wait: time.Second}}
			var requests []livefeedactivity.FixtureBatchInput
			capture := func(_ context.Context, input livefeedactivity.FixtureBatchInput) error {
				requests = append(requests, input)
				return nil
			}
			env.OnActivity("PublishFixtureBatch", mock.Anything, mock.Anything).Return(capture).Once()
			env.OnActivity("PublishFixtureBatch", mock.Anything, mock.Anything).After(10 * time.Second).Return(capture).Once()
			env.OnActivity("PublishFixtureBatch", mock.Anything, mock.Anything).Return(capture).Once()
			env.ExecuteWorkflow(footballPublicationScenario, in)
			out := requirePublicationResult(t, env)
			require.True(t, out.Settled)
			require.False(t, out.Checkpoints[2], "a matching old acknowledgement cannot settle while B is in flight")
			require.Len(t, requests, 3)
			for index := 1; index <= 2; index++ {
				if structural {
					require.Equal(t, []int64{in.Authority.FixtureID}, requests[index].UpdateIDs)
				} else {
					require.Len(t, requests[index].Statuses, 1)
					require.True(t, requests[index].Statuses[0].Equal([]*feedcontract.Publication{b, a}[index-1].Presentation))
				}
			}
		})
	}
}

// TestFootballFeedPublicationFailureForcesFullRetry invalidates acknowledgement certainty after a potentially delivered status attempt.
func TestFootballFeedPublicationFailureForcesFullRetry(t *testing.T) {
	env, in := publicationEnvironment(t)
	a, b := publicationProjection("a", 61, "2H"), publicationProjection("a", 62, "2H")
	in.Steps = []footballPublicationStep{{Publication: a, Await: true},
		{Publication: b, Wait: time.Second}, {Publication: a, Await: true}, {Retry: true, Await: true}}
	var requests []livefeedactivity.FixtureBatchInput
	env.OnActivity("PublishFixtureBatch", mock.Anything, mock.Anything).Return(func(_ context.Context, input livefeedactivity.FixtureBatchInput) error {
		requests = append(requests, input)
		return nil
	}).Once()
	env.OnActivity("PublishFixtureBatch", mock.Anything, mock.Anything).After(10 * time.Second).Return(func(_ context.Context, input livefeedactivity.FixtureBatchInput) error {
		requests = append(requests, input)
		return errors.New("publication acknowledgement lost")
	}).Once()
	env.OnActivity("PublishFixtureBatch", mock.Anything, mock.Anything).Return(func(_ context.Context, input livefeedactivity.FixtureBatchInput) error {
		requests = append(requests, input)
		return nil
	}).Once()
	env.ExecuteWorkflow(footballPublicationScenario, in)
	out := requirePublicationResult(t, env)
	require.False(t, out.Checkpoints[2])
	require.True(t, out.Settled)
	require.Len(t, requests, 3)
	require.Len(t, requests[1].Statuses, 1)
	require.Equal(t, []int64{in.Authority.FixtureID}, requests[2].UpdateIDs)
	require.Empty(t, requests[2].Statuses, "retry must force a full refetch even when desired equals old acknowledged A")
}

// TestFootballFeedPublicationTerminalDrainAwaitsAcknowledgement prevents a slow final publication from being canceled as settled.
func TestFootballFeedPublicationTerminalDrainAwaitsAcknowledgement(t *testing.T) {
	env, in := publicationEnvironment(t)
	in.Steps = []footballPublicationStep{{Publication: publicationProjection("terminal", 90, "FT"), Stop: true, Wait: 30 * time.Second},
		{Retry: true, Await: true}}
	env.OnActivity("PublishFixtureBatch", mock.Anything, mock.Anything).After(time.Minute).Return(nil).Once()
	env.ExecuteWorkflow(footballPublicationScenario, in)
	out := requirePublicationResult(t, env)
	require.False(t, out.Checkpoints[0])
	require.True(t, out.Settled)
	require.Equal(t, time.Minute, out.Elapsed)
}
