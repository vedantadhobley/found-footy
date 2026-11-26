// API discovery owns page-level durable progress while the existing consumer handles clips immediately.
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

// discoverTwitterAPI never holds an activity slot during quota/retry waits.
// A paid receipt is acknowledged only after its candidates are durably owned.
func (p *pipeline) discoverTwitterAPI(ctx workflow.Context, cfg discoveryactivity.GetDiscoveryConfigOutput,
	recovery discoveryactivity.LoadEventRecoveryStateOutput, query string, window *twittercontract.SearchWindow,
	seen map[string]struct{}, out *EventWorkflowOutput,
) error {
	if !p.preHashMD5Claim || !p.durableCandidates || window == nil {
		return fmt.Errorf("twitter API discovery requires durable intake and a fixed search boundary")
	}
	policy := discoverycontract.TwitterAPISearchPolicy{
		MaxAttempts: cfg.MaxAttempts, MaxUnavailableAttempts: cfg.MaxUnavailableAttempts,
		AttemptSpacing: cfg.AttemptSpacing, MaxPages: cfg.TwitterAPIMaxPages,
		MaxPageAttempts: cfg.TwitterAPIMaxPageAttempts, RequestTimeout: cfg.TwitterAPIRequestTimeout,
		RequestInterval: cfg.TwitterAPIInterval,
	}
	if policy.MaxUnavailableAttempts <= 0 {
		policy.MaxUnavailableAttempts = policy.MaxAttempts
	}
	if policy.MaxPages == 0 {
		policy.MaxPages = 10
	}
	if policy.MaxPageAttempts == 0 {
		policy.MaxPageAttempts = 3
	}
	if policy.RequestTimeout == 0 {
		policy.RequestTimeout = 35 * time.Second
	}
	if policy.RequestInterval == 0 {
		policy.RequestInterval = 6 * time.Second
	}
	// This is the old finite loop's conservative worst-case search lifetime,
	// not a new fifteen-minute policy and not a deadline on clip processing.
	policy.MaxDuration = time.Duration(policy.MaxAttempts+policy.MaxUnavailableAttempts) * (cfg.QueryTimeout + policy.AttemptSpacing)
	if err := policy.Validate(); err != nil {
		return err
	}
	info := workflow.GetInfo(ctx)
	init := discoveryactivity.TwitterAPISearchInput{
		EventID: p.in.EventID, FixtureID: p.in.FixtureID,
		WorkflowID: info.WorkflowExecution.ID, RunID: info.WorkflowExecution.RunID,
		Query: query, Window: *window, Policy: policy,
	}
	if recovery.TwitterAPI != nil {
		init.ExpectedOwnerRunID = recovery.TwitterAPI.OwnerRunID
		init.ExpectedRevision = recovery.TwitterAPI.Revision
	}
	storeCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: discoveryPGShortActivityTTL,
		RetryPolicy:         &temporal.RetryPolicy{InitialInterval: time.Second, BackoffCoefficient: 2, MaximumAttempts: discoveryPGRetryAttempts},
	})
	var started discoveryactivity.TwitterAPISearchOutput
	if err := workflow.ExecuteActivity(storeCtx, (*discoveryactivity.Activities).StartTwitterAPISearch, init).Get(storeCtx, &started); err != nil {
		return err
	}
	state := started.State
	known := make(map[string]struct{}, len(seen))
	// Map iteration only builds a set; no workflow commands depend on order.
	for raw := range seen {
		if id := discoverycontract.TwitterTweetID(raw); id != "" {
			known[id] = struct{}{}
		}
	}
	for {
		if err := state.Validate(); err != nil {
			return err
		}
		out.AttemptsRun, out.UnavailableAttempts = state.CompletedAttempts, state.UnavailableAttempts
		if state.LastErrorClass != "" {
			out.LastSearchState = twittercontract.ResultUpstreamError
		}
		if state.Receipt != nil {
			stopSeen := twitterAPISeenStop(state, known)
			if err := p.acceptTwitterAPIReceipt(ctx, storeCtx, state, known, seen, out); err != nil {
				return err
			}
			var acknowledged discoveryactivity.TwitterAPISearchOutput
			ack := discoveryactivity.AckTwitterAPIPageInput{
				EventID: p.in.EventID, FixtureID: p.in.FixtureID, WorkflowID: init.WorkflowID, RunID: init.RunID,
				ExpectedRevision: state.Revision, StopSeen: stopSeen,
			}
			if err := workflow.ExecuteActivity(storeCtx, (*discoveryactivity.Activities).AckTwitterAPIPage, ack).Get(storeCtx, &acknowledged); err != nil {
				return err
			}
			state = acknowledged.State
			out.LastSearchState = twittercontract.ResultRendered
			continue
		}
		if state.Stopped || state.UnavailableAttempts >= state.Policy.MaxUnavailableAttempts || state.RequestsMade >= state.MaxRequests || state.CompletedAttempts >= state.Policy.MaxAttempts {
			out.SearchOutageExhausted = state.CompletedAttempts < state.Policy.MaxAttempts
			return nil
		}
		fetchCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
			StartToCloseTimeout: state.Policy.RequestTimeout + 20*time.Second,
			HeartbeatTimeout:    30 * time.Second,
			RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 1},
		})
		input := discoveryactivity.FetchTwitterAPIPageInput{
			EventID: p.in.EventID, FixtureID: p.in.FixtureID, WorkflowID: init.WorkflowID, RunID: init.RunID, ExpectedRevision: state.Revision,
		}
		before := state.Revision
		began := workflow.Now(ctx)
		var page discoveryactivity.FetchTwitterAPIPageOutput
		err := workflow.ExecuteActivity(fetchCtx, (*discoveryactivity.Activities).FetchTwitterAPIPage, input).Get(fetchCtx, &page)
		if temporal.IsCanceledError(err) {
			return err
		}
		if err != nil {
			// A lost activity completion can leave an already-paid receipt or an
			// uncertain reserved send. Reload, never blindly repeat the request.
			var refreshed discoveryactivity.TwitterAPISearchOutput
			if loadErr := workflow.ExecuteActivity(storeCtx, (*discoveryactivity.Activities).StartTwitterAPISearch, init).Get(storeCtx, &refreshed); loadErr != nil {
				return loadErr
			}
			if refreshed.State.Revision == before && !refreshed.State.RequestInFlight && refreshed.State.Receipt == nil {
				return err
			}
			state = refreshed.State
			continue
		}
		state = page.State
		emitWorkflowMeasurement(p.log, vocabulary.ActionEventSearchMeasured, "event API search page measured",
			"source", "twitterapi_io", "event_id", p.in.EventID, "fixture_id", p.in.FixtureID,
			"attempt", state.CompletedAttempts+1, "pages_completed", state.PagesCompleted, "requests_made", state.RequestsMade,
			"unavailable_attempts", state.UnavailableAttempts, "failure_class", state.LastErrorClass,
			"deferred", !page.DeferredUntil.IsZero(), "duration_ms", elapsedMilliseconds(began, workflow.Now(ctx)))
		if !page.DeferredUntil.IsZero() {
			wait := page.DeferredUntil.Sub(workflow.Now(ctx))
			if wait <= 0 {
				wait = time.Millisecond
			}
			if err := workflow.Sleep(ctx, wait); err != nil {
				return err
			}
		} else if state.Revision == before && state.Receipt == nil && !state.Stopped {
			return fmt.Errorf("twitter API page made no durable progress")
		}
	}
}

