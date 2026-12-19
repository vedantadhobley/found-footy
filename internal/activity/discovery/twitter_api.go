// Durable TwitterAPI.io page receipts separate paid acquisition from candidate acknowledgement.
package discovery

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/vedantadhobley/found-footy/internal/activity/heartbeat"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	"github.com/vedantadhobley/found-footy/internal/infra/twitterapi"
)

// TwitterAPISearchInput pins the immutable request boundary and finite policy.
// The credential remains on Activities; neither this input nor its result has it.
type TwitterAPISearchInput struct {
	EventID            uuid.UUID
	FixtureID          int64
	WorkflowID         string
	RunID              string
	ExpectedOwnerRunID string
	ExpectedRevision   int64
	Query              string
	Window             twittercontract.SearchWindow
	Policy             discoverycontract.TwitterAPISearchPolicy
}

// TwitterAPISearchOutput returns the database-owned state, including an
// unacknowledged receipt recovered after a failed activity or execution.
type TwitterAPISearchOutput struct {
	State discoverycontract.TwitterAPISearchState
}

// FetchTwitterAPIPageInput authorizes one exact revision, not a reusable permit.
type FetchTwitterAPIPageInput struct {
	EventID          uuid.UUID
	FixtureID        int64
	WorkflowID       string
	RunID            string
	ExpectedRevision int64
}

// FetchTwitterAPIPageOutput defers rate/cadence waits to workflow timers.
type FetchTwitterAPIPageOutput struct {
	State         discoverycontract.TwitterAPISearchState
	DeferredUntil time.Time
}

// AckTwitterAPIPageInput is sent only after every nominated candidate has
// durable observation ownership. StopSeen never grants its own permission.
type AckTwitterAPIPageInput struct {
	EventID          uuid.UUID
	FixtureID        int64
	WorkflowID       string
	RunID            string
	ExpectedRevision int64
	StopSeen         bool
}

// StartTwitterAPISearch restores pinned bounds, cursor and receipts, or creates
// the first revision while preserving the checklist's existing search budgets.
func (a *Activities) StartTwitterAPISearch(ctx context.Context, in TwitterAPISearchInput) (TwitterAPISearchOutput, error) {
	if in.Policy.MaxDuration == 0 && in.Policy.RequestTimeout > 0 && in.Policy.AttemptSpacing > 0 {
		count := int64(in.Policy.MaxAttempts) + int64(in.Policy.MaxUnavailableAttempts)
		if count > 0 && in.Policy.RequestTimeout <= time.Duration(math.MaxInt64)-in.Policy.AttemptSpacing {
			perAttempt := in.Policy.RequestTimeout + in.Policy.AttemptSpacing
			if int64(perAttempt) <= math.MaxInt64/count {
				in.Policy.MaxDuration = time.Duration(count) * perAttempt
			}
		}
	}
	if !twitterAPIIdentityValid(a, in.EventID, in.FixtureID, in.WorkflowID, in.RunID) ||
		in.Query == "" || len(in.Query) > 512 || in.Window.Validate() != nil || in.Policy.Validate() != nil || in.Policy.MaxDuration <= 0 {
		return TwitterAPISearchOutput{}, fmt.Errorf("invalid Twitter API search initialization")
	}
	source := a.TwitterSources[discoverycontract.TwitterProviderIO]
	if source == nil {
		return TwitterAPISearchOutput{}, fmt.Errorf("legacy Twitter API provider is not configured")
	}
	state, err := a.Pool.StartTwitterAPISearch(ctx, in.EventID, in.WorkflowID, in.RunID,
		discoverycontract.TwitterAPISearchState{
			Version: discoverycontract.TwitterAPISearchVersion, AccountID: source.AccountID(),
			OwnerRunID: in.ExpectedOwnerRunID, Revision: in.ExpectedRevision,
			Query: in.Query, QueryType: "Latest", EarliestTweetAt: in.Window.EarliestTweetAt.UTC(), Policy: in.Policy,
		})
	return TwitterAPISearchOutput{State: state}, err
}

