// Partial-search regressions separate candidate durability from unavailable-probe accounting.
package workflow_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	sdkworkflow "go.temporal.io/sdk/workflow"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	"github.com/vedantadhobley/found-footy/internal/infra/twitter"
	"github.com/vedantadhobley/found-footy/internal/workflow"
)

const partialCandidatesChangeIDForTest = "ff-038-preserve-partial-search-candidates"

// partialSearchResult represents a rendered candidate followed by a failed page request.
func partialSearchResult() discoveryactivity.SearchTweetsOutput {
	return discoveryactivity.SearchTweetsOutput{
		Videos: []twitter.VideoRef{{
			TweetURL: "https://x.com/u/status/1111111111111111111", TweetText: "goal clip",
			VideoPageURL: "https://x.com/u/status/1111111111111111111", DurationSeconds: 12,
		}}, Count: 1, ResultState: twittercontract.ResultUpstreamError,
		StopReason: "upstream_error",
		Evidence:   twittercontract.SearchEvidence{TimelineSeen: true, TimelineStatus: 429},
	}
}

// TestEventWorkflowPartialSearchDrainsCandidates covers both page results and
// classified error details, including outage exhaustion and the old replay path.
func TestEventWorkflowPartialSearchDrainsCandidates(t *testing.T) {
	for _, tc := range []struct {
		name       string
		classified bool
		legacy     bool
	}{
		{name: "page_result"}, {name: "classified_error", classified: true}, {name: "legacy_replay", legacy: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			env := newDiscoveryEnv(&suite, discoveryactivity.GetDiscoveryConfigOutput{
				MaxAttempts: 1, MaxUnavailableAttempts: 1, AttemptSpacing: time.Minute,
				MaxAgeMinutes: 3, QueryTimeout: time.Minute,
			})
			if tc.legacy {
				env.OnGetVersion(partialCandidatesChangeIDForTest, sdkworkflow.DefaultVersion, sdkworkflow.Version(1)).
					Return(sdkworkflow.DefaultVersion).Once()
			}
			partial := partialSearchResult()
			if tc.classified {
				env.OnActivity("SearchTweets", mock.Anything, mock.Anything).
					Return(discoveryactivity.SearchTweetsOutput{}, temporal.NewApplicationErrorWithOptions(
						"partial upstream failure", discoveryactivity.SearchUnavailableErrorType,
						temporal.ApplicationErrorOptions{Details: []any{partial}},
					)).Once()
			} else {
				env.OnActivity("SearchTweets", mock.Anything, mock.Anything).Return(partial, nil).Once()
			}
			env.OnActivity("StoreCandidate", mock.Anything, mock.Anything).
				Return(discoveryactivity.StoreCandidateOutput{Inserted: true}, nil).Maybe()
			env.ExecuteWorkflow(workflow.EventWorkflow, stdDiscoveryInput())
			requireDone(t, env)
			var out workflow.EventWorkflowOutput
			require.NoError(t, env.GetWorkflowResult(&out))
			require.Zero(t, out.AttemptsRun)
			require.Equal(t, 1, out.UnavailableAttempts)
			require.True(t, out.SearchOutageExhausted)
			wantCandidates := 1
			if tc.legacy {
				wantCandidates = 0
			}
			require.Equal(t, wantCandidates, out.CandidatesFound)
			env.AssertNumberOfCalls(t, "StoreCandidate", wantCandidates)
			env.AssertNumberOfCalls(t, "VideoWorkflow", wantCandidates)
			env.AssertNumberOfCalls(t, "UpsertCandidateOutcome", wantCandidates)
		})
	}
}

