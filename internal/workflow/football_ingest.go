// Native ingestion retains configured source membership and imports canonical fixtures without changing legacy histories.
package workflow

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	ingestactivity "github.com/vedantadhobley/found-footy/internal/activity/footballingest"
	livefeedactivity "github.com/vedantadhobley/found-footy/internal/activity/livefeed"
	retentionactivity "github.com/vedantadhobley/found-footy/internal/activity/retention"
	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/domain/video"
)

// FootballIngestInput keeps manual date reads separate from the daily lookahead and retention policy.
// Scheduled callers explicitly enable FetchFuture and RunRetention; zero input imports today's UTC window only.
type FootballIngestInput struct {
	ManualDate   *time.Time
	FetchFuture  bool
	RunRetention bool
}

// FootballIngestOutput exposes preserved stale coverage and recoverable canonical identities.
type FootballIngestOutput struct {
	Fetched          int
	Imported         int
	Ensured          int
	ReclaimedEvents  int
	StaleMemberships []football.MembershipSeed
	FixtureIDs       []int64
	Errors           []string
}

// FootballIngestWorkflow is opt-in orchestration only; registering it never creates a schedule or transfers legacy authority.
func FootballIngestWorkflow(ctx workflow.Context, in FootballIngestInput) (FootballIngestOutput, error) {
	var out FootballIngestOutput
	ctx = footballControlContext(ctx)
	observedAt := workflow.Now(ctx)
	var cfg ingestactivity.Config
	if err := workflow.ExecuteActivity(ctx, "GetFootballIngestConfig").Get(ctx, &cfg); err != nil {
		return out, err
	}
	ids, stale, err := refreshFootballMemberships(ctx, cfg, observedAt)
	out.StaleMemberships = stale
	if err != nil {
		return out, err
	}
	anchor := observedAt
	if in.ManualDate != nil {
		anchor = *in.ManualDate
	}
	anchor = anchor.UTC()
	anchor = time.Date(anchor.Year(), anchor.Month(), anchor.Day(), 0, 0, 0, 0, time.UTC)
	matches, err := fetchFootballIngestWindow(ctx, anchor, in.FetchFuture, cfg.LookaheadDays, ids)
	if err != nil {
		return out, err
	}
	out.Fetched = len(matches)
	var imported []football.FixtureImportResult
	if err := workflow.ExecuteActivity(ctx, "ImportFootballFixtures", ingestactivity.ImportFixturesInput{
		Matches: matches, ObservedAt: observedAt, ActivationWindow: cfg.ActivationWindow,
		CompetitionPriorities: cfg.CompetitionPriorities, OtherCompetitionPriority: cfg.OtherCompetitionPriority,
	}).Get(ctx, &imported); err != nil {
		return out, err
	}
	out.Imported = len(imported)
	policy := footballFeedPolicy(cfg, workflow.Now(ctx))
	out.FixtureIDs, out.Ensured, err = ensureFootballImportEffects(ctx, imported, policy)
	if err != nil {
		return out, err
	}
	if in.RunRetention {
		if err := retainFootballMedia(ctx, cfg.CompletedFixtureDates, &out); err != nil {
			return out, err
		}
	}
	return out, nil
}