// FetchTwitterAPIPage first commits request ownership, then issues exactly one
// page call. A successful receipt commits before the activity returns; retries
// return that receipt instead of billing another request.
func (a *Activities) FetchTwitterAPIPage(ctx context.Context, in FetchTwitterAPIPageInput) (FetchTwitterAPIPageOutput, error) {
	defer heartbeat.Keepalive(ctx, heartbeat.Interval)()
	if !twitterAPIIdentityValid(a, in.EventID, in.FixtureID, in.WorkflowID, in.RunID) || in.ExpectedRevision < 1 {
		return FetchTwitterAPIPageOutput{}, fmt.Errorf("invalid Twitter API page request")
	}
	current, err := a.Pool.LoadTwitterAPISearch(ctx, in.EventID, in.WorkflowID)
	if err != nil {
		return FetchTwitterAPIPageOutput{}, err
	}
	if current == nil || current.OwnerRunID != in.RunID ||
		(in.ExpectedRevision != current.Revision && in.ExpectedRevision != current.LastRequestRevision) {
		return FetchTwitterAPIPageOutput{}, pg.ErrTwitterAPIStateConflict
	}
	state := *current
	if !state.RequestInFlight && (in.ExpectedRevision == state.LastRequestRevision || state.Receipt != nil ||
		state.Stopped || state.CompletedAttempts >= state.Policy.MaxAttempts) {
		return FetchTwitterAPIPageOutput{State: state}, nil
	}
	now := time.Now().UTC()
	if !state.DeadlineAt.IsZero() && !now.Before(state.DeadlineAt) {
		state.RequestInFlight = false
		state.Stopped = true
		state.LastErrorClass = "discovery_deadline"
		state.AllowSeenStop = false
		return a.saveTwitterAPIFetch(ctx, in, *current, state)
	}
	if state.RequestInFlight {
		// An earlier delivery may have sent bytes. Count the uncertain request
		// once; never resend it inside a retried activity delivery.
		state = twitterAPIFailedState(state, "uncertain_request", true, now)
		return a.saveTwitterAPIFetch(ctx, in, *current, state)
	}
	if in.ExpectedRevision != state.Revision {
		return FetchTwitterAPIPageOutput{}, pg.ErrTwitterAPIStateConflict
	}
	if twitterAPIBudgetExhausted(state) {
		state.Stopped = true
		return a.saveTwitterAPIFetch(ctx, in, *current, state)
	}
	if now.Before(state.NextRequestAt) {
		return FetchTwitterAPIPageOutput{State: state, DeferredUntil: twitterAPIDeferUntil(state, state.NextRequestAt)}, nil
	}
	source := a.TwitterSources[discoverycontract.TwitterProviderIO]
	if source == nil || state.AccountID != source.AccountID() {
		return FetchTwitterAPIPageOutput{}, fmt.Errorf("twitter API account scope changed")
	}
	admission, err := a.Pool.AcquireTwitterAPIRequest(ctx, state.AccountID, state.Policy.RequestInterval)
	if err != nil {
		return FetchTwitterAPIPageOutput{}, err
	}
	if !admission.Admitted {
		return FetchTwitterAPIPageOutput{State: state, DeferredUntil: twitterAPIDeferUntil(state, admission.NotBefore)}, nil
	}
	state.Revision++
	state.RequestsMade++
	state.PageAttempts++
	state.RequestInFlight = true
	state.LastRequestRevision = current.Revision
	state, err = a.Pool.ReserveTwitterAPIPage(ctx, in.EventID, in.WorkflowID, in.RunID, current.Revision, state)
	if err != nil {
		return FetchTwitterAPIPageOutput{}, err // A consumed gate alone never authorizes HTTP.
	}
	requestCtx, cancel := context.WithTimeout(ctx, state.Policy.RequestTimeout)
	page, searchErr := source.SearchPage(requestCtx, state.Query, state.Cursor)
	canceled := requestCtx.Err()
	cancel()
	if ctx.Err() != nil {
		return FetchTwitterAPIPageOutput{}, ctx.Err()
	}
	if canceled != nil {
		return FetchTwitterAPIPageOutput{}, canceled
	}
	if errors.Is(searchErr, context.Canceled) {
		// Cancellation cannot prove whether the provider received the request.
		return FetchTwitterAPIPageOutput{}, context.Canceled
	}
	if errors.Is(searchErr, context.DeadlineExceeded) {
		return FetchTwitterAPIPageOutput{}, context.DeadlineExceeded
	}
	now = time.Now().UTC()
	if searchErr == nil {
		receipt, receiptErr := twitterAPIReceipt(page, state, in.EventID, in.FixtureID, now)
		if receiptErr == nil {
			next := state
			next.RequestInFlight = false
			next.LastErrorClass = ""
			next.Receipt = receipt
			return a.saveTwitterAPIFetch(ctx, in, state, next)
		}
		searchErr = &twitterapi.APIError{Class: twitterapi.ClassInvalidResponse, Retryable: true}
	}
	class, retryable := twitterAPIFailureClass(searchErr)
	var sourceErr *twitterapi.APIError
	if errors.As(searchErr, &sourceErr) && sourceErr.RetryAfter > 0 {
		if err := a.Pool.DelayTwitterAPIAccount(ctx, state.AccountID, sourceErr.RetryAfter); err != nil {
			return FetchTwitterAPIPageOutput{}, err
		}
	}
	return a.saveTwitterAPIFetch(ctx, in, state, twitterAPIFailedState(state, class, retryable, now))
}

