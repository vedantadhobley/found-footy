// Live acquisition regressions preserve immediate clip intake, exact receipt recovery and legacy source selection.
package workflow_test

import (
	"context"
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
	ffworkflow "github.com/vedantadhobley/found-footy/internal/workflow"
)

const liveTwitterChangeID = "ff-114-twitter-live-windows-v1"

// TestEventTwitterLiveStreamsBeforePagingAndSkipsOwnedIDs protects the low-latency consumer boundary.
func TestEventTwitterLiveStreamsBeforePagingAndSkipsOwnedIDs(t *testing.T) {
	const mp4 = "https://video.twimg.com/amplify_video/123/vid/avc1/1280x720/test.mp4?tag=12"
	for _, lostCompletion := range []bool{false, true} {
		t.Run(map[bool]string{false: "normal", true: "saved-response-recovery"}[lostCompletion], func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			policy := discoverycontract.DefaultTwitterLivePolicy(100*time.Millisecond, 35*time.Second)
			if lostCompletion {
				policy.Provider = discoverycontract.TwitterProviderSocialData
			}
			cfg := twitterAPIWorkflowConfig()
			cfg.TwitterLivePolicy = &policy
			env := twitterAPIWorkflowEnv(&suite, cfg, discoveryactivity.LoadEventRecoveryStateOutput{TwitterLivePolicy: &policy}, sdkworkflow.Version(1))
			env.OnGetVersion(liveTwitterChangeID, sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).Return(sdkworkflow.Version(1)).Once()
			in := stdDiscoveryInput()
			startedAt := time.Date(2026, 9, 9, 20, 0, 0, 0, time.UTC)
			env.SetStartTime(startedAt)
			var state discoverycontract.TwitterLiveSearchState
			var downloads, observations atomic.Int64
			env.SetOnActivityStartedListener(func(info *activity.Info, _ context.Context, _ converter.EncodedValues) {
				if info.ActivityType.Name == "DownloadAndStage" {
					downloads.Add(1)
				}
			})
			env.SetOnActivityCompletedListener(func(info *activity.Info, _ converter.EncodedValue, err error) {
				if info.ActivityType.Name == "StoreCandidate" && err == nil {
					observations.Add(1)
				}
			})
			starts := 0
			env.OnActivity("StartTwitterLiveSearch", mock.Anything, mock.Anything).Return(func(_ context.Context, start discoveryactivity.TwitterLiveSearchInput) (discoveryactivity.TwitterLiveSearchOutput, error) {
				starts++
				require.Equal(t, policy.Provider, start.Policy.Provider)
				if starts == 1 {
					var err error
					state, err = discoverycontract.NewTwitterLiveSearch(strings.Repeat("a", 64), start.Query, start.Window.EarliestTweetAt, startedAt, start.Policy)
					require.NoError(t, err)
					state.OwnerRunID = start.RunID
				} else {
					require.NotNil(t, state.Receipt, "lost completion must restore the already-paid page")
				}
				return discoveryactivity.TwitterLiveSearchOutput{State: state.Clone()}, nil
			}).Times(map[bool]int{false: 1, true: 2}[lostCompletion])
			fetches := 0
			env.OnActivity("FetchTwitterLivePage", mock.Anything, mock.Anything).Return(func(_ context.Context, fetch discoveryactivity.FetchTwitterLivePageInput) (discoveryactivity.FetchTwitterLivePageOutput, error) {
				require.Equal(t, state.Revision, fetch.ExpectedRevision)
				fetches++
				if fetches == 3 {
					_, err := state.Prepare(state.DeadlineAt)
					require.NoError(t, err)
					state.Revision++
					return discoveryactivity.FetchTwitterLivePageOutput{State: state.Clone()}, nil
				}
				if fetches == 2 {
					require.EqualValues(t, 2, downloads.Load(), "first-page downloads must precede the next page")
					require.EqualValues(t, 2, observations.Load(), "candidate ownership must precede cursor advancement")
				}
				_, err := state.Prepare(startedAt)
				require.NoError(t, err)
				require.NoError(t, state.Reserve(startedAt))
				state.Revision++
				state.RequestInFlight = false
				w := state.ActiveWindow()
				ids := []string{"1111111111111111111", "2222222222222222222"}
				if fetches == 2 {
					ids[1] = "3333333333333333333"
				}
				r := &discoverycontract.TwitterLivePageReceipt{WindowOrdinal: w.Ordinal, RawReturnedCount: 2, BoundsValid: true,
					Page: discoverycontract.TwitterAPIPageReceipt{TweetsParsed: 2, VideoTweetIDs: ids, ReceivedAt: startedAt, HasNextPage: fetches == 1}}
				if r.Page.HasNextPage {
					r.Page.NextCursor = "second-page"
				}
				for _, id := range ids {
					url := discoverycontract.TwitterTweetURL(id)
					r.Witnesses = append(r.Witnesses, discoverycontract.TwitterLiveTweetWitness{ID: id, CreatedAt: startedAt.Add(-30 * time.Second)})
					r.Page.Candidates = append(r.Page.Candidates, discoverycontract.CandidateEvidence{EventID: in.EventID, FixtureID: in.FixtureID,
						Query: w.Query, SearchAttempt: w.Ordinal, TweetURL: url, VideoPageURL: mp4, TweetText: "goal", DurationSeconds: 9})
				}
				state.Receipt = r
				state.Revision++
				if lostCompletion && fetches == 1 {
					return discoveryactivity.FetchTwitterLivePageOutput{}, context.DeadlineExceeded
				}
				return discoveryactivity.FetchTwitterLivePageOutput{State: state.Clone()}, nil
			}).Times(3)
			env.OnActivity("AckTwitterLivePage", mock.Anything, mock.Anything).Return(func(_ context.Context, ack discoveryactivity.AckTwitterLivePageInput) (discoveryactivity.TwitterLiveSearchOutput, error) {
				require.Equal(t, state.Revision, ack.ExpectedRevision)
				require.Equal(t, state.Receipt.WindowOrdinal, ack.WindowOrdinal)
				require.NoError(t, state.Acknowledge(startedAt))
				state.Revision++
				return discoveryactivity.TwitterLiveSearchOutput{State: state.Clone()}, nil
			}).Twice()
			env.OnActivity("StoreCandidate", mock.Anything, mock.MatchedBy(func(e discoverycontract.CandidateEvidence) bool {
				return e.ValidTwitterAPIItem() && e.VideoPageURL == mp4
			})).After(2*time.Second).Return(discoveryactivity.StoreCandidateOutput{Inserted: true}, nil).Times(3)
			env.OnActivity("DownloadAndStage", mock.Anything, mock.MatchedBy(func(d videoactivity.DownloadAndStageInput) bool {
				return d.TwitterMP4 != nil && d.TwitterMP4.URL == mp4 && d.TwitterMP4.DurationSeconds == 9
			})).After(5*time.Second).Return(videoactivity.DownloadAndStageOutput{Outcome: videoactivity.OutcomeRejected, RejectReason: "test"}, nil).Times(3)
			env.OnActivity("UpsertCandidateOutcome", mock.Anything, mock.Anything).Return(nil).Times(3)
			env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
			require.NoError(t, env.GetWorkflowError())
			var out ffworkflow.EventWorkflowOutput
			require.NoError(t, env.GetWorkflowResult(&out))
			require.Equal(t, 3, out.CandidatesFound)
			require.Equal(t, 2, out.TwitterAcquisition.RequestsMade, "recovery must not spend another request")
			require.Equal(t, 4, out.TwitterAcquisition.ReturnedItems)
			require.False(t, out.SearchOutageExhausted, "unresolved ranges must not masquerade as an outage")
			env.AssertNotCalled(t, "StartTwitterAPISearch", mock.Anything, mock.Anything)
			env.AssertNotCalled(t, "SearchTweets", mock.Anything, mock.Anything)
			env.AssertExpectations(t)
		})
	}
}

