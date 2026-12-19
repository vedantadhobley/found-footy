// Live API activities durably own one frozen page while Temporal schedules fresh and unfinished windows.
package discovery

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/google/uuid"

	"github.com/vedantadhobley/found-footy/internal/activity/heartbeat"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	"github.com/vedantadhobley/found-footy/internal/infra/twitterapi"
)

// TwitterLiveSearchInput carries only nonsecret policy and the original event boundary.
type TwitterLiveSearchInput struct {
	EventID            uuid.UUID
	FixtureID          int64
	WorkflowID         string
	RunID              string
	ExpectedOwnerRunID string
	ExpectedRevision   int64
	Query              string
	Window             twittercontract.SearchWindow
	Policy             discoverycontract.TwitterLivePolicy
}

// TwitterLiveSearchOutput restores committed receipts before another paid send is allowed.
type TwitterLiveSearchOutput struct {
	State discoverycontract.TwitterLiveSearchState
}

// FetchTwitterLivePageInput authorizes only one owner's exact revision.
type FetchTwitterLivePageInput struct {
	EventID          uuid.UUID
	FixtureID        int64
	WorkflowID       string
	RunID            string
	ExpectedRevision int64
}

// FetchTwitterLivePageOutput delegates all cadence, retry and account waits to Temporal.
type FetchTwitterLivePageOutput struct {
	State         discoverycontract.TwitterLiveSearchState
	DeferredUntil time.Time
}

// AckTwitterLivePageInput binds durable candidate intake to the exact frozen window.
type AckTwitterLivePageInput struct {
	EventID          uuid.UUID
	FixtureID        int64
	WorkflowID       string
	RunID            string
	ExpectedRevision int64
	WindowOrdinal    int
}

// StartTwitterLiveSearch pins or claims a natural operation without rewriting its policy or paid progress.
func (a *Activities) StartTwitterLiveSearch(ctx context.Context, in TwitterLiveSearchInput) (TwitterLiveSearchOutput, error) {
	if !twitterAPIIdentityValid(a, in.EventID, in.FixtureID, in.WorkflowID, in.RunID) ||
		in.Query == "" || len(in.Query) > 512 || in.Window.Validate() != nil || in.Policy.Validate() != nil {
		return TwitterLiveSearchOutput{}, fmt.Errorf("invalid Twitter live-search initialization")
	}
	source := a.TwitterSources[in.Policy.Provider.Effective()]
	if source == nil {
		return TwitterLiveSearchOutput{}, fmt.Errorf("pinned Twitter live-search provider is not configured")
	}
	state, err := a.Pool.StartTwitterLiveSearch(ctx, in.EventID, in.WorkflowID, in.RunID,
		discoverycontract.TwitterLiveSearchState{
			Version: discoverycontract.TwitterLiveSearchVersion, AccountID: source.AccountID(),
			OwnerRunID: in.ExpectedOwnerRunID, Revision: in.ExpectedRevision,
			BaseQuery: in.Query, QueryType: "Latest", EarliestTweetAt: in.Window.EarliestTweetAt.UTC(), Policy: in.Policy,
		})
	return TwitterLiveSearchOutput{State: state}, err
}

