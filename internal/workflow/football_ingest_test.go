// Native ingestion workflow tests exercise timezone lookahead, independent membership and postcommit recovery without external services.
package workflow

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"

	fleetactivity "github.com/vedantadhobley/found-footy/internal/activity/fleet"
	ingestactivity "github.com/vedantadhobley/found-footy/internal/activity/footballingest"
	livefeedactivity "github.com/vedantadhobley/found-footy/internal/activity/livefeed"
	retentionactivity "github.com/vedantadhobley/found-footy/internal/activity/retention"
	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// nativeIngestEnv registers only injectable activities and shared effect names, never a Temporal schedule.
func nativeIngestEnv(t *testing.T) (*testsuite.TestWorkflowEnvironment, ingestactivity.Config, time.Time) {
	t.Helper()
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	at := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	env.SetStartTime(at)
	env.RegisterWorkflow(FootballIngestWorkflow)
	env.RegisterWorkflow(FootballFeedWatchdogWorkflow)
	env.RegisterWorkflow(FootballScheduleRefreshWorkflow)
	env.RegisterActivity(&ingestactivity.Activities{})
	// The disabled fleet is a real safe no-op unless a reaper-focused test
	// replaces it; unrelated controller tests need no extra mock expectations.
	env.RegisterActivity(&fleetactivity.Activities{})
	env.RegisterActivityWithOptions(func(context.Context, livefeedactivity.FixtureBatchInput) error { return nil }, activity.RegisterOptions{Name: "PublishFixtureBatch"})
	env.RegisterActivityWithOptions(func(context.Context, retentionactivity.PlanMediaRetentionInput) (retentionactivity.PlanMediaRetentionOutput, error) {
		return retentionactivity.PlanMediaRetentionOutput{}, nil
	}, activity.RegisterOptions{Name: "PlanMediaRetention"})
	env.RegisterActivityWithOptions(func(context.Context, videoactivity.DestroyEventInput) error { return nil }, activity.RegisterOptions{Name: "DestroyEvent"})
	cfg := ingestactivity.Config{Seeds: []football.MembershipSeed{{Slug: "eng.1", Season: 2026}, {Slug: "fifa.world", Season: 2025}},
		MembershipTTL: 24 * time.Hour, ActivationWindow: 5 * time.Minute, UnstartedGrace: 6 * time.Hour, LookaheadDays: 30,
		CompetitionPriorities: map[string]int{"eng.fa": 40}, OtherCompetitionPriority: 500, CompletedFixtureDates: 14}
	env.OnActivity("GetFootballIngestConfig", mock.Anything).Return(cfg, nil).Once()
	return env, cfg, at
}

// nativeIngestMatch provides distinct source and canonical namespaces in workflow-only fixtures.
func nativeIngestMatch(id int, kickoff time.Time) football.Match {
	season := 2026
	return football.Match{Ref: football.MatchRef{Source: football.SourceESPN, ID: football.MatchID(fmt.Sprint(400000000 + id))}, Kickoff: kickoff,
		Home: football.Team{ID: "660", Name: "Tracked team"}, Away: football.Team{ID: "206", Name: "Cup opponent"},
		Competition: football.Competition{ID: "777", Slug: "eng.fa", Name: "Cup", Season: &season}, Phase: football.PhaseScheduled}
}

// expectNativeMembership shares one team across configured seeds to assert union semantics without provider-ID translation.
func expectNativeMembership(env *testsuite.TestWorkflowEnvironment, cfg ingestactivity.Config, at time.Time, stale bool) {
	for _, seed := range cfg.Seeds {
		env.OnActivity("RefreshFootballMembership", mock.Anything, ingestactivity.MembershipInput{Seed: seed, At: at, TTL: cfg.MembershipTTL}).
			Return(ingestactivity.MembershipOutput{Roster: football.MembershipRoster{Seed: seed, Teams: []football.Team{{ID: "660", Name: "Tracked team"}}, RefreshedAt: at}, Stale: stale}, nil).Once()
	}
}

