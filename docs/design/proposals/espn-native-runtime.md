# ESPN-native runtime and cutover

**Historical November 6–17 planning snapshot:** the source is now deployed.
Current authority is the [source-cutover ledger](../../operations/football-source-cutover.md)
and focused as-built ledgers. The [November 24 acquisition review](./source-acquisition-refresh.md)
proposes the next metadata/freshness/media-policy changes without replacing the
native reader architecture or authorizing a rollout.

**Date:** November 6, 2026; updated November 17. **Status:** partially implemented
runtime plan, not a shipped runtime or production authorization. Focused ledgers
and decisions below define the accepted schema and timing increments.
Provider selection is settled by the [ESPN decision](../../decisions/2026-11-05-espn-becomes-primary-football-provider.md).
The [migration overview](./espn-primary-provider.md) owns the overall scope;
this document narrows delivery, identity storage and rollout work under
`AUD-PROVIDER-ESPN` in the [issue register](../../todo.md).

**Implemented increment:** the [native reader](../../espn.md) now covers bounded
acquisition, explicit replay/catch-up readiness, recovery and instrumentation
with offline tests. The [source-storage foundation](../../football-source-storage.md)
now implements match/play bindings and durable claims/latest state. The
[canonical extension](../../football-canonical-storage.md) adds entity mappings/
allocation and native read/creation. The [fixture import extension](../../football-fixture-import.md)
now implements isolated native discovery and guarded canonical fixture storage.
The [reconciliation extension](../../football-reconciliation.md) now implements
ordered evidence, continuous minute windows and atomic canonical event
transitions. The [owner extension](../../orchestration/football-feed.md) now adds
the local default-off reader lane, durable acquisition controls and independent
existing effect dispatch. The [fixture lifecycle](../../football-fixture-lifecycle.md)
now adds status/results, ordered terminal episodes and guarded grace completion.
The [native health boundary](../../native-football-health.md) now records
authority causes/source policy and isolates legacy writers locally. Default-off
[native ingestion](../../orchestration/football-ingest.md) now implements reviewed
onboarding, membership caching and bounded fast/slow tracking. Local
[source selection and cutover guards](../../operations/football-source-cutover.md)
now isolate runtimes and install native schedules paused. The
[bounded November 17 acceptance](../audits/espn-native-acceptance-2026-11-17.md)
passed a real terminal-topic baseline and graceful reader replacement against
disposable state. Actual coordinated production cutover remains unperformed.

## Direction

Use ESPN's native occurrence identity and live transport. Do not reproduce the
API-Football-shaped fetch/match loop or build a permanent dual-provider system.
Keep the functioning video pipeline and canonical public identities.

The operator proposed Monday, **November 9**, as the production cutover target,
after the last API-Football weekend. This was a conditional target, now missed,
not evidence that the remaining integration fits a fixed deadline. Roll out only after the
source, database, reconciliation and recovery gates below pass.

On November 6 the operator also reopened the old polling/confirmation mechanics:
the deliberate roughly one-minute confirmation delay still has value, but
30-second REST polling and a three-vote counter are implementation choices, not
requirements imposed on ESPN. The
[November 15 decision](../../decisions/2026-11-15-native-incidents-use-continuous-evidence.md)
accepts continuous windows for the new local native path. The production counter
has not been replaced.

The operator clarified the purpose: wait roughly one minute before searching so
VAR-cancelled goals and reporting mistakes can disappear or be corrected. Keep
that stability requirement; do not interpret more frequent source messages as
permission to launch earlier.

## Delivery finding

Eight bounded public GETs inspected three data routes and the existing ESPN
client bundle. All returned 200; no new subscription, POST, running campaign
change or production mutation occurred. The match was completed: these cache
observations are not live latency or cache guarantees.

