# Football source selection and cutover

**State:** ESPN is selected at `cc977031`; initial ingestion passed and all three
native source schedules are enabled. Both workers, API and Twitter run the
compatible release. All three legacy source schedules remain paused. The approved
schema/backfill, reviewed bindings and native configuration are applied. First
live goal/video delivery passed; discovery completion and terminal acceptance
remain in progress. Credentials are unchanged. The
[decision](../decisions/2026-11-16-source-cutover-requires-paused-and-drained-work.md)
defines the boundary; [native ingestion](../orchestration/football-ingest.md)
defines acquisition/onboarding.

## Current production rollout

At November 19, 2026, 03:12 UTC (November 18, 22:12 in New York), the approved
production preparation has paused only `ingest-scheduled-daily`,
`active-poll-scheduled` and `staging-poll-scheduled`. Raw schedule descriptions
confirm each pause, zero buffered actions and no scheduled running execution.
Other schedule fields are unchanged except the operational pause note.
`twitter-maintenance-scheduled` remains unpaused and its definition is unchanged.

The latest execution for each source schedule completed without pending work;
running-workflow visibility and current downstream debt were empty at the check.
The known historical August smoke checklist was excluded by its exact workflow
ID, not by fixture. No fixture was active; the next staged kickoff was November
20 at 00:30 UTC. These reads do not exclude a later manual start or prove old
processes are stopped: both old worker replicas were still running at that check.

At November 19, 06:09:30 UTC, the separately approved stop/drain completed for
`found-footy-prod-worker-1` and `found-footy-prod-worker-2` only. Both exited zero,
without OOM/error; each logged Temporal worker stops and a clean binary shutdown.
The immediate precheck found no active fixtures, running workflows or current
downstream debt, and confirmed paused/unbuffered legacy schedules. Postchecks
confirm no running workflows, identical schedule descriptions and unchanged API/
Twitter container identities, uptimes and restart counts. API health and the
fixture read endpoint pass; Postgres, Garage and Temporal remain running.

At 06:30:37–06:30:38 UTC, the separately approved
[schema migration](./espn-schema-migration-2026-11-19.md) committed all ten pending
files from candidate `483ed7fb`, after an owner-only backup and full restore
rehearsal.
It preserves historical IDs/facts and adds native storage plus legacy identity
references; it creates no ESPN binding, authority or reader. Required-object,
ledger, history and API checks pass. The old API stays online but must not be
restarted against the new schema; deploy the compatible candidate before native
writes. A shared maintenance run queued after worker stop remains unexecuted;
it was inspected, not canceled or altered.

The API and existing media remain available. New source polling/ingestion stays
paused and workers are stopped until the approved ESPN cutover or an explicit
resumption; do not leave this preparation state past the next match. No workflow
was canceled, application container recreated or provider enabled. The separately
approved binding batch is recorded below; release/enablement still require
their separate approvals. Private before/after and latest-execution evidence
is retained under `data/found-footy/provider-cutover-review-2026-11-18/` in
`source-pause-2026-11-19/`, with its own hashes; earlier evidence is unchanged.
The worker-drain prechecks, exact targets, terminal result, shutdown logs and
service/schedule verification are retained beside it in
`worker-drain-2026-11-19/`, with hashes. No container or durable data was deleted.

The [November 19 image preparation](./espn-release-preparation-2026-11-19.md)
built and checked all four immutable application images at `7dcc4fcf`, without
deploying them. It found a pre-enable gap: the fixture manifest does not bind
all available known team/competition parents. Complete that reviewed crosswalk
independently of fixture membership before native ingestion can allocate new
parents. Mutation permission off is not an allocation hold. The images are
historical candidates, not the source-switch release. The
[version-2 parent-catalog preparation](./espn-parent-catalog-preparation-2026-11-19.md)
now records reviewed available identities, rebuilt candidates at `483ed7fb` and
an isolated real-operator rehearsal. The later approved production apply is
recorded below; runtime enablement still remains. The reviewed
crosswalk covers current membership and fixtures, not every historical opponent.

