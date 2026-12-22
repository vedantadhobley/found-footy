// Package fleet holds the Temporal activities that provision and release
// per-event Firefox instances (#160), thin wrappers over
// internal/infra/firefoxfleet. Registered on the worker; called by the
// monitor (provision at debounce count=1, release on pre-trigger decay)
// and the EventWorkflow (release on finish) + #172 VAR cancel-cleanup.
//
// Legacy activities tolerate a disabled fleet. Operation-scoped acquisition
// requires a dedicated target and never authorizes shared browser dispatch.
package fleet

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/infra/firefoxfleet"
)

// liveEventsLister returns the events that should currently hold a fleet
// instance — the reaper's "keep" set. Satisfied by *pg.EventRepo.
type liveEventsLister interface {
	ListLiveFleetEventIDs(ctx context.Context) ([]uuid.UUID, error)
	BrowserDemand(context.Context, discovery.BrowserOwner) (bool, error)
}

// Activities bundles the fleet dependency. Constructed at worker startup;
// Fleet is nil when the fleet is disabled. LiveEvents backs the reaper (nil
// when the fleet is off → ReapOrphanedFirefox no-ops).
type Activities struct {
	Fleet       *firefoxfleet.Fleet
	LiveEvents  liveEventsLister
	SearchEnded func(context.Context, discovery.BrowserOwner) (bool, error)
}

// InstanceAddr re-exports firefoxfleet.InstanceAddr — the deterministic,
// registry-free per-event address — so the EventWorkflow derives its
// instance URL without importing infra directly. Pure function of the
// event ID, so it is determinism-safe inside a workflow.
func InstanceAddr(eventID uuid.UUID) string {
	return firefoxfleet.InstanceAddr(eventID)
}

// ProvisionFirefoxInput identifies the event whose instance to warm.
type ProvisionFirefoxInput struct {
	EventID    uuid.UUID
	WorkflowID string `json:"workflow_id,omitempty"`
	Warmup     bool   `json:"warmup,omitempty"`
}

// ProvisionFirefoxOutput carries the instance address. Empty when the
// fleet is disabled — callers derive the address themselves via
// firefoxfleet.InstanceAddr, so an empty return just means "use the
// shared service."
type ProvisionFirefoxOutput struct {
	Address     string
	ContainerID string `json:"container_id,omitempty"`
}

// ProvisionFirefox ensures a running instance for the event and returns its
// address. Browser readiness warms asynchronously behind debounce. Idempotent
// (safe under Temporal retry): a live instance returns the same address, while
// a stopped instance must restart successfully.
func (a *Activities) ProvisionFirefox(ctx context.Context, in ProvisionFirefoxInput) (ProvisionFirefoxOutput, error) {
	if in.WorkflowID != "" || in.Warmup {
		if a.Fleet == nil || a.LiveEvents == nil {
			return ProvisionFirefoxOutput{}, fmt.Errorf("fleet.ProvisionFirefox: missing owned browser dependencies")
		}
		owner := discovery.BrowserOwner{EventID: in.EventID, WorkflowID: in.WorkflowID}
		if err := owner.Validate(); err != nil {
			return ProvisionFirefoxOutput{}, err
		}
		if in.Warmup {
			if owner != discovery.NaturalBrowserOwner(in.EventID) {
				return ProvisionFirefoxOutput{}, fmt.Errorf("fleet.ProvisionFirefox: invalid warmup owner")
			}
		} else {
			if a.SearchEnded == nil {
				return ProvisionFirefoxOutput{}, fmt.Errorf("fleet.ProvisionFirefox: missing search guard")
			}
			ended, err := a.SearchEnded(ctx, owner)
			if err != nil {
				return ProvisionFirefoxOutput{}, err
			}
			if ended {
				return ProvisionFirefoxOutput{}, fmt.Errorf("fleet.ProvisionFirefox: search already ended")
			}
		}
		return provisionOwned(ctx, a.Fleet, owner, a.LiveEvents.BrowserDemand)
	}
	if a.Fleet == nil {
		return ProvisionFirefoxOutput{}, nil
	}
	addr, err := a.Fleet.Provision(ctx, in.EventID)
	if err != nil {
		return ProvisionFirefoxOutput{}, fmt.Errorf("fleet.ProvisionFirefox: %w", err)
	}
	return ProvisionFirefoxOutput{Address: addr}, nil
}

// ReleaseFirefoxInput identifies the event whose instance to tear down.
type ReleaseFirefoxInput struct {
	EventID     uuid.UUID
	WorkflowID  string `json:"workflow_id,omitempty"`
	ContainerID string `json:"container_id,omitempty"`
}

// ReleaseFirefox stops + removes the event's instance. Idempotent — a
// missing instance is success, so the happy-path release, the decay
// release, and the VAR cancel-cleanup can all call it without racing.
func (a *Activities) ReleaseFirefox(ctx context.Context, in ReleaseFirefoxInput) error {
	if in.WorkflowID != "" || in.ContainerID != "" {
		if a.Fleet == nil || a.LiveEvents == nil {
			return fmt.Errorf("fleet.ReleaseFirefox: missing owned browser dependencies")
		}
		owner := discovery.BrowserOwner{EventID: in.EventID, WorkflowID: in.WorkflowID}
		if err := owner.Validate(); err != nil {
			return err
		}
		live, err := a.LiveEvents.BrowserDemand(ctx, owner)
		if err != nil || live {
			return err
		}
		return a.Fleet.ReleaseOwned(ctx, owner, in.ContainerID)
	}
	if a.Fleet == nil {
		return nil
	}
	if err := a.Fleet.Release(ctx, in.EventID); err != nil {
		return fmt.Errorf("fleet.ReleaseFirefox: %w", err)
	}
	return nil
}

// ReapOrphanedFirefoxInput bounds the sweep. MinAgeSecs protects new containers
// across the ownership-query/list gap and an in-flight provisioning attempt.
type ReapOrphanedFirefoxInput struct {
	MinAgeSecs int
}

// ReapOrphanedFirefoxOutput reports the instances swept this pass.
type ReapOrphanedFirefoxOutput struct {
	Reaped []string
}

// ReapOrphanedFirefox stop+rms fleet instances whose event is no longer live —
// crash-orphans and failed releases. Each attempt refreshes the DB ownership
// projection and scoped Docker inventory. Joined removal failures reach Temporal
// retry; missing ownership data fails closed before any removal. Only a disabled
// fleet is a no-op; an enabled fleet requires its ownership repository.
func (a *Activities) ReapOrphanedFirefox(ctx context.Context, in ReapOrphanedFirefoxInput) (ReapOrphanedFirefoxOutput, error) {
	if a.Fleet == nil {
		return ReapOrphanedFirefoxOutput{}, nil
	}
	if a.LiveEvents == nil {
		return ReapOrphanedFirefoxOutput{}, fmt.Errorf("fleet.ReapOrphanedFirefox: missing ownership repository")
	}
	ids, err := a.LiveEvents.ListLiveFleetEventIDs(ctx)
	if err != nil {
		return ReapOrphanedFirefoxOutput{}, fmt.Errorf("fleet.ReapOrphanedFirefox: live events: %w", err)
	}
	live := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		live[id] = true
	}
	reaped, err := a.Fleet.ReapOwned(ctx, live, time.Duration(in.MinAgeSecs)*time.Second, a.LiveEvents.BrowserDemand)
	if err != nil {
		return ReapOrphanedFirefoxOutput{}, fmt.Errorf("fleet.ReapOrphanedFirefox: %w", err)
	}
	return ReapOrphanedFirefoxOutput{Reaped: reaped}, nil
}
