// Retained real history prefixes protect browser, paid-page and fixed-cadence live command routing.
package workflow_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/worker"

	ffworkflow "github.com/vedantadhobley/found-footy/internal/workflow"
)

// TestEventTwitterLiveReplaysRetainedBrowserPrefix uses actual November 20 history, not invented events or mocked version returns.
// The fixture retains events 1–71 through the complete task that scheduled the first browser search.
// Worker identities are blanked and the public event UUID/browser prefix anonymized consistently; media processing is excluded.
// This proves legacy browser replay through recovery and source selection, not full-run or v1 API replay.
func TestEventTwitterLiveReplaysRetainedBrowserPrefix(t *testing.T) {
	replayer := worker.NewWorkflowReplayer()
	replayer.RegisterWorkflow(ffworkflow.EventWorkflow)
	require.NoError(t, replayer.ReplayWorkflowHistoryFromJSONFile(nil, "testdata/twitter_live_legacy_browser_prefix.json"))
}

// TestEventTwitterLiveReplaysRetainedAPIPrefix protects the previously deployed paid-page command sequence.
// The real November 25 Isak history is truncated after the complete task scheduling the first FetchTwitterAPIPage.
// Worker identities, public event identity and the private account fingerprint are anonymized consistently.
// No provider page result, media locator, model response or candidate processing enters this fixture.
// This is an actual v1 API prefix replay, not a full-operation completion replay.
func TestEventTwitterLiveReplaysRetainedAPIPrefix(t *testing.T) {
	replayer := worker.NewWorkflowReplayer()
	replayer.RegisterWorkflow(ffworkflow.EventWorkflow)
	require.NoError(t, replayer.ReplayWorkflowHistoryFromJSONFile(nil, "testdata/twitter_live_legacy_api_prefix.json"))
}

// TestEventTwitterLiveReplaysRetainedFixedCadencePrefix keeps a real November 28
// v2 initialization authoritative after optional schedules enter the policy.
// Events 1–89 retain the full task that scheduled the first FetchTwitterLivePage,
// including recorded fixed policy, recovery and seventeen frozen query windows.
// Worker identities are blank; UUIDs, names, queries and account scope use
// consistent synthetic values. No provider page, cursor or media locator is kept.
func TestEventTwitterLiveReplaysRetainedFixedCadencePrefix(t *testing.T) {
	replayer := worker.NewWorkflowReplayer()
	replayer.RegisterWorkflow(ffworkflow.EventWorkflow)
	require.NoError(t, replayer.ReplayWorkflowHistoryFromJSONFile(nil, "testdata/twitter_live_fixed_cadence_prefix.json"))
}
