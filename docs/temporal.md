# temporal.md — Go rebuild ledger

**Purpose.** As-shipped state of the Temporal integration —
`internal/infra/temporal/` adapter shape, `internal/app/worker/`
registration flow, and workflow-level conventions used by whatever
lives in `internal/workflow/`.

Per-workflow specs (retry policies, signal contracts, spawn patterns)
live in the [orchestration ledger](./orchestration/); this doc covers the
substrate.

The deployed [ESPN media integration](./media-discovery.md) adds `SearchESPN` and
`RecordESPNProgress` on the general worker, not another queue or schedule.
`source-neutral-espn-candidates` joins an independent producer for newly enabled
event histories; recorded disabled/old histories retain their command sequence.
Optional source-reference fields omit nil values in historical activity inputs.

The local FF-075 protection adds no schedule or workflow type. Worker bootstrap
injects `pg.ProviderHealthRepo` and one shared `pg.ProviderMutationRepo` into
Monitor/ingest activities; struct registration exposes `CollectProviderHealth`.
The `provider-health-evidence-v1` marker adds collection before reconciliation
for new active-poll histories, including failed fetches.
`provider-mutation-guard-v1` routes new ActivePoll, StagingPoll, and Ingest
histories through atomic guarded commands while old histories retain their
recorded activity inputs and write path. Per-observation/per-fixture database
receipts return the same post-commit effects after activity response loss; no
workflow history is used as the policy store. See the
[provider-health ledger](./provider-health.md) for retry identity, lock ordering,
and storage.

Cross-refs [`../rebuild-plan.md`](design/rebuild-plan.md) §9
(`internal/infra/temporal`) and §5 (workflow specs). Divergences from
either live in [`../decisions.md`](decisions.md).

**Update rule.** Any change to Client/Worker shape, activity-timeout
policies, or workflow-registration conventions updates this doc in
the same commit.

## Adapter shape

`internal/infra/temporal/` follows the standard adapter template:

```
temporal/
├── client.go            Client struct + NewClient + accessors + StartWorkflow + Close
├── worker.go            Worker + NewWorker/NewWorkerForQueue + Start + Stop
├── instruments.go       RegisterMetrics(reg, log) → *Instruments (counters + histograms)
├── doc.go               package docstring
└── client_test.go       unit tests
```

### `Client` (`client.go`)

Wraps the Temporal SDK's `client.Client` behind our type so we can
inject `*Instruments` at construction, own the `Close()` hook, and
expose a `WorkerShutdownTimeout()` accessor the bootstrap uses for
graceful shutdown ordering.

```go
type Client struct {
    client.Client // embedded — SDK methods promoted onto *Client
    // + unexported: ins *Instruments, namespace, taskQueue, workerShutdownTimeout
}

func NewClient(ctx context.Context, cfg config.TemporalConfig, ins *Instruments) (*Client, error)

func (c *Client) Namespace() string
func (c *Client) TaskQueue() string
func (c *Client) WorkerShutdownTimeout() time.Duration

func (c *Client) StartWorkflow(ctx, opts, workflow, args ...) (client.WorkflowRun, error)
func (c *Client) Close()
```

**Divergences from plan §9 temporal spec:**

1. **`NewClient` takes `*Instruments`, not `*slog.Logger`.** Instruments
   carry logger + metrics together. Consistent with
   every other adapter (S2+); the plan's `logger` param would be an
   outlier. **Silent — but retroactively defensible.** Logged in
   [decisions.md 2026-07-07](decisions.md).

2. **Client wraps the SDK type, doesn't return it raw.** Plan wanted
   `NewClient(...) (client.Client, error)`. Shipped returns `*Client`
   with our own methods. **Silent — retroactively defensible.**
   Rationale: allows the WorkerShutdownTimeout accessor for graceful
   shutdown and owns the Close hook with metric emission. Future
   instrumentation can still enter through the same constructor.

### `Worker` (`worker.go`)

```go
type Worker struct {
    // wraps go.temporal.io/sdk/worker.Worker; fields not exported
}

func NewWorker(c *Client, ins *Instruments, options worker.Options) *Worker
func NewWorkerForQueue(c *Client, ins *Instruments, taskQueue string, options worker.Options) *Worker
func (w *Worker) RegisterWorkflow(wf any)
func (w *Worker) RegisterActivity(activity any)
func (w *Worker) Start(ctx context.Context) error
func (w *Worker) Stop()
```

