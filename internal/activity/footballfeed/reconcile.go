// Native feed reconciliation exposes compact durable work and recovery controls to its Temporal owner.
package footballfeed

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/vedantadhobley/found-footy/internal/activity/monitor"
	feedcontract "github.com/vedantadhobley/found-footy/internal/contract/footballfeed"
	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// nativeSourceReconciler exposes only the durable source and event operations
// this activity boundary needs; the reader's transport remains independent.
type nativeSourceReconciler interface {
	CurrentSourceState(context.Context, int64) (football.SourceState, error)
	ReconcileSourceFixture(context.Context, football.SourceAuthority, pg.NativeReconcileOptions) (pg.NativeReconcileResult, error)
	NativeSourceDiscoveryEvent(context.Context, football.SourceAuthority, uuid.UUID, uuid.UUID) (*event.Event, error)
	NativeSourceCleanupEventIDs(context.Context, football.SourceAuthority) ([]uuid.UUID, error)
}

// nativeFixtureReader checks processing eligibility before source readiness;
// a completed fixture must not leave an idle native owner alive indefinitely.
type nativeFixtureReader interface {
	Get(context.Context, int64) (*fixture.Fixture, error)
}

// nativeEventReader recovers canonical membership after a lost commit response,
// including while acquisition is unavailable. Downstream media owns its own feed.
type nativeEventReader interface {
	ListAllByFixture(context.Context, int64) ([]*event.Event, error)
}

// nativeHealthRefresher evaluates the complete current source coverage even
// when this fixture has no ready reader or every upstream stream is unavailable.
type nativeHealthRefresher interface {
	RefreshSourceHealth(context.Context, football.SourceAuthority) (*pg.NativeHealthDecision, error)
}

// ReconcileActivities owns native canonical reconciliation and discovery starts,
// not sockets, browser lifetime, Garage teardown or NATS publication.
type ReconcileActivities struct {
	Sources      nativeSourceReconciler
	Fixtures     nativeFixtureReader
	Events       nativeEventReader
	Health       nativeHealthRefresher
	Management   FeedManagement
	Spawner      monitor.DownstreamSpawner
	Options      pg.NativeReconcileOptions
	FleetEnabled bool
	OwnedBrowser bool
}

// ReconcileFootballFeedInput identifies the durable authority and intended
// reader token; a queued replacement reader is not itself a reason to stop.
type ReconcileFootballFeedInput struct {
	Authority football.SourceAuthority
	SessionID uuid.UUID
	League    string
}

// ReconcileFootballFeedOutput keeps source documents and bulk event telemetry
// out of Temporal history. PublicChanged is diagnostic, never a publish gate.
type ReconcileFootballFeedOutput struct {
	Fence            football.SourceFence
	Ordinal          int64
	NextDeadline     *time.Time
	WarmEventIDs     []uuid.UUID
	DiscoverEventIDs []uuid.UUID
	CleanupEventIDs  []uuid.UUID
	Ready            bool
	Stop             bool
	Pending          bool
	PublicChanged    bool
	RetryNotBefore   *time.Time
	AccessRefused    bool
	// The recorded result selects exactly one protocol. Older histories use
	// FleetEnabled; older workers must not warm a legacy browser for new work.
	FleetEnabled bool
	OwnedBrowser bool `json:"owned_browser,omitempty"`
	Publication  *feedcontract.Publication
	Health       *pg.NativeHealthDecision
}

