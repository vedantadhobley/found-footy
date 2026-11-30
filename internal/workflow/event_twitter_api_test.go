// API discovery workflow tests guard durable page ownership while reusing the existing direct candidate consumer.
package workflow_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/testsuite"
	sdkworkflow "go.temporal.io/sdk/workflow"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	ffworkflow "github.com/vedantadhobley/found-footy/internal/workflow"
)

const twitterAPIPageChangeIDForTest = "ff-109-twitterapi-page-search"

// twitterAPIWorkflowConfig pins finite budgets so defaults cannot hide missing wiring.
func twitterAPIWorkflowConfig() discoveryactivity.GetDiscoveryConfigOutput {
	return discoveryactivity.GetDiscoveryConfigOutput{
		TwitterAPIEnabled: true, FleetEnabled: true, MaxAttempts: 1, MaxUnavailableAttempts: 3,
		AttemptSpacing: time.Minute, QueryTimeout: 2 * time.Minute, MaxAgeMinutes: 3,
		TwitterAPIMaxPages: 3, TwitterAPIMaxPageAttempts: 2,
		TwitterAPIRequestTimeout: 35 * time.Second, TwitterAPIInterval: 6 * time.Second,
	}
}

// twitterAPIWorkflowEnv selects the existing durable direct-intake path, not a new harness.
func twitterAPIWorkflowEnv(s *testsuite.WorkflowTestSuite, cfg discoveryactivity.GetDiscoveryConfigOutput,
	recovery discoveryactivity.LoadEventRecoveryStateOutput, version sdkworkflow.Version,
) *testsuite.TestWorkflowEnvironment {
	env := baseEventEnvWithOptions(s, recovery, videoactivity.LoadEventAssetsOutput{}, true, true, false, false, false, false, cfg)
	env.OnGetVersion(twitterAPIPageChangeIDForTest, sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).Return(version).Once()
	env.OnGetVersion(ff034DurabilityChangeIDForTest, sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).Return(sdkworkflow.Version(1)).Maybe()
	env.OnGetVersion("ff-091-fixed-search-window", sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).Return(sdkworkflow.Version(1)).Maybe()
	return env
}

// twitterAPIWorkflowState verifies the first request's immutable contract and supplies its durable owner.
func twitterAPIWorkflowState(t *testing.T, in discoveryactivity.TwitterAPISearchInput, expectedQuery ...string) discoverycontract.TwitterAPISearchState {
	t.Helper()
	require.NotEmpty(t, in.RunID)
	require.NotEmpty(t, in.WorkflowID)
	wantQuery := "(salah OR Liverpool) filter:native_video"
	if len(expectedQuery) > 0 {
		wantQuery = expectedQuery[0]
	}
	require.Equal(t, wantQuery, in.Query)
	require.Equal(t, time.Date(2026, 9, 9, 19, 57, 0, 0, time.UTC), in.Window.EarliestTweetAt)
	require.False(t, in.Window.AllowSeenStop)
	require.Empty(t, in.ExpectedOwnerRunID)
	require.Zero(t, in.ExpectedRevision)
	require.Equal(t, discoverycontract.TwitterAPISearchPolicy{
		MaxAttempts: 1, MaxUnavailableAttempts: 3, AttemptSpacing: time.Minute, MaxPages: 3,
		MaxPageAttempts: 2, RequestTimeout: 35 * time.Second, RequestInterval: 6 * time.Second,
		MaxDuration: 12 * time.Minute,
	}, in.Policy)
	return discoverycontract.TwitterAPISearchState{
		Version: 1, Revision: 1, OwnerRunID: in.RunID, AccountID: strings.Repeat("a", 64),
		Query: in.Query, QueryType: "Latest", EarliestTweetAt: in.Window.EarliestTweetAt,
		Policy: in.Policy, MaxRequests: in.Policy.MaxAttempts*in.Policy.MaxPages + in.Policy.MaxUnavailableAttempts,
	}
}