`NewWorker` accepts caller-provided `worker.Options` instead of
hardcoding "sensible defaults" as plan §9 suggested. Rationale: cmd
binaries know what they're running (worker vs api vs twitter);
adapter shouldn't decide their concurrency. **Silent — kept.**

`NewWorker` seeds `Options.WorkerStopTimeout` from
`Client.WorkerShutdownTimeout()` if the caller left it zero — one
place to configure graceful-shutdown drain time.
`NewWorkerForQueue` does the same while sharing the client's namespace and
connection. Lifecycle emissions identify the worker's actual task queue.

### Vision execution lane (FF-037)

Each worker process polls two queues. The configured base queue carries
workflows and general activities at the existing limits. Its derived
`<base>-vision` queue carries only vision activities, on an activity-only
worker capped at that process's existing `LLM_CHAT_CONCURRENCY_CAP`. The shared
contract derives the same name from bootstrap configuration and deterministic
workflow information; no new env or Compose setting is required.

New EventWorkflow histories use `ff-037-vision-task-queue` to route
`ValidateClip` to this lane and disable eager execution. Excess tasks wait
durably before StartToClose begins. Its three-minute execution budget,
one-minute heartbeat, three attempts, and inherited cancellation do not change;
queue-wait and total-activity timeouts remain unset. Control admission still
occurs within execution and can time out. The general worker retains vision
`ValidateClip` registration for histories on the old routing contract. See the
[decision and rollback boundary](./decisions/2026-10-15-vision-capacity-waits-in-temporal.md).

The deployed [FF-114 observation path](./vision-observations.md), enabled for
new production operations with code defaults off,
registers `ObserveClip` only on the capped vision lane and
`ReadClipObservation` only on the general lane. The latter performs no media or
model calls. Durable timers release execution slots while inference is pending;
PostgreSQL owns finite shared attempts and fenced leases. A new version marker
preserves old commands; pinned policy controls new histories.

### TwitterAPI.io page search (FF-109; deployed)

FF-110 keeps retry and normal-cadence waits in the same durable timer path.
After a bounded unavailable-page burst, activities clear incomplete pagination
so the next cadence starts fresh Latest. This adds no workflow command or
version marker; it changes the shared activity/repository state transition.
Saved receipts and cumulative budgets survive both recovery paths. See the
[freshness decision](./decisions/2026-11-22-failed-api-pages-yield-to-fresh-searches.md).

The default-off [API search lane](./twitter-api.md) adds
`StartTwitterAPISearch`, `FetchTwitterAPIPage` and `AckTwitterAPIPage` to the
existing discovery activity registration and general queue. It adds no service,
queue, schedule or workflow type. The `ff-109-twitterapi-page-search` version
branch preserves browser commands for old EventWorkflow histories.
Each fetch has one activity attempt and at most one explicit HTTP client call;
this is not an exactly-once network-delivery or billing guarantee.
Postgres commits strict reservation before sending and stores a successful
page's sanitized receipt before the activity returns.
Candidate ownership precedes acknowledgement. Quota/backoff waits use workflow
timers, while pinned budgets, deadline and owner/revision CAS survive recovery.

`ff-109-replay-search-source-v1` separately gates a source-verified recovery read
for new histories. The optional replay input and recovered source must agree
before source/candidate work. Old histories omit the new recovery input/result
field and preserve their commands. No key enters history; no activity, workflow
type or queue is added for the scoped override. See the
[replay source decision](./decisions/2026-11-23-replays-pin-search-source.md).

The locally tested `ff-114-twitter-native-video-query-v1` marker selects
`filter:native_video` for fresh API operations. DefaultVersion retains legacy
query inputs. New replacement executions preserve the exact recovered v1/v2
query rather than rewriting paid pagination state. Browser histories are
unchanged. No activity, queue, schedule or schema is added; deployment is pending.
After native histories exist, rollback must retain this marker and saved-query
handling. See the [query decision](./decisions/2026-11-30-api-searches-native-video.md).

## Registration flow (as-shipped in worker binary)

