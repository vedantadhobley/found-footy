# architecture.md — Go rebuild ledger

**Purpose.** This doc records **what has actually shipped** in the
Go rebuild — the concrete tree, which packages have real code vs
which are stubs, which adapters are live, which domain packages have
what. It's the ledger against which [`../rebuild-plan.md`](design/rebuild-plan.md)
is the intent.

The deployed, default-off [FF-114 exact-media observation slice](./vision-observations.md)
adds domain request/result/binding contracts, one PostgreSQL generation table,
durable candidate receipts and versioned observe/read activities on the existing
worker queues. It shares generic inference only, never event verdicts or public
selection. The compatible API/worker release at `d35e5bdb` preceded activation
under the original fixed-12B policy. The [Qwen contract](./decisions/2026-12-09-qwen-production-ocr.md)
now governs model identity. Code defaults remain off;
natural cache-hit acceptance is pending.

The deployed [media discovery](./media-discovery.md) adds stable candidate
references, optional ESPN intake and source-aware resolution inside existing
discovery/video packages. ESPN media is enabled in production; the code default
remains off. No new service, workflow type or public endpoint is introduced.

FF-109's [explicit discovery route](./decisions/2026-12-22-discovery-route.md)
pins the route on the deployed per-operation checklist. Worker
configuration chooses a default; PostgreSQL binds the selection and the live
policy atomically. EventWorkflow restores them before dispatch. No other
producer needs to implement the API paging protocol.

Production selects [Firefox](./twitter-service.md) for new X searches.
Neither paid API is selected. The retained [API path](./twitter-api.md) pins
one vendor per natural live operation. `internal/infra/twitterapi` maps each
vendor's explicit Latest response to the same page. Postgres shares per-account admission/
cooldowns and keeps page receipts, pinned budgets and owner/revision CAS in
downstream JSON metadata.
The existing EventWorkflow and candidate pipeline consume these pages; no new
service, queue or workflow type is introduced.