// twitterAPIWorkflowPage supplies a paid receipt without storing a media delivery URL.
func twitterAPIWorkflowPage(state discoverycontract.TwitterAPISearchState, in ffworkflow.EventWorkflowInput,
	nextCursor string, ids ...string,
) discoverycontract.TwitterAPISearchState {
	state.Revision++
	state.RequestsMade++
	state.LastErrorClass = ""
	state.Receipt = &discoverycontract.TwitterAPIPageReceipt{
		TweetsParsed: max(1, len(ids)), VideoTweetIDs: ids, ReceivedAt: state.EarliestTweetAt.Add(time.Minute),
		HasNextPage: nextCursor != "", NextCursor: nextCursor,
	}
	for _, id := range ids {
		url := discoverycontract.TwitterTweetURL(id)
		state.Receipt.Candidates = append(state.Receipt.Candidates, discoverycontract.CandidateEvidence{
			EventID: in.EventID, FixtureID: in.FixtureID, Query: state.Query, SearchAttempt: state.CompletedAttempts + 1,
			TweetURL: url, VideoPageURL: url, TweetText: "goal clip", DurationSeconds: 9,
		})
	}
	return state
}

// twitterAPIWorkflowAck advances only the supplied durable receipt, mirroring the mocked activity contract.
func twitterAPIWorkflowAck(state discoverycontract.TwitterAPISearchState) discoverycontract.TwitterAPISearchState {
	state.LastAcknowledgedRevision = state.Revision
	state.Revision++
	state.PageAttempts = 0
	if state.Receipt.HasNextPage {
		state.SeenCursors = append(state.SeenCursors, state.Cursor)
		state.Cursor = state.Receipt.NextCursor
		state.PagesCompleted++
	} else {
		state.CompletedAttempts++
		state.Cursor, state.PagesCompleted, state.Stopped = "", 0, true
	}
	state.Receipt = nil
	return state
}

