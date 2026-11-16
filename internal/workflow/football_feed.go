// Native fixture ownership supervises one fenced reader and durable incident deadlines without polling ESPN.
package workflow

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	feedactivity "github.com/vedantadhobley/found-footy/internal/activity/footballfeed"
	feedcontract "github.com/vedantadhobley/found-footy/internal/contract/footballfeed"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

const (
	footballFeedSafetyInterval = 30 * time.Second
	footballFeedReaderBudget   = 6 * time.Hour
	footballFeedHistoryCycles  = 512
	footballFeedHardCycles     = 1024
)

// FootballFeedWorkflowInput pins reviewed source routing independently of the
// canonical fixture and authority epoch. It never assigns or transfers ownership.
type FootballFeedWorkflowInput struct {
	Authority football.SourceAuthority
	League    string
}

// FootballFeedWorkflowOutput reports tracking exit or source refusal. Canonical
// status and completion changes belong to the fenced reconciliation transaction,
// never to returning this workflow result.
type FootballFeedWorkflowOutput struct {
	Stopped       bool
	AccessRefused bool
}

// FootballFeedWorkflow rereads durable state after hints, exact incident
// deadlines and a cheap DB-only safety timer. No source document enters history.
// Reader execution uses its own lane; source failures yield their waits to
// Temporal. Failed post-commit work is recovered from canonical/checklist state.
func FootballFeedWorkflow(ctx workflow.Context, in FootballFeedWorkflowInput) (FootballFeedWorkflowOutput, error) {
	var output FootballFeedWorkflowOutput
	if !in.Authority.ValidBinding() || in.Authority.Match.Source != football.SourceESPN || in.Authority.Epoch < 1 ||
		in.League == "" || workflow.GetInfo(ctx).WorkflowExecution.ID != feedcontract.FeedWorkflowID(in.Authority) {
		return output, temporal.NewNonRetryableApplicationError("invalid football feed owner", "football_feed_owner_invalid", nil)
	}
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 30 * time.Second,
		RetryPolicy:         &temporal.RetryPolicy{InitialInterval: time.Second, BackoffCoefficient: 2, MaximumAttempts: 3},
	})
	wakes := workflow.GetSignalChannel(ctx, feedcontract.ChangedSignal)
	effects := newFootballFeedEffects(ctx, in.Authority)
	defer effects.Close()
	var reader workflow.Future
	var cancelReader workflow.CancelFunc
	var sessionID uuid.UUID
	var retryAt, deadline *time.Time
	var handledOrdinal int64
	var attempts, cycles int
	var terminating, blocked bool
	var terminalWorkLoaded bool
	lastPending := true
	needReconcile := true
	safetyAt := workflow.Now(ctx)

	// Waiting for cancellation before exit or ContinueAsNew prevents overlapping
	// live sockets. The reader's exact-fence release and DB lease cover crashes.
	defer func() {
		if reader != nil {
			cancelReader()
			cleanup, _ := workflow.NewDisconnectedContext(ctx)
			_ = reader.Get(cleanup, nil)
		}
	}()
	for {
		if ctx.Err() != nil {
			return output, ctx.Err()
		}
		effects.Poll()
		if terminalWorkLoaded && effects.Settled() {
			return FootballFeedWorkflowOutput{Stopped: terminating, AccessRefused: blocked}, nil
		}
		// A pathological stream or prolonged storage failure must not grow one
		// history forever. Hard rotation resets unfinished confirmation credit;
		// current source controls and committed work survive in Postgres.
		if cycles >= footballFeedHardCycles || workflow.GetInfo(ctx).GetCurrentHistoryLength() >= 20000 ||
			(cycles >= footballFeedHistoryCycles && !lastPending && effects.Settled()) {
			return output, workflow.NewContinueAsNewError(ctx, FootballFeedWorkflow, in)
		}
		if reader != nil && reader.IsReady() {
			var stopped feedactivity.ReadFootballFeedOutput
			err := reader.Get(ctx, &stopped)
			reader, cancelReader = nil, nil
			var permanent *temporal.ApplicationError
			if errors.As(err, &permanent) && permanent.NonRetryable() {
				return output, err
			}
			if stopped.Stable {
				attempts = 0
			}
			at := workflow.Now(ctx).Add(footballFeedRetryDelay(in.Authority, attempts))
			if stopped.RetryNotBefore != nil && (err == nil || stopped.RetryNotBefore.After(at)) {
				at = *stopped.RetryNotBefore
			}
			if stopped.Failure != football.SourceFailureNone || err != nil {
				attempts = min(attempts+1, 7)
			}
			retryAt = &at
			terminating, blocked = terminating || stopped.Stop, blocked || stopped.AccessRefused
			if err != nil {
				workflow.GetLogger(ctx).Warn("football reader interrupted", "error", err)
			}
			needReconcile = true
		}
		if reader == nil && !terminating && !blocked && (retryAt == nil || !workflow.Now(ctx).Before(*retryAt)) {
			if err := workflow.SideEffect(ctx, func(workflow.Context) any { return uuid.New() }).Get(&sessionID); err != nil {
				return output, err
			}
			handledOrdinal = 0
			readerCtx, cancel := workflow.WithCancel(ctx)
			cancelReader = cancel
			readerCtx = workflow.WithActivityOptions(readerCtx, workflow.ActivityOptions{
				TaskQueue:             feedcontract.ReaderTaskQueue(workflow.GetInfo(ctx).TaskQueueName),
				StartToCloseTimeout:   footballFeedReaderBudget,
				HeartbeatTimeout:      30 * time.Second,
				WaitForCancellation:   true,
				DisableEagerExecution: true,
				RetryPolicy:           &temporal.RetryPolicy{MaximumAttempts: 1},
			})
			reader = workflow.ExecuteActivity(readerCtx, "ReadFootballFeed", feedactivity.ReadFootballFeedInput{
				Authority: in.Authority, League: in.League, SessionID: sessionID,
				RetryDelay: footballFeedRetryDelay(in.Authority, attempts),
			})
			retryAt = nil
			needReconcile = true
		}
		if needReconcile && terminalWorkLoaded {
			// The terminal work set is already loaded. Retry failed obligations
			// without queuing a new dirty intent behind a slow final publisher.
			effects.RetryPending()
			needReconcile = false
			safetyAt = workflow.Now(ctx).Add(footballFeedSafetyInterval)
			cycles++
		} else if needReconcile {
			var state feedactivity.ReconcileFootballFeedOutput
			err := workflow.ExecuteActivity(ctx, "ReconcileFootballFeed", feedactivity.ReconcileFootballFeedInput{
				Authority: in.Authority, SessionID: sessionID,
			}).Get(ctx, &state)
			needReconcile, deadline = false, nil
			safetyAt = workflow.Now(ctx).Add(footballFeedSafetyInterval)
			cycles++
			if err != nil {
				if ctx.Err() != nil {
					return output, ctx.Err()
				}
				workflow.GetLogger(ctx).Warn("football feed reconciliation failed", "error", err)
			} else {
				if state.Fence.SessionID == sessionID {
					handledOrdinal = max(handledOrdinal, state.Ordinal)
				}
				terminating, blocked = terminating || state.Stop, blocked || state.AccessRefused
				if reader == nil && state.RetryNotBefore != nil && (retryAt == nil || state.RetryNotBefore.After(*retryAt)) {
					retryAt = state.RetryNotBefore
				}
				if terminating || blocked {
					if reader != nil {
						cancelReader()
						_ = reader.Get(ctx, nil)
						reader, cancelReader = nil, nil
					}
				}
				state.Stop, state.AccessRefused = terminating, blocked
				effects.Accept(state, sessionID)
				terminalWorkLoaded = terminating || blocked
				lastPending = state.Pending
				if state.Ready && !terminating && !blocked {
					deadline = state.NextDeadline
				}
			}
		}
		var wake feedcontract.Wake
		for wakes.ReceiveAsync(&wake) {
			if wake.SessionID == sessionID && wake.Ordinal > handledOrdinal {
				needReconcile = true
			}
		}
		if needReconcile || (reader != nil && reader.IsReady()) {
			continue
		}
		now := workflow.Now(ctx)
		until := safetyAt
		if deadline != nil && deadline.Before(until) {
			until = *deadline
		}
		if reader == nil && !terminating && !blocked && retryAt != nil && retryAt.Before(until) {
			until = *retryAt
		}
		if !now.Before(until) {
			needReconcile = true
			continue
		}
		waitCtx, stopWait := workflow.WithCancel(ctx)
		timer := workflow.NewTimer(waitCtx, until.Sub(now))
		selector := workflow.NewSelector(ctx)
		selector.AddFuture(timer, func(workflow.Future) { needReconcile = true })
		if reader != nil {
			selector.AddFuture(reader, func(workflow.Future) { needReconcile = true })
		}
		effects.AddToSelector(selector)
		selector.AddReceive(wakes, func(channel workflow.ReceiveChannel, _ bool) {
			channel.Receive(ctx, &wake)
			needReconcile = wake.SessionID == sessionID && wake.Ordinal > handledOrdinal
		})
		selector.Select(ctx)
		stopWait()
	}
}

// footballFeedRetryDelay preserves bounded exponential recovery with a stable
// per-fixture stagger. Source Retry-After can extend it, never be shortened by it.
func footballFeedRetryDelay(authority football.SourceAuthority, attempt int) time.Duration {
	attempt = max(0, min(attempt, 7))
	delay := 5 * time.Second
	for i := 0; i < min(attempt, 4); i++ {
		delay = min(2*delay, time.Minute)
	}
	stagger := (authority.FixtureID%201 + (authority.Epoch%201)*31 + int64(attempt)*17) % 201
	return delay + time.Duration(int64(delay)*stagger/1000)
}
