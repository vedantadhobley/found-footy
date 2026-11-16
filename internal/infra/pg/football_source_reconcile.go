// Native reconciliation commits elapsed-evidence transitions without legacy votes or external effects.
package pg

import (
	"context"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
)

// NativeReconcileOptions supplies server policy, never caller-owned source
// facts. Destructive transitions require this permission AND the latest stored
// delivery permission. Zero windows select the agreed continuous minute.
type NativeReconcileOptions struct {
	ConfirmationWindow time.Duration
	RemovalWindow      time.Duration
	DestructiveAllowed bool
	// ExpectedSessionID fences a particular runtime reader. Nil retains the
	// explicit current-state inspection behavior used by storage callers.
	ExpectedSessionID uuid.UUID
	// LifecycleEnabled extends the transaction to active fixture projection and
	// retirement. Storage-only callers retain their existing event-only behavior.
	LifecycleEnabled    bool
	TerminalGracePeriod time.Duration
	positiveOnly        bool
}

// NativeReconcileResult returns current recoverable work rather than ephemeral
// transition edges. Callers may retry warm/spawn/cleanup effects idempotently.
// PublicChanged describes this transaction only; it is not a notification receipt.
// Events includes current generations so retrying owners can republish dirty IDs.
type NativeReconcileResult struct {
	Fence            football.SourceFence
	Ordinal          int64
	Events           []*event.Event
	EventsToWarm     []*event.Event
	EventsToDiscover []*event.Event
	CleanupEventIDs  []uuid.UUID
	NextDeadline     *time.Time
	PublicChanged    bool
	Pending          bool
	Fixture          *fixture.Fixture
	Completed        bool
	Completion       fixture.CompletionAssessment
	ProjectionKnown  bool
	Health           *NativeHealthDecision
}