// TestEventTwitterAPIReceiptsLaunchAndStoreBeforeNextPage requires receipt acknowledgement to follow every observation write.
func TestEventTwitterAPIReceiptsLaunchAndStoreBeforeNextPage(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := twitterAPIWorkflowEnv(&suite, twitterAPIWorkflowConfig(), discoveryactivity.LoadEventRecoveryStateOutput{}, sdkworkflow.Version(1))
	in := stdDiscoveryInput()
	var state discoverycontract.TwitterAPISearchState
	var downloaded, stored atomic.Int64
	env.SetOnActivityStartedListener(func(info *activity.Info, _ context.Context, _ converter.EncodedValues) {
		if info.ActivityType.Name == "DownloadAndStage" {
			downloaded.Add(1)
		}
	})
	env.SetOnActivityCompletedListener(func(info *activity.Info, _ converter.EncodedValue, err error) {
		if info.ActivityType.Name == "StoreCandidate" && err == nil {
			stored.Add(1)
		}
	})
	env.OnActivity("StartTwitterAPISearch", mock.Anything, mock.Anything).Return(func(_ context.Context, start discoveryactivity.TwitterAPISearchInput) (discoveryactivity.TwitterAPISearchOutput, error) {
		require.Equal(t, in.EventID, start.EventID)
		require.Equal(t, in.FixtureID, start.FixtureID)
		state = twitterAPIWorkflowState(t, start)
		return discoveryactivity.TwitterAPISearchOutput{State: state}, nil
	}).Once()
	fetches := 0
	env.OnActivity("FetchTwitterAPIPage", mock.Anything, mock.Anything).Return(func(_ context.Context, fetch discoveryactivity.FetchTwitterAPIPageInput) (discoveryactivity.FetchTwitterAPIPageOutput, error) {
		require.Equal(t, state.Revision, fetch.ExpectedRevision)
		require.Equal(t, state.OwnerRunID, fetch.RunID)
		fetches++
		if fetches == 1 {
			state = twitterAPIWorkflowPage(state, in, "page-two", "1111111111111111111", "2222222222222222222")
		} else {
			require.Equal(t, "page-two", state.Cursor)
			require.EqualValues(t, 2, downloaded.Load(), "first-page clips must already be launched")
			require.EqualValues(t, 2, stored.Load(), "first-page observations must commit before the next page")
			state = twitterAPIWorkflowPage(state, in, "", "1111111111111111111", "3333333333333333333")
		}
		return discoveryactivity.FetchTwitterAPIPageOutput{State: state}, nil
	}).Twice()
	env.OnActivity("AckTwitterAPIPage", mock.Anything, mock.Anything).Return(func(_ context.Context, ack discoveryactivity.AckTwitterAPIPageInput) (discoveryactivity.TwitterAPISearchOutput, error) {
		require.Equal(t, state.Revision, ack.ExpectedRevision)
		require.Equal(t, state.OwnerRunID, ack.RunID)
		require.False(t, ack.StopSeen)
		want := int64(2)
		if state.Cursor != "" {
			want = 3
		}
		require.Equal(t, want, stored.Load(), "acknowledgement preceded a durable observation")
		state = twitterAPIWorkflowAck(state)
		return discoveryactivity.TwitterAPISearchOutput{State: state}, nil
	}).Twice()
	env.OnActivity("StoreCandidate", mock.Anything, mock.Anything).After(2*time.Second).Return(discoveryactivity.StoreCandidateOutput{Inserted: true}, nil).Times(3)
	env.OnActivity("DownloadAndStage", mock.Anything, mock.Anything).After(5*time.Second).Return(videoactivity.DownloadAndStageOutput{Outcome: videoactivity.OutcomeRejected, RejectReason: "test"}, nil).Times(3)
	env.OnActivity("UpsertCandidateOutcome", mock.Anything, mock.Anything).Return(nil).Times(3)
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
	requireDone(t, env)
	var out ffworkflow.EventWorkflowOutput
	require.NoError(t, env.GetWorkflowResult(&out))
	require.Equal(t, 3, out.CandidatesFound, "a repeated ID must not add another candidate")
	require.Equal(t, 1, out.AttemptsRun)
	env.AssertNumberOfCalls(t, "SearchTweets", 0)
	env.AssertNumberOfCalls(t, "ReleaseFirefox", 0)
	env.AssertExpectations(t)
}

