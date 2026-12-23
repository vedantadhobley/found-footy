// Terminal reader recovery tests keep one fresh revalidation separate from parked failures and archival repair.
package footballfeed

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	contract "github.com/vedantadhobley/found-footy/internal/contract/footballfeed"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"
	"github.com/vedantadhobley/found-footy/internal/infra/espn"
)

// terminalReaderFake exposes a single controlled HTTP document alongside the
// existing serial fake stream. It never infers terminal meaning itself.
type terminalReaderFake struct {
	*fakeFootballReader
	snapshot espn.Result
	err      error
	reads    int
	onRead   func()
}

// ReadTerminalSummary records one fallback attempt without provider traffic.
func (f *terminalReaderFake) ReadTerminalSummary(context.Context, espn.ReaderTopic) (espn.Result, error) {
	f.reads++
	if f.onRead != nil {
		f.onRead()
	}
	return f.snapshot, f.err
}

// terminalStoreFake delegates ordering to the existing reader store and can
// reject historical facts or model independent owner completion after commit.
type terminalStoreFake struct {
	*readerStoreFake
	err       error
	rechecks  int
	onPersist func()
}

// PersistTerminalRevalidation does not manufacture a successful rejected write.
func (f *terminalStoreFake) PersistTerminalRevalidation(ctx context.Context, fence football.SourceFence, delivery football.SourceDelivery, lease, grace time.Duration) (football.SourceState, error) {
	f.rechecks++
	if f.err != nil {
		return football.SourceState{}, f.err
	}
	if grace != time.Hour || delivery.WireMID != 0 || delivery.CheckpointMID != 0 || delivery.WireReceivedAt != nil {
		return football.SourceState{}, errors.New("invalid terminal recovery delivery")
	}
	state, err := f.PersistSourceDelivery(ctx, fence, delivery, lease)
	if err == nil && f.onPersist != nil {
		f.onPersist()
	}
	return state, err
}

// terminalReaderFixture gives one failed final topic both accepted timestamps
// and a complete terminal HTTP result; canonical matching remains a store gate.
func terminalReaderFixture() (*ReaderActivities, ReadFootballFeedInput, *terminalReaderFake, *terminalStoreFake) {
	a, in, store, snapshot := readerFixture()
	now := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	at := now.Add(-2 * time.Hour)
	a.Now = func() time.Time { return now }
	a.DestructiveAllowed, a.TerminalGracePeriod = true, time.Hour
	store.state.TerminalSince = &at
	f := a.Fixtures.(*readerFixturesFake).fixture
	f.APIStatus.Short, f.TerminalObservedAt = apifootball.StatusFullTime, &at
	snapshot.Observation.Match.Phase = football.PhaseFinished
	snapshot.Observation.Match.FinalStage = football.FinalStageRegulation
	reader := &terminalReaderFake{fakeFootballReader: a.Reader.(*fakeFootballReader), snapshot: *snapshot}
	reader.run = func(_ context.Context, _ espn.ReaderTopic, sink func(espn.ReaderUpdate) error) error {
		if err := sink(readerUpdate(espn.ReaderCatchingUp, espn.DeliverySession, 0, nil)); err != nil {
			return err
		}
		failure := readerUpdate(espn.ReaderUnavailable, espn.DeliveryFailure, 0, nil)
		failure.Failure = &espn.ReaderError{Reason: espn.FailureProtocol, ProtocolRC: 404}
		return sink(failure)
	}
	terminalStore := &terminalStoreFake{readerStoreFake: store}
	a.Reader, a.Sources = reader, terminalStore
	return a, in, reader, terminalStore
}

