// cleanup.go owns identity-safe release and retryable orphan reconciliation.
package firefoxfleet

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/google/uuid"

	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// Release locates the current event container and proves its scope before removal.
// Concurrent release and already-missing containers are successful terminal states.
func (f *Fleet) Release(ctx context.Context, eventID uuid.UUID) error {
	inst, ok, err := f.find(ctx, eventID)
	if err != nil || !ok {
		return err
	}
	return f.removeInstance(ctx, inst.ID)
}

// ReleaseOwned pins deletion to the acquired physical ID. A provisional
// warm-up may not have returned its receipt; only then resolve by operation.
func (f *Fleet) ReleaseOwned(ctx context.Context, owner discovery.BrowserOwner, containerID string) error {
	if err := owner.Validate(); err != nil {
		return err
	}
	inst, ok, err := f.inspect(ctx, owner, containerID)
	if err != nil || !ok {
		return err
	}
	if err := f.checkSession(inst); err != nil {
		return err
	}
	return f.removeInstance(ctx, inst.ID)
}

// removeInstance removes a previously ownership-verified immutable container ID.
// Force removal recovers a failed stop; anonymous volumes are disposable, while
// cookie binds and explicitly named operator profiles remain owned elsewhere.
func (f *Fleet) removeInstance(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	timeout := 5
	_ = f.cli.ContainerStop(ctx, id, container.StopOptions{Timeout: &timeout})
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := f.cli.ContainerRemove(ctx, id, container.RemoveOptions{Force: true, RemoveVolumes: true}); err != nil && !client.IsErrNotFound(err) {
		return fmt.Errorf("firefoxfleet.Release: rm %s: %w", id, err)
	}
	return nil
}

// ReapOrphans reconciles unleased containers older than minAge. It attempts every
// eligible ID while the activity remains alive, preserving both partial success
// and joined failures. Retries relist current state, so completed deletes are safe.
func (f *Fleet) ReapOrphans(ctx context.Context, live map[uuid.UUID]bool, minAge time.Duration) ([]string, error) {
	return f.ReapOwned(ctx, live, minAge, nil)
}

// ReapOwned keeps the conservative legacy snapshot for event-only containers.
// An operation-labeled browser needs a fresh demand read after inspection:
// another pending workflow for the same event does not own that instance.
func (f *Fleet) ReapOwned(ctx context.Context, live map[uuid.UUID]bool, minAge time.Duration, demand func(context.Context, discovery.BrowserOwner) (bool, error)) ([]string, error) {
	insts, err := f.ListInstances(ctx)
	if err != nil {
		return nil, err
	}
	cutoff := time.Now().Add(-minAge)
	var reaped []string
	var failures []error
	for _, in := range insts {
		if err := ctx.Err(); err != nil {
			return reaped, errors.Join(append(failures, err)...)
		}
		if (in.WorkflowID == "" && live[in.EventID]) || in.CreatedAt.After(cutoff) {
			continue
		}
		// Do not resolve the reusable name again. A newer container must not
		// inherit the old container's age or this sweep's ownership snapshot.
		if in.ID == "" {
			failures = append(failures, fmt.Errorf("reap %s: missing container ID", in.Name))
			continue
		}
		owner := discovery.BrowserOwner{EventID: in.EventID, WorkflowID: in.WorkflowID}
		inst, exists, err := f.inspect(ctx, owner, in.ID)
		if err == nil && !exists {
			continue
		}
		if err == nil && in.WorkflowID != "" {
			var keep bool
			keep, err = f.stillNeeded(ctx, owner, inst, demand)
			if err == nil && keep {
				continue
			}
		}
		if err == nil {
			err = f.removeInstance(ctx, inst.ID)
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("reap %s (%s): %w", in.Name, in.ID, err))
			continue
		}
		reaped = append(reaped, in.Name)
	}
	return reaped, errors.Join(failures...)
}

// stillNeeded never treats missing ownership data as permission to remove.
func (f *Fleet) stillNeeded(ctx context.Context, owner discovery.BrowserOwner, inst instanceRef, demand func(context.Context, discovery.BrowserOwner) (bool, error)) (bool, error) {
	if err := owner.Validate(); err != nil {
		return false, err
	}
	if err := f.checkSession(inst); err != nil {
		return false, err
	}
	if demand == nil {
		return false, fmt.Errorf("missing browser demand lookup")
	}
	return demand(ctx, owner)
}
