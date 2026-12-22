// Event search routing keeps provider selection independent of query syntax.
package workflow

import (
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	ddiscovery "github.com/vedantadhobley/found-footy/internal/domain/discovery"
)

const twitterRouteChangeID = "ff-109-twitter-route-v1"

// validateRecoveredRoute rejects incomplete recovery results before dispatch,
// including a response from a worker that ignored the new activity input.
func validateRecoveredRoute(state discoveryactivity.LoadEventRecoveryStateOutput) error {
	route := state.TwitterRoute
	if route == nil {
		return fmt.Errorf("missing recovered Twitter route")
	}
	if err := route.Validate(); err != nil {
		return err
	}
	if state.SuppressDiscovery && route.Mode != discoverycontract.TwitterDisabled {
		return fmt.Errorf("candidate-only operation cannot search")
	}
	if route.Mode != discoverycontract.TwitterAPI {
		if state.TwitterLive != nil || state.TwitterLivePolicy != nil || state.TwitterAPI != nil ||
			state.ReplaySearchSource != discoverycontract.ReplaySearchSourceConfigured {
			return fmt.Errorf("non-API Twitter route conflicts with API evidence")
		}
		return nil
	}
	// Legacy v1 and prepared overrides have only ever supported TwitterAPI.io.
	provider := discoverycontract.TwitterProviderIO
	if state.TwitterLivePolicy != nil {
		provider = state.TwitterLivePolicy.Provider.Effective()
	}
	if state.TwitterLive != nil {
		provider = state.TwitterLive.Policy.Provider.Effective()
		if state.TwitterLivePolicy != nil && !state.TwitterLive.Policy.Equal(*state.TwitterLivePolicy) {
			return fmt.Errorf("recovered Twitter live policy changed")
		}
	}
	if route.Provider != provider || ((state.TwitterLive != nil || state.TwitterLivePolicy != nil) &&
		(state.TwitterAPI != nil || state.ReplaySearchSource != discoverycontract.ReplaySearchSourceConfigured)) {
		return fmt.Errorf("pinned Twitter route conflicts with recovered API policy")
	}
	return nil
}

// eventTwitterQuery retains the broad browser query. API-native filters and
// cursor-bound query restoration belong exclusively to the API producer.
func eventTwitterQuery(ctx workflow.Context, in EventWorkflowInput) (string, string, error) {
	log := workflow.GetLogger(ctx)
	fetchCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: discoveryPGShortActivityTTL,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval: time.Second, BackoffCoefficient: 2, MaximumAttempts: discoveryPGRetryAttempts,
		},
	})
	var aliases discoveryactivity.FetchTeamAliasesOutput
	if err := workflow.ExecuteActivity(fetchCtx, (*discoveryactivity.Activities).FetchTeamAliases,
		discoveryactivity.FetchTeamAliasesInput{TeamID: in.TeamID},
	).Get(fetchCtx, &aliases); err != nil {
		if temporal.IsCanceledError(err) {
			return "", "", err
		}
		log.Warn("FetchTeamAliases failed — falling back to TeamName only", "team_id", in.TeamID, "err", err)
	}
	canonical := aliases.CanonicalName
	if canonical == "" {
		canonical = in.TeamName
	}
	// Historical Wikidata aliases crowded out relevant clips. Keep only the
	// canonical name and locally derived tokens (2026-08-16 decision).
	query, err := ddiscovery.Build(in.PlayerName, canonical, nil)
	if err != nil {
		log.Warn("query builder rejected input", "err", err, "player", in.PlayerName, "canonical", canonical)
		return canonical, "", nil
	}
	return canonical, query, nil
}