// TestEventTwitterAPILaterPageFailurePreservesCursor retries only the current page without resetting usable or unavailable counters.
func TestEventTwitterAPILaterPageFailurePreservesCursor(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := twitterAPIWorkflowEnv(&suite, twitterAPIWorkflowConfig(), discoveryactivity.LoadEventRecoveryStateOutput{}, sdkworkflow.Version(1))
	in := stdDiscoveryInput()
	var state discoverycontract.TwitterAPISearchState
	env.OnActivity("StartTwitterAPISearch", mock.Anything, mock.Anything).Return(func(_ context.Context, start discoveryactivity.TwitterAPISearchInput) (discoveryactivity.TwitterAPISearchOutput, error) {
		state = twitterAPIWorkflowState(t, start)
		return discoveryactivity.TwitterAPISearchOutput{State: state}, nil
	}).Once()
	fetches := 0
	env.OnActivity("FetchTwitterAPIPage", mock.Anything, mock.Anything).Return(func(_ context.Context, fetch discoveryactivity.FetchTwitterAPIPageInput) (discoveryactivity.FetchTwitterAPIPageOutput, error) {
		require.Equal(t, state.Revision, fetch.ExpectedRevision)
		fetches++
		if fetches == 1 {
			state = twitterAPIWorkflowPage(state, in, "retained-cursor")
		} else {
			require.Equal(t, "retained-cursor", state.Cursor)
			require.Zero(t, state.CompletedAttempts)
			require.Equal(t, 1, state.PagesCompleted)
			switch fetches {
			case 2:
				state.Revision++
				state.RequestsMade++
				state.UnavailableAttempts++
				state.PageAttempts, state.LastErrorClass = 1, "upstream"
			case 3:
				require.Equal(t, 1, state.UnavailableAttempts)
				return discoveryactivity.FetchTwitterAPIPageOutput{State: state, DeferredUntil: env.Now().Add(2 * time.Second)}, nil
			case 4:
				require.Equal(t, 1, state.UnavailableAttempts)
				require.Equal(t, 2, state.RequestsMade)
				state = twitterAPIWorkflowPage(state, in, "")
			}
		}
		return discoveryactivity.FetchTwitterAPIPageOutput{State: state}, nil
	}).Times(4)
	env.OnActivity("AckTwitterAPIPage", mock.Anything, mock.Anything).Return(func(_ context.Context, ack discoveryactivity.AckTwitterAPIPageInput) (discoveryactivity.TwitterAPISearchOutput, error) {
		require.Equal(t, state.Revision, ack.ExpectedRevision)
		state = twitterAPIWorkflowAck(state)
		return discoveryactivity.TwitterAPISearchOutput{State: state}, nil
	}).Twice()
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
	requireDone(t, env)
	var out ffworkflow.EventWorkflowOutput
	require.NoError(t, env.GetWorkflowResult(&out))
	require.Equal(t, 1, out.AttemptsRun)
	require.Equal(t, 1, out.UnavailableAttempts)
	require.Equal(t, twittercontract.ResultRendered, out.LastSearchState)
	require.Equal(t, 3, state.RequestsMade, "quota deferral is not a paid request")
	env.AssertNumberOfCalls(t, "SearchTweets", 0)
	env.AssertNumberOfCalls(t, "ReleaseFirefox", 0)
	env.AssertExpectations(t)
}

// TestEventTwitterAPIRecoveredReceiptClaimsOwnerWithoutRefetch keeps a paid page and its pinned policy across a replacement execution.
func TestEventTwitterAPIRecoveredReceiptClaimsOwnerWithoutRefetch(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	cfg := twitterAPIWorkflowConfig()
	in := stdDiscoveryInput()
	start := discoveryactivity.TwitterAPISearchInput{RunID: "prior-run", WorkflowID: "prior-workflow", Query: "(salah OR Liverpool) filter:videos",
		Window: twittercontract.SearchWindow{EarliestTweetAt: time.Date(2026, 9, 9, 19, 57, 0, 0, time.UTC)},
		Policy: discoverycontract.TwitterAPISearchPolicy{MaxAttempts: 1, MaxUnavailableAttempts: 3, AttemptSpacing: time.Minute, MaxPages: 3, MaxPageAttempts: 2,
			RequestTimeout: 35 * time.Second, RequestInterval: 6 * time.Second, MaxDuration: 12 * time.Minute}}
	state := twitterAPIWorkflowPage(twitterAPIWorkflowState(t, start, start.Query), in, "", "4444444444444444444")
	state.Revision = 8
	pinned := state
	cfg.TwitterAPIEnabled, cfg.TwitterAPIMaxPages, cfg.MaxAgeMinutes = false, 2, 9
	env := twitterAPIWorkflowEnv(&suite, cfg, discoveryactivity.LoadEventRecoveryStateOutput{TwitterAPI: &pinned, Window: &start.Window}, sdkworkflow.Version(1))
	env.OnActivity("StartTwitterAPISearch", mock.Anything, mock.Anything).Return(func(_ context.Context, claim discoveryactivity.TwitterAPISearchInput) (discoveryactivity.TwitterAPISearchOutput, error) {
		require.Equal(t, "prior-run", claim.ExpectedOwnerRunID)
		require.EqualValues(t, 8, claim.ExpectedRevision)
		require.NotEqual(t, "prior-run", claim.RunID)
		require.Equal(t, pinned.Query, claim.Query)
		require.Equal(t, pinned.EarliestTweetAt, claim.Window.EarliestTweetAt)
		require.Equal(t, 2, claim.Policy.MaxPages, "new config is only an initialization proposal")
		state.OwnerRunID, state.Revision = claim.RunID, 9
		return discoveryactivity.TwitterAPISearchOutput{State: state}, nil
	}).Once()
	env.OnActivity("AckTwitterAPIPage", mock.Anything, mock.Anything).Return(func(_ context.Context, ack discoveryactivity.AckTwitterAPIPageInput) (discoveryactivity.TwitterAPISearchOutput, error) {
		require.Equal(t, state.OwnerRunID, ack.RunID)
		require.EqualValues(t, 9, ack.ExpectedRevision)
		require.Equal(t, pinned.Policy, state.Policy)
		state = twitterAPIWorkflowAck(state)
		return discoveryactivity.TwitterAPISearchOutput{State: state}, nil
	}).Once()
	env.OnActivity("StoreCandidate", mock.Anything, pinned.Receipt.Candidates[0]).Return(discoveryactivity.StoreCandidateOutput{Inserted: true}, nil).Once()
	env.OnActivity("DownloadAndStage", mock.Anything, mock.Anything).Return(videoactivity.DownloadAndStageOutput{Outcome: videoactivity.OutcomeRejected, RejectReason: "test"}, nil).Once()
	env.OnActivity("UpsertCandidateOutcome", mock.Anything, mock.Anything).Return(nil).Once()
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
	requireDone(t, env)
	env.AssertNumberOfCalls(t, "FetchTwitterAPIPage", 0)
	env.AssertNumberOfCalls(t, "SearchTweets", 0)
	env.AssertNumberOfCalls(t, "ReleaseFirefox", 0)
	env.AssertExpectations(t)
}

