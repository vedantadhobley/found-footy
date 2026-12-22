// Synthetic daemon regressions for operation-scoped browser ownership and cleanup.
package firefoxfleet

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/google/uuid"
	specs "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// interruptedCreate cancels the caller immediately after Docker has persisted
// an instance. The response itself may or may not reach the original worker.
type interruptedCreate struct {
	dockerClient
	cancel context.CancelFunc
	lost   bool
}

// ContainerCreate delegates all mutations to the synthetic daemon.
func (d interruptedCreate) ContainerCreate(ctx context.Context, cfg *container.Config, host *container.HostConfig, net *network.NetworkingConfig, platform *specs.Platform, name string) (container.CreateResponse, error) {
	resp, err := d.dockerClient.ContainerCreate(ctx, cfg, host, net, platform, name)
	d.cancel()
	if d.lost {
		return container.CreateResponse{}, ctx.Err()
	}
	return resp, err
}

// TestOwnedInterruptedCreate proves a canceled worker does not start a new
// process and that demand recovery can adopt the exact instance after a lost receipt.
func TestOwnedInterruptedCreate(t *testing.T) {
	owner := discovery.NaturalBrowserOwner(evA)
	for _, lost := range []bool{false, true} {
		f, d := seedCleanupFleet(t)
		ctx, cancel := context.WithCancel(t.Context())
		f.cli = interruptedCreate{dockerClient: d, cancel: cancel, lost: lost}
		id, err := f.ProvisionOwned(ctx, owner)
		cancel()
		require.ErrorIs(t, err, context.Canceled)
		instance := d.containers[browserName(devScope, owner)]
		require.NotNil(t, instance)
		require.False(t, instance.running)
		if lost {
			require.Empty(t, id)
			f.cli = d
			id, err = f.ProvisionOwned(t.Context(), owner)
			require.NoError(t, err)
			require.True(t, instance.running)
			require.Equal(t, 1, d.nextID)
		}
		require.Equal(t, instance.id, id)
		require.NoError(t, f.ReleaseOwned(t.Context(), owner, id))
		require.Empty(t, d.containers)
	}
}

// TestOwnedAddressIsolation distinguishes legacy work, natural discovery and
// operator replay even when all three concern the same underlying goal.
func TestOwnedAddressIsolation(t *testing.T) {
	ctx := t.Context()
	f, d := seedCleanupFleet(t, evA)
	natural := discovery.NaturalBrowserOwner(evA)
	replay := discovery.BrowserOwner{EventID: evA, WorkflowID: "replay/" + strings.Repeat("long:slug", 100)}
	one, err := f.ProvisionOwned(ctx, natural)
	require.NoError(t, err)
	two, err := f.ProvisionOwned(ctx, replay)
	require.NoError(t, err)
	require.NotEqual(t, one, two)
	require.Len(t, d.containers, 3)
	for owner, id := range map[discovery.BrowserOwner]string{natural: one, replay: two} {
		name := browserName(devScope, owner)
		require.NotEqual(t, browserName(prodScope, owner), name)
		require.LessOrEqual(t, len(browserName(strings.Repeat("x", 63), owner)), 63)
		require.Regexp(t, "^[a-z0-9-]{1,63}$", name)
		require.Empty(t, d.containers[name].networks[devScope].Aliases)
		require.Equal(t, owner.WorkflowID, d.containers[name].labels[labelWorkflow])
		target, err := f.SearchOwnedTarget(ctx, owner, id)
		require.NoError(t, err)
		require.Equal(t, "http://"+name+":8888", target)
	}
	for _, wrong := range []string{"", two, browserName(devScope, natural), InstanceName(devScope, evA)} {
		_, err = f.SearchOwnedTarget(ctx, natural, wrong)
		require.Error(t, err)
	}
	require.Error(t, f.ReleaseOwned(ctx, natural, two))
	require.Error(t, f.ReleaseOwned(ctx, natural, browserName(devScope, natural)))
	require.NoError(t, f.Release(ctx, evA))
	require.Len(t, d.containers, 2)
	require.NoError(t, f.ReleaseOwned(ctx, natural, one))
	replacement, err := f.ProvisionOwned(ctx, natural)
	require.NoError(t, err)
	require.NotEqual(t, one, replacement)
	require.NoError(t, f.ReleaseOwned(ctx, natural, one), "late retry must not resolve a new ID")
	_, err = f.SearchOwnedTarget(ctx, natural, one)
	require.Error(t, err)
	require.Len(t, d.containers, 2)
	require.NoError(t, f.ReleaseOwned(ctx, natural, ""), "warm-up receipt lost")
	_, err = f.SearchOwnedTarget(ctx, replay, two)
	require.NoError(t, err)
}

