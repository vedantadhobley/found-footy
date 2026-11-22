// ESPN discovery is an independent producer into EventWorkflow's existing pipeline.
package workflow

import (
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/observability/vocabulary"
)

// discoverESPN launches candidates before awaiting their durable observation,
// checkpoints only after observation succeeds, and leaves X progress untouched.
// Empty catalogs and unavailable reads use a bounded source-local poll budget.
func (p *pipeline) discoverESPN(ctx workflow.Context, cfg discoveryactivity.GetDiscoveryConfigOutput, completed int, seen map[string]struct{}, out *EventWorkflowOutput) error {
	if !p.preHashMD5Claim || !p.durableCandidates {
		return fmt.Errorf("ESPN discovery requires durable direct candidate intake")
	}
	readCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 25 * time.Second,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 1},
	})
	storeCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: discoveryPGShortActivityTTL,
		RetryPolicy:         &temporal.RetryPolicy{InitialInterval: time.Second, BackoffCoefficient: 2, MaximumAttempts: discoveryPGRetryAttempts},
	})
	for attempt := completed + 1; attempt <= cfg.MaxAttempts; attempt++ {
		startedAt := workflow.Now(ctx)
		var found discoveryactivity.SearchESPNOutput
		err := workflow.ExecuteActivity(readCtx, (*discoveryactivity.ESPNActivities).SearchESPN,
			discoveryactivity.SearchESPNInput{EventID: p.in.EventID, FixtureID: p.in.FixtureID, Attempt: attempt}).Get(readCtx, &found)
		if temporal.IsCanceledError(err) {
			return err
		}
		state := "available"
		if err != nil {
			state = "unavailable"
			p.log.Warn("ESPN media catalog unavailable", "event_id", p.in.EventID, "fixture_id", p.in.FixtureID, "attempt", attempt, "error", err)
		} else {
			var stores []workflow.Future
			for _, evidence := range found.Candidates {
				if evidence.Reference == nil || evidence.Reference.Source != discoverycontract.CandidateSourceESPN || evidence.Reference.Validate(evidence.TweetURL) != nil ||
					evidence.EventID != p.in.EventID || evidence.FixtureID != p.in.FixtureID || evidence.SearchAttempt != attempt {
					return fmt.Errorf("invalid ESPN candidate evidence")
				}
				if _, duplicate := seen[evidence.TweetURL]; duplicate {
					continue
				}
				seen[evidence.TweetURL] = struct{}{}
				out.CandidatesFound++
				p.spawnCandidate(ctx, evidence, false)
				stores = append(stores, workflow.ExecuteActivity(storeCtx, (*discoveryactivity.Activities).StoreCandidate, evidence))
			}
			for _, store := range stores {
				if err := store.Get(storeCtx, nil); err != nil {
					return err
				}
			}
		}
		emitWorkflowMeasurement(p.log, vocabulary.ActionEventSearchMeasured, "event media source poll measured",
			"source", "espn", "event_id", p.in.EventID, "fixture_id", p.in.FixtureID, "attempt", attempt,
			"outcome", state, "candidates_returned", len(found.Candidates), "duration_ms", elapsedMilliseconds(startedAt, workflow.Now(ctx)),
			"context_bound", found.Stats.ContextBound, "clips_seen", found.Stats.ClipsSeen, "policy_skipped", found.Stats.PolicySkipped)
		if err := workflow.ExecuteActivity(storeCtx, (*discoveryactivity.ESPNActivities).RecordESPNProgress,
			discoveryactivity.RecordESPNProgressInput{EventID: p.in.EventID, WorkflowID: workflow.GetInfo(ctx).WorkflowExecution.ID, PollsCompleted: attempt, State: state, Stats: found.Stats}).Get(storeCtx, nil); err != nil {
			return err
		}
		if attempt < cfg.MaxAttempts {
			if err := workflow.Sleep(ctx, cfg.AttemptSpacing); err != nil {
				return err
			}
		}
	}
	return nil
}