The local [native feed owner](./orchestration/football-feed.md) is selected through
`FOOTBALL_PROVIDER=espn`; the default remains `api-football`. General workers
also register `FootballFeedWorkflow` and its compact reconcile/discovery
activities; an activity-only `<base>-espn-reader` worker registers
`ReadFootballFeed`, capped by `ESPN_READER_CONCURRENCY`. It shares the concurrent
startup/drain lifecycle below. Reader closers run only after workers drain.
Changing source transfers no existing fixture authority.
The native composition registers `FootballIngestWorkflow`,
`FootballFeedWatchdogWorkflow` and `FootballScheduleRefreshWorkflow` plus their
native activities. Explicit seed/season configuration is required. These are
separate workflow names/payloads, not branches in old ingest/poll histories;
native schedules initially install paused. Detached owner assurance permits restart of
a closed owner and treats an already-running fixture/epoch ID as success.
Before any poller starts, database ownership/allocation and opposite-source
schedule/workflow prerequisites must pass read-only inspection. Paused schedules
with buffered actions still block. Latest-run descriptions follow continued/
retried executions; visibility inspection includes manual workflows. All old
replicas must stop/drain operationally: this is not distributed exclusion.
See [source cutover](./operations/football-source-cutover.md) for paused installation,
separate enablement and the remaining live/consumer/mapping gates.

`internal/app/worker/worker.go`:

```go
// 1. Adapter construction (in bootstrap Run's closure).
tempIns := temporal.RegisterMetrics(deps.Metrics, deps.Log)
tempClient, err := temporal.NewClient(ctx, deps.Cfg.Temporal, tempIns)
deps.RegisterCloser("temporal-client", func(_ context.Context) error {
    tempClient.Close(); return nil
})

// 2. General worker construction (existing configured caps).
w := temporal.NewWorker(tempClient, tempIns, worker.Options{})
// The same process also creates an activity-only visionWorker on
// discovery.VisionTaskQueue(tempClient.TaskQueue()), capped at the chat cap.

// 3. Workflow + activity registration — BEFORE Start. Each Activities
//    struct's exported methods become
//    individually-dispatchable activities). Construction of each *Activities
//    with its real deps is in the orchestration ledger's wire-up.
registerLegacyFootball(w, deps.Cfg, pool, afClient, spawner) // no registrations in ESPN mode
w.RegisterWorkflow(ffwf.TwitterMaintenanceWorkflow)
w.RegisterWorkflow(ffwf.EventWorkflow)
w.RegisterWorkflow(ffwf.VideoWorkflow)
w.RegisterActivity(discoveryActs)  // *discovery.Activities
w.RegisterActivity(videoActs)      // *video.Activities
w.RegisterActivity(visionActs.ValidateClip) // legacy base-queue histories
w.RegisterActivity(visionActs.ReadClipObservation) // default-off joins
visionWorker.RegisterActivity(visionActs.ValidateClip)
visionWorker.RegisterActivity(visionActs.ObserveClip) // default-off owners
w.RegisterActivity(persistActs)    // *video.PersistActivities
w.RegisterActivity(fleetActs)      // *fleet.Activities
w.RegisterActivity(livefeedActs)   // *livefeed.Activities
w.RegisterActivity(twitterMaintenanceActs) // *twittermaintenance.Activities

// 4. Source-specific reader lane, then read-only cutover prerequisites and
// selected schedules, all BEFORE polling. The database gate already passed
// immediately after migration verification at the start of Run.
readerWorker, err := newFootballFeedWorker(deps, tempClient, tempIns, pool, w, spawner)
if err != nil { return err }
if err := verifyFootballSourceCutover(ctx, tempClient, deps.Cfg.Football.EffectiveProvider()); err != nil { return err }
if err := ensureSelectedFootballSchedules(ctx, tempClient, deps); err != nil { return err }
if err := ensureTwitterMaintenanceSchedule(ctx, tempClient, deps); err != nil { return err }
pollers := []temporalWorker{visionWorker}
if readerWorker != nil { pollers = append(pollers, readerWorker) }
pollers = append(pollers, w)
if err := startWorkers(ctx, pollers...); err != nil { return err }

// 5. Register closer LAST — LIFO drain runs it FIRST at shutdown.
deps.RegisterCloser("temporal-worker", func(_ context.Context) error {
    stopWorkers(pollers...); return nil
})
```

**Load-bearing invariants:**

- **Register before Start.** The SDK's reflection walk runs on
  `Start`; anything registered after is silently ignored.
- **One source before polling.** The native worker registers neither legacy
  source coordinators nor their writers. Database/Temporal cutover checks precede
  every poller; initially paused native schedules require separate enablement.
- **Worker closer registered LAST.** The bootstrap's Closer registry
  drains LIFO, so worker.Stop() runs before pg pool.Close() and
  before NATS drain — activities in flight can still use their
  downstream adapters while completing.