// twitterAPISeenStop checks the whole paid page against prior ownership, before
// the new receipt is inserted into the seen set. Unordered pages never qualify.
func twitterAPISeenStop(state discoverycontract.TwitterAPISearchState, known map[string]struct{}) bool {
	if !state.AllowSeenStop || state.Receipt == nil || state.Receipt.Unordered {
		return false
	}
	consecutive := 0
	for _, id := range state.Receipt.VideoTweetIDs {
		if _, ok := known[id]; ok {
			consecutive++
		} else {
			consecutive = 0
		}
		if consecutive >= 3 {
			return true
		}
	}
	return false
}

// acceptTwitterAPIReceipt starts every new clip before awaiting its observation
// writes; an observation failure leaves the receipt available for recovery.
func (p *pipeline) acceptTwitterAPIReceipt(ctx, storeCtx workflow.Context, state discoverycontract.TwitterAPISearchState,
	known, seen map[string]struct{}, out *EventWorkflowOutput,
) error {
	return p.acceptTwitterCandidates(ctx, storeCtx, state.Receipt.Candidates, state.Query, state.CompletedAttempts+1, known, seen, out)
}

// acceptTwitterCandidates keeps immediate launch and durable observation order
// identical across legacy scans and frozen live windows.
func (p *pipeline) acceptTwitterCandidates(ctx, storeCtx workflow.Context, candidates []discoverycontract.CandidateEvidence,
	query string, attempt int, known, seen map[string]struct{}, out *EventWorkflowOutput,
) error {
	var observed []discoverycontract.CandidateEvidence
	for _, evidence := range candidates {
		id := discoverycontract.TwitterTweetID(evidence.TweetURL)
		if id == "" || evidence.TweetURL != discoverycontract.TwitterTweetURL(id) || evidence.EventID != p.in.EventID || evidence.FixtureID != p.in.FixtureID || evidence.Query != query || evidence.SearchAttempt != attempt || evidence.Reference != nil {
			return fmt.Errorf("invalid Twitter API candidate evidence")
		}
		if _, duplicate := known[id]; duplicate {
			continue
		}
		known[id] = struct{}{}
		seen[evidence.TweetURL] = struct{}{}
		out.CandidatesFound++
		observed = append(observed, evidence)
	}
	for _, evidence := range observed {
		p.spawnCandidate(ctx, evidence, false)
	}
	futures := make([]workflow.Future, 0, len(observed))
	for _, evidence := range observed {
		futures = append(futures, workflow.ExecuteActivity(storeCtx, (*discoveryactivity.Activities).StoreCandidate, evidence))
	}
	for _, future := range futures {
		if err := future.Get(storeCtx, nil); err != nil {
			return err
		}
	}
	return nil
}