The [November 20 resume preparation](./espn-resume-preparation-2026-11-20.md)
found that two staged MLS fixtures played while processing remained stopped.
They require completed bindings, not the original never-played transfers. Their
six goals/videos were not ingested; binding or importing completed legacy rows
will not recover them.
A real header exposed an integral-decimal parser defect, now fixed and rebuilt
at `cc977031`. Replacement-image checks and full-database repair/retry rehearsal
pass. The separately approved result-only repair committed at 16:23:07 UTC:
Orlando 1–3 Cincinnati and Seattle 1–1 RSL, with RSL winning penalties 4–2.
Only those two fixture rows and four lifecycle audit entries changed; all other
fixture/event/media fingerprints match and API health/results pass. There are
now 36 staged and 1,275 completed fixtures, with no active fixture. Today's first
independently verified kickoff is 19:30 UTC.

At 16:33:06 UTC, the separately approved version-2 binding batch committed using
the exact retained preview token and still-fresh header evidence: 216 team,
27 competition and 64 fixture references, including 28 completed bindings and
36 never-played authority assignments. All assignments are epoch one with no
reader session/lease. The single global cutover receipt is durable. Fixture,
event, media, registry/priority, legacy-reference and allocator fingerprints are
unchanged. No reader, source call, workflow or public message was started by
apply; both workers and all three old source schedules remain stopped/paused.
The [resume record](./espn-resume-preparation-2026-11-20.md#approved-production-binding-batch)
links the exact manifest, operation receipt and postchecks. Coherent candidate
release and native schedule enablement remain unapplied.
Do not start a legacy writer against the prepared ESPN authorities.

The separately approved production configuration then added the ten reviewed
native settings, validated at 17:15:25 UTC: ESPN selection, eight 2026 membership
seeds, 27 competition priorities, sixteen reader slots per worker, 24-hour roster
cache, thirty-day lookahead, six-hour unstarted grace, fallback priority 100,
native mutation permission and health enforcement. Every pre-existing dotenv
byte, ownership and mode is preserved; credentials and pipeline settings are
unchanged. Compose and the real worker configuration parser pass without network
access or adapter construction. No service was recreated, source contacted or
schedule enabled. The [configuration record](./espn-resume-preparation-2026-11-20.md#approved-production-configuration)
retains secret-free validation proof. Deployment/enablement are still separate
approvals, and compatible old-browser handling must be confirmed before release.

At 19:05 UTC, the separately approved no-build release recreated only both
workers, API and Twitter at `cc9770313581f8e2dd3b04a348f62bc6a95a8cb5`, baked
`2026-11-20T15:54:05Z`. All four runtime identities, health and worker polling
checks pass with zero restarts. Native schedules were installed paused with the
reviewed inputs/cadences; legacy schedules remain paused/unbuffered. Stateful
service identities and fixture/event/media fingerprints are unchanged. No native
ingestion, reader or source schedule action ran. The queued shared maintenance
probe failed on a cold-start connection refusal before Twitter listened; Twitter's
own startup verification subsequently reports healthy. It was not manually retried.
The [release record](./espn-resume-preparation-2026-11-20.md#approved-production-release)
retains this warning and the exact validation. Initial native ingestion and
schedule enablement remained separately approval-gated before today's kickoff.

The separately approved initial `FootballIngestWorkflow` then completed at
19:12:58 UTC in seven seconds, with future discovery on and retention off. It
returned 60 fixtures (38 retained and 22 new Sunday fixtures), refreshed all
eight memberships and reported no errors/stale coverage. Canonical parent
catalogs/priorities and event/media fingerprints are unchanged; no duplicate
oriented kickoff was found. Today's three matches retain reviewed IDs/routes
and remain staged, correctly outside their five-minute activation windows.
No reader started. Routine source schedules remain paused pending their explicit
enablement; the [acceptance record](./espn-resume-preparation-2026-11-20.md#approved-initial-native-ingestion)
retains exact input, history/output and API/SQL checks.

At 19:18:58–19:19:00 UTC, separate approval enabled only
`football-ingest-scheduled-daily`, `football-feed-watchdog-scheduled` and
`football-schedule-refresh-scheduled`. Definitions, inputs and policy were
revalidated first; only pause state/operational notes changed. All three legacy
definitions remain identical and paused. The first natural watchdog at 19:19
completed successfully with zero candidates, correctly before today's activation
windows. Daily ingestion retains its normal future-discovery/retention input;
next daily run is November 21 at 00:05 UTC, with slow refresh at 19:30 today.
The [enablement record](./espn-resume-preparation-2026-11-20.md#approved-native-schedule-enablement)
retains the exact before/after definitions and terminal proof.

The 19:25 watchdog naturally activated Bayern–Köln and started its epoch-one
owner, five minutes before kickoff. The real ESPN reader reached `ready` with a
live lease, accepted revision/wire state and no acquisition failure. First-goal
confirmation and public video delivery were subsequently observed; terminal
fixture retirement remains under natural validation.

The current runtime is now `c1794f5f`, built at 22:00:56 UTC and deployed after
all event browsers drained. This normal metadata follow-up preserves existing
authority, schema, configuration and source schedule states. Four process
identities/health and three resumed native readers pass; no historical repair
or manual ingestion ran. Country enrichment awaits a normal scheduled run.
The [metadata release record](./espn-resume-preparation-2026-11-20.md#metadata-follow-up-release)
also distinguishes the already-proven first native goal/video from remaining
natural acquisition/retirement acceptance.

## One selected runtime

`FOOTBALL_PROVIDER=api-football` preserves the existing production default.
`FOOTBALL_PROVIDER=espn` selects the native runtime and requires explicit ESPN
membership seeds. There is no automatic fallback or per-request source voting.
The former local `ESPN_RUNTIME_ENABLED` variable is removed; an unknown retained
dotenv key does not select ESPN.

Only the selected source's settings are parsed and validated. ESPN mode requires
no API-Football key and does not instantiate or probe that client. API, migration
and replay binaries do not consume the worker selector. Changing it does not
rewrite fixture creation provenance, source references, authority epochs or IDs.

Native mutation permission is a separate default-off `ESPN_MUTATIONS_ENABLED`.
When true it requires `PROVIDER_INTEGRITY_MODE=enforce`; startup rejects an
observe-only configuration. Both ready delivery and reconciliation receive the
same resolved permission. This permits the existing guarded correction/removal,
fixture-regression and retirement paths; it bypasses none of their SQL evidence,
health, identity, lease, timer or downstream-settlement checks. Source selection
alone does not enable mutations. The production dotenv now selects enforce/on
for the approved ESPN release, now consumed by both workers. The source
schedule pauses, legacy-worker stop, schema/backfill, exact two-fixture historical
result repair, reviewed binding batch, configuration edit, coherent release and
native schedule enablement above are the applied rollout actions. Legacy
source schedules remain paused; no automatic paid-source fallback is configured.
With permission off, removals/corrections and tracked terminal retirement remain
held even after their time windows; that is bounded acceptance mode, not a
finished routine-production cutover.

Shared event discovery, video/OCR/selection, legacy VideoWorkflow compatibility,
retention, NATS publication, Firefox ownership and Twitter maintenance remain
available. Native schedule refresh retains the existing orphan reaper independent
of configuration/read failures and empty inventories. Source-specific ingestion
and monitoring executors are not shared between providers.
ESPN mode registers neither the old source coordinators nor their activities,
so replaying a cached/reset old source run cannot emit shared publication through
the native poller. Old definitions remain in source for offline replay/recovery.

## Startup gates

Before any activity/workflow queue starts polling:

1. Verify the exact schema/migration ledger as before.
2. Read durable fixture/identity prerequisites. ESPN refuses active legacy
   fixtures without a current ESPN authority. A binding alone is not authority.
   Legacy mode refuses native fixture/authority history or allocated team/player/
   competition IDs without a matching raw-ID API-Football reference.
3. Inspect opposite-source Temporal schedules. They must be absent, or paused
   with raw `buffer_size=0`. The raw RPC is required: the SDK's schedule DTO does
   not expose that buffer count.
4. Follow running and recent scheduled workflow references to the **latest** run
   for each workflow ID, not only its original run. Continued/retried work must
   drain. Read every visibility page for manually started opposite workflows and
   describe their authoritative latest state. Native owners also block a return
   to legacy mode. Closed stale visibility entries are harmless only after that
   authoritative read; unavailable or malformed data fails.
5. Install only the selected source's schedules, then start pollers. The shared
   Twitter-maintenance schedule remains source-independent.

Temporal inspection is bounded to thirty seconds, with execution/page limits.
The database read has a ten-second deadline. Failed prerequisites cause startup
failure, not polling, automatic repair, source transfer or schedule mutation.

These checks do **not** prove every future mapping or establish distributed
ownership of the whole application. An old process can race a read-only check;
workflow visibility can lag. Stop/drain all old replicas and exclude new manual,
reset, backfill and schedule-trigger operations throughout the cutover.

## Native schedule installation

| Schedule | Workflow | Initial cadence |
|---|---|---|
| `football-ingest-scheduled-daily` | `FootballIngestWorkflow` | 00:05 UTC; future lookahead and retention explicitly enabled |
| `football-feed-watchdog-scheduled` | `FootballFeedWatchdogWorkflow` | Existing fast interval, default thirty seconds; DB-only |
| `football-schedule-refresh-scheduled` | `FootballScheduleRefreshWorkflow` | Existing slow cron, default fifteen minutes; includes orphan reaping |

New native schedules use overlap `SKIP`, a one-minute catch-up window and
`paused=true`. They have no immediate trigger/backfill. An explicit later action
enables them; restarting a worker does not unpause them. Existing compatible
operator state/cadence is preserved. Wrong workflow, queue, action ID or input
fails instead of being silently adopted. A concurrent create receives the same
validation. Partial installation is recoverable because new actions stay paused.

Legacy schedule IDs/actions remain unchanged in legacy mode. Neither mode
automatically deletes, pauses, updates or takes over the other source's jobs.
The native jobs replace the three existing source responsibilities; they are not
an extra running polling layer.

## Reviewed rollout order

This is a checklist, not production authorization. Every actual production
mutation still needs its explicit per-action approval.

1. Review the bounded application-owned acceptance below and finish the
   [consumer compatibility handoff](../design/proposals/espn-consumer-nullability.md).
   Its nullable types and state-only confirmation contract are settled locally.
   The consumer reports implementation/tests at `f6bc61e`, plus compatibility
   correction `d7643c9`; the isolated frontend and BFF are deployed and verified
   at `0361595`. Explicit old-client handling remains: open tabs/installed-app
   sessions must load the new bundle before nullable responses reach them. The
   terminal-topic/graceful-reader test is not a production canary or
   destructive-transition acceptance. Native
   mutation permission remains default-off until a separately reviewed
   enforcement-mode enablement.
2. Review current retained fixture mappings, participant orientation and exact
   source competition routes, including future staged fixtures and any completed
   fixture inside the intended native import window. This prevents duplicate
   canonical fixtures. Do not treat a successful startup gate as that review.
3. Assign a reviewed disposition to legacy active carryovers. Played/draining
   fixtures must finish under their owner; never transfer them through a global
   toggle. A never-played transfer uses the explicit reviewed batch below.
4. Pause the three legacy source schedules. Drain their executions, buffered
   actions and in-flight work. Stop/drain **all** old worker replicas; prevent new
   manual starts. Capture exact state and a compatible recovery plan.
5. Apply the separately approved additive migrations and reviewed bindings, and
   deploy a coherent immutable worker release with the same selector on all
   replicas. The source switch needs no new migration of its own.
6. Confirm startup prerequisites and that new native schedules are paused. Read
   their exact workflow, queue and inputs before any explicit manual acceptance
   run or unpause. Verify source delivery, confirmation, public updates and
   downstream progress before enabling routine ingestion/tracking.
7. After approved enablement, verify native jobs and owner health, old jobs still
   paused, reader recovery, graceful drain and final completion. Remove the paid
   credential/subscription and then retired composition code only after the
   accepted source cutover; no permanent paid fallback is intended.

There is no automatic flip-back. Raw-ID creation is unsafe after local identity
allocation, including parent rows that outlive a fixture. Recovery needs the exact
schema, identity and Temporal state, not merely an older image or selector.

## Reviewed identity and never-played preparation

`prepare-football-cutover` is implemented and its reviewed version-2 batch was
applied to production on November 20, as recorded above.
It loads PostgreSQL configuration only and verifies the migration ledger. It
makes no source, Temporal, NATS, Firefox or inference calls and changes no runtime
selector or schedule. Migration `20261117_02_reviewed_football_cutover` adds one
partial unique receipt index and one audit scope/operation constraint; it adds
no table or column and grants no ownership by itself. The
[batch decision](../decisions/2026-11-17-reviewed-cutover-is-one-atomic-batch.md)
defines the transaction and review boundary.

Prepare a strict JSON manifest using the
[fictional input example](./football-cutover-manifest.example.json). The example
is syntax, not an approved mapping. Replace its IDs, source headers, UTC window,
observation times and evidence hashes with the current reviewed inventory.
The evidence hash is SHA-256 of retained source evidence; it is an operator
attestation, not something the command fetches or authenticates. Use manifest
`version: 2`; version-1 fixture-only inputs are rejected before database access.
The [parent-catalog decision](../decisions/2026-11-19-cutover-binds-independent-parent-catalogs.md)
defines this extension. It needs no additional schema migration.

- List all noncompleted retained fixtures, regardless of kickoff, and all
  completed fixtures whose kickoff is in `[from, until)`. The interval must not
  exceed fourteen days. Extra explicitly reviewed completed history is allowed.
  The manifest is capped at 128 fixtures and 2 MiB. A larger/missing inventory
  blocks apply; do not split it into partial applies to evade coverage.
- Declare independent `teams` and `competitions` arrays, up to 512 teams and
  128 competitions. Each entry pins its canonical ID, ESPN source ID,
  `observed_at` and `evidence_sha256`. Include the complete reviewed available
  known-parent crosswalk, not only the fixtures' participants. Fixture entries
  must match these explicit declarations exactly; nothing is inferred from
  names or fixture membership. Duplicate canonical or source IDs are rejected
  even when the repeated pair is identical. A parent-only manifest is allowed
  only when no fixture requires review under the unchanged inventory rule.
  Parent identity evidence may be historical but cannot be future-dated; the
  fifteen-minute freshness rule applies to never-played fixture transfers.
- Pin exact canonical home/away/competition IDs and source participant/competition
  IDs, competition route and kickoff. Source IDs are not canonical numbers.
  Existing parent registries must exist after the additive backfill; preparation
  never allocates them or rewrites display names and competition priorities.
- `bind_completed` requires a completed canonical fixture and a terminal source
  header. It adds identities but changes no ownership, event, media or lifecycle.
- `transfer_unplayed` requires legacy origin, NS/PST status, no play proof,
  no event rows (including removed rows), no source occurrences and no live
  reader lease. Its source header must also be NS/PST with no play proof and
  have been observed no more than fifteen minutes ago, never in the future.
  Every entry pins `expected_epoch`, zero only when no authority exists.
- The activation and unstarted windows are explicit seconds, not inferred from
  whichever worker config happens to load. Existing transfer preparation can
  activate due staging rows or return overdue never-played active rows to
  staging. It starts no reader and emits no public update. Review these effects
  and keep source jobs paused until the separate runtime release.

After separately approved migrations, inspect the consistent read-only preview:

```sh
/found-footy-ops prepare-football-cutover --manifest '<reviewed-manifest.json>'
```

It returns bounded per-team, per-competition and per-fixture diagnostics, missing
inventory and an `expected_token` only when eligible. Preview creates no bindings, allocations,
leases, audits, time credit or source probes. The token hashes the normalized
manifest and relevant canonical/reference/ownership facts, including catalog
metadata and both reference directions for every declared parent. A priority or
binding change outside the fixture window still invalidates approval. The token
does not hash heavy retained documents or changing database time.

Before approving apply, pause/drain all competing schedules and executions,
stop/drain old worker replicas, and exclude manual/reset/backfill writers.
The command cannot establish that external condition. Run a fresh preview after
draining; routine polls may have changed the earlier token. Then apply with that
exact token and one retained operation UUID:

```sh
/found-footy-ops prepare-football-cutover --manifest '<reviewed-manifest.json>' \
  --expected-token '<reviewed-sha256>' --operation '<stable-operation-uuid>' \
  --mappings-reviewed --writers-drained --apply
```

One thirty-second operation commits all parent/fixture bindings, eligible
transfers and a global `football.cutover_applied` receipt together, or rolls them
all back. Apply takes the existing identity → health → sorted fixture locks,
then sorted team/competition catalog row locks and rechecks the preview. It
binds each parent once, not once per fixture. It never substitutes a fresh token
after drift. The version-2 receipt includes `committed_teams`,
`committed_competitions` and the existing `committed` fixture list.

Retain the manifest, token and operation UUID. A lost-response retry with that
same request returns `already_applied`, the immutable receipt and a distinct
current plan, even if the fixture has since started or disappeared. Current
ineligibility is not evidence that the original commit failed. A new operation
cannot reprepare an already ESPN-owned transfer or use a changed request under
the old UUID. Neither a receipt nor ownership grants a live reader lease.

Production apply, worker release, source selection, mutation permission and
schedule enablement remain separate approvals. Preserve the exact schema,
identity and Temporal state for recovery; do not assume an old raw-ID worker
can safely take over after preparation.

## Reviewed access-refusal recovery

The local `recover-football-access` operator subcommand resolves one reviewed
acquisition refusal, not a semantic health restriction. It consumes PostgreSQL
configuration only, verifies the migration ledger and uses a thirty-second
operation bound. It creates no browser, HTTP probe, Temporal call, workflow or
NATS message. Production apply still requires approval for that exact operation.

First run the read-only plan against the exact fixture:

```sh
/found-footy-ops recover-football-access --fixture-id '<fixture-id>'
```

Inspect `eligible`, the current authority/session, verified route, last failure,
Retry-After and `expected_token`. Confirm that the access problem has been
reviewed before approving apply; the command cannot prove access is restored.
Re-use that exact token and one stable operation UUID:

```sh
/found-footy-ops recover-football-access --fixture-id '<fixture-id>' \
  --expected-token '<reviewed-sha256>' --operation '<stable-operation-uuid>' \
  --access-reviewed --apply
```

Apply rejects changed observations instead of silently generating a new plan.
Its transaction locks in the existing health-before-fixture order, clears the
one refusal, revokes the old reader generation/readiness/lease and resets
unfinished confirmation. It preserves source authority, route, revision, accepted
events, tweet cutoffs, health causes, terminal evidence and any Retry-After.
It commits `fixture.source_access_recovered` in the same transaction. Failure
to write that audit rolls back recovery.

The existing event-log receipt and unique operation UUID make a lost response
retry-safe. Repeat the same request, not a new operation ID: the result reports
`already_applied` and the **current** state without clearing a newer refusal.
An active Retry-After can still make `current.blocked` true after successful
clearance. Old owners drain normally; the existing watchdog assures a successor
when acquisition becomes eligible. No same-authority recovery can mark health
trusted or claim that a ready baseline already exists.

Migration `20261117_01_recover_source_access` separates historical
`last_failure='access_denied'` from the active `access_refused` ban while retaining
the reader-history and other recovery checks. It adds one partial unique audit
index, no columns or tables. The migration and operation are local/unapplied;
neither is authorization to mutate production.

## Validation

Offline tests cover selective config parsing, paid-client exclusion, legacy
writer registration, pause/buffer requirements, latest-run and paginated manual
execution inspection, stale visibility, failures and concurrent schedule creation.
Existing capped disposable PostgreSQL/Temporal helpers exercise actual SQL,
schedule serialization, continued-as-new, buffers and manual-workflow draining.
No provider, inference node or production resource is used by those tests.

The local runtime safety scenario composes the real owner, canonical transaction,
Temporal discovery/checklist and media-cleanup repositories. Scripted source
updates exercise withdrawal, canceled discovery, failed deletion/retry, fresh
return and scorer-correction generations, discovery-debt retirement holds and
acknowledged terminal publication. It uses shortened test-only windows and fake
provider/object/fleet/publication I/O. Recovery tests cover stale tokens,
concurrent retries, preserved holds, atomic audit rollback and the actual
constraint/index migration. Neither test suite enables production permission.

The separate November 17
[bounded acceptance and mapping review](../design/audits/espn-native-acceptance-2026-11-17.md)
passed a real ESPN subscription through disposable PostgreSQL/Temporal, the full
confirmation minute, five discovery dispatches and graceful reader replacement.
Every retained fixture in the thirty-row snapshot has one header-validated
counterpart; no binding was applied. The source match had finished before the
test, and downstream effects were faked. The scoped consumer is deployed and
verified; old-client acceptance, current mapping
approval/application, production migration and mutation-permission enablement,
and the actual pause/drain/release remain. Any real access refusal needs its own
reviewed recovery operation. This is not production enablement or a
new-goal-latency measurement.

The November 18 [cutover inventory refresh](../design/audits/espn-cutover-review-2026-11-18.md)
adds fresh header/offline validation and a successful real operator apply/retry
on an isolated fixture projection. It is not a full production restore or
production apply. Normal legacy polls changed timestamps during review;
refresh transfer headers and the actual preview after the approved pause/drain.
The proposed manifest and rehearsal token are not production authorization.
