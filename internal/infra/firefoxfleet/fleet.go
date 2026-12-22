// fleet.go — the per-event Firefox fleet provisioner (#160). Drives the
// Docker API (socket mounted into the worker) to create/start one
// twitter/Firefox container per searchable event and stop/rm it on release.
//
// Compose selects an explicit Docker network for each stack. The provisioner
// uses that network as an opaque ownership scope for daemon-global names,
// labels, capacity, and cleanup; it never branches on dev/prod. Legacy workflows
// retain their event-only network alias. Explicit operation owners use a
// distinct DNS name and never register that alias. Every lifecycle op is
// idempotent: the happy-path release, the monitor's decay release, and #172's
// VAR cancel-cleanup may all try to release the same instance, and Provision
// may be retried by Temporal.
package firefoxfleet

import (
	"context"
	"crypto/sha256"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/docker/docker/errdefs"
	"github.com/google/uuid"
	specs "github.com/opencontainers/image-spec/specs-go/v1"

	"github.com/vedantadhobley/found-footy/internal/config"
	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

const (
	// instancePort — the twitter service's fixed listen port (:8888).
	instancePort = "8888"
	// Firefox rendering needs more than Docker's default 64 MiB.
	instanceShmSize = 1 << 30
	// labelFleet / labelEvent tag provisioned containers so the cap count
	// and reaper can find fleet members without guessing at names. labelScope
	// is the Compose-selected Docker network: an opaque deployment partition,
	// not an application-level dev/prod branch.
	labelFleet    = "found-footy.fleet"
	labelEvent    = "found-footy.fleet.event"
	labelScope    = "found-footy.fleet.scope"
	labelWorkflow = "found-footy.fleet.workflow"
	// The only shared writable mount carries the account stop signal. It
	// must have the same Docker volume name in every deployment scope.
	accountGuardBind = config.TwitterAccountGuardVolume + ":/account"
	readOnlySession  = "TWITTER_SESSION_READ_ONLY=true"
)

var containerScopePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,62}$`)

// dockerClient is the narrow Docker API surface the fleet owns. Keeping this
// seam local makes cross-scope lifecycle behavior testable without a daemon.
type dockerClient interface {
	ContainerCreate(context.Context, *container.Config, *container.HostConfig, *network.NetworkingConfig, *specs.Platform, string) (container.CreateResponse, error)
	ContainerInspect(context.Context, string) (types.ContainerJSON, error)
	ContainerList(context.Context, container.ListOptions) ([]types.Container, error)
	ContainerRemove(context.Context, string, container.RemoveOptions) error
	ContainerStart(context.Context, string, container.StartOptions) error
	ContainerStop(context.Context, string, container.StopOptions) error
	Close() error
}

// TryAdmission runs an attempt exclusively for a network or returns false
// without calling it. Workers must coordinate across processes, not just goroutines.
type TryAdmission func(ctx context.Context, scope string, attempt func() error) (bool, error)

// Fleet provisions + releases per-event Firefox instances via Docker.
type Fleet struct {
	cli   dockerClient
	cfg   config.FirefoxFleetConfig
	admit TryAdmission
}

// New builds a Fleet. The Docker client reads DOCKER_HOST from env
// (default unix:///var/run/docker.sock — mounted into the worker); API
// version is negotiated so it works across daemon versions.
func New(cfg config.FirefoxFleetConfig, admit TryAdmission) (*Fleet, error) {
	if err := validateScope(cfg.Network); err != nil {
		return nil, err
	}
	if admit == nil {
		return nil, fmt.Errorf("firefoxfleet.New: shared admission required")
	}
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("firefoxfleet.New: docker client: %w", err)
	}
	return &Fleet{cli: cli, cfg: cfg, admit: admit}, nil
}

// validateScope ensures the Compose-selected network is safe to embed in a
// daemon-global container name. Refusing ambiguous input is safer than a
// lossy sanitizer that could collapse two deployment scopes.
func validateScope(scope string) error {
	if !containerScopePattern.MatchString(scope) {
		return fmt.Errorf("firefoxfleet.New: network %q is not a safe fleet scope", scope)
	}
	return nil
}

// Close releases the underlying Docker client.
func (f *Fleet) Close() error { return f.cli.Close() }

// InstanceName is the daemon-global container name for one scoped event. The
// network comes from Compose, so two stacks can safely hold the same event ID
// on one Docker daemon.
func InstanceName(scope string, eventID uuid.UUID) string {
	return scope + "-firefox-ev-" + eventID.String()
}

// browserName gives each operation a bounded Docker DNS label. The readable
// prefix is not ownership proof: inspect checks all original labels, including
// the unabridged workflow ID, before adopting a container.
func browserName(scope string, owner discovery.BrowserOwner) string {
	if owner.WorkflowID == "" {
		return InstanceName(scope, owner.EventID)
	}
	digest := sha256.Sum256([]byte(scope + "\x00" + owner.EventID.String() + "\x00" + owner.WorkflowID))
	prefix := scope
	if len(prefix) > 21 || strings.ContainsAny(prefix, "._") {
		prefix = "ff"
	}
	return fmt.Sprintf("%s-firefox-%s-%x", prefix, owner.EventID.String()[:8], digest[:12])
}

// InstanceAlias preserves the original short address in Temporal histories.
// It is not sufficient proof of ownership for dispatch.
func InstanceAlias(eventID uuid.UUID) string {
	return "ff-firefox-ev-" + eventID.String()[:8]
}

// InstanceAddr is the legacy address recorded by workflows before dispatch.
func InstanceAddr(eventID uuid.UUID) string {
	return "http://" + InstanceAlias(eventID) + ":" + instancePort
}

// SearchTarget checks the live container even if independent warmup failed.
// Never provision, restart or fall back on this read path. Use the full scoped
// name so two events with the same short alias cannot share a search target.
func (f *Fleet) SearchTarget(ctx context.Context, eventID uuid.UUID, recorded string) (string, error) {
	if eventID == uuid.Nil || recorded != InstanceAddr(eventID) {
		return "", fmt.Errorf("firefoxfleet.SearchTarget: invalid event address")
	}
	return f.searchTarget(ctx, discovery.BrowserOwner{EventID: eventID}, "")
}

// SearchOwnedTarget requires the same running physical instance that the
// producer acquired, even if its name has already been reused.
func (f *Fleet) SearchOwnedTarget(ctx context.Context, owner discovery.BrowserOwner, containerID string) (string, error) {
	if err := owner.Validate(); err != nil {
		return "", err
	}
	if containerID == "" {
		return "", fmt.Errorf("firefoxfleet.SearchOwnedTarget: missing container ID")
	}
	return f.searchTarget(ctx, owner, containerID)
}

// searchTarget is read-only. It never starts or replaces an unavailable browser.
func (f *Fleet) searchTarget(ctx context.Context, owner discovery.BrowserOwner, containerID string) (string, error) {
	inst, ok, err := f.inspect(ctx, owner, containerID)
	if err != nil {
		return "", err
	}
	if !ok || !inst.Running {
		return "", fmt.Errorf("firefoxfleet.SearchTarget: event browser not running")
	}
	if err := f.checkBrowser(inst); err != nil {
		return "", err
	}
	return "http://" + browserName(f.cfg.Network, owner) + ":" + instancePort, nil
}

// Provision ensures a running instance for eventID and returns its address.
// Browser readiness warms asynchronously behind debounce. Idempotent: an
// already-running instance returns its address without a second create, while
// a stopped instance must restart successfully. Blocks-and-waits (bounded by
// ctx / the activity timeout) when the fleet is at MaxInstances.
func (f *Fleet) Provision(ctx context.Context, eventID uuid.UUID) (string, error) {
	if _, err := f.provision(ctx, discovery.BrowserOwner{EventID: eventID}); err != nil {
		return "", err
	}
	return InstanceAddr(eventID), nil
}

// ProvisionOwned returns an immutable ID instead of a reusable DNS locator.
// A failed start can return the ID with its error for narrowly scoped cleanup.
func (f *Fleet) ProvisionOwned(ctx context.Context, owner discovery.BrowserOwner) (string, error) {
	if err := owner.Validate(); err != nil {
		return "", err
	}
	return f.provision(ctx, owner)
}

// provision releases the shared gate before waiting for a slot. Docker names
// deduplicate one owner; only the gate coordinates different owners.
func (f *Fleet) provision(ctx context.Context, owner discovery.BrowserOwner) (string, error) {
	source, err := f.cfg.CookieSource()
	if err != nil {
		return "", fmt.Errorf("firefoxfleet.Provision: %w", err)
	}
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		var id string
		acquired, err := f.admit(ctx, f.cfg.Network, func() error {
			var err error
			id, err = f.tryProvision(ctx, owner, source)
			return err
		})
		if err != nil || id != "" {
			return id, err
		}
		delay := 100 * time.Millisecond
		if acquired {
			delay = 2 * time.Second // Fleet full, not just another start in flight.
		}
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("firefoxfleet: waiting for admission: %w", ctx.Err())
		case <-time.After(delay):
		}
	}
}

// tryProvision runs under the network gate. Only a verified running owner
// already occupies a slot. An empty ID without error means retry later.
func (f *Fleet) tryProvision(ctx context.Context, owner discovery.BrowserOwner, source string) (string, error) {
	inst, exists, err := f.inspect(ctx, owner, "")
	if err != nil {
		return "", err
	}
	if exists {
		if err := f.checkBrowser(inst); err != nil {
			return "", err
		}
		if inst.Running {
			return inst.ID, nil
		}
	}
	n, err := f.count(ctx)
	if err != nil || n >= f.cfg.MaxInstances {
		return "", err
	}
	if exists {
		return f.start(ctx, inst.ID)
	}
	return f.create(ctx, owner, source)
}

// create reserves the owner's Docker name only after capacity admission.
func (f *Fleet) create(ctx context.Context, owner discovery.BrowserOwner, source string) (string, error) {
	name := browserName(f.cfg.Network, owner)
	conf := &container.Config{
		Image: f.cfg.Image,
		Env:   []string{"TWITTER_HEADLESS=true", readOnlySession},
		Labels: map[string]string{
			labelFleet: "firefox",
			labelEvent: owner.EventID.String(),
			labelScope: f.cfg.Network,
		},
	}
	host := &container.HostConfig{
		// Read the directory so atomic snapshot replacement is visible,
		// but never let an event browser publish its own session.
		Binds: []string{source + ":/config:ro", accountGuardBind},
		// Firefox's user-namespace clone3()/unshare() is blocked by the
		// default seccomp profile (mirrors the compose twitter service).
		SecurityOpt: []string{"seccomp=unconfined"},
		ShmSize:     instanceShmSize,
		Resources:   container.Resources{Memory: f.cfg.InstanceMemLimit},
		// Firefox is a critical child of Go PID 1. If Firefox/Playwright dies,
		// the service exits non-zero and Docker restarts the process unit. The
		// same container keeps its profile and reloads shared cookies; only
		// removal discards the profile. Explicit Release suppresses restart.
		RestartPolicy: container.RestartPolicy{Name: "on-failure"},
		AutoRemove:    false, // Release does stop+rm explicitly (idempotent)
	}
	var aliases []string
	if owner.WorkflowID == "" {
		aliases = []string{InstanceAlias(owner.EventID)}
	} else {
		conf.Labels[labelWorkflow] = owner.WorkflowID
	}
	netcfg := &network.NetworkingConfig{
		EndpointsConfig: map[string]*network.EndpointSettings{
			f.cfg.Network: {Aliases: aliases},
		},
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}
	created, err := f.cli.ContainerCreate(ctx, conf, host, netcfg, nil, name)
	if errdefs.IsConflict(err) {
		// Never adopt a conflicting name blindly. Re-inspect and recount
		// under fresh admission if another creator won.
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("firefoxfleet.Provision: create %s: %w", name, err)
	}
	if created.ID == "" {
		return "", fmt.Errorf("firefoxfleet.Provision: empty container ID")
	}
	return f.start(ctx, created.ID)
}

// start waits for Docker's answer even if the caller cancels in flight.
// Otherwise the next worker could count before this start becomes visible.
func (f *Fleet) start(ctx context.Context, id string) (string, error) {
	if err := ctx.Err(); err != nil {
		return id, err
	}
	startCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := f.cli.ContainerStart(startCtx, id, container.StartOptions{}); err != nil && !errdefs.IsNotModified(err) {
		return id, fmt.Errorf("firefoxfleet.Provision: start %s: %w", id, err)
	}
	return id, ctx.Err()
}

// checkBrowser enforces the reader and resource contract on both lifecycle
// paths. A stale limit blocks reuse, not removal by the verified owner.
// Only operation-owned browsers pin the configured image reference.
func (f *Fleet) checkBrowser(inst instanceRef) error {
	if err := f.checkSession(inst); err != nil {
		return err
	}
	if len(inst.binds) != 2 || !inst.readOnly {
		return fmt.Errorf("firefoxfleet: event browser lacks read-only session or account guard")
	}
	if inst.imageMismatch {
		return fmt.Errorf("firefoxfleet: event browser has a different image")
	}
	if inst.memory != f.cfg.InstanceMemLimit || inst.shmSize != instanceShmSize {
		return fmt.Errorf("firefoxfleet: event browser memory=%d shm=%d, want memory=%d shm=%d bytes",
			inst.memory, inst.shmSize, f.cfg.InstanceMemLimit, instanceShmSize)
	}
	return nil
}

// checkSession proves session ownership for cleanup. A previous release
// used a single writable directory; it remains removable but not reusable.
func (f *Fleet) checkSession(inst instanceRef) error {
	source, err := f.cfg.CookieSource()
	if err != nil {
		return err
	}
	if len(inst.binds) == 1 && inst.binds[0] == source+":/config" {
		return nil
	}
	if len(inst.binds) == 2 && slices.Contains(inst.binds, source+":/config:ro") && slices.Contains(inst.binds, accountGuardBind) {
		return nil
	}
	return fmt.Errorf("firefoxfleet: event browser has a different session mount")
}

// readsSessionOnly rejects ambiguous duplicate settings even if one is true.
func readsSessionOnly(env []string) bool {
	found := false
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		if key == "TWITTER_SESSION_READ_ONLY" {
			if found || entry != readOnlySession {
				return false
			}
			found = true
		}
	}
	return found
}

// instanceRef is the inspected identity and process state of one owned fleet
// container. Provision needs Running to distinguish its no-op idempotent path
// from a prior create-success/start-failure retry.
type instanceRef struct {
	ID            string
	Running       bool
	binds         []string
	readOnly      bool
	imageMismatch bool
	memory        int64
	shmSize       int64
}

// find inspects the scope-qualified container name and verifies its ownership
// labels plus network before any lifecycle mutation. A not-found daemon error
// is (·, false, nil), not an error. A same-named foreign container is an error,
// never something this fleet adopts or removes.
func (f *Fleet) find(ctx context.Context, eventID uuid.UUID) (instanceRef, bool, error) {
	return f.inspect(ctx, discovery.BrowserOwner{EventID: eventID}, "")
}

// inspect proves ownership for either a current name or an immutable listed ID.
// Reapers use IDs so a replacement under the same name cannot inherit a stale deletion decision.
func (f *Fleet) inspect(ctx context.Context, owner discovery.BrowserOwner, id string) (instanceRef, bool, error) {
	name := browserName(f.cfg.Network, owner)
	ref := id
	if ref == "" {
		ref = name
	}
	insp, err := f.cli.ContainerInspect(ctx, ref)
	if err != nil {
		if client.IsErrNotFound(err) {
			return instanceRef{}, false, nil
		}
		return instanceRef{}, false, fmt.Errorf("firefoxfleet.inspect %s: %w", ref, err)
	}
	if insp.ContainerJSONBase == nil || insp.ID == "" || (id != "" && insp.ID != id) || strings.TrimPrefix(insp.Name, "/") != name {
		return instanceRef{}, false, fmt.Errorf("firefoxfleet.inspect %s: container identity mismatch", ref)
	}
	if insp.Config == nil ||
		insp.Config.Labels[labelFleet] != "firefox" ||
		insp.Config.Labels[labelScope] != f.cfg.Network ||
		insp.Config.Labels[labelEvent] != owner.EventID.String() {
		return instanceRef{}, false, fmt.Errorf("firefoxfleet.inspect %s: ownership labels do not match scope %q and event %s", ref, f.cfg.Network, owner.EventID)
	}
	if workflow, labeled := insp.Config.Labels[labelWorkflow]; workflow != owner.WorkflowID || labeled != (owner.WorkflowID != "") {
		return instanceRef{}, false, fmt.Errorf("firefoxfleet.inspect %s: operation mismatch", ref)
	}
	if insp.NetworkSettings == nil || insp.NetworkSettings.Networks[f.cfg.Network] == nil {
		return instanceRef{}, false, fmt.Errorf("firefoxfleet.inspect %s: container is not attached to scope network %q", ref, f.cfg.Network)
	}
	inst := instanceRef{
		ID:            insp.ID,
		Running:       insp.State != nil && insp.State.Running,
		readOnly:      readsSessionOnly(insp.Config.Env),
		imageMismatch: owner.WorkflowID != "" && insp.Config.Image != f.cfg.Image,
	}
	// Provision uses only Binds. Do not accept a second mount mechanism
	// that could shadow either directory or its contents.
	if host := insp.HostConfig; host != nil && len(host.Mounts) == 0 && len(host.VolumesFrom) == 0 && len(host.Tmpfs) == 0 {
		inst.binds = host.Binds
		inst.memory = host.Memory
		inst.shmSize = host.ShmSize
	}
	return inst, true, nil
}

// listFilters selects only fleet containers owned by this Compose network.
func (f *Fleet) listFilters() filters.Args {
	return filters.NewArgs(
		filters.Arg("label", labelFleet+"=firefox"),
		filters.Arg("label", labelScope+"="+f.cfg.Network),
		filters.Arg("network", f.cfg.Network),
	)
}

// count returns the number of live fleet containers (by label), the cap
// source of truth — robust across worker restarts (no in-process counter
// to desync from reality).
func (f *Fleet) count(ctx context.Context) (int, error) {
	// Running-only (default All:false): a stopped/exited orphan holds no
	// browser + no real slot, so it must NOT count against the cap. The reaper
	// (ListInstances/ReapOrphans) sweeps stopped orphans by label. audit P0-5.
	list, err := f.cli.ContainerList(ctx, container.ListOptions{
		Filters: f.listFilters(),
	})
	if err != nil {
		return 0, fmt.Errorf("firefoxfleet.count: %w", err)
	}
	return len(list), nil
}

// Instance identifies an owned running or stopped container. ID pins a sweep
// to this exact incarnation; Name is a reusable operator-facing locator.
type Instance struct {
	ID         string
	Name       string
	EventID    uuid.UUID
	WorkflowID string
	CreatedAt  time.Time
}

// ListInstances returns every labeled fleet container, running OR stopped
// (All:true — the reaper needs the exited orphans too). Members whose event
// label is missing or unparseable are skipped.
func (f *Fleet) ListInstances(ctx context.Context) ([]Instance, error) {
	list, err := f.cli.ContainerList(ctx, container.ListOptions{
		All:     true,
		Filters: f.listFilters(),
	})
	if err != nil {
		return nil, fmt.Errorf("firefoxfleet.ListInstances: %w", err)
	}
	out := make([]Instance, 0, len(list))
	for _, c := range list {
		if c.Labels[labelScope] != f.cfg.Network {
			continue
		}
		evID, perr := uuid.Parse(c.Labels[labelEvent])
		if perr != nil {
			continue
		}
		name := ""
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		out = append(out, Instance{ID: c.ID, Name: name, EventID: evID, WorkflowID: c.Labels[labelWorkflow], CreatedAt: time.Unix(c.Created, 0)})
	}
	return out, nil
}
