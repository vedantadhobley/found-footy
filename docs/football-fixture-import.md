# Native ESPN fixture import

**State:** deployed with the native ESPN runtime and reviewed legacy bindings/
authorities. Initial ingestion passed and native source schedules are enabled;
the [current rollout](./operations/football-source-cutover.md) records the
[schema migration](./operations/espn-schema-migration-2026-11-19.md) and November
20 source enablement. The [stage release](./operations/espn-stage-label-rollout-2026-11-24.md)
is the stage-parser increment. FF-113 metadata fills (`86d77fab`) and the
schedule-freshness follow-up below shipped in the later
[`eaa142bd` worker rollout](./operations/fixture-freshness-rollout-2026-11-24.md).
The independent old
`ingest.ESPNImport` helper is not the registered runtime caller; deployed
[native ingestion](./orchestration/football-ingest.md) uses `footballingest`.

## Discovery

`espn.ScheduleClient` reads the fixed ESPN site-v2 soccer endpoints. It does not
depend on API-Football's fixture list or canonical IDs:

1. Explicit league/tournament slug and season select membership via `/teams`.
2. Adjacent-date `all/scoreboard` inventories supply native match/team IDs.
3. Actual UTC kickoff in `[from, until)` and tracked team identity select matches.
4. Selected matches receive a header-only `all/summary` corroboration for
   competition metadata, orientation, kickoff and current football facts.
5. Optional country enrichment verifies the summary's competition ID/slug
   against the fixed core league resource. It does not supply a matchweek.

The worker-deployed
[explicit-stage parser](./decisions/2026-11-24-native-stage-labels-use-explicit-season-titles.md)
reads verified stage suffixes from that same summary header. It adds no request
or import write exception. Existing protected/completed rows remain protected;
missing generic-season matchweeks remain unknown.
The [stage rollout](./operations/espn-stage-label-rollout-2026-11-24.md)
records live acceptance separately from existing-row refresh and repair.

**Deployed follow-up, `c1794f5f`:** the
[optional-metadata decision](./decisions/2026-11-20-native-optional-metadata-preserves-known-facts.md)
adds country acquisition and consistent partial-refresh preservation. Enrichment
is bounded to two seconds/64 KiB per cold competition, with a 128-entry
client-local cache and same-key request sharing. Known country and genuine
absence cache for 24 hours; failures for one minute or a longer Retry-After.
Missing/failed enrichment does not reject valid fixture discovery; caller
cancellation still propagates.
No core lookup runs inside public reads, live sockets, SQL transactions or OCR.

The membership seeds choose **teams**, not a fixture-competition whitelist.
Untracked cup opponents and national-team friendlies remain eligible. Season is
explicit because European and calendar-year seasons differ. Team schedules are
not a primary dependency: their exhaustive/pagination semantics remain unproven.
The [ESPN placeholder rule](./decisions/2026-12-05-espn-placeholder-eligibility.md)
excludes reusable bracket slots from membership and from evidence that a
fixture includes a tracked team. The opposing side can still be unresolved.
This applies to new fixture discovery, not participant changes on existing bindings.
The [independent audit](./design/audits/espn-independent-discovery-2026-11-05.md)
records the source evidence and accepted Turkish Cup coverage gap.

Missing/null inventories, duplicate/conflicting identity, advertised truncation,
ambiguous orientation and metadata disagreement fail explicitly. A successful
empty date inventory is different from unavailable data. No failed request is
converted into fixture deletion or an empty durable roster. Summary incidents
are ignored; this path does not infer participant roles from their array order.

Requests have 15-second deadlines and 10 MiB body limits. Redirects and
source-supplied fetch URLs are refused. Discovery permits at most a 14-day window,
adjacent date requests and 128 selected-match summaries; exceeding a bound is an
error, not silent omission. Ordinary production-size windows are expected to be
smaller; callers can split larger windows rather than raising this budget.
The adapter contains no retry loop, background refresh task or additional service.
The replacement ingestion workflow owns durable roster caching and retries.
Typed failures preserve HTTP status, cancellation and bounded Retry-After without
raw bodies, credentials or arbitrary transport error text.