// TestEventWorkflowPartialSearchRecoveryExcludesDurableCandidates proves that
// a repeated logical attempt neither duplicates prior work nor enables seen-stop.
func TestEventWorkflowPartialSearchRecoveryExcludesDurableCandidates(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := newDiscoveryEnv(&suite, discoveryactivity.GetDiscoveryConfigOutput{
		MaxAttempts: 1, MaxUnavailableAttempts: 2, AttemptSpacing: time.Minute,
		MaxAgeMinutes: 3, QueryTimeout: time.Minute,
	})
	partial := partialSearchResult()
	searchCalls := 0
	env.OnActivity("SearchTweets", mock.Anything, mock.Anything).
		Return(func(_ context.Context, in discoveryactivity.SearchTweetsInput) (discoveryactivity.SearchTweetsOutput, error) {
			searchCalls++
			if searchCalls == 1 {
				return partial, nil
			}
			require.Equal(t, []string{partial.Videos[0].TweetURL}, in.ExcludeURLs)
			require.NotNil(t, in.Window)
			require.False(t, in.Window.AllowSeenStop)
			complete := partial
			complete.ResultState = twittercontract.ResultRendered
			complete.StopReason = "age"
			return complete, nil
		})
	var checkpoints []discoveryactivity.RecordDiscoveryProgressInput
	env.SetOnActivityStartedListener(func(info *activity.Info, _ context.Context, args converter.EncodedValues) {
		if info.ActivityType.Name == "RecordDiscoveryProgress" {
			var in discoveryactivity.RecordDiscoveryProgressInput
			require.NoError(t, args.Get(&in))
			checkpoints = append(checkpoints, in)
		}
	})
	env.OnActivity("StoreCandidate", mock.Anything, mock.Anything).
		Return(discoveryactivity.StoreCandidateOutput{Inserted: true}, nil).Once()
	env.ExecuteWorkflow(workflow.EventWorkflow, stdDiscoveryInput())
	requireDone(t, env)
	var out workflow.EventWorkflowOutput
	require.NoError(t, env.GetWorkflowResult(&out))
	require.Equal(t, 2, searchCalls)
	require.Equal(t, 1, out.AttemptsRun)
	require.Equal(t, 1, out.UnavailableAttempts)
	require.Equal(t, 1, out.CandidatesFound)
	require.Len(t, checkpoints, 2)
	require.Zero(t, checkpoints[0].Attempt)
	require.Equal(t, 1, checkpoints[0].UnavailableAttempts)
	require.False(t, checkpoints[0].Window.AllowSeenStop)
	require.True(t, checkpoints[1].Window.AllowSeenStop)
	require.True(t, checkpoints[0].Window.EarliestTweetAt.Equal(checkpoints[1].Window.EarliestTweetAt))
	env.AssertNumberOfCalls(t, "VideoWorkflow", 1)
	env.AssertNumberOfCalls(t, "UpsertCandidateOutcome", 1)
}

// TestEventWorkflowPartialObservationFailureCannotCheckpoint retains FF-034's
// crash boundary even when the unavailable budget would otherwise be exhausted.
func TestEventWorkflowPartialObservationFailureCannotCheckpoint(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := newDiscoveryEnv(&suite, discoveryactivity.GetDiscoveryConfigOutput{
		MaxAttempts: 1, MaxUnavailableAttempts: 1, MaxAgeMinutes: 3, QueryTimeout: time.Minute,
	})
	env.OnActivity("SearchTweets", mock.Anything, mock.Anything).Return(partialSearchResult(), nil).Once()
	env.OnActivity("StoreCandidate", mock.Anything, mock.Anything).
		Return(discoveryactivity.StoreCandidateOutput{}, errors.New("database unavailable"))
	env.ExecuteWorkflow(workflow.EventWorkflow, stdDiscoveryInput())
	require.ErrorContains(t, env.GetWorkflowError(), "persist observed candidate")
	env.AssertNumberOfCalls(t, "VideoWorkflow", 1)
	env.AssertNumberOfCalls(t, "UpsertCandidateOutcome", 1)
	env.AssertNotCalled(t, "RecordDiscoveryProgress", mock.Anything, mock.Anything)
	env.AssertNotCalled(t, "MarkDownstreamComplete", mock.Anything, mock.Anything)
}