// TestEventTwitterAPILostCompletionReloadsPaidReceipt does not repeat a request whose activity completion was lost.
func TestEventTwitterAPILostCompletionReloadsPaidReceipt(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := twitterAPIWorkflowEnv(&suite, twitterAPIWorkflowConfig(), discoveryactivity.LoadEventRecoveryStateOutput{}, sdkworkflow.Version(1))
	in := stdDiscoveryInput()
	var state discoverycontract.TwitterAPISearchState
	starts := 0
	env.OnActivity("StartTwitterAPISearch", mock.Anything, mock.Anything).Return(func(_ context.Context, start discoveryactivity.TwitterAPISearchInput) (discoveryactivity.TwitterAPISearchOutput, error) {
		starts++
		if starts == 1 {
			state = twitterAPIWorkflowState(t, start)
		} else {
			require.Equal(t, state.OwnerRunID, start.RunID)
			require.Equal(t, state.Query, start.Query)
			require.Equal(t, state.Policy, start.Policy)
			require.Equal(t, state.EarliestTweetAt, start.Window.EarliestTweetAt)
			require.NotNil(t, state.Receipt)
		}
		return discoveryactivity.TwitterAPISearchOutput{State: state}, nil
	}).Twice()
	env.OnActivity("FetchTwitterAPIPage", mock.Anything, mock.Anything).Return(func(_ context.Context, fetch discoveryactivity.FetchTwitterAPIPageInput) (discoveryactivity.FetchTwitterAPIPageOutput, error) {
		require.Equal(t, state.Revision, fetch.ExpectedRevision)
		state = twitterAPIWorkflowPage(state, in, "", "6666666666666666666")
		return discoveryactivity.FetchTwitterAPIPageOutput{}, errors.New("activity completion lost after receipt commit")
	}).Once()
	env.OnActivity("AckTwitterAPIPage", mock.Anything, mock.Anything).Return(func(_ context.Context, ack discoveryactivity.AckTwitterAPIPageInput) (discoveryactivity.TwitterAPISearchOutput, error) {
		require.Equal(t, state.Revision, ack.ExpectedRevision)
		state = twitterAPIWorkflowAck(state)
		return discoveryactivity.TwitterAPISearchOutput{State: state}, nil
	}).Once()
	env.OnActivity("StoreCandidate", mock.Anything, mock.Anything).Return(discoveryactivity.StoreCandidateOutput{Inserted: true}, nil).Once()
	env.OnActivity("DownloadAndStage", mock.Anything, mock.Anything).Return(videoactivity.DownloadAndStageOutput{Outcome: videoactivity.OutcomeRejected, RejectReason: "test"}, nil).Once()
	env.OnActivity("UpsertCandidateOutcome", mock.Anything, mock.Anything).Return(nil).Once()
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
	requireDone(t, env)
	require.Equal(t, 1, state.RequestsMade)
	env.AssertNumberOfCalls(t, "SearchTweets", 0)
	env.AssertNumberOfCalls(t, "ReleaseFirefox", 0)
	env.AssertExpectations(t)
}