// twitterAPIDeferUntil bounds this event's wait without shortening the shared
// provider hold, which must remain effective for every other account caller.
func twitterAPIDeferUntil(state discoverycontract.TwitterAPISearchState, until time.Time) time.Time {
	if !state.DeadlineAt.IsZero() && state.DeadlineAt.Before(until) {
		return state.DeadlineAt
	}
	return until
}

// saveTwitterAPIFetch performs one monotonic state transition without exposing
// receipt payloads or opaque cursor state in a failure message.
func (a *Activities) saveTwitterAPIFetch(ctx context.Context, in FetchTwitterAPIPageInput, previous, next discoverycontract.TwitterAPISearchState) (FetchTwitterAPIPageOutput, error) {
	next.Revision = previous.Revision + 1
	stored, err := a.Pool.SaveTwitterAPISearch(ctx, in.EventID, in.WorkflowID, in.RunID, previous.Revision, next)
	return FetchTwitterAPIPageOutput{State: stored}, err
}

// AckTwitterAPIPage advances only an already-durable receipt. Lost completion
// delivery cannot advance a second page because the exact revision is retained.
func (a *Activities) AckTwitterAPIPage(ctx context.Context, in AckTwitterAPIPageInput) (TwitterAPISearchOutput, error) {
	if !twitterAPIIdentityValid(a, in.EventID, in.FixtureID, in.WorkflowID, in.RunID) || in.ExpectedRevision < 1 {
		return TwitterAPISearchOutput{}, fmt.Errorf("invalid Twitter API page acknowledgement")
	}
	current, err := a.Pool.LoadTwitterAPISearch(ctx, in.EventID, in.WorkflowID)
	if err != nil {
		return TwitterAPISearchOutput{}, err
	}
	if current == nil || current.OwnerRunID != in.RunID {
		return TwitterAPISearchOutput{}, pg.ErrTwitterAPIStateConflict
	}
	if current.LastAcknowledgedRevision == in.ExpectedRevision {
		return TwitterAPISearchOutput{State: *current}, nil
	}
	if current.Revision != in.ExpectedRevision || current.Receipt == nil || current.RequestInFlight {
		return TwitterAPISearchOutput{}, pg.ErrTwitterAPIStateConflict
	}
	next := *current
	r := next.Receipt
	if twitterAPICursorInvalid(r, next) {
		return TwitterAPISearchOutput{}, fmt.Errorf("invalid Twitter API receipt pagination")
	}
	next.Revision++
	next.LastAcknowledgedRevision = in.ExpectedRevision
	next.Receipt = nil
	next.PageAttempts = 0
	seenStop := in.StopSeen && next.AllowSeenStop && !r.Unordered
	floorStop := r.ReachedFloor && !r.Unordered
	if floorStop || !r.HasNextPage || next.PagesCompleted+1 >= next.Policy.MaxPages || seenStop {
		next.CompletedAttempts++
		next.Cursor = ""
		next.SeenCursors = nil
		next.PagesCompleted = 0
		next.AllowSeenStop = floorStop || seenStop
		next.NextRequestAt = time.Now().UTC().Add(next.Policy.AttemptSpacing)
	} else {
		next.SeenCursors = append(append([]string(nil), next.SeenCursors...), next.Cursor)
		next.Cursor = r.NextCursor
		next.PagesCompleted++
		next.NextRequestAt = time.Time{}
	}
	if twitterAPIBudgetExhausted(next) {
		next.Stopped = true
	}
	stored, err := a.Pool.SaveTwitterAPISearch(ctx, in.EventID, in.WorkflowID, in.RunID, current.Revision, next)
	return TwitterAPISearchOutput{State: stored}, err
}

