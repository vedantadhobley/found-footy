// Native fixture-owner starts retain canonical authority identity without joining the caller's workflow lifetime.
package temporal

import (
	"context"
	"errors"
	"fmt"
	"time"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"

	feedcontract "github.com/vedantadhobley/found-footy/internal/contract/footballfeed"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// footballFeedClient keeps SDK creation and network-free acceptance tests separate.
type footballFeedClient interface {
	StartWorkflow(context.Context, client.StartWorkflowOptions, string, ...interface{}) (client.WorkflowRun, error)
}

// FootballFeedStarter starts a detached owner, not a child of a short ingest run.
type FootballFeedStarter struct {
	client    footballFeedClient
	taskQueue string
}

// NewFootballFeedStarter binds owner starts to the general task queue without creating a provider client.
func NewFootballFeedStarter(starter footballFeedClient, taskQueue string) *FootballFeedStarter {
	return &FootballFeedStarter{client: starter, taskQueue: taskQueue}
}

// EnsureFootballFeed preserves one running owner per authority. Closed owners
// may restart with their same ID after a routing/eligibility change; no epoch,
// source refusal or recovery control is changed by this transport operation.
func (s *FootballFeedStarter) EnsureFootballFeed(ctx context.Context, target football.FeedTarget) error {
	if s == nil || s.client == nil || s.taskQueue == "" || !target.Authority.ValidBinding() || target.Authority.Epoch < 1 ||
		!football.ValidFeedRoute(target.Authority.Match, target.League) {
		return football.ErrSourceConflict
	}
	callCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err := s.client.StartWorkflow(callCtx, client.StartWorkflowOptions{
		ID:                                       feedcontract.FeedWorkflowID(target.Authority),
		TaskQueue:                                s.taskQueue,
		WorkflowIDReusePolicy:                    enumspb.WORKFLOW_ID_REUSE_POLICY_ALLOW_DUPLICATE,
		WorkflowExecutionErrorWhenAlreadyStarted: true,
	}, "FootballFeedWorkflow", target)
	var alreadyStarted *serviceerror.WorkflowExecutionAlreadyStarted
	if errors.As(err, &alreadyStarted) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("temporal: ensure football feed: %w", err)
	}
	return nil
}
