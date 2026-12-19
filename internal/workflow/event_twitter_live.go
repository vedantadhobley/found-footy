// Frozen live acquisition streams candidates through the existing consumer while Temporal owns every wait.
package workflow

import (
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	"github.com/vedantadhobley/found-footy/internal/observability/vocabulary"
)

// discoverTwitterLive changes paid acquisition only; candidate stages and publication remain independent.
func (p *pipeline) discoverTwitterLive(ctx workflow.Context, recovery discoveryactivity.LoadEventRecoveryStateOutput,
	query string, window *twittercontract.SearchWindow, seen map[string]struct{}, out *EventWorkflowOutput,
) error {
	if !p.preHashMD5Claim || !p.durableCandidates || window == nil || recovery.TwitterLivePolicy == nil {
		return fmt.Errorf("live Twitter collection requires pinned policy, fixed boundary and durable candidates")
	}
	info := workflow.GetInfo(ctx)
	init := discoveryactivity.TwitterLiveSearchInput{
		EventID: p.in.EventID, FixtureID: p.in.FixtureID,
		WorkflowID: info.WorkflowExecution.ID, RunID: info.WorkflowExecution.RunID,
		Query: query, Window: *window, Policy: *recovery.TwitterLivePolicy,
	}
	if recovery.TwitterLive != nil {
		init.ExpectedOwnerRunID = recovery.TwitterLive.OwnerRunID
		init.ExpectedRevision = recovery.TwitterLive.Revision
		init.Policy = recovery.TwitterLive.Policy
	}
	storeCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: discoveryPGShortActivityTTL,
		RetryPolicy:         &temporal.RetryPolicy{InitialInterval: time.Second, BackoffCoefficient: 2, MaximumAttempts: discoveryPGRetryAttempts},
	})
	var started discoveryactivity.TwitterLiveSearchOutput
	if err := workflow.ExecuteActivity(storeCtx, (*discoveryactivity.Activities).StartTwitterLiveSearch, init).Get(storeCtx, &started); err != nil {
		return err
	}
	state := started.State
	known := make(map[string]struct{}, len(seen))
	for raw := range seen {
		if id := discoverycontract.TwitterTweetID(raw); id != "" {
			known[id] = struct{}{}
		}
	}
	for {
		if err := state.Validate(); err != nil {
			return err
		}
		summary := state.Summary()
		out.AttemptsRun, out.UnavailableAttempts = summary.EnumeratedWindows, state.UnavailableAttempts
		out.TwitterAcquisition = &summary
		if state.LastErrorClass != "" {
			out.LastSearchState = twittercontract.ResultUpstreamError
		}
		// A paid receipt always wins over expiry or a due newer head. Candidates
		// are launched before observations are awaited and before another page.
		if state.Receipt != nil {
			w := state.ActiveWindow()
			if w == nil || state.Receipt.WindowOrdinal != w.Ordinal {
				return fmt.Errorf("live Twitter receipt has no matching window")
			}
			if err := p.acceptTwitterCandidates(ctx, storeCtx, state.Receipt.Page.Candidates,
				w.Query, w.Ordinal, known, seen, out); err != nil {
				return err
			}
			var ack discoveryactivity.TwitterLiveSearchOutput
			in := discoveryactivity.AckTwitterLivePageInput{
				EventID: p.in.EventID, FixtureID: p.in.FixtureID, WorkflowID: init.WorkflowID, RunID: init.RunID,
				ExpectedRevision: state.Revision, WindowOrdinal: w.Ordinal,
			}
			if err := workflow.ExecuteActivity(storeCtx, (*discoveryactivity.Activities).AckTwitterLivePage, in).Get(storeCtx, &ack); err != nil {
				return err
			}
			state = ack.State
			out.LastSearchState = twittercontract.ResultRendered
			continue
		}
		if state.Stopped {
			out.SearchOutageExhausted = state.UnavailableAttempts >= state.Policy.MaxUnavailableAttempts || state.FinalReason == "source_failure"
			emitWorkflowMeasurement(p.log, vocabulary.ActionEventSearchMeasured, "live Twitter acquisition completed",
				"source", string(state.Policy.Provider.Effective()), "policy", "live_windows", "event_id", p.in.EventID,
				"fixture_id", p.in.FixtureID, "requests_made", state.RequestsMade,
				"returned_items", state.ReturnedItems, "enumerated_windows", summary.EnumeratedWindows,
				"unresolved_windows", summary.UnresolvedWindows, "final_reason", summary.FinalReason)
			return nil
		}
		fetchCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
			StartToCloseTimeout: state.Policy.RequestTimeout + 20*time.Second,
			HeartbeatTimeout:    30 * time.Second,
			RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 1},
		})
		in := discoveryactivity.FetchTwitterLivePageInput{
			EventID: p.in.EventID, FixtureID: p.in.FixtureID, WorkflowID: init.WorkflowID,
			RunID: init.RunID, ExpectedRevision: state.Revision,
		}
		before := state.Revision
		began := workflow.Now(ctx)
		var page discoveryactivity.FetchTwitterLivePageOutput
		err := workflow.ExecuteActivity(fetchCtx, (*discoveryactivity.Activities).FetchTwitterLivePage, in).Get(fetchCtx, &page)
		if temporal.IsCanceledError(err) {
			return err
		}
		if err != nil {
			// Completion loss may hide a saved receipt or an uncertain send.
			// Reload fenced ownership; never automatically repeat the HTTP call.
			var restored discoveryactivity.TwitterLiveSearchOutput
			if loadErr := workflow.ExecuteActivity(storeCtx, (*discoveryactivity.Activities).StartTwitterLiveSearch, init).Get(storeCtx, &restored); loadErr != nil {
				return loadErr
			}
			if restored.State.Revision == before && !restored.State.RequestInFlight && restored.State.Receipt == nil {
				return err
			}
			state = restored.State
			continue
		}
		state = page.State
		emitWorkflowMeasurement(p.log, vocabulary.ActionEventSearchMeasured, "live Twitter page measured",
			"source", string(state.Policy.Provider.Effective()), "policy", "live_windows", "event_id", p.in.EventID,
			"fixture_id", p.in.FixtureID, "window", state.ActiveOrdinal, "requests_made", state.RequestsMade,
			"returned_items", state.ReturnedItems, "failure_class", state.LastErrorClass,
			"deferred", !page.DeferredUntil.IsZero(), "duration_ms", elapsedMilliseconds(began, workflow.Now(ctx)))
		if !page.DeferredUntil.IsZero() {
			wait := max(time.Millisecond, page.DeferredUntil.Sub(workflow.Now(ctx)))
			if err := workflow.Sleep(ctx, wait); err != nil {
				return err
			}
		} else if state.Revision == before && state.Receipt == nil && !state.Stopped {
			return fmt.Errorf("live Twitter page made no durable progress")
		}
	}
}
