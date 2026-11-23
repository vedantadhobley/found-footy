// Fresh-head workflow coverage preserves owned candidates and finite budgets after a bad continuation exhausts its retry burst.
package workflow_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"
	sdkworkflow "go.temporal.io/sdk/workflow"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	ffworkflow "github.com/vedantadhobley/found-footy/internal/workflow"
)

// TestEventTwitterAPIFailedContinuationYieldsFreshHead proves that exhausted
// continuation retries cannot hide later head results or reset event allowance.
func TestEventTwitterAPIFailedContinuationYieldsFreshHead(t *testing.T) {
	for _, mode := range []string{"recover", "unavailable_budget", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			env := twitterAPIWorkflowEnv(&suite, twitterAPIWorkflowConfig(), discoveryactivity.LoadEventRecoveryStateOutput{}, sdkworkflow.Version(1))
			in := stdDiscoveryInput()
			const oldID1, oldID2, newID = "1111111111111111111", "2222222222222222222", "3333333333333333333"
			var state, pinned discoverycontract.TwitterAPISearchState
			var ownershipMu sync.Mutex
			stores, downloads := make(map[string]int), make(map[string]int)
			var fastWaits, cadenceWaits atomic.Int64
			env.SetOnTimerScheduledListener(func(_ string, duration time.Duration) {
				switch duration {
				case 6 * time.Second:
					fastWaits.Add(1)
				case time.Minute:
					cadenceWaits.Add(1)
				}
			})
			env.OnActivity("StartTwitterAPISearch", mock.Anything, mock.Anything).Return(
				func(_ context.Context, start discoveryactivity.TwitterAPISearchInput) (discoveryactivity.TwitterAPISearchOutput, error) {
					state = twitterAPIWorkflowState(t, start)
					state.DeadlineAt = env.Now().Add(state.Policy.MaxDuration)
					pinned = state
					return discoveryactivity.TwitterAPISearchOutput{State: state}, nil
				}).Once()
			fetches := 0
			env.OnActivity("FetchTwitterAPIPage", mock.Anything, mock.Anything).Return(
				func(_ context.Context, fetch discoveryactivity.FetchTwitterAPIPageInput) (discoveryactivity.FetchTwitterAPIPageOutput, error) {
					require.Equal(t, state.Revision, fetch.ExpectedRevision)
					require.Equal(t, pinned.OwnerRunID, fetch.RunID)
					require.Equal(t, pinned.Query, state.Query)
					require.Equal(t, pinned.EarliestTweetAt, state.EarliestTweetAt)
					require.Equal(t, pinned.DeadlineAt, state.DeadlineAt)
					require.Equal(t, pinned.Policy, state.Policy)
					require.Equal(t, pinned.MaxRequests, state.MaxRequests)
					fetches++
					switch fetches {
					case 1:
						state = twitterAPIWorkflowPage(state, in, "bad-continuation", oldID1, oldID2)
					case 2:
						require.Equal(t, "bad-continuation", state.Cursor)
						require.Equal(t, 1, state.PagesCompleted)
						state.Revision++
						state.RequestsMade++
						state.UnavailableAttempts++
						state.PageAttempts, state.LastErrorClass = 1, "upstream"
						state.NextRequestAt = env.Now().Add(6 * time.Second)
					case 3:
						require.Equal(t, "bad-continuation", state.Cursor, "the first failure retains its bounded retry")
						require.Equal(t, 1, state.UnavailableAttempts)
						require.Equal(t, 2, state.RequestsMade)
						return discoveryactivity.FetchTwitterAPIPageOutput{State: state, DeferredUntil: state.NextRequestAt}, nil
					case 4:
						require.False(t, env.Now().Before(state.NextRequestAt), "fast retry must wait for its durable timer")
						require.Equal(t, "bad-continuation", state.Cursor)
						require.Equal(t, 1, state.PageAttempts)
						// The activity has spent the second continuation request. Only
						// page-local traversal resets; this scan is not a usable attempt.
						state.Revision++
						state.RequestsMade++
						state.UnavailableAttempts++
						state.PageAttempts++
						require.Equal(t, state.Policy.MaxPageAttempts, state.PageAttempts)
						state.Cursor, state.PagesCompleted, state.PageAttempts = "", 0, 0
						state.SeenCursors, state.AllowSeenStop, state.LastErrorClass = nil, false, "upstream"
						state.NextRequestAt = env.Now().Add(state.Policy.AttemptSpacing)
					case 5:
						require.Empty(t, state.Cursor)
						require.Empty(t, state.SeenCursors)
						require.Zero(t, state.PagesCompleted)
						require.Zero(t, state.PageAttempts)
						require.Zero(t, state.CompletedAttempts, "a failed scan cannot consume the usable-search budget")
						require.Equal(t, 2, state.UnavailableAttempts)
						require.Equal(t, 3, state.RequestsMade)
						require.EqualValues(t, 2, state.LastAcknowledgedRevision, "the prior paid page stays acknowledged")
						ownershipMu.Lock()
						firstOwned, secondOwned := stores[discoverycontract.TwitterTweetURL(oldID1)], stores[discoverycontract.TwitterTweetURL(oldID2)]
						ownershipMu.Unlock()
						require.Equal(t, 1, firstOwned)
						require.Equal(t, 1, secondOwned)
						return discoveryactivity.FetchTwitterAPIPageOutput{State: state, DeferredUntil: state.NextRequestAt}, nil
					case 6:
						require.False(t, env.Now().Before(state.NextRequestAt), "a fresh head must wait for normal cadence")
						require.Empty(t, state.Cursor, "a later request must start from the fresh head")
						require.False(t, state.AllowSeenStop, "a failed partial scan cannot authorize the seen shortcut")
						require.Equal(t, 2, state.UnavailableAttempts)
						require.Zero(t, state.CompletedAttempts)
						if mode == "recover" {
							state = twitterAPIWorkflowPage(state, in, "", oldID1, oldID2, newID)
						} else {
							state.Revision++
							state.RequestsMade++
							state.UnavailableAttempts++
							state.PageAttempts, state.Stopped = 1, true
						}
					default:
						t.Errorf("unexpected fetch after finite outcome: %d", fetches)
						state.Stopped = true
					}
					return discoveryactivity.FetchTwitterAPIPageOutput{State: state}, nil
				})
			acks := 0
			env.OnActivity("AckTwitterAPIPage", mock.Anything, mock.Anything).Return(
				func(_ context.Context, ack discoveryactivity.AckTwitterAPIPageInput) (discoveryactivity.TwitterAPISearchOutput, error) {
					require.Equal(t, state.Revision, ack.ExpectedRevision)
					require.False(t, ack.StopSeen)
					acks++
					state = twitterAPIWorkflowAck(state)
					return discoveryactivity.TwitterAPISearchOutput{State: state}, nil
				})
			wantCandidates := 2
			if mode == "recover" {
				wantCandidates = 3
			}
			env.OnActivity("StoreCandidate", mock.Anything, mock.Anything).Return(
				func(_ context.Context, evidence discoveryactivity.StoreCandidateInput) (discoveryactivity.StoreCandidateOutput, error) {
					ownershipMu.Lock()
					defer ownershipMu.Unlock()
					stores[evidence.TweetURL]++
					return discoveryactivity.StoreCandidateOutput{Inserted: true}, nil
				}).Times(wantCandidates)
			env.OnActivity("DownloadAndStage", mock.Anything, mock.Anything).Return(
				func(_ context.Context, download videoactivity.DownloadAndStageInput) (videoactivity.DownloadAndStageOutput, error) {
					ownershipMu.Lock()
					defer ownershipMu.Unlock()
					downloads[download.TweetURL]++
					return videoactivity.DownloadAndStageOutput{Outcome: videoactivity.OutcomeRejected, RejectReason: "test"}, nil
				}).Times(wantCandidates)
			env.OnActivity("UpsertCandidateOutcome", mock.Anything, mock.Anything).Return(nil).Times(wantCandidates)
			if mode == "cancel" {
				env.RegisterDelayedCallback(env.CancelWorkflow, 30*time.Second)
			}
			env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
			if mode == "cancel" {
				requireCanceled(t, env)
				require.Equal(t, 5, fetches)
				require.Equal(t, 1, acks)
				require.Zero(t, state.CompletedAttempts)
				require.Equal(t, 2, state.UnavailableAttempts)
				env.AssertNumberOfCalls(t, "MarkDownstreamComplete", 0)
			} else {
				requireDone(t, env)
				var out ffworkflow.EventWorkflowOutput
				require.NoError(t, env.GetWorkflowResult(&out))
				require.Equal(t, 6, fetches)
				require.Equal(t, wantCandidates, out.CandidatesFound)
				if mode == "recover" {
					require.Equal(t, 2, acks)
					require.Equal(t, 1, out.AttemptsRun)
					require.Equal(t, 2, out.UnavailableAttempts)
					require.False(t, out.SearchOutageExhausted)
				} else {
					require.Equal(t, 1, acks)
					require.Zero(t, out.AttemptsRun)
					require.Equal(t, 3, out.UnavailableAttempts)
					require.True(t, out.SearchOutageExhausted)
				}
				require.Equal(t, 4, state.RequestsMade, "deferrals do not spend a physical request")
			}
			require.EqualValues(t, 1, fastWaits.Load())
			require.EqualValues(t, 1, cadenceWaits.Load())
			require.Equal(t, pinned.MaxRequests, state.MaxRequests)
			require.LessOrEqual(t, state.RequestsMade, state.MaxRequests)
			for _, id := range []string{oldID1, oldID2} {
				url := discoverycontract.TwitterTweetURL(id)
				require.Equal(t, 1, stores[url], "owned IDs cannot gain another observation")
				require.Equal(t, 1, downloads[url], "owned IDs cannot restart candidate processing")
			}
			if mode == "recover" {
				url := discoverycontract.TwitterTweetURL(newID)
				require.Equal(t, 1, stores[url])
				require.Equal(t, 1, downloads[url])
			}
			env.AssertNumberOfCalls(t, "SearchTweets", 0)
			env.AssertNumberOfCalls(t, "ReleaseFirefox", 0)
			env.AssertExpectations(t)
		})
	}
}
