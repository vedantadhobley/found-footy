// Cross-worker fleet capacity tests use a synthetic daemon and virtual time.
package firefoxfleet

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/config"
	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// newWithClient gives each test an isolated admission gate. Clients sharing
// one database in a test explicitly share the same gate.
func newWithClient(cfg config.FirefoxFleetConfig, cli dockerClient) (*Fleet, error) {
	if err := validateScope(cfg.Network); err != nil {
		return nil, err
	}
	var mu sync.Mutex
	return &Fleet{cli: cli, cfg: cfg, admit: func(_ context.Context, scope string, attempt func() error) (bool, error) {
		if scope != cfg.Network {
			return false, errors.New("unexpected fleet scope")
		}
		if !mu.TryLock() {
			return false, nil
		}
		defer mu.Unlock()
		return true, attempt()
	}}, nil
}

// pausedStart holds the gap between counting a free slot and making it visible.
type pausedStart struct {
	dockerClient
	proceed chan struct{}
}

// ContainerStart models a Docker request that has not yet completed.
func (d pausedStart) ContainerStart(ctx context.Context, id string, opts container.StartOptions) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-d.proceed:
		return d.dockerClient.ContainerStart(ctx, id, opts)
	}
}

// TestOwnedConcurrentProvision keeps admission through Docker's response.
// A second worker may join the same owner, but not claim the same last slot.
func TestOwnedConcurrentProvision(t *testing.T) {
	for _, same := range []bool{true, false} {
		name := "distinct legacy owner"
		if same {
			name = "same owner"
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				first, d := seedCleanupFleet(t)
				first.cfg.MaxInstances = 1
				second := &Fleet{cli: d, cfg: first.cfg, admit: first.admit}
				proceed := make(chan struct{})
				first.cli = pausedStart{d, proceed}
				owner := discovery.NaturalBrowserOwner(evA)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				var firstID, secondID string
				var firstErr, secondErr error
				go func() { firstID, firstErr = first.ProvisionOwned(ctx, owner) }()
				synctest.Wait()
				require.Equal(t, 1, d.nextID)
				if !same {
					cancel() // Docker still owns an unresolved start.
				}
				go func() {
					if same {
						secondID, secondErr = second.ProvisionOwned(t.Context(), owner)
					} else {
						secondID, secondErr = second.Provision(t.Context(), evB)
					}
				}()
				synctest.Wait()
				require.Equal(t, 1, d.nextID)
				close(proceed)
				time.Sleep(time.Second)
				synctest.Wait()
				require.NotEmpty(t, firstID)
				require.Equal(t, 1, d.nextID)
				if same {
					require.NoError(t, firstErr)
					require.NoError(t, secondErr)
					require.Equal(t, firstID, secondID)
					return
				}
				require.ErrorIs(t, firstErr, context.Canceled)
				require.Empty(t, secondID)
				require.NoError(t, first.ReleaseOwned(t.Context(), owner, firstID))
				time.Sleep(3 * time.Second)
				synctest.Wait()
				require.NoError(t, secondErr)
				require.Equal(t, InstanceAddr(evB), secondID)
			})
		})
	}
}

// TestStoppedOwnerNeedsCapacity reproduces stopping A, filling its slot with B,
// then requesting A again. A keeps its identity but no reservation.
func TestStoppedOwnerNeedsCapacity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, d := seedCleanupFleet(t)
		f.cfg.MaxInstances = 1
		ctx := t.Context()
		owner := discovery.NaturalBrowserOwner(evA)
		id, err := f.ProvisionOwned(ctx, owner)
		require.NoError(t, err)
		require.NoError(t, d.ContainerStop(ctx, id, container.StopOptions{}))
		_, err = f.Provision(ctx, evB)
		require.NoError(t, err)

		wait, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		blocked, err := f.ProvisionOwned(wait, owner)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Empty(t, blocked)
		require.False(t, d.containers[browserName(devScope, owner)].running)
		require.NoError(t, f.Release(ctx, evB))
		resumed, err := f.ProvisionOwned(ctx, owner)
		require.NoError(t, err)
		require.Equal(t, id, resumed)
		require.True(t, d.containers[browserName(devScope, owner)].running)
		require.Equal(t, 2, d.nextID)
	})
}

// TestAdmissionFailureCannotStart prevents a database failure from silently
// reverting to a process-local capacity check.
func TestAdmissionFailureCannotStart(t *testing.T) {
	_, err := New(fleetConfig(devScope), nil)
	require.Error(t, err)
	f, d := seedCleanupFleet(t)
	failed := errors.New("admission database unavailable")
	f.admit = func(context.Context, string, func() error) (bool, error) {
		return false, failed
	}
	_, err = f.Provision(t.Context(), evA)
	require.ErrorIs(t, err, failed)
	require.Empty(t, d.containers)
}