// TestExpiredFinalReaderRevokesReadyBeforeHTTP models an RC 404 after live
// delivery. The owner must see the revocation even if HTTP later refuses us.
func TestExpiredFinalReaderRevokesReadyBeforeHTTP(t *testing.T) {
	a, in, reader, store := terminalReaderFixture()
	finalAt := *store.state.TerminalSince
	reader.run = func(_ context.Context, _ espn.ReaderTopic, sink func(espn.ReaderUpdate) error) error {
		if err := sink(readerUpdate(espn.ReaderCatchingUp, espn.DeliverySession, 0, nil)); err != nil {
			return err
		}
		ready := readerUpdate(espn.ReaderReady, espn.DeliveryLive, 12, &reader.snapshot)
		ready.WireReceivedAt = a.Now()
		if err := sink(ready); err != nil {
			return err
		}
		failure := readerUpdate(espn.ReaderUnavailable, espn.DeliveryFailure, 12, nil)
		failure.WireReceivedAt = ready.WireReceivedAt
		failure.Failure = &espn.ReaderError{Reason: espn.FailureProtocol, ProtocolRC: 404}
		return sink(failure)
	}
	var atFetch football.SourceDelivery
	var wakes []contract.Wake
	reader.onRead = func() {
		atFetch = store.deliveries[len(store.deliveries)-1]
		wakes = append(wakes, a.Notifier.(*readerNotifierFake).wakes...)
	}
	reader.err = &espn.ReaderError{Reason: espn.FailureAccess}
	out, err := executeReader(t, a, in, contract.FeedWorkflowID(in.Authority), nil)
	require.NoError(t, err)
	require.True(t, out.AccessRefused)
	require.Equal(t, 1, reader.reads)
	require.Len(t, store.deliveries, 4)
	require.True(t, store.deliveries[1].DestructiveAllowed)
	require.Equal(t, football.SourceDelivery{Ordinal: 3, Continuity: 2,
		State: football.AcquisitionCatchingUp, Baseline: true, ReceivedAt: a.Now()}, atFetch)
	require.Contains(t, wakes, contract.Wake{SessionID: in.SessionID, Ordinal: 3})
	last := store.deliveries[3]
	require.Equal(t, football.AcquisitionUnavailable, last.State)
	require.EqualValues(t, 2, last.Continuity)
	require.Zero(t, last.WireMID)
	require.Zero(t, last.CheckpointMID)
	require.Nil(t, last.WireReceivedAt)
	require.Equal(t, finalAt, *store.state.TerminalSince)
	require.Equal(t, finalAt, *a.Fixtures.(*readerFixturesFake).fixture.TerminalObservedAt)
}

// TestExpiredFinalReaderFenceFailureSkipsHTTP requires a committed
// continuity change before spending any provider request budget.
func TestExpiredFinalReaderFenceFailureSkipsHTTP(t *testing.T) {
	a, in, reader, store := terminalReaderFixture()
	reader.run = func(_ context.Context, _ espn.ReaderTopic, sink func(espn.ReaderUpdate) error) error {
		if err := sink(readerUpdate(espn.ReaderCatchingUp, espn.DeliverySession, 0, nil)); err != nil {
			return err
		}
		store.persistErr = football.ErrSourceFence
		failure := readerUpdate(espn.ReaderUnavailable, espn.DeliveryFailure, 0, nil)
		failure.Failure = &espn.ReaderError{Reason: espn.FailureCatchUp}
		return sink(failure)
	}
	_, err := executeReader(t, a, in, contract.FeedWorkflowID(in.Authority), nil)
	require.ErrorContains(t, err, football.ErrSourceFence.Error())
	require.Zero(t, reader.reads)
	require.Len(t, store.deliveries, 1)
}

// TestExpiredFinalReaderRevalidatesBeforeOwnerCompletion keeps the claim ready
// for independent completion without fake wire traffic or a second HTTP call.
func TestExpiredFinalReaderRevalidatesBeforeOwnerCompletion(t *testing.T) {
	a, in, reader, store := terminalReaderFixture()
	store.onPersist = func() { a.Fixtures.(*readerFixturesFake).fixture.State = fixture.StateCompleted }
	out, err := executeReader(t, a, in, contract.FeedWorkflowID(in.Authority), nil)
	require.NoError(t, err)
	require.True(t, out.Stop)
	require.Nil(t, out.RetryNotBefore)
	require.Equal(t, 1, reader.reads)
	require.Equal(t, 1, store.rechecks)
	require.Len(t, store.deliveries, 3, "stream start, fresh HTTP continuity, guarded ready document")
	require.EqualValues(t, 2, store.deliveries[2].Continuity)
	require.Equal(t, football.AcquisitionReady, store.deliveries[2].State)
	require.Equal(t, 1, store.releases)
}

