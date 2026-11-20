# Football source identity and reader storage

**State:** storage schema migrated to production on November 19, 2026; native
runtime deployed at `cc977031` on November 20, with native source schedules enabled.
The [migration record](./operations/espn-schema-migration-2026-11-19.md)
separates the legacy identity backfill from the later
[reviewed ESPN binding batch](./operations/espn-resume-preparation-2026-11-20.md#approved-production-binding-batch),
applied November 20 without starting readers.
This is the storage
foundation for the reviewed [ESPN migration](./design/proposals/espn-primary-provider.md).
Legacy source jobs remain paused and workers
now select ESPN. Reviewed unplayed fixtures have ESPN authority; reader sessions
require the separate eligibility/claim boundary below. The
default-off [fixture owner](./orchestration/football-feed.md) supplies the
persistence caller. The [current rollout](./operations/football-source-cutover.md)
owns production acceptance and operational state.

## Scope and identity

`FootballSourceRepo` reuses the traced PostgreSQL pool. Its foundation stores
reviewed source mappings, compare-and-swap ownership and latest-only normalized
evidence. Those methods never create fixtures/events, start discovery or publish
NATS. The later [canonical extension](./football-canonical-storage.md) adds fenced
native generation creation. The [fixture import extension](./football-fixture-import.md)
adds guarded native fixture creation/staging refresh. The reconciliation owner
is opt-in; the [native ingestion/controller path](./orchestration/football-ingest.md)
registers the caller; new schedules are installed paused and enabled separately. The
[reconciliation extension](./football-reconciliation.md) now folds
ordered deliveries into bounded occurrence episodes and applies the accepted
continuous-minute policy. Its deployed owner reuses those APIs.

| Storage | Invariant |
|---|---|
| `fixture_source_refs` | One `(source, external_id)` belongs to one canonical fixture; at most one current reference per fixture/source. |
| `football_memberships` | One complete successful native roster per explicit seed/season; stale refreshes cannot replace newer success. |
| `fixture_source_authorities` | Immutable `(fixture_id, authority_epoch)` assigns a source match belonging to that same fixture. |
| `fixture_source_state` | One current authority/session/state row per fixture; old documents are not archived per packet or epoch. |
| `football_source_health` | One source-keyed semantic policy/generation; separate from legacy provider health. |
| `source_occurrences` | One source match/play belongs to one fixture; actor and clock are not identity. |
| Native columns on `events` | An occurrence plus positive application generation identifies one ordinary event UUID. |

The source-foundation migration creates no fixture mappings or authority
assignments; the separate entity migration backfills only API-Football identity
references. A crosswalk
must first verify competition, participant identity, orientation and kickoff.
`BindFixture` is retry-idempotent and rejects a different canonical destination
or an unreviewed second current source ID. `ResolveFixture` can resolve retained
historical aliases, but no alias-switch operation ships here.

Database foreign keys correlate source match, occurrence, event generation and
canonical fixture. UPDATE guards reject source rebinds, authority-history edits
and native event-binding changes. These guards do not claim to stop a privileged
administrator from deleting and recreating history; no repository operation
exposes that behavior. Fixture deletion still cascades through the controlled
occurrence/event FK cycle.

## Authority, claims and delivery order

The separate counters have separate meanings:

- Authority epoch: changes when a fixture receives an explicit new source owner.
- Session generation plus caller-owned UUID: changes when a reader claim wins
  compare-and-swap under that authority.
- Continuity: the reader's local reconnect/baseline segment inside that claim.
- Delivery ordinal: orders every persisted update, including failures and
  heartbeats, which can share a wire MID.
- Wire/checkpoint MIDs: source protocol lineage, not ownership or confirmation.
- Revision: advances when the stored normalized football observation changes;
  heartbeats and byte-identical retries do not advance it.

`AssignAuthority` requires the expected epoch and a current reviewed binding.
It records immutable history and resets the current reader state atomically.
A same-assignment retry does not reset an already-running reader. This is a
storage primitive, **not** permission to transfer a played/draining fixture.
`ReviewFixtureTransfer` now provides the explicit eligibility/orientation review;
automatic onboarding applies only to native-origin or already ESPN-owned rows.

The application uses `NewFootballSourceRepoWithHealth` to fold ordered native
health before incident evidence and recheck it during reconciliation. The plain
constructor remains an explicit component/storage boundary without health;
it does not certify application readiness or supply a runtime policy bypass.

`ClaimSourceSession` requires the expected session generation and a fresh
caller-owned UUID. A retry with the same token returns its committed live claim
without renewing the lease. Expired/superseded retries cannot accidentally
reacquire the claim. A successor uses the current expected generation and a new
UUID; the old reader then fails its fence even if it is still running.
A restarted Run/process needs a new claim; token reuse is only for retrying
the same claim RPC, not resuming an unknown worker-local cursor.

`PersistSourceDelivery` checks the current authority and live session **before**
returning a retry result. The next ordinal must be contiguous. The same ordinal
is idempotent only for the same immutable delivery hash and cannot renew the
lease. Older deliveries, altered retries and old sessions fail closed. A new
continuity starts catching up without a snapshot; a heartbeat cannot invent a
baseline, restore a failed session or establish readiness by itself.

These short transactions reuse the canonical fixture advisory lock. Source
fetching and external effects never run inside them. The final evidence UPDATE
also checks database-time lease validity, so expiry during local processing
cannot resurrect the writer.

Ordered delivery persistence also advances each occurrence's bounded evidence
inside that transaction, using database time. A hidden withdrawal/return cannot
be erased by later snapshot replacement. Claims/releases revoke pending credit;
checkpoint first-seen facts can survive without earning ready time. The stored
application destructive permission defaults false and is independent of source
transport readiness. See the reconciliation ledger above for the full rules.

## Bounded snapshots and leases

The repository accepts explicitly supplied leases between one second and five
minutes. This is an upper safety bound, not a production renewal cadence. It
uses `clock_timestamp()` rather than a client timestamp to grant/check them.
`CurrentSourceState` returns an expired lease as `unavailable`, even if the
crashed process left a stored `ready` flag. A retained snapshot remains
diagnostic, not authorization to reconcile.

Snapshots contain `{ "version": 1, "observation": ... }`, at most 8 MiB of
normalized JSON. Both application validation and schema shape/version bounds
apply. Source identity must match the pinned authority. No raw Gamecast
document, token, socket session secret or per-packet journal is stored.

`ReleaseSourceSession` expires only its matching fence and drops the heavy
snapshot. A delayed release cannot clear a successor. New claims, reconnect
segments and authority changes do not inherit usable old readiness.

Transport-ready partial inventories remain partial. None of these operations
turns a heartbeat, replay or elapsed lease time into a confirmation vote or an
absence-safe inventory. Native semantic health remains a separate source/authority
assessment, never a consequence of acquisition readiness alone.

The owner integration adds bounded `last_failure`, database-owned
`retry_not_before` and sticky `access_refused` controls. They commit with a
failure delivery, survive release/replacement and gate claims. A repeated
receipt extends neither hold nor lease. A shorter hint cannot shorten a hold;
ready recovery clears expired retry state, not refusal. The explicit
[access-recovery operation](./operations/football-source-cutover.md#reviewed-access-refusal-recovery)
can clear one reviewed refusal under its exact observed token, without changing
authority or erasing historical failure/Retry-After. It advances a nonlive reader
fence, clears acquisition/unfinished credit and atomically records an idempotent
fixture audit in the existing event log. No automatic unblock operation ships.
The small constraint/index migration adds no table or column.

The local [reviewed cutover operator](./operations/football-source-cutover.md#reviewed-identity-and-never-played-preparation)
now composes parent/fixture bindings and eligible never-played transfers in one
atomic transaction. Its read-only preview pins the complete bounded retained
inventory; exact-token apply reuses the existing lock order and transfer policy,
starts no reader and commits one global retry receipt. Completed history receives
bindings only. Version 2 requires explicit independent team/competition catalogs,
including known parents outside fixture membership; their registry metadata and
both reference directions are token-bound and included in the atomic receipt.
No new migration is needed for this extension. Existing source recovery/health
controls are not an operator reset. No reviewed ESPN mapping or authority changed.
The separately approved storage migration, legacy-worker drain and source schedule
pauses are recorded in the
[current cutover ledger](./operations/football-source-cutover.md#current-production-rollout).

`fixture_source_state.health_evidence` retains versioned, bounded authority
causes, causal baselines, source-policy generation and the last ordered delivery
time. Claims/releases preserve unresolved causes; a new authority resets its
envelope. DB-only watchdog assessments advance health assessment time, not the
ordered delivery timestamp used to prove fresh recovery. Source-level policy
uses its separate table and never inherits API-Football history. Policy-generation
changes revoke old destructive credit without resetting positive confirmation
timers or tweet cutoffs. See [native health](./native-football-health.md).

The local [fixture lifecycle](./football-fixture-lifecycle.md) also folds every
ready phase into `terminal_since`, one database-owned timestamp per current
terminal episode. Known nonterminal facts clear it; unknown phases, gaps and
replacement claims preserve it. Authority change resets it. It is retirement
evidence, separate from canonical final-whistle display recency, and is not part
of immutable delivery hashes. The additive migration invents no historical time.

## Native event schema and compatibility

Existing event UUIDs, legacy natural keys, fixture IDs, shares and asset paths
are unchanged. Legacy rows retain a non-null natural key and null native
binding. Native rows require a null legacy key, an occurrence and a positive
generation. The schema rejects partial or mixed bindings and duplicate native
generations. The occurrence's optional current pointer must reference that
same occurrence, fixture and generation; it is not a free event UUID.

Generation transitions must create/retire events, update the
allocator/current pointer and record their audit in one fixture transaction.
No standalone generation reservation exists. The canonical extension now commits
initial generation creation atomically; the reconciliation extension adds
confirmation, refinement, removal and successor generations with accepted facts,
audit and downstream checklist changes in the same transaction.

Shared scanners now support native identity and nullable clock, and the
canonical extension adds typed entity references, allocation and legacy backfill.
The legacy-writer guards and compatible consumer are deployed. Native creation
must still use the reviewed source-aware runtime and fenced owner, never direct
raw-ID writes or unreviewed authority changes. See the
[current rollout ledger](./operations/football-source-cutover.md#reviewed-rollout-order).
New runtime creation paths must be source-aware before local allocation is
enabled; a sequence cannot predict future raw vendor IDs.

## Validation and release boundary

The ordered migration supports both the fresh snapshot and an old durable
prefix. Tests retain legacy fixture/event/asset identity across upgrade, repeat
migration/startup verification, exercise native XOR/correlated foreign keys and
fixture cascades, and reject immutable binding rewrites. Repository tests use
disposable PostgreSQL for claim races, retry order, expiry and successor fences.
No public provider or production resource is used by these tests.

The new tables belong to post-migration schema verification, not the historical
baseline gate; otherwise an old database could never reach the migration that
creates them. No old migration is changed.

The native-ingestion suffix adds verified route metadata and monotonic first-play
proof without inventing historical values. A binding with no route cannot start
a managed reader. Route changes revoke current readiness/lease atomically;
inactive routed fixtures reject late claims/deliveries. Reader startup and
reconciliation also verify the owner's pinned route. These tracking fences do
not clear durable source refusal, retry controls or health causes.

The API-Football mutation repository, direct fixture/event writers and health
paths now reject native-origin or ESPN-owned fixtures before applying writes
**or replaying cached receipt effects**. Legacy selectors exclude native rows
before source requests; generic public/history reads remain all-source.
Provider-neutral downstream completion cannot overwrite native removal state.
Source selection/schedule drain, consumer acceptance and bounded
live/restart acceptance still gate cutover. This local integration changes no
production owner, schema or runtime flag.