// FetchTwitterLivePage reserves before HTTP and saves a receipt before returning, never retrying transport itself.
func (a *Activities) FetchTwitterLivePage(ctx context.Context, in FetchTwitterLivePageInput) (FetchTwitterLivePageOutput, error) {
	defer heartbeat.Keepalive(ctx, heartbeat.Interval)()
	if !twitterAPIIdentityValid(a, in.EventID, in.FixtureID, in.WorkflowID, in.RunID) || in.ExpectedRevision < 1 {
		return FetchTwitterLivePageOutput{}, fmt.Errorf("invalid Twitter live-search page request")
	}
	current, err := a.Pool.LoadTwitterLiveSearch(ctx, in.EventID, in.WorkflowID)
	if err != nil {
		return FetchTwitterLivePageOutput{}, err
	}
	if current == nil || current.OwnerRunID != in.RunID ||
		(in.ExpectedRevision != current.Revision && in.ExpectedRevision != current.LastRequestRevision) {
		return FetchTwitterLivePageOutput{}, pg.ErrTwitterAPIStateConflict
	}
	// A delivered result or spent reservation cannot be turned into another request by activity redelivery.
	if current.Receipt != nil || current.Stopped || (!current.RequestInFlight && in.ExpectedRevision == current.LastRequestRevision) {
		return FetchTwitterLivePageOutput{State: *current}, nil
	}
	state := current.Clone()
	now := time.Now().UTC()
	if state.RequestInFlight {
		state.RecordFailure("uncertain_request", true, now)
		return a.saveTwitterLiveFetch(ctx, in, *current, state, time.Time{})
	}
	if in.ExpectedRevision != current.Revision {
		return FetchTwitterLivePageOutput{}, pg.ErrTwitterAPIStateConflict
	}
	deferred, err := state.Prepare(now)
	if err != nil {
		return FetchTwitterLivePageOutput{}, err
	}
	if state.Stopped || deferred.After(now) {
		return a.savePreparedTwitterLiveFetch(ctx, in, *current, state, deferred)
	}
	source := a.TwitterSources[state.Policy.Provider.Effective()]
	if source == nil || state.AccountID != source.AccountID() {
		return FetchTwitterLivePageOutput{}, fmt.Errorf("twitter live-search account scope changed")
	}
	admission, err := a.Pool.AcquireTwitterAPIRequest(ctx, state.AccountID, state.Policy.RequestInterval)
	if err != nil {
		return FetchTwitterLivePageOutput{}, err
	}
	if !admission.Admitted {
		return a.savePreparedTwitterLiveFetch(ctx, in, *current, state, admission.NotBefore)
	}
	if err := state.Reserve(now); err != nil {
		return FetchTwitterLivePageOutput{}, err
	}
	state.Revision = current.Revision + 1
	state, err = a.Pool.ReserveTwitterLivePage(ctx, in.EventID, in.WorkflowID, in.RunID, current.Revision, state)
	if err != nil {
		return FetchTwitterLivePageOutput{}, err
	}
	window := state.ActiveWindow()
	if window == nil {
		return FetchTwitterLivePageOutput{}, fmt.Errorf("twitter live-search reservation has no window")
	}
	if dispatchAt := time.Now().UTC(); !dispatchAt.Before(state.DeadlineAt) {
		next := state.Clone()
		next.RequestInFlight = false
		next.LastErrorClass = "discovery_deadline"
		if _, err := next.Prepare(dispatchAt); err != nil {
			return FetchTwitterLivePageOutput{}, err
		}
		return a.saveTwitterLiveFetch(ctx, in, state, next, time.Time{})
	}
	requestCtx, cancel := context.WithTimeout(ctx, state.Policy.RequestTimeout)
	page, searchErr := source.SearchPage(requestCtx, window.Query, window.Cursor)
	requestErr := requestCtx.Err()
	cancel()
	if ctx.Err() != nil {
		return FetchTwitterLivePageOutput{}, ctx.Err()
	}
	if requestErr != nil {
		return FetchTwitterLivePageOutput{}, requestErr
	}
	if errors.Is(searchErr, context.Canceled) {
		return FetchTwitterLivePageOutput{}, context.Canceled
	}
	if errors.Is(searchErr, context.DeadlineExceeded) {
		return FetchTwitterLivePageOutput{}, context.DeadlineExceeded
	}
	now = time.Now().UTC()
	next := state.Clone()
	if searchErr == nil {
		receipt, receiptErr := twitterLiveReceipt(page, state, in.EventID, in.FixtureID, now)
		if receiptErr == nil {
			next.RequestInFlight = false
			next.LastErrorClass = ""
			next.Receipt = receipt
			return a.saveTwitterLiveFetch(ctx, in, state, next, time.Time{})
		}
		searchErr = &twitterapi.APIError{Class: twitterapi.ClassInvalidResponse, Retryable: true}
	}
	class, retryable := twitterAPIFailureClass(searchErr)
	var sourceErr *twitterapi.APIError
	if errors.As(searchErr, &sourceErr) && sourceErr.RetryAfter > 0 {
		if err := a.Pool.DelayTwitterAPIAccount(ctx, state.AccountID, sourceErr.RetryAfter); err != nil {
			return FetchTwitterLivePageOutput{}, err
		}
	}
	next.RecordFailure(class, retryable, now)
	return a.saveTwitterLiveFetch(ctx, in, state, next, time.Time{})
}

