# TwitterAPI.io release preparation — November 23, 2026

**State:** API integration and source-pinned replay control are deployed in the
production API and both workers at `942f2a21`, enabled for new events on both workers.
Both workers have loaded the retained key, and the separately approved Bouanga
trial completed with a public clock-verified clip and no pending candidates.
The additive gate migration, scoped application release and
credential reload completed on November 24. The user separately approved
new-event enablement, applied at 16:29:11 UTC. A later separate approval covers
only the [Szoboszlai replay](./liverpool-united-backfill-2026-11-24.md).
Further historical replays, provider switches and purchases are not approved. No key, cursor,
signed media URL or production environment
value belongs in this document.

## Reviewed behavior

The [API ledger](../twitter-api.md) defines explicit Latest, unchanged queries,
fixed client-side time boundary, account admission, durable page receipts,
bounded retries, owner fencing and normal candidate processing. FF-110 yields
from an exhausted unavailable-page burst to a fresh scan without refunding
budgets or discarding owned candidates. There is no automatic provider switch.

Read-only release review found no new blocker in the HTTP adapter, contracts,
activities, gate/schema, recovery, bootstrap or workflow compatibility. Earlier
offline race tests and disposable-PG tests cover these paths. The existing
query-time policy remains unchanged because the
[filter comparison](./twitter-time-filter-comparison-2026-11-22.md) did not prove
lossless recall. No additional live/provider or inference call was made during
this release preparation.

## Fresh local validation

The November 23 `make test build` job passed across the root module, operator UI
and provider-campaign module. PostgreSQL integration completed in **1101.651 s**;
the scenario package passed in **22.096 s**. This full run includes the corrected
historical migration fixture and the FF-110 state/activity regressions. It is
distinct from the earlier failed run recorded in the
[initial acceptance report](./twitterapi-acceptance-2026-11-22.md).

The normal pre-commit secret, format, tidy, vet, lint and short-test gates also
run for each commit. Earlier focused race results remain historical evidence;
this job did not rerun the full suite under the race detector. Only documentation
was updated after the full test/build result. The generated campaign build was
moved into ignored private scratch instead of being staged as source.

## Single-event replay control

The local `replay-event --search-source=twitterapi` extension now selects one
prepared operation while `TWITTERAPI_IO_ENABLED=false` remains global policy.
It is legal only for `fresh-search` or `recover`; omitted source preserves the
historical configured choice. It does not require a new schema or queue.

Do not work around this by enabling only one replica on the shared queue:
source choice would depend on which worker served the config activity. A full
worker on an alternate queue also conflicts with native schedule validation
and boot-time schedule assurance. Neither is a true one-event canary.

The source-pinned operation uses the worker's retained API client:

- The CLI selects the source, passes it to durable preparation, and provisions
  no Firefox for a prepared API replay. It does not parse the provider key.
- Replay storage pins `replay_search_source` alongside immutable operation/mode
  identity; an identical operation cannot silently change source on retry.
- An optional typed workflow input and recovery output carry that choice;
  workflow execution checks both against the exact prepared checklist before
  honoring it, including rejecting a dropped input source. A new history marker
  gates that recovery read; existing missing-source histories retain their old
  behavior. Only pending, correctly identified operator search rows authorize
  an override. All normal media validation and public update gates remain.

An event allowlist would also select other executions for that event and still
need durable source pinning. It is not the preferred first-trial control.