// ReconcileSourceFixture reads and reconciles only the current durable source
// state under its exact authority. The identity lock precedes the fixture lock
// to match fixture imports. Event locks serialize removal with video placement.
// No caller snapshot, cached edge receipt, Temporal call or public message can
// bypass the current lease/readiness/policy checks.
func (r *FootballSourceRepo) ReconcileSourceFixture(ctx context.Context, authority football.SourceAuthority, options NativeReconcileOptions) (NativeReconcileResult, error) {
	var result NativeReconcileResult
	if options.ConfirmationWindow == 0 {
		options.ConfirmationWindow = time.Minute
	}
	if options.RemovalWindow == 0 {
		options.RemovalWindow = time.Minute
	}
	if options.LifecycleEnabled && options.TerminalGracePeriod == 0 {
		options.TerminalGracePeriod = time.Hour
	}
	if authority.Match.Source != football.SourceESPN || options.ConfirmationWindow <= 0 || options.RemovalWindow <= 0 || (options.LifecycleEnabled && options.TerminalGracePeriod <= 0) {
		return result, football.ErrSourceConflict
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, footballIdentityLock); err != nil {
		return result, err
	}
	sourceHealth, err := r.lockNativeHealthTx(ctx, tx)
	if err != nil {
		return result, err
	}
	if err := lockSourceAuthority(ctx, tx, authority); err != nil {
		return result, err
	}
	if err := r.requireNativeHealthLane(ctx, tx, authority.FixtureID); err != nil {
		return result, err
	}
	state, live, _, err := loadSourceState(ctx, tx, authority.FixtureID)
	if err != nil {
		return result, err
	}
	if !live || state.Fence.Authority != authority || state.State != football.AcquisitionReady || state.Observation == nil {
		return result, football.ErrSourceFence
	}
	if options.ExpectedSessionID != uuid.Nil && state.Fence.SessionID != options.ExpectedSessionID {
		return result, football.ErrSourceFence
	}
	f, err := lockedFixture(ctx, tx, authority.FixtureID)
	if err != nil {
		return result, err
	}
	if f.State != fixture.StateActive {
		return result, football.ErrSourceConflict
	}
	var now time.Time
	var storedDestructive bool
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp(),destructive_allowed FROM fixture_source_state WHERE fixture_id=$1`, f.ID).Scan(&now, &storedDestructive); err != nil {
		return result, err
	}
	options.DestructiveAllowed = options.DestructiveAllowed && storedDestructive
	result.Fence, result.Ordinal, result.Fixture = state.Fence, state.Ordinal, f
	result.Health, err = r.foldNativeHealthTx(ctx, tx, state, state.SourceDelivery, state.Observation, now, sourceHealth, false)
	if err != nil {
		return NativeReconcileResult{}, err
	}
	if result.Health != nil {
		options.DestructiveAllowed = options.DestructiveAllowed && result.Health.AppliedPolicy == providerintegrity.PolicyTrusted
		options.positiveOnly = result.Health.AppliedPolicy == providerintegrity.PolicyPositiveOnly
		if result.Health.AppliedPolicy == providerintegrity.PolicyRejected {
			occurrences, err := lockNativeOccurrences(ctx, tx, authority)
			if err != nil {
				return NativeReconcileResult{}, err
			}
			if err := loadNativeOwedWork(ctx, tx, authority, occurrences, &result); err != nil {
				return NativeReconcileResult{}, err
			}
			if err := checkNativeReconcileFence(ctx, tx, state); err != nil {
				return NativeReconcileResult{}, err
			}
			return result, tx.Commit(ctx)
		}
	}
	if options.LifecycleEnabled {
		projected, known, changed, err := projectNativeFixtureTx(ctx, tx, f, state, now, options.DestructiveAllowed)
		if err != nil {
			return NativeReconcileResult{}, err
		}
		f, result.Fixture, result.ProjectionKnown = projected, projected, known
		result.PublicChanged = changed
	}
	occurrences, err := lockNativeOccurrences(ctx, tx, authority)
	if err != nil {
		return result, err
	}
	result.Fence, result.Ordinal = state.Fence, state.Ordinal
	for _, occurrence := range occurrences {
		if occurrence.Evidence == nil {
			continue
		}
		current, err := lockedNativeGeneration(ctx, tx, occurrence)
		if err != nil {
			return NativeReconcileResult{}, err
		}
		changed, pending, deadline, err := reconcileNativeOccurrenceTx(ctx, tx, f, occurrence, current, now, options)
		if err != nil {
			return NativeReconcileResult{}, err
		}
		result.PublicChanged = result.PublicChanged || changed
		result.Pending = result.Pending || pending
		if deadline != nil && (result.NextDeadline == nil || deadline.Before(*result.NextDeadline)) {
			result.NextDeadline = deadline
		}
	}
	if options.LifecycleEnabled {
		// Canonical transitions above can replace pointers and accepted facts.
		// Completion must assess the final transaction state, not the old slice.
		occurrences, err = lockNativeOccurrences(ctx, tx, authority)
		if err != nil {
			return NativeReconcileResult{}, err
		}
		if err := completeNativeFixtureTx(ctx, tx, state, occurrences, now, options, &result); err != nil {
			return NativeReconcileResult{}, err
		}
	}
	if err := loadNativeOwedWork(ctx, tx, authority, occurrences, &result); err != nil {
		return NativeReconcileResult{}, err
	}
	if err := checkNativeReconcileFence(ctx, tx, state); err != nil {
		return NativeReconcileResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return NativeReconcileResult{}, err
	}
	return result, nil
}

// reconcileNativeOccurrenceTx applies at most creation plus confirmation; a
// correction retires and replaces in one transaction without reviving history.
func reconcileNativeOccurrenceTx(ctx context.Context, tx pgx.Tx, f *fixture.Fixture, occurrence football.SourceOccurrence, current *event.Event, now time.Time, options NativeReconcileOptions) (bool, bool, *time.Time, error) {
	evidence := *occurrence.Evidence
	var generation *football.IncidentGeneration
	if current != nil {
		generation = &football.IncidentGeneration{Incident: occurrence.AcceptedIncident, Triggered: current.DownstreamTriggered, Removed: current.Removed}
	}
	plan, err := football.PlanIncidentTransition(generation, evidence, now, options.ConfirmationWindow, options.RemovalWindow)
	if err != nil {
		return false, false, nil, err
	}
	if (plan.Action == football.IncidentRemove || plan.Action == football.IncidentReplace) && !options.DestructiveAllowed {
		return false, true, nil, nil
	}
	switch plan.Action {
	case football.IncidentNoop:
		return false, plan.Deadline != nil, plan.Deadline, nil
	case football.IncidentRemove:
		err := removeNativeSourceEventTx(ctx, tx, current, evidence, now, false)
		return err == nil, false, nil, err
	case football.IncidentCreate, football.IncidentReplace:
		if occurrence.LastGeneration == math.MaxInt64 {
			return false, false, nil, football.ErrSourceConflict
		}
		if plan.Action == football.IncidentReplace {
			if err := removeNativeSourceEventTx(ctx, tx, current, evidence, now, true); err != nil {
				return false, false, nil, err
			}
		}
		command := football.SourceEventCreate{EventID: uuid.New(), OccurrenceID: occurrence.ID}
		created, err := nativeEventFromIncident(ctx, tx, f, evidence.Ref.Match.Source, command, occurrence.LastGeneration+1, *evidence.Incident)
		if err != nil {
			return false, false, nil, err
		}
		if evidence.FirstSeenAt != nil {
			created.FirstSeenAt = *evidence.FirstSeenAt
		}
		if err := insertNativeSourceEventTx(ctx, tx, created, *evidence.Incident); err != nil {
			return false, false, nil, err
		}
		next, err := football.PlanIncidentTransition(&football.IncidentGeneration{Incident: evidence.Incident}, evidence, now, options.ConfirmationWindow, options.RemovalWindow)
		if err != nil {
			return false, false, nil, err
		}
		if next.Action == football.IncidentConfirm {
			err := confirmNativeSourceEventTx(ctx, tx, created, evidence, now)
			return err == nil, false, nil, err
		}
		return true, next.Deadline != nil, next.Deadline, nil
	case football.IncidentConfirm:
		incoming := *evidence.Incident
		if options.positiveOnly {
			incoming = positiveNativeRefinement(*occurrence.AcceptedIncident, incoming)
		}
		if _, err := refineNativeSourceEventTx(ctx, tx, f, current, incoming); err != nil {
			return false, false, nil, err
		}
		err := confirmNativeSourceEventTx(ctx, tx, current, evidence, now)
		return err == nil, false, nil, err
	case football.IncidentRefine:
		incoming := *evidence.Incident
		if options.positiveOnly {
			incoming = positiveNativeRefinement(*occurrence.AcceptedIncident, incoming)
		}
		changed, err := refineNativeSourceEventTx(ctx, tx, f, current, incoming)
		return changed, plan.Deadline != nil, plan.Deadline, err
	default:
		return false, false, nil, football.ErrSourceConflict
	}
}