- **`WorkerShutdownTimeout` from Client, not baked in.** Env-driven so
  ops can tune drain time without a rebuild.
- **Independent lanes, shared drain.** Start vision before general polling;
  partial failure stops already-started workers. Stop both concurrently before
  dependencies close, rather than multiplying the Compose grace window.

## Workflow-level conventions

Not codified as helper functions yet; observed patterns:

**Determinism rules** — from `internal/workflow/ingest.go` docstring:
- Never call `time.Now()` — use `workflow.Now(ctx)`
- Never `fmt.Println` / `log.Print` — use `workflow.GetLogger(ctx)`
- Never spawn goroutines directly — use `workflow.Go`
- Never read env / files / random — all I/O in activities

**Activity dispatch by string name.** Workflows call
`workflow.ExecuteActivity(ctx, "ActivityName", input)` with the
activity's method name as a string. Tradeoff: no compile-time check
on the string, but workflow tests can `env.OnActivity("Name", ...)`
without depending on the activities package. Used across all the
ingest activities (and the monitor/discovery/video/vision/persist sets).

**Default activity options in each workflow.** No adapter-level
`DefaultRetryPolicy()` helper (plan §9 called for one; not shipped).
Each workflow defines its own `workflow.ActivityOptions` block with
timeout + retry policy inline — visible at the call site, easier to
audit. Divergence from plan; logged in
[decisions.md 2026-07-07](decisions.md).

`ValidateClip` has one error-level exception to the inline numeric retry
policy: the activity returns a non-retryable `vision_llm_permanent`
ApplicationError for invalid JSON/request/auth/model failures. Temporal stops
after the first attempt. Rate-limit, capacity, unavailable, and other transient
failures retain EventWorkflow's three-attempt policy (FF-012).

FF-087 adds bounded details to both that permanent error and retryable
`vision_failure` errors. New histories persist the final detail, or an
`activity/timeout` fallback with the server's timeout subtype. A timeout's
previous application-error cause never overrides its final classification.
The `ff-087-vision-failure-detail` marker preserves historical terminal payloads;
activity timeouts, retry counts, and registration names are unchanged. See the
[failure-detail decision](./decisions/2026-09-08-vision-failures-retain-stage-and-timeout-kind.md).

FF-073 versions staging cleanup with `ff-073-fleet-reaper`. New histories run
the sweep after a failed vendor poll and allow at most three 60s attempts within
a 3min total deadline; old histories retain one attempt and the earlier return.
Activity names, payloads, schedules, and EventWorkflow commands do not change.
Joined Docker failures now reach activity retry; final exhaustion remains in
the staging result's errors. See the [monitor ledger](./orchestration/monitor.md#stagingpollworkflow--as-shipped).

## Testing shape

Client-level unit tests exercise startup guards and bounded connection failure.
Worker tests cover explicit queue identity, inherited stop budgets, and lifecycle
logs. `internal/app/worker/vision_queue_integration_test.go` runs a disposable
`temporalio/temporal:1.5.1` CLI development server capped at 512 MiB with a
384 MiB Go heap limit. It proves real capped polling, general-lane progress,
queued cancellation, execution-budget isolation, and poller replacement. It
never uses a durable application Temporal service and skips under `-short`.