// TestEventTwitterScheduledLiveUsesPinnedIrregularTimers proves configuration
// replacement cannot change the recorded opportunities or append a catch-up.
func TestEventTwitterScheduledLiveUsesPinnedIrregularTimers(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	minutes := []int{0, 1, 2, 4, 6, 9, 12, 16, 20}
	policy, err := discoverycontract.ScheduledTwitterLivePolicy(minutes, 100*time.Millisecond, 35*time.Second)
	require.NoError(t, err)
	replacement, err := discoverycontract.ScheduledTwitterLivePolicy([]int{0, 3, 6, 15, 30}, time.Second, 10*time.Second)
	require.NoError(t, err)
	cfg := twitterAPIWorkflowConfig()
	cfg.TwitterLivePolicy = &replacement
	env := twitterAPIWorkflowEnv(&suite, cfg, discoveryactivity.LoadEventRecoveryStateOutput{TwitterLivePolicy: &policy}, sdkworkflow.Version(1))
	env.OnGetVersion(liveTwitterChangeID, sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).Return(sdkworkflow.Version(1)).Once()
	startedAt := time.Date(2026, 9, 9, 20, 0, 0, 0, time.UTC)
	env.SetStartTime(startedAt)
	var state discoverycontract.TwitterLiveSearchState
	var observedMinutes []int
	env.OnActivity("StartTwitterLiveSearch", mock.Anything, mock.Anything).Return(func(_ context.Context, in discoveryactivity.TwitterLiveSearchInput) (discoveryactivity.TwitterLiveSearchOutput, error) {
		require.Equal(t, policy, in.Policy, "recovery's pinned schedule wins over fresh configuration")
		var err error
		state, err = discoverycontract.NewTwitterLiveSearch(strings.Repeat("a", 64), in.Query, in.Window.EarliestTweetAt, startedAt, in.Policy)
		require.NoError(t, err)
		state.OwnerRunID = in.RunID
		require.Equal(t, startedAt.Add(22*time.Minute), state.DeadlineAt)
		return discoveryactivity.TwitterLiveSearchOutput{State: state.Clone()}, nil
	}).Once()
	env.OnActivity("FetchTwitterLivePage", mock.Anything, mock.Anything).Return(func(_ context.Context, in discoveryactivity.FetchTwitterLivePageInput) (discoveryactivity.FetchTwitterLivePageOutput, error) {
		require.Equal(t, state.Revision, in.ExpectedRevision)
		now := env.Now().UTC()
		due, err := state.Prepare(now)
		require.NoError(t, err)
		if !due.IsZero() {
			return discoveryactivity.FetchTwitterLivePageOutput{State: state.Clone(), DeferredUntil: due}, nil
		}
		require.False(t, state.Stopped)
		require.NoError(t, state.Reserve(now))
		state.Revision++
		state.RequestInFlight = false
		w := state.ActiveWindow()
		require.Equal(t, w.DueAt, now, "Temporal must wait for the next pinned offset")
		observedMinutes = append(observedMinutes, int(now.Sub(startedAt)/time.Minute))
		state.Receipt = &discoverycontract.TwitterLivePageReceipt{
			WindowOrdinal: w.Ordinal, BoundsValid: true,
			Page: discoverycontract.TwitterAPIPageReceipt{ReceivedAt: now},
		}
		state.Revision++
		return discoveryactivity.FetchTwitterLivePageOutput{State: state.Clone()}, nil
	}).Times(2*len(minutes) - 1)
	env.OnActivity("AckTwitterLivePage", mock.Anything, mock.Anything).Return(func(_ context.Context, in discoveryactivity.AckTwitterLivePageInput) (discoveryactivity.TwitterLiveSearchOutput, error) {
		require.Equal(t, state.Revision, in.ExpectedRevision)
		require.Equal(t, state.Receipt.WindowOrdinal, in.WindowOrdinal)
		require.NoError(t, state.Acknowledge(env.Now()))
		state.Revision++
		return discoveryactivity.TwitterLiveSearchOutput{State: state.Clone()}, nil
	}).Times(len(minutes))
	env.ExecuteWorkflow(ffworkflow.EventWorkflow, stdDiscoveryInput())
	require.NoError(t, env.GetWorkflowError())
	require.Equal(t, minutes, observedMinutes)
	require.Equal(t, startedAt.Add(20*time.Minute), env.Now().UTC(), "exhausting the final catch-up ends acquisition without waiting for grace")
	var out ffworkflow.EventWorkflowOutput
	require.NoError(t, env.GetWorkflowResult(&out))
	require.Zero(t, out.CandidatesFound)
	require.Equal(t, len(minutes), out.TwitterAcquisition.RequestsMade)
	require.Equal(t, len(minutes), out.TwitterAcquisition.EnumeratedWindows)
	require.Equal(t, "catchup_enumerated", out.TwitterAcquisition.FinalReason)
	env.AssertNotCalled(t, "StartTwitterAPISearch", mock.Anything, mock.Anything)
	env.AssertNotCalled(t, "DownloadAndStage", mock.Anything, mock.Anything)
	env.AssertExpectations(t)
}