// TestExpiredFinalReaderRevalidationRejectsAndParks proves changed historical
// facts keep the original durable one-hour hold without a readiness grant.
func TestExpiredFinalReaderRevalidationRejectsAndParks(t *testing.T) {
	a, in, reader, store := terminalReaderFixture()
	store.err = football.ErrTerminalRevalidation
	out, err := executeReader(t, a, in, contract.FeedWorkflowID(in.Authority), nil)
	require.NoError(t, err)
	require.True(t, out.Stop)
	require.Equal(t, 1, reader.reads)
	require.Equal(t, 1, store.rechecks)
	require.Len(t, store.deliveries, 3)
	last := store.deliveries[2]
	require.Equal(t, football.AcquisitionUnavailable, last.State)
	require.EqualValues(t, 2, last.Continuity)
	require.Equal(t, time.Hour, last.Failure.RetryAfter)
}

// TestExpiredFinalReaderParentMismatchStillParks retains the ordinary retry
// control when a new summary cannot prove the reviewed canonical orientation.
func TestExpiredFinalReaderParentMismatchStillParks(t *testing.T) {
	a, in, reader, store := terminalReaderFixture()
	reader.snapshot.Observation.Match.Home.ID, reader.snapshot.Observation.Match.Away.ID = "away", "home"
	out, err := executeReader(t, a, in, contract.FeedWorkflowID(in.Authority), nil)
	require.NoError(t, err)
	require.True(t, out.Stop)
	require.Equal(t, 1, reader.reads)
	require.Zero(t, store.rechecks)
	require.Len(t, store.deliveries, 3)
	require.EqualValues(t, 2, store.deliveries[2].Continuity)
	require.Equal(t, time.Hour, store.deliveries[2].Failure.RetryAfter)
}

// TestExpiredFinalReaderHTTPRefusalAndRetryAfter preserves source access
// controls instead of replacing them with the old Fastcast protocol failure.
func TestExpiredFinalReaderHTTPRefusalAndRetryAfter(t *testing.T) {
	for _, tc := range []struct {
		reason espn.ReaderFailure
		hint   time.Duration
		want   time.Duration
		refuse bool
	}{
		{espn.FailureRateLimited, 3 * time.Hour, 3 * time.Hour, false},
		{espn.FailureDocument, 0, time.Hour, false},
		{espn.FailureAccess, 0, 0, true},
	} {
		t.Run(string(tc.reason), func(t *testing.T) {
			a, in, reader, store := terminalReaderFixture()
			reader.err = &espn.ReaderError{Reason: tc.reason, RetryAfter: tc.hint}
			out, err := executeReader(t, a, in, contract.FeedWorkflowID(in.Authority), nil)
			require.NoError(t, err)
			require.Equal(t, tc.refuse, out.AccessRefused)
			require.Equal(t, football.SourceFailureReason(tc.reason), out.Failure)
			require.Zero(t, store.rechecks)
			require.Len(t, store.deliveries, 3)
			last := store.deliveries[2]
			require.Equal(t, football.AcquisitionUnavailable, last.State)
			require.EqualValues(t, 2, last.Continuity)
			require.Equal(t, tc.want, last.Failure.RetryAfter)
		})
	}
}