// expectNativeImportEffects checks that noop imports still publish and ensure every canonical fixture.
func expectNativeImportEffects(env *testsuite.TestWorkflowEnvironment, cfg ingestactivity.Config, at time.Time, matches []football.Match) []football.FixtureImportResult {
	results := make([]football.FixtureImportResult, len(matches))
	ids := make([]int64, len(matches))
	bindings := make([]football.FixtureBinding, len(matches))
	for i, match := range matches {
		bindings[i] = football.FixtureBinding{FixtureID: 900000 + int64(i), Match: match.Ref}
		results[i] = football.FixtureImportResult{Binding: bindings[i], Outcome: football.ImportNoop}
		ids[i] = bindings[i].FixtureID
	}
	env.OnActivity("ImportFootballFixtures", mock.Anything, mock.MatchedBy(func(in ingestactivity.ImportFixturesInput) bool {
		return reflect.DeepEqual(in.Matches, matches) && in.ObservedAt.Equal(at) && in.CompetitionPriorities["eng.fa"] == 40 && in.OtherCompetitionPriority == 500
	})).Return(results, nil).Once()
	if len(matches) > 0 {
		env.OnActivity("PublishFixtureBatch", mock.Anything, livefeedactivity.FixtureBatchInput{UpdateIDs: ids}).Return(nil).Once()
		env.OnActivity("EnsureFootballFixtureFeeds", mock.Anything, mock.MatchedBy(func(in ingestactivity.EnsureFeedsInput) bool {
			return reflect.DeepEqual(in.Bindings, bindings) && in.Policy.ActivationWindow == cfg.ActivationWindow && in.Policy.UnstartedGrace == cfg.UnstartedGrace
		})).Return(ingestactivity.EnsureFeedsOutput{Considered: len(matches), Ensured: len(matches)}, nil).Once()
	}
	return results
}

// TestFootballIngestManualUTCWindowKeepsNoopEffects preserves all canonical IDs and leaves retention opt-in.
func TestFootballIngestManualUTCWindowKeepsNoopEffects(t *testing.T) {
	env, cfg, at := nativeIngestEnv(t)
	expectNativeMembership(env, cfg, at, true)
	from := time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)
	matches := []football.Match{nativeIngestMatch(1, from.Add(17*time.Hour))}
	env.OnActivity("FetchFootballFixtures", mock.Anything, ingestactivity.FetchFixturesInput{From: from, Until: from.AddDate(0, 0, 1), Tracked: []football.TeamID{"660"}}).Return(matches, nil).Once()
	expectNativeImportEffects(env, cfg, at, matches)
	env.ExecuteWorkflow(FootballIngestWorkflow, FootballIngestInput{})
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	var out FootballIngestOutput
	if err := env.GetWorkflowResult(&out); err != nil {
		t.Fatal(err)
	}
	if out.Fetched != 1 || out.Imported != 1 || out.Ensured != 1 || len(out.StaleMemberships) != 2 || len(out.FixtureIDs) != 1 || out.FixtureIDs[0] != 900000 {
		t.Fatalf("wrong ingest result: %+v", out)
	}
	env.AssertNotCalled(t, "PlanMediaRetention", mock.Anything, mock.Anything)
	env.AssertExpectations(t)
}

