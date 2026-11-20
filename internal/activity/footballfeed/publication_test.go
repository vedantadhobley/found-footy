// Publication regressions keep status-only updates cheap without losing committed canonical recovery or final owner notifications.
package footballfeed

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// fakeNativeEvents supplies canonical rows during recovery independently of source readiness.
type fakeNativeEvents struct {
	rows []*event.Event
	err  error
}

// ListAllByFixture models the same retained membership as the public projection.
func (f fakeNativeEvents) ListAllByFixture(context.Context, int64) ([]*event.Event, error) {
	return f.rows, f.err
}

// publicationFixture supplies canonical fields whose changes have distinct feed responsibilities.
func publicationFixture() *fixture.Fixture {
	minute := 44
	return &fixture.Fixture{ID: 41, State: fixture.StateActive,
		APIStatus: fixture.APIStatus{Short: apifootball.StatusFirstHalf, Long: "First Half"}, APIElapsed: &minute,
		Kickoff: time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC),
		Home:    fixture.Team{ID: 1, Name: "Home"}, Away: fixture.Team{ID: 2, Name: "Away"}}
}

// TestNativePublicationSeparatesStatusAndStructure covers period pauses, public
// chronology, quiet reads and retirement without a false final-whistle bump.
func TestNativePublicationSeparatesStatusAndStructure(t *testing.T) {
	f := publicationFixture()
	ev := &event.Event{ID: uuid.New(), Type: event.TypeGoal, FirstSeenAt: f.Kickoff}
	baseline := nativePublication(f, []*event.Event{ev})
	require.NotNil(t, baseline)
	for _, code := range []apifootball.APIStatusCode{apifootball.StatusHalftime, apifootball.StatusSecondHalf, apifootball.StatusExtraTime, apifootball.StatusBreakTime, apifootball.StatusPenaltyPlay} {
		changed := *f
		changed.APIStatus = fixture.APIStatus{Short: code, Long: string(code)}
		minute := 90
		changed.APIElapsed = &minute
		publication := nativePublication(&changed, []*event.Event{ev})
		require.Equal(t, baseline.StructuralHash, publication.StructuralHash, code)
		require.False(t, baseline.Presentation.Equal(publication.Presentation), code)
	}
	for _, mutate := range []func(*fixture.Fixture){
		func(f *fixture.Fixture) { n := 1; f.HomeScore = &n },
		func(f *fixture.Fixture) { f.Home.Name = "Renamed" },
		func(f *fixture.Fixture) { f.Kickoff = f.Kickoff.Add(time.Hour) },
		func(f *fixture.Fixture) { f.APIStatus.Short = apifootball.StatusFullTime },
		func(f *fixture.Fixture) { f.League.Round = "Final" },
		func(f *fixture.Fixture) { f.League.Country = "France" },
	} {
		changed := *f
		mutate(&changed)
		require.NotEqual(t, baseline.StructuralHash, nativePublication(&changed, []*event.Event{ev}).StructuralHash)
	}
	quiet := *f
	quiet.UpdatedAt, quiet.LastPolledAt = f.Kickoff.Add(time.Minute), &f.Kickoff
	async := *ev
	async.MonitorComplete, async.DownloadComplete = true, true
	async.Telemetry = map[string]any{"not_public": 1}
	require.Equal(t, baseline.StructuralHash, nativePublication(&quiet, []*event.Event{&async}).StructuralHash)
	async.DownstreamTriggered = true
	require.NotEqual(t, baseline.StructuralHash, nativePublication(f, []*event.Event{&async}).StructuralHash)
	async = *ev
	async.Removed = true
	require.NotEqual(t, baseline.StructuralHash, nativePublication(f, []*event.Event{&async}).StructuralHash)
	f.APIStatus.Short = apifootball.StatusFullTime
	f.TerminalObservedAt = &f.Kickoff
	terminal := nativePublication(f, []*event.Event{ev})
	f.State, f.CompletedAt = fixture.StateCompleted, &quiet.UpdatedAt
	require.Equal(t, terminal.StructuralHash, nativePublication(f, []*event.Event{ev}).StructuralHash)
}

