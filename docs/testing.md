# testing.md — Go rebuild ledger

**Purpose.** As-shipped testing surface — which tiers exist, how each package's
tests are structured, and how to run them. Counts are derived from the tree,
not copied into this ledger.

Cross-refs [`../rebuild-plan.md`](design/rebuild-plan.md) §12 for the
full testing intent. Divergences from §12 live in
[`../decisions.md`](decisions.md).

**Update rule.** Every commit that adds a package/adapter/workflow
updates this doc if it introduces a new test tier or pattern.

## Test tiers

The [explicit route tests](./decisions/2026-12-22-discovery-route.md) use
synthetic workflow inputs, local HTTP servers and disposable PostgreSQL.
Check first-binding races, failed-run recovery, disabled X with independent
ESPN and candidate processing, replay suppression and dedicated-target
transport failure. The SDK history prefixes below cover legacy ordering,
not a full live-account acceptance test.

[Native pipeline regression](../internal/workflow/event_espn_pipeline_test.go)
checks both an unavailable legacy X search and an explicit disabled route
with fleet cleanup enabled. The latter must run no X or alias activity.
The Temporal test uses mocked activities: accepted clips reach placement
and publication before completion, and rejections persist before completion.
It does not exercise the live CDN, model, NATS or frontend.

[Browser ownership tests](./decisions/2026-12-22-browser-search-ownership.md)
exercise provisional handoff, cancellation during acquisition, refusal,
release while ESPN and downloads continue, and recovery after search ends.
Recovery preserves the distinction between a refused or exhausted search
and a successful search that found no candidates.
Disposable PostgreSQL tests fence stale writes. A simulated Docker API
checks operation identity and replacement safety without starting Firefox.

[Account-stop tests](./decisions/2026-12-22-browser-account-stop.md)
use one temporary permit and isolated synthetic snapshots. They cover
late refusals after 5xx, main-frame login redirects, foreign-domain
snapshots, guarded reload health, preserved candidates, restart, maintenance,
recovery, read-only event mounts and concurrent operator/static writers.

The default-off incremental Twitter collector extends the same pure contract,
activity, workflow, configuration and disposable-PostgreSQL tiers. Regressions
cover exact Unix bounds, head priority, missed ticks, shared finite budgets,
catch-up pagination, receipt-before-expiry, owner replacement, explicit disabled
policy and natural/operator separation. Workflow cases require candidate launch
and ownership before the next page, skip already-owned IDs and restore a saved
paid page without another request. No billable/provider or model calls are part
of these tests; offline success is not measured live recall or invoice savings.

`event_twitter_live_replay_test.go` also runs the real SDK WorkflowReplayer on
sanitized retained browser, v1 API and fixed-cadence v2 prefixes through the
first search/page command. These verify old source selection and recovery command order; they
are not full-operation replays. Fixtures exclude media/model responses and
credentials, anonymize public event identity, and replace the private account
fingerprint with a fixed test scope.

The optional minute-schedule extension adds strict spaced-CSV and binary-scope
tests, exact irregular window/timer geometry, independent retry cooldown, slice
ownership, legacy JSON, pinned configuration changes and paid-cursor takeover.
Focused real PostgreSQL, short/race tests, SDK prefix replay, vet and the worker
build pass locally; no production enablement or measured savings is implied.

The [guarded final-window decision](./decisions/2026-12-03-guard-final-twitter-window.md)
adds cases for first-reservation range selection, incomplete earlier windows,
saved policy compatibility, cursor stability and replacement-owner recovery.

The default-off [exact-media OCR-reuse slice](./vision-observations.md)
uses existing unit/activity/workflow and disposable-PostgreSQL tiers. It tests
exact request/media identity, strict complete responses, independent verdicts,
concurrent fenced ownership, shared retry budgets, protected expiry, terminal
reference release, replacement recovery and legacy/default-off commands.
Model, provider and production calls are excluded. Schema changes require the
complete integration suite, not only short tests.
The migration-prefix fixture removes its full later ledger suffix, so adding a
new migration cannot create an artificial gap. Uncertain Twitter-request
recovery asserts the existing one-second retry, independent of account pacing;
the corresponding runtime policy is unchanged.

