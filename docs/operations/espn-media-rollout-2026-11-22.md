# ESPN media production rollout — November 22, 2026

**Disposition:** the approved migration and scoped application release completed
at 02:27:46 UTC. Production runs `39e945715a87e6c0c904bd33c0a54e090400974d` with
ESPN media enabled for US/desktop. Natural-event media acceptance remains pending;
this rollout did not replay or repair any completed event.

The [media ledger](../media-discovery.md) owns behavior and source boundaries;
[prior live acceptance](./espn-media-acceptance-2026-11-22.md) records actual
MP4 delivery and the Valiente 53′/55′ native-binding rejection.

## Approved scope and preflight

No EventWorkflow or scoped event browser was active. Four active-table fixtures
were already finished; their reader-retirement symptom was known before this
release and was not manually repaired. The open raw-Firefox login session was
outside the application release and remained untouched.

The checkout was clean at the exact source commit. Applied migration checksums
matched the repository. Production Compose validated, and loaded worker/API/
Twitter environment comparisons found no unrelated drift. The only added
settings were:

```dotenv
MEDIA_ESPN_ENABLED=true
MEDIA_COUNTRY=US
MEDIA_DEVICE=desktop
```

## Tracked job and recovery evidence

The sequential job started at 02:27:04 UTC and returned explicit exit zero at
02:27:46 UTC, including build, dump, migration, recreation and release checks.
Its owner-only directory is `/tmp/found-footy-espn-rollout.jcFQDg/`.

- `run.sh`, `run.log` and `exit-code` retain stages and terminal result.
- `before.dump` is a mode-0600 custom-format application database dump of
  92,512,511 bytes. `before.dump.sha256` retains its digest.
- PostgreSQL's `pg_restore -l` accepted the archive. No fresh full-restore
  rehearsal was run for this additive change; real migration/recovery tests
  had already passed before the implementation commit.
- Preserved-container identity/restart snapshots, migration verification and
  before/after media counts are retained beside the dump.

These temporary artifacts contain private application state. Do not commit,
print, or serve the dump; `/tmp` is not the durable backup system.

## Migration

The freshly built worker image ran `/usr/local/bin/migrate` as a dedicated
one-shot, not a worker. It used the existing production network/config, a 1 GiB
memory cap, two CPUs, read-only root, no capabilities, one PostgreSQL connection
and bounded database lock/statement waits.

Exactly `20261121_01_media_candidates.sql` applied. It adds nullable JSONB
`event_search_candidates.source_ref` and validates its bounded provenance shape.
The column is nullable and its CHECK is validated. The final ledger/stamp hash is:

```text
941f4015e13332bf463061ddb8c6ccb55ff0b8737667cdcc82435c09763d9dd1
```

The runner committed and exited zero before application recreation. Event,
candidate, asset and share counts matched before and after the release. No
football identities, retained media objects, ranking values or old candidate
outcomes were rewritten.

The pre-migration image cannot pass startup verification against the new ledger.
Any later rollback needs a compatible image or a reviewed database recovery;
do not restart an old tag as an automatic rollback.

## Scoped application release

Compose built worker, API and static Twitter from the exact clean source,
using full-SHA image tags and build time `2026-11-22T02:27:04Z`. The existing
non-root permission smoke passed. After source/fleet/workflow checks repeated,
the scoped command was:

```bash
docker compose -f docker-compose.prod.yml up -d \
  --no-deps --no-build --pull never --force-recreate worker api twitter
```

This was deliberately narrower than `make deploy-prod`: that operator also
recreates VNC when already running, but an open login session did not need this
media release. Release metrics/status still verified the same source, image and
build timestamp across both workers, API and static Twitter. Future fleet image
configuration carries the new exact Twitter tag.

PostgreSQL, Temporal and its database/UI, Garage, and VNC retained their exact
container IDs and restart counts. The operator UI was not deployed. No host
route, frontend, model, source schedule or shared-cookie operation was changed.

## Post-rollout checks and remaining acceptance

- Both workers and API passed health and release identity; all four application
  processes had zero restarts and no startup ERROR records.
- Both workers connected to NATS/Temporal and started their three poller lanes.
  The watchdog's retained-fixture start warnings are explicit already-running
  workflow conflicts, not a new search or connectivity failure.
- Both workers load the explicit ESPN media enablement/context values and
  verify the new migration ledger during startup.
- Targeted REST for Miami–Columbus retains its fixture identity, finished
  presentation and four goal/card events. The public contract is unchanged.
- The three native ESPN schedules remain enabled. The three API-Football
  source schedules remain paused; Twitter maintenance remains enabled.
- Static Twitter startup/status works, but no new X search was tested. Fresh
  process health is not proof that the suspended account can search again.

Next proof is a natural ESPN candidate through native play binding, storage,
normal content/clock/hash/selection, share placement and existing `event.update`.
No production OCR/replay was invented solely to mark that gate complete.
Reddit and replacement-X access remain separate follow-ups.

The later [November 22 coverage review](./video-coverage-2026-11-22.md) closes
the natural producer-path gate and separates real inventory/late-publication
gaps from the now-verified processing and publication implementation.