Workflow-level: `testsuite.WorkflowTestSuite` via testify mock —
see [orchestration testing](./orchestration/testing.md#testing-shape)
for the ingest pattern.

## Schedule registration

**IngestWorkflow** — daily 00:05 UTC. Wired in `internal/app/worker/worker.go`
via `ensureIngestSchedule` (O1e/b). Pattern:

```go
_, err := tempClient.ScheduleClient().Create(ctx, client.ScheduleOptions{
    ID: "ingest-scheduled-daily",
    Spec: client.ScheduleSpec{
        CronExpressions: []string{"5 0 * * *"},
    },
    Action: &client.ScheduleWorkflowAction{
        ID:        "ingest-scheduled",
        Workflow:  ffwf.IngestWorkflow,
        TaskQueue: tempClient.TaskQueue(),
        Args:      []any{ffwf.IngestWorkflowInput{FetchFuture: true}},
    },
    Overlap: enums.SCHEDULE_OVERLAP_POLICY_SKIP,
})
if errors.Is(err, sdktemporal.ErrScheduleAlreadyRunning) {
    // Expected on re-startup; treat as success.
}
```

Load-bearing details:
- **Idempotent by design.** ErrScheduleAlreadyRunning is caught +
  logged as `temporal_schedule_already_exists` (not an error). Every
  worker restart hits this after the first successful create.
- **Doesn't overwrite manual updates — but also doesn't propagate CODE
  changes.** Create-only means a changed cron / arg / overlap in this file is
  **silently ignored on redeploy** until the schedule is manually deleted +
  recreated. Python's `setup_schedules()` UPDATEd every startup specifically to
  avoid this (a stale 25s timeout that persisted); reintroduced here — tracked
  as [`FF-009`](./todo.md#confirmed-and-mitigated-backlog). (Upside: an operator's manual
  `temporal schedule update` survives a redeploy.)
- **History policy is not schedule state.** Ingest reads
  `PUBLIC_HISTORY_COMPLETED_FIXTURE_DATES` through `GetIngestConfig` at
  execution time. Existing serialized schedule input may still carry the
  removed `RetentionDays` field; the Go payload decoder ignores it.
- **Overlap = SKIP.** If a prior IngestWorkflow run is still
  executing (unusual — ingest is fast, but a Postgres stall could
  cause it), skip the next scheduled run rather than double-firing.

**Four schedules ship** — all via this same idempotent `Create` pattern in
`internal/app/worker/worker.go` (`ensureIngestSchedule` / `ensureActivePollSchedule` /
`ensureStagingPollSchedule` / `ensureTwitterMaintenanceSchedule`):

| Schedule ID | Spec | Workflow |
|---|---|---|
| `ingest-scheduled-daily` | cron `5 0 * * *` (00:05 UTC) | IngestWorkflow (`FetchFuture:true`; history policy loaded at execution) |
| `active-poll-scheduled` | IntervalSpec `Every: WORKFLOWS_ACTIVE_FIXTURE_POLL_INTERVAL` (30s) | ActivePollWorkflow |
| `staging-poll-scheduled` | cron `WORKFLOWS_STAGING_POLL_CRON` (`*/15 * * * *`) | StagingPollWorkflow |
| `twitter-maintenance-scheduled` | cron `WORKFLOWS_TWITTER_MAINTENANCE_CRON` (`17 */6 * * *`) | TwitterMaintenanceWorkflow |

TwitterMaintenanceWorkflow targets the static Twitter service. It forces a
live auth verification and cookie sync, then runs the minimum-evidence search
DOM canary with one activity attempt. It does not provision an event browser.

EventWorkflow is **spawned** by client `StartWorkflow`, not scheduled. New
executions run candidate download and hashing as direct activities around an
EventWorkflow-owned exact-MD5 claim. VideoWorkflow remains registered because
pre-FF-022 histories still contain child-workflow commands. EventWorkflow uses
`ff-066-atomic-clip-placement` version 1 to replace independent accepted-path
promotion, popularity, supersession, candidate-outcome, and rank commands with
one placement activity. Default-version histories retain the former command
sequence, so every compatibility activity remains registered. EventWorkflow uses
its deterministic ID with
`ALLOW_DUPLICATE_FAILED_ONLY`, so running and successful executions remain
singletons while failed, timed-out, canceled, or terminated executions can
resume from Postgres checkpoints. Its client start RPC is bounded, but the
workflow has no arbitrary outer execution timeout; the finite search loop and
per-operation timeouts own the runtime bound. Duplicate starts describe the
current run for FF-025: only two observations proving unchanged history and
state-transition counters for a derived 30-minute-or-greater quiet window may
terminate that exact run. Activity heartbeats reset the window, and all
uncertainty fails closed. The replacement then uses the same failed-only ID;
no recovery path force-completes Postgres state. See
[orchestration ledger](./orchestration/).

**Adapter surface:** `Client.ScheduleClient() client.ScheduleClient` —
passthrough to the SDK's ScheduleClient. Not per-op instrumented; schedule ops
are rare.

## Cross-refs

- Plan §9 temporal spec — [rebuild-plan.md § internal/infra/temporal](design/rebuild-plan.md#internalinfratemporal)
- Plan §5 workflow specs — [rebuild-plan.md §5](design/rebuild-plan.md#5-orchestration-layer--temporal-workflows-and-activities)
- Shipped workflow specs — [orchestration ledger](./orchestration/)
- Adapter template — [architecture.md § Adapters](./architecture.md#adapters--as-shipped-template)