// TestEventTwitterLiveDoesNotUpgradeLegacyOrPinnedDisabled protects old command histories and operator policy.
func TestEventTwitterLiveDoesNotUpgradeLegacyOrPinnedDisabled(t *testing.T) {
	for _, tc := range []struct {
		name    string
		version sdkworkflow.Version
		replay  bool
	}{
		{"legacy-marker", sdkworkflow.DefaultVersion, false},
		{"pinned-disabled", sdkworkflow.Version(1), false},
		{"operator-replay", sdkworkflow.Version(1), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			cfg := twitterAPIWorkflowConfig()
			policy := discoverycontract.DefaultTwitterLivePolicy(cfg.TwitterAPIInterval, cfg.TwitterAPIRequestTimeout)
			cfg.TwitterLivePolicy = &policy
			recovery := discoveryactivity.LoadEventRecoveryStateOutput{}
			in := stdDiscoveryInput()
			if tc.replay {
				cfg.TwitterAPIEnabled = false
				in.ReplaySearchSource = discoverycontract.ReplaySearchSourceTwitterAPI
				recovery.ReplaySearchSource = in.ReplaySearchSource
			}
			env := twitterAPIWorkflowEnv(&suite, cfg, recovery, sdkworkflow.Version(1))
			env.OnGetVersion(liveTwitterChangeID, sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).Return(tc.version).Once()
			env.OnActivity("StartTwitterAPISearch", mock.Anything, mock.Anything).Return(func(_ context.Context, start discoveryactivity.TwitterAPISearchInput) (discoveryactivity.TwitterAPISearchOutput, error) {
				state := twitterAPIWorkflowState(t, start)
				state.Stopped = true
				state.CompletedAttempts = state.Policy.MaxAttempts
				return discoveryactivity.TwitterAPISearchOutput{State: state}, nil
			}).Once()
			env.ExecuteWorkflow(ffworkflow.EventWorkflow, in)
			require.NoError(t, env.GetWorkflowError())
			env.AssertNotCalled(t, "StartTwitterLiveSearch", mock.Anything, mock.Anything)
			env.AssertExpectations(t)
		})
	}
}