// savePreparedTwitterLiveFetch saves selection changes without inventing revisions for a pure wait.
func (a *Activities) savePreparedTwitterLiveFetch(ctx context.Context, in FetchTwitterLivePageInput, previous, next discoverycontract.TwitterLiveSearchState, deferred time.Time) (FetchTwitterLivePageOutput, error) {
	if reflect.DeepEqual(previous, next) {
		return FetchTwitterLivePageOutput{State: previous, DeferredUntil: twitterLiveDeferUntil(previous, deferred)}, nil
	}
	return a.saveTwitterLiveFetch(ctx, in, previous, next, deferred)
}

// saveTwitterLiveFetch commits one fenced transition without rendering query, cursor or account data in errors.
func (a *Activities) saveTwitterLiveFetch(ctx context.Context, in FetchTwitterLivePageInput, previous, next discoverycontract.TwitterLiveSearchState, deferred time.Time) (FetchTwitterLivePageOutput, error) {
	next.Revision = previous.Revision + 1
	stored, err := a.Pool.SaveTwitterLiveSearch(ctx, in.EventID, in.WorkflowID, in.RunID, previous.Revision, next)
	return FetchTwitterLivePageOutput{State: stored, DeferredUntil: twitterLiveDeferUntil(stored, deferred)}, err
}

// twitterLiveDeferUntil expires only this operation and never shortens the shared account hold.
func twitterLiveDeferUntil(state discoverycontract.TwitterLiveSearchState, until time.Time) time.Time {
	if !until.IsZero() && state.DeadlineAt.Before(until) {
		return state.DeadlineAt
	}
	return until
}

// AckTwitterLivePage advances only the exact committed receipt whose candidates intake durably owns.
func (a *Activities) AckTwitterLivePage(ctx context.Context, in AckTwitterLivePageInput) (TwitterLiveSearchOutput, error) {
	if !twitterAPIIdentityValid(a, in.EventID, in.FixtureID, in.WorkflowID, in.RunID) || in.ExpectedRevision < 1 || in.WindowOrdinal < 1 {
		return TwitterLiveSearchOutput{}, fmt.Errorf("invalid Twitter live-search acknowledgement")
	}
	current, err := a.Pool.LoadTwitterLiveSearch(ctx, in.EventID, in.WorkflowID)
	if err != nil {
		return TwitterLiveSearchOutput{}, err
	}
	if current == nil || current.OwnerRunID != in.RunID {
		return TwitterLiveSearchOutput{}, pg.ErrTwitterAPIStateConflict
	}
	if current.LastAcknowledgedRevision == in.ExpectedRevision {
		if current.LastAcknowledgedOrdinal != in.WindowOrdinal {
			return TwitterLiveSearchOutput{}, pg.ErrTwitterAPIStateConflict
		}
		return TwitterLiveSearchOutput{State: *current}, nil
	}
	if current.Revision != in.ExpectedRevision || current.Receipt == nil || current.RequestInFlight ||
		current.Receipt.WindowOrdinal != in.WindowOrdinal || current.ActiveOrdinal != in.WindowOrdinal {
		return TwitterLiveSearchOutput{}, pg.ErrTwitterAPIStateConflict
	}
	next := current.Clone()
	if err := next.Acknowledge(time.Now().UTC()); err != nil {
		return TwitterLiveSearchOutput{}, err
	}
	next.Revision = current.Revision + 1
	stored, err := a.Pool.SaveTwitterLiveSearch(ctx, in.EventID, in.WorkflowID, in.RunID, current.Revision, next)
	return TwitterLiveSearchOutput{State: stored}, err
}