// refreshFootballMemberships attempts independent configured seeds even when one has no safe fallback.
// The bounded branches finish before any discovery, so partial coverage cannot import an incomplete schedule silently.
func refreshFootballMemberships(ctx workflow.Context, cfg ingestactivity.Config, at time.Time) ([]football.TeamID, []football.MembershipSeed, error) {
	type result struct {
		membership ingestactivity.MembershipOutput
		err        error
	}
	results := make([]result, len(cfg.Seeds))
	permits := workflow.NewBufferedChannel(ctx, 4)
	completed := 0
	for i, seed := range cfg.Seeds {
		permits.Send(ctx, true)
		workflow.Go(ctx, func(ctx workflow.Context) {
			results[i].err = workflow.ExecuteActivity(ctx, "RefreshFootballMembership", ingestactivity.MembershipInput{
				Seed: seed, At: at, TTL: cfg.MembershipTTL,
			}).Get(ctx, &results[i].membership)
			var permit bool
			permits.Receive(ctx, &permit)
			completed++
		})
	}
	if err := workflow.Await(ctx, func() bool { return completed == len(cfg.Seeds) }); err != nil {
		return nil, nil, err
	}
	tracked := make(map[football.TeamID]bool)
	var stale []football.MembershipSeed
	var failures []error
	for i, result := range results {
		if result.err != nil {
			failures = append(failures, fmt.Errorf("native membership %s: %w", cfg.Seeds[i].Slug, result.err))
			continue
		}
		if result.membership.Stale {
			stale = append(stale, cfg.Seeds[i])
		}
		for _, team := range result.membership.Roster.Teams {
			tracked[team.ID] = true
		}
	}
	ids := make([]football.TeamID, 0, len(tracked))
	for id := range tracked {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, stale, errors.Join(failures...)
}

// fetchFootballIngestWindow preserves timezone lookahead while keeping every provider request within fourteen days.
// A quiet tomorrow scans at most LookaheadDays ahead; the following day is also loaded for timezone coverage.
func fetchFootballIngestWindow(ctx workflow.Context, anchor time.Time, future bool, lookahead int, tracked []football.TeamID) ([]football.Match, error) {
	fetchCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 10 * time.Minute, ScheduleToCloseTimeout: 30 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{InitialInterval: 2 * time.Second, BackoffCoefficient: 2, MaximumInterval: 30 * time.Second, MaximumAttempts: 3},
	})
	all := make([]football.Match, 0)
	seen := make(map[football.MatchRef]bool)
	fetch := func(offset, days int) ([]football.Match, error) {
		from := anchor.AddDate(0, 0, offset)
		var matches []football.Match
		if err := workflow.ExecuteActivity(fetchCtx, "FetchFootballFixtures", ingestactivity.FetchFixturesInput{
			From: from, Until: from.AddDate(0, 0, days), Tracked: tracked,
		}).Get(fetchCtx, &matches); err != nil {
			return nil, err
		}
		for _, match := range matches {
			if seen[match.Ref] {
				return nil, temporal.NewNonRetryableApplicationError("source fixture changed date during native inventory acquisition", "football_ingest_inventory_conflict", nil)
			}
			seen[match.Ref] = true
			all = append(all, match)
		}
		if len(all) > 1000 {
			return nil, temporal.NewNonRetryableApplicationError("native inventory limit exceeded", "football_ingest_inventory_limit", nil)
		}
		return matches, nil
	}
	if !future {
		_, err := fetch(0, 1)
		return all, err
	}
	initial, err := fetch(0, 2)
	if err != nil {
		return nil, err
	}
	tomorrow := anchor.AddDate(0, 0, 1)
	for _, match := range initial {
		if !match.Kickoff.Before(tomorrow) {
			_, err := fetch(2, 1)
			return all, err
		}
	}
	for offset := 2; offset <= lookahead; offset++ {
		matches, err := fetch(offset, 1)
		if err != nil {
			return nil, err
		}
		if len(matches) > 0 {
			_, err := fetch(offset+1, 1)
			return all, err
		}
	}
	return all, nil
}

// ensureFootballImportEffects schedules publication and owner assurance independently after commit, including noop imports.
func ensureFootballImportEffects(ctx workflow.Context, imported []football.FixtureImportResult, policy ingestactivity.FeedPolicyInput) ([]int64, int, error) {
	if len(imported) == 0 {
		return nil, 0, nil
	}
	bindings := make([]football.FixtureBinding, len(imported))
	ids := make([]int64, len(imported))
	for i, result := range imported {
		bindings[i], ids[i] = result.Binding, result.Binding.FixtureID
	}
	publication := workflow.ExecuteActivity(ctx, "PublishFixtureBatch", livefeedactivity.FixtureBatchInput{UpdateIDs: ids})
	assurance := workflow.ExecuteActivity(ctx, "EnsureFootballFixtureFeeds", ingestactivity.EnsureFeedsInput{Bindings: bindings, Policy: policy})
	publicationErr := publication.Get(ctx, nil)
	var ensured ingestactivity.EnsureFeedsOutput
	assuranceErr := assurance.Get(ctx, &ensured)
	return ids, ensured.Ensured, errors.Join(publicationErr, assuranceErr)
}

// retainFootballMedia reuses existing daily retention and object reclamation rather than creating a second policy.
func retainFootballMedia(ctx workflow.Context, dates int, out *FootballIngestOutput) error {
	var plan retentionactivity.PlanMediaRetentionOutput
	if err := workflow.ExecuteActivity(ctx, "PlanMediaRetention", retentionactivity.PlanMediaRetentionInput{CompletedFixtureDates: dates}).Get(ctx, &plan); err != nil {
		return err
	}
	reclaimCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 2 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{InitialInterval: time.Second, BackoffCoefficient: 2, MaximumInterval: 10 * time.Second, MaximumAttempts: 3},
	})
	for _, id := range plan.EventIDs {
		if err := workflow.ExecuteActivity(reclaimCtx, "DestroyEvent", videoactivity.DestroyEventInput{EventID: id, Reason: string(video.RemovalPolicy)}).Get(reclaimCtx, nil); err != nil {
			out.Errors = append(out.Errors, "media retention: "+err.Error())
			continue
		}
		out.ReclaimedEvents++
	}
	return nil
}

// footballControlContext bounds database/effect work without sharing source-fetch execution deadlines.
func footballControlContext(ctx workflow.Context) workflow.Context {
	return workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 2 * time.Minute, ScheduleToCloseTimeout: 7 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{InitialInterval: time.Second, BackoffCoefficient: 2, MaximumInterval: 15 * time.Second, MaximumAttempts: 3},
	})
}

// footballFeedPolicy freezes the cycle's wall clock outside all database activities.
func footballFeedPolicy(cfg ingestactivity.Config, at time.Time) ingestactivity.FeedPolicyInput {
	return ingestactivity.FeedPolicyInput{At: at, ActivationWindow: cfg.ActivationWindow, UnstartedGrace: cfg.UnstartedGrace}
}