// twitterAPIIdentityValid refuses malformed commands before touching a pool.
func twitterAPIIdentityValid(a *Activities, eventID uuid.UUID, fixtureID int64, workflowID, runID string) bool {
	return a != nil && a.Pool != nil && a.Pool.Pool != nil && eventID != uuid.Nil && fixtureID > 0 &&
		workflowID != "" && len(workflowID) <= 255 && runID != "" && len(runID) <= 128
}

// twitterAPIBudgetExhausted never resets counters when a retry burst yields.
func twitterAPIBudgetExhausted(state discoverycontract.TwitterAPISearchState) bool {
	return state.CompletedAttempts >= state.Policy.MaxAttempts || state.UnavailableAttempts >= state.Policy.MaxUnavailableAttempts ||
		state.RequestsMade >= state.MaxRequests
}

// twitterAPIFailedState retains the cursor only within a bounded retry burst.
// Exhaustion yields a fresh scan without refunding cumulative budgets or
// counting the interrupted scan as usable. Waiting remains workflow-owned.
func twitterAPIFailedState(state discoverycontract.TwitterAPISearchState, class string, retryable bool, now time.Time) discoverycontract.TwitterAPISearchState {
	if state.Receipt != nil {
		return state
	}
	state.RequestInFlight = false
	state.UnavailableAttempts++
	state.LastErrorClass = class
	delay := state.YieldUnavailablePage()
	state.NextRequestAt = now.Add(delay)
	state.Stopped = !retryable || twitterAPIBudgetExhausted(state)
	return state
}

// twitterAPIFailureClass never persists a provider-controlled error class or
// raw cause. Permanent reviewed classes cannot be retried by a forged flag.
func twitterAPIFailureClass(err error) (string, bool) {
	var sourceErr *twitterapi.APIError
	if !errors.As(err, &sourceErr) {
		return string(twitterapi.ClassTransport), true
	}
	switch sourceErr.Class {
	case twitterapi.ClassUnauthorized, twitterapi.ClassCreditsExhausted, twitterapi.ClassInvalidRequest, twitterapi.ClassRedirect, twitterapi.ClassGone:
		return string(sourceErr.Class), false
	case twitterapi.ClassRateLimited, twitterapi.ClassUpstream, twitterapi.ClassTransport, twitterapi.ClassTimeout,
		twitterapi.ClassInvalidResponse, twitterapi.ClassBodyLimit:
		return string(sourceErr.Class), sourceErr.Retryable
	default:
		return string(twitterapi.ClassTransport), true
	}
}

