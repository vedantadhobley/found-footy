# Canonical football identity and native events

**State:** storage schema and legacy identity backfill applied in production on
November 19, 2026; native runtime deployed at `cc977031` on November 20, with
native source schedules enabled. The
[migration record](./operations/espn-schema-migration-2026-11-19.md) preserves the
boundary: that migration created no ESPN bindings, authority or native events.
The later [reviewed binding batch](./operations/espn-resume-preparation-2026-11-20.md#approved-production-binding-batch)
applied ESPN crosswalks and never-played authorities without allocating canonical
IDs, changing stored priorities or starting readers. The deployed native
fixture owner calls these APIs; production acceptance is recorded in the
[current rollout](./operations/football-source-cutover.md).
This extends [source storage](./football-source-storage.md).
The later [reconciliation extension](./football-reconciliation.md) implements
continuous confirmation and canonical transitions; the deployed
[fixture owner](./orchestration/football-feed.md) connects that path.

## Canonical entity identity

`FootballIdentityRepo` has typed bind/resolve/create methods for teams, players
and competitions. The small `football_teams`, `football_players` and
`football_competitions` tables own numeric identity, not duplicate display
catalogs. Existing display fields stay where they are. Competition priority is
explicit stored product metadata, not an ESPN number.

`team_source_refs`, `player_source_refs` and `competition_source_refs` enforce
source identity and typed parent ownership. A team ID cannot satisfy a player
lookup. References cannot be retargeted; no delete/rebind API or automatic name
matching exists. Reviewed ESPN crosswalks reuse canonical IDs through Bind.

Migration and explicit `BackfillLegacy` share one SQL routine. It preserves
retained API-Football numbers, includes teams outside the alias cache and records
scorer/assist IDs. Native event rows are excluded: their canonical numbers must
not become invented API-Football references. Missing player IDs remain null;
a name alone never creates a fabricated player identity.

Three bounded integer sequences allocate new IDs. A short namespace lock
serializes backfill/binding/creation. Parent and source reference commit together;
concurrent calls for one source identity return one number. Repeated backfill
never rewinds a sequence. Invalid legacy numbers and conflicting mappings fail
explicitly rather than being silently repaired.

**A sequence does not solve mixed raw-ID ingestion.** A future vendor integer
can collide with a locally allocated number. Explicit backfill rejects that
conflict; it does not intercept the legacy runtime. Allocation must stay disabled
in production until all creation paths resolve source IDs or legacy creation retires.
Do not enable it beside raw-ID ingest and claim seamless mixed-provider safety.
The selected ESPN worker excludes legacy acquisition and raw-ID source writers;
that source exclusivity, not the sequence alone, permits native allocation.

Backfill is a reviewed pre-cutover operation. The later
[native fixture importer](./football-fixture-import.md) now adds fixture-number
allocation and immutable creation origin. Backfill excludes native-origin
fixtures, and shared fixture reads load stored competition priority. Unregistered
legacy fixtures retain their old ordering. Native creation has a deployed
owner caller; native membership must not enter the legacy-only alias/roster backfill
inputs without their own source-aware migration.

The [release-preparation review](./operations/espn-release-preparation-2026-11-19.md#pre-enable-blocker-complete-known-parent-bindings)
confirmed a cutover completeness requirement: the retained fixture-window
crosswalk covers only its participating parents. Missing ESPN references for
otherwise known legacy entities still take the normal allocation path. Review
and bind the complete available known parent catalog before native ingestion;
neither competition priority nor the negative-mutation permission cap prevents
that positive allocation. The
[version-2 cutover operation](./operations/football-source-cutover.md#reviewed-identity-and-never-played-preparation)
now accepts independent team/competition catalogs, pins their complete registry/
reference state in the review token and commits their bindings with the fixture
batch and receipt. A later-import regression verifies canonical parent reuse
outside the initial fixture window without parent allocation. Catalog review,
new images and isolated rehearsal are recorded in the
[parent-catalog preparation](./operations/espn-parent-catalog-preparation-2026-11-19.md).
The reviewed version-2 batch was applied to production on November 20 before
native ingestion and schedule enablement, as recorded in the binding receipt
linked above. Current membership and fixture parents are covered; this is not
an exhaustive historical crosswalk. Production selects ESPN without a paid-source
fallback.

## Event identity and clocks

`event.Event` now represents either a legacy natural key or an explicit native
occurrence/generation. Native rows use SQL NULL for the legacy key; the Go string
is empty only alongside a valid Native binding. No synthetic key is generated.

Canonical event minute is nullable; period is explicit `event_period`. SQL and
domain checks reject a legacy row without minute, invalid periods, negative
clocks and extra without a base minute. Native unknown minute remains null in
storage, audit and REST. Legacy constructors retain their concrete minute input
and numeric JSON values.

Shared readers support native identity through direct, batched, fixture and
recovery paths. Unclocked rows sort after known clocks without claiming
chronology. A surviving unclocked goal makes historical score boundaries unknown;
the projection does not invent a zero-minute goal or use the fixture's final
score. Existing equal-clock ambiguity rules remain.

Only discovery/vision/replay inputs retain the established zero/unverified
compatibility convention. Player IDs are not part of those workflow inputs;
event UUIDs, share IDs and media paths do not change.

`Player.Searchable()` recognizes a nonblank name without ID. Public player/assist
objects retain names with `id: null`; presentation and recency use that predicate.
`Player.Known()` retains the legacy matcher's ID-plus-name meaning. Legacy
matching/insertion rejects native rows instead of parsing an empty key or
silently changing votes. The independent operator UI also accepts null minute.

## Fenced native creation

`FootballSourceRepo.CreateSourceEvent` is storage, not a reconciler or scheduler.
It requires a live current authority/session, exact normalized revision,
processing-active fixture, same-fixture occurrence and confirmed trackable play
in the pinned ready snapshot. Canonical team IDs must already resolve; supplied
actor IDs now resolve or allocate inside the identity-locked transaction.
Caller-owned UUID and expected generation make retries explicit.

One transaction allocates generation, creates the ordinary event and its
`event.detected` audit, and moves the current occurrence pointer. First-seen is
database time of canonical creation, not invented historical arrival. A valid
retry returns the same row without another generation/audit; stale, expired or
superseded retries fail before returning an old result.

Creation sets counter zero, no presence vote and no downstream workflow. The
audit records that zero truthfully and retains null clock/source identity.
Audit failure or lease loss rolls back event, allocator and pointer. A live
generation cannot be overwritten. A removed historical UUID is never revived.

The reconciliation extension now reuses transaction-local creation, persists
accepted source facts and implements metadata refinement, correction/removal and
continuous confirmation. Its canonical creation preserves an earlier durable
first-seen receipt; this standalone method still uses database creation time.
The deployed owner integrates health policy and post-commit public/workflow
effects in the deployed native runtime. See [native ownership](./orchestration/football-feed.md).
No standalone generation reservation is introduced.

Native pending confirmation gates local fixture completion independently of
the legacy counter through `NativeReconcileResult.Pending`. The old completion
query's `debounce_count > 0` predicate does not represent a native event created
at zero and is not used as its substitute. Do not fabricate a vote.

## Compatibility and validation

The [consumer handoff](./design/proposals/espn-consumer-nullability.md) records
nullable minute and player/assist IDs plus explicit period. Window, targeted and
search responses share this shape. NATS dirty identities and subjects stay the
same; there is no second event DTO in the stream.

The existing `presentation_state` also covers native confirmation without a
fabricated poll count. `debounce_count` remains a deprecated numeric diagnostic,
not public progress; the [confirmation-state decision](./decisions/2026-11-17-confirmation-is-a-public-state-not-progress.md)
requires no new state, timer field or publication. Endpoint regressions pin null
clock/actor values and lifecycle independently of that diagnostic and clip count.

Disposable PostgreSQL tests cover typed mappings, backfill, concurrent allocation,
native read/replay, unknown clocks, name-only actors, fenced retries and atomic
rollback. Migration tests cover old durable suffixes and fresh installation
without renumbering legacy rows or media references. Native runtime and the scoped
consumer are deployed; their rollout records distinguish remaining natural
acceptance and old-client handling from local endpoint/storage tests.