// mockTwitterLivePipelineCandidate reuses the existing complete hash/vision/placement scenario for a bounded page.
func mockTwitterLivePipelineCandidate(t *testing.T, env *testsuite.TestWorkflowEnvironment,
	in ffworkflow.EventWorkflowInput, policy discoverycontract.TwitterLivePolicy, evidence *discoverycontract.CandidateEvidence,
) {
	t.Helper()
	started := time.Date(2026, 9, 9, 20, 0, 0, 0, time.UTC)
	floor := started.Add(-3 * time.Minute)
	base := evidence.Query
	query, err := discoverycontract.TwitterLiveQuery(base, floor, started)
	require.NoError(t, err)
	evidence.Query = query
	var state discoverycontract.TwitterLiveSearchState
	env.OnActivity("StartTwitterLiveSearch", mock.Anything, mock.Anything).Return(func(_ context.Context, start discoveryactivity.TwitterLiveSearchInput) (discoveryactivity.TwitterLiveSearchOutput, error) {
		require.Equal(t, base, start.Query)
		var err error
		state, err = discoverycontract.NewTwitterLiveSearch(strings.Repeat("a", 64), base, floor, started, policy)
		require.NoError(t, err)
		state.OwnerRunID = start.RunID
		return discoveryactivity.TwitterLiveSearchOutput{State: state.Clone()}, nil
	}).Once()
	env.OnActivity("FetchTwitterLivePage", mock.Anything, mock.Anything).Return(func(_ context.Context, fetch discoveryactivity.FetchTwitterLivePageInput) (discoveryactivity.FetchTwitterLivePageOutput, error) {
		require.Equal(t, state.Revision, fetch.ExpectedRevision)
		_, err := state.Prepare(started)
		require.NoError(t, err)
		require.NoError(t, state.Reserve(started))
		state.Revision++
		state.RequestInFlight = false
		id := discoverycontract.TwitterTweetID(evidence.TweetURL)
		state.Receipt = &discoverycontract.TwitterLivePageReceipt{WindowOrdinal: 1, RawReturnedCount: 1, BoundsValid: true,
			Witnesses: []discoverycontract.TwitterLiveTweetWitness{{ID: id, CreatedAt: started.Add(-30 * time.Second)}},
			Page:      discoverycontract.TwitterAPIPageReceipt{TweetsParsed: 1, ReceivedAt: started, VideoTweetIDs: []string{id}, Candidates: []discoverycontract.CandidateEvidence{*evidence}},
		}
		state.Revision++
		return discoveryactivity.FetchTwitterLivePageOutput{State: state.Clone()}, nil
	}).Once()
	env.OnActivity("AckTwitterLivePage", mock.Anything, mock.Anything).Return(func(_ context.Context, ack discoveryactivity.AckTwitterLivePageInput) (discoveryactivity.TwitterLiveSearchOutput, error) {
		require.Equal(t, state.Revision, ack.ExpectedRevision)
		require.Equal(t, 1, ack.WindowOrdinal)
		require.NoError(t, state.Acknowledge(started))
		state.Revision++
		_, err := state.Prepare(state.DeadlineAt)
		require.NoError(t, err)
		return discoveryactivity.TwitterLiveSearchOutput{State: state.Clone()}, nil
	}).Once()
}
