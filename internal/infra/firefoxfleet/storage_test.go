// storage_test.go pins disposable-profile cleanup across fleet lifecycle paths.
package firefoxfleet

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// requireReader pins the actual daemon request independently of fleet constants.
func requireReader(t *testing.T, c *fakeContainer, session string) {
	t.Helper()
	require.NotNil(t, c)
	require.ElementsMatch(t, []string{session + ":/config:ro", "found-footy-twitter-account-guard:/account"}, c.binds)
	require.ElementsMatch(t, []string{"TWITTER_HEADLESS=true", "TWITTER_SESSION_READ_ONLY=true"}, c.env)
}

// TestReaderRequired checks both the event-only and operation-scoped paths.
// Neither a live container nor a failed start authorizes bypassing the guard.
func TestReaderRequired(t *testing.T) {
	for _, owner := range []discovery.BrowserOwner{{EventID: evA}, discovery.NaturalBrowserOwner(evA)} {
		for _, tc := range []struct {
			name   string
			change func(*fakeContainer)
		}{
			{"writer", func(c *fakeContainer) { c.binds[0] = "session:/config" }},
			{"unguarded", func(c *fakeContainer) { c.binds = c.binds[:1] }},
			{"private guard", func(c *fakeContainer) { c.binds[1] = "other:/account" }},
			{"read-only guard", func(c *fakeContainer) { c.binds[1] += ":ro" }},
			{"extra mount", func(c *fakeContainer) { c.binds = append(c.binds, "session:/other") }},
			{"missing mode", func(c *fakeContainer) { c.env = nil }},
			{"writer mode", func(c *fakeContainer) { c.env = []string{"TWITTER_SESSION_READ_ONLY=false"} }},
			{"ambiguous mode", func(c *fakeContainer) { c.env = append(c.env, "TWITTER_SESSION_READ_ONLY=false") }},
		} {
			t.Run(tc.name, func(t *testing.T) {
				f, d := seedCleanupFleet(t)
				f.cfg.CookieVolume = "session"
				ctx := t.Context()
				id, err := f.provision(ctx, owner)
				require.NoError(t, err)
				c := d.containers[browserName(devScope, owner)]
				requireReader(t, c, "session")
				tc.change(c)
				if owner.WorkflowID == "" {
					id = ""
				}
				target, err := f.searchTarget(ctx, owner, id)
				require.Error(t, err)
				require.Empty(t, target)
				for _, running := range []bool{true, false} {
					c.running = running
					_, err = f.provision(ctx, owner)
					require.Error(t, err)
					require.Equal(t, running, c.running)
				}
				require.Equal(t, 1, d.nextID)
				require.Empty(t, d.removals)
			})
		}
	}
}

// TestOlderOwnedBrowserCleanup keeps the release and reaper paths available
// across upgrades, without handing off a stale image or a writable session.
func TestOlderOwnedBrowserCleanup(t *testing.T) {
	ctx := t.Context()
	owner := discovery.NaturalBrowserOwner(evA)
	for _, previousMount := range []bool{true, false} {
		for _, reap := range []bool{true, false} {
			f, d := seedCleanupFleet(t)
			id, err := f.ProvisionOwned(ctx, owner)
			require.NoError(t, err)
			c := d.containers[browserName(devScope, owner)]
			if previousMount {
				c.binds = []string{filepath.Dir(f.cfg.CookieHostPath) + ":/config"}
				c.env = []string{"TWITTER_HEADLESS=true"}
			} else {
				f.cfg.Image = "twitter:next"
			}
			_, err = f.SearchOwnedTarget(ctx, owner, id)
			require.Error(t, err)
			c.running = false
			_, err = f.ProvisionOwned(ctx, owner)
			require.Error(t, err)
			require.False(t, c.running)
			if reap {
				_, err = f.ReapOwned(ctx, nil, 0, func(context.Context, discovery.BrowserOwner) (bool, error) {
					return false, nil
				})
			} else {
				err = f.ReleaseOwned(ctx, owner, id)
			}
			require.NoError(t, err)
			require.Empty(t, d.containers)
		}
	}
}

// TestSessionMountChangeRefusesReuse keeps a previous profile inaccessible
// without preventing a separately authorized release by its owner.
func TestSessionMountChangeRefusesReuse(t *testing.T) {
	for _, running := range []bool{false, true} {
		ctx := context.Background()
		daemon := newFakeDocker()
		cfg := fleetConfig(devScope)
		old, err := newWithClient(cfg, daemon)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := old.Provision(ctx, evA); err != nil {
			t.Fatal(err)
		}
		name := InstanceName(devScope, evA)
		previous := daemon.containers[name]
		previous.running = running
		cfg.CookieVolume = "isolated-session"
		current, err := newWithClient(cfg, daemon)
		if err != nil {
			t.Fatal(err)
		}
		if addr, err := current.Provision(ctx, evA); err == nil || addr != "" ||
			daemon.containers[name] != previous || previous.running != running {
			t.Fatalf("previous browser (running=%t) adopted or mutated", running)
		}
		if addr, err := current.SearchTarget(ctx, evA, InstanceAddr(evA)); err == nil || addr != "" {
			t.Fatal("search can reach a previous session despite refused provisioning")
		}
		if err := current.Release(ctx, evA); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if _, err := current.Provision(ctx, evA); err != nil {
				t.Fatal(err)
			}
		}
		requireReader(t, daemon.containers[name], "isolated-session")
	}
}

