// Native global controllers reuse fast database-only assurance and slow bounded source refresh without creating schedules.
package workflow

import (
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	fleetactivity "github.com/vedantadhobley/found-footy/internal/activity/fleet"
	ingestactivity "github.com/vedantadhobley/found-footy/internal/activity/footballingest"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// FootballFeedWatchdogInput has no provider or cadence override; the existing global schedule owns cadence at cutover.
type FootballFeedWatchdogInput struct{}

// FootballFeedWatchdogOutput reports durable candidates revisited rather than one-time transition edges.
type FootballFeedWatchdogOutput struct {
	Considered int
	Ensured    int
}

// FootballFeedWatchdogWorkflow ensures eligible native owners without making an ESPN request or publishing tracking-table moves.
func FootballFeedWatchdogWorkflow(ctx workflow.Context, _ FootballFeedWatchdogInput) (FootballFeedWatchdogOutput, error) {
	var out FootballFeedWatchdogOutput
	ctx = footballControlContext(ctx)
	var cfg ingestactivity.Config
	if err := workflow.ExecuteActivity(ctx, "GetFootballIngestConfig").Get(ctx, &cfg); err != nil {
		return out, err
	}
	policy := footballFeedPolicy(cfg, workflow.Now(ctx))
	var bindings []football.FixtureBinding
	if err := workflow.ExecuteActivity(ctx, "ListFootballFeedCandidates", policy).Get(ctx, &bindings); err != nil {
		return out, err
	}
	if len(bindings) == 0 {
		return out, nil
	}
	var ensured ingestactivity.EnsureFeedsOutput
	if err := workflow.ExecuteActivity(ctx, "EnsureFootballFixtureFeeds", ingestactivity.EnsureFeedsInput{Bindings: bindings, Policy: policy}).Get(ctx, &ensured); err != nil {
		return out, err
	}
	out.Considered, out.Ensured = ensured.Considered, ensured.Ensured
	return out, nil
}

// FootballScheduleRefreshInput is intentionally empty; explicit configuration controls policy, not source URLs.
type FootballScheduleRefreshInput struct{}

// FootballScheduleRefreshOutput retains per-fixture failures without preventing independent recoveries.
type FootballScheduleRefreshOutput struct {
	Considered int
	Refreshed  int
	Ensured    int
	Errors     []string
}

// FootballScheduleRefreshWorkflow rereads retained staging identities with bounded fanout, then commits and emits independently.
func FootballScheduleRefreshWorkflow(ctx workflow.Context, _ FootballScheduleRefreshInput) (out FootballScheduleRefreshOutput, err error) {
	ctx = footballControlContext(ctx)
	// Reaping belongs to this existing slow cadence, not the selected provider.
	// Start before config/source work and await every return path so neither
	// an empty inventory nor an ESPN failure silently disables orphan cleanup.
	reapCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute, ScheduleToCloseTimeout: 3 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{InitialInterval: time.Second, BackoffCoefficient: 2, MaximumInterval: 10 * time.Second, MaximumAttempts: 3},
	})
	reaping := workflow.ExecuteActivity(reapCtx, "ReapOrphanedFirefox", fleetactivity.ReapOrphanedFirefoxInput{MinAgeSecs: 120})
	defer func() {
		if reapErr := reaping.Get(ctx, nil); reapErr != nil {
			out.Errors = append(out.Errors, "ReapOrphanedFirefox: "+reapErr.Error())
		}
		// Cancellation does not detach Docker cleanup from its workflow. If it
		// interrupts the final wait, preserve it instead of reporting success.
		if err == nil && ctx.Err() != nil {
			err = ctx.Err()
		}
	}()
	var cfg ingestactivity.Config
	if err := workflow.ExecuteActivity(ctx, "GetFootballIngestConfig").Get(ctx, &cfg); err != nil {
		return out, err
	}
	observedAt := workflow.Now(ctx)
	policy := footballFeedPolicy(cfg, observedAt)
	var bindings []football.FixtureBinding
	if err := workflow.ExecuteActivity(ctx, "ListFootballScheduleRefresh", policy).Get(ctx, &bindings); err != nil {
		return out, err
	}
	out.Considered = len(bindings)
	if len(bindings) == 0 {
		return out, nil
	}
	// Four independent HTTP calls match the adapter's bounded connection pool;
	// source waiting never blocks the fast DB-only controller or another fixture.
	permits := workflow.NewBufferedChannel(ctx, 4)
	results := make([]footballRefreshResult, len(bindings))
	completed := 0
	for i, binding := range bindings {
		permits.Send(ctx, true)
		workflow.Go(ctx, func(ctx workflow.Context) {
			results[i] = refreshFootballSchedule(ctx, binding, policy)
			var permit bool
			permits.Receive(ctx, &permit)
			completed++
		})
	}
	if err := workflow.Await(ctx, func() bool { return completed == len(bindings) }); err != nil {
		return out, err
	}
	for i, result := range results {
		out.Refreshed += result.Refreshed
		out.Ensured += result.Ensured
		if result.Err != nil {
			out.Errors = append(out.Errors, fmt.Sprintf("fixture %d: %v", bindings[i].FixtureID, result.Err))
		}
	}
	return out, nil
}

// footballRefreshResult keeps each bounded branch's bookkeeping independent of completion order.
type footballRefreshResult struct {
	Refreshed int
	Ensured   int
	Err       error
}

// refreshFootballSchedule retries source acquisition separately from canonical commit and postcommit effects.
func refreshFootballSchedule(ctx workflow.Context, binding football.FixtureBinding, policy ingestactivity.FeedPolicyInput) footballRefreshResult {
	fetchCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 20 * time.Second, ScheduleToCloseTimeout: 2 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{InitialInterval: 2 * time.Second, BackoffCoefficient: 2, MaximumInterval: 15 * time.Second, MaximumAttempts: 3},
	})
	var match football.Match
	if err := workflow.ExecuteActivity(fetchCtx, "FetchFootballFixtureRefresh", binding).Get(fetchCtx, &match); err != nil {
		return footballRefreshResult{Err: err}
	}
	var imported football.FixtureImportResult
	if err := workflow.ExecuteActivity(ctx, "ApplyFootballFixtureRefresh", ingestactivity.ApplyFixtureRefreshInput{
		Match: match, ObservedAt: policy.At, Policy: policy,
	}).Get(ctx, &imported); err != nil {
		return footballRefreshResult{Err: err}
	}
	_, ensured, err := ensureFootballImportEffects(ctx, []football.FixtureImportResult{imported}, policy)
	return footballRefreshResult{Refreshed: 1, Ensured: ensured, Err: err}
}