// TestEventTwitterAPIQuotaDeferralsUseTimers preserves counters and exits promptly if a deferred workflow is canceled.
func TestEventTwitterAPIQuotaDeferralsUseTimers(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		t.Run(map[bool]string{false: "resume", true: "cancel"}[cancel], func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			env := twitterAPIWorkflowEnv(&suite, twitterAPIWorkflowConfig(), discoveryactivity.LoadEventRecoveryStateOutput{}, sdkworkflow.Version(1))
			in, began := stdDiscoveryInput(), env.Now()
			var state discoverycontract.TwitterAPISearchState
			env.OnActivity("StartTwitterAPISearch", mock.Anything, mock.Anything).Return(func(_ context.Context, start discoveryactivity.TwitterAPISearchInput) (discoveryactivity.TwitterAPISearchOutput, error) {
				state = twitterAPIWorkflowState(t, start)
				return discoveryactivity.TwitterAPISearchOutput{State: state}, nil
			}).Once()
			fetches := 0
			env.OnActivity("FetchTwitterAPIPage", mock.Anything, mock.Anything).Return(func(_ context.Context, fetch discoveryactivity.FetchTwitterAPIPageInput) (discoveryactivity.FetchTwitterAPIPageOutput, error) {
				require.Equal(t, state.Revision, fetch.ExpectedRevision)
				fetches++
				if fetches <= 2 {
					require.Zero(t, state.CompletedAttempts)
					require.Zero(t, state.UnavailableAttempts)
					require.Zero(t, state.RequestsMade)
					return discoveryactivity.FetchTwitterAPIPageOutput{State: state, DeferredUntil: env.Now().Add(6 * time.Second)}, nil
				}
				state = twitterAPIWorkflowPage(state, in, "")
				return discoveryactivity.FetchTwitterAPIPageOutput{State: state}, nil
			})
			if cancel {
				env.RegisterDelayedCallback(env.CancelWorkflow, 3*time.Second)
			} else {
				env.OnActivity("AckTwitterAPIPage", mock.Anything, mock.Anything).Return(func(_ context.Context, _ discoveryactivity.AckTwitterAPIPageInput) (discoveryactivity.TwitterAPISearchOutput, error) {
					state = twitterAPIWorkflowAck(state)
					return discoveryactivity.TwitterAPISearchOutput{State: state}, nil
				}).Once()
			}
			env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
			if cancel {
				requireCanceled(t, env)
				require.Equal(t, 1, fetches)
				env.AssertNumberOfCalls(t, "AckTwitterAPIPage", 0)
				env.AssertNumberOfCalls(t, "MarkDownstreamComplete", 0)
			} else {
				requireDone(t, env)
				require.Equal(t, 3, fetches)
				require.GreaterOrEqual(t, env.Now().Sub(began), 12*time.Second)
				require.Equal(t, 1, state.CompletedAttempts)
				require.Zero(t, state.UnavailableAttempts)
				require.Equal(t, 1, state.RequestsMade)
			}
			env.AssertNumberOfCalls(t, "SearchTweets", 0)
			env.AssertNumberOfCalls(t, "ReleaseFirefox", 0)
			env.AssertExpectations(t)
		})
	}
}