// TestTerminalRevalidationAdmissionRetainsLiveAndAccessGates never invokes HTTP
// for live/in-grace, disabled, access-refused or unrelated protocol failures.
func TestTerminalRevalidationAdmissionRetainsLiveAndAccessGates(t *testing.T) {
	for _, scenario := range []string{"live", "in grace", "no permission", "access", "rate limited", "protocol 500"} {
		t.Run(scenario, func(t *testing.T) {
			a, in, reader, _ := terminalReaderFixture()
			reason, rc := espn.FailureProtocol, 404
			switch scenario {
			case "live":
				a.Fixtures.(*readerFixturesFake).fixture.APIStatus.Short = apifootball.StatusSecondHalf
			case "in grace":
				at := a.Now().Add(-time.Minute)
				a.Fixtures.(*readerFixturesFake).fixture.TerminalObservedAt = &at
			case "no permission":
				a.DestructiveAllowed = false
			case "access":
				reason = espn.FailureAccess
			case "rate limited":
				reason = espn.FailureRateLimited
			case "protocol 500":
				rc = 500
			}
			reader.run = func(_ context.Context, _ espn.ReaderTopic, sink func(espn.ReaderUpdate) error) error {
				failure := readerUpdate(espn.ReaderUnavailable, espn.DeliveryFailure, 0, nil)
				failure.Failure = &espn.ReaderError{Reason: reason, ProtocolRC: rc}
				return sink(failure)
			}
			_, err := executeReader(t, a, in, contract.FeedWorkflowID(in.Authority), nil)
			require.NoError(t, err)
			require.Zero(t, reader.reads)
		})
	}
}

// TestStalledRegulationReader limits archive traffic to expired topics after
// a prior protocol failure. First projection parks; it never reports completion.
func TestStalledRegulationReader(t *testing.T) {
	for _, scenario := range []string{"expired", "first failure", "fresh", "early", "catchup", "other protocol", "resume projection"} {
		t.Run(scenario, func(t *testing.T) {
			a, in, reader, store := terminalReaderFixture()
			f := a.Fixtures.(*readerFixturesFake).fixture
			stale, minute := a.Now().Add(-7*time.Hour), 90
			f.APIStatus.Short, f.TerminalObservedAt = apifootball.StatusSecondHalf, nil
			f.APIElapsed, f.LastPolledAt = &minute, &stale
			store.state.TerminalSince, store.state.LastFailure = nil, football.SourceFailureProtocol
			now := a.Now()
			switch scenario {
			case "first failure":
				store.state.LastFailure = football.SourceFailureNone
			case "fresh":
				f.LastPolledAt = &now
			case "early":
				minute = 89
			case "catchup", "other protocol":
				reader.run = func(_ context.Context, _ espn.ReaderTopic, sink func(espn.ReaderUpdate) error) error {
					failure := readerUpdate(espn.ReaderUnavailable, espn.DeliveryFailure, 0, nil)
					failure.Failure = &espn.ReaderError{Reason: espn.FailureProtocol, ProtocolRC: 500}
					if scenario == "catchup" {
						failure.Failure = &espn.ReaderError{Reason: espn.FailureCatchUp}
					}
					return sink(failure)
				}
			case "resume projection":
				store.state.TerminalSince, store.state.LastFailure = &now, football.SourceFailureNone
			}
			store.onPersist = func() {
				f.APIStatus.Short, f.TerminalObservedAt = apifootball.StatusFullTime, &now
			}
			out, err := executeReader(t, a, in, contract.FeedWorkflowID(in.Authority), nil)
			require.NoError(t, err)
			if scenario == "expired" || scenario == "resume projection" {
				require.Equal(t, 1, reader.reads)
				require.Equal(t, 1, store.rechecks)
				require.True(t, out.Stop)
				require.NotNil(t, out.RetryNotBefore)
				require.Equal(t, time.Hour, store.deliveries[len(store.deliveries)-1].Failure.RetryAfter)
				require.Equal(t, fixture.StateActive, f.State)
			} else {
				require.Zero(t, reader.reads)
				require.False(t, out.Stop)
			}
		})
	}
}

// TestTerminalCompletionWaitIsBounded keeps an unresolved owner from retaining
// a reader slot forever; it does not query ESPN or renew source eligibility.
func TestTerminalCompletionWaitIsBounded(t *testing.T) {
	a, in, _, _ := terminalReaderFixture()
	session := readerSession{activities: a, input: in, ctx: context.Background()}
	completed, err := session.waitTerminalCompletion(time.Millisecond, false)
	require.NoError(t, err)
	require.False(t, completed)
}
