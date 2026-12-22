// Native feed effects run independently so browser/media latency cannot stall source reconciliation deadlines.
package workflow

import (
	"errors"
	"slices"
	"sort"
	"time"

	"github.com/google/uuid"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	fleetactivity "github.com/vedantadhobley/found-footy/internal/activity/fleet"
	feedactivity "github.com/vedantadhobley/found-footy/internal/activity/footballfeed"
	livefeedactivity "github.com/vedantadhobley/found-footy/internal/activity/livefeed"
	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	feedcontract "github.com/vedantadhobley/found-footy/internal/contract/footballfeed"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

const footballFeedBrowserChangeID = "ff-109-feed-browser-owner-v1"

// footballFeedActivity tracks one independently cancellable activity attempt.
type footballFeedActivity struct {
	future workflow.Future
	cancel workflow.CancelFunc
}

// footballFeedCleanup tracks the exact release required by an immutable removal.
type footballFeedCleanup struct {
	footballFeedActivity
	release fleetactivity.ReleaseFirefoxInput
}

// footballFeedPublication retains the exact target acknowledged by one request,
// never the latest desired state that might arrive while that request is running.
type footballFeedPublication struct {
	footballFeedActivity
	target *feedcontract.Publication
}

// footballFeedEffects is a small typed in-memory coordinator, not another
// durable command ledger. Canonical reads recover unfinished work after CAN.
type footballFeedEffects struct {
	ctx              workflow.Context
	authority        football.SourceAuthority
	warming          map[uuid.UUID]footballFeedActivity
	provisional      map[uuid.UUID]string // empty until a warm-up returns its immutable ID
	withdrawing      map[uuid.UUID]footballFeedActivity
	discovering      map[uuid.UUID]footballFeedActivity
	cleaning         map[uuid.UUID]footballFeedCleanup
	cleanupRequired  map[uuid.UUID]fleetactivity.ReleaseFirefoxInput
	cleanupDone      map[uuid.UUID]bool
	publication      *footballFeedPublication
	publicationDirty bool
	publicationAck   *feedcontract.Publication
	publicationWant  *feedcontract.Publication
	closed           bool
}

// newFootballFeedEffects owns only effect contexts; the reader and owner timers
// retain their independent cancellation and scheduling boundaries.
func newFootballFeedEffects(ctx workflow.Context, authority football.SourceAuthority) *footballFeedEffects {
	return &footballFeedEffects{ctx: ctx, authority: authority,
		warming: make(map[uuid.UUID]footballFeedActivity), discovering: make(map[uuid.UUID]footballFeedActivity),
		provisional: make(map[uuid.UUID]string), withdrawing: make(map[uuid.UUID]footballFeedActivity),
		cleaning: make(map[uuid.UUID]footballFeedCleanup), cleanupRequired: make(map[uuid.UUID]fleetactivity.ReleaseFirefoxInput), cleanupDone: make(map[uuid.UUID]bool)}
}

// Accept schedules independent current work without awaiting any activity.
// Current projections compare against acknowledged publication, including at
// terminal states. Older activity results retain full-dirty compatibility.
func (e *footballFeedEffects) Accept(state feedactivity.ReconcileFootballFeedOutput, sessionID uuid.UUID) {
	if e.closed {
		return
	}
	// A newer activity can complete on an older workflow worker during rollout.
	// It ignored the added result field and issued no browser commands.
	if state.OwnedBrowser && workflow.GetVersion(e.ctx, footballFeedBrowserChangeID, workflow.DefaultVersion, 1) == workflow.DefaultVersion {
		state.OwnedBrowser = false
	}
	e.publicationWant = copyFootballFeedPublication(state.Publication)
	e.publicationDirty = state.Publication == nil
	e.Poll()
	e.startPublication()
	for _, id := range state.CleanupEventIDs {
		if e.cleanupDone[id] {
			continue
		}
		release := e.cleanupRequired[id]
		if containerID, provisional := e.provisional[id]; provisional || (state.OwnedBrowser && release.WorkflowID == "") {
			release = naturalBrowserRelease(id, containerID)
			delete(e.provisional, id)
		} else if state.FleetEnabled && release.EventID == uuid.Nil {
			release.EventID = id
		}
		e.cleanupRequired[id] = release
		if work, ok := e.warming[id]; ok {
			work.cancel()
		}
		if work, ok := e.discovering[id]; ok {
			work.cancel()
		}
	}
	for _, id := range footballFeedEffectIDs(e.cleanupRequired) {
		if _, ok := e.cleaning[id]; !ok {
			e.startCleanup(id, e.cleanupRequired[id])
		}
	}
	e.reconcileProvisional(state)
	if state.Stop || state.AccessRefused {
		e.cancelPendingSetup()
		return
	}
	if !state.Ready {
		return
	}
	if state.FleetEnabled || state.OwnedBrowser {
		for _, id := range state.WarmEventIDs {
			if e.cleanupDone[id] {
				continue
			}
			if _, cleanup := e.cleanupRequired[id]; cleanup {
				continue
			}
			if _, withdrawing := e.withdrawing[id]; withdrawing || e.provisional[id] != "" {
				continue
			}
			if _, running := e.warming[id]; !running {
				input := fleetactivity.ProvisionFirefoxInput{EventID: id}
				if state.OwnedBrowser {
					input.WorkflowID = discoverycontract.NaturalBrowserOwner(id).WorkflowID
					input.Warmup = true
					e.provisional[id] = ""
				}
				ctx, cancel := workflow.WithCancel(e.ctx)
				e.warming[id] = footballFeedActivity{future: workflow.ExecuteActivity(ctx, "ProvisionFirefox", input), cancel: cancel}
			}
		}
	}
	for _, id := range state.DiscoverEventIDs {
		if e.cleanupDone[id] {
			continue
		}
		if _, cleanup := e.cleanupRequired[id]; cleanup {
			continue
		}
		if _, running := e.discovering[id]; !running {
			ctx, cancel := workflow.WithCancel(e.ctx)
			e.discovering[id] = footballFeedActivity{future: workflow.ExecuteActivity(ctx, "EnsureFootballEventDiscovery", feedactivity.EnsureFootballEventDiscoveryInput{
				Authority: e.authority, SessionID: sessionID, EventID: id}), cancel: cancel}
		}
	}
}

// naturalBrowserRelease targets the natural operation even if its warm-up
// response was lost. The activity rechecks ownership and demand before removal.
func naturalBrowserRelease(id uuid.UUID, containerID string) fleetactivity.ReleaseFirefoxInput {
	return fleetactivity.ReleaseFirefoxInput{
		EventID: id, WorkflowID: discoverycontract.NaturalBrowserOwner(id).WorkflowID, ContainerID: containerID,
	}
}

// reconcileProvisional hands confirmed events to discovery without waiting for
// warm-up. Lost eligibility only withdraws a browser; it must never tear down
// the event or its media. A late provision also checks durable demand itself.
func (e *footballFeedEffects) reconcileProvisional(state feedactivity.ReconcileFootballFeedOutput) {
	for _, id := range footballFeedEffectIDs(e.provisional) {
		if slices.Contains(state.DiscoverEventIDs, id) {
			delete(e.provisional, id)
			continue
		}
		if state.OwnedBrowser && !state.Stop && !state.AccessRefused && (!state.Ready || slices.Contains(state.WarmEventIDs, id)) {
			continue
		}
		if work, ok := e.warming[id]; ok {
			work.cancel()
		}
		ctx, cancel := workflow.WithCancel(e.ctx)
		input := naturalBrowserRelease(id, e.provisional[id])
		e.withdrawing[id] = footballFeedActivity{future: workflow.ExecuteActivity(ctx, "ReleaseFirefox", input), cancel: cancel}
		delete(e.provisional, id)
	}
}

// Poll harvests completed work only. Failed cleanup remains required until the
// next Accept retries it. Discovery is never marked permanently done: a pending
// canonical checklist must keep receiving the existing spawner's recovery checks.
func (e *footballFeedEffects) Poll() {
	e.harvestSetup(e.warming, "warm", e.provisional)
	e.harvestSetup(e.withdrawing, "withdraw", nil)
	e.harvestSetup(e.discovering, "discovery", nil)
	for _, id := range footballFeedEffectIDs(e.cleaning) {
		work := e.cleaning[id]
		if !work.future.IsReady() {
			continue
		}
		err := work.future.Get(e.ctx, nil)
		work.cancel()
		delete(e.cleaning, id)
		if err == nil && e.cleanupRequired[id] == work.release {
			e.cleanupDone[id] = true
			delete(e.cleanupRequired, id)
		} else if err != nil && !temporal.IsCanceledError(err) {
			workflow.GetLogger(e.ctx).Warn("football event cleanup failed; owner will retry", "event_id", id, "error", err)
		}
	}
	if e.publication != nil && e.publication.future.IsReady() {
		target := e.publication.target
		err := e.publication.future.Get(e.ctx, nil)
		e.publication.cancel()
		e.publication = nil
		if err != nil {
			e.publicationAck = nil
			e.publicationDirty = true
			if !temporal.IsCanceledError(err) {
				workflow.GetLogger(e.ctx).Warn("football fixture update failed; owner will retry", "error", err)
			}
		} else {
			e.publicationAck = target
			e.startPublication()
		}
	}
}

// RetryPending retries only previously accepted cleanup/publication obligations.
// Terminal safety ticks must not create fresh dirty intents that can outpace a
// slow publisher forever, or restart optional warm/discovery setup.
func (e *footballFeedEffects) RetryPending() {
	if e.closed {
		return
	}
	e.Poll()
	e.startPublication()
	for _, id := range footballFeedEffectIDs(e.cleanupRequired) {
		if _, running := e.cleaning[id]; !running {
			e.startCleanup(id, e.cleanupRequired[id])
		}
	}
}

// harvestSetup removes completed independent setup attempts without waiting or
// treating a failed optional warmup as a terminal cleanup/publication obligation.
// Only the warming lane records results, and only while the feed owns them.
func (e *footballFeedEffects) harvestSetup(work map[uuid.UUID]footballFeedActivity, phase string, provisional map[uuid.UUID]string) {
	for _, id := range footballFeedEffectIDs(work) {
		attempt := work[id]
		if !attempt.future.IsReady() {
			continue
		}
		var result any
		var provision fleetactivity.ProvisionFirefoxOutput
		if _, owned := provisional[id]; owned {
			result = &provision
		}
		err := attempt.future.Get(e.ctx, result)
		if err == nil && provision.ContainerID != "" {
			provisional[id] = provision.ContainerID
		}
		attempt.cancel()
		delete(work, id)
		if err != nil && !temporal.IsCanceledError(err) {
			workflow.GetLogger(e.ctx).Warn("football event effect failed", "event_id", id, "phase", phase, "error", err)
		}
	}
}

// AddToSelector wakes the owner when independent effects finish. Callbacks only
// harvest; they never change reconciliation flags or block another source wake.
func (e *footballFeedEffects) AddToSelector(selector workflow.Selector) {
	for _, id := range footballFeedEffectIDs(e.warming) {
		selector.AddFuture(e.warming[id].future, func(workflow.Future) { e.Poll() })
	}
	for _, id := range footballFeedEffectIDs(e.withdrawing) {
		selector.AddFuture(e.withdrawing[id].future, func(workflow.Future) { e.Poll() })
	}
	for _, id := range footballFeedEffectIDs(e.discovering) {
		selector.AddFuture(e.discovering[id].future, func(workflow.Future) { e.Poll() })
	}
	for _, id := range footballFeedEffectIDs(e.cleaning) {
		selector.AddFuture(e.cleaning[id].future, func(workflow.Future) { e.Poll() })
	}
	if e.publication != nil {
		selector.AddFuture(e.publication.future, func(workflow.Future) { e.Poll() })
	}
}

// Settled requires successful cleanup and publication acknowledgements. Failed
// publication or teardown cannot make a terminal owner look finished.
func (e *footballFeedEffects) Settled() bool {
	return len(e.warming) == 0 && len(e.withdrawing) == 0 && len(e.discovering) == 0 && len(e.cleaning) == 0 && len(e.cleanupRequired) == 0 && e.publication == nil && !e.publicationPending()
}

// Close cancels owned effect contexts on exit/CAN; durable canonical work, not
// these futures, is the next owner's source of recovery.
func (e *footballFeedEffects) Close() {
	if e.closed {
		return
	}
	e.closed = true
	e.cancelPendingSetup()
	for _, id := range footballFeedEffectIDs(e.withdrawing) {
		e.withdrawing[id].cancel()
	}
	for _, id := range footballFeedEffectIDs(e.cleaning) {
		e.cleaning[id].cancel()
	}
	if e.publication != nil {
		e.publication.cancel()
	}
}

// cancelPendingSetup prevents warming or newly starting old work after stop.
func (e *footballFeedEffects) cancelPendingSetup() {
	for _, id := range footballFeedEffectIDs(e.warming) {
		e.warming[id].cancel()
	}
	for _, id := range footballFeedEffectIDs(e.discovering) {
		e.discovering[id].cancel()
	}
}

// startPublication coalesces accepts while one request is in flight. A failed
// attempt waits for the next Accept, avoiding an unbounded hot retry loop.
func (e *footballFeedEffects) startPublication() {
	if e.closed || e.publication != nil || !e.publicationPending() {
		return
	}
	input := livefeedactivity.FixtureBatchInput{UpdateIDs: []int64{e.authority.FixtureID}}
	if !e.publicationDirty && e.publicationAck != nil && e.publicationWant != nil && e.publicationAck.StructuralHash == e.publicationWant.StructuralHash {
		input = livefeedactivity.FixtureBatchInput{Statuses: []livefeedactivity.FixtureStatusEntry{{FixtureID: e.authority.FixtureID, Projection: e.publicationWant.Presentation}}}
	}
	ctx, cancel := workflow.WithCancel(e.ctx)
	e.publicationDirty = false
	e.publication = &footballFeedPublication{footballFeedActivity: footballFeedActivity{future: workflow.ExecuteActivity(ctx, "PublishFixtureBatch", input), cancel: cancel},
		target: copyFootballFeedPublication(e.publicationWant)}
}

// publicationPending compares the latest desired projection with the last
// successful captured target. Failed sends make acknowledgement uncertain.
func (e *footballFeedEffects) publicationPending() bool {
	if e.publicationDirty {
		return true
	}
	if e.publicationWant == nil {
		return false
	}
	return e.publicationAck == nil || e.publicationAck.StructuralHash != e.publicationWant.StructuralHash ||
		!e.publicationAck.Presentation.Equal(e.publicationWant.Presentation)
}

// copyFootballFeedPublication detaches nullable clock fields so later desired
// state cannot mutate the target of an in-flight status publication.
func copyFootballFeedPublication(value *feedcontract.Publication) *feedcontract.Publication {
	if value == nil {
		return nil
	}
	copy := *value
	if value.Presentation.Clock.Minute != nil {
		minute := *value.Presentation.Clock.Minute
		copy.Presentation.Clock.Minute = &minute
	}
	if value.Presentation.Clock.Extra != nil {
		extra := *value.Presentation.Clock.Extra
		copy.Presentation.Clock.Extra = &extra
	}
	return &copy
}

// startCleanup runs one event's ordered teardown without serializing unrelated
// events or the owner's evidence deadline. Release still runs after destroy
// failure; cancellation failure remains an obligation unless the event is gone.
func (e *footballFeedEffects) startCleanup(id uuid.UUID, release fleetactivity.ReleaseFirefoxInput) {
	ctx, cancel := workflow.WithCancel(e.ctx)
	future, done := workflow.NewFuture(ctx)
	e.cleaning[id] = footballFeedCleanup{footballFeedActivity: footballFeedActivity{future: future, cancel: cancel}, release: release}
	workflow.Go(ctx, func(ctx workflow.Context) {
		cancelErr := workflow.RequestCancelExternalWorkflow(ctx, "event-"+id.String(), "").Get(ctx, nil)
		if footballFeedCancellationGone(cancelErr) {
			cancelErr = nil
		}
		if ctx.Err() != nil {
			done.Set(nil, ctx.Err())
			return
		}
		destroyCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: 2 * time.Minute, RetryPolicy: workflow.GetActivityOptions(e.ctx).RetryPolicy})
		destroyErr := workflow.ExecuteActivity(destroyCtx, "DestroyEvent", videoactivity.DestroyEventInput{EventID: id}).Get(ctx, nil)
		var releaseErr error
		if release.EventID != uuid.Nil && ctx.Err() == nil {
			releaseErr = workflow.ExecuteActivity(ctx, "ReleaseFirefox", release).Get(ctx, nil)
		}
		done.Set(nil, errors.Join(cancelErr, destroyErr, releaseErr))
	})
}

// footballFeedCancellationGone recognizes the SDK's missing/completed execution
// outcome without swallowing unrelated cancellation-service failures.
func footballFeedCancellationGone(err error) bool {
	var unknown *temporal.UnknownExternalWorkflowExecutionError
	var notFound *serviceerror.NotFound
	return errors.As(err, &unknown) || errors.As(err, &notFound)
}

// footballFeedEffectIDs gives map-backed future handling deterministic order.
func footballFeedEffectIDs[T any](values map[uuid.UUID]T) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(values))
	for id := range values {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	return ids
}