| Inspected surface | Result |
|---|---|
| [Gamecast page](https://www.espn.com/soccer/match/_/gameId/401915304) | About 1.69 MiB decoded / 163 KiB transferred; `max-age=0, must-revalidate`. Embedded state is a transformed presentation model, not the native document. |
| [Page-content JSON](https://www.espn.com/soccer/match/_/gameId/401915304?_xhr=pageContent) | About 502 KiB decoded / 59 KiB transferred; `max-age=600`. No native `header`/`keyEvents`/`entities` document. |
| [Client-declared summary](https://site.web.api.espn.com/apis/site/v2/sports/soccer/uefa.champions/summary?event=401915304&region=us&lang=en&contentorigin=espn) | About 454 KiB decoded / 37 KiB transferred; `max-age=1`. Thirty-five key events and thirty-three participants, but no structured participant roles. |

The [inspected client bundle](https://cdn1.espn.net/fitt/aec2bd5bbbe8-release-10-22-2026.2.0.5774/client/espnfitt/6447-5a6641b8.js)
uses ordinary site-v2 summary for its HTTP gamepackage resource. Its
`longPolling:true` path POSTs subscription messages to a discovered Fastcast poll
service; it is not a stateless current-snapshot GET. Versioned checkpoints are
announced by the protocol, not a verified permanent latest-document URL.

This does not prove that no other endpoint exists. It does rule out treating
the inspected summary/page routes as a simpler equivalent of the demonstrated
native feed. Recommend the owned Fastcast reader rather than a second decoder
for presentation JSON or actor inference from summary participant order.

## Runtime ownership

Use one deterministic per-fixture feed workflow, keyed by canonical fixture ID
and authority epoch. It supervises a heartbeating reader activity on a separate
`<base>-espn-reader` Temporal lane inside the existing worker processes. Reuse
the [vision-lane construction pattern](../../../internal/app/worker/worker.go).
Long-lived sockets must not consume the general activity slots needed by media
processing. This is a match owner, not another global cron polling job.

```text
scheduled discovery / tracking watchdog
    → ensure one fixture-feed workflow for an eligible owned fixture
        → reader activity owns socket + materialized document
        → validate native document and decode football observations
        → persist latest normalized state under a fenced source session
        → notify owner of changed state
    → owner reconciles changed facts and confirmation deadlines
        → atomic native event mutation and recoverable checklist state
        → existing post-commit discovery, cleanup and public notifications
```

The reader writes acquisition state, not public fixtures/events directly.
Short reconciliation activities use the durable normalized state, so either
worker can execute them. Never rely on a worker-local cache being present when
Temporal dispatches the next activity to another replica. Notify with compact
identity/revision data; do not put full Gamecast documents or every packet in
workflow history. A missed notification must heal from durable state and the
owner's scheduled work, not require the upstream to resend a goal. Wake identity
must include the persisted delivery ordinal, not only normalized revision:
readiness and semantic permission can change without a football revision.
Notifications can coalesce because ordered incident episodes are persisted first.

The owner serializes reconciliation and dispatches the existing post-commit
effects. Do not let the reader create a second teardown/spawn implementation or
run external effects inside the SQL transaction. Receipt retry and missed-effect
recovery need characterization against the existing poll workflow. Native event
reconciliation returns current checklist/cleanup work rather than a new edge
receipt. Do not dispatch only when `PublicChanged` is true: a lost commit response
must not lose a notification or workflow start.

Keep daily ingest and slow schedule discovery: sockets do not discover unknown
fixtures or league membership. The active coordinator can become a cheap
activation/ownership watchdog instead of a global HTTP-fetch/event-matching
loop. Staging discovery still handles changed kickoffs and emergency starts.
Do not create a new service unless measured process/memory isolation warrants
it; the first implementation should not require one.

Reader execution concurrency, document/patch/inflation limits, queue age,
reconnect traffic and peak memory need measured bounds before enablement.
Dedicated queue slots still share each worker's heap and container cap. A cap
must queue and report unmet tracking demand, not silently omit fixtures. Do not
reuse the diagnostic campaign's concurrency limit as a product coverage limit.

## Readiness and recovery

Retained native protocol frames establish a real replay boundary:

```text
subscription rc=200 → checkpoint mid=322 → replay mid=323, lt=true
                                              → live mid=324 nine seconds later
```

Expose catch-up readiness separately from historical-baseline classification.
Require a valid subscription/checkpoint, contiguous accepted updates and an
atomically applied replay-end marker (`lt:true`) or a valid contiguous live
publish. An acknowledgement, heartbeat or loaded checkpoint alone is not ready.

A caught-up quiet/terminal fixture need not wait for a new live packet forever.
Unchanged valid subscribed state can support continued observation. A disconnect,
sequence gap, failed patch/CDN replacement or liveness expiry immediately removes
readiness. Keep last-good facts for diagnostics, not as a fresh authoritative
empty inventory. Heartbeats prove liveness, not football-clock progress.

Apply deltas/replacements atomically and preserve separate checkpoint target and
wire MID under the [CDN protocol decision](../../decisions/2026-11-03-espn-cdn-directives-replace-documents.md).
Honor rate limits/backoff and stop on access refusal. A native feed removes the
paid REST polling tradeoff; it does not prove unlimited subscriptions, free
reconnect storms or an upstream availability guarantee.

Use distinct identities for fixture authority, reader-session fencing,
transport continuity, normalized-state revision and health-policy generation.
A zombie activity must not overwrite a successor's state or publish usable
observations after losing its fence. Durable readiness is unusable after its
lease/liveness deadline even if a crashed process left a ready flag behind.

A long source backoff must return its delay to the owner and release/reacquire a
fresh session when needed. Do not renew ready evidence from an activity heartbeat
while no source liveness has been established, or stretch the five-minute maximum
database lease to cover an arbitrary `Retry-After` interval.

## Confirmation policy: preserve intent, review mechanics

Today three 30-second presence observations imply roughly sixty seconds between
the first and third, plus detection/processing latency. This was a useful
poll/quota tradeoff. Counting three socket packets would not preserve it.

The [current transaction](../../../internal/infra/pg/provider_mutation_repo.go)
inserts a named event at count one, increments once per logical poll, and commits
the downstream trigger/checklist at count three. [Reconciliation](../../../internal/activity/monitor/reconcile_guarded.go)
then starts the event workflow in the same activity after commit; the
[first search](../../../internal/workflow/event.go) has normal config/query/recovery
setup but no extra deliberate initial spacing delay. Browser provisioning begins
at count one, during debounce. Absence decrements the counter rather than
resetting a full uninterrupted minute; a timer's contradiction/reset policy is
therefore a policy choice, not a mechanically identical replacement.

**Recommendation for review:** a configurable approximately sixty-second
confirmation window, driven by local durable timers and current ready source
evidence. It makes no extra ESPN request when the deadline arrives. Push handles
new information; timers express product policy. Keep browser warm-up inside the
confirmation interval, not after it.

Before implementing that policy, pin the transition table and tests for:

- When confirmation starts: source-confirmed occurrence versus usable search
  attribution. Unknown actor must not invent a name/ID or silently enter the
  old hard-delete path; missing clock must not block discovery.
- A contradictory update during confirmation: a continuous-stability window
  that resets is not the current symmetric counter's gradual decay/recovery.
- Continuity loss: whether pending confirmation restarts or retains bounded
  earned evidence. An offline wall-clock interval cannot establish stability.
- Removal and semantic correction: their evidence/window may differ from
  positive confirmation. Explicit `deleted-after-review` and mere omission
  are different source facts, not interchangeable strings.
- Return before removal versus return after terminal removal: the latter must
  receive a new generation/UUID, not revive revoked shares or an old workflow.
- Frontend confirmation display: the API currently exposes `debounce_count`.
  Do not fabricate a three-step count from a timer or silently break a consumer
  that displays it. The November 17
  [state-only confirmation decision](../../decisions/2026-11-17-confirmation-is-a-public-state-not-progress.md)
  settles this: keep the existing generic state and ignore the raw diagnostic;
  no new progress fields or timer publications.

The November 15 reconciliation increment now implements these transition rules;
its as-built ledger above supersedes this section's earlier open recommendation.
Production counters and public fields are unchanged. Terminal grace and
downstream-settlement checks are separate; changing source cadence does not
automatically remove either. Native completion must not infer pending work from
the old counter, and timer Pending alone is not a health/coverage assertion.

## Identity storage recommendation

Canonical IDs stay ours. ESPN IDs are text source references, never replacements
for existing numeric columns. Use database sequences seeded above existing
maxima, not concurrent `MAX+1`. During transition every new provider-created
identity must resolve/allocate through this boundary to prevent namespace
collisions. Preserve existing fixture numbers, UUIDs, legacy keys and media paths.

| Storage responsibility | Required invariant |
|---|---|
| Canonical team/player/competition parents | Typed numeric identities; prove the existing team-name record is complete before reusing it. Add only the missing small parents, not a general sports entity registry. Competition priority is explicit product metadata. |
| Separate typed source-reference tables | `(source, external_id)` maps to exactly one canonical identity in its namespace. No automatic ongoing name joins. |
| `fixture_source_refs` | One source-match reference binds one canonical fixture; one current reference per fixture/source. Retain reviewed historical aliases separately from the current reference. |
| Fixture authority assignments | Immutable `(fixture_id, authority_epoch)` ownership records and one current pointer, with correlated FKs to the same fixture/source reference. |
| Latest source-stream state | Latest-only normalized observation and bounded readiness/session/version evidence for the current owner; no permanent full-document or per-packet archive. Release heavy snapshot state after tracking closes. |
| `source_occurrences` | Unique source match/play identity bound to the same canonical fixture, bounded latest incident facts, generation allocator and one current event pointer. |
| Native binding on `events` | Unique source occurrence plus positive application generation; correlated FKs prove event, occurrence and fixture ownership. Events already are generations: do not add a duplicate generation lifecycle table. |

For old events, preserve `natural_key` unchanged. For native events, recommend
a null legacy key plus an explicit legacy-or-native binding CHECK. The old
`UNIQUE(fixture_id,natural_key)` continues protecting old events; the native
binding protects new ones. Native events must never enter the sequence parser
or nearest-clock matcher.

Unknown actor becoming identified enriches the same occurrence/generation.
Different proven actor, credited team or trackable kind is a semantic correction
requiring a reviewed generation transition, not a metadata overwrite that leaves
old clips attached. Generation selection, creation/removal, audit and current
pointer changes share the fixture/occurrence transaction. Pin correction timing
and conflicting-name handling before choosing final columns; one current pointer
alone does not define the pending-correction/publication policy.

Canonical event clock should retain nullable minute/extra and explicit period;
source order and reported score remain metadata. At the existing discovery/vision
boundary only, unavailable minute can retain the established zero/unverified
compatibility convention. Do not store invented zero precision or require clock
availability to search. Do not infer historical chronology from play ID or
promote source score context without validating its ordering/consistency.

Replace `Player.Known()` as the shared gate for identity, search, publication,
completion and deletion. A usable name without ID must be representable and
searchable. Public `player.id` therefore needs nullable support: preserving
fixture/event/share identity does not mean that every existing DTO type can
remain unchanged. No synthetic player ID or null-player fallback may hide the
available name. This is the migration's concrete FF-076 contract seam.

## Health, receipts and public effects

Namespace provider health by source and fixture health by authority epoch.
Do not reset timestamps on API-Football's singleton and call it ESPN evidence.
Source acquisition readiness/completeness guards are unconditional; they are
not merely recommendations disabled by shadow mode. Keep separate semantic
health diagnostics and their existing enforcement-policy decision.

Extend the existing atomic mutation guard with source identity, authority and
session/version evidence. Verify these before applying writes **or replaying a
cached receipt's public effects**. The current repository loads receipts before
fixture baseline checks; fencing only new SQL would still allow an old owner's
inline `fixture.status` result to escape after transfer. Recovery must preserve
receipt idempotency without republishing obsolete owner state.

Keep existing REST projections and `fixture.status`, `fixture.update` and
`event.update` responsibilities. The video pipeline remains provider-agnostic.
Coordinate nullable actor/clock and confirmation-display details with the BFF;
do not promise a zero-consumer-change cutover before those types are checked.

## Opportunities unlocked, not bundled feature work

- Remove the actor/clock occurrence heuristic and reserved sequence parsing
  from the new path; source identity survives attribution and clock refinement.
- Separate source confirmation/withdrawal from application confirmation/removal
  rather than treating every source row or disappearing array entry alike.
- Deliver status and scorer/assist refinements when they arrive instead of
  waiting for the next global provider request.
- Later use verified native order/score evidence to resolve equal-clock
  ambiguity, without changing current scoreline policy speculatively.
- Extend the same extraction boundary for lineups, match statistics, shots/xG
  and richer source names later. Optional enrichment must not gate goal data;
  do not persist all rich payloads in anticipation of an unspecified feature.

The graph/ranking, Twitter quota and OCR work remain independent. This design
does not replace Temporal, NATS or the media pipeline because the source changed.

## Cutover gates and observed carryovers

Read-only inspection around 07:00 UTC November 6 found the four application
processes on `4a45e2a8`. There were five processing-active fixtures, none with a
playing status. They require explicit reviewed mappings/dispositions, not a
condition that the active table eventually becomes empty.

| Canonical fixture | Observed state | Reported kickoff UTC |
|---|---|---|
| `1644336` Anaitasuna–Alavés | `pst` | November 3, 18:00 |
| `1644379` Tarancón–Levante | `ns` | November 5, 18:00 |
| `1644380` Tavernes–Valencia | `ns` | November 10, 20:00 |
| `1644363` Navalcarnero–Real Betis | `ns` | November 12, 18:00 |
| `1644376` Salamanca UDS–Celta Vigo | `ns` | November 13, 20:00 |

These repeat [FF-088](../../todo.md#ff-088--long-postponed-fixtures-never-leave-active-polling),
not a new claim that ESPN automatically fixes postponement. Do not permanently
open readers for every active NS row regardless of future kickoff. Define
tracking eligibility and slow rediscovery/reactivation explicitly. A reviewed
never-started row with no events/downstream work can transfer authority while
preserving lifecycle timestamps; played/draining history must not change owners
merely by toggling global config. No row was changed during this inspection.

The populated weekend snapshot contains no November 9 fixtures yet; that is not
proof Monday is empty. Recheck after subsequent ingest and independent ESPN
discovery, then inspect actual discovery/vision/upload work at release time.

Before authorizing production:

1. Land reproducible source/decoder commits and choose confirmation/correction
   policy. Finalize exact schema/constraints and consumer-nullability handling.
2. Port the repaired native protocol into application-owned code with bounded
   mock/replay tests: cold catch-up, quiet terminal state, CDN replacement,
   missing/reordered/duplicate messages, loss/recovery, cancellation and denial.
3. Test typed mappings/backfill/allocators, wrong-fixture FKs, concurrent
   generation creation, stale owners and stale receipt effects on disposable
   Postgres. Preserve every existing public identity/share and legacy key.
4. Replay real retained timelines through the new reconciliation path with
   disposable state and sinks for Temporal/NATS/media effects. Test timers or
   cadence under retries, gaps, refinement, correction, withdrawal and return.
5. Verify native extra-time/shootout periods, final-result status and shootout
   totals. Current decoder paths have synthetic-only coverage; completed normal
   league snapshots do not prove these knockout semantics.
6. Run a bounded application-owned live/shadow acceptance path, including restart
   and failover, before assigning production fixture authority. The independent
   recorder's success is useful evidence, not this implementation's acceptance.
7. Review all scheduled mappings and carryovers, drain/version old poll/ingest
   histories and approve the exact migration and release. Do not mix incompatible
   provider-shaped activity payloads across worker builds.
8. After all old-owned fixtures/producers are resolved, remove the mandatory
   paid client/key/startup probes and old runtime matcher. Retain only the
   historical provenance/replay types actually required; no permanent fallback.

The bounded comparison campaign ended at its November 10 05:00 UTC deadline.
Its retained captures remain parity evidence, not application-owned runtime
acceptance. No replacement campaign is required merely to revisit provider
selection, which is settled.

**Next:** consumer old-client acceptance, current mapping
approval/application and destructive enablement review, then separately approved production migrations,
coordinated source cutover and schedule enablement. Local
[native ingestion](../../orchestration/football-ingest.md) now adds durable
membership, reviewed onboarding, verified routes and six-hour never-started
tracking with slow refresh; source-exclusive composition now installs native
schedules paused behind database/Temporal inspection. The local owner connects
the reader to storage/reconciliation and protects native browser warm-up. The
bounded terminal-topic subscription verifies five full-minute confirmations and
graceful reader recovery, not new-goal latency, crash failover, peak capacity or
production video/publication effects. No source
authority change, new production reader, migration, deployment, historical
repair or credential removal is authorized by this proposal.

The [explicit-permission decision](../../decisions/2026-11-17-native-mutation-and-recovery-permissions-are-explicit.md)
now replaces hardcoded mutation caps with one default-off, enforcement-only
setting and adds exact-token same-authority access recovery. Neither is enabled
in production. Scoped consumer frontend/BFF `0361595` are deployed and verified;
explicit old-browser/installed-app handling remains required before nullable
producer responses. Deploying assets does not replace code in open sessions.
