// A single HTTP final can restore a real ready claim without repairing archival incidents.
package footballfeed

import (
	"context"
	"errors"
	"math"
	"time"

	"go.temporal.io/sdk/temporal"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/espn"
)

// terminalSummaryReader is optional for isolated historical reader substitutes.
// The production adapter exposes one bounded request, not a polling loop.
type terminalSummaryReader interface {
	ReadTerminalSummary(context.Context, espn.ReaderTopic) (espn.Result, error)
}

// terminalRevalidationStore rejects any changed or unsettled canonical history
// atomically before the new document can advance health or incident evidence.
type terminalRevalidationStore interface {
	PersistTerminalRevalidation(context.Context, football.SourceFence, football.SourceDelivery, time.Duration, time.Duration) (football.SourceState, error)
}

// revalidateTerminal tries acquisition once after an expired terminal topic.
// Normal source health and canonical reconciliation remain the only authority
// for completion. Failures retain the ordinary durable parking path.
func (s *readerSession) revalidateTerminal(firstFinal bool) (bool, error) {
	reader, canRead := s.activities.Reader.(terminalSummaryReader)
	store, canStore := s.activities.Sources.(terminalRevalidationStore)
	if !canRead || !canStore || !s.activities.DestructiveAllowed || s.state.Continuity == math.MaxInt64 || s.state.Ordinal >= math.MaxInt64-2 {
		return false, nil
	}
	// An RC 404 can interrupt a ready session. Revoke the failed stream's
	// snapshot and mutation permission before the owner can act on them
	// during the HTTP wait. Even a refused fetch must park this new continuity.
	start := football.SourceDelivery{Ordinal: s.state.Ordinal + 1, Continuity: s.state.Continuity + 1,
		State: football.AcquisitionCatchingUp, Baseline: true, ReceivedAt: s.now().UTC()}
	startCtx, startCancel := context.WithTimeout(s.ctx, readerStoreTimeout)
	state, err := s.activities.Sources.PersistSourceDelivery(startCtx, s.state.Fence, start, readerLease)
	startCancel()
	if err != nil {
		return false, err
	}
	wasReady := s.state.State == football.AcquisitionReady
	s.state = state
	s.readySince = time.Time{}
	if wasReady {
		s.notify(s.ctx)
	}
	// The summary and bounded explicit-role lookups share one request budget;
	// no slow provider request runs under a ten-second database-call context.
	fetchCtx, fetchCancel := context.WithTimeout(s.ctx, 45*time.Second)
	snapshot, err := reader.ReadTerminalSummary(fetchCtx, espn.ReaderTopic{League: s.input.League, MatchID: s.input.Authority.Match.ID})
	fetchCancel()
	if err != nil {
		return false, err
	}
	storeCtx, storeCancel := context.WithTimeout(s.ctx, readerStoreTimeout)
	defer storeCancel()
	if err := s.validateParents(storeCtx, snapshot.Observation); err != nil {
		var contract *temporal.ApplicationError
		if errors.As(err, &contract) && contract.NonRetryable() && contract.Type() == "football_feed_contract" {
			// The main stream's reviewed authority is unchanged. An archival
			// mismatch cannot turn its parked retry into a rapid failed-owner
			// restart or grant permission to repair canonical parent identity.
			return false, nil
		}
		return false, err
	}
	delivery := football.SourceDelivery{Ordinal: state.Ordinal + 1, Continuity: state.Continuity,
		State: football.AcquisitionReady, Baseline: true, ReceivedAt: s.now().UTC(),
		Observation: &snapshot.Observation, DestructiveAllowed: true}
	state, err = store.PersistTerminalRevalidation(storeCtx, state.Fence, delivery, readerLease, s.activities.TerminalGracePeriod)
	if errors.Is(err, football.ErrTerminalRevalidation) || errors.Is(err, football.ErrSourceConflict) || errors.Is(err, football.ErrSourceNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	s.state = state
	storeCancel()
	s.notify(s.ctx)
	// One owner safety tick is thirty seconds. Keep the genuine claim ready
	// long enough for that independent owner, then revoke it and park if any
	// health/debt gate is still unresolved. No heartbeat or extra HTTP is sent.
	return s.waitTerminalCompletion(35*time.Second, firstFinal)
}

// waitTerminalCompletion bounds reader-slot occupancy and exits promptly on
// owner completion, cancellation or storage failure. It never renews a lease.
func (s *readerSession) waitTerminalCompletion(limit time.Duration, firstFinal bool) (bool, error) {
	ctx, cancel := context.WithTimeout(s.ctx, limit)
	defer cancel()
	for {
		if err := ctx.Err(); err != nil {
			if s.ctx.Err() != nil {
				return false, s.ctx.Err()
			}
			return false, nil
		}
		readCtx, readCancel := context.WithTimeout(ctx, readerStoreTimeout)
		f, err := s.activities.Fixtures.Get(readCtx, s.input.Authority.FixtureID)
		readCancel()
		if err != nil {
			return false, err
		}
		if f != nil && f.State == fixture.StateCompleted {
			return true, nil
		}
		if firstFinal && f != nil && f.APIStatus.Terminal() && f.TerminalObservedAt != nil {
			// Projection is not completion. Release the slot and park through
			// grace; retirement still requires a fresh trusted observation.
			return false, nil
		}
		timer := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
	}
}