// TestFootballIngestTomorrowLoadsFollowingUTCDay preserves the established timezone lookahead and daily retention policy.
func TestFootballIngestTomorrowLoadsFollowingUTCDay(t *testing.T) {
	env, cfg, at := nativeIngestEnv(t)
	expectNativeMembership(env, cfg, at, false)
	from := time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)
	first := []football.Match{nativeIngestMatch(1, from.Add(25*time.Hour))}
	last := []football.Match{nativeIngestMatch(2, from.Add(49*time.Hour))}
	env.OnActivity("FetchFootballFixtures", mock.Anything, ingestactivity.FetchFixturesInput{From: from, Until: from.AddDate(0, 0, 2), Tracked: []football.TeamID{"660"}}).Return(first, nil).Once()
	env.OnActivity("FetchFootballFixtures", mock.Anything, ingestactivity.FetchFixturesInput{From: from.AddDate(0, 0, 2), Until: from.AddDate(0, 0, 3), Tracked: []football.TeamID{"660"}}).Return(last, nil).Once()
	expectNativeImportEffects(env, cfg, at, append(first, last...))
	id := uuid.New()
	env.OnActivity("PlanMediaRetention", mock.Anything, retentionactivity.PlanMediaRetentionInput{CompletedFixtureDates: 14}).Return(retentionactivity.PlanMediaRetentionOutput{EventIDs: []uuid.UUID{id}}, nil).Once()
	env.OnActivity("DestroyEvent", mock.Anything, mock.MatchedBy(func(in videoactivity.DestroyEventInput) bool { return in.EventID == id && in.Reason == "policy" })).Return(nil).Once()
	env.ExecuteWorkflow(FootballIngestWorkflow, FootballIngestInput{FetchFuture: true, RunRetention: true})
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	var out FootballIngestOutput
	if err := env.GetWorkflowResult(&out); err != nil || out.ReclaimedEvents != 1 {
		t.Fatalf("daily retention not reused: %+v, %v", out, err)
	}
	env.AssertExpectations(t)
}

// TestFootballIngestQuietWindowFindsNextFixtureAndFollowingDate exercises multi-week lookahead without a fourteen-day adapter request.
func TestFootballIngestQuietWindowFindsNextFixtureAndFollowingDate(t *testing.T) {
	env, cfg, at := nativeIngestEnv(t)
	expectNativeMembership(env, cfg, at, false)
	from := time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)
	matches := []football.Match{nativeIngestMatch(1, from.AddDate(0, 0, 20).Add(time.Hour))}
	env.OnActivity("FetchFootballFixtures", mock.Anything, mock.Anything).Return(func(_ context.Context, in ingestactivity.FetchFixturesInput) ([]football.Match, error) {
		if in.Until.Sub(in.From) > 2*24*time.Hour || !reflect.DeepEqual(in.Tracked, []football.TeamID{"660"}) {
			t.Error("oversized window or duplicate tracked membership")
		}
		if in.From.Equal(from.AddDate(0, 0, 20)) {
			return matches, nil
		}
		return []football.Match{}, nil
	}).Times(21) // today/tomorrow + days2..20 + day21
	expectNativeImportEffects(env, cfg, at, matches)
	env.ExecuteWorkflow(FootballIngestWorkflow, FootballIngestInput{FetchFuture: true})
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	env.AssertExpectations(t)
}

// TestFootballIngestMissingSeedStillRefreshesOtherSeeds fails closed only after independent configured coverage has been attempted.
func TestFootballIngestMissingSeedStillRefreshesOtherSeeds(t *testing.T) {
	env, cfg, at := nativeIngestEnv(t)
	env.OnActivity("RefreshFootballMembership", mock.Anything, ingestactivity.MembershipInput{Seed: cfg.Seeds[0], At: at, TTL: cfg.MembershipTTL}).
		Return(ingestactivity.MembershipOutput{}, temporal.NewNonRetryableApplicationError("no safe roster", "test_no_membership", nil)).Once()
	seed := cfg.Seeds[1]
	env.OnActivity("RefreshFootballMembership", mock.Anything, ingestactivity.MembershipInput{Seed: seed, At: at, TTL: cfg.MembershipTTL}).
		Return(ingestactivity.MembershipOutput{Roster: football.MembershipRoster{Seed: seed, Teams: []football.Team{{ID: "660", Name: "National team"}}, RefreshedAt: at}}, nil).Once()
	env.ExecuteWorkflow(FootballIngestWorkflow, FootballIngestInput{})
	if env.GetWorkflowError() == nil {
		t.Fatal("missing configured coverage did not fail closed")
	}
	env.AssertNotCalled(t, "FetchFootballFixtures", mock.Anything, mock.Anything)
	env.AssertNotCalled(t, "ImportFootballFixtures", mock.Anything, mock.Anything)
	env.AssertExpectations(t)
}