// TestEventTwitterAPILegacyMarkerRetainsBrowserActivity prevents a source flag from rewriting recorded browser commands.
func TestEventTwitterAPILegacyMarkerRetainsBrowserActivity(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	cfg := twitterAPIWorkflowConfig()
	cfg.FleetEnabled = false
	env := twitterAPIWorkflowEnv(&suite, cfg, discoveryactivity.LoadEventRecoveryStateOutput{}, sdkworkflow.DefaultVersion)
	env.OnActivity("SearchTweets", mock.Anything, mock.Anything).Return(discoveryactivity.SearchTweetsOutput{ResultState: twittercontract.ResultRendered, StopReason: "age"}, nil).Once()
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, stdDiscoveryInput())
	requireDone(t, env)
	env.AssertNumberOfCalls(t, "StartTwitterAPISearch", 0)
	env.AssertNumberOfCalls(t, "FetchTwitterAPIPage", 0)
	env.AssertNumberOfCalls(t, "AckTwitterAPIPage", 0)
	env.AssertExpectations(t)
}

// TestEventTwitterAPIOutageStillJoinsESPN keeps the independent native source and its candidate drain alive after API exhaustion.
func TestEventTwitterAPIOutageStillJoinsESPN(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	cfg := twitterAPIWorkflowConfig()
	cfg.ESPNEnabled = true
	env := twitterAPIWorkflowEnv(&suite, cfg, discoveryactivity.LoadEventRecoveryStateOutput{}, sdkworkflow.Version(1))
	env.RegisterActivity(&discoveryactivity.ESPNActivities{})
	in := stdDiscoveryInput()
	var state discoverycontract.TwitterAPISearchState
	env.OnActivity("StartTwitterAPISearch", mock.Anything, mock.Anything).Return(func(_ context.Context, start discoveryactivity.TwitterAPISearchInput) (discoveryactivity.TwitterAPISearchOutput, error) {
		state = twitterAPIWorkflowState(t, start)
		return discoveryactivity.TwitterAPISearchOutput{State: state}, nil
	}).Once()
	env.OnActivity("FetchTwitterAPIPage", mock.Anything, mock.Anything).Return(func(_ context.Context, _ discoveryactivity.FetchTwitterAPIPageInput) (discoveryactivity.FetchTwitterAPIPageOutput, error) {
		state.Revision++
		state.UnavailableAttempts, state.RequestsMade, state.LastErrorClass, state.Stopped = 3, 3, "upstream", true
		return discoveryactivity.FetchTwitterAPIPageOutput{State: state}, nil
	}).Once()
	evidence := discoverycontract.CandidateEvidence{EventID: in.EventID, FixtureID: in.FixtureID, SearchAttempt: 1, Query: "espn:fixture:401882799",
		TweetURL: discoverycontract.ESPNPageURL("50550290"), VideoPageURL: discoverycontract.ESPNPageURL("50550290"),
		Reference: &discoverycontract.CandidateReference{Source: discoverycontract.CandidateSourceESPN, ID: "50550290", MatchID: "401882799", PlayID: "55461856"}}
	env.OnActivity("SearchESPN", mock.Anything, mock.Anything).After(5*time.Second).Return(discoveryactivity.SearchESPNOutput{Candidates: []discoverycontract.CandidateEvidence{evidence}}, nil).Once()
	env.OnActivity("RecordESPNProgress", mock.Anything, mock.Anything).Return(nil).Once()
	env.OnActivity("StoreCandidate", mock.Anything, evidence).Return(discoveryactivity.StoreCandidateOutput{Inserted: true}, nil).Once()
	env.OnActivity("DownloadAndStage", mock.Anything, mock.MatchedBy(func(download videoactivity.DownloadAndStageInput) bool {
		return download.Reference != nil && *download.Reference == *evidence.Reference
	})).After(3*time.Second).
		Return(videoactivity.DownloadAndStageOutput{Outcome: videoactivity.OutcomeRejected, RejectReason: "test"}, nil).Once()
	env.OnActivity("UpsertCandidateOutcome", mock.Anything, mock.Anything).Return(nil).Once()
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
	requireDone(t, env)
	var out ffworkflow.EventWorkflowOutput
	require.NoError(t, env.GetWorkflowResult(&out))
	require.True(t, out.Completed)
	require.True(t, out.SearchOutageExhausted)
	require.Equal(t, 1, out.CandidatesFound)
	require.Equal(t, 3, out.UnavailableAttempts)
	env.AssertNumberOfCalls(t, "SearchTweets", 0)
	env.AssertNumberOfCalls(t, "ReleaseFirefox", 0)
	env.AssertExpectations(t)
}