// TestSearchTargetChecksLiveOwnership guards against collisions and lifecycle
// races between independent provisioning and search activities.
func TestSearchTargetChecksLiveOwnership(t *testing.T) {
	d := newFakeDocker()
	f, err := newWithClient(fleetConfig(devScope), d)
	if err != nil {
		t.Fatal(err)
	}
	sibling := evA
	sibling[15]++
	recorded := InstanceAddr(evA)
	if InstanceAddr(sibling) != recorded {
		t.Fatal("test requires a shared legacy address")
	}
	reject := func(id uuid.UUID, addr string) {
		t.Helper()
		if got, err := f.SearchTarget(t.Context(), id, addr); err == nil || got != "" {
			t.Fatalf("unexpected target %q for %s", got, id)
		}
	}
	reject(evA, recorded)
	for _, id := range []uuid.UUID{evA, sibling} {
		if _, err := f.Provision(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []uuid.UUID{evA, sibling} {
		got, err := f.SearchTarget(t.Context(), id, recorded)
		if err != nil || got != "http://"+InstanceName(devScope, id)+":8888" {
			t.Fatalf("incorrect verified target: %q, %v", got, err)
		}
	}
	reject(uuid.Nil, InstanceAddr(uuid.Nil))
	reject(evA, "http://twitter:8888")
	inst := d.containers[InstanceName(devScope, evA)]
	inst.running = false
	reject(evA, recorded)
	if inst.running {
		t.Fatal("verification restarted the browser")
	}
	inst.running = true
	inst.labels[labelEvent] = sibling.String()
	reject(evA, recorded)
}

// TestFleet_ProfileStorageLifecycle requires every removal path to clean old
// anonymous profiles while provisioning only the reader and guard mounts.
func TestFleet_ProfileStorageLifecycle(t *testing.T) {
	for _, tc := range []struct {
		name         string
		failStart    bool
		recoverStart bool
		reap         bool
	}{
		{name: "normal release"},
		{name: "orphan reap", reap: true},
		{name: "failed start release", failStart: true},
		{name: "failed start reap", failStart: true, reap: true},
		{name: "start retry then release", failStart: true, recoverStart: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			daemon := newFakeDocker()
			cfg := fleetConfig(devScope)
			f, err := newWithClient(cfg, daemon)
			if err != nil {
				t.Fatal(err)
			}
			startErr := errors.New("start failed")
			if tc.failStart {
				daemon.startErr = startErr
			}
			_, err = f.Provision(ctx, evA)
			if tc.failStart && !errors.Is(err, startErr) || !tc.failStart && err != nil {
				t.Fatalf("Provision: %v", err)
			}
			name := InstanceName(devScope, evA)
			created := daemon.containers[name]
			requireReader(t, created, filepath.Dir(cfg.CookieHostPath))
			if tc.recoverStart {
				daemon.startErr = nil
				if _, err := f.Provision(ctx, evA); err != nil {
					t.Fatal(err)
				}
				if daemon.nextID != 1 || !created.running {
					t.Fatal("start retry must reuse the stopped container")
				}
			}
			if tc.reap {
				reaped, err := f.ReapOrphans(ctx, map[uuid.UUID]bool{}, 0)
				if err != nil || len(reaped) != 1 || reaped[0] != name {
					t.Fatalf("ReapOrphans = %v, %v", reaped, err)
				}
			} else if err := f.Release(ctx, evA); err != nil {
				t.Fatal(err)
			}
			if err := f.Release(ctx, evA); err != nil {
				t.Fatalf("repeat release: %v", err)
			}
			if len(daemon.removals) != 1 || !daemon.removals[0].RemoveVolumes || !daemon.removals[0].Force {
				t.Fatalf("removal options = %+v, want one complete removal", daemon.removals)
			}
			if len(daemon.containers) != 0 {
				t.Fatal("owned event container survived release")
			}
		})
	}
}

// TestFleet_ProfileRemovalFailureRetriable keeps the container available for
// an explicit retry when Docker cannot complete its removal.
func TestFleet_ProfileRemovalFailureRetriable(t *testing.T) {
	ctx := context.Background()
	daemon := newFakeDocker()
	f, err := newWithClient(fleetConfig(devScope), daemon)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Provision(ctx, evA); err != nil {
		t.Fatal(err)
	}
	wantErr := errors.New("remove failed")
	daemon.removeErr = wantErr
	if err := f.Release(ctx, evA); !errors.Is(err, wantErr) {
		t.Fatalf("Release = %v, want removal failure", err)
	}
	if len(daemon.containers) != 1 {
		t.Fatal("failed removal lost the retry target")
	}
	daemon.removeErr = nil
	if err := f.Release(ctx, evA); err != nil {
		t.Fatal(err)
	}
	if len(daemon.removals) != 2 || !daemon.removals[0].RemoveVolumes || !daemon.removals[1].RemoveVolumes {
		t.Fatalf("retry lost volume cleanup: %+v", daemon.removals)
	}
}
