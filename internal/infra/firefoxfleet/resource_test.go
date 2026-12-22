// Synthetic Docker regressions for the per-browser resource contract.
package firefoxfleet

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// TestFleetResourceDrift keeps old limits out of both search paths without
// stranding the container when its owner releases it.
func TestFleetResourceDrift(t *testing.T) {
	const memory, shm = int64(3 << 30), int64(1 << 30)
	for mode, owner := range map[string]discovery.BrowserOwner{
		"legacy": {EventID: evA},
		"owned":  discovery.NaturalBrowserOwner(evA),
	} {
		for _, tc := range []struct {
			name   string
			memory int64
			shm    int64
		}{
			{"unlimited", 0, shm},
			{"less memory", 2 << 30, shm},
			{"more memory", 4 << 30, shm},
			{"missing shm", memory, 0},
			{"default shm", memory, 64 << 20},
			{"larger shm", memory, 2 << 30},
		} {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				ctx := t.Context()
				f, d := seedCleanupFleet(t)
				f.cfg.InstanceMemLimit = memory
				id, err := f.provision(ctx, owner)
				require.NoError(t, err)
				c := d.containers[browserName(devScope, owner)]
				require.Equal(t, memory, c.memory)
				require.Equal(t, shm, c.shmSize)
				if owner.WorkflowID == "" {
					id = ""
				}
				_, err = f.searchTarget(ctx, owner, id)
				require.NoError(t, err)

				c.memory, c.shmSize = tc.memory, tc.shm
				target, err := f.searchTarget(ctx, owner, id)
				require.Error(t, err)
				require.Empty(t, target)
				require.True(t, c.running)
				for _, running := range []bool{true, false} {
					c.running = running
					_, err = f.provision(ctx, owner)
					require.Error(t, err)
					require.Equal(t, running, c.running)
				}
				require.Equal(t, 1, d.nextID)
				require.Empty(t, d.removals)
				if owner.WorkflowID == "" {
					require.NoError(t, f.Release(ctx, evA))
				} else {
					require.NoError(t, f.ReleaseOwned(ctx, owner, id))
				}
				require.Empty(t, d.containers)
			})
		}
	}
}