// TestEventTwitterAPIObservationFailureLeavesReceiptAndDrainsWork forbids acknowledgement or completion after an observation write fails.
func TestEventTwitterAPIObservationFailureLeavesReceiptAndDrainsWork(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := twitterAPIWorkflowEnv(&suite, twitterAPIWorkflowConfig(), discoveryactivity.LoadEventRecoveryStateOutput{}, sdkworkflow.Version(1))
	in, began := stdDiscoveryInput(), env.Now()
	var state discoverycontract.TwitterAPISearchState
	env.OnActivity("StartTwitterAPISearch", mock.Anything, mock.Anything).Return(func(_ context.Context, start discoveryactivity.TwitterAPISearchInput) (discoveryactivity.TwitterAPISearchOutput, error) {
		state = twitterAPIWorkflowState(t, start)
		return discoveryactivity.TwitterAPISearchOutput{State: state}, nil
	}).Once()
	env.OnActivity("FetchTwitterAPIPage", mock.Anything, mock.Anything).Return(func(_ context.Context, _ discoveryactivity.FetchTwitterAPIPageInput) (discoveryactivity.FetchTwitterAPIPageOutput, error) {
		state = twitterAPIWorkflowPage(state, in, "next-page", "5555555555555555555")
		return discoveryactivity.FetchTwitterAPIPageOutput{State: state}, nil
	}).Once()
	env.OnActivity("StoreCandidate", mock.Anything, mock.Anything).Return(discoveryactivity.StoreCandidateOutput{}, errors.New("observation write unavailable")).Times(discoveryPGRetryAttemptsForTest)
	env.OnActivity("DownloadAndStage", mock.Anything, mock.Anything).After(30*time.Second).
		Return(videoactivity.DownloadAndStageOutput{Outcome: videoactivity.OutcomeRejected, RejectReason: "test"}, nil).Once()
	env.OnActivity("UpsertCandidateOutcome", mock.Anything, mock.Anything).Return(nil).Once()
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
	require.ErrorContains(t, env.GetWorkflowError(), "observation write unavailable")
	require.True(t, env.IsWorkflowCompleted())
	require.NotNil(t, state.Receipt, "the paid receipt must remain recoverable")
	require.GreaterOrEqual(t, env.Now().Sub(began), 30*time.Second, "already-launched candidate work must drain")
	env.AssertNumberOfCalls(t, "AckTwitterAPIPage", 0)
	env.AssertNumberOfCalls(t, "MarkDownstreamComplete", 0)
	env.AssertNumberOfCalls(t, "SearchTweets", 0)
	env.AssertNumberOfCalls(t, "ReleaseFirefox", 0)
	env.AssertExpectations(t)
}
