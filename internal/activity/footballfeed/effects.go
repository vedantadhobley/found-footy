// Native discovery effects reload canonical eligibility before reusing the existing Temporal event spawner.
package footballfeed

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/vedantadhobley/found-footy/internal/activity/monitor"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// EnsureFootballEventDiscoveryInput carries identities only, not stale scorer,
// clock or search parameters captured by an earlier reconciliation activity.
type EnsureFootballEventDiscoveryInput struct {
	Authority football.SourceAuthority
	SessionID uuid.UUID
	EventID   uuid.UUID
}

// EnsureFootballEventDiscoveryOutput reports eligible work successfully ensured;
// Started also covers the spawner's idempotent existing-running/success outcome.
type EnsureFootballEventDiscoveryOutput struct {
	Started bool
}

// EnsureFootballEventDiscovery starts only current confirmed work with durable
// pending ownership. Refused stale work is a no-op; transient store/spawn errors
// propagate so Temporal can retry without duplicating canonical generations.
func (a *ReconcileActivities) EnsureFootballEventDiscovery(ctx context.Context, in EnsureFootballEventDiscoveryInput) (EnsureFootballEventDiscoveryOutput, error) {
	var out EnsureFootballEventDiscoveryOutput
	if !in.Authority.ValidBinding() || in.Authority.Match.Source != football.SourceESPN || in.Authority.Epoch < 1 || in.SessionID == uuid.Nil || in.EventID == uuid.Nil {
		return out, football.ErrSourceConflict
	}
	if a.Sources == nil || a.Spawner == nil {
		return out, fmt.Errorf("footballfeed: missing discovery dependency")
	}
	ev, err := a.Sources.NativeSourceDiscoveryEvent(ctx, in.Authority, in.SessionID, in.EventID)
	if errors.Is(err, football.ErrSourceFence) || errors.Is(err, football.ErrSourceNotFound) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if ev == nil {
		return out, nil
	}
	input, eligible := monitor.EventDiscoveryInput(ev)
	if !eligible || ev.Native == nil || ev.ID != in.EventID || ev.FixtureID != in.Authority.FixtureID || ev.Removed || !ev.DownstreamTriggered {
		return out, football.ErrSourceConflict
	}
	if err := a.Spawner.SpawnEvent(ctx, "event-"+ev.ID.String(), input); err != nil {
		return out, err
	}
	out.Started = true
	return out, nil
}