// TestNativePublicationMembershipOrderIsNotChronology uses public row data, not
// incidental query order or a retained removed generation, to detect a change.
func TestNativePublicationMembershipOrderIsNotChronology(t *testing.T) {
	f := publicationFixture()
	a, b := &event.Event{ID: uuid.New()}, &event.Event{ID: uuid.New()}
	removed := &event.Event{ID: uuid.New(), Removed: true}
	require.Equal(t, nativePublication(f, []*event.Event{a, b}).StructuralHash,
		nativePublication(f, []*event.Event{removed, b, a}).StructuralHash)
	changed := *a
	minute := 5
	changed.Minute = &minute
	require.NotEqual(t, nativePublication(f, []*event.Event{a, b}).StructuralHash,
		nativePublication(f, []*event.Event{&changed, b}).StructuralHash)
}

// TestNativeActivityPublicationRecoversDuringGap keeps a committed event visible
// even when the successful reconcile response was lost before source failure.
func TestNativeActivityPublicationRecoversDuringGap(t *testing.T) {
	a, sources, authority, session := nativeActivityFixture()
	f := publicationFixture()
	ev := &event.Event{ID: uuid.New()}
	a.Options.LifecycleEnabled = true
	a.Fixtures, a.Events = fakeNativeFixtures{fixture: f}, fakeNativeEvents{rows: []*event.Event{ev}}
	sources.state.State = football.AcquisitionUnavailable
	out, err := a.ReconcileFootballFeed(context.Background(), ReconcileFootballFeedInput{Authority: authority, SessionID: session})
	require.NoError(t, err)
	require.Equal(t, nativePublication(f, []*event.Event{ev}), out.Publication)
	require.False(t, out.Ready)
	require.Zero(t, sources.reconcileCalls)
	a.Events = fakeNativeEvents{err: errors.New("storage unavailable")}
	_, err = a.ReconcileFootballFeed(context.Background(), ReconcileFootballFeedInput{Authority: authority, SessionID: session})
	require.ErrorContains(t, err, "storage unavailable")
}

// TestNativeActivityFinalProjectionPrecedesOwnerStop returns the committed final
// view with the stop flag so effect draining can acknowledge its publication.
func TestNativeActivityFinalProjectionPrecedesOwnerStop(t *testing.T) {
	a, sources, authority, session := nativeActivityFixture()
	a.Options.LifecycleEnabled = true
	a.Events = fakeNativeEvents{}
	f := publicationFixture()
	f.State, f.APIStatus.Short = fixture.StateCompleted, apifootball.StatusFullTime
	sources.reconciled = pg.NativeReconcileResult{Fence: sources.state.Fence, Ordinal: 4, Fixture: f, Completed: true}
	out, err := a.ReconcileFootballFeed(context.Background(), ReconcileFootballFeedInput{Authority: authority, SessionID: session})
	require.NoError(t, err)
	require.True(t, out.Stop)
	require.Equal(t, nativePublication(f, nil), out.Publication)
}

// TestNativeActivityPublicationMembershipMatchesRecovery never alternates
// membership merely because a ready reader became unavailable. Retained history
// remains public even though it is not this authority's discovery work.
func TestNativeActivityPublicationMembershipMatchesRecovery(t *testing.T) {
	a, sources, authority, session := nativeActivityFixture()
	a.Options.LifecycleEnabled = true
	f := publicationFixture()
	current, retained := &event.Event{ID: uuid.New()}, &event.Event{ID: uuid.New()}
	a.Fixtures, a.Events = fakeNativeFixtures{fixture: f}, fakeNativeEvents{rows: []*event.Event{current, retained}}
	sources.reconciled = pg.NativeReconcileResult{Fence: sources.state.Fence, Fixture: f, Events: []*event.Event{current}}
	ready, err := a.ReconcileFootballFeed(context.Background(), ReconcileFootballFeedInput{Authority: authority, SessionID: session})
	require.NoError(t, err)
	sources.state.State = football.AcquisitionUnavailable
	gap, err := a.ReconcileFootballFeed(context.Background(), ReconcileFootballFeedInput{Authority: authority, SessionID: session})
	require.NoError(t, err)
	require.Equal(t, nativePublication(f, []*event.Event{current, retained}), ready.Publication)
	require.Equal(t, ready.Publication, gap.Publication)
}
