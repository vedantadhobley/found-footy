# observability.md — Go rebuild ledger

**Purpose.** As-shipped state of `internal/observability/` and the
observability substrate — vocabulary enums, structured logging,
Prometheus metrics, the deferred tracing boundary, and the semantic event stream
(shipped).

Cross-refs [`../rebuild-plan.md`](design/rebuild-plan.md) §11 for the
full design intent. Divergences from §11 live in
[`../decisions.md`](decisions.md).

**Update rule.** Any change to emission taxonomy, adapter
instrumentation shape, or metric name updates this doc in the same
commit. Per the [2026-07-07 working rule](decisions.md).

## Four pillars — status

The local, default-off [exact-media observation path](./vision-observations.md)
adds `observation_id` and `observation_reused` to existing candidate vision-phase
logs. Existing LLM request telemetry still measures actual HTTP calls; reused
evaluations have no new `ModelResponse`. Rejections retain original observation
provenance. Protected expired generations use the distinct failure stage/class
`observation/generation_protected`, not model capacity saturation. A missing
bound generation uses `observation/input_corrupted`. No new metric label, NATS
subject or inference-capacity control is introduced.

The deployed [ESPN media integration](./media-discovery.md) reuses
`event_search_measured` with `source=espn`, availability, candidate count and
duration and bounded context/inventory diagnostics, plus adapter stages
`media`/`media_detail`/`media_download`. It introduces no public
event subject, high-cardinality metric label or signed-URL logging.

Plan §11 defines four pillars (logs, metrics, traces, semantic events).
Shipped state:

| Pillar | Status | Location |
|---|---|---|
| Logs | ✓ shipped | `internal/observability/logging/` |
| Metrics | ✓ shipped | `internal/observability/metrics/` |
| Traces | deferred; no package or runtime surface | `AUD-DESIGN-TRACING` in `todo.md` |
| Semantic events | ✓ shipped as separate SQL-audit and NATS-live planes | `internal/infra/event/` |

## The vocabulary substrate

`internal/observability/vocabulary/` is the compile-time contract.
Every `logging.Emit(...)` call takes a `vocabulary.Module` + a
`vocabulary.Action`, both typed strings declared as constants. A
call site using an undeclared value is a compile error, not a
runtime "huh why isn't this indexed."

### Module registry (shipped)

Full list per `vocabulary.go`:

FF-045 removed every zero-caller compatibility constant. The registry now
contains only labels emitted by current code:

- **Workflow:** EventWorkflow, whose stable wire value remains
  `discovery_workflow` for log-query compatibility.
- **Adapters:** InfraPG, InfraNATS, InfraS3, InfraLLM,
  InfraTemporal, InfraAPIFootball, InfraESPN, InfraTwitter, InfraSyndication, and
  InfraFFmpeg.
- **Cross-cutting:** API and Deploy.

### Action registry (shipped)

Actions are per-family. `vocabulary.go` declares cross-cutting actions
(startup, shutdown, config_loaded, healthz_ok, etc.). Per-adapter
actions live in `actions_infra_<name>.go` — one file per adapter,
one const block per family — one `actions_infra_<name>.go` per adapter
module (the Adapters list above; source of truth is `vocabulary.go`).

Each family's actions register via `registerActions(...)` in an
`init()` so `IsKnownAction` catches strays that slip through the
compile-time enum (e.g. `vocabulary.Action("typo")` synthesized at
a call site).

`actions_workflow.go` owns FF-050's EventWorkflow measurement actions:
`event_lifecycle_measured`, `event_search_measured`,
`event_candidate_measured`, and `event_publish_measured`.
FF-060 download-failure candidate measurements add bounded `failure_stage` and
`failure_class` fields that match the terminal candidate's durable detail.
FF-087 extends vision candidate measurements with the same fields and optional
`failure_timeout_type`. A Temporal-owned timeout reports stage `activity`;
previous-retry evidence is not attributed to that expired attempt.
Postgres schema startup emits `migration_applied` only after a migration
transaction commits, then `schema_verified` after the ledger and required
object manifest match. Any chain, checksum, stamp, or object mismatch emits
`schema_drift` and refuses the command or application startup.

## Log emission (shipped)

`internal/observability/logging/logging.go` shape:

```go
type Field struct { Key string; Value any }

type Emitter interface {
    Emit(ctx context.Context, level Level, module vocabulary.Module,
         action vocabulary.Action, msg string, fields ...Field)
}

func New(cfg config.ObservabilityConfig, m *metrics.Registry) Emitter
```