Named `STATUS_FULL_TIME`, `STATUS_FINAL_AET` and `STATUS_FINAL_PEN` supply explicit
normalized final stage independently of an optional period. Missing period no
longer rejects a known final result. Conflicting period is cleared with a
diagnostic; final stage never invents a clock period. Unknown statuses remain
unknown; `completed=true` and elapsed time do not establish a phase. This is
shared with the [active lifecycle projection](./football-fixture-lifecycle.md).
Reported kickoffs are retained, including provisional source times. This does
not add a new guarantee about TBD-time precision or resolve stale postponements.

## Application command

`ingest.ESPNImport.Run` composes native membership, discovery and storage. It
unions native team IDs and validates the complete discovered batch before the
first canonical write. Explicit priorities select new competition ordering;
an explicit fallback priority covers unseeded competitions. Existing competition
priority is never rewritten by an import retry.

Each fixture commits independently. If storage fails after a prefix, the caller
receives that committed prefix and the error; retry resolves the same source
references. No all-batch transaction encloses HTTP. This isolated command is not
installed on the worker and publishes no NATS messages or workflow starts. The
separate native ingestion workflow adds roster durability, smart lookahead,
notifications, owner assurance and retention. It uses canonical team names
directly; no fabricated alias geography is needed.
Import now persists a valid source competition route with its observation time.
The fixed header refresh can reacquire it; neither path derives a slug from a
canonical competition number or worker-local cache. Invalid component-only
routes remain non-onboardable; runtime activities reject them before import.

## Canonical import transaction

`FootballSourceRepo.ImportFixture` uses source identity as its sole lookup key.
It does not match names, swap sides or guess that two nearby kickoffs are one
fixture. Reviewed `BindFixture` mappings preserve old fixture numbers. An
unmapped match allocates a local number and atomically creates the fixture,
typed entity parents/references and current match reference.

Known team/competition references resolve to existing canonical numbers. New
references allocate separately in each namespace. Nonblank names, known phase
and a known positive season are required; unknown season is not stored as zero.
Nullable score/clock facts remain null. Country/round are not fabricated to
look like API-Football metadata. Optional country is stored when independently
acquired; genuine absence remains unknown rather than an invented region label.

For an already bound fixture, oriented canonical teams and competition must
agree. A mismatch fails even when the row is otherwise protected. After that:

- Legacy-origin football state requires the exact selected authority; binding
  alone is not ownership transfer.
- Completed/played state and live reader leases remain protected. Schedule
  imports are not incident reconciliation.
- Early authority alone does not block an unplayed staging or disconnected
  never-started schedule correction.
- Full projections require newer applied timestamps and cannot precede the
  latest acquired header; canonical fixture numbers remain stable.

These shared schedule-write rules are the deployed
[FF-113 freshness follow-up](./decisions/2026-11-24-native-fixture-freshness-follows-published-inventory.md),
introduced after `44a17fde`. `refreshBoundFootballFixtureTx` is shared by
rediscovery and slow refresh. It reads prior play/lease evidence before either
caller persists the incoming header's route/play facts. Import retains separate
post-commit owner assurance instead of fabricating a grace policy.

The metadata follow-up shares `RefreshFootballSchedule` between existing
staging import and slow refresh. Absent optional names/season, round/country,
scores, clock and shootout facts preserve prior values; explicit values,
including zero, still replace them. A base-minute/half transition clears obsolete
added time. Fresh creation and all existing eligibility gates remain unchanged.