The bounded replay design review exposed and this slice fixes
[FF-111](../todo.md#ff-111--replay-retries-mistake-search-progress-for-operation-identity):
the old validator compared mutable `attempts_completed` with its initial value.
The shared decoder now separates immutable replay identity/source from runtime
progress. Partial and completed retries preserve counters, receipts, candidate
outcomes and other source metadata instead of rejecting or resetting them.
Unknown source, changed identity and malformed progress still fail closed.
See the [decision](../decisions/2026-11-23-replays-pin-search-source.md).

### Scoped-control validation

`make check-short build` passed. The complete workflow short/race suite passed
alongside contract/activity race tests; focused replay repository race tests
passed in 32.381 seconds. A separate real-PG recovery/activity run passed in
28.671 seconds, covering source authorization, marker-old/new output shape,
legacy search-window/recovery, candidate-only replay suppression and independent
ESPN progress. Read-only review found no additional blocker.

This slice changed no schema or migrations. It did not rerun the full PostgreSQL
package or make any live provider, model or production call. The full-suite
result above applies to the earlier API integration; these focused tests and
the fast gates validate the later source-control change.

## Required production stages

1. **Approved, November 24:** Bouanga 85-minute event
   `677743e7-ca46-416a-ad49-300208b3196e`, `fresh-search`, operation
   `twitterapi-trial-20261124`, explicit API source. The trial retains fifteen
   usable scans, fifteen unavailable calls and ten pages per scan: at most
   165 request reservations. It may publish validated clips; no purchases or
   broader enablement are approved.
2. **Credential loaded, November 24:** rotation was recommended because the key
   appeared in chat, not because it was invalid or known compromised. The user
   explicitly chose to retain it. It is saved only in private production
   configuration, not Git, workflow input, command arguments or logs. The
   separately approved worker-only recreation loaded it. Verify remaining trial
   credits and respect pacing; do not purchase or recharge implicitly.
3. **Complete, November 24:** the separately approved additive
   `20261122_01_twitter_api_request_gate` migration added one credential-fingerprint
   admission table. Receipts stay in existing downstream metadata. See the
   migration receipt below.
4. **Application release complete, November 24:** the separately approved
   `942f2a21` rollout replaced only API and both workers. Global API discovery
   remains off, and no private configuration changed. Static Twitter, VNC and
   stateful services were preserved; see the deployment receipt below.
   The later approved worker-only reload is recorded below. Verify the current
   deployment window, not an old count.
5. **Complete, November 24:** the approved single-event trial returned explicit
   success at 09:00:35 UTC. Its durable checklist reports `assets_surfaced`, with
   fifteen usable scans and no pending candidates. The normal pipeline produced
   a public clock-verified share and successful placement/completion updates.
6. **Reported below:** latency, credit delta, candidate outcomes and public
   projection are recorded. The user subsequently approved new-event enablement;
   the receipt below distinguishes that action from the single-event trial.
   Further historical replays and purchases remain separately gated.

## Read-only live check during preparation

Production API, both workers and the static Twitter service still reported
image revision `39e945715a87e6c0c904bd33c0a54e090400974d`. A recent per-event
Firefox container was running, and SQL showed a discovery started on November
23 at 20:42:27 UTC still pending. A separate August 15 smoke checklist was also
pending; a pending row alone is not proof of an active Temporal execution.

These checks do not authorize interruption, replay or repair. In particular,
this preparation did not assume the system was idle or mutate the old smoke row.
Recheck actual workflows and fixture timing before any later deployment.

## Production migration receipt — November 24

The user approved only `20261122_01_twitter_api_request_gate` for this stage.
Preflight compared every applied migration checksum with clean source commit
`66d0a3adc7fd380858f56c3683bd4310b3e6b85c`: all matched, and only this migration
was pending. No running `EventWorkflow` was returned by Temporal.

`make migrate-prod` built that exact commit and exited successfully. The database
committed the migration at **2026-11-24 06:20:25 UTC**, with checksum
`ff7d0951da33fdfe1eaf0a99558861460dd7c627a849c4cc9d6ff1a3ec514108` and schema
hash `9b7355a95f012a3eea4f0c5d8cfa7a95647486eac4c6c33e246eb16d7ba22836`.
Postflight verified both non-null columns, the primary key, both CHECK constraints,
the matching schema stamp and an empty gate table. The migration contains no
fixture, event, candidate, share or media updates.

Existing application, VNC and checked stateful container identities, start times
and restart counts were unchanged. API and both worker health endpoints returned
`ok`. Both workers still have API discovery disabled and no API credential.
No provider/model request, replay, application deployment or environment edit
was made.

**Restart boundary at migration:** API and workers still ran `39e94571`, whose
startup gate rejects the newer migration ledger even though the additive table
does not affect running queries. The compatible deployment below closes this
restart gap; the old image remains unsuitable for schema-compatible rollback.

## Production application deployment — November 24

The user separately approved compatible API/worker images while keeping API
discovery disabled and VNC untouched. A tracked sequential job started at
**07:56:12 UTC**; replacement processes started at **07:56:39 UTC**, and the job
then returned explicit success after release checks.
Its exact clean source and image tag were
`942f2a212361689ad7d20ef7aea992302f821349`; all binaries embed build time
`2026-11-24T07:56:12Z`.

Preflight confirmed no running `EventWorkflow` or scoped event browser, the
applied gate schema and unchanged configured environment values apart from the
expected image identities. The job built worker, API and a matching future-fleet
Twitter image. The non-root Docker socket/scratch permission smoke passed, and
the headless image declares no implicit volumes. No new live browser search was
tested.

The scoped Compose action was:

```bash
docker compose -f docker-compose.prod.yml up -d \
  --no-deps --no-build --pull never --force-recreate --timeout 75 worker api
```

Only API and both workers were recreated. Their metrics verify exact source,
tag, binary role and build time; health and REST snapshot checks passed, with
zero restarts or startup ERROR records. Both workers connected to NATS, Temporal,
storage and inference, and the operator binary reports the same source/build.
Two watchdog start warnings were confirmed already-started conflicts for
existing `FootballFeedWorkflow` executions, not new startup failures.

Static Twitter remains at `39e94571`, and VNC at `0abefa08`. Their identities,
start times and restart counts, plus those of PostgreSQL, Garage, Temporal and
its database/UI, and the operator UI, were unchanged. Future event browsers use
the newly built `942f2a21` image through the workers' existing Compose setting.

The private `.env` checksum was unchanged. Both workers still have API discovery
disabled and no API key; the admission table remains empty. No paid API call,
replay, manual fixture/media repair, frontend release or Git push was performed.
At release completion, private credential configuration and a separately
approved source-pinned single-event trial remained pending, not broad discovery
enablement. The next receipt records the user's decision to retain the key.

## Private credential and dry-run preparation — November 24

The user explicitly chose to retain the existing key after rotation was
explained as a precaution. Only `TWITTERAPI_IO_API_KEY` and explicit
`TWITTERAPI_IO_ENABLED=false`, with comments/spacing, were added to the private
`.env`; all previous configuration lines were preserved. The file remains
mode `0600`, Git-ignored and excluded from Docker build context. A private
pre-change copy is retained in `/tmp/found-footy-twitter-key.ABU0E73g/`; this is
temporary recovery evidence, not the durable backup system. No secret was
printed or placed in command arguments.

Compose validation passed. A read-only account-info GET accepted the current
key and reported **94,015 bonus credits** and **zero purchased credits**. This
did not issue a tweet search or purchase. The snapshot is not a future balance
guarantee or sustained-provider-reliability proof.

The deployed operator's read-only `fresh-search` dry run passed for Denis
Bouanga's 85-minute goal, St. Louis CITY SC–LAFC, fixture `1649986`:

- event: `677743e7-ca46-416a-ad49-300208b3196e`;
- operation: `twitterapi-trial-20261124`;
- source: explicit `twitterapi`;
- existing and selected candidates: zero;
- checklist: not prepared; no workflow started.

The event retains its original observation time and normal validation pipeline.
At this preparation stage both workers still ran without the credential, pending
separately approved recreation. The global API switch stayed off. Starting the
exact replay and its finite paid-request allowance remained a separate approval;
no search, replay or media mutation was made during preparation.

## Worker credential reload and controlled trial — November 24

The user approved both the worker-only reload and the exact Bouanga trial with
the 165-page-request bound and no purchases. Preflight repeated the eligible
event dry run, compared worker configuration excluding only the two approved
credential/enablement entries, and confirmed no event workflow or browser was
running. The sequential job started at **08:44:44 UTC**.

Compose recreated only `worker`, using the existing immutable `942f2a21` image
without a build or pull. Both workers passed exact release identity and health
checks, loaded the key and retained `TWITTERAPI_IO_ENABLED=false`. API, static
Twitter, VNC, PostgreSQL, Garage, Temporal, its database/UI and the operator UI
retained their identities, start times and restart counts. No configuration
file changed during this job.

The existing operator then prepared and started only:

```bash
bash scripts/prod-ops.sh replay-event \
  --event-id 677743e7-ca46-416a-ad49-300208b3196e \
  --operation twitterapi-trial-20261124 \
  --mode fresh-search --search-source twitterapi --apply
```

Temporal run: `366e5a4c-b085-426d-87de-4d377e0988df`. Its checklist began at
**08:44:46 UTC**. Initial durable inspection verified explicit API selection,
the 165-request cap, five requests, one completed scan and zero unavailable
requests. Candidates entered the unchanged filter/vision pipeline; these initial
results do not prove publication or final completion. The normal fifteen-scan
policy, original observation boundary, six-second account spacing and all
content/clock/hash/selection gates remain unchanged.

At **08:51:06 UTC**, six usable scans had consumed ten requests, with no
unavailable requests. All ten adapter observations were HTTP 200, taking
792–2,413 ms. The saved floor remained `2026-11-24T03:05:28.685704Z`; the source
deadline was `2026-11-24T10:14:46.96243Z`.

The Twitter lane had 71 durable candidates: one promoted, four duplicates,
two superseded and 64 rejected, with none pending. The independent ESPN lane
had three rejected candidates. Public REST returned one active clock-verified
share, `s_7474cd569f73`, with popularity seven, extracted minute 84 for the
reported minute 85, 1280×720 resolution and 39,427 ms duration. Two superseded
shares remained retained. This proves public projection through the unchanged
pipeline, not human confirmation of clip content or a particular browser's
receipt of a NATS update.

At **08:56:46 UTC**, eleven usable scans had consumed 21 requests with one
unavailable call. That failure was an HTTP 503 at 08:54:39 UTC; subsequent calls
recovered. Twitter candidates reached 72, with one additional rejection and the
same seven accepted observations; none were pending. The same-operation dry run
returned `already_prepared=true` without rejecting advanced progress or resetting
any state. This exercises the FF-111 plan validator in production, not the full
write/restart recovery path.

Temporal SDK publication measurements confirmed five `cause=placement`,
`outcome=passed` updates, taking 15–28 ms. The first was measured 63,422 ms after
workflow start. These records are plain SDK logs rather than the adapter's JSON
records; the JSON-only request summary does not include them. A successful
publication means handoff to the configured NATS connection, not proof of a
particular React client receiving it.

### Final acceptance

The checklist completed at **09:00:34.895 UTC**; the operator returned explicit
exit zero at **09:00:35 UTC**, about 15 minutes 48 seconds after preparation.
It reported `checklist_completed=true`, `outcome_class=assets_surfaced` and
`pending_candidates=0`. Final inspection confirmed no pending event checklists,
no in-flight API request or unacknowledged receipt, and the original fixed floor.

| Measurement | Final observation |
|---|---|
| Usable scans | 15 |
| Requests / reservation cap | 25 / 165 |
| Adapter results | 24 HTTP 200; one recovered HTTP 503 |
| Request latency | 792 ms minimum; 1,217 ms median; 15,558 ms maximum (503) |
| Minimum approximate dispatch spacing | 6,022 ms across both workers, inferred from response times minus elapsed durations |
| Twitter candidates | 73: one promoted, four duplicates, two superseded, 66 rejected |
| Independent ESPN candidates | Three rejected |
| Public projection | One active verified share, popularity seven; same clip and dimensions as the first checkpoint |
| Retained superseded shares | Two |
| Live-update measurements | Five placement and one completion publication, all passed |
| Observed bonus credits | 94,015 before; 86,815 after; decrease 7,200 |
| Purchased credits | Zero before and after; no purchase/recharge operation |

Repeated results did not inflate the clip's support: it remained seven through
completion. The media endpoint returned HTTP 302 without downloading Garage
bytes in this final check. The completed same-operation dry run returned
`already_prepared=true`, `completed=true` and 76 existing candidates; it did not
reset progress or issue another provider request. This validates partial and
completed retry planning, not a deliberate live crash or repeated prepare/apply.

The balance delta is an observed account snapshot, not an independently
reconciled per-request billing ledger. The single transient failure proves
recovery in this sample; it does not establish sustained provider reliability,
exercise an exhausted retry burst, or prove shared multi-event admission under
load. Publication handoff is verified; human clip-content confirmation and an
individual browser receiving it were not measured.

Both workers and API remained healthy with zero restarts. The sequential job's
final preserved-container and private-configuration checks passed; its one-shot
operator container removed itself, and no event browser was created. Global
API discovery remained disabled at trial completion, with the key loaded on both
workers. New-event enablement was outside the trial's approval and required the
separate action below. Further replay, provider switches and purchases remain
outside this trial's approval.

## Production API enablement — November 24

After reviewing acceptance, the user explicitly approved API search for new
events and reloading only both workers. Preflight confirmed no running
`EventWorkflow` or scoped browser, the completed `assets_surfaced` trial and
the verified schema. The only private configuration changes were
`TWITTERAPI_IO_ENABLED=false` to `true` and its explanatory comment. All other
lines, including the existing key, were preserved; `.env` remains mode `0600`.
A private pre-change copy is retained in
`/tmp/found-footy-api-enable.Smw66TY8/` as temporary recovery evidence.

The sequential enablement job started at **16:29:09 UTC** and returned explicit
exit zero at **16:29:11 UTC**. Compose recreated only `worker`, without a build,
pull or image change, at `942f2a212361689ad7d20ef7aea992302f821349`. Both workers
verify `TWITTERAPI_IO_ENABLED=true`, a loaded credential, exact release identity,
health, the schema ledger and three started poller lanes. NATS, Temporal, S3 and
inference connected; there were no startup ERROR records or worker restarts.

API, static Twitter, VNC, PostgreSQL, Garage, Temporal and its database/UI, and
the operator UI retained their container identities, start times and restart
counts. The REST snapshot passed. No frontend, source schedule, query, budget,
model, validation gate, media object or existing event was manually changed.
No historical replay, acceptance search or purchase was started by enablement.

New eligible event workflows now select the API source; ESPN remains an
independent producer into the same processing pipeline. New browser provisioning
and browser maintenance work are suppressed by the enabled mode. Historical
browser activities and cleanup dependencies remain available, and the running
Twitter/VNC services were not stopped. Existing missed events are not
automatically reopened by this flag.

Startup inspection also saw ESPN acquisition warnings and already-started
workflow conflicts. The inspected acquisition warnings concerned ten matches
from November 21–22, all already `ft` but still `active`: protocol 404 or
transport failures on retained readers. This is the previously recorded native
retirement issue, not evidence that today's search-source change repaired or
caused it; no fixture/reader repair was performed here. Ordinary new-event API
acceptance and sustained behavior still need observation.