// TestOwnedRefusesInconsistentIdentity prevents adoption and deletion if a
// name lookup, label, attachment or configured session is inconsistent.
func TestOwnedRefusesInconsistentIdentity(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*fakeContainer)
	}{
		{"operation", func(c *fakeContainer) { c.labels[labelWorkflow] += "-replay" }},
		{"legacy", func(c *fakeContainer) { delete(c.labels, labelWorkflow) }},
		{"scope", func(c *fakeContainer) { c.labels[labelScope] = prodScope }},
		{"event", func(c *fakeContainer) { c.labels[labelEvent] = evB.String() }},
		{"network", func(c *fakeContainer) { delete(c.networks, devScope) }},
		{"session", func(c *fakeContainer) { c.binds = []string{"other:/config"} }},
		{"reader session", func(c *fakeContainer) { c.binds[0] = "other:/config:ro" }},
		{"name", func(c *fakeContainer) { c.name = InstanceName(devScope, evA) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, d := seedCleanupFleet(t)
			owner := discovery.NaturalBrowserOwner(evA)
			id, err := f.ProvisionOwned(t.Context(), owner)
			require.NoError(t, err)
			c := d.containers[browserName(devScope, owner)]
			tc.change(c)
			_, err = f.SearchOwnedTarget(t.Context(), owner, id)
			require.Error(t, err)
			require.Error(t, f.ReleaseOwned(t.Context(), owner, id))
			c.running = false
			_, err = f.ProvisionOwned(t.Context(), owner)
			require.Error(t, err)
			require.False(t, c.running)
			require.Empty(t, d.removals)
			require.Equal(t, 1, d.nextID)
		})
	}
}

// TestOwnedReaperRechecksDemand distinguishes ended browser intake from a
// pending event and handles missing evidence and daemon retries conservatively.
func TestOwnedReaperRechecksDemand(t *testing.T) {
	ctx := t.Context()
	f, d := seedCleanupFleet(t, evA)
	owner := discovery.NaturalBrowserOwner(evA)
	id, err := f.ProvisionOwned(ctx, owner)
	require.NoError(t, err)
	legacy := map[uuid.UUID]bool{evA: true}
	_, err = f.ReapOrphans(ctx, legacy, 0)
	require.Error(t, err)
	var calls int
	var lookupErr error
	keep := true
	demand := func(_ context.Context, requested discovery.BrowserOwner) (bool, error) {
		calls++
		require.Equal(t, owner, requested)
		return keep, lookupErr
	}
	_, err = f.ReapOwned(ctx, legacy, 120*time.Second, demand)
	require.NoError(t, err)
	require.Zero(t, calls)
	_, err = f.ReapOwned(ctx, legacy, 0, demand)
	require.NoError(t, err)
	require.Equal(t, 1, calls)
	keep, lookupErr = false, errors.New("database unavailable")
	_, err = f.ReapOwned(ctx, legacy, 0, demand)
	require.ErrorIs(t, err, lookupErr)
	require.Empty(t, d.removals)
	lookupErr = nil
	d.removeErr = errors.New("daemon unavailable")
	require.ErrorIs(t, f.ReleaseOwned(ctx, owner, id), d.removeErr)
	d.removeErr = nil
	reaped, err := f.ReapOwned(ctx, legacy, 0, demand)
	require.NoError(t, err)
	require.Equal(t, []string{browserName(devScope, owner)}, reaped)
	require.Len(t, d.containers, 1)
	require.Contains(t, d.containers, InstanceName(devScope, evA))
}