// TestFootballIngestPublicationFailureDoesNotPreventOwnerAssurance keeps independent postcommit work recoverable.
func TestFootballIngestPublicationFailureDoesNotPreventOwnerAssurance(t *testing.T) {
	env, cfg, at := nativeIngestEnv(t)
	expectNativeMembership(env, cfg, at, false)
	match := nativeIngestMatch(1, at)
	binding := football.FixtureBinding{FixtureID: 900000, Match: match.Ref}
	env.OnActivity("FetchFootballFixtures", mock.Anything, mock.Anything).Return([]football.Match{match}, nil).Once()
	env.OnActivity("ImportFootballFixtures", mock.Anything, mock.Anything).Return([]football.FixtureImportResult{{Binding: binding, Outcome: football.ImportNoop}}, nil).Once()
	env.OnActivity("PublishFixtureBatch", mock.Anything, mock.Anything).Return(temporal.NewNonRetryableApplicationError("NATS unavailable", "test_publish", nil)).Once()
	env.OnActivity("EnsureFootballFixtureFeeds", mock.Anything, mock.Anything).Return(ingestactivity.EnsureFeedsOutput{Considered: 1, Ensured: 1}, nil).Once()
	env.ExecuteWorkflow(FootballIngestWorkflow, FootballIngestInput{})
	if env.GetWorkflowError() == nil {
		t.Fatal("failed postcommit publication was silently ignored")
	}
	env.AssertExpectations(t)
}

// TestFootballIngestSourceFailureDoesNotImportFetchedPrefix validates the complete chosen date inventory before any write.
func TestFootballIngestSourceFailureDoesNotImportFetchedPrefix(t *testing.T) {
	env, cfg, at := nativeIngestEnv(t)
	expectNativeMembership(env, cfg, at, false)
	from := time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)
	env.OnActivity("FetchFootballFixtures", mock.Anything, mock.MatchedBy(func(in ingestactivity.FetchFixturesInput) bool { return in.From.Equal(from) })).
		Return([]football.Match{nativeIngestMatch(1, from.AddDate(0, 0, 1))}, nil).Once()
	env.OnActivity("FetchFootballFixtures", mock.Anything, mock.MatchedBy(func(in ingestactivity.FetchFixturesInput) bool { return in.From.Equal(from.AddDate(0, 0, 2)) })).
		Return([]football.Match{}, temporal.NewNonRetryableApplicationError("incomplete inventory", "test_source", nil)).Once()
	env.ExecuteWorkflow(FootballIngestWorkflow, FootballIngestInput{FetchFuture: true})
	if env.GetWorkflowError() == nil {
		t.Fatal("incomplete source inventory did not fail closed")
	}
	env.AssertNotCalled(t, "ImportFootballFixtures", mock.Anything, mock.Anything)
	env.AssertExpectations(t)
}

// TestFootballFeedWatchdogIsDBOnly revisits all eligible bindings without provider requests, retention or public tracking-edge notifications.
func TestFootballFeedWatchdogIsDBOnly(t *testing.T) {
	env, cfg, at := nativeIngestEnv(t)
	binding := football.FixtureBinding{FixtureID: 900000, Match: nativeIngestMatch(1, at).Ref}
	policy := footballFeedPolicy(cfg, at)
	env.OnActivity("ListFootballFeedCandidates", mock.Anything, policy).Return([]football.FixtureBinding{binding}, nil).Once()
	env.OnActivity("EnsureFootballFixtureFeeds", mock.Anything, ingestactivity.EnsureFeedsInput{Bindings: []football.FixtureBinding{binding}, Policy: policy}).
		Return(ingestactivity.EnsureFeedsOutput{Considered: 1, Ensured: 1}, nil).Once()
	env.ExecuteWorkflow(FootballFeedWatchdogWorkflow, FootballFeedWatchdogInput{})
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"RefreshFootballMembership", "FetchFootballFixtures", "FetchFootballFixtureRefresh", "PublishFixtureBatch", "PlanMediaRetention"} {
		env.AssertNotCalled(t, name, mock.Anything, mock.Anything)
	}
	env.AssertExpectations(t)
}