**Deployed FF-113 extension:**
[descriptive metadata blank-fill](./decisions/2026-11-24-native-metadata-fills-ignore-reader-lifecycle.md)
extends the existing country-only exception to country and round on staged,
active and completed rows. Exact current source/parent checks and native
creation without an owner or the exact selected authority must authorize it.
A reviewed legacy binding alone cannot. Round additionally requires a positive
incoming season equal to the stored season, checked in SQL. The two fields fill
independently; omissions and conflicting known values remain untouched by this
exception. Existing eligible full schedule/live corrections are unchanged.

The narrow helper changes only those descriptions and normal `updated_at`;
football facts, kickoff, lifecycle, recency, reader and health state remain
protected. Both persisted fields update the locked in-memory snapshot before
any later full-row projection. Existing import/refresh route maintenance still
owns its independent route/play timestamps and verified route-change revocation;
the metadata helper does not invoke it. A fill returns `ImportUpdated`; a retry
returns the same binding/noop for existing recoverable fixture publication.
The earlier `44a17fde` behavior filled country only on non-completed rows;
`eaa142bd` includes both fields and the independent schedule follow-up.

The metadata helper uses already-acquired headers. The separate freshness
follow-up removes the slow-acquisition cutoff and permits guarded unplayed
schedule corrections through ingestion, without additional rediscovery calls.
Neither scans completed history, supplies absent matchweeks or adds a byline
fallback. Refresh keeps four concurrent branches and fails explicitly if its
complete inventory exceeds the shared 1,000-fixture controller bound.

Fresh fixtures keep the existing lifecycle intent: future scheduled rows stage,
imminent/live rows activate, and fresh terminal history directly completes.
Native never-started activation also has a six-hour overdue bound; returning an
expired NS/PST to staging therefore cannot immediately reactivate it again.
Future postponed rows also stage until due; unlike the old shared API polling
batch, a postponement alone must not allocate an immediate per-fixture reader.
This does not bypass terminal grace for a previously tracked live match. Existing
stored display-status codes remain the compatibility vocabulary; no ESPN payload
is disguised as `apifootball.APIFixture`.

## Schema and cutover constraints

The immutable ordered migration adds `fixtures.origin_source` and a noncycling
BIGINT fixture-number sequence. Origin means creation provenance, not current
authority. Existing rows default to `api-football`; native creates use `espn`.
SQL rejects later origin rewrites. Legacy identity backfill excludes native-origin
fixtures so local numbers cannot become fabricated API-Football references.

Shared fixture readers load stored competition priority, with the previous
numeric ordering retained for unregistered legacy fixtures. REST field names,
NATS subjects, event/share identities and media paths do not change here.

**Allocation must stay disabled while raw-ID creation runs.** Sequences cannot predict
future vendor integers. The legacy creation paths must retire or resolve source
IDs before this importer enters a durable environment. Legacy alias/roster
backfill inputs also remain legacy-only; native membership is not written into
that cache. Every retained match selected for migration needs its reviewed
binding before import, or it would deliberately allocate a new fixture.

Tests use minimized HTTP documents, injected transports and disposable
PostgreSQL. They cover international UTC boundaries, source identity/orientation,
truncation/failure, atomic rollback, concurrent/idempotent allocation, reschedules,
protected fixtures, creation provenance and migration preservation. Offline
coverage does not prove live availability or authorize production changes.

Metadata regressions also cover core country identity/absence/errors,
timeouts/cancellation, cache expiry/capacity/concurrent misses, partial import
and slow-refresh preservation, authority-checked protected-row fills, and the
public snapshot/search/targeted fixture shape. Empty domain country preserves
the old serialized delivery shape. No schema or consumer change is needed.

The read-only retained-inventory replay passed for eight membership groups and
14 boards. Its knockout-final check preserves actual status/period/score facts
under a synthetic competition-display wrapper because scoreboards lack that
metadata. It does **not** validate real summary acquisition or live incident
delivery. Private source bodies remain outside the public repository; run the
opt-in test with `ESPN_SCHEDULE_RETAINED_ROOT` pointing to a read-only evidence
mount.
