// The native reader bridge persists every ordered update before notifying its owner or yielding recovery to Temporal.
package footballfeed

import (
	"context"
	"errors"
	"math"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"

	"github.com/vedantadhobley/found-footy/internal/activity/heartbeat"
	contract "github.com/vedantadhobley/found-footy/internal/contract/footballfeed"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/espn"
)

const readerLease = 3 * time.Minute
const readerStoreTimeout = 10 * time.Second

var errReaderYield = errors.New("football feed: durable source recovery")
var errReaderStopped = errors.New("football feed: acquisition stopped")

// ReadFootballFeed claims only after activity admission. Worker heartbeats prove
// process liveness; only committed source updates renew acquisition eligibility.
func (a *ReaderActivities) ReadFootballFeed(ctx context.Context, in ReadFootballFeedInput) (out ReadFootballFeedOutput, resultErr error) {
	topic := espn.ReaderTopic{League: in.League, MatchID: in.Authority.Match.ID}
	if !activity.IsActivity(ctx) || !in.Authority.ValidBinding() || in.Authority.Epoch < 1 ||
		in.Authority.Match.Source != football.SourceESPN || in.SessionID == [16]byte{} ||
		in.RetryDelay < 5*time.Second || topic.Validate() != nil ||
		a.Reader == nil || a.Sources == nil || a.Fixtures == nil || a.Identities == nil || a.Notifier == nil {
		return out, readerContractError()
	}
	if activity.GetInfo(ctx).WorkflowExecution.ID != contract.FeedWorkflowID(in.Authority) {
		return out, readerContractError()
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer heartbeat.Keepalive(runCtx, heartbeat.Interval)()
	go func() {
		select {
		case <-activity.GetWorkerStopChannel(ctx):
			cancel()
		case <-runCtx.Done():
		}
	}()
	dbCtx, dbCancel := context.WithTimeout(runCtx, readerStoreTimeout)
	current, err := currentFeedMatches(dbCtx, a.Management, in.Authority, in.League)
	if err != nil || !current {
		dbCancel()
		out.Stop = !current && err == nil
		return out, err
	}
	stored, err := a.Fixtures.Get(dbCtx, in.Authority.FixtureID)
	if errors.Is(err, fixture.ErrNotFound) || (err == nil && stored != nil && stored.State != fixture.StateActive) {
		dbCancel()
		out.Stop = true
		return out, nil
	}
	if err != nil || stored == nil {
		dbCancel()
		if err == nil {
			err = readerContractError()
		}
		return out, err
	}
	state, err := a.Sources.CurrentSourceState(dbCtx, in.Authority.FixtureID)
	if errors.Is(err, football.ErrSourceNotFound) || (err == nil && state.Fence.Authority != in.Authority) {
		dbCancel()
		out.Stop = true
		return out, nil
	}
	if err != nil {
		dbCancel()
		return out, err
	}
	expected := state.Fence.Generation
	if state.Fence.SessionID == in.SessionID {
		// Replaying an uncertain claim is safe, but an already-used transport
		// token cannot restart Run-local continuity or release another attempt.
		if state.Ordinal > 0 {
			dbCancel()
			return readerControls(state), football.ErrSourceFence
		}
		expected--
	}
	claimed, err := a.Sources.ClaimSourceSession(dbCtx, in.Authority, expected, in.SessionID, readerLease)
	dbCancel()
	if errors.Is(err, football.ErrSourceRecoveryHeld) {
		return readerControls(claimed), nil
	}
	if err != nil {
		return out, err
	}
	defer func() {
		cleanup, cleanupCancel := context.WithTimeout(context.WithoutCancel(ctx), readerStoreTimeout)
		defer cleanupCancel()
		if cleanupErr := a.Sources.ReleaseSourceSession(cleanup, claimed.Fence); cleanupErr != nil {
			var app *temporal.ApplicationError
			if errors.As(resultErr, &app) && app.NonRetryable() {
				// Temporal does not preserve a nested application's terminal
				// flag when the outer error is an errors.Join wrapper.
				resultErr = temporal.NewNonRetryableApplicationError(app.Message(), app.Type(), errors.Join(resultErr, cleanupErr))
			} else if resultErr == nil {
				resultErr = cleanupErr
			} else {
				resultErr = errors.Join(resultErr, cleanupErr)
			}
		}
	}()
	// A verified route may have changed between the first eligibility read and
	// this claim. Recheck after admission: an earlier change stops this reader;
	// a later change revokes this exact lease before any delivery can commit.
	routeCtx, routeCancel := context.WithTimeout(runCtx, readerStoreTimeout)
	current, err = currentFeedMatches(routeCtx, a.Management, in.Authority, in.League)
	routeCancel()
	if err != nil || !current {
		out.Stop = !current && err == nil
		return out, err
	}
	now := a.Now
	if now == nil {
		now = time.Now
	}
	session := readerSession{activities: a, input: in, ctx: runCtx, state: claimed, now: now}
	if state.State != claimed.State || state.DestructiveAllowed != claimed.DestructiveAllowed {
		session.notify(runCtx)
	}
	runErr := a.Reader.Run(runCtx, topic, session.accept)
	out = readerControls(session.state)
	out.Stable = session.stable
	if session.stop {
		out.Stop = true
		return out, nil
	}
	if session.sinkErr != nil {
		return out, session.sinkErr
	}
	if runCtx.Err() != nil {
		return out, runCtx.Err()
	}
	if errors.Is(runErr, errReaderYield) {
		return out, nil
	}
	// The concrete adapter always emits a classified failure. An unexpected
	// adapter return still releases readiness and never leaks raw source prose.
	return out, errReaderStopped
}

// readerSession is activity-local state; sinks are serial and advance ordinals only after commit.
type readerSession struct {
	activities *ReaderActivities
	input      ReadFootballFeedInput
	ctx        context.Context
	state      football.SourceState
	now        func() time.Time
	readySince time.Time
	stable     bool
	stop       bool
	sinkErr    error
	parents    *readerParents
}

// readerParents caches only successfully proven source IDs and their canonical parents within this one Run.
type readerParents struct {
	home        football.TeamID
	away        football.TeamID
	competition football.CompetitionID
	homeID      int
	awayID      int
	leagueID    int
}

// accept persists control or document evidence under a bounded sink context before allowing another source update.
func (s *readerSession) accept(update espn.ReaderUpdate) error {
	err := s.persist(update)
	if err != nil && !errors.Is(err, errReaderYield) {
		s.sinkErr = err
	}
	return err
}

// persist maps native controls literally; transport readiness never grants semantic destructive permission.
func (s *readerSession) persist(update espn.ReaderUpdate) error {
	if update.Continuity == 0 || update.Continuity > math.MaxInt64 || s.state.Ordinal == math.MaxInt64 {
		return readerContractError()
	}
	state := football.AcquisitionState(update.State)
	if state != football.AcquisitionReady && state != football.AcquisitionCatchingUp && state != football.AcquisitionUnavailable {
		return readerContractError()
	}
	base := s.ctx
	if update.Delivery == espn.DeliveryFailure && update.Failure != nil && update.Failure.Reason == espn.FailureCanceled {
		base = context.WithoutCancel(base)
	}
	dbCtx, cancel := context.WithTimeout(base, readerStoreTimeout)
	defer cancel()
	delivery := football.SourceDelivery{Ordinal: s.state.Ordinal + 1, Continuity: int64(update.Continuity),
		State: state, WireMID: update.WireMID, CheckpointMID: update.CheckpointMID,
		Baseline: update.Baseline, ReceivedAt: update.ReceivedAt,
		DestructiveAllowed: s.activities.DestructiveAllowed && state == football.AcquisitionReady}
	if !update.WireReceivedAt.IsZero() {
		wire := update.WireReceivedAt
		delivery.WireReceivedAt = &wire
	}
	if update.Snapshot != nil {
		if err := s.validateParents(dbCtx, update.Snapshot.Observation); err != nil {
			return err
		}
		delivery.Observation = &update.Snapshot.Observation
	}
	failure := update.Delivery == espn.DeliveryFailure
	failureStable := false
	park := false
	if failure {
		if update.Failure == nil || update.Snapshot != nil || state != football.AcquisitionUnavailable {
			return readerContractError()
		}
		reason := football.SourceFailureReason(update.Failure.Reason)
		failureStable = !s.readySince.IsZero() && s.now().Sub(s.readySince) >= time.Minute
		fallback := s.input.RetryDelay
		if failureStable {
			fallback = 5 * time.Second
		}
		delay := max(update.Failure.RetryAfter, fallback)
		// A retired topic is not proof of completion. A stale 2H fixture
		// requires an actual RC 404 after an earlier protocol failure, or
		// an accepted terminal episode awaiting its first projection.
		grace := s.activities.TerminalGracePeriod
		now := s.now()
		expiredTopic := reason == football.SourceFailureProtocol && update.Failure.ProtocolRC == 404
		agedFinal := (reason == football.SourceFailureProtocol || reason == football.SourceFailureCatchUp) &&
			s.state.TerminalSince != nil && !now.Before(s.state.TerminalSince.Add(grace))
		checkStall := expiredTopic && s.activities.DestructiveAllowed &&
			(s.state.LastFailure == football.SourceFailureProtocol || s.state.TerminalSince != nil)
		if grace > 0 && (agedFinal || checkStall) {
			f, err := s.activities.Fixtures.Get(dbCtx, s.input.Authority.FixtureID)
			active := err == nil && f != nil && f.State == fixture.StateActive
			firstFinal := active && checkStall && f.StalledRegulationEnd(now)
			if firstFinal || (active && agedFinal && f.APIStatus.Terminal() &&
				f.TerminalObservedAt != nil && !now.Before(f.TerminalObservedAt.Add(grace))) {
				delay = max(delay, time.Hour)
				park = true
				var completed bool
				var revalidateErr error
				if expiredTopic || reason == football.SourceFailureCatchUp {
					completed, revalidateErr = s.revalidateTerminal(firstFinal)
					if firstFinal && s.state.TerminalSince != nil {
						delay = max(delay, s.state.TerminalSince.Add(grace).Sub(s.now()))
					}
				}
				var sourceFailure *espn.ReaderError
				if errors.As(revalidateErr, &sourceFailure) {
					reason = football.SourceFailureReason(sourceFailure.Reason)
					delay = max(delay, sourceFailure.RetryAfter)
					revalidateErr = nil
				}
				if revalidateErr != nil {
					return revalidateErr
				}
				if completed {
					s.stop = true
					return errReaderYield
				}
				// Fetching and the bounded owner wait do not spend a storage
				// timeout. The failure receipt still gets its own full bound.
				cancel()
				dbCtx, cancel = context.WithTimeout(base, readerStoreTimeout)
				defer cancel()
				// HTTP uses a fresh continuity and no Fastcast message IDs.
				// Failure after an unresolved refresh must revoke that exact
				// latest delivery, not restore the old stream's cursor.
				delivery.Ordinal = s.state.Ordinal + 1
				delivery.Continuity = s.state.Continuity
				delivery.WireMID, delivery.CheckpointMID = s.state.WireMID, s.state.CheckpointMID
				delivery.WireReceivedAt = s.state.WireReceivedAt
			}
		}
		if reason == football.SourceFailureCanceled || reason == football.SourceFailureAccess {
			delay = 0
		}
		delivery.Failure = &football.SourceFailure{Reason: reason, RetryAfter: delay}
		if !delivery.Failure.Valid() {
			return readerContractError()
		}
	}
	previous := s.state
	committed, err := s.activities.Sources.PersistSourceDelivery(dbCtx, previous.Fence, delivery, readerLease)
	if err != nil {
		return err
	}
	s.state = committed
	at := s.now()
	if failure {
		s.stable = failureStable
		s.stop = park && committed.RetryNotBefore != nil
	}
	if committed.State != football.AcquisitionReady {
		s.readySince = time.Time{}
	} else if s.readySince.IsZero() {
		s.readySince = at
	}
	if previous.Revision != committed.Revision || previous.State != committed.State || previous.DestructiveAllowed != committed.DestructiveAllowed {
		s.notify(dbCtx)
	}
	if failure {
		return errReaderYield
	}
	return nil
}

// validateParents rejects wrong matches and swapped source teams before any normalized document is durable.
func (s *readerSession) validateParents(ctx context.Context, observation football.Observation) error {
	if observation.Validate() != nil || observation.Match.Ref != s.input.Authority.Match {
		return readerContractError()
	}
	f, err := s.activities.Fixtures.Get(ctx, s.input.Authority.FixtureID)
	if errors.Is(err, fixture.ErrNotFound) || (err == nil && f != nil && f.State != fixture.StateActive) {
		s.stop = true
		return errReaderYield
	}
	if err != nil {
		return err
	}
	if f == nil || f.ID != s.input.Authority.FixtureID {
		return readerContractError()
	}
	m := observation.Match
	if p := s.parents; p != nil && p.home == m.Home.ID && p.away == m.Away.ID && p.competition == m.Competition.ID &&
		p.homeID == f.Home.ID && p.awayID == f.Away.ID && p.leagueID == f.League.ID {
		return nil
	}
	home, err := s.activities.Identities.ResolveTeam(ctx, football.SourceESPN, m.Home.ID)
	if err != nil {
		return readerIdentityError(err)
	}
	away, err := s.activities.Identities.ResolveTeam(ctx, football.SourceESPN, m.Away.ID)
	if err != nil {
		return readerIdentityError(err)
	}
	league, err := s.activities.Identities.ResolveCompetition(ctx, football.SourceESPN, m.Competition.ID)
	if err != nil {
		return readerIdentityError(err)
	}
	if home != f.Home.ID || away != f.Away.ID || league != f.League.ID {
		return readerContractError()
	}
	s.parents = &readerParents{home: m.Home.ID, away: m.Away.ID, competition: m.Competition.ID,
		homeID: home, awayID: away, leagueID: league}
	return nil
}

// notify sends only a compact hint; losing it is harmless because the owner rereads durable state periodically.
func (s *readerSession) notify(ctx context.Context) {
	bounded, cancel := context.WithTimeout(ctx, readerStoreTimeout)
	defer cancel()
	_ = s.activities.Notifier.SignalWorkflow(bounded, contract.FeedWorkflowID(s.input.Authority), activity.GetInfo(s.ctx).WorkflowExecution.RunID, contract.ChangedSignal,
		contract.Wake{SessionID: s.state.Fence.SessionID, Ordinal: s.state.Ordinal})
}

// readerControls preserves the exact database-owned retry time rather than calculating another client-owned deadline.
func readerControls(state football.SourceState) ReadFootballFeedOutput {
	return ReadFootballFeedOutput{RetryNotBefore: state.RetryNotBefore, AccessRefused: state.AccessRefused, Failure: state.LastFailure}
}

// readerContractError is terminal for invalid owner routing or incompatible source parents and contains no vendor data.
func readerContractError() error {
	return temporal.NewNonRetryableApplicationError("football feed: invalid owner, route or parent identity", "football_feed_contract", nil)
}

// readerIdentityError separates unavailable storage from a missing or conflicting reviewed identity binding.
func readerIdentityError(err error) error {
	if errors.Is(err, football.ErrSourceNotFound) || errors.Is(err, football.ErrSourceConflict) {
		return readerContractError()
	}
	return err
}