// twitterAPIReceipt retains every parsed post for chronology diagnostics but
// nominates only native-video tweets at or after the immutable event floor.
func twitterAPIReceipt(page twitterapi.Page, state discoverycontract.TwitterAPISearchState, eventID uuid.UUID, fixtureID int64, now time.Time) (*discoverycontract.TwitterAPIPageReceipt, error) {
	r := &discoverycontract.TwitterAPIPageReceipt{
		TweetsParsed: len(page.Tweets), HasNextPage: page.HasNextPage, NextCursor: page.NextCursor,
		ReceivedAt: now, ReachedFloor: len(page.Tweets) > 0,
	}
	if len(page.Tweets) > 100 || twitterAPICursorInvalid(r, state) || (page.HasNextPage && len(page.Tweets) == 0) {
		return nil, fmt.Errorf("invalid Twitter API page")
	}
	seen := make(map[string]bool, len(page.Tweets))
	for i, tweet := range page.Tweets {
		url := discoverycontract.TwitterTweetURL(tweet.ID)
		if url == "" || tweet.ID[0] == '0' || tweet.CreatedAt.IsZero() || tweet.DurationSeconds < 0 ||
			math.IsNaN(tweet.DurationSeconds) || math.IsInf(tweet.DurationSeconds, 0) {
			return nil, fmt.Errorf("invalid Twitter API tweet evidence")
		}
		if i > 0 && tweet.CreatedAt.After(page.Tweets[i-1].CreatedAt) {
			r.Unordered = true
		}
		if !tweet.CreatedAt.Before(state.EarliestTweetAt) {
			r.ReachedFloor = false
		}
		if !tweet.HasVideo || seen[tweet.ID] {
			continue
		}
		seen[tweet.ID] = true
		r.VideoTweetIDs = append(r.VideoTweetIDs, tweet.ID)
		if tweet.CreatedAt.Before(state.EarliestTweetAt) {
			continue
		}
		videoURL := url
		if _, _, ok := discoverycontract.TwitterMP4Dimensions(tweet.MP4); ok {
			videoURL = tweet.MP4
		}
		r.Candidates = append(r.Candidates, discoverycontract.CandidateEvidence{
			EventID: eventID, FixtureID: fixtureID, SearchAttempt: state.CompletedAttempts + 1,
			Query: state.Query, TweetURL: url, VideoPageURL: videoURL, TweetText: twitterAPIText(tweet.Text),
			DurationSeconds: tweet.DurationSeconds, AgeMinutesAtDiscovery: max(0, now.Sub(tweet.CreatedAt).Minutes()),
		})
	}
	if r.Unordered {
		r.ReachedFloor = false
	}
	return r, nil
}

// twitterAPICursorInvalid rejects nonadvancing cursors before receipt storage
// and again at acknowledgement, including a loop to any acknowledged page.
func twitterAPICursorInvalid(r *discoverycontract.TwitterAPIPageReceipt, state discoverycontract.TwitterAPISearchState) bool {
	if len(r.NextCursor) > discoverycontract.TwitterAPICursorLimit ||
		strings.TrimSpace(r.NextCursor) != r.NextCursor || strings.IndexFunc(r.NextCursor, unicode.IsControl) >= 0 {
		return true
	}
	if !r.HasNextPage {
		return false
	}
	if r.NextCursor == "" || r.NextCursor == state.Cursor {
		return true
	}
	for _, previous := range state.SeenCursors {
		if r.NextCursor == previous {
			return true
		}
	}
	return false
}

// twitterAPIText bounds retained tweet evidence without splitting a UTF-8 rune.
func twitterAPIText(text string) string {
	text = strings.ToValidUTF8(text, "\uFFFD")
	if len(text) > 16384 {
		text = text[:16384]
		for !utf8.ValidString(text) {
			text = text[:len(text)-1]
		}
	}
	return text
}