// TestFootballSlowRefreshKeepsIndependentFailuresAndNoopEffects never blocks a valid rescheduled fixture behind another source failure.
func TestFootballSlowRefreshKeepsIndependentFailuresAndNoopEffects(t *testing.T) {
	env, cfg, at := nativeIngestEnv(t)
	first, second := nativeIngestMatch(1, at), nativeIngestMatch(2, at)
	bindings := []football.FixtureBinding{{FixtureID: 900001, Match: first.Ref}, {FixtureID: 900002, Match: second.Ref}}
	env.OnActivity("ListFootballScheduleRefresh", mock.Anything, footballFeedPolicy(cfg, at)).Return(bindings, nil).Once()
	env.OnActivity("FetchFootballFixtureRefresh", mock.Anything, bindings[0]).Return(football.Match{}, temporal.NewNonRetryableApplicationError("source refused", "test_refused", nil)).Once()
	env.OnActivity("FetchFootballFixtureRefresh", mock.Anything, bindings[1]).Return(second, nil).Once()
	env.OnActivity("ApplyFootballFixtureRefresh", mock.Anything, ingestactivity.ApplyFixtureRefreshInput{Match: second, ObservedAt: at, Policy: footballFeedPolicy(cfg, at)}).
		Return(football.FixtureImportResult{Binding: bindings[1], Outcome: football.ImportNoop}, nil).Once()
	env.OnActivity("PublishFixtureBatch", mock.Anything, livefeedactivity.FixtureBatchInput{UpdateIDs: []int64{bindings[1].FixtureID}}).Return(nil).Once()
	env.OnActivity("EnsureFootballFixtureFeeds", mock.Anything, mock.Anything).Return(ingestactivity.EnsureFeedsOutput{Considered: 1, Ensured: 1}, nil).Once()
	env.ExecuteWorkflow(FootballScheduleRefreshWorkflow, FootballScheduleRefreshInput{})
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	var out FootballScheduleRefreshOutput
	if err := env.GetWorkflowResult(&out); err != nil || out.Considered != 2 || out.Refreshed != 1 || out.Ensured != 1 || len(out.Errors) != 1 {
		t.Fatalf("independent refresh results lost: %+v, %v", out, err)
	}
	env.AssertNotCalled(t, "PlanMediaRetention", mock.Anything, mock.Anything)
	env.AssertExpectations(t)
}

// TestFootballSlowRefreshAcquisitionRetryDoesNotRepeatCommittedWrite keeps HTTP retry distinct from storage/effect retries.
func TestFootballSlowRefreshAcquisitionRetryDoesNotRepeatCommittedWrite(t *testing.T) {
	env, cfg, at := nativeIngestEnv(t)
	match := nativeIngestMatch(1, at)
	binding := football.FixtureBinding{FixtureID: 900001, Match: match.Ref}
	env.OnActivity("ListFootballScheduleRefresh", mock.Anything, mock.Anything).Return([]football.FixtureBinding{binding}, nil).Once()
	env.OnActivity("FetchFootballFixtureRefresh", mock.Anything, binding).Return(football.Match{}, errors.New("temporary network failure")).Once()
	env.OnActivity("FetchFootballFixtureRefresh", mock.Anything, binding).Return(match, nil).Once()
	env.OnActivity("ApplyFootballFixtureRefresh", mock.Anything, mock.MatchedBy(func(in ingestactivity.ApplyFixtureRefreshInput) bool {
		return in.ObservedAt.Equal(at) && in.Policy.UnstartedGrace == cfg.UnstartedGrace
	})).Return(football.FixtureImportResult{Binding: binding, Outcome: football.ImportUpdated}, nil).Once()
	env.OnActivity("PublishFixtureBatch", mock.Anything, mock.Anything).Return(nil).Once()
	env.OnActivity("EnsureFootballFixtureFeeds", mock.Anything, mock.Anything).Return(ingestactivity.EnsureFeedsOutput{Considered: 1, Ensured: 1}, nil).Once()
	env.ExecuteWorkflow(FootballScheduleRefreshWorkflow, FootballScheduleRefreshInput{})
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	env.AssertExpectations(t)
}
