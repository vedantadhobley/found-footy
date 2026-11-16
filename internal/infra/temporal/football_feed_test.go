// Native owner-start regressions use a recording client and never contact Temporal.
package temporal

import (
	"context"
	"errors"
	"testing"
	"time"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// footballFeedStartFake records the detached execution contract without creating a run.
type footballFeedStartFake struct {
	options client.StartWorkflowOptions
	kind    string
	input   football.FeedTarget
	calls   int
	bounded bool
	err     error
}

// StartWorkflow captures only the public start request, never acquisition or database state.
func (f *footballFeedStartFake) StartWorkflow(ctx context.Context, options client.StartWorkflowOptions, kind string, args ...interface{}) (client.WorkflowRun, error) {
	f.calls++
	f.options, f.kind, f.input = options, kind, args[0].(football.FeedTarget)
	deadline, ok := ctx.Deadline()
	f.bounded = ok && time.Until(deadline) <= 10*time.Second
	return nil, f.err
}

// TestFootballFeedStarterRetainsAuthorityIdentity allows closed-owner restarts without duplicate live owners.
func TestFootballFeedStarterRetainsAuthorityIdentity(t *testing.T) {
	fake := &footballFeedStartFake{}
	target := football.FeedTarget{Authority: football.SourceAuthority{FixtureBinding: football.FixtureBinding{
		FixtureID: 41, Match: football.MatchRef{Source: football.SourceESPN, ID: "401905188"}}, Epoch: 7}, League: "fifa.friendly"}
	starter := NewFootballFeedStarter(fake, "native-test")
	require.NoError(t, starter.EnsureFootballFeed(context.Background(), target))
	require.Equal(t, "football-feed-41-7", fake.options.ID)
	require.Equal(t, "native-test", fake.options.TaskQueue)
	require.Equal(t, enumspb.WORKFLOW_ID_REUSE_POLICY_ALLOW_DUPLICATE, fake.options.WorkflowIDReusePolicy)
	require.True(t, fake.options.WorkflowExecutionErrorWhenAlreadyStarted)
	require.True(t, fake.bounded)
	require.Equal(t, "FootballFeedWorkflow", fake.kind)
	require.Equal(t, target, fake.input)
	fake.err = &serviceerror.WorkflowExecutionAlreadyStarted{}
	require.NoError(t, starter.EnsureFootballFeed(context.Background(), target))
	failure := errors.New("unavailable")
	fake.err = failure
	require.ErrorIs(t, starter.EnsureFootballFeed(context.Background(), target), failure)
	// Routing changes never allocate another authority or workflow identity.
	target.League = "fifa.world"
	fake.err = nil
	require.NoError(t, starter.EnsureFootballFeed(context.Background(), target))
	require.Equal(t, "football-feed-41-7", fake.options.ID)
	require.Equal(t, target, fake.input)
}

// TestFootballFeedStarterRejectsMissingContract prevents malformed IDs reaching the client.
func TestFootballFeedStarterRejectsMissingContract(t *testing.T) {
	fake := &footballFeedStartFake{}
	require.ErrorIs(t, NewFootballFeedStarter(fake, "native-test").EnsureFootballFeed(context.Background(), football.FeedTarget{}), football.ErrSourceConflict)
	require.Zero(t, fake.calls)
	require.ErrorIs(t, NewFootballFeedStarter(nil, "native-test").EnsureFootballFeed(context.Background(), football.FeedTarget{}), football.ErrSourceConflict)
}