// ReconcileFootballFeed checks authority/processing state even during source
// outages, then reconciles only the matching current ready reader. A readiness
// race returns current controls; only a missing authority or inactive fixture
// stops the owner. SQL/infra failures remain retryable activity errors.
func (a *ReconcileActivities) ReconcileFootballFeed(ctx context.Context, in ReconcileFootballFeedInput) (ReconcileFootballFeedOutput, error) {
	out := ReconcileFootballFeedOutput{
		FleetEnabled: a.FleetEnabled && !a.OwnedBrowser,
		OwnedBrowser: a.FleetEnabled && a.OwnedBrowser,
	}
	if !in.Authority.ValidBinding() || in.Authority.Match.Source != football.SourceESPN || in.Authority.Epoch < 1 || in.SessionID == uuid.Nil {
		return out, football.ErrSourceConflict
	}
	if a.Sources == nil || a.Fixtures == nil || (a.Options.LifecycleEnabled && a.Events == nil) {
		return out, fmt.Errorf("footballfeed: missing reconciliation dependency")
	}
	current, err := currentFeedMatches(ctx, a.Management, in.Authority, in.League)
	if err != nil {
		return out, err
	}
	if !current {
		out.Stop = true
		return a.withNativeCleanup(ctx, in.Authority, out)
	}
	f, err := a.Fixtures.Get(ctx, in.Authority.FixtureID)
	if errors.Is(err, fixture.ErrNotFound) {
		out.Stop = true
		return a.withNativeCleanup(ctx, in.Authority, out)
	}
	if err != nil {
		return out, err
	}
	if f == nil {
		return out, fmt.Errorf("footballfeed: nil fixture projection")
	}
	state, err := a.Sources.CurrentSourceState(ctx, in.Authority.FixtureID)
	if errors.Is(err, football.ErrSourceNotFound) {
		out.Stop = true
		return a.withNativeCleanup(ctx, in.Authority, out)
	}
	if err != nil {
		return out, err
	}
	setNativeFeedControls(&out, state)
	if f.State != fixture.StateActive || state.Fence.Authority != in.Authority {
		out.Stop = true
		return a.withNativeCleanup(ctx, in.Authority, out)
	}
	if a.Health != nil {
		out.Health, err = a.Health.RefreshSourceHealth(ctx, in.Authority)
		if err != nil {
			return out, err
		}
	}
	if state.State != football.AcquisitionReady || state.Fence.SessionID != in.SessionID || state.AccessRefused || state.Observation == nil {
		return a.withNativeCleanup(ctx, in.Authority, out)
	}
	options := a.Options
	options.ExpectedSessionID = in.SessionID
	result, err := a.Sources.ReconcileSourceFixture(ctx, in.Authority, options)
	if errors.Is(err, football.ErrSourceFence) {
		state, err = a.Sources.CurrentSourceState(ctx, in.Authority.FixtureID)
		if errors.Is(err, football.ErrSourceNotFound) {
			out.Stop = true
			return a.withNativeCleanup(ctx, in.Authority, out)
		}
		if err != nil {
			return out, err
		}
		setNativeFeedControls(&out, state)
		out.Stop = state.Fence.Authority != in.Authority
		return a.withNativeCleanup(ctx, in.Authority, out)
	}
	if err != nil {
		return out, err
	}
	out.Ready, out.Fence, out.Ordinal = true, result.Fence, result.Ordinal
	out.NextDeadline, out.Pending, out.PublicChanged = result.NextDeadline, result.Pending, result.PublicChanged
	out.CleanupEventIDs = result.CleanupEventIDs
	if result.Health != nil {
		out.Health = result.Health
	}
	out.Stop = result.Completed
	if a.Options.LifecycleEnabled {
		if result.Fixture == nil {
			return out, fmt.Errorf("footballfeed: missing reconciled fixture projection")
		}
		// Use the same public membership as outage recovery, including retained
		// history from an earlier authority. A failed post-commit read retries
		// through canonical recovery rather than losing the notification.
		events, err := a.Events.ListAllByFixture(ctx, in.Authority.FixtureID)
		if err != nil {
			return out, err
		}
		out.Publication = nativePublication(result.Fixture, events)
	}
	for _, ev := range result.EventsToWarm {
		out.WarmEventIDs = append(out.WarmEventIDs, ev.ID)
	}
	for _, ev := range result.EventsToDiscover {
		out.DiscoverEventIDs = append(out.DiscoverEventIDs, ev.ID)
	}
	return out, nil
}

// withNativeCleanup preserves already committed removals during readiness
// gaps or owner shutdown. A deleted historical authority has no retained work.
func (a *ReconcileActivities) withNativeCleanup(ctx context.Context, authority football.SourceAuthority, out ReconcileFootballFeedOutput) (ReconcileFootballFeedOutput, error) {
	ids, err := a.Sources.NativeSourceCleanupEventIDs(ctx, authority)
	if errors.Is(err, football.ErrSourceNotFound) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.CleanupEventIDs = ids
	if a.Options.LifecycleEnabled && !out.Stop {
		f, err := a.Fixtures.Get(ctx, authority.FixtureID)
		if err != nil {
			return out, err
		}
		if f == nil {
			return out, fmt.Errorf("footballfeed: missing canonical recovery projection")
		}
		events, err := a.Events.ListAllByFixture(ctx, authority.FixtureID)
		if err != nil {
			return out, err
		}
		out.Publication = nativePublication(f, events)
	}
	return out, nil
}

// setNativeFeedControls copies only bounded recovery metadata, never the retained document.
func setNativeFeedControls(out *ReconcileFootballFeedOutput, state football.SourceState) {
	out.Fence, out.Ordinal = state.Fence, state.Ordinal
	out.RetryNotBefore, out.AccessRefused = state.RetryNotBefore, state.AccessRefused
}