Backing implementation: `slogEmitter` writes JSON via `log/slog` to
stdout. Promtail on the host scrapes stdout, ships to Loki. Standard
container log discipline.

Temporal workflows use the SDK's replay-aware logger instead of the application
emitter. `internal/workflow/telemetry.go` adds the same typed `module` and
`action` vocabulary to those lines while preserving the SDK's replay
suppression. These workflow lines do not increment the emitter-derived call
metrics.

The [native ESPN reader](./espn.md#instrumentation) adds `infra_espn`,
`espn_reader_state` and `espn_reader_failure`. Acquisition readiness, source
versions and bounded failure/HTTP/protocol status fields are separate from
canonical health/confirmation. Reader state gauges drain on Run exit; updates,
failures and HTTP attempts/durations use bounded dimensions without source IDs,
URLs or tokens as labels. The native worker registers these instruments.
The terminal HTTP revalidation path adds fixed stages `terminal_summary`
and `terminal_roles`; HTTP success alone does not prove fixture completion.

LLM success/request-failure logs include `phase=request`, `admission_wait_ms`,
and `request_ms`; the existing `elapsed_ms` remains request time. An interrupted
local wait emits `llm_chat_failed` with `phase=local_admission` and zero request
time, even when no HTTP call occurred. These are attempt timings, not whole
candidate durations or gateway-specific queue measurements.

`found_footy_llm_admission_wait_seconds{outcome}` measures local waits with only
`acquired` and `canceled` labels. `found_footy_llm_waiting_calls` counts queued
calls; `found_footy_llm_concurrent_calls` counts admitted calls and no longer
includes waiters. `found_footy_llm_call_duration_seconds{kind}` still excludes
local waiting. HTTP time includes remote admission/network/inference; it cannot
separate those components without gateway correlation. No model, event, or
request identifier is added as a metric label.

Control response correlation adds `model_request_id`, `gateway_error_code`,
`http_status` and `retry_after_ms` to request success/failure logs. Success logs
are INFO. Status zero means the SDK did not report an HTTP error status, not a
synthetic successful response code. IDs/codes are bounded ASCII tokens; absent
headers remain unknown, including cancellation before response headers arrive.
Optional `ModelResponse` in vision activity results and `model_response` in
terminal failure detail preserve the join through Temporal. Vision-phase
candidate logs include the model request ID when known. No identifier becomes
a metric label, and no gateway phase duration is inferred from total HTTP time.
The [correlation procedure](./operations.md#ocr-request-correlation) explains
Control's existing queue/backend measurements and their limitations.

FF-050 emits correlated workflow-observed timings for lifecycle, each Twitter
search, candidate observation persistence, download, dense hash, vision,
promotion, terminal persistence, and `event.update` publication. Candidate
lines carry `event_id`, `fixture_id`, `tweet_url`, `search_attempt`,
`recovered`, `phase`, `outcome`, `duration_ms`, and `event_elapsed_ms`.
Publication lines carry the promotion, supersede, placement, or completion
cause. Durations include
Temporal queueing and retries; they are not activity CPU timers. They use
`workflow.Now`, feed logs only, and never affect commands or acceptance. No
event or tweet identifier is a Prometheus label.

FF-051 extends each search line with the configured local `max_age_minutes`,
`stop_reason`, `scrolls`, `initial_articles`, `tweets_parsed`, and
`video_tweets`. FF-061 adds the bounded `result_state` and unavailable-probe
counter. The Twitter HTTP client emits the same result fields plus bounded,
secret-free evidence: final route/title, app-shell/empty/error bits,
SearchTimeline status/failure, and rate-limit headers when present.
On browser responses, `direct_mp4s` counts validated public renditions in
`videos_found`, including partial results. It measures eligibility, not
successful downloads or unique assets. The count exposes no media URL.

Candidate measurements with `phase=download`, `outcome=joined` mean a
tweet joined an in-flight direct transfer, not that it downloaded bytes.
For completed runs, exclude joins that later emit their own download
result (independent fallback). The remainder measures avoided activity
calls, not bytes or CDN requests: an activity may prefilter or retry.
For [attributed files](./decisions/2026-12-26-firefox-shared-media.md),
`download/reused` identifies a new post matched **after** transfer to a
known file, not another transfer or an accepted verdict. An exhausted hash
can still cause an independent attempt. Count unique posts separately from
distinct known media IDs; NULL is unknown, not a common ID.

FF-038's passive-accounting slice (deployed as `62af131`) adds a bounded `timeline` object to
the existing HTTP-client and workflow search measurements. The browser emits
`twitter_timeline_measured` once per scan through its existing diagnostic sink,
including on failed navigation/caller cancellation. It carries scan identity,
timestamps, request/response/finish/failure and 429/5xx counts, explicit
truncation/unmatched events, and up to 64 correlated request records. The
browser and returned snapshots may differ in observation time; join by
`scan_id`, never sum the copies. No IDs become metric labels and no new
Prometheus counter claims these observations are proven upstream quota debits.
See the [accounting decision](./decisions/2026-10-16-twitter-admission-starts-with-passive-accounting.md).

The local browser audit also emits `media_sources` and `media_attachments`.
Each histogram counts the extracted candidates once, not viewport sightings.
Use the last eligible player observation for the same permalink until the
first approved direct file. `blob` is a browser-local handle; `cdn` is an
unverified CDN hint withheld by attachment checks; `url_rejected` failed
rendition validation; `direct` is an approved URL, not a download. A
`root` attachment alone says nothing about the source. The two histograms
are independent, never additive. Unknown page values collapse to `unknown`.
No post IDs, URLs or per-post records enter these diagnostic fields.
`attachment_mp4s` counts candidates upgraded from the completed search
response after the DOM measurements. It is a subset of the client's final
`direct_mp4s`, not an additional candidate or a confirmed download.
The browser and worker also log the same `media` summary. Its `outcomes`
histogram counts each inspected result once per scan, including unresolved
repeats omitted from the response. It separates placeholders and ambiguous
players from missing entries, page errors, ownership exclusions, unsupported
files, direct sources and attachment matches. With attribution enabled,
`shared` distinguishes credited root files from ordinary `matched` files.
`invalid_attribution`, `conflicting_attribution` and `missing_media_id`
separate identity failures from the older `foreign_owner` exclusion.
`preserved_roots` counts results
whose proven player survived a placeholder. `rechecked` counts previously
pending posts encountered; `resolved` is the subset returned with a file.
Neither measures download success. Do not add the browser and worker copies.
`playback_blocked` and `playback_errors` count acknowledged local aborts
and failed abort calls on the guarded search page at summary time. They
count requests, not distinct files, saved bytes, provider denials or quota
debits. They are not added to timeline counts or the worker response.

The [X search adapters](./twitter-api.md) retain the metric families
`found_footy_twitterapi_calls_total{provider,outcome}` and
`found_footy_twitterapi_call_duration_seconds{provider}`. The provider label
(`twitterapi_io` or `socialdata`) is new and not deployed. Live workflow
measurements use the pinned vendor as source. HTTP 410 is terminal
`endpoint_gone`. Adapter logs reuse
InfraTwitter search actions with provider, outcome, status and elapsed time.
EventWorkflow page measurements record page/request/outage counters, deferral
and elapsed duration. These new adapter/page measurements exclude API keys,
queries, cursors and account fingerprints from logs and metric labels.

The incremental collector adds `policy=live_windows`, stable window ordinal,
raw returned-item counts, final reason and enumerated/unresolved window totals
to those existing workflow search measurements. The optional Temporal result
`twitter_acquisition` reports acquisition separately from pipeline placement;
it is not a public API or NATS change. Raw counts precede in-page ID merging.
Reservations, returned counts and list-price estimates are not proven debits;
provider exhaustion is not exhaustive search recall. No event IDs become metric
labels and no new telemetry service is introduced.

FF-091 adds the applied `search_window` object and calculated
`next_allow_seen_stop` to the existing workflow search measurement. The window
contains the absolute timestamp and the permission used for that probe;
`max_age_minutes` is zero for fixed-window requests and retains its relative
value for legacy requests. These are log fields, not metric labels. Durable
next-probe eligibility only advances when its progress checkpoint succeeds.

`found_footy_twitter_calls_total{op,outcome}` uses `rendered`,
`explicit_empty`, `login`, `upstream_error`, or `unknown_timeout` for a
classified search response; transport/decode failures remain `failure` and an
older unclassified successful service remains `success` during rollout. These
are the only allowed search-result labels. Event IDs, queries, player names,
URLs, and failure text remain log/history fields, never Prometheus labels.
Usable states emit `twitter.search`; classified unavailable states emit the
warning-level `twitter.search_failed` action even when the service processed
the request and returned HTTP 200.

EventWorkflow checkpoints `attempts_completed`, `unavailable_attempts`,
`last_search_state`, and `last_search_evidence` in its downstream metadata.
The evidence therefore survives fleet reaping and failed-execution recovery.
`feed_timeout` now means `unknown_timeout` and cannot consume a usable attempt.
The [incident report](./incidents/2026-08-20-twitter-feed-suppression.md)
preserves why this surface exists.

FF-058 adds the typed InfraTwitter `twitter_verify` and
`twitter_verify_failed` actions for the static-service maintenance call. The
standalone Twitter service also emits raw JSON transition actions for
`twitter.cookie_backup_failed`, `twitter.cookie_backup_recovered`,
`twitter.cookie_reload_failed`, and `twitter.cookie_reload_recovered`; these
come from `cmd/twitter` rather than the application emitter and therefore are
not vocabulary constants or call metrics. `/status` retains the corresponding
last attempt, success, and error evidence in memory.

The local [account stop](./decisions/2026-12-22-browser-account-stop.md)
adds a standalone `twitter.account_stopped` audit with a bounded reason and
`persisted` flag. A false flag cannot confirm a shared stop. Browser status
also distinguishes last authentication state from current admission.

The November 21 local follow-up adds `twitter.search_unavailable` and
`twitter.search_recovered` through that same standalone sink. It deduplicates
classified search-health transitions per process and emits bounded result state,
valid timeline status, observation time and outage duration. Successful login
verification cannot emit search recovery. These audits are not a durable shared
availability gate, an installed external alert rule, or a deployed source fix.

FF-059's opt-in raw-login process is outside the shared application emitter. It
writes JSON startup/server errors and exposes the durable operator evidence on
read-only `/status`: capture attempt and success times, auth expiry, cookie
count, fingerprint, last error, and build identity. It never logs or returns
cookie values. Because the process runs only during manual recovery, this
status surface is the primary proof rather than a new always-on metric family.

Typed Field helpers: `String`, `Int`, `Int64`, `Float64`, `Bool`,
`Err`. Callers use these to keep the field map type-safe rather than
building `map[string]any` inline.

**Base fields on every log line** (per plan §11 canonical schema):
`ts`, `level`, `module`, `action`, `msg`, plus (when applicable)
`workflow_id`, `activity_id`, `duration_ms`, and `error` (from
`logging.Err`, holding `err.Error()`).

> **Tracked gap (`AUD-0813-P2-13`):** `logging.Err` emits a single `error` field, not the
> typed `error_class` the plan's schema names — so the `calls_total{error_class}`
> metric label reads a key that's never set and is always empty. Validate the
> metric path before promoting the candidate in [`todo.md`](./todo.md#deferred-decisions-and-validation).

**Divergence from plan §11 log-catalog generator:** Plan §11.3 said
`docs/generated/log-catalog.md` regenerates on every build via
`go generate` — the complete (module, action) matrix as a discoverable
markdown table. **NOT SHIPPED.** No generator, no catalog file.
Tracked as feature-scope candidate `AUD-DESIGN-LOG-CATALOG` in
[`todo.md`](./todo.md#deferred-decisions-and-validation).

## Provider health evidence (local, not deployed)

FF-075's versioned active collector writes internal SQL evidence and exposes
`ActivePollWorkflowOutput.ProviderHealth`: coverage, enforced policy/generation,
affected fixture IDs, correlation, and bounded cause transitions. SDK workflow
logs report transitions; SDK activity logs report failed-attempt persistence
errors. These are Temporal diagnostics, not new vocabulary actions or public
`event_log` records. Existing PG query instruments cover the storage calls.
Reconciliation output counts positive-only, rejected, and stale plans. Dedicated
health metric families remain pending. The [health ledger](./provider-health.md) owns
thresholds, retention, failure semantics, and the old stateless output's scope.

## TestEmitter (shipped)

`internal/observability/logging/testemitter.go` — the test double
used by every adapter's unit test.

```go
type TestEmitter struct { Captured []CapturedEntry }  // + HasAction/Snapshot/Reset helpers
```

Captures all `Emit` calls into a slice for assertion. Every adapter
test constructs one, passes it via the `RegisterMetrics(reg, log)`
constructor, and asserts specific emissions fired (or didn't) as
part of behavior tests.

## Metrics substrate (shipped)

`internal/observability/metrics/metrics.go`:

```go
type Registry struct { *prometheus.Registry }

func New() *Registry
```

Each adapter's `RegisterMetrics(reg *metrics.Registry, log
logging.Emitter) *<Adapter>Instruments` bundles its counters +
histograms + prometheus.Collector for scrape-time gauges + emits a
"metrics_registered" log line.

Instrument bundles currently ship for `pg`, `nats`, `s3`, `llm`, `temporal`,
`apifootball`, `twitter`, `syndication`, `event`, and `ffmpeg`. Their
`instruments.go` files are the metric-name and label authority; this ledger
does not duplicate the full mutable catalog.

The local FF-102 unknown-duration follow-up makes
`found_footy_ffmpeg_ops_total{op="media_fingerprint",outcome}` and its duration
histogram cover the subprocess and subsequent semantic evidence checks,
including failures after ffprobe exits. A failure means the clip safely fell
back to raw MD5; it is not a video-download or validation failure. Production retains the
previous metric behavior until this follow-up deploys.

FF-075 adds
`found_footy_apifootball_fixture_contract_failures_total{reason}`. Its bounded
reason label distinguishes envelope, paging, response, identity, score, event
presence, and exact requested-ID coverage failures. A corresponding
`apifootball_failed` warning carries the same reason without retaining the raw
provider body. Semantic fixture/batch verdicts remain shadow-only in the
ActivePoll workflow result and warning log; durable circuit-state metrics begin
with the enforcement phase.

The shared bootstrap binds each binary's metrics/health socket synchronously
before application work starts (FF-026). A bind error is a startup failure,
not a degraded mode. If the listener fails after startup, bootstrap cancels
the application context, drains registered adapters, and returns a failing
process status. `/metrics` and `/healthz` therefore have the same process
lifecycle as the binary they describe.

## Tracing (deferred)

No adapter consumes a tracing contract, so FF-045 deleted the speculative
no-op package. Real OTLP wiring remains feature-scope candidate
`AUD-DESIGN-TRACING` in
[`todo.md`](./todo.md#deferred-decisions-and-validation); it should begin with a
measured diagnostic need and a concrete interface.

## Semantic event and live-feed planes

The SQL audit plane is the `event_log` table. Typed records live in
`internal/contract/auditlog`; the owning Postgres repository inserts each row
inside the same transaction as its authoritative state transition. The
current kinds are `fixture.activated`, `fixture.completed`,
`fixture.source_access_recovered` (local native recovery),
`football.cutover_applied` (local reviewed batch), `event.detected`,
`event.stable`, and `event.removed`. A failed audit insert rolls back the state
transition, so the Temporal activity retries the complete unit. Duplicate
presence/absence workflow votes do not repeat transition rows.

The local access-recovery audit doubles as the immutable operation receipt:
request hash, exact expected state, revoked/new fence and database recovery
time commit with the clearance. It retains no raw source packet and sends no
public dirty signal itself; normal source-owner recovery drives public changes.

The local [cutover receipt](./operations/football-source-cutover.md#reviewed-identity-and-never-played-preparation)
is global: `football.cutover_applied` has null fixture, event and video-share
references. Its request/manifest hashes, exact token, stable operation UUID,
database time and committed bindings/authorities share the batch transaction.
Migration `20261117_02` adds an operation-unique index and receipt-scope CHECK to
the existing `event_log`, not a new table or column. Retrying the same request
returns the historical receipt and a separate current plan; it never repeats a
transfer or resets later state. Planning emits `FOOTBALL_CUTOVER_PLAN` and a dry-run
marker; apply emits `FOOTBALL_CUTOVER_RESULT`. No NATS message is sent. The
implementation and migration remain local/unapplied; no production audit was
written by this work.

`fixture.completed` records the bounded-retirement evidence: first terminal
observation, completion time, configured grace seconds, current provider
score/event parity, durable surviving-goal parity, and nullable `PEN` decision
state. Parity is nullable for exceptional terminal outcomes. These fields are
for forensic diagnosis; score quality no longer gates completion after grace.

The independent `NatsPublisher` owns the live fan-out plane. It emits the three
environment-scoped topics `fixture.status`, `fixture.update`, and
`event.update` inside the workspace envelope. FF-077 replaces the clock-only
topic with the shared REST/NATS presentation projection; payloads and consumer
recovery rules live in [`api.md`](./api.md). FF-085 broadens the asynchronous
event hint from video-only mutations to every downstream-owned public event
change and records `cause=completion` on the terminal publication.

The former standalone Composer and `found_footy_event_composer_*` metrics were
removed with FF-070 because they allowed a split write. Audit inserts now ride
the ordinary Postgres query tracing, error logging, and transaction metrics.

## Cross-refs

- Plan §11 — [rebuild-plan.md §11](design/rebuild-plan.md#11-observability)
- Vocabulary source — [`internal/observability/vocabulary/vocabulary.go`](../internal/observability/vocabulary/vocabulary.go)
- Emission spec — [logging.md](./logging.md)
- Metric names + labels — populated per adapter (see architecture.md)
- Semantic events and live feed — [api.md](./api.md) and the [orchestration ledger](./orchestration/)
