# Football source selection and cutover

**State:** implemented locally on `feat/espn-primary-provider`; not deployed.
Production still uses API-Football. No production schedule, dotenv, migration,
source binding or credential changed. The
[decision](../decisions/2026-11-16-source-cutover-requires-paused-and-drained-work.md)
defines the boundary; [native ingestion](../orchestration/football-ingest.md)
defines acquisition/onboarding.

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
   Its nullable types and state-only confirmation contract are settled locally;
   the BFF/browser implementation, deployment and acceptance remain. Deploy the
   compatible consumer before nullable producer responses reach users. The
   terminal-topic/graceful-reader test is not a production canary or
   destructive-transition acceptance. Native
   destructive permission remains capped false until a separately reviewed
   enablement.
2. Review current retained fixture mappings, participant orientation and exact
   source competition routes, including future staged fixtures and any completed
   fixture inside the intended native import window. This prevents duplicate
   canonical fixtures. Do not treat a successful startup gate as that review.
3. Assign a reviewed disposition to legacy active carryovers. Played/draining
   fixtures must finish under their owner; never transfer them through a global
   toggle. A never-played transfer uses the explicit per-fixture command.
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

## Validation

Offline tests cover selective config parsing, paid-client exclusion, legacy
writer registration, pause/buffer requirements, latest-run and paginated manual
execution inspection, stale visibility, failures and concurrent schedule creation.
Existing capped disposable PostgreSQL/Temporal helpers exercise actual SQL,
schedule serialization, continued-as-new, buffers and manual-workflow draining.
No provider, inference node or production resource is used by those tests.

The separate November 17
[bounded acceptance and mapping review](../design/audits/espn-native-acceptance-2026-11-17.md)
passed a real ESPN subscription through disposable PostgreSQL/Temporal, the full
confirmation minute, five discovery dispatches and graceful reader replacement.
Every retained fixture in the thirty-row snapshot has one header-validated
counterpart; no binding was applied. The source match had finished before the
test, and downstream effects were faked. Consumer implementation/acceptance,
current mapping approval/application, destructive-cap enablement, refusal
resolution and the actual pause/drain/release still require work. This is not
production enablement or a new-goal-latency measurement.