The [incremental live collector](./twitter-api.md#incremental-collector--enabled-for-new-natural-events)
adds pure v2 range/state transitions, three page activities and a versioned
EventWorkflow producer. It reuses that same PostgreSQL lane and account gate;
natural/operator purpose and enabled/disabled policy are pinned in checklist
metadata. No search schema migration or new runtime service is added. Existing
candidate processing and old source protocols stay intact. It shipped as
`18ff63a3` for natural API events; code defaults remain off. See the
[migration-free worker rollout](./operations/twitter-live-rollout-2026-11-26.md).

The deployed source-pinned operator replay selects one exact prepared operation
and can run its reviewed trial with global API admission off. Shared
`ReplaySearchSource` wire values and verified checklist recovery carry the choice;
the operator does not parse an API credential or provision Firefox for that
explicit source. Replay identity
checks no longer confuse mutable search counters with immutable operation
identity. See the [decision](./decisions/2026-11-23-replays-pin-search-source.md).

The November 24 [worker release](./operations/fixture-freshness-rollout-2026-11-24.md)
used `eaa142bd` with API `942f2a21`. See the [deployment ledger](./deployment.md#compose-files)
for later releases.
ESPN owns football acquisition and the
three native schedules are enabled; legacy source schedules remain paused. The
[source-cutover ledger](./operations/football-source-cutover.md) records the
reviewed bindings, schema and enforce/on native permission. This is separate
from the legacy provider collector's earlier shadow rollout. The FF-113
[metadata blank-fill change](./decisions/2026-11-24-native-metadata-fills-ignore-reader-lifecycle.md)
introduced at revision `86d77fab` and the
[schedule-freshness follow-up](./decisions/2026-11-24-native-fixture-freshness-follows-published-inventory.md)
are deployed; completed-row repair remains unapplied.

If code and plan diverge, the divergence is logged in
[`../decisions.md`](decisions.md) with a date and reason. If code
and plan match, no entry — silence == alignment.

**Update rule.** Every commit that adds/removes a package, changes
an adapter shape, or lands a new domain type updates this doc in
the SAME commit. Not the next commit. Same commit.

## As-shipped tree

```
found-footy/
├── cmd/                                 deployable binaries; each imports from internal/
│   ├── api/main.go                      ✓ Chi read surface (SSE is vedanta-systems')
│   ├── found-footy-ops/                 ✓ FF-101 event replay; dry-run-first native access recovery and reviewed cutover preparation (PostgreSQL only)
│   ├── migrate/main.go                  ✓ FF-013 explicit ordered/checksummed Postgres migration command
│   ├── twitter-auth/main.go             ✓ FF-059: raw-Firefox cookie-capture/status process
│   ├── twitter/main.go                  ✓ T/a+T/b+T/c: real Playwright-Go service (ephemeral profile + idle-CPU prefs)
│   └── worker/main.go                   thin executable; delegates worker composition to internal/app/worker
├── internal/
│   ├── contract/auditlog/               ✓ FF-070 typed semantic-transition kinds, payloads, and immutable Postgres audit records
│   ├── contract/discovery/              stable EventWorkflowInput + CandidateEvidence shared across workflow, activity, and persistence boundaries
│   ├── contract/eventpresentation/       ✓ FF-100 provider-independent event state, kind, label, side, and provisional timeline scores with local ambiguity guards
│   ├── contract/fixturepresentation/     ✓ FF-077/FF-100 REST/NATS status projection plus normalized competition round/order metadata
│   ├── contract/twittersearch/           ✓ FF-061: one browser/HTTP/activity wire contract for classified search states, evidence, and video refs
│   ├── contract/footballfeed/            ✓ native queue identity, compact wakes and acknowledged publication projection
│   ├── domain/                          active domain logic only
│   │   ├── football/                    ✓ normalized observations + typed source identities + pure continuous incident evidence/planning; used by deployed native runtime
│   │   ├── footballhealth/              ✓ native fixture causes and time-spaced whole-source health/recovery; deployed independent source/authority evidence
│   │   ├── fixture/                     ✓ D1: model + State + Repo + tests
│   │   ├── event/                       ✓ D2: model + State + Repo + tests
│   │   ├── video/                       ✓ D3 + V/2 + V/3a + FF-041 + FF-066: model + repos + atomic placement contract + read rank + versioned perceptual dHash + tiered Match + hard-filter + tests
│   │   ├── alias/                       ✓ canonical-team record + shared text operations; resolver removed 2026-08-16
│   │   ├── team/                        ✓ TrackedTeam set — tracked-teams-cache ingest filter (team.go + repo.go)
│   │   ├── providerintegrity/            ✓ FF-075 typed evaluator, durable health/recovery state, and immutable guarded mutation commands
│   │   ├── discovery/                   ✓ Query builder + explicit workflow-owned candidate states
│   │   │   ├── doc.go                   Package doc — query construction, URL extraction, source scoring
│   │   │   ├── candidate.go             observed/in-flight/terminal ownership vocabulary
│   │   │   ├── query_builder.go         BuildTwitterQuery, ErrEmptyQuery, ErrEmptyPlayerName (D1/D4b/D4c/D4d/D7 per twitter-search-query.md)
│   │   │   └── query_builder_test.go    name, particle, dedup, fallback, and safeguard cases
│   │   └── vision/                      ✓ D5 (2026-07-28): clock.go + evaluate.go + schema.go + tests — clip-clock validation, wired into EventWorkflow consumer
│   ├── infra/                           live infrastructure adapters
│   │   ├── pg/                          ✓ S2 + FF-013/FF-066/FF-070/FF-071/FF-075/FF-084/FF-101: pool + instruments + ordered gates + guarded operator replay + provider health/atomic mutation repos + event-serialized candidate/removal and placement/audit + relational identity constraints
│   │   │                                ✓ FootballSourceRepo: source fences, ordered evidence, durable acquisition holds, source/authority health and atomic native transitions; deployed owner caller
│   │   │                                ✓ audited access recovery revokes one exact reader refusal without changing authority/health; operation receipts reuse event_log
│   │   │                                ✓ reviewed cutover: consistent read-only plans and applied atomic parent/fixture binding + never-played transfers; one global event_log receipt
│   │   │                                ✓ legacy writer/health source fences before mutation/cached effects; explicit source-scoped poll selectors, generic history unchanged
│   │   │                                ✓ FootballIdentityRepo + fenced native creation; typed entity refs/allocation and nullable native event reads, used by native owner/import
│   │   │                                ✓ native fixture import: source-aware allocation/origin and explicit competition priority; FF-113 shares guarded unplayed schedule writes and removes the refresh cutoff
│   │   ├── nats/                        ✓ S3: client + instruments
│   │   ├── s3/                          ✓ S4: Garage client + instruments
│   │   ├── llm/                         ✓ S6: OpenAI-compatible client + typed errors + Chat
│   │   ├── temporal/                    ✓ S5: Client (with workerShutdownTimeout) + Worker
│   │   ├── apifootball/                 ✓ S7 + O1a + FF-075: /status + typed /fixtures contract, exact by-ID coverage, and missing/null/empty event distinction
│   │   ├── espn/                        ✓ native decoder, bounded schedule discovery and Fastcast reader; selected production football source
│   │   ├── twitter/                     ✓ classified HTTP Search + forced-Verify client for the Go Twitter service + mock-backed tests
│   │   ├── twitterapi/                  ✓ FF-109: fixed-origin vendor adapters, shared HTTP client, typed failures and secret-free instruments
│   │   ├── syndication/                 ✓ S7 + T/f: FetchJSON + ResolveVideo/Download (cookieless mp4) + typed taxonomy + tests
│   │   ├── event/                       ✓ N1+N5+FF-077/FF-085 NatsPublisher — 3-subject live-feed (fixture.status/update, event.update) + Envelope + source config + golden tests
│   │   ├── ffmpeg/                      ✓ V/1 + FF-005: probe + bounded-grayscale single-pass dense extraction + faststart + semaphore + typed taxonomy + tests
│   │   └── firefoxfleet/                ✓ #160 + FF-001: per-event Firefox provisioner via Docker API — Compose-network-scoped daemon names/ownership labels/count/list/reap/release; stable event-only network alias keeps workflow addressing registry-free; idempotent lifecycle + two-fleet/one-daemon tests
│   ├── workflow/                        shipped Temporal workflows
│   │   ├── ingest.go                    ✓ O1c: legacy IngestWorkflow; not registered in selected ESPN mode
│   │   ├── active_poll.go               ✓ O2: legacy ActivePollWorkflow (30s IntervalSpec); not registered in ESPN mode
│   │   ├── staging_poll.go              ✓ O2: legacy StagingPollWorkflow (*/15 cron); not registered in ESPN mode
│   │   ├── twitter_maintenance.go       ✓ FF-058/109: six-hour session verification; opt-in search check
│   │   ├── football_feed*.go            ✓ deployed fixture owner: precise deadlines, durable acquisition recovery and independent existing effects
│   │   ├── football_ingest*.go          ✓ deployed ingestion + fast/slow tracking controllers; native schedules enabled
│   │   ├── event.go                     ✓ #164c + FF-022 + FF-034 + FF-061: per-goal producer, classified usable/outage budgets, immediate candidate launch, durable recovery
│   │   ├── event_twitter_api.go         ✓ FF-109: enabled page producer, durable receipts and workflow-owned waits; source-pinned replay support
│   │   ├── event_pipeline.go            ✓ shared Selector state, deterministic contexts, live-asset/canonical-exact restoration, and construction
│   │   ├── event_pipeline_intake.go     ✓ candidate launch, event-scoped exact-media ownership, hash claimant failover, and consumer loop
│   │   ├── event_pipeline_validation.go ✓ vision, category-scoped perceptual dedup, winner selection, and legacy replay dispatch
│   │   ├── event_vision_failure.go      ✓ bounded failure decoding; final Temporal timeout overrides prior-attempt detail
│   │   ├── event_pipeline_placement.go  ✓ FF-066/FF-067 atomic accepted-candidate placement, removal gate, attribution, supersession, and invalidation
│   │   ├── event_pipeline_effects.go    ✓ promotion, supersession, publication, cleanup, and terminal candidate durability
│   │   ├── event_pipeline_selection.go  ✓ FF-081 current-state replacement, split aliases, and stable incumbent order
│   │   ├── telemetry.go                 ✓ FF-050: typed replay-aware EventWorkflow lifecycle/search/candidate/publication timing envelope
│   │   └── video.go                     ✓ #165: pre-FF-022 VideoWorkflow child retained for Temporal replay; shared download/hash activity contracts
│   ├── activity/                        activity packages + shared heartbeat helper
│   │   ├── footballfeed/                ✓ deployed reader/PG bridge, compact lifecycle/health/publication and fresh source-fenced discovery dispatch
│   │   ├── footballingest/              ✓ deployed native roster cache, schedule/import boundaries and guarded owner assurance
│   │   ├── ingest/                      ✓ retained legacy config, roster, guarded monotonic fixture fetch/store, and canonical-team placeholder activities
│   │   │   ├── activities.go
│   │   │   ├── tracked_teams.go / fetch.go / categorize.go / aliases.go
│   │   │   ├── espn.go                  isolated native import acceptance helper; not the deployed footballingest activity package
│   │   │   └── focused colocated test files by responsibility
│   │   ├── retention/                   ✓ FF-079 completed-date cutoff and unreclaimed-asset worklist planning
│   │   ├── monitor/                     ✓ shared deps/config plus activation, health collection, guarded reconciliation, provider-observation translation, event identity, and failed-only spawn recovery
│   │   ├── discovery/                   ✓ shared config/classified search plus candidates.go durable candidate/search recovery and completion.go checklist closure
│   │   ├── video/                       ✓ DownloadAndStage with bounded failure detail, versioned/minimum-length HashVideo, live-asset recovery, atomic placement with removed-event cleanup, compatibility persistence, and teardown
│   │   ├── vision/                      ✓ staged-clip frame extraction + model-backed validation
│   │   ├── fleet/                        ✓ #160: ProvisionFirefox / ReleaseFirefox / ReapOrphanedFirefox / InstanceAddr — thin Temporal-activity wrapper over infra/firefoxfleet; nil-Fleet no-op when fleet disabled (FIREFOXFLEET_ENABLED=false)
│   │   ├── livefeed/                     ✓ publish-activity boundary for all NATS live-feed emits
│   │   ├── twittermaintenance/           ✓ FF-058/109: forced auth/cookie sync, optional search probe
│   │   └── heartbeat/                    shared time-based activity heartbeat loop
│   ├── api/                             ✓ Chi bounded/batched read API over Postgres + S3 with case/accent-insensitive public search; no NATS/Temporal dependency; SSE is vedanta-systems'
│   ├── app/worker/                      ✓ composition + source-exclusive clients/workflows, read-only DB/Temporal gates, initially paused native schedules and default-off enforcement-only mutation permission; production enabled explicitly
│   ├── bootstrap/                       ✓ S1 + FF-026 (NOT IN PLAN — see decisions.md 2026-07-07)
│   │   └── bootstrap.go                 Deps + LIFO closer registry; fail-fast metrics/health listener; shared binary lifecycle
│   ├── config/                          ✓ S1 + FF-035/FF-079: binary profiles, worker source selection/selected-adapter parsing, shared history policy, validation, and env/Compose contract tests
│   ├── observability/
│   │   ├── vocabulary/                  ✓ S1: typed Module + Action enums
│   │   ├── logging/                     ✓ S1: slog Emit() + TestEmitter for unit tests
│   │   └── metrics/                     ✓ S1: Prometheus registry helper
│   ├── twitter/                         Twitter *service* (browser + auth + scrape); imported by cmd/twitter
│   │   ├── browser.go                   ✓ T/a + FF-017 + FF-061: Firefox context, pre-navigation observers, cookie/session operations, and critical-child exit signal
│   │   ├── browser_iface.go             ✓ T/b: sessionBrowser interface — auth flow testable without Playwright
│   │   ├── stealth.go                   ✓ T/a: navigator.webdriver / plugins / permissions patches
│   │   ├── service.go                   ✓ T/a + T/b + FF-017 + FF-058: state machine, degraded evidence, browser-loss watcher/audit, cookie-operation status, /health, /status
│   │   ├── account.go                   ✓ FF-109 local: credential-free shared headless account stop
│   │   ├── auth.go                      ✓ T/b + FF-058: warm/forced verification, cookie reload/writeback evidence, /authenticate, /auth/verify
│   │   ├── cookies_backup.go            ✓ T/b + FF-058: full-shape Fingerprint, strict-domain atomic backup, mtime, auth_token guard
│   │   ├── search.go / search_evidence.go ✓ T/c + FF-051 + FF-061: POST /search, bounded DOM/timeline classification, local age cutoff, cancellable scroll/extraction
│   │   ├── search_accounting.go          ✓ FF-038: bounded passive request accounting, no routing or admission
│   │   └── *_test.go                    cookie, auth, browser-conversion, and search tests
│   ├── twitterauth/                     ✓ FF-059: read-only Firefox SQLite capture, strict publication gate, and health/status service
├── docker/twitter/                      ✓ headless Playwright search image; no VNC packages or runtime branch
├── docker/twitter-auth/                 ✓ FF-059: raw Firefox ESR + Xvfb/noVNC image and container-local supervisor
├── scripts/matchday-status.{sh,sql}     ✓ FF-050/FF-060: environment-scoped, SELECT-only match-day and download-failure snapshot
├── migrations/                          ✓ FF-013 immutable ordered SQL chain + embedded FS; newest target hash must match the fresh schema snapshot
├── scripts/                             dev smoke/probe programs plus guarded operator tools
│   ├── smoke_repos/main.go              ✓ live pg + repo smoke test (dev only)
│   ├── trigger_ingest/main.go           ✓ live IngestWorkflow trigger (O1d verification)
│   ├── smoke_fleet/main.go              ✓ #160: live per-event fleet smoke — provision→healthy→release one instance (dev only; needs docker.sock + dev network)
│   ├── replay_clock_rejects/main.go      ✓ dry-run-first clock-reject repair through normal EventWorkflow; supports exact event/candidate allowlists
│   └── smoke_prod_perms.sh              ✓ non-root prod image perm smoke (fleet + video scratch write paths)
├── test/                                ✓ YAML-driven scenario harness
│   ├── harness/                         ✓ testcontainer pg + mock apifootball + assertion engine
│   ├── scenarios/                       ✓ YAML corpus organized by suite
│   │   ├── basic/                       ✓ happy paths
│   │   ├── debounce/                    ✓ counter and removal scenarios
│   │   ├── faults/                      ✓ vendor-failure scenarios
│   │   └── edge_cases/                  ✓ lifecycle edge cases
│   └── scenarios_test.go                ✓ corpus runner (iterates YAML files)
├── caddy/found-footy.caddy              non-loaded reference; live routes are owned by the proxy repo
├── docker-compose.dev.yml               ✓ dev stack; air hot-reload on all 3 Go binaries
├── docker-compose.prod.yml              ✓ runs the GO codebase — LIVE prod as of the 2026-08-15 Python→Go cutover
├── Dockerfile / Dockerfile.dev          ✓ multi-stage prod + air-based dev; prod image also carries inert migrate and found-footy-ops entrypoints
├── go.mod / go.sum                      ✓ Go 1.25 (bumped from 1.23 for air compat)
├── Makefile                             ✓ build/test/test-short via docker run
└── docs/                                see docs/README.md for routing
```

Legend:
- `✓` — shipped, with tests where the boundary permits deterministic coverage
- `⊘` — explicit stub or unused extension point
- No marker — not part of the rebuild (Python-era or config)

The [reviewed cutover operator](./operations/football-source-cutover.md#reviewed-identity-and-never-played-preparation)
covers all noncompleted fixtures plus completed fixtures in an explicit import
window of at most fourteen days. The manifest pins canonical home/away/competition
IDs, source identity/evidence and expected authority epochs. One transaction
binds existing parents and completed fixtures without changing completed ownership,
and transfers only reviewed never-played legacy fixtures. It allocates no canonical
IDs and rewrites no names, priorities, public IDs, events or media. Existing transfer
policy can activate due staging fixtures or demote overdue NS/PST fixtures; it starts no
reader or workflow. The approved schema/backfill and version-2 binding batch
were applied to production on November 19–20. Runtime release and native
schedule enablement followed as separate approved actions, recorded in the
same source-cutover ledger.

## Domain packages — as-shipped shape

Football, football health, provider integrity, fixture, event, video, alias,
vision, team, and discovery carry implemented logic. Alias placeholders and the
tracked-team cache below describe retained legacy ingestion; native ingestion
uses source identities and its own membership storage.
Unused session, text-analysis, tracing, use-case, test-helper, and parent
activity placeholders were deleted under FF-045; new packages begin when a
caller and owned behavior exist. The richer packages loosely follow the
layout below (matching
[rebuild-plan.md §4](design/rebuild-plan.md#4-domain-model)), but it isn't
uniform — notably **only fixture + event have a `state.go`** (the rest aren't
state machines):

```
domain/<name>/
├── <name>.go               model type + New() constructor
├── state.go                state transitions (fixture + event only; others omit it)
├── repo.go                 Repo interface + ErrNotFound sentinel
└── <name>_test.go          unit tests — pure Go, no adapters
```

**Cross-cutting rule (audit-verified):** domain packages import nothing
from `internal/infra/*`. Repos are interfaces defined in domain;
implementations live in `internal/infra/pg/` and satisfy them
structurally.

### fixture domain (D1)

Core type `fixture.Fixture` with `State` (staging/active/completed),
API-mirror fields (`APIStatus`, `APIElapsed`, `APIExtra`, scores), derived
nullable winner state, and
domain-managed timestamps (`ActivatedAt`, `TerminalObservedAt`, `CompletedAt`,
`LastActivityAt`, `LastPolledAt`).

State transitions:
- `Activate(at) → active` (sets ActivatedAt, LastActivityAt)
- `Complete(at) → completed` (sets CompletedAt, LastActivityAt)
- `Reschedule(newKickoff, at) → staging` (clears ActivatedAt; for PST/moved fixtures)
- `UpdateFromPoll(status, elapsed, extra, scores, at)` — refreshes API-mirror
  fields and LastPolledAt, starts/preserves a terminal observation, or clears
  it on a successful non-terminal response without changing state
- `UpdatePenalty(home, away)` — exactly mirrors nullable shootout state
- `UpdateResult(providerHome, providerAway)` — derives ordinary/AET winners
  from score and PEN winners from the shootout; exceptional terminal outcomes
  retain exact provider flags ([FF-055 decision](decisions/2026-08-19-winner-state-is-derived-from-canonical-scores.md))

Predicates: `ShouldActivateNow(now, window)` — used by both the ingest
activity (at-store-time activation for imminent kickoffs) and the
ActivePollWorkflow's `ActivateUpcoming` step.

Repo methods shipped in `internal/infra/pg/fixture_repo.go`:
`Get`, `StoreFromIngest`, `RefreshActivePoll`, `RefreshStagingPoll`, and the
audited `TransitionWithAudit`; the concrete adapter exposes strict `Insert`
only for integration setup and its repository smoke test. FF-040 removes the
generic full-row upsert: ingest snapshots apply only when their
`last_polled_at` is newer than storage, poll refresh commands require a
not-older observation and the expected lifecycle state, and transitions lock
state plus observation version
before changing only their owned lifecycle fields. Active and staging polls
also retain current team, league, and kickoff metadata. See the
[fixture-writer decision](decisions/2026-08-28-fixture-writers-own-columns.md).
Read methods include `ListByState`, `ListActiveIDs` (cheap ID-only projection
for ActivePollWorkflow's batched API call),
`ListStagingBeforeKickoff`, `AssessCompletion` (terminal grace plus settled
event/downstream gates, returning durable parity audit evidence; see the
[FF-063 decision](decisions/2026-08-25-terminal-observation-grace-bounds-completion.md)),
`PublicCompletedCutoff`, `ListPublicWindow`, and `GetByIDs`. Routine retention
does not expose a fixture delete command. The API computes its completed-date
cutoff and selects the public rows in one statement; targeted reads retain
older audit history. See the
[FF-079 decision](decisions/2026-08-30-retention-separates-public-media-and-audit-lifecycles.md).

### event domain (D2)

Core type `event.Event` — **no `State` enum**; the lifecycle lives in three
fields: `DebounceCount` (0–3 symmetric counter), `DownstreamTriggered` (one-way
FALSE→TRUE latch, flips the moment DebounceCount first reaches 3), and
`Removed`/`RemovedReason`/`RemovedAt` (atomic soft-delete on hitZero). Captures
the 3-poll invariant Python enforced via monitor-cycle registration counts.

Dismissals retain the existing `card` domain type and raw normalized detail.
Documented `yellow-red card` maps to the public label `Second Yellow Card`;
generic `red card` stays unspecified. The read projection exposes typed
`presentation.dismissal_type` (`second_yellow`, `unspecified`, or null for
non-cards), derived with the same classifier as the label. Detail corrections
reuse the existing mutable-field write and identity. No new column or inferred
subtype is added; see the
[normalized-subtype decision](./decisions/2026-10-27-dismissal-icons-use-normalized-subtype.md).

Repo methods ship across the focused `internal/infra/pg/event_repo*.go` files:
`Get`, `GetByNaturalKey`, `Insert(ctx, e, workflowID)` (atomic seed —
`debounce_count=1` + first presence vote for a **known** scorer, but
`debounce_count=0` + **no** vote for an unknown-scorer placeholder, per G1),
`DeleteUnknownEvent` (hard-delete a lingering `debounce_count=0` placeholder),
`UpdateMutableFields`, `Upsert`, `ListPending`, `ListByFixture` (visible rows),
`ListAllByFixture` (FF-027/FF-062 active matching plus removed sequence history),
`EventsAwaitingDiscovery` (the discovery spawn set),
`RegisterEventPresence` (increment, cap 3, flips downstream_triggered on first
hit), `RegisterEventAbsence` (decrement, floor 0, atomic soft-delete on hitZero
with reason='var'), `RegisterDownstreamWorkflow` (inserts the
`event_downstream_workflows` checklist row), `CompleteDownstreamWorkflow`
(FF-069 exact-row lock plus new/already-complete/not-found classification),
`RegisterVideoValidationWorkflow` (monotonic download-attempt counter). Debounce model per decisions.md
2026-07-07 symmetric-counter + 2026-08-05 unknown-scorer entries.

### provider-integrity domain and Postgres boundary (FF-075)

`providerintegrity.FixtureComparison` is the provider-independent boundary
between stored canonical facts and one validated provider observation. The pure
evaluator returns typed `trusted`, `positive_only`, or `rejected` policies plus
bounded reason codes. Monitor first reuses its canonical sequence allocator, so
the evaluator compares the same natural keys reconciliation will use rather
than maintaining a second event-matching algorithm. Clock rollback is
phase-aware, so stoppage-time clearing across `HT → 2H` and extra-time period
boundaries is forward progress while a same-phase collapse remains anomalous.
A recent, single-goal disappearance is supported when the correct score side
drops by one and the remaining goal inventory has exact score parity; that
authorization continues through the existing partial absence debounce. An
exact one-for-one player attribution replacement is also supported when team,
type, detail, clock, and unchanged score agree.

An unchanged `pst` scoreboard with only zero/null scores and no clock or event
evidence may clear its score fields without a warning. `FixtureFacts.HasEvents`
retains all stored history and raw provider event presence before confirmed or
trackable filtering. Pending, anonymous, removed, or untracked events therefore
disqualify this exception. Identity, name, played-clock, and nonzero-score loss
remain anomalous; no provider facts or polling cadence are changed. See the
[postponed-score decision](./decisions/2026-09-08-postponed-score-absence-is-not-play-regression.md).

The durable provider collector correlates distinct new fixture onsets within its
bounded window. One anomalous fixture remains isolated, including an
identity-conflict observation whose local policy is `rejected`. Adapter chunk
failures retain typed `transport` or `contract` evidence plus the bounded
contract reason through the Monitor activity and retryable Temporal boundary.

The September 16 implementation adds a versioned durable collector before
active reconciliation. `ObserveFixture` maintains typed
progress cursors and independent causal baselines; `ObserveProvider` correlates
new fixture onsets and recovers provider policy independently.
`pg.ProviderHealthRepo` commits those states and retry receipts atomically in
three internal tables. Failed fetch attempts survive successful retries; total
fetch failure also reaches collection.

`providerintegrity.ActiveMutationPlan` and `FixtureMutationPlan` describe the
complete possible write set without performing I/O. `pg.ProviderMutationRepo`
locks provider policy and one fixture, validates the health/canonical baseline,
composes the most restrictive policy, and atomically applies the permitted
fixture fields, event operations, debounce votes, audits, downstream checklist
rows, and completion. A fourth internal table stores the committed result for
Temporal activity retries. Active, staging, and ingest writers share this
boundary; external effects stay outside its transaction. Worker-only
`PROVIDER_INTEGRITY_MODE=shadow` is the default: compose and record the policy
without applying semantic restrictions. `enforce` opts into those restrictions;
atomicity, stale checks, and retry protection stay active in both modes. The
receipt separates recommended policy/limited operations from applied effects,
and preserves its original mode across retries. See the
[provider-health ledger](./provider-health.md) for storage, retention, lock
ordering, failure boundaries, and tests. Production schema was prepared on
September 17 UTC; `abfea7a` deployed the application in shadow at 02:35 UTC. The stateless
reconciliation diagnostic remains in the retained legacy source path. The
selected ESPN runtime uses the separate
[native health boundary](./native-football-health.md); the September shadow
receipt does not establish semantic enforcement or native runtime acceptance.

### video domain (D3)

Core types `video.Asset` and `video.Share` — the split from Python's single
`video` collection that supports the URL-stability + rank invariants
(`rebuild-plan.md` §3/§4). Post-#166 `Asset` is `event_id`-scoped and carries a
versioned per-frame `frame_hashes` dHash sequence. `FrameHashVersion` includes
algorithm, preprocessing, and sample interval; only equal versions compare.
Storage enforces raw-byte identity through `UNIQUE(event_id, md5)`. New
versioned media-identity histories also use a partial
`UNIQUE(event_id, media_fingerprint)` index: MP4 metadata-only copies share one
accepted asset inside an event while separate events retain separate assets.
The original MP4 and its raw MD5 remain unchanged. The old whole-clip
`perceptual_hash` UNIQUE is retired.
The deployed FF-102 follow-up adds `media-v2` for clips whose packet duration is
unknown but whose packet timestamps and stream end are complete. `media-v1`
remains stable for existing assets. Release `6264693` and its migration shipped
on September 28; natural v2 probe coverage and same-media joins remain open in
the [rollout record](./history/event-media-identity-rollout-2026-09-28.md).

Beyond the model, the package owns the dedup + quality logic (pure, table-
tested): `hash.go` (`DHash`/`DHashPNG`), `match.go` (`Match` plus
`BestAlignment` — the offset-tolerant gate and its aligned-span evidence),
`filter.go` (`HardFilter` pre-download gate;
the live-calibrated landscape aspect band is 1.73–1.82),
`quality.go` (`IsUpgrade`/`ClipQuality` winner-selection — wired post-vision #171),
and `rank.go` (`CompareShares` — verified, popularity, size, age, then share-ID
total order for deterministic frontend ranks; FF-030).

FF-082 retains ffprobe's positive average frame rate as nullable asset metadata
for new versioned workflow histories. Existing rows remain unknown. Cadence is
independent evidence beside spatial bitrate density and derived per-frame
compression budget; it does not yet change `IsUpgrade`. The read-only
`scripts/audit_video_quality` command reconstructs direct match graphs and can
emit a stable human-review manifest for FF-081 policy work. Its experimental
substitution replay separates bilateral aligned coverage from technical
quality and never changes the production matcher or `IsUpgrade` policy. A
second stable-offset experiment aggregates intermittent matching regions only
along an offset already anchored by a production-qualified window; it does not
join unrelated offsets or enlarge the production match set.
The audit also carries a cadence-aware quality experiment and an exact minimum
direct-cover solver for components up to twenty assets. The solver requires
every hidden node to have a selected direct substitute, never a transitive
path. Both remain research surfaces, not runtime policy.
Its `-overlap-json` report measures sections and unsupported edges/interior
gaps at each qualified route's offset, alongside all previous quality
predictions. It distinguishes similar-sample support from span coverage and
passes accepted labels through the `-pair-corpus` input mode without changing
them. See the [aligned-section experiment](./design/audits/video-overlap-review-2026-09-08.md).
The separate `scripts/audit_video_cadence` command examines adjacent decoded
frames at their original presentation timestamps. It reports experimental
repeat patterns and explicit timing/low-motion uncertainty; it neither
certifies source FPS nor changes persisted metadata or keeper selection.
Spatial bitrate density remains an encoding-budget proxy, not an upscale or
sharpness detector. See the [cadence review](./design/audits/video-cadence-review-2026-09-08.md).

The separate [picture-quality pilot](../scripts/benchmark_video_quality/README.md)
uses an isolated Python/OpenCV CPU tool, not a Go adapter or service. It
verifies saved source hashes, compares whole/shared picture samples, and
preserves transformed controls and independent user observations. It has no
production imports, network access, or keeper-policy write path. The
[first result](./design/audits/video-picture-quality-2026-09-09.md) rules out
BRISQUE as a standalone selector; learned-model comparison remains pending.

FF-066 adds `ClipPlacement` and `PlacementRepo` as the accepted-candidate write
boundary. The Postgres adapter locks the event and commits candidate
attribution, retry-safe popularity, asset/share identity, and optional
supersession in one transaction. `video_shares.rank` remains a replay-only
compatibility column; `ShareRepo.ListLiveForEvents` derives public order for a
request-wide event batch from current evidence.

FF-084 makes the event row the common serialization boundary for every
candidate state transition, not only accepted placement. `CandidateRepo`
owns observation and terminal outcome writes. VAR removal terminalizes pending
candidates before it closes the parent checklist; late observations become
`rejected/event_removed`, and replay preparation refuses removed events. This
keeps Temporal cancellation outside the persistence invariant while preserving
terminal evidence that committed before removal.

FF-083 originally made that boundary retain every accepted distinct MD5,
including a variant that loses its first keeper comparison. New media-identity
histories retain every distinct accepted encoded-media presentation; a source
whose MP4 differs only in descriptive metadata reuses that asset and stores its
own `raw_md5` on the candidate. Legacy rows stay nullable and are not
retroactively consolidated. `video_assets.superseded_by`
initially records direct placement and supplies current alias ownership, not a
transitive perceptual-cluster claim. Reselection may rewrite that ownership while
retaining the prior topology in its receipt.
Candidate `observed_asset_id` identifies the accepted media asset while
`credited_asset_id` follows the current live root. Superseded nodes retain
their evidence; per-source byte identity derives from `raw_md5` when present.
Legacy roots retain assigned popularity; selection-enabled roots use direct
source support as described below. `AssetRepo` loads the complete
event lineage for exact-alias recovery, while public reads
still require active shares on unsuperseded roots. Hidden variants do not mint
public share IDs.

FF-093 adds optional `ClipPlacement.Validation` and `video_asset_validations`.
The existing placement transaction retains each acknowledged accepted
evaluation against `observed_asset_id`, including never-public variants.
An evaluation-ID conflict with different content rolls back placement. Exact
followers share the asset association without copying proof onto every source;
later exact recurrence adds no invented evaluation. The composite foreign key
and bounded JSON check enforce scope and accepted-record shape. Media
reclamation preserves the records; historical evidence is not backfilled.
This evidence store shipped with FF-081 in the
[September 13 release](./history/direct-support-rollout-2026-09-13.md); selection
is the separate consumer described below.
See the [accepted-validation decision](./decisions/2026-09-12-accepted-validation-follows-exact-assets.md).

FF-081 now adds `SelectionSnapshot`, `PlanSelection` and the internal
`SelectionRepo` port. The pure planner uses own validation, prepared-media
eligibility and cached direct matches to add unsupported roots. It requires a
complete source ledger and gives every observed MD5 one canonical alias owner.
Public popularity counts accepted sources per directly matching selected clip,
independently of that owner. Scores overlap across clips; neither transitive
paths nor old aggregate popularity supply support. Own acceptance is required,
but source bytes need not remain playable to retain their evidence. Quality and
FF-078 thresholds stay unchanged; see the
[direct-support decision](./decisions/2026-09-13-popularity-counts-direct-support.md).
`PlacementRepo.LoadSelection`
reads a repeatable snapshot. Its earliest-validation lookup uses the event-leading
`video_asset_validations_event` index, so retained history from other events does
not turn each placement into a table scan. `CommitSelection` rejects stale/removed inputs and
atomically changes ownership, credit and shares with an immutable
`video_selection_commits` receipt. Old outcome details remain historical.
New-history `CommitClipPlacement` now composes ordinary placement and reselection
under the same event lock. The activity checks media with HEAD concurrency capped at four,
cleans staging and returns a consistent current root/alias snapshot. Retry receipts
prevent an old placement from replaying its merge after ownership changes.
Incomplete historical attribution skips reselection/direct scoring with a durable reason;
new variants still require their own proof and bytes. Share revocation takes the
event lock, and the workflow updates its caches before `event.update`. This is
deployed as `8c836e0` on September 13; see the
[integration decision](./decisions/2026-09-12-selection-commits-with-incoming-placement.md).
The direct-support change adds no storage fields. Its migration extends the
receipt-version CHECK and updates two column descriptions; no historical scores
or receipts are rewritten.

FF-079 gives `Asset` an `ObjectReclaimedAt` lifecycle fact. `AssetRepo` lists
unreclaimed objects independently of share state, records only successful
idempotent Garage deletes, and plans outside-window event work from completed
fixture kickoff dates. Public clip reads exclude reclaimed assets. Fixture,
event, candidate, asset, and share rows remain durable.
FF-083 uses this same media boundary for accepted losing variants; placement
does not reclaim superseded objects immediately.

FF-071 makes the same ownership model a database invariant. Composite foreign
keys require an asset and candidate to carry their event's fixture, a share to
carry its asset's event, a credited candidate and superseded asset to stay in
the same event/fixture, and every durable asset to have valid digest/hash
encoding, media dimensions, file size, bitrate, and positive popularity.
`frame_rate` is separately constrained positive when present.
Removal reason and timestamp now move together for events and shares. Domain
validation mirrors the value/state checks; Postgres remains authoritative for
cross-row identity.

### alias domain (D4)

The Wikipedia→Wikidata resolver was removed on 2026-08-16 after live tests
showed its broad alias set reduced Twitter recall. The package now has two
active responsibilities:

- `TeamAlias` and `alias.Repo` retain the `team_aliases` compatibility record.
  Ingest calls `EnsureAliasPlaceholders` so each observed team has a stable
  canonical API-Football name. The old resolution columns and methods remain
  in the schema/API but have no production writer.
- `TokenizePlayerName` performs the deterministic text normalization used by
  the discovery query builder: transliterate to ASCII, split punctuation and
  dashes, drop short/digit/particle noise, and preserve distinct tokens.

`EventWorkflow` reads the stored canonical name, falls back to the event's team
name, and passes no resolved aliases to `discovery.Build`. The builder combines
all significant player-name tokens, the quoted canonical team name, and a
derived team abbreviation. The retired resolver design remains in
[`team-aliases.md`](design/proposals/team-aliases.md) and
[`alias-entity-resolution.md`](design/proposals/alias-entity-resolution.md).

### vision domain (D5) — shipped 2026-07-28

Clip-validation logic, pure + table-tested (no I/O, no model). Ports the Python
clock parsers with a period-awareness fix. Missing API time is absence of
verification evidence, so soccer footage that passes the content gates enters
the unverified pool instead of being compared against minute zero (FF-031).

- `clock.go` — typed `Period` (`1H`/`2H`/`ET1`/`ET2`) plus structured
  `ClockReading` normalization across conventional continuous clocks,
  reset-per-period clocks, compact stoppage, and frozen-main-clock/sub-timer
  displays. Visible period evidence rebases `05:25 + 2H` to absolute minute 50;
  conflicting or unsupported evidence stays ambiguous instead of becoming a
  confident match. Exact reset/continuous collisions retain both supported
  meanings (`45:xx 2H` → 45/90, `15:xx ET2` → 120/105) without widening the
  tolerance. The stoppage parser accepts both `01:48` and `+1:48` model
  output. `periodOf` remains the fallback for conventional unlabelled clocks.
  FF-094 retains seconds until composition, validates complete timer syntax,
  and adds secondary time only at a compatible period-ending `MM:00` boundary.
  Allowances never erase running clocks or cap elapsed time. Compact clocks
  are not added twice. Unsupported main syntax supplies no usable minute.
- `running_stoppage.go` — FF-097 uses a positive allowance to recognize an
  unlabelled running clock strictly inside the 15 minutes after 45/90/105/120.
  It changes only period/provenance, never the measured minute. Explicit and
  conflicting period evidence wins; exact boundaries retain frozen-clock
  composition. The recognition bound is not the announced allowance or a cap
  on labelled stoppage; outside it the prior interpretation remains.
- `evaluate.go` — `Evaluate(frames, Expected, tol)`: soccer/screen majority
  gates → period-aware clock check → `Outcome` (verified/unverified/rejected).
  API ordinal minutes normalize to the broadcast's completed-minute clock as
  `elapsed + extra - 1` before the ±1 tolerance; the period remains an
  independent guard. An explicit wrong half remains a hard reject; an
  unlabelled reset-clock guess cannot rescue a readable mismatch. Period
  offsets require observed period evidence; conventional continuous clocks
  need no label. Strict at halftime / lenient at ET (see decisions.md).
  A boundary plus allowance without an elapsed timer is unverified, not
  verified on period alone. Its lower bound and other usable contradictory
  clocks remain effective; one independently matching reading still suffices.
- `schema.go`, `response.go`, `period_label.go` — `FrameObservation` retains
  literal nullable `period_label` text for new calls and reads normalized
  `period` only for historical Temporal/evidence compatibility. The strict
  model decoder rejects the retired field. `VisionResponse`, its exactly-three
  frame JSON Schema, and `DefaultPrompt` ask the model to copy visible text;
  Go alone maps an allowlist to `1H`/`2H`/`ET1`/`ET2`. Bare digits, allowances,
  clocks, incomplete suffixes and unknown labels supply no period evidence.
  FF-094 forbids invented seconds and permits cross-frame field identification,
  not copied/interpolated readings or a new clock-progression gate.
  The [September 18 qualification](./design/audits/gemma-12b-period-prompt-2026-09-18.md)
  preserves failed normalized-label prompts, literal-label experiments and the
  final exact-runtime screen.
- `evidence.go` — bounded accepted `Evidence`, with original observations,
  expected time, complete evaluation, sampling and provenance. Validation
  checks identity/shape without reinterpreting historical observations through
  today's evaluator. `EvaluatorVersion` must change with evaluator semantics.
  `vision-evaluate-v5` adds literal-label interpretation without reinterpreting
  old observations and retains FF-097's v4 behavior. V5 shipped in the
  [September 18 V5 release](./history/vision-v5-rollout-2026-09-18.md); V4 was deployed in the
  [September 18 running-stoppage release](./history/running-stoppage-rollout-2026-09-18.md).
  Previously, production combined FF-094 and the unsupported-offset removal as
  `vision-evaluate-v3`, deployed in the
  [September 17 clock release](./history/clock-validation-rollout-2026-09-17.md).
  See the [visible-period decision](./decisions/2026-09-17-relative-clocks-require-visible-period.md).
  The [running-stoppage decision](./decisions/2026-09-18-running-stoppage-retains-ending-period.md)
  records v4's bounds, ambiguity limits and separate recovery requirement.

Consumed by `internal/activity/vision.ValidateClip`: fetch staged clip →
`ffmpeg.ExtractFrame` @25/50/75% → one multi-image structured-output vision call
→ `Evaluate`. **Wired into EventWorkflow's consumer** (`event_pipeline*.go`, fired
async per unique clip); the LLM adapter sends `ResponseFormat` plus the public
`reasoning_effort: none` control required by Control's Gemma structured-output
contract. V5 also sends explicit public `temperature: 0`; the adapter's typed
optional value distinguishes zero from an omitted model-owned default, and a
client-scoped request repair works around the pinned SDK's scalar `omitempty`
defect. It never mutates the global transport or Control defaults. Clock
rejections persist all three raw
frame observations and normalized readings in candidate `outcome_detail`.
New FF-094 activity results additionally carry `Evaluator`;
rejected detail stores it as `evaluator`. Old results keep that field absent. At
the activity boundary, typed permanent
LLM failures (invalid response/request, missing model, or auth) become
non-retryable Temporal ApplicationErrors; transient model and infrastructure
classes retain the workflow's bounded retry policy (FF-012).
FF-087's activity-owned `failure.go` adds bounded stage/class evidence. New
workflow histories persist it for the exact-byte representative and followers;
Temporal timeouts retain their subtype without guessing the expired stage.
FF-093's activity-owned `evidence.go` captures the accepted result and actual
returned model ID, effective prompt/schema fingerprints, sample positions,
configuration, explicit sampling/reasoning controls and Temporal origin. The
record travels in the acknowledged
activity output to atomic placement; it adds neither a model call nor a new
activity. A server-omitted model ID stays empty, not inferred from configuration.

### team domain (D6)

Core type `team.TrackedTeam` (id, name, league, season, refreshed_at) + a
`team.Set` for O(1) membership. Backs the tracked-teams fixture filter:
`RefreshTrackedTeamsIfStale` builds the cache from league rosters, `Replace`
does an atomic truncate+COPY, and `FetchFixturesForDay` filters against it.
The refresh gate compares both cache age and the exact configured league set,
so charter changes apply on the next ingest rather than waiting for the TTL.
Per-team provenance (one row/team with league+season) enables the
promotion/relegation reasoning the Python single-doc `top_flight_cache`
couldn't. Repo (`team_repo.go`): `List`, `Replace`.

## Adapters — as-shipped template

Every live adapter under `internal/infra/*/` follows the pattern
established by the pg adapter (S2):

```
infra/<name>/
├── client.go               constructor: New(ctx, cfg, instruments)
├── instruments.go          RegisterMetrics(reg, log) → *Instruments (bundle)
├── <name>_test.go          testcontainers-go OR httptest-based test
└── doc.go                  package-level docstring + "why this shape" notes
```

The `Instruments` bundle carries labeled counters/histograms + a
prometheus.Collector for scrape-time gauges + a framework-native
tracer where the adapter's library supports one (pg has QueryTracer,
NATS has connection callbacks, LLM has httptrace).

**Cross-cutting rule:** every adapter's `New(...)` returns
`(client, error)`, does NOT panic, and does NOT log at info level from
package init — all lifecycle logging goes through the
`bootstrap.Deps.Log` + vocabulary Action enums.

Adapter-specific notes:

- **pg**: pool via pgxpool; QueryTracer emits per-query duration histograms
  + pool-stats collector. Schema in `schema.sql` mounted into dev postgres
  via `/docker-entrypoint-initdb.d/` (fresh volume only) AND into
  testcontainers via `WithInitScripts`.
- **temporal**: Client wraps SDK client with `workerShutdownTimeout`
  accessor; NewWorker/NewWorkerForQueue seed `Options.WorkerStopTimeout` from
  Client if zero. Each worker process runs a general worker plus an
  activity-only `<base>-vision` worker capped at its existing chat cap. New
  histories queue validation there before its execution deadline starts; old
  histories retain the base destination. Both pollers drain concurrently before
  dependencies close. See the [Temporal ledger](./temporal.md#vision-execution-lane-ff-037).
- **llm**: types.go owns domain-shaped `ChatRequest`/`ChatResponse`;
  classifyError translates gateway status/code pairs to typed errors: only
  429 `capacity_exceeded` proves admission saturation; 503 is unavailable.
  Malformed successful wire responses map to `ErrInvalidJSON`. Optional bounded
  `ResponseInfo` carries request ID, SDK-reported error status/code and parsed
  retry guidance without storing bodies or depending on runtime scheduling.
  `ResponseError` preserves the typed cause and metadata. Vision activities
  pass valid transient retry hints to Temporal, not a local sleep loop.
  FF-087 adds typed local-admission interruption, separate wait/request timers,
  and queued versus admitted-call gauges without changing the request contract.
- **syndication**: metadata resolution and CDN byte download use separate 403
  classes. Search-supplied [public MP4s](./decisions/2026-12-19-twitter-native-renditions.md)
  skip metadata. [New Firefox workflows](./decisions/2026-12-26-firefox-deferred-media.md)
  keep permalink-only sightings out of this adapter. Metadata 403 is terminal
  `ErrMetadataForbidden`; an explicit, bounded
  plain-text `Geo Forbidden` CDN response is terminal `ErrCDNGeoRestricted`
  and becomes candidate reason `cdn_geo_restricted` (FF-089). Denial inspection
  caps the body at 256 bytes plus one overflow byte and the read at two seconds;
  incomplete or unknown evidence remains retryable `ErrCDNForbidden`. That
  retry uses the public MP4 again or resolves a fresh legacy variant; denial errors expose neither signed URL
  nor response body (FF-029). Transport,
  invalid-response, and response-stream sentinels let FF-060 persist bounded
  stage/class evidence after retry exhaustion.
- **apifootball**: getJSON helper handles auth (`x-apisports-key` per
  doc) + rate-limit-header parsing (per-minute + daily distinct) +
  error classification. FF-075 validates the decoded fixture envelope before
  any caller receives it: `errors`, `results`, complete paging, response shape,
  fixture/team/event identity, and nonnegative scores. By-ID chunks additionally
  require every requested ID exactly once and distinguish missing or null
  `events` from explicit `[]`. A rejected chunk follows the existing failed-ID
  retry path and increments a bounded contract-reason metric.
  `/fixtures` (single + by-IDs) landed in O1a.
  `ListFixturesByIDs` accepts any-size input, chunks internally at
  `IDsBatchLimit=20` (exported const, sourced from vendor doc), fires
  per-chunk HTTP calls in parallel via `errgroup`, returns
  `(fixtures, failedIDs, err)`. Partial failure surfaces as non-empty
  `failedIDs`. See decisions.md 2026-07-09 refactor entry.

**Twitter service note.** `internal/infra/twitter/` is the HTTP client;
tests pass against a mock. Dev and prod Twitter containers run the Go browser
service. The archived Python service is rollback evidence only.

FF-090 removes implicit headless-image volumes. Search profiles are private
writable-layer data; fleet removal also deletes anonymous volumes left attached
by older images. Cookie binds and named operator-login storage remain persistent.
See the [storage contract](./decisions/2026-09-09-search-profiles-follow-container-removal.md)
and [release status](./todo.md#ff-090--firefox-container-removal-leaves-anonymous-profile-volumes).

FF-038 [fleet capacity](./decisions/2026-12-22-firefox-capacity.md) uses
`pg.FirefoxAdmission` in workers, replay tooling and the dev smoke test.
One network-scoped transaction lock covers owner inspection, Docker count
and start, including stopped-owner restarts. A verified running owner
needs no new slot. Reuse and dispatch check memory and shared memory;
waiting for capacity and readiness holds no database connection.

FF-073 separates removal into `firefoxfleet/cleanup.go`: immutable container-ID
targeting, ownership rechecks, concurrent-not-found success, and joined sweep
failures. The PG keep projection follows debounce/checklist ownership instead
of retaining all events on active fixtures. No lease table or schema is added;
the [monitor ledger](./orchestration/monitor.md#stagingpollworkflow--as-shipped)
owns retry timing and old-history compatibility.

`twitter.Client.Search(ctx, addr, req)` takes a **per-call base address**
(#160): empty `addr` → the shared `TwitterConfig.BaseURL` (pre-#160
behavior); a non-empty `addr` → that event's dedicated fleet instance,
derived by `firefoxfleet.InstanceAddr(eventID)`. The EventWorkflow decides
which by `FleetEnabled` and threads it through `SearchTweetsInput.InstanceAddr`.
This is how one HTTP client fans searches across N per-event Firefox
containers without a router or registry — the address is a pure function
of the event ID. Client construction validates only static configuration and
performs no readiness probe. A browser service that is starting or temporarily
unreachable fails the current activity call; EventWorkflow's bounded,
one-minute unavailable-probe loop observes recovery without consuming a usable
search (FF-016 + FF-061). Pre-FF-061 histories retain their versioned nested
activity retry policy.

`internal/contract/twittersearch/` owns the request, response, video, bounded
result-state, and secret-free evidence types used on both sides of the HTTP
boundary. FF-091 adds the fixed `SearchWindow` value and its conservative
next-probe shortcut rule there; new histories initialize the cutoff through
`activity/discovery/search_window.go` using existing downstream metadata.
Usable HTTP results must acknowledge the applied window. See the
[fixed-window decision](./decisions/2026-09-10-search-window-follows-first-observation.md).
FF-038's `accounting.go` (deployed October 16 as `62af131`) adds bounded per-request
timeline evidence. Browser diagnostics, HTTP-client logs, workflow measurements
and existing progress JSON share the scan identity. No controller, new workflow
commands, schema, routing or search-policy change is introduced. See the
[passive-accounting decision](./decisions/2026-10-16-twitter-admission-starts-with-passive-accounting.md).
The client maps a classified non-2xx response to a typed
`SearchError`; the Discovery activity preserves its page state in a retryable
Temporal application error. New workflows decode those details after one call
and own retry cadence, while pre-FF-061 histories retain their activity retry
chain. Unclassified transport or decode failures remain ordinary activity
errors.

`twitter.Client.Verify(ctx)` targets only the configured static service and
forces `/auth/verify`. Scheduled maintenance verifies and persists the shared
session independently of the optional search check (FF-058/109).

## Package dependency direction (audit-verified)

```
cmd/*
  ↓
internal/workflow/          (workflow definitions)
  ↓
internal/activity/*/        (activities — the boundary)
  ↓                              ↓
internal/domain/*/          internal/infra/*/  (adapters)
                                   ↑
                                   └── config, observability, bootstrap
```

**Never happens:**
- `internal/domain/*` importing `internal/infra/*` — enforced by review
- `internal/workflow/*` importing `internal/infra/*` — activities are the boundary
- `internal/infra/<a>` importing `internal/infra/<b>` — the eventing package
  (`internal/infra/event/`) is the sole exception: its NatsPublisher imports
  `internal/infra/nats`

## Cross-refs

- Plan §2 (repo structure) — [rebuild-plan.md §2](design/rebuild-plan.md#2-repository-structure)
- Plan §3 (schema) — [rebuild-plan.md §3](design/rebuild-plan.md#3-postgres-schema)
- Plan §4 (domain model) — [rebuild-plan.md §4](design/rebuild-plan.md#4-domain-model)
- Plan §9 (adapters) — [rebuild-plan.md §9](design/rebuild-plan.md#adapter-inventory)
- Divergences from this baseline live in [decisions.md](decisions.md)
- Orchestration + workflow ledger: [orchestration index](./orchestration/)
- Observability substrate: [observability.md](./observability.md)
- Testing patterns: [testing.md](./testing.md)