The optional `live`-tagged `TestLiveVisionObservationReuse` uses the existing
PostgreSQL/Temporal test harness, real ffmpeg and one retained clip. It requires
`FF_VISION_REUSE_LIVE=1` plus explicit local-media/gateway inputs, otherwise it
skips; its client permits at most one inference. The
[bounded acceptance result](./vision-observations.md#november-25-isolated-public-gateway-acceptance)
separates real inference/reuse proof from automatic Control revision tracking,
now deferred under the [fixed-12B policy](./decisions/2026-11-29-ocr-reuse-assumes-fixed-12b.md).
Policy regressions verify a manual epoch can qualify the unchanged 12B path
and that changing it changes the contract without a live gateway call.
It is not part of normal gates and never loads production configuration.

The [native fixture-freshness regressions](./decisions/2026-11-24-native-fixture-freshness-follows-published-inventory.md)
reuse disposable PostgreSQL and existing workflow/activity fakes. They cover
early-owned rediscovery, distant/deferred inventory, complete controller bounds,
live leases, prior play, concurrent live commits, acquired-header ordering,
resumption, terminal grace and protected metadata. No new tier or live provider
probe is required.

The [media source tests](./media-discovery.md#validation-and-rollout)
extend the existing HTTP, workflow and real-PostgreSQL tiers. They cover old
payload compatibility, restricted/forged media, repeat polls, native identity,
joined producers during X failure, and source-independent retry-only replay.
No live provider, production data or inference call is required by normal gates.

The [TwitterAPI.io implementation](./twitter-api.md) uses these same tiers;
production is enabled, while code/template defaults remain off. Offline HTTP/activity tests cover explicit
Latest pagination, bounded failures, cancellation, Retry-After and secret-free
telemetry. Disposable PostgreSQL tests cover shared-account pacing, monotonic
cooldowns, migration verification, strict request reservations, owner/revision
CAS, durable receipts and uncertain-send recovery. Workflow tests cover paid
receipt recovery, candidate ownership before acknowledgement, within-burst
cursor retries, fresh-head recovery after burst exhaustion, timer-based quota
waits and the retained browser replay branch. FF-110 regressions cover known
failures, same-owner uncertain sends, replacement-run recovery, pending-receipt
preservation, unchanged cumulative bounds, cancellation and finite exhaustion.
API candidate workflow regressions also require normal hashing, vision, atomic
placement and publication; rejected vision never reaches placement.
Scoped replay regressions repeat those verified/rejected pipeline checks with
global API admission off. They also cover prepared/input source agreement,
dropped or forged choices, old-marker payload shape, CLI argument rejection
before dependencies, Firefox suppression, and real-PG partial/completed retries
without resetting receipts, counters, candidate outcomes or sibling sources.
Paid-pacing regressions require 100 ms admission to leave one-/two-second
failure backoff unchanged, preserve stored policy/counters, cap exponential
growth and retain committed receipts. Config tests accept the explicit paid
interval while preserving trial defaults. The existing real-PG gate/activity
tests retain shared cooldown, owner fencing and exact receipt recovery.

Normal tests use no provider key, live TwitterAPI.io request or production data;
they do not prove real-source cursor recovery or media-download acceptance.
The separately approved [bounded live run](./operations/twitterapi-acceptance-2026-11-22.md)
records actual cursor retry and permitted media bytes, without OCR or placement.

The `live`-tagged `TestMediaLiveAcceptance` requires explicit fixture/country
environment and optionally one exact clip/match/play tuple. The separately
enabled `TestMediaLiveWrongPlay` verifies the retained Valiente 53′/55′ mismatch
using detail metadata without CDN bytes. Run the compiled test binary in a
disposable worker-runtime image for real ffprobe/frame decoding, without any
production mounts or inference. Normal gates never fetch provider/media URLs;
the [first acceptance record](./operations/espn-media-acceptance-2026-11-22.md)
separates actual bytes from mocked transport tests and production enablement.
Workflow regressions also require hashing, vision and normal atomic placement/
publication for ESPN; a rejected vision result cannot be promoted.

| Tier | Location | Boundary |
|---|---|---|
| Pure domain and activity tests | `internal/domain`, `internal/activity`, `internal/config`, `internal/observability` | Table tests and in-memory fakes; no external services. |
| HTTP/service tests | `internal/api`, `internal/twitter`, HTTP-backed infra adapters | `httptest` and injected browser/service interfaces. |
| Workflow tests | `internal/workflow` | Temporal `testsuite.WorkflowTestSuite` with named activity mocks. |
| Adapter integration | `internal/infra` | Real Postgres, S3-compatible storage, NATS, and Temporal through testcontainers where required. |
| Scenario corpus | `test/scenarios` | YAML-driven fixture lifecycles against real workflow/activity code and test Postgres. |
| Configuration contract | `internal/config/contract_test.go` | Derives each binary's env ownership from Go tags and checks `.env.example`, both Compose files, environment routing, and cookie-directory mounts. |
| Release contract | `test/release_contract_test.go` | Parses production Compose without Docker operations and requires immutable identity propagation plus the stack-wide ffmpeg CPU budget. |
| Tooling contract | `test/tooling_contract_test.go` | Requires pinned Go, linter, Air and secret-scanner versions, intended commit/push targets, scanner isolation and Git-visible Go-module scope. |

The [source-security ledger](./security.md) owns the pinned secret-scanner,
staged/outgoing gates and real offline `make test-secrets` acceptance suite.

The opt-in [FF-038 research probes](../scripts/probe_twitter_admission/README.md)
use a private disposable Temporal 1.24 stack and network-isolated real Firefox.
They verify Signal/receipt recovery and the routing seam, not a shipped
scheduler. Normal short tests run synthetic rendered-then-429/503 regressions
and a test-only admission model with an injected clock. The model covers finite
reservations, response ordering, cooldown/probe recovery and uncertain sends;
it does not choose scarce-request fairness or run an admission controller.

FF-038 passive-accounting tests in `internal/twitter/search_accounting_test.go`
pin physical request identity rather than URL, out-of-order responses,
failure after response headers, unknown/zero quota values, unfinished and
unmatched events, bounded records with continued totals, concurrent snapshots,
and diagnostics after canceled-caller navigation failure. Browser fakes expose
only passive event/getter methods; unexpected routing or response-body I/O
panics. Contract/client tests cover additive wire compatibility and forwarding.
The partial-scan regressions now require retained candidates with unavailable
classification, including failure followed by a later successful response.
Per-page lifecycle tests cover cancellation during navigation/extraction and
normal cleanup without closing unrelated pages. The opt-in real-Firefox fixture
uses the production wrapper against container-local HTTP fixtures to verify
both cancellation paths and concurrent-page isolation. Workflow regressions preserve
partial candidates before outage exhaustion, retain single processing on a
later scan, prevent progress after observation failure, and pin the legacy
version branch. Client tests require applied-window echoes for candidate-bearing
partial responses. A focused benchmark measures local
bookkeeping only, not driver setup, network, JSON logging or live-search latency.

For a live inventory, use `rg -n '^func Test' --glob '*_test.go' internal test`
and `rg --files test/scenarios -g '*.yaml'`.

## Tier 1 — pure Go unit tests

The [normalized football observation contract](./football-observations.md) has
offline tests under `internal/domain/football`: typed source ownership,
complete/partial/unavailable inventories, nullable zero values, source occurrence
comparison, actor ambiguity and independent search/clock inputs. Retained-case
targets use hand-authored sporting facts; shootout and unobserved refinement/ET
cases are labeled synthetic. No private payload mount, HTTP, inference,
canonical writes or live provider is needed.

`internal/infra/espn` separately tests the pure native rich-document decoder:
explicit roles/orientation, own-goal beneficiaries, provisional/review-deleted
lifecycle, false scoring flags on missed penalties, literal added-time clocks,
unknown periods, partial/unavailable inventory, reference ambiguity and bounded
malformed input. Fixtures are minimized hand-authored JSON, not copied private
exports. Synthetic extra-time/shootout tests are not claims of native coverage.
An opt-in `ESPN_RETAINED_ROOT` test reads campaign reports from a read-only mount;
normal gates skip it and require no private data. These decoder tests do not
fetch ESPN or mutate production. See the
[decoder ledger](./football-observations.md#native-espn-decoder).

Explicit-stage tests pin the narrow season-title grammar, UCL/MLS rich and
schedule/refresh propagation, malformed optional title tolerance, and safe
omission for generic seasons, mismatched years/league aliases and stale groups.
Fixture tests preserve acquired stage text through later live omissions; public
tests pin the unchanged round/label/kind across snapshot, search and targeted
reads. These tests use no live provider, model or production resource. The
[stage acquisition](./decisions/2026-11-24-native-stage-labels-use-explicit-season-titles.md)
passed focused short race suites on the clean release source; its
[worker rollout](./operations/espn-stage-label-rollout-2026-11-24.md)
also verified natural live projection, not a completed-history backfill.

Native reader tests use actual localhost HTTP/WebSocket peers, not public
subscriptions: C/S ordering/SID correlation, H/R/P/I continuity, replay-end versus
readiness, control-only quiet state, absolute catch-up bounds, duplicates, gaps,
CDN replacement/fetch suppression, malformed documents, access refusal,
Retry-After, cancellation and sink failure. Patch tests preserve integer
precision and atomicity through compression/copy/move/test and bounded growth.
Reader instrumentation verifies secret-free logs and drained gauges without
high-cardinality metric labels. These are not live-source or canonical-write
acceptance; see the [reader ledger](./espn.md).

Terminal revalidation tests use an isolated HTTP transport with reordered
actors, cross-match/host/team conflicts, invalid clocks, refusal, rate-limit
and request-budget controls. Activity tests check the two grace clocks and
parking. Disposable Postgres exercises the real lease, trust, receipt and
completion path, including missing or changed scores, missing optional final
clock, changed or unsettled events and pending downstream work. Success must
preserve the final timestamp and produce no discovery or cleanup requests.
The [archive-recovery cases](./decisions/2026-12-23-archive-final-recovery.md)
cover opposite-side own goals, dismissal attribution, stable identity and
relative order, stale admission, first projection, early retry rejection,
post-grace completion and read-time recency.

Optional competition enrichment tests use the verified core league shape behind
the same strict localhost transport. They cover exact route/ID binding, actual
absence versus malformed/failed data, redirect/body/time bounds, cancellation,
same-key coalescing, independent keys, cache expiry and the 128-entry cap. Domain
tests preserve old delivery JSON when country is empty. Real-Postgres tests pin
partial schedule preservation and country-only fills without lifecycle/result/
reader changes; public tests cover country across snapshots, targeted fixtures
and search, plus structural invalidation. This follow-up is deployed in
`c1794f5f`; real-source acquisition and the bounded data repair are recorded
separately in the [operation record](./operations/espn-resume-preparation-2026-11-20.md#metadata-data-repair).

Local FF-113 real-Postgres regressions extend that coverage to country/round
blank-fill on early-owned staging beyond 24 hours, leased active, completed and
native-unowned fixtures. Both public schedule entry points are exercised against
current/reference/authority/parent fences, independent partial fills, omitted or
conflicting facts, unknown/mismatched/oversized seasons and idempotent retries.
Complete fixture/source/reference/authority/history snapshots pin unchanged
football and recency state; a same-route case preserves normal route timestamp
maintenance. A row-lock/blocking-PID test proves that a concurrent newer live
projection survives enrichment without a timing sleep. These use the existing
disposable database harness, not production or a new test service. The
[decision](./decisions/2026-11-24-native-metadata-fills-ignore-reader-lifecycle.md)
records the local-only rollout boundary; no schema migration is needed.

Source-storage tests use disposable PostgreSQL to prove reviewed binding
conflicts, authority/claim compare-and-swap, idempotent delivery ordinals,
database-time expiry, old-reader rejection and changed-only normalized revision.
Native-event XOR/current-generation foreign keys and cascade tests are SQL
contract tests, not runtime native-event support. An old-prefix migration case
preserves legacy event keys and media references and repeats migration and
startup verification; see the [source storage ledger](./football-source-storage.md).

Native canonical storage adds real-Postgres entity backfill/concurrent allocation,
immutable source crosswalks, source-fenced generation creation and cached-retry
expiry after a blocking fixture lock. Audit failure rolls back event, generation
allocator and pointer. Shared read/replay tests retain native identity, name-only
actors and null clock; only the discovery input becomes zero/unverified.
Public/independent operator-UI tests retain null minute, while legacy matching
and counter votes reject native rows. See the
[canonical storage ledger](./football-canonical-storage.md).

Public native-event contract tests reuse the in-memory API read ports across
window snapshots, targeted fixtures, search and targeted events. They assert
explicit null minute/actor IDs, preserved names and period, unchanged legacy
JSON numbers, generic confirmation at zero votes and lifecycle independent of
clip count. Unknown event chronology never borrows the fixture scoreboard;
removed targets retain nullable historical context without public membership.
These fast regressions need no database, ESPN, inference or production access;
the [consumer handoff](./design/proposals/espn-consumer-nullability.md) separately
requires BFF/browser validation.

Native fixture-import tests add bounded membership/date/summary HTTP fixtures,
international UTC boundaries and failure-before-write application commands.
Disposable PostgreSQL tests cover concurrent allocation, reviewed old numbers,
orientation conflicts, native staging reschedules, protected live/completed
rows, immutable origin and backfill exclusion. Migration suffix tests preserve
retained event/media identities and never rewind local fixture numbers. These
tests do not wire ingestion or transfer production authority; see the
[import ledger](./football-fixture-import.md).

Native ingestion/controller tests add durable membership monotonicity, explicit
seed provenance, stale-cache preservation, smart UTC lookahead, import/effect
retry recovery and independent slow refresh. Real PostgreSQL tests pin six-hour
never-started deferral, future reschedules, obsolete-kickoff live resumption,
zero-score played-history protection, explicit legacy transfer and route-change
claim fencing. A cross-layer activity/PG test connects native roster, canonical
import and owner assurance while replacing only provider/Temporal I/O. The
additive migration preserves unknown historical route/play evidence. These tests
do not create native schedules or prove production cutover readiness.

Source-selection tests prove malformed unused provider settings are ignored,
ESPN needs no paid key/client, and legacy executors are excluded. Read-only
startup tests cover database allocation/ownership, raw schedule buffer state,
latest-run chains, stale visibility, pagination, malformed/unavailable state and
concurrent paused installation. A capped disposable Temporal test uses real
schedule serialization, operator edits, manual workflow cancellation,
continued-as-new and a paused-but-buffered action; the existing PostgreSQL harness
verifies allocation/authority guards. Native slow-refresh tests also retain
independent Firefox reaping through empty inventories, failures and cancellation.
These tests do not contact ESPN, models or production and do not authorize rollout.

Native incident stability adds pure continuous-window and interruption tests,
plus real-Postgres ordered evidence, hidden withdrawal/return, policy holds,
atomic confirmation/correction/removal, concurrent retries and final lease
checks after blocking event locks. The evidence migration preserves event/media
references across a missing suffix. Legacy provider mutations reject ESPN-owned
or native-origin fixtures before cached receipts. These are local component
tests, not feed-owner, semantic-health or completion acceptance; see the
[reconciliation ledger](./football-reconciliation.md).

Native owner tests add virtual-clock exact deadlines, lost/stale hints, durable
retry waits, cancellation, independent effects, acknowledged terminal publication
and unconditional history bounds. A disposable Temporal/Postgres test composes
the actual owner, reader bridge, canonical transaction and Temporal event
spawner; a fake typed reader and downstream workflow replace provider/video I/O.
It verifies one native generation/checklist, confirmation time and fenced release.
Recovery migration tests retain existing snapshot/cursors and prevent lost-result
reconnects before SQL-owned Retry-After or after access refusal. None uses a live
source or changes production; see the [owner ledger](./orchestration/football-feed.md).

`TestFootballLiveAcceptance` in `internal/app/worker` is a separate, explicit
public-source acceptance. Ordinary tests skip it, including every `-short`
invocation. To opt in, supply `ESPN_ACCEPTANCE_MATCH_ID` for one reviewed source
match and `ESPN_ACCEPTANCE_REPORT` for a fresh private file. Run only this test
with `go test -buildvcs=false -count=1 -timeout 6m -v -run
'^TestFootballLiveAcceptance$' ./internal/app/worker` inside the pinned Go
container, with the Docker socket/host network and a private report-directory
mount. Do not load production dotenv or mount production state.

It refreshes the real header and runs the actual reader, owner, source storage,
canonical reconciliation and Temporal spawner against capped disposable
PostgreSQL/Temporal. Browser operations, publication and the downstream event
workflow are fakes: no Twitter, inference, Garage or production NATS is used.
The five-minute attempt keeps the default uninterrupted sixty-second window
and requires every initially eligible decoded play to dispatch. A changed or
missing baseline fails as inconclusive; one dispatched play cannot stand in for
the whole inventory. The report records inventory completeness and exclusions,
not an independent proof of upstream incident completeness.

Graceful reader-lane replacement must obtain a new claim/session while preserving
authority, occurrence-to-event UUIDs, generations and discovery run IDs. After
another owner safety interval, cancellation must drain the claim. This is not
abrupt-crash failover, peak reader-capacity or new-goal-latency coverage. A terminal
topic is enrolled as active only inside the disposable database and labeled a
historical baseline; it does not change direct-complete historical ingestion
policy. The report path is reserved without overwrite before source requests,
and failures are retained. See the
[bounded acceptance evidence](./design/audits/espn-native-acceptance-2026-11-17.md).

Native fixture lifecycle regressions add explicit final stage independent of
period, generic-break resumption, nullable facts and guarded regressions. Real
PostgreSQL tests cover ordered terminal/resumption episodes, migration suffix
preservation, grace/debt gates, atomic completion/audit and final-fence rollback.
Removed-return tests distinguish a new search cutoff from ordinary gap recovery.
Publication tests cover initial/full invalidation, status-only pauses/clocks,
quiet reads, in-flight state reversal, uncertain-send recovery and terminal drain.
These are local runtime/component tests, not live provider acceptance.

Native-health tests use pure source-ID observations and disposable PostgreSQL.
Pending-goal regressions cover a withdrawal before a score change, revocation
on return, conflicting teams, absent or unrelated plays, and removal before
discovery without starting a search.
They cover preserved causal baselines, partial inventories versus explicit
withdrawals, independent correction/score arrival, gaps/claims, fresh whole-peer
recovery rounds, policy-only generation changes, DB watchdog assessments that
cannot invent deliveries, shadow/enforce differences and migration/corruption
boundaries. Legacy isolation tests cover provenance versus reviewed mappings,
current/expired source authority, cached receipts/no-ops, mixed health rollback,
concurrent assignment and staging selection before HTTP. Provider-neutral
completion cannot overwrite native removal state. These tests do not enable
runtime caps, transfer production ownership or replace bounded live/restart
acceptance; see [native health](./native-football-health.md).

Native mutation-permission tests prove default-off configuration, rejected
shadow-mode enablement, unused-source isolation, direct-composition validation
and ready-only delivery credit. A separate offline PostgreSQL/Temporal scenario
uses the real import/owner/spawner/checklist and media-cleanup repositories with
scripted acquisition and fake object/fleet/publication I/O. It covers running
discovery cancellation, failed deletion without a reclaim receipt, fresh return
and scorer-correction generations, terminal grace blocked by discovery debt,
final publication acknowledgement and reader/lease drain. Its explicit 100 ms
qualification/200 ms grace are test policy only; they do not validate or change
the default production minute/hour. The fake discovery workflow uses a
cancellation-aware wait; a bare signal-channel receive would not prove cleanup.

Access-recovery tests cover no-write planning, exact-token staleness, preserved
Retry-After/health/terminal/history/cutoffs, revoked old writers, concurrent
idempotency, old receipts after a new refusal and atomic audit rollback. The
actual constraint/index migration is exercised from its old sticky-only prefix,
including repeated application and missing-index startup refusal. CLI tests use
the existing fake-store pattern to reject incomplete apply flags before any
connection and forbid silent re-planning. These tests need no live provider,
Twitter, inference, Garage or production access.

The local [reviewed cutover operator](./operations/football-source-cutover.md#reviewed-identity-and-never-played-preparation)
adds fake-store tests for default dry-run purity, exact-token apply without
replanning, every approval flag, and invalid/unknown/trailing/oversize JSON
rejection before configuration or database access. Disposable PostgreSQL coverage
checks complete inventory review, canonical orientation/epoch
changes, whole-batch rollback, immutable mappings, concurrent/lost-response
retries, and the receipt index/scope migration. Due activation and overdue NS/PST
demotion retain the existing transfer policy without starting readers or
workflows. The original batch passed focused PostgreSQL tests and the full
`make test` gate. Version-2 regressions additionally cover explicit independent
parent catalogs, old-format rejection, catalog bounds/duplicates, future
evidence, registry/reference/priority drift, parent-only inventory enforcement,
atomic rollback and immutable parent receipts. A later unseen native fixture
must reuse known teams/competition outside the initial fixture window without
allocating new parent IDs or changing stored priority.
These local tests do not migrate production, change its data or authorize
source enablement.

The full integration gate retains its twenty-minute per-package ceiling.
The PostgreSQL adapter suite lazily starts one capped pgvector testcontainer.
Each setup clones an untouched, schema-initialized template into a fresh
database, including its extensions and seed rows. Pools close before the
database is dropped; the package removes the container on exit. Tests can
commit or change the schema without affecting other tests. Short unit runs do
not start the server. This avoids paying server startup for every database.

Event-presentation regressions preserve independent aggregate/event arrival,
unknown aggregate scores, Málaga's October 18 scorer correction, late earlier
goals, VAR removal, equal-clock ambiguity and unknown-team propagation. Read-API
tests compare window, targeted fixture, search and targeted event score context
without changing the fixture scoreboard. Historical removed targets cannot
change a surviving same-clock goal. These tests do not change event debounce or
provider/fixture-completion safety rules. See the
[timeline decision](./decisions/2026-10-18-event-scores-follow-observed-timeline.md).

Control-boundary tests use synthetic HTTP servers through the pinned SDK:
429 capacity versus generic limiting, unavailable 503, malformed error bodies,
bounded metadata, concurrent request-ID isolation, and HTTP-date/delay-seconds
retry parsing. Vision tests preserve request identity in activity results and
serialized failure detail; workflow tests propagate it identically to exact
followers and candidate logs. Positive retry hints cross Temporal's failure
converter as `NextRetryDelay`; permanent errors and timeout causes do not gain
a delay. No live model call, capacity probe, or Control deployment is required.

FF-037 tests pin the old/new EventWorkflow vision destinations, unchanged
timeout/retry budgets, disabled eager execution, existing chat-cap derivation,
actual queue lifecycle logs, partial-startup unwind, and concurrent drain.
The [real queue integration](../internal/app/worker/vision_queue_integration_test.go)
uses a disposable Temporal CLI server with a 512 MiB container cap and explicit
384 MiB Go heap limit. Queued tasks remain scheduled beyond their execution
timeout and succeed on their first attempt, queued cancellation never reaches
the fake inference body, general work progresses during saturation, and tasks
survive a replaced vision poller. This uses no application Temporal, provider,
or LLM; `-short` skips only the real-server case.

FF-073 tests pin partial removal failure/retry, immutable IDs across replacement,
ownership changes, concurrent not-found, cancellation, age/keep exclusions, and
missing ownership evidence. Real-Postgres cases cover warmup, trigger/checklist
handoff, completed discovery on active fixtures, and late/replayed pending work.
Staging workflow tests cover bounded retries, vendor failure isolation, and old
version branches. See the [cleanup decision](./decisions/2026-09-09-firefox-cleanup-follows-discovery-ownership.md).

FF-090 storage regressions cover release, orphan reaping, failed-start recovery,
retryable removal failures, and session mount ownership. An
isolated real-Docker test proves `Fleet.Release` removes an old anonymous
profile volume without deleting explicit named storage. All created resources
use a unique test scope and cleanup; no application container is modified.
Contract tests reject Dockerfile `VOLUME` in the headless image and require
explicit cookie/VNC ownership in both inert Compose models. Build contexts
exclude `scratch-audit-*/` forensic artifacts.

`test/twitter_storage_contract_test.go` also pins the raw/headless numeric
cookie owner and the headless base-image identity assertions. Synthetic raw
capture and headless backup replacement both retain readable mode-`0600`
snapshots. These offline tests migrate no profile and do not prove live login
or upstream search; see the [ownership decision](./decisions/2026-11-21-twitter-cookie-writers-share-numeric-owner.md).

For a built headless image, run
`bash scripts/smoke_twitter_storage.sh <test-image>`. This separately tests the
final image metadata and a legacy-mount-to-writable-layer Compose transition.
The image-volume template accepts omitted, null, or empty `Volumes` metadata
as zero but still counts declared volumes for rejection. Offline tests execute
the script's actual template with strict missing-key handling and reject absent
or null image configuration rather than treating inspection failure as success.
Synthetic cookie and profile sentinels prove that restart retains the private
profile, recreation clears it, and cookie binds plus named login storage
survive. The isolated, capped test containers have no network or real browser;
this is storage validation, not an authenticated search smoke test.

### FF-109 dev search acceptance

December 23, 2026, local image `bf517c41`. Storage smoke and isolated
static and event startup checks passed. With no permit, both roles refused
verification and search (423). Only the static role could write the session.

One authorized, read-only dev Latest scan for Mbappé / Real Madrid used
the ordinary video filter and a one-hour local floor, not a live event.
It took 7.37 seconds, reached the ten-scroll cap, parsed 13 posts and
returned nine distinct video IDs, eight with durations. One observed
timeline response returned 200 with 49 of 50 remaining. This is not proof
of coverage to the floor or capacity under concurrent load.

All nine candidates retained only a permalink. The standard anonymous
`TestLive_ResolveDownload` on one 15.5-second candidate returned metadata
403. No media bytes, OCR, placement or replay. The scan cannot distinguish
missing direct sources from attachments rejected by the parser. The other
eight were not tested. The disposable browser was removed; production
remained ESPN-only.

December 23 follow-up, local diagnostic build `ff089-diag-ac60f33b5e99`.
All 15 isolated Firefox DOM cases passed, including ambiguous attachments,
browser-local players and denied URL shapes. Separate tests cover late
hydration, repeated observations and untrusted audit keys.

One additional read-only dev scan with the same query and relative floor
finished in 7.93 seconds at ten scrolls. One observed timeline response
returned 200 with 49 of 50 remaining. Of 15 parsed posts, 11 distinct
video posts had durations. **All 11 exposed blob handles and none exposed
a direct MP4.** Seven passed root attachment checks, three referenced
another status and one failed the time-link check. Relaxing ownership checks
would not yield a file in this sample. No retry, separate metadata or file
probe, OCR or production change. This does not explain the first scan's
individual posts or establish a general metadata failure rate.

### FF-109 Firefox attachment check

December 23, 23:20 UTC. A disposable dev build inspected the post metadata
Firefox already received during one ordinary search. It did not replay any
request or modify the production browser, accounting contract or downloader.
Synthetic controls rejected mismatched IDs, nested media and signed URLs.
The saved session was read-only. Only aggregate counts were retained.

One successful timeline response (49 of 50 remaining), ten scrolls, 7.80 s:

- 14 parsed posts, ten video candidates, all with browser-local handles.
- Seven unambiguous root players matched seven top-level timeline entries by
  post ID. Three other players failed the existing attachment checks.
- Two of the seven failed media type or ownership checks. The other five
  had one video, a duration and an MP4 accepted by the existing URL validator.
  None of the five highest-bitrate approved variants indicated width ≥1280.
  No aspect, short-edge, frame-rate or content acceptance is implied.
- Ordinary playback had playlist and fragment traffic. No observed playback
  request matched the approved direct-file pattern. Do not pair files by
  playback request order.

This is feasibility evidence, not a shipped extractor. No independent
metadata request, worker download, OCR, or placement ran in this check.
Keep production off until
the separate [media acceptance criteria](./todo.md#ff-089--video-cdn-denials-still-exhaust-download-retries)
are met.

### FF-109 cookieless worker handoff

December 23, separate disposable dev run. The prior attachment check had
retained no URLs, so this used one fresh search with the same terms and
one-hour floor. Only exact root matches with one video, no conflicting
owner or duplicate entry, and a validated MP4 were eligible. A private
pipe carried post ID, public rendition and duration to a separate worker
test container with no browser session. It revalidated each reference
and ran the normal duration and aspect prefilter before any transfer.
The isolated worker's synthetic 1280×720, 30 fps, six-second control
passed the real metadata probe and hard filter.

The search took 7.70 seconds, stopped at ten scrolls and used one observed
timeline response (200, 49 of 50 remaining). Of 13 posts, nine were video
candidates. Four lacked a video element, two referenced other statuses
and three had root players. Two of the three had eligible MP4 URL shapes.
Both were portrait (720×1280 and 576×1024). The worker rejected both
before transfer. **Zero CDN requests, not two CDN failures.** No retries,
OCR, uploads or production changes.

### FF-109 broadcast transfer control

December 23, separate dev run with the same disposable build and unchanged
worker filters. One Latest video search targeted goal and highlight terms
from league and broadcaster accounts, with a seven-day local floor. It
stopped at ten scrolls in 8.19 seconds. One observed timeline response
returned 200 with 48 of 50 remaining. This was a transfer control, not a
measurement of live-event search coverage.

- Of 15 video posts, one had multiple players. The other 14 had browser-local
  handles and matched one root attachment each with an approved MP4 URL.
- The worker rejected nine for aspect ratio and four for duration before
  transfer. Only one qualified under the three-file cap.
- The cookieless worker downloaded 20,381,277 bytes. The probe measured
  1920×1080, 41.750 seconds, 30.018 fps and 3,905,394 bit/s. The hard
  filter passed. The URL dimensions matched, and the declared duration
  differed by one millisecond.

No separate tweet lookup, retry, browser credentials in the worker,
OCR, upload or production change. The test containers and temporary media
were removed. One successful download does not establish reliability,
visual quality, event relevance or production readiness.

### FF-109 integrated attachment regressions

The [guarded search implementation](./decisions/2026-12-23-firefox-root-attachments.md)
was tested offline, separately from the disposable live experiments above.
The handler tests exercise exact root matching, competing bitrates, missing
duration, duplicate IDs across pages, quoted and foreign media, signed files,
main-frame scope, unsupported bodies, cancellation, late denials and shared
quota exhaustion. They verify that response-only posts never become candidates
and that discarded payload values do not enter audit or HTTP results.

In the network-isolated Firefox test image, set
`FF089_DISPOSABLE_BROWSER=1` and run `TestFirefoxPublicRenditionDOM`
without `-short`, a real profile or session. The completed timeline subtest
fulfills a synthetic request locally and checks the real driver's finished
response and body handling. Other network requests are aborted. No live
provider, production workflow or media transfer is part of these regressions.

### FF-109 integrated dev acceptance

December 23 Eastern (December 24 UTC). The first integrated dev run used
the regular search binary built from local source (`ff109-dev-e41096d52e5f`,
a source digest, not a release commit). One broadcast control search was
dispatched. The local HTTP harness reported `TypeError` without a stage,
status or timeline summary. The cookieless worker exited with no payload
and made no transfer. This is **inconclusive**, not zero returned clips, an
established X refusal, or an observed CDN failure. The guard file was not
truncated. The disposable containers retained no diagnostic logs.

A network-disabled fixture then exercised the full browser HTTP path with
synthetic session state, 15 rendered players and one locally fulfilled
timeline response. All 15 became distinct direct files. This does not
supersede the failed live check.

**Stage-instrumented retry, December 24 at 01:32:59 UTC.** One authorized
repeat on the same source digest and query. Docker emitted `oom` for the
2 GiB search container. The service exited with code 1; the local HTTP
client saw `UND_ERR_SOCKET` during dispatch, before receiving response
headers. The worker exited 8 without a payload. No file transfer, OCR,
placement or automatic retry. The shared guard remained untruncated.

**Kernel follow-up.** At 01:32:59 UTC the kernel killed Firefox and a
web-content process. The cgroup charged about 1,570 MiB anonymous and
444 MiB shared memory. Firefox and the largest content process alone
held 657 and 518 MiB anonymous RSS; the Go service held 23 MiB. The
decoder process also mapped substantial shared memory. Do not sum shared
mappings across processes. A separate 2 GiB OOM at 01:15:39 UTC also
killed Firefox alongside the same service process names, consistent with
the first failure but not tied to its discarded container by ID.

### FF-109 offline browser memory profile

December 23 Eastern. Fresh network-disabled containers, 2 GiB memory,
1 GiB shared-memory mount, four CPUs, no swap or session. A disposable
Go test overlay used the event browser preferences, Playwright Firefox
1532, real listeners, DOM extraction and optional attachment join. Only
the fixture's loopback timeline was added to the URL recognizer. Eight
1 MiB JSON pages (padded to stress the full scan budget) supplied 15
distinct root posts. The local server offered seven fragments per player
of a synthetic seven-second 1080p30 VP8 clip, about 50 MiB total. No
playback clock advanced. One run per cell; peaks are cgroup memory.peak,
not steady-state estimates or a replay of the live page.

| Workload | No attachment join | With join |
|---|---:|---:|
| No video requests | 496 MiB | 548 MiB |
| Fetch and discard 105 fragments | 690 MiB | 687 MiB |
| Attach blobs to 15 paused players | 1,449 MiB | 1,447 MiB |

In the blob run with the join, peak sampled anonymous proportional memory
was 35 MiB Go (including the fixture server), 127 MiB driver and 632 MiB
Firefox tree. Shared memory peaked at 644 MiB versus 1 MiB for fetch-only.
The 1,439 MiB pre-join peak already included player load. Closing the page
reduced current usage to 552 MiB after 600 ms. No offline OOM occurred.

Firefox preload preference changes did not help. Setting HTML preload to
none reduced blob peak to 787 MiB but still loaded all 15 MediaSource
players (1,403 MiB). With identical Playwright routing and the join enabled,
continuing the 105 local MediaSource fragment requests peaked at 1,444 MiB;
declining them transferred zero video bytes and peaked at 553 MiB. Both
matched all 15 files. The fixture deliberately retained the player elements
after a failed fetch. This does **not** establish real-page membership,
retry behavior, or that video data alone caused the live OOM.

### FF-109 playback suppression acceptance

December 23 Eastern, local source label `ff109-dev-21273c962396`, not a
release. Tests cover exact host and path scope, setup errors before
navigation and a real offline Firefox page declining synthetic MP4 and
M4S fetches while still matching a completed timeline attachment. The
browser, command and admission probe packages passed short race tests.

One live dev broadcast control used a seven-day local floor, 2 GiB memory,
1 GiB shared-memory mount, read-only dev session and the shared account
guard. One HTTP 200 timeline, 49 remaining, ten scrolls in 7.97 s. Firefox
rendered 14 posts; all ten candidates had root blob handles and got ten
distinct direct files. The page declined 88 playback requests with zero
abort errors. Peak container usage was 1,095 MiB, no OOM. No account stop.

The isolated cookieless worker rejected five files for aspect and three
for duration before transfer. Both remaining files downloaded (61,886,116
bytes combined) and passed the metadata probe and hard filters. No search
retry, transfer retry, OCR, storage, publication or production change.
These are not the same posts as earlier runs. Counts do not establish
per-file player retries, recall on live goals or safety across long sessions.

### FF-109 repeated browser checks

December 24, same local source label as the [playback control](#ff-109-playback-suppression-acceptance).
The unit under test is one persistent Firefox context, not one container
per search. Each request must close its own page. The 2 GiB container limit
includes the driver and test harness, not just the browser process.

**Offline:** a disposable Go test overlay used the guarded HTTP handler,
synthetic session, real Playwright Firefox and locally fulfilled responses
with external networking disabled. All 15 scans closed back to the original
page count. Each scan matched 15 root files, declined 105 synthetic fragments
without errors and observed one timeline. The fixture deliberately repeated
the full workload without exclusions, using ten scrolls with a shortened
15 ms render delay and no minute waits. Usage at 300 ms after page closure
ranged from 534 to 690 MiB. Peak was 756 MiB; usage settled to 645 MiB
after the final three-second wait, versus 467 MiB before the first scan.
This is a lifecycle stress check, not a live 15-minute event.

**Live dev:** three searches in one read-only event browser, using the
broadcast query, one fixed seven-day floor and accumulated post exclusions.
Waited at least 60 seconds after each response before starting the next
scan. Only aggregate results retained. Each scan rendered 13 video posts,
used one HTTP 200 timeline request and hit the ten-scroll cap. None reached
the floor, so the three-known-post shortcut remained disabled. The later
scans still suppressed all known posts. They did not retry attachment
matching on an already returned permalink.

| Scan | New candidates | Attachment MP4s | Playback blocks | Sampled peak MiB | MiB 4 s after response |
|---|---:|---:|---:|---:|---:|
| 1 | 13 | 12 | 83 | 1,002 | 541 |
| 2 | 0 | 0 | 93 | 1,133 | 603 |
| 3 | 0 | 0 | 94 | 1,041 | 588 |

The 100 ms sampler can miss brief peaks. The kernel recorded 1,137 MiB
peak across the run, zero OOM events and zero kills. Usage was 592 MiB
14 seconds after the final response. No abort errors, stop, retry,
worker download, OCR or production change. The timeline allowance moved
from 49 remaining to 47. Playback counts are not unique file counts.
This short control does not prove memory stability for 15 live searches,
concurrent events, new-post recall, or real-goal attachment coverage.

### FF-109 natural Firefox baseline

December 26, 2026, before [deferred media](./decisions/2026-12-26-firefox-deferred-media.md).
Ten goals, 150 rendered searches and 627 event/post pairs (595 distinct
posts). All 568 permalink-only lookups failed at metadata with HTTP 403.
Of 59 direct files, 47 failed technical checks, two failed content checks,
five were duplicates and five were promoted across five goals. This does
not establish how many other posts had usable files.

Offline coverage: player unmount versus contradictory evidence, bounded
attachment failures, rechecks at the seen stop, interrupted scans, duplicate
results, failed writes, Temporal recovery and legacy behavior. PostgreSQL
tests cover owner isolation, idempotent upgrades, closure and removal.
Use the [natural discovery checks](./operations.md#first-natural-firefox-discovery)
after rollout before claiming a change in clip yield.

### FF-109 attributed media

December 26, 2026, on `17eab5e0` before [shared attribution](./decisions/2026-12-26-firefox-shared-media.md).
Newcastle–Manchester City (Haaland, Murphy, Doku): 45 rendered scans,
657 sightings including 340 rechecks, no later resolutions. Of 317
event/post pairs, 45 had a matched file and 272 ended `no_public_mp4`.
Five promotions. The 406 `foreign_owner` observations include repeats.
They cannot establish a count of distinct files or recoverable clips.

[Synthetic browser tests](../internal/twitter/search_shared_media_test.go)
cover numeric precision, inconsistent IDs, interrupted pages, nested media
and legacy requests. [Temporal scenarios](../internal/workflow/event_browser_reuse_test.go)
cover late arrivals during hash, vision and after placement, changed file
keys, failures, rechecks and old histories. [Database tests](../internal/infra/pg/browser_media_test.go)
exercise migration, bounded fields, immutable attribution and recovery.
Validate yield separately on [natural events](./operations.md#first-natural-firefox-discovery).

### FF-109 offline runtime check

December 22, local working tree only. The stock offline Docker build stopped
at `go mod download`. The disposable test image used the current Go binary
compiled from cached modules, the Dockerfile runtime stage and the matching
cached Playwright 1.61.1 driver. This does not certify a release build.

- The dev Compose model, isolated storage smoke and real Docker anonymous
  volume removal test passed. Two isolated containers used no network, one
  temporary session volume and one temporary guard volume. Both ran as UID
  1001, with 1 GiB shared memory each, no OOM or restarts. Docker enforced
  8 GiB static and 2 GiB event memory limits. Startup probe peaks were about
  402 and 406 MiB respectively, not measurements under search load.
- Only the static browser could write the session. Both could access the
  guard. Without a permit, status reported stopped, health returned 503,
  and verification and search returned 423. No credentials or permit used.
- **FF-038 failed:** a temporary Go test overlay exercised `ProvisionOwned`
  against the existing fake Docker daemon, using two fleet clients in one
  scope with `MaxInstances=1`. Stop A, start B, then reacquire A: two
  running. Separately, hold both distinct owners' empty list results at
  a barrier, then release both: two running again. A name reservation
  isolates one operation, not the last slot. A running owner's reuse
  should still succeed at capacity. Also check memory and shared-memory
  limits on adoption; the original inspection checked neither.

**FF-038 follow-up:** permanent synthetic Docker tests in
`internal/infra/firefoxfleet` reproduce the one-slot contention and
stopped-owner cases, including cancellation during start, same-owner reuse,
admission errors and memory drift. Run with `-short -race`. The separate
`TestFirefoxAdmission` integration tests in `internal/infra/pg` use
independent sessions on disposable PostgreSQL to verify network isolation,
contention and lock release on cancellation, callback error or panic.
Neither test suite needs a live account.

**December 22 follow-up:** all three modules passed the non-live integration
suite. Docker had no spare automatic subnet for the Testcontainers reaper.
This run used the existing bridge with the helper disabled only for the
test process, after checking each suite's explicit teardown. No test
containers remained. The three retained SDK replay prefixes and focused
recovery, admission, refusal and terminal-reader cases also passed under
the race detector. This does not test a production image rollout.

The [release gates](./design/proposals/discovery-route-and-browser-ownership.md#acceptance-and-rollout)
remain in force. No real deployment network, live search or account access
was tested.

### Package-level coverage

Every domain package + activity package + config + observability substrate
keeps tests in the package they verify. Small packages use one `*_test.go`;
larger packages split tests by responsibility while sharing package-private
fakes and setup helpers:

- No adapter imports (fixture/event/video/alias domains verified)
- In-memory fake repos for anything that would touch a database
- Table-driven where the case matrix is enum-shaped

Example — `internal/activity/ingest/activities_test.go` owns the in-memory
`fakeFixtureRepo`, `fakeAliasRepo`, and `fakeFetcher`; focused fixture,
metadata and tracked-team cases live in sibling test files in the
same package. There is no speculative `internal/testutil` package. This is the
standard Go colocated-test layout, not production/test code mixing.

FF-079 gives `internal/activity/retention` its own unit boundary. Planner tests
cover invalid policy, no completed fixtures, dependency failures, and the
cutoff-to-unreclaimed-event handoff. Postgres tests cover distinct UTC kickoff
dates, hidden targeted reads, retained shareless failure/empty histories,
unshared asset worklists, first-success reclamation timestamps, and batch event
reads. Video activity tests require partial delete retries to revisit only
unstamped objects. API handler tests require one event, discovery, and clip
batch per fixture request.

FF-017 browser-lifecycle tests close an injected critical-child channel and
require `StateFailed`, `/health` 503, one `twitter.browser_failed` audit, and a
fatal result at the `cmd/twitter` process boundary. A fleet fake captures the
Docker host config and requires `on-failure` for every dynamic event browser.
Pre-FF-061 EventWorkflow replay tests limit discovery to one outer attempt,
fail the first three `SearchTweets` activity tries, and require FF-017's fourth
try to surface a candidate; the pre-FF-017 companion retains its historical
three-try policy.

FF-061 workflow tests prove that upstream and activity failures advance only
the bounded unavailable counter, an explicit empty result consumes a usable
attempt, recovery restores both budgets, and exhaustion completes with
`twitter_unavailable` instead of blocking the fixture. The rolling-release
path recognizes an untyped historical `feed_timeout` as unavailable. Shared
contract tests lock the five-state enum. HTTP-client and activity tests retain
classified non-2xx login evidence in a retryable Temporal application error
without turning transport errors into page observations. A workflow test
decodes those details and retains the page state, while replay tests preserve
the old activity retry policy. The Postgres recovery integration round-trips
both counters and the latest bounded evidence while rejecting an older
checkpoint overwrite.
The maintenance activity retains classified rendered evidence in Temporal and
rejects every unavailable state as a failed canary.

The November 21 Twitter regressions cover reviewed `SearchByRawQuery` routes,
origin/path lookalikes, quota/header accounting, sticky transport/HTTP failures
and candidate preservation after interrupted pagination. Search-health unit and
handler tests require deduplicated outage/recovery, reject auth-only recovery,
ignore unknown/legacy classifications, preserve interrupted-scan candidates and
keep late page results from reviving a dead browser. Concurrent transition tests
also run under the race detector. No fixture contains live account documents,
cookies or authentication headers.

FF-091 adds runtime fixed-window tests beside the offline experiment. The real
scroll loop recovers the synthetic capped-prefix and outage cases; handler/client
tests verify the applied-window echo, reject mismatches/mixed bounds, preserve
unavailable evidence, and keep timestamps out of the X query. Workflow tests
cover cutoff stability, shortcut grant/revocation, 429 accounting, failed-run
recovery with retained URLs, and legacy version-marker inputs. Real-Postgres
tests cover concurrent initialization, unchanged cutoffs after config changes,
idempotent and stale progress writes, unknown checklists, malformed metadata,
and clearing prior shortcut permission on failed-run recovery.

The adapter and scenario Postgres test helpers cap each temporary database at
512 MiB, with 64 MiB shared buffers, 4 MiB work memory, and 64 MiB maintenance
work memory. These are disposable test limits, not deployed database settings.

FF-101 unit tests pin operation-slug identities and the three replay modes.
Real-Postgres tests require a completed original discovery, prove that combined
recovery resets only allowlisted transient failures, retain deterministic
failures, checkpoint retry-only search at the configured maximum, reject a
competing pending owner and keep command retries from reopening finished work.

FF-026 bootstrap tests reserve a real ephemeral TCP address and require an
occupied metrics socket to reject startup before `Work` runs. A companion test
executes the public `Run` boundary in a subprocess and requires exit status 1.
A third binds an OS-assigned port, runs `Work`, and proves the shared lifecycle
drains the listener cleanly.

FF-027 monitor tests preserve the second row of a same-player brace when the
first goal is VAR-removed, require a later goal to allocate above the removed
tombstone, and reverse the provider array without swapping stored clocks. A
score-incomplete case proves a nearby new goal is inserted while the omitted
stored goal remains held, while a coherent one-minute correction must update
the original key. The Postgres integration test requires the identity-history
query to return both active and removed rows. FF-062 adds a focused monitor
regression and a real-activity scenario: equivalent evidence that returns after
removal allocates a new sequence and UUID, then triggers downstream only after
its own three presence votes while the old tombstone remains immutable.

FF-055 domain tables cover score-derived home, away, tied, incomplete,
shootout, and exceptional winner states. The monitor regression starts with a
stored 1–0 leader and requires a later 1–1 response to clear both winner fields
and emit a snapshot update. FF-063 separately proves that missing or tied
`PEN` data is retained as completion audit evidence rather than a permanent
retirement gate.

FF-040 activity tests require active and staging polls to persist corrected
team/league/kickoff metadata and route active metadata changes to a snapshot.
Real-Postgres regressions prove a delayed ingest cannot overwrite a newer
active provider snapshot, a newer ingest can refresh provider fields without
changing lifecycle timestamps, and delayed staging/active writers become clean
no-ops after state or observation-version advancement.

FF-075 adapter tables reject nonempty/missing errors, missing or mismatched
results, incomplete paging, invalid/null responses, missing/duplicate/
unrequested IDs, missing/null by-ID event collections, invalid identity,
negative scores, and foreign event teams while preserving explicit empty event
arrays and partial-chunk retry semantics. Pure domain tests classify normal
progress, clock-corrected event identity, coherent recent goal cancellation,
stale or unsupported regression, one-fixture quarantine, and the multi-fixture
2026-08-29 outage signature. Monitor and WorkflowTestSuite regressions prove
the local verdict remains observable and feeds the guarded mutation plan.
The September 8 postponed-score corpus pins repeated retained-zero/fresh-null
comparisons and their batch amplification. Domain and Monitor tests preserve
warnings for played clocks, nonzero scores, missing events, and cleared
metadata; pending/anonymous/removed history and untracked raw events prevent
the empty-PST exception. Repeated activity refreshes keep score storage and
the active lifecycle unchanged.

The September 16 FF-075 slice adds executable policy tests in
[`health_test.go`](../internal/domain/providerintegrity/health_test.go),
[`health_scope_test.go`](../internal/domain/providerintegrity/health_scope_test.go),
and [`health_recovery_test.go`](../internal/domain/providerintegrity/health_recovery_test.go).
They pin 179/180-second interior and 599/600-second boundary thresholds, phase
resets, clock high-water comparisons, missing observation history, serialized
evidence, distinct-fixture onsets, duplicate receipts, rolling recovery windows,
and recovery directly into HT/FT. Collector tests now produce that evidence
from sequential observations, including phase acquisition after unknown status,
rollback/return oscillations, frozen success, interrupted recovery, and retained
consistency baselines after canonical corruption.

The [Postgres collector tests](../internal/infra/pg/provider_health_repo_test.go)
exercise repository reconstruction across polls, concurrent response-loss
retries, older receipts, atomic batch rollback, exact failed-attempt persistence,
receipt pruning without incident expiry, schema constraints, and upgrade from
the predecessor schema. They require unchanged canonical rows and `event_log`.
The [workflow boundary tests](../internal/workflow/provider_health_test.go)
require collection before reconciliation, collection on total failure, a closed
write gate when collection fails, and the legacy version path.
No live provider or production database is used.

The earlier Monitor and Postgres characterization tests remain evidence of why
the old repository commands were unsafe; the new worker composition uses guarded
commands for new provider-observation histories. The guarded
[`provider_mutation_repo_test.go`](../internal/infra/pg/provider_mutation_repo_test.go)
suite replays the August score/status/event regression, allows a positive event
addition while suppressing destructive changes, rolls a late invalid audit back
with the fixture write, prevents daily-ingest bypass, commits staging activation
and audit once, and returns the original effect set after simulated response
loss, including clock/halftime versus score/grouping notifications. Restricted
merge tests retain an omitted clock and derive the winner from retained scores
after an equalizer or lead change. Collector tests keep the original event
inventory during incident recovery, so an unrelated recent cancellation cannot
explain an old missing goal. The health repository suite changes the canonical
baseline between comparison and commit and requires the complete health poll
to abort. Existing ownership, completion, migration-adoption, and typed-total-fetch tests remain
controls. The scenario harness closes downstream work only through a fake
spawner after the monitor has registered the exact checklist identity. Scenario
coverage separates stable outage signals from pending-event correction evidence:
coherent score-backed cancellations still cast absence votes, unsupported loss
is frozen, and terminal grace begins only after coherent terminal evidence.
These enforcement scenarios opt into `enforce` explicitly. The production
configuration defaults to shadow. The
[shadow mutation suite](../internal/infra/pg/provider_mutation_shadow_test.go)
tests advisory positive-only/rejected plans, normal writes and completion,
staging/ingest coverage, stale plans, cross-mode receipt retries, and recovery
against the original incident baseline after shadow canonical writes.
Configuration tests reject invalid modes and preserve API/worker isolation;
workflow tests separate recommendation counts from applied restrictions.
No live provider or production database is used.

FF-077 contract tables cover every documented provider status, fail unknown
codes closed to deferred/status, select a clock only for timed play with a
reported minute, normalize display status casing, and compare nullable clocks
by value. Monitor regressions require minute movement, halftime, and the
extra-time break to emit `fixture.status`; kickoff, final whistle, and a
postponed reschedule must emit `fixture.update`. A typed workflow partition test
proves one fixture cannot enter both batches. REST and NATS golden tests require
the identical `presentation_state`/`clock`/`status`/`display` projection.

FF-028 API tests require the default five-minute presign to produce a
four-minute redirect cache, longer presigns to retain the five-minute cap, and
short or unset lifetimes to disable redirect caching. The handler-level test
also verifies the derived header on a real 302 response.

The video domain carries a production-derived Raphinha 37′ partial-overlap
fixture. It pins the tiered perceptual-dedup safety boundary: 12/30/3 and
16/50/5 reject the direct-goal/tactical-analysis pair, while 14/30/3 and
18/50/5 reproduce the manually classified false match. EventWorkflow tests
prove the sustained route admits a synthetic 50-frame pair rejected by the
local threshold and that an old recorded config with zero sustained fields
keeps the historical single-route behavior.

FF-081 adds a read-only retained-asset audit command that reconstructs current
match and historical supersession graphs, detects bridges and quality cycles,
replays bounded arrival orders, and emits a direct-pair CSV whose label columns
remain human-owned. Its tests pin the Danso cycle, topology-sensitive replay,
historical matcher drift, score comparisons, and the review-manifest contract.
The same package owns a compact ten-pair non-media regression corpus containing
production-derived dHash sequences, retained metadata, accepted human identity
and quality labels, and the observed current outputs. Tests replay the matcher
and comparator while keeping known policy disagreements explicit instead of
treating current output as ground truth.

The [restoration experiment](../scripts/audit_video_quality/README.md#restoration-experiment)
adds a separate FF-092 baseline and additive direct-support replay. Tests
preserve all six orders of the exact Mastantuono hash triangle, a stronger bridge,
never-public restoration, prefix isolation from future observations, repeated
exact variants, and the remaining Danso quality-cycle sensitivity. Generated
graphs verify selected direct support after every prefix. Report tests enforce
event/verification/hash-version scope, deterministic input-order-independent
output, missing-own-share markers, bounded orders and failure propagation.
The older default-report reducer remains explicitly pre-FF-092; neither replay
implements production credit transfer, public visibility or media restoration.

The [popularity ownership experiment](../scripts/audit_video_quality/README.md#popularity-ownership-experiment)
adds per-root count reconciliation, fixed selected-set alternative assignments,
and actual-planner projections from saved counts with explicitly synthetic
source identities. Tests cover the 2/2/20 bridge, immutable observed attribution,
conserved assigned counts, missing/removed/reclaimed evidence, cycles, matching
scope, FF-078 asymmetry, unknown rank ties and deterministic reports. An opt-in
saved September 11 case pins the conditional Maitland-Niles visibility change.
It does not turn missing own validation or object availability into repair proof.

The separate [direct-support comparison](../scripts/audit_video_quality/README.md#assigned-versus-direct-support)
holds selection fixed and counts each observed source once per directly matching
clip. Tests distinguish non-additive cross-clip support from duplicate counting,
keep quality/ownership out of the score, exclude transitive evidence, separate
unknown/revoked acceptance from reclaimed bytes, and preserve old report output.
The optional saved-corpus regression pins both changed restoration cases and
their conditional score/visibility effects without claiming validation proof.

The domain selection tests pin A → C → B restoration with exact 2/5/7
observations yielding direct support A7/B12, own validation for never-public variants, unknown/removed/
reclaimed/unprepared exclusions, validation/hash-pool separation, stable input
order, lineage-cycle rejection and incomplete-ledger failure. Multi-match cases
preserve valid owners or use existing quality/tie rules to choose exactly one
new credit owner. Real PostgreSQL
tests restore existing and never-public shares, preserve own clocks, recover
exact aliases, avoid duplicate support on retries, reject stale concurrent snapshots,
roll back every mutation when receipt insertion fails, honor VAR removal and
apply all FF-078 verification/singleton combinations. A subsequent exact source
moves the restored clip from popularity one to two without counting twice.

`TestDomainSelectionMastantuono` compares all six exact incident arrival orders
with the earlier experiment, preserving incumbent tournament order and appending
restorations rather than treating the planner's set order as quality policy.
The opt-in `TestDomainSelectionSavedCorpus` reads
only `FF_SELECTION_CORPUS`, an existing local CSV. The September 12 run matches
479 saved components across 1,490 first-observation-order prefixes from the
2,409-asset export. Acceptance/share metadata and one source per MD5 are
synthetic test inputs, not recovered historical evidence or popularity. No
production repair eligibility follows from this topology rehearsal. The
[audit addendum](./design/audits/video-restoration-2026-09-12.md#domain-and-transaction-implementation-checkpoint)
records timing and scope; subsequent workflow integration is documented below.
This implementation passed the full Go suite, repeated race-enabled domain/
selection/PG checks, build, vet and scoped lint. Migration checks used disposable
test databases only; no production migration or restoration was performed.

The combined-placement tests additionally cover incoming mutation plus restoration
in one transaction, replay after another winner and another exact source, stale
plans, missing new-winner/first-loss bytes, missing new validation, unknown
historical credit, receipt rollback and concurrent revoke-before-reclaim. The
activity/real-PG test uses a failure-injecting object double: it loses a staging
delete acknowledgement after commit, then verifies one copy, current-state retry
results, HEAD failure handling, never-public restoration and removed-event cleanup
with no remaining staging source. These are not live Garage tests.

Workflow tests exercise A2 → C7 → B12/A7 → B12/A8 → B13/A9, source terminalization,
split exact aliases and state replacement before publication. The real entrypoint
tests both FF-081 version branches, consistent failed-run recovery, exact recurrence
without hash/vision, and placement/completion updates. Saved Mastantuono and Lens
SDK histories still replay offline. Integration adds no quality/clock policy change.
The integrated slice passed the full suite, three repeated race-enabled
transaction/workflow runs, saved-data comparisons, build, vet and scoped lint;
the ignored scratch-helper limitation noted below remains unchanged.

The September 13 direct-support slice separates source-evidence eligibility from
playable-media eligibility and exclusive alias ownership. Domain tests cover
unknown/removed evidence, retained evidence after byte reclamation, exact short
hashes, two matching routes counted once, non-transitive credit and recomputation
despite stale cached scores. Real PostgreSQL tests verify a bridge recurrence
updates both keepers once through retries and that replacing both scores with
one bridge recomputes the source union. Singleton tests deliberately remove
bridge evidence so their popularity-one-to-two boundary remains meaningful.
The receipt-constraint migration is covered by fresh-schema/upgrade checks; no
historical scores change. Audit projections explicitly reconstruct their old
assigned baseline from routing so saved comparison reports remain reproducible.
The complete race-enabled Go/integration suite was rerun after extending the
receipt-version CHECK and passed, including the real previous-constraint upgrade
and unchanged historical state. Build, vet, scoped lint, saved-corpus tests and
the byte-identical direct-support report also passed; see the
[verification record](./decisions/2026-09-13-popularity-counts-direct-support.md#verification-scope).

`TestValidationEventIndexBoundsHistoryAndMigrates` seeds three target evaluations
and 20,000 unrelated retained evaluations in a disposable PostgreSQL database.
It checks the exact snapshot query's event-scoped index condition and zero
post-scan filtering, without machine-dependent latency assertions. Fresh-schema
and upgrade paths preserve the full snapshot fingerprint and evaluation count;
reapplying the migration is safe, and startup refuses a missing required index.
The complete database package was rerun uncached with `-json -timeout=30m`
after an earlier default-timeout interruption. It passed without source changes;
the [index-review verification](./design/audits/video-restoration-2026-09-12.md#review-correction-event-local-validation-lookup)
records the saved output and scope. This one-run override does not change the
Makefile's default timeout or the separate workspace formatting/lint limitation.

FF-093 tests pin bounded accepted evidence at the actual validation boundary,
including returned model identity, effective prompt/schema fingerprints, original
expected time, sampled positions and the variant's own clock. Domain tests reject
invalid identity, scope, shape and size without re-evaluating old observations.
Pipeline tests carry one evaluation through placement retries and exact followers,
require evidence on the new path, and omit it for legacy histories and later
exact recurrence. Real-Postgres tests keep a losing variant's proof off its
winner, retain distinct evaluations without overwriting, reject reused IDs,
roll back proof with failed placement, preserve it after media reclamation and
exclude VAR-removed acceptance. Schema tests cover fresh adoption, upgrading an
old table set without fabricated history, and startup failure on missing checks.

September 12 verification passed the full Go suite, affected race tests repeated
three times, and offline SDK replay of the saved Mastantuono and Lens incident
histories. The saved clock corpus still has 108 unique observations across 13
runs and unchanged evaluator comparisons; the reviewed dHash/quality corpora
also retain their prior expectations. Repeating the restoration experiment on
the saved 2,409-asset export produces the same report checksum recorded in its
audit. These prove compatibility with saved evidence, not natural production
validation. No fresh production query, media download or model call was made
for this slice. Build, vet, module metadata and scoped application/script/test
lint pass. Whole-workspace lint additionally finds an unrelated unformatted
ignored `scratch-audit-2026-09-12/clock-tolerance/all_frames.go`; that scratch
helper was left untouched, so the aggregate workspace gate is not claimed clean.

The separate September natural-cadence corpus preserves first-loss variants
with known frame rate, source-copy checksums, exact observations, and frame
diagnostics. Tests replay current quality preference and experimental
stable-offset/cadence outcomes. Adams has an explicit accepted shorter-copy
judgment, pinned separately from the current longer-keeper result; the other
natural pairs remain unlabelled. See the
[bounded cadence review](./design/audits/video-cadence-review-2026-09-08.md).

The offline aligned-section report replays both corpora without rewriting
labels or previous predictions. Synthetic tests expose internal missing
sections hidden by whole-span coverage, unmatched edges, tolerated misses,
isolated hits, and changed offsets. Accounting and reversal checks keep
sample positions and coverage consistent; report tests enforce scoped pairs,
explicit unknown legacy cadence, failure propagation, and corpus-drift
rejection. Natural positions are pinned independently of keeper acceptance.
See the [overlap experiment](./design/audits/video-overlap-review-2026-09-08.md).

The offline `scripts/audit_video_cadence` package tests native-frame repetition
evidence without changing runtime selection. Unit tests cover repeat periods,
noise, low motion, mixed windows, edge overlays, malformed timing, truncated
frames, and output limits. The separately compiled ffmpeg controls generate
native-rate, repeated, re-encoded, interpolated, static, and overlay-masked
motion. They deliberately demonstrate that no detected repeats does not prove
native FPS. See its [execution contract](../scripts/audit_video_cadence/README.md).

The [offline picture-quality pilot](../scripts/benchmark_video_quality/README.md)
has an explicit Docker-only Python test command, separate from Go's gates.
Tests cover source SHA/path integrity, aligned sample windows, finite scores,
incomplete/duplicate output rejection, and tentative review labels that must
not authorize replacement. Two complete natural/control runs verify exact
BRISQUE score repeatability; these results do not validate a production selector.

FF-082 tests positive nullable frame-rate persistence across workflow version
gating, activity recovery projections, domain invariants, and Postgres asset
and atomic-placement round trips. Keeper behavior remains unchanged.

## Tier 1.5 — workflow tests

`internal/workflow/ingest_test.go` uses
`testsuite.WorkflowTestSuite` from `go.temporal.io/sdk`. Pattern:

1. `env := newEnv(&s)` — creates a `TestWorkflowEnvironment`,
   registers the workflow plus zero-value ingest and retention activities so
   `OnActivity` can find them.
2. `env.OnActivity("ActivityName", mock.Anything, mock.Anything).Return(...)`
   per activity — testify mock intercepts by name.
3. `env.ExecuteWorkflow(workflow.X, input)` — runs synchronously.
4. `env.IsWorkflowCompleted()`, `GetWorkflowError()`,
   `GetWorkflowResult(&out)`, `AssertExpectations(t)`.

`AssertExpectations` catches both "expected activity fired" and "unexpected
activity did not fire." Empty TeamRefs skips alias work; media-retention
planning runs on every successful ingest with activity-provided policy.

EventWorkflow cancellation tests use `RegisterDelayedCallback` with the
workflow clock and `CancelWorkflow` while the producer is in attempt spacing,
an activity, an awaited child, or vision. They require a canceled workflow
error and assert that neither a later search nor `MarkDownstreamComplete`
occurs; the vision case also rejects post-cancel pipeline activities. This
guards FF-015's producer/consumer yield points without wall-clock sleeps.

The EventWorkflow suite is split into discovery durability/retry, candidate
failure, publication, pre-hash ownership, and perceptual-dedup files. Shared
Temporal environment builders stay in `event_test.go`; all files remain in
`workflow_test` so the split changes organization, not the tested boundary.

FF-007 recovery tests cover both start policy and replacement execution.
Spawner unit tests require typed `ALLOW_DUPLICATE_FAILED_ONLY`, no workflow
execution/run timeout, duplicate-start idempotency, and propagation of real
start errors. Workflow tests restore nine completed attempts, terminal and
pending candidate ownership, and a live asset; they require only attempt ten
to search, only the pending and new candidates to run, and the prior asset to
remain in the final dedup/output pool. A default-version test proves histories
created before FF-007 do not gain recovery activities or progress writes on
replay.

FF-025 spawner tests require two unchanged snapshots before an exact-run
termination and failed-only replacement. Separate cases prove that history or
state-transition movement resets the quiet clock, a recent activity heartbeat
also resets it, and describe or termination errors never start a replacement.
The derived bound tests cover its 30-minute floor plus long attempt-spacing and
query-timeout configurations.

FF-002 workflow tests cover both sides of the child boundary. VideoWorkflow
tests exhaust all configured download and hash retries and require typed failed
outputs; the hash result must retain its staging key, while cancellation must
remain an error. EventWorkflow tests require `failed` candidate persistence,
hash-staging deletion, and captured-URL fallback for an unexpected child
failure. Explicit `OnGetVersion(...).Return(DefaultVersion)` cases preserve the
old child-error command sequence for replay of histories created before the
fix.

FF-022 workflow tests cover the replacement boundary. Two separately staged
downloads with one MD5 must run `HashVideo` exactly once and preserve both
popularity votes. If the first claimant exhausts three hash attempts, the next
claimant must hash its own staging object and reach vision without being marked
duplicate. Cancellation while that hash is pending must schedule no forensic,
cleanup, promotion, or finalization commands. A default-version case requires
pre-FF-022 histories to keep calling the registered VideoWorkflow child and
never add a direct download activity.

FF-041/FF-005 tests require ffmpeg's dense filter to apply grayscale and a
640-pixel area reduction before PNG serialization, require `HashVideo` to emit
the interval-specific version, and reject sequences shorter than the matching
window without an error retry. Workflow tests prove that deterministic rejects
skip vision, incompatible stored versions never compare, and pre-FF-041 blank
Temporal fields normalize to the legacy identity. The ordered migration
contract binds the newest file to `schema.sql`, rejects transaction control,
and records immutable checksums. Postgres integration removes fresh-schema
objects to model partial historical application, runs the real embedded chain,
and verifies repair plus the final stamp. FF-071 integration also proves that
cross-event/cross-fixture assets, shares, candidate credits, and supersession
links fail at the schema boundary; media/popularity/removal-state violations
fail independently. A migration preflight case seeds inconsistent historical
identity, requires a fail-closed result, and verifies that no ledger row leaks
from the rolled-back transaction.
FF-079 extends the manifest and migration chain with
`object_reclaimed_at`, its timestamp bound, and the completed/unreclaimed
indexes; the newest-file hash contract covers the resulting schema snapshot.

FF-102 tests keep media identity separate from raw-byte MD5. Fake-backed
ffprobe cases ignore descriptive tags and interleave while retaining packet,
timing, audio, and rotation differences. An opt-in real-media harness
(`FF_MEDIA_FINGERPRINT_CORPUS` plus `FF_MEDIA_FFPROBE`) checks local MP4 copies
without adding copyrighted clips to the repository. The separate
`FF_MEDIA_FINGERPRINT_HISTORICAL_DIRS` harness requires all sixteen reviewed
Raphinha/Cancelo MP4s, asserts four distinct encoded-media groups, and proves
each group's files have different raw bytes. It fails on missing members or
unexpected fingerprint splits/merges instead of merely logging results. It
is opt-in because the real clips and ffprobe binary are not in the CI image;
fake-backed invariants remain in the normal suite. Workflow tests require a
metadata-only follower to skip hash/vision and reuse its event's observed
asset; activity and Postgres tests require no second Garage copy, each
candidate's raw MD5, and an event-scoped uniqueness constraint. Missing probe
evidence falls back to the legacy raw-MD5 path. The migration chain must also
adopt the fresh schema snapshot idempotently.

The local unknown-duration follow-up pins one `media-v1` digest, tests
`media-v2` against metadata-only and final-frame-timing variations, rejects
missing end evidence, and extends the Postgres identity check to both
versions. A read-only real-clip check confirms the previous v1 value and
recovers v2 fingerprints from production fallback assets; no media is
committed to the test tree.

FF-034 workflow tests require candidate processing to launch even when every
observation-insert retry fails, while the failed attempt remains uncheckpointed
and the downstream checklist stays open. A separate case exhausts the terminal
UPSERT and proves EventWorkflow cannot complete. The default-version case
requires pre-FF-034 histories to retain `StoreCandidate` before launch and the
legacy best-effort `RecordCandidateOutcome` command sequence.

FF-050 unit coverage pins the typed Temporal workflow log envelope and
non-negative deterministic duration arithmetic. The existing EventWorkflow
suite exercises the instrumented search and candidate branches, so any added
workflow command or reordered behavior remains visible through its activity
and version assertions. `test/matchday_status_contract_test.go` syntax-checks
the operator script, checks environment and Firefox scope derivation,
requires natural-operation route and ESPN progress fields, and rejects
mutation statements or a status query without an explicit read-only transaction.

`PersistActivities` keeps promotion-tail tests for pre-FF-066 replay. They
prove that a compatibility rank failure after share insertion is repaired on
retry, an uncertain staging-delete response does not require a second source
copy, and old-path retries retain exactly one asset and share. FF-066 adds an
activity-tail test that commits the complete placement, deletes staging, and
then retries after the source disappeared without recopying. FF-083 adds a
losing-variant case that requires a deterministic retained copy and direct
supersession edge while forbidding immediate object reclamation. A
pre-existing deterministic asset with mismatched immutable storage identity
still fails closed.

FF-092 retains the [exact Mastantuono hash triangle](../internal/workflow/testdata/README.md).
The workflow regression covers all six arrival permutations, two restored
keeper orders, exact followers and recurrence, placement retry, event updates,
and DefaultVersion commands for both atomic and compatibility paths. Winning
bridge orders remain explicit characterization of the unchanged policy, not
an assertion of arrival-independent coverage. Offline Temporal SDK replay
against the saved Mastantuono and Lens histories also passes; these private
history exports are not committed test fixtures.

The FF-080 EventWorkflow test rediscovers the MD5 of a superseded asset and
requires one `CommitClipPlacement` against its restored live root, one
placement `event.update` plus one completion `event.update`, and zero hash,
vision, popularity-bump, or separate
terminal-outcome calls. Activity tests require recovery to retain both live and
retired MD5 aliases, including accepted variants with no public share, and
reject a three-node supersession cycle explicitly. A
production-derived domain regression preserves FF-081's non-transitive
pairwise quality evidence until a total cluster order is designed. The default
versions used by the existing suite continue to prove replay of the old
command graph. FF-085 separately proves a no-candidate workflow publishes its
durable `searching -> complete` transition, while its default-version test
retains the historical `PublishEventVideo` activity name and command count.

The native-video query regressions require fresh API v1/v2 operations to use
`filter:native_video`, while DefaultVersion histories and browser searches retain
`filter:videos`. Recovered v1/v2 operations preserve either saved filter and the
exact saved name terms, even when current API enablement is off. Builder tests
prove that changing the filter does not change name extraction or validation.
Both complete short package suites and the three retained SDK replay prefixes
(browser, API v1 and incremental v2) passed. These tests issue no paid provider
or model calls and do not establish live recall or GIF exclusion.

## Tier 2 — adapter integration (testcontainers)

Integration coverage currently includes `pg`, `s3`, `nats`, and `temporal`.
Each covered adapter spins its real container in the test process.

The pg recovery test verifies that `attempts_completed` advances monotonically
inside downstream metadata and that terminal versus observed candidate state,
including complete evidence, loads in stable discovery order. A second FF-034
case calls the terminal UPSERT without a prior observation row, retries it, and
requires one complete terminal row.

Placement integration tests use real Postgres to prove two retry boundaries.
An existing winner receives each candidate vote once and moves to derived rank
one without stored-rank repair. A new winner supersedes an incumbent, merges
its popularity once, moves all candidate attribution, retires the loser share,
and returns the same share on retry. Migration integration also requires first
adoption, idempotent retry, read-only application verification,
missing-baseline refusal, checksum drift refusal, and full rollback after a
deliberately failing DDL sequence.

FF-083 placement integration retains a losing observed node without minting a
share, records candidates against both immutable observation and live credit,
keeps aggregate root popularity retry-idempotent, and proves an exact
recurrence adds one observed candidate and one root credit. Public reads
continue to expose only the active root.

FF-092 adds an independent second keeper to that boundary. Real Postgres must
leave its asset and share untouched by losing-variant placement, preserve its
old source credits, and restore its own exact alias. A subsequent exact vote
changes only that keeper's popularity/rank, even when both placements retry.

Enablement mechanics:
- `--network=host` on the `test` make target — testcontainers-go
  connects to the containers by their exposed ports on host
- `/var/run/docker.sock` mounted into the test container so the
  test harness can start sibling containers
- Skip with `-short` (all testcontainers tests check `testing.Short()`
  at the top and skip)

Example — `internal/infra/pg/fixture_repo_test.go`:

```go
func TestFixtureRepo_StoreFromIngest_RoundTrip(t *testing.T) {
    if testing.Short() { t.Skip("integration") }
    pool, cleanup := testPGPool(t)
    defer cleanup()
    repo := pg.NewFixtureRepo(pool)
    // StoreFromIngest inserts; refresh and transition commands have focused cases.
}
```

`testPGPool` (test helper) spins a Postgres container with
`WithInitScripts(...)` pointing at `internal/infra/pg/schema.sql` —
the same schema file dev postgres mounts via
docker-entrypoint-initdb.d. Provides confidence that dev + test + prod
DDL are the same source.

## Tier 1.7 — Twitter service unit tests (`internal/twitter`)

By default the Twitter service tests run without Playwright or Firefox.
The opt-in `TestFirefoxPublicRenditionDOM` needs a disposable headless
image, no network or session mounts and `FF089_DISPOSABLE_BROWSER=1`.
It runs the actual DOM script against synthetic pages with media loads
disabled. It checks direct and child source elements, ambiguous ownership,
signed/opaque sources and posters. Separate tests cover same-scan hydration,
candidate persistence, retry identity and pending recovery. None establishes
live availability. `TestMediaRequestsStayAnonymous` checks that repeated
metadata and file requests do not send credentials or replay cookies.

Pattern: a `sessionBrowser` interface (`browser_iface.go`) abstracts
the browser operations Service depends on (VerifySession,
ReplaceCookies, GetCookies, Navigate). Tests inject `fakeBrowser`
from `auth_test.go` that lets each test set per-method behaviour +
inspect call counts under a mutex.

The files divide by responsibility:

- `cookies_backup_test.go` — fingerprint stability, value- and expiry-rotation
  detection, `auth_token` guard on write and read, strict domain filtering,
  concurrent writer/reader safety, and mtime advancement.
- `auth_test.go` — first-boot no-cookies, happy path,
  warm-path skip, forced-verify bypass, TTL expiry re-verifies, external reload
  (VNC-container-simulated), verify failure escalates to
  `StateUnauthenticated`, browser failure escalates to `StateFailed`,
  **five concurrent EnsureAuthenticated callers dedupe to 1 verify
  via warm-path**, `BackupCookies` fingerprint dedupe (unchanged
  cookies skip write), `BackupCookies` rewrite-on-rotation, all
  `/authenticate` + `/auth/verify` HTTP paths (POST-only guard,
  immutable reauth-config injection, fallback message), degraded-versus-
  unauthenticated classification, and cookie-persistence status evidence.
- `browser_cookies_test.go` — Playwright→domain cookie
  conversion: nil `SameSite` doesn't panic, `SameSite` preserved,
  round-trip stability.
- `search_test.go` — search helpers: tweet-ID + username
  URL extraction, truncated-snowflake detection, exclude-ID
  normalization, result age computation, `/search` HTTP guards
  (method-not-allowed, empty query, malformed JSON), search-URL
  builder, rune-safe truncation, promoted age-cutoff handling, equal-bound
  jitter, cancellation during jitter, missing-feed classification, timeline
  URL recognition, and bounded/query-free evidence.
- `search_window_model_test.go`, `search_window_test.go`, and
  `search_window_conformance_test.go` — offline rolling/fixed experiments with
  independent per-policy candidate histories, serialized experiment checkpoints,
  outage/delayed-start and partial-scan counterexamples, exact/unknown timestamp
  boundaries, and bounded-work checks. Conformance runs the real scroll loop on
  a fake `Page.Evaluate` seam; it does not start Playwright or test DOM selectors.
  See the [FF-091 evidence](./design/audits/twitter-search-window-2026-09-10.md)
  for the distinction between synthetic coverage and unmeasured live recall/cost.
- `search_fixed_window_test.go` and `search_window_http_test.go` — the implemented
  browser policy and actual HTTP handler with synthetic Page/Locator seams,
  including fixed-floor acknowledgement and guarded known-video early stops.

`internal/activity/twittermaintenance` tests verification without search,
blocked accounts, route skips and explicit feed, video and status-URL checks.
Temporal tests pin scheduled, explicit and pre-change activity inputs and
results. These offline tests do not establish live account or search health.

`internal/twitterauth` tests Firefox SQLite JSON conversion, expiry filtering,
the non-expired `auth_token` publication gate, compatible atomic backup output,
preservation of the prior backup on unauthenticated profiles, and `/health`
readiness. The release contract also pins `twitter-vnc` to
`docker/twitter-auth/Dockerfile` and rejects the retired Playwright VNC
environment flags. An isolated image smoke test proved Firefox-lock handling,
post-close empty-profile classification, native-row conversion, mode-0600
publication, and the secret-free ready status without a network or host mount.
A real raw-Firefox X login remains FF-059's dev acceptance probe; neither unit
tests nor the synthetic smoke claim that external proof.

`test/twitter_supervisor_test.go` exercises listener selection, normal closure,
bridge loss and both child failures with inert subprocesses. An offline dev
image check used a blank Firefox profile, obtained HTTP 101 and an RFB greeting
through a private socket, then verified clean browser exit leaves capture
without display listeners or a credential file. No external login was tested.
Fleet and activity tests reject session changes at search time, fail closed
without a verifier and distinguish events sharing a short alias.
Fleet tests reject stale session mounts on
running and stopped browsers; the Docker storage test also checks named-volume
reuse and release using only temporary resources. Browser-service tests require
both process loss and terminal replacement errors to notify the supervisor.

The mtime-detection cases deliberately cross one-second filesystem timestamp
granularity and dominate this package's unit-test runtime.

`TestStatusExposesBuildIdentity` also guards the Twitter `/status.build`
payload consumed by the production release verifier.

## Release and tooling contract tests

`internal/config/contract_test.go` derives the complete worker, API, and
Twitter variable sets from the same struct tags used at startup. It requires
every non-defaulted Go variable in `.env.example`, rejects stale template keys,
checks required Compose interpolation, and verifies that application services
route only owned explicit overrides. It also preserves the environment-scoped
Firefox network, worker-only `EVENT_ENV`, dev-only browser volume and
parent-directory cookie mount. Dev browser containers must not load `.env`.
The API profile test also supplies a malformed NATS setting and proves the API
ignores it while the worker rejects it. These tests parse repository files and
process-local environment only and are part of `make test-short`.

`test/release_contract_test.go` parses `docker-compose.prod.yml` as data. It
requires worker, API, Twitter, and Twitter VNC to receive `GIT_SHA`, `BUILT_AT`,
and `IMAGE_TAG`; it also requires the worker's `FIREFOXFLEET_IMAGE` to carry the
same immutable tag. It also multiplies fixed worker replicas, per-worker
ffmpeg slots, and per-process threads, requiring the result to equal the
declared 32-thread stack budget. The test requires explicit worker environment
overrides, so `.env` defaults cannot silently multiply across replicas. This
test is in `make test-short` and performs no Docker or production operation.
Shell syntax is checked separately with
`bash -n scripts/deploy-prod.sh`, and Compose interpolation is validated with
synthetic identity values plus `docker compose ... config --quiet`.

`test/tooling_contract_test.go` derives the declared Go and golangci-lint
versions from the Makefile, requires exact semantic versions, and checks every
Go build stage against that declaration. It also prevents `air@latest` and
golangci-lint `latest` from returning and requires the fast/full hook targets.
The contract is part of `make test-short` and does not invoke Docker.

## Tier 3 — synthetic end-to-end scenarios

YAML scenario harness lives at [`test/`](../test/) with
scenarios under `test/scenarios/<suite>/<name>.yaml`. Design in
[`proposals/test-corpus.md`](design/proposals/test-corpus.md).

**How it works** (recap):
- One testcontainer Postgres per test binary run (shared across
  scenarios via TRUNCATE between)
- One httptest.Server mocking api-sports.io (reconfigured per scenario
  via SetResponses)
- One `testsuite.WorkflowTestSuite` per scenario (in-memory Temporal)
- Real workflow + activity code executed against the real pg
- Activity clock injected from scenario's `manual_date` for
  determinism

**Enforcement — git engineering gates** (installed via `make hooks`, which sets
`core.hooksPath` → [`.githooks/`](../.githooks/)): `pre-commit` runs
`make check-short` (format, tidy, vet, lint, compile, and unit tests);
`pre-push` runs the full `make check`, adding integration/testcontainers and
this scenario suite. The pre-push gate is what would have caught the enum-refactor
scenario rot (red since `d123404`) the day it landed rather than weeks
later. Host-agnostic (local git, not tied to any forge); each clone
activates once with `make hooks`. Bypass only with `--no-verify`.

The root gates discover tracked and ordinary untracked Go files through Git,
then run each visible `go.mod` as an independent module. Gitignored forensic
directories such as `scratch-audit-*` remain runnable evidence but are not
product packages. Go still applies the active build tags within that bounded
source set. Module tidiness is checked in a temporary Git-visible source
snapshot, so an ignored experiment cannot change dependency metadata. This
also means a new nested Go service enters every engineering gate as soon as
its `go.mod` and source are created; no hard-coded Makefile target is required.

**Suites** (each a subdirectory under `test/scenarios/`):
- `basic/` — happy paths, sanity checks
- `debounce/` — symmetric counter behavior (increment, decrement, cap,
  floor, threshold flip)
- `faults/` — API 500, timeout, rate-limit
- `edge_cases/` — postponed, hat-trick, halftime, FT-completion,
  scorer refinement, red card, and score/event reconciliation

The corpus itself is the scenario inventory. Its suites cover ingest, symmetric
debounce, vendor failures, postponed/half-time behavior, multi-event identity,
unknown-player refinement, terminal completion, and tracked card types. Do not
copy its filenames or counts into this ledger; add the YAML and its assertions
in the same change as the behavior.

FF-014 adds two complementary score/event cases: a retained goal omitted from
the provider array while the score still requires it, and a played terminal
score containing a goal that was never observed. The removal guard preserves
the retained goal in both cases.

FF-063 advances both cases through the one-hour terminal grace. The first keeps
its durable inventory and completes after its events settle; the second also
completes rather than polling forever, with false parity retained as audit
evidence. Unit and Postgres truth tables cover first-observation persistence,
non-terminal reset, the exact time boundary, named events mid-debounce, open
downstream rows, unknown-player placeholders, exceptional statuses, and `PEN`
without a decided shootout. The fresh-terminal ingest scenario proves its
historical direct-complete path still leaves `terminal_observed_at` null. API
tests prove new rows use terminal observation for recency while legacy rows
fall back to completion.

FF-029 is covered below the scenario layer because it is an HTTP-adapter and
activity-retry contract: adapter tests distinguish syndication metadata 403
from CDN byte-download 403, the activity test preserves the terminal/transient
split, and the workflow test requires all four transient download attempts.
FF-060 extends those layers: adapter tests type invalid responses and stream
failures, activity tests decode bounded resolve/download/probe/staging detail,
and EventWorkflow tests require the terminal candidate JSON while a version
test preserves the pre-FF-060 payload.

FF-089's [shared rendition tests](../internal/workflow/event_rendition_test.go)
cover groups merging during hash and vision, raw MD5 attribution, independent
fallback on download/hash errors, deterministic rejections, staging cleanup,
later scans, different tags and duration hints, metadata-only candidates
and the old Temporal version. All media and discovery activities are mocked.

FF-089's offline `TestMediaRequestsStayAnonymous` sets a synthetic cookie on
both metadata and media responses. Repeated requests to the same test origin
must send neither cookies nor an Authorization header.

FF-089's opt-in `TestLive_PairedMedia` in
[`video_live_test.go`](../internal/infra/syndication/video_live_test.go)
compares two independent paths for the same accepted candidate. Supply its
`LIVE_TWEET_URL`, allowlisted `LIVE_TWITTER_MP4` and hex `LIVE_RAW_MD5` under
the `live` build tag. The direct subtest streams up to 96 MiB into a digest,
without storing the clip. The metadata subtest resolves the tweet separately.
A denial in one subtest does not short-circuit the other. No browser session,
paid query, model or database connection is required by the test.

FF-089 adds local HTTP regressions for the literal plain-text geographic
denial, media-type parameters, empty/unknown/non-text/oversized/truncated
responses, and unchanged HTTP 200/429 behavior. An internal reader test proves
the 256-byte-plus-overflow bound; a stalled response proves the separate
two-second read deadline without canceling its parent. Tests also exclude raw
denial bodies and signed URL data from denial errors. Activity tests require
scratch cleanup and skipped probe/staging; EventWorkflow tests require one
download and durable `rejected/cdn_geo_restricted` with no hash or inference.
Existing unknown-CDN-403 workflow tests still require four attempts. These
tests use no production, external service, or model capacity.

FF-087 tests fault each vision stage and round-trip its allowlisted details
through Temporal's failure converter. Workflow regressions cover timeout
precedence, malformed/old detail, permanent versus transient attempts, matching
representative/follower evidence, cleanup, correlated logs, and the pre-FF-087
null payload. A real-Postgres test retries terminal writes for both previously
observed and terminal-first candidates. Local HTTP tests hold the only LLM
slot, distinguish queued from active calls, cancel a waiter without sending
HTTP, and verify request timeouts and gauge release without a live model.

FF-012 similarly spans three unit layers: the LLM adapter types malformed 2xx
JSON, `ValidateClip` marks all permanent model/config/response sentinels
non-retryable, and WorkflowTestSuite proves permanent vision failure runs once
while transient failure runs the configured three attempts.

FF-030 has a pure domain regression for the rank comparator's final share-ID
tiebreaker. It asserts both directions and preserves equality for one identical
share, so an unordered repository read cannot change a complete tie.

FF-031's domain regression supplies an unknown API minute with both visible and
absent broadcast clocks. Both valid soccer cases remain unverified with no
matched minute, while non-soccer and screen-recording gates still reject.

FF-057 covers both live scorebug families: the Abdelkarim API-30′ event with a
`28:56 1H` sampled clock, and the Zizo API-51′ event with a reset `05:25 2H`
clock. Domain tests require the latter to normalize to absolute minute 50,
retain continuous `50:25 2H` and reject an explicit `05:25 1H` conflict.
The September 17 regression now rejects the same low clock when period
evidence is absent, superseding the original soft-keep expectation. It covers
H2, ET1 and both ET2 reset conventions, including allowance fields that must
not act as period evidence. The actual Yamal 44:xx observations reject for
89′ while preserving raw readings; one independent continuous 88:xx sample
still verifies under the unchanged any-match rule.
Parser tests retain compact-stoppage period provenance. Activity tests pin the
nullable period schema and normalized readings; WorkflowTestSuite requires all
three raw observations and readings in a clock reject's `outcome_detail`.
Exact-boundary cases require `45:25 2H` to verify against either API-46′
continuous time or API-90′ reset time, and `15:10 ET2` against either ET2
convention, while retaining the unchanged ±1 tolerance. The candidate-replay
Postgres integration test proves exact selection, transactional checklist
registration, prior-verdict preservation, terminal-detail merging, retry
idempotency, workflow-identity drift rejection, JSON-null outcome handling,
exact malformed-envelope normalization, and post-run verification.

The offline [clock-tolerance audit](../scripts/audit_clock_tolerance/README.md)
replays saved vision inputs/frames through the actual evaluator at ±1 and
zero. Strict mode refuses recorded-baseline drift; `--replay-current` retains
original verdicts and reports evaluator changes separately. Its unchanged v1
corpus now pins the single Wöber policy change under v2, deduplicated run counts
and tolerance changes. Separate constructed controls
preserve the Abdelkarim lower-edge counterexample, Mastantuono cross-admission,
Lens compilation, frozen stoppage, reset-period and no-clock boundaries.
Malformed inputs, conflicting exports and baseline drift fail; missing frames
are excluded, never synthesized. This changes no production validation rule.

The [broader review controls](../scripts/audit_clock_tolerance/review_test.go)
keep eight agent-read original-media clock cases separate from historical
model observations. They demonstrate both useful replay losses and non-goal
rejections at zero tolerance. The original FF-094 characterization is now a
target regression: the allowance must preserve the running clock, verifying
the Fernández ordinary-time control at ±1 and rejecting the wrong stoppage
target at both tolerances.

The [isolated frozen-clock audit](../scripts/audit_frozen_clock/README.md)
compares naive soft acceptance with preservation of the period-ending lower
bound. A retained Nico model-output regression prevents softening a clearly
wrong-time rejection. Constructed tests cover allowances, all period/reset
boundaries, mixed/reversed/missing readings, content gates and unchanged
non-targeted parser paths. Input drift and explicit exclusions are tested;
the public projection pins current filtering/ranking at fixed scores and roots,
not graph reselection. Its `--replay-current` mode compares the full implemented
current evaluator with immutable recorded verdicts and lists affected selected assets
without claiming a graph/support projection. The original strict experiment
refuses v1 baselines that no longer reproduce; its results remain historical.

FF-094 domain regressions cover literal seconds, invalid complete syntax,
compact stoppage, redundant/misassigned auxiliaries, all continuous/reset
period-end boundaries, unpinned lower bounds, and unchanged single-match,
reversed-frame and repeated-frame admission. Activity tests require current
provenance on every new outcome; workflow tests preserve absent provenance on
old rejection payloads. Accepted v1/v2 evidence is validated structurally, never
reinterpreted. The [fixed-image benchmark](../scripts/benchmark_clock_prompt/README.md)
uses an explicit model-call opt-in and records literal/context prompt results;
its [September 15 report](./design/audits/clock-normalization-implementation-2026-09-15.md)
includes the remaining OCR/content errors and natural-footage coverage gaps.

The benchmark's `period-labels` comparison preserves its frozen pre-promotion
baseline and original experimental period instruction. `current` uses the
exact runtime prompt once per sample. The follow-up path preserves literal
label replies and deterministic Go normalization. Runtime requests exact zero
through the real LLM adapter; tests distinguish omission from zero at HTTP,
reject invalid values before a request, preserve raw labels in activity and
evidence output, read old normalized observations, and reject the retired
field from new model responses. The exact prompt/schema/adapter completed 39
bounded calls without transport or schema failure. The retained smallest-
positive-float screen proves that workaround is not equivalent for Gemma 4
12B. Code-native SVG controls distinguish ordinal/superscript half
labels, ambiguous digits, announced time and elapsed secondary timers. Four
original-media controls remain separate from diagrams. Optional gold timing
fields never enter model requests; differences include literal annotation loss.
Barcelona's two September 17 admissions have distinct regressions: Yamal's
unsupported offset now rejects; Jesus's matching-clock/wrong-match result
remains a documented limitation, not a desired semantic outcome. An offline
test replays all 52 archived v2 responses without images or model calls. V3
changes the two Yamal and two unlabelled-reset control verdicts. V4 also
verifies the two Maitland-Niles `95:xx +5` observations as second-half stoppage;
all remaining evaluations retain their archived expectations.

FF-097 regressions first fail against v3, then verify Gueye's two saved clock
sequences and all four ending periods under v4. They reject the same Gueye
readings for a second-half event, preserve explicit conflicts, invalid/zero
allowances, unsupported offsets and out-of-window clocks, and pin recognition
bounds independently of allowance size. Tests retain minute-only precision,
secondary non-addition and longer labelled stoppage. An activity test preserves
the original null period separately from inferred 1H and stores v4 provenance.
Old v3 evidence remains structurally valid without changing its verdict.
The [implementation replay](./design/audits/running-stoppage-period-2026-09-17.md#implementation-and-verification)
compares the deployed and local evaluators on the same exported observations;
candidate-post counts are not unique footage or semantic correctness labels.

FF-032 makes the LLM mock's captured-request buffer concurrency-safe. The
adapter's concurrency-cap test now exercises parallel handlers without racing
inside the harness, so `make test-race` remains a trustworthy release gate.

**Run:** `make test-corpus` — runs just the harness. `make test`
includes it. `make test-short` excludes it (no docker).

The dev-only programs under [`scripts/`](../scripts/) cover real adapter and
workflow paths that the deterministic suite cannot. Read the program before
running it; several contact API-Football, Temporal, Garage, Twitter, or the
Docker daemon.

## Running tests

The main make targets are Docker-mounted; no host Go installation is required:

```
make check-short  # every fast commit gate; no testcontainers
make check        # every gate, including integrations and scenarios
make test-short   # pure-Go + httptest tiers; no testcontainers
make test         # full suite including testcontainers and scenarios
make test <pkg>   # selected package
```

`test-short` and `test` remain focused test runners. `check-short` and `check`
are the authoritative engineering gates used by Git hooks. Root build, test,
vet, lint, format, and tidy targets cover all Git-visible Go modules; a nested
module's own Makefile remains available for focused work.

## Coverage floors

Plan §12 called for per-package coverage floors. The
[2026-08-17 independent audit](./design/audits/audit-2026-08-17-codex.md#prior-audit-disposition)
rejected a global percentage as an implementation target: integration-only
adapters make package percentages misleading, and a number does not prove the
changed invariant. Each issue adds boundary-specific regression coverage while
the gates continue to require all tests to pass.

## Cross-refs

- Plan §12 — [rebuild-plan.md §12](design/rebuild-plan.md#12-testing)
- Adapter test template — [architecture.md § Adapters](./architecture.md#adapters--as-shipped-template)
- Workflow test pattern — [orchestration testing](./orchestration/testing.md#testing-shape)
- Live smoke scripts — [`scripts/`](../scripts/)
