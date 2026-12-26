# Found Footy operations

This is the operator runbook for the current Go system. It defines safe
inspection, diagnosis, and recovery boundaries. It does not duplicate the
service topology or workflow design.

The [football source-cutover ledger](./operations/football-source-cutover.md)
records the applied November 20 ESPN cutover, startup gates and enabled native
daily/fast/slow schedules. Legacy source schedules remain paused. Production
selects ESPN with health enforcement and native mutation permission; the
ledger is not authorization to change that state.

The [reviewed football access-recovery command](./operations/football-source-cutover.md#reviewed-access-refusal-recovery)
is a dry-run-first operator path for an exact ESPN refusal. It does not
clear semantic health, bypass Retry-After or transfer a fixture; production
apply requires its own explicit approval. Its constraint/index migration was
applied in the [November 19 schema operation](./operations/espn-schema-migration-2026-11-19.md).

Production workers select Firefox alongside ESPN. See the
[December 24 release](./deployment.md#compose-files) and the
[live acceptance check](#first-natural-firefox-discovery). The worker
selector comes from the shared local environment file; check it before
starting a dev worker, which would inherit the same mode. Session volumes
are separate, but the account stop is shared.

API and workers ran `d35e5bdb` after the
[November 29 compatible OCR release](./vision-observations.md#november-29-compatible-apiworker-deployment).
The worker-only activation enabled exact-media reuse under the original
fixed-12B policy. See the [Qwen contract](./decisions/2026-12-09-qwen-production-ocr.md)
for the subsequent model change. The earlier
[November 29 cadence release](./operations/twitter-cadence-support-rollout-2026-11-29.md)
used workers `e2ff7779` with API `942f2a21`. Its separately approved CSV activation
used `0,1,2,4,6,9,12,16,20` for new natural API operations; running events keep their
pinned policy. The
[November 26 release](./operations/twitter-live-rollout-2026-11-26.md)
enabled incremental Twitter collection
for new natural events; running v1/operator operations retain their pinned policy.
It needs no migration and leaves OCR/Control unchanged. The earlier
[November 24 worker release](./operations/fixture-freshness-rollout-2026-11-24.md)
was `eaa142bd`. At that time TwitterAPI.io was enabled
with 100 ms credential-shared admission; ESPN clips were enabled in US/desktop
context. The FF-113 metadata blank-fill at `86d77fab` and its
[fixture-freshness follow-up](./decisions/2026-11-24-native-fixture-freshness-follows-published-inventory.md)
are included in the worker release; historical repair is separate.
Verify per-process identities and loaded configuration before recovery; HEAD is
not deployment evidence. See the [deployment ledger](./deployment.md#configuration-contract).

## Safety boundary

Routine compatible API-mode worker reloads need not wait for all EventWorkflows
to close. Keep durable candidate/page recovery and graceful shutdown, allow the
configured drain budget, then verify actual reader and downstream progress.
An interrupted HTTP/model activity may retry; do not promise exactly-once paid
requests or zero delay. Legacy active event browsers retain the release guard.
Schema, workflow-history, queue-routing and source/configuration changes need
their own compatibility gates; API mode is not blanket deployment safety.

Production is live. Read-only inspection relevant to the current task needs no
separate approval. Keep it scoped and protect secrets. An inspection never
grants permission for an adjacent mutation.

Every production mutation requires explicit approval for that exact action.
This includes:

- Compose `up`, `down`, `restart`, `stop`, `rm`, build, or recreate operations;
- starting or removing the production VNC container;
- stopping, releasing, reaping, or removing a production Firefox instance;
- Temporal cancel, terminate, reset, retry, or schedule changes;
- non-`SELECT` SQL, direct state repair, and schema changes;
- Garage object changes; and
- edits to production Compose, `.env`, Caddy, or other loaded configuration.

The commands in this document are recipes, not standing authorization. Resolve
the exact target before requesting approval. Do not expose `.env` values,
container environment blocks, cookies, database credentials, or signed object
URLs in logs or reports.

Read-only inspection includes scoped `ps` and logs, service `GET` status
requests, Temporal list/show operations, and SQL `SELECT`. Prefer these before
proposing a recovery action. Avoid broad `docker inspect` output because it can
contain secrets.

## Environment lifecycle

There is deliberately no default Compose file. Always name the environment:

```bash
docker compose -f docker-compose.dev.yml ps
docker compose -f docker-compose.prod.yml ps
```

The routine Makefile lifecycle targets are dev-only:

```bash
make dev-up
make dev-logs
make dev-ps
make dev-down
```

Do not use a dev target as shorthand for production. `make deploy-prod` is the
single production application release target; it is covered by the explicit
approval boundary and is not a general lifecycle command.

The deployed Firefox provisioner scopes names, labels, capacity, release, and
reaping by the Compose-selected network. Dev and production may share the
Docker daemon without acting on each other's browsers. This isolation does not
change the explicit approval boundary for any production mutation. The
[FF-001 release evidence](./history/issue-register-2026-08-17.md#ff-001--firefox-fleet-is-not-environment-scoped)
records the original failure and rollout.

Dev and production intentionally use the same account, with independent
sessions. Compose declares [separate session volumes and raw profiles](./decisions/2026-12-24-production-browser-storage.md).
The [production login and static browsers](./deployment.md#browser-account-stop)
share the production session volume, not the Firefox profile.
Do not copy credentials between environments.

## Local inference after a host restart

The worker's `control-joi.luv` route uses Compose `extra_hosts` to reach local
Caddy through Docker's host gateway. It does not require Tailscale DNS. See the
[routing decision](./decisions/2026-10-03-local-inference-does-not-require-tailscale.md).

If workers exit during the model probe, distinguish hostname resolution from
gateway or model readiness. Probe `/ready` and `/v1/models` through the same
hostname mapping in a disposable container on the application network. Do not
call a private model backend or change the production endpoint to an IP.

A separately approved configuration-only recovery recreates only `worker`
with `--no-deps --no-build --pull never`, setting `IMAGE_TAG` to the full tag
already deployed. Verify all other loaded environment values match first so
the recovery cannot deploy unrelated configuration. Confirm the two replicas
retain that image and fleet-image tag, pass startup, and resume scheduled
polling; verify the API, Twitter, storage, and Temporal containers retain their
identities. A full `make deploy-prod` is unnecessary for this Compose change.

## Routine production inspection

### OCR queue admission

FF-037 isolates new-history validation on `<TEMPORAL_TASK_QUEUE>-vision` inside
the existing worker processes. Each lane's execution slots equal its local
chat cap: production sets `LLM_CHAT_CONCURRENCY_CAP=2` per process, four aggregate
local slots across the two replicas. Control independently owns shared model
admission; local slots do not reserve model capacity. The base queue retains
workflows, other activities, and legacy vision registration. Start/stop lifecycle
logs identify both actual queues.

Distinguish three waits: Temporal schedule-to-start (before execution), local
chat semaphore admission (inside execution), and Control gateway admission
(inside the HTTP request). The candidate's vision-phase measurement includes
queue time; the LLM adapter's `admission_wait_ms` measures only the local
semaphore. Use read-only Temporal history/describe for durable queue age and
Control metrics for shared admission. Idle `found_footy_llm_waiting_calls` is
not proof that the Temporal vision queue is empty.

Queue isolation leaves prompts, the three-minute execution budget, 60-second
HTTP budget, retries and acceptance unchanged. It does not reserve GPU capacity
or repair historical terminal failures. A separately approved replay is still
required for those. Rollout and rollback boundaries are in the
[vision queue decision](./decisions/2026-10-15-vision-capacity-waits-in-temporal.md).

### OCR request correlation

The [Control-boundary change](./decisions/2026-10-17-control-errors-and-request-correlation.md)
is deployed in `02f071a` (October 18). Use the candidate's `ValidateClip`
activity result (`ModelResponse.request_id`), its terminal failure detail
(`failure.model_response.request_id`), or the vision-phase log's
`model_request_id`. The INFO-level `llm_chat_call` and warning-level
`llm_chat_failed` records carry the same ID. Each retry has its own ID; do not
join only by event or assume one request represents all attempts.

On luv, inspect existing Control logs without sending inference:

```bash
docker logs control-joi --since 30m 2>&1 | rg -F 'req_<request-id>'
```

Match the actual ID exactly. `admission granted` reports `waited_ms`;
`admission ended` reports a wait that did not acquire capacity. A completed
`dispatched` record reports `waited_ms` and backend duration `ms`. Aggregate
gateway histograms are useful for load, but cannot provide a particular
candidate's wait by subtracting averages.

| Measurement | What it actually includes |
|---|---|
| Workflow vision-phase duration | Temporal queueing, activity work, retries and retry delays |
| Found Footy `admission_wait_ms` | Process-local semaphore wait only |
| Found Footy `request_ms` / `elapsed_ms` | Entire model HTTP call, including Control wait and decoding |
| Control `waited_ms` | Gateway capacity-admission wait only |
| Control dispatch `ms` | Backend HTTP processing and response forwarding, possibly runtime queueing |
| Pure model execution | Not exposed by this correlation contract; requires runtime-owned timings |

Missing timing is unknown, not zero. The public gateway response currently
does not carry separate phase durations. Requests canceled before response
headers may lack a gateway ID in Found Footy. A final Temporal timeout remains
authoritative and does not inherit the interrupted attempt's metadata.

Control 429 `capacity_exceeded` is admission saturation; unknown 429 is a
generic limit; 503 is unavailable, not saturation. Valid positive `Retry-After`
on a retryable capacity/limit/unavailable error becomes the next Temporal retry
delay. Invalid or absent guidance keeps the ordinary backoff. Permanent errors
and exhausted attempts do not become retryable. Production's Temporal version
supports `NextRetryDelay` (requires server 1.24.2 or newer).

Direct per-request queue/backend metrics in Found Footy need a future Control
response-timing contract. Do not query Control's metrics, scrape its logs or
infer free GPU slots inside the application request path. Control retains
scheduling ownership; concurrency and deadlines are unchanged in this slice.

### Routine service checks

Start with the smallest read-only surface that answers the question:

```bash
docker compose -f docker-compose.prod.yml ps
docker compose -f docker-compose.prod.yml logs --since 30m worker twitter api
docker exec found-footy-prod-temporal \
  tctl --address found-footy-prod-temporal:7233 --namespace default schedule list
```

Use `logs -f` only while actively watching an incident. Compose service logs
cover both worker replicas without guessing their generated container names.

For a match-day overview, use the checked-in read-only report:

```bash
scripts/matchday-status.sh prod 6
scripts/matchday-status.sh dev 6
```

The second argument is the kickoff lookahead in hours, from 0 through 72. The
report derives the Compose file, Postgres container, and Firefox ownership
scope from `dev` or `prod`; it does not read or print dotenv values. Its SQL
runs inside `BEGIN READ ONLY` with a statement timeout. It shows service and
scoped fleet state, recent/upcoming or active fixtures, event/downstream/
candidate/share progress, and the count plus ten newest FF-034 durability
violations. For the same fixture window it groups terminal FF-060 download
failures by bounded stage/class, retaining `legacy_unclassified` for histories
that predate the versioned payload. Candidate durability violations exclude an
event while any discovery checklist still owns it, including an operator
replay. It performs no Temporal describe calls. Use `event-<event-uuid>`
to inspect a natural workflow.

### First natural Firefox discovery

1. In the [match-day report](#routine-service-checks), confirm the new
   operation binds `x_route=firefox` with no paid API requests. Check that
   ESPN polls also advance. Session verification alone proves neither.
2. Check the event browser's release tag, ownership, read-only session
   and shared account stop. Verify a usable search in Temporal history;
   distinguish empty results from a refusal or unavailable feed. Respect
   any account stop. Check memory, retries and release after the final scan.
3. Trace any candidates through download and validation to a terminal
   outcome. For published clips, confirm placement, event update and REST.
   Verify browser cleanup independently of candidate completion.
4. For [deferred files](./decisions/2026-12-26-firefox-deferred-media.md),
   compare worker `media.rechecked` and `media.resolved` with direct files,
   `no_public_mp4` outcomes and promotions. Verify no owner-scoped
   `browser_wait` remains after browser end. A repeat is not another post.
5. After the [attribution release](./decisions/2026-12-26-firefox-shared-media.md),
   compare distinct event/post pairs, known media IDs, and full file keys
   (media ID, selected URL, duration) for `matched` and `shared`. Track
   unknown IDs separately. Check `download/joined` versus `download/reused`,
   fallback attempts, promotions, and terminal outcomes per post. An
   extraction match is not evidence that the clip passed validation.

### First natural discovery with X disabled

Use the [match-day report](#routine-service-checks) after the next confirmed
event. Its first table shows natural discovery operations started in the last
24 hours, independent of fixture retirement. It excludes replays. The event
pipeline table counts candidates across the event's lifetime, including replays.

1. Find the new UUID. Wait for `x_route=disabled`; a dash can mean legacy or
   not yet bound. Expect no X request counter. Confirm in Temporal history
   that no Twitter search, page fetch or Firefox provisioning ran. A missing
   counter or an idle fleet alone is not proof.
2. Check that `espn_polls` advances. `last_read`, `bound`, `catalog_clips`
   and `policy_skipped` describe **only the latest poll**. Check both workers'
   `event_search_measured` records for this event and `source=espn` for
   earlier outcomes. An unavailable read consumes a poll. An available,
   bound read with zero clips is an empty fixture catalog, not an outage.
3. Check ESPN candidate counts and terminal outcomes. Expect no pending
   candidates after completion. For a winner, verify `CommitClipPlacement`,
   successful `PublishEventUpdate` and the targeted REST projection; a share
   row alone does not prove public visibility or browser receipt.

For an event incident, collect these identifiers before drawing a conclusion:

- fixture ID;
- event UUID and natural key;
- Temporal workflow ID and run ID;
- candidate tweet URL and search attempt;
- asset UUID or share ID, when one exists; and
- timestamps for first observation, failure, and recovery.

The deterministic event workflow ID is `event-<event-uuid>`. Inspect its
history without changing it:

```bash
docker exec found-footy-prod-temporal \
  tctl --address found-footy-prod-temporal:7233 --namespace default workflow show \
  --workflow_id 'event-<event-uuid>'
```

Use the Temporal UI when it gives a clearer activity, child-workflow, retry,
or cancellation history. Do not infer workflow success from process liveness
or from the absence of a current log line.

## Garage metadata diagnosis and recovery

Garage uses internal SQLite metadata, separate from application Postgres.
Follow the [Garage recovery runbook](./operations/garage-recovery.md) for
read-only checks, stopped capture, isolated reconstruction, and approval
boundaries. The [October recovery record](./history/restart-recovery-2026-10-05.md)
preserves diagnosis and production acceptance evidence.

## Database diagnosis

Open a production Postgres session only for an authorized inspection. This
command uses the credentials already present inside the container and does not
print them:

```bash
docker exec -it found-footy-prod-postgres sh -lc \
  'exec psql -U "$POSTGRES_USER" -d "$POSTGRES_DB"'
```

Keep incident queries read-only. Replace the placeholders below; never paste a
secret or signed URL into the query history.

Fixture state and completion evidence:

```sql
SELECT id, state, api_status_short, home_team_name, away_team_name,
       home_score, away_score, terminal_observed_at,
       last_polled_at, last_activity_at, completed_at
FROM fixtures
WHERE id = <fixture-id>;
```

Detected events and debounce state:

```sql
SELECT id, natural_key, event_type, detail, team_id, team_name,
       player_name, minute, extra, debounce_count,
       downstream_triggered, removed, removed_reason,
       monitor_complete, download_complete, first_seen_at, updated_at
FROM events
WHERE fixture_id = <fixture-id>
ORDER BY minute, extra NULLS FIRST, first_seen_at;
```

Native `debounce_count` remains zero; it is not a readiness signal. Native
confirmation uses continuous sixty-second source evidence in `source_occurrences`,
not the legacy poll-vote counter. For reader/session/health evidence use the
[native owner ledger](./orchestration/football-feed.md) and
[incident reconciliation ledger](./football-reconciliation.md).

Downstream settlement:

```sql
SELECT workflow_type, workflow_id, started_at, completed_at, outcome_class,
       metadata
FROM event_downstream_workflows
WHERE event_id = '<event-uuid>'
ORDER BY started_at;
```

Search attempts and candidate outcomes:

```sql
SELECT search_attempt, tweet_url, outcome_class, reject_reason,
       outcome_detail#>>'{failure,stage}' AS failure_stage,
       outcome_detail#>>'{failure,class}' AS failure_class,
       discovered_at, outcome_at, outcome_detail
FROM event_search_candidates
WHERE event_id = '<event-uuid>'
ORDER BY discovered_at;
```

Promoted assets and public shares:

```sql
SELECT s.id AS share_id, s.state, s.rank, s.timestamp_verified,
       s.extracted_minute, a.id AS asset_id, a.s3_key,
       a.popularity, a.superseded_by
FROM video_shares AS s
JOIN video_assets AS a ON a.id = s.asset_id
WHERE s.event_id = '<event-uuid>'
ORDER BY s.state, s.rank;
```

Interpret these records together:

- A tracked fixture is not settled merely because stored status is terminal.
  Native grace uses `fixture_source_state.terminal_since`, the current ordered
  source terminal episode; `terminal_observed_at` is the accepted display
  timestamp. Retirement also requires a current ready fenced reader, enforced
  trusted health, mutation permission and no unresolved event/downstream work.
  Score/event parity is audit evidence, not a completion gate; score still
  protects a required goal from false removal. Historical terminal ingests
  retain their direct-complete path. See the
  [fixture lifecycle](./football-fixture-lifecycle.md).
- `completed_at IS NULL` in `event_downstream_workflows` means the fixture is
  still waiting on that workflow. It can also indicate abnormal workflow
  closure; see FF-007 and FF-015 before attempting recovery. A still-running
  EventWorkflow is recovered automatically only after FF-025 observes the same
  run with no Temporal counter or heartbeat progress for its full conservative
  window. Do not terminate it or stamp the checklist by hand based on age.
- Candidate outcomes are `promoted`, `duplicate`, `superseded`, `rejected`,
  `failed`, or `pending`. A parent EventWorkflow that has completed while one
  of its candidates remains `pending` is not normal propagation delay. Capture
  the workflow and candidate evidence as a regression of the deployed FF-002
  terminal-outcome contract. Do not stamp the row by hand.
- Zero promoted clips after all configured attempts can be legitimate. Confirm
  the search count and terminal candidate reasons before classifying it as a
  discovery failure.
- For FF-061 histories, `metadata.attempts_completed` counts usable rendered or
  explicit-empty observations. `metadata.unavailable_attempts` counts bounded
  probes that did not reduce that budget. Inspect `last_search_state` and
  `last_search_evidence` before attributing an outage to auth, rate limiting,
  or X downtime. The evidence intentionally contains no response body or
  credentials.

## Firefox fleet diagnosis

This is retained browser-path diagnosis. API-mode discovery provisions no new
event browser; historical workflows can still require the fleet for cleanup.

Fleet containers are daemon-global resources. The scoped implementation labels
each instance with:

- `found-footy.fleet=firefox`;
- `found-footy.fleet.scope=<compose-network>`; and
- `found-footy.fleet.event=<event-uuid>`.

Its daemon name is
`<scope>-firefox-ev-<event-uuid>`. The network-local alias remains
`ff-firefox-ev-<first-eight-event-uuid-characters>` for Temporal history
compatibility.

List the production scope without mutating it:

```bash
docker ps -a \
  --filter 'label=found-footy.fleet=firefox' \
  --filter 'label=found-footy.fleet.scope=found-footy-prod' \
  --format 'table {{.Names}}\t{{.Status}}\t{{.Label "found-footy.fleet.event"}}'
```

For every unexpected container, correlate its event ID with the event row,
downstream checklist, and Temporal execution. A stopped container can still
consume fleet capacity until it is reaped. Native schedule refresh runs the
normal orphan reaper; legacy mode runs it through the staging poll.

Do not manually remove an instance because its parent workflow appears closed.
Correlate the workflow, downstream row, event, and ownership labels first; a
closed historical execution can still coexist with current recovery state.
Production workers are scope-aware, but that ownership proof does not authorize
manual deletion. If cleanup is required, list the exact container names and
request approval for those removals only.

## Twitter authentication and cookie re-auth

This procedure serves browser-mode discovery and retained browser dependencies,
not an API vendor credential. API discovery does not prove
the retained browser session is healthy and browser re-auth does not repair an
API-provider failure.

`GET /status` is the read-only source for browser state, reason, busy flag,
cookie fingerprint, last authentication check, last loaded cookie mtime, and
nested cookie backup/reload attempt-success-error evidence.
`GET /authenticate` reports whether manual re-auth is required. `POST
/auth/verify` is intentionally stateful: it forces session verification and
writes a successful cookie refresh.

In browser mode, `twitter-maintenance-scheduled` runs against the static service
at minute 17 every six hours by default. It forces verification and persists
changed cookies. New session-only runs do not test search. Only explicit
queries and older histories also check articles, videos and status links.
With API or disabled discovery, startup installs no new maintenance schedule;
a retained run returns `Skipped=true` before
browser work. A successful skip is not session-health evidence. Inspect a real
browser-mode execution when diagnosing browser auth or DOM trouble. The
[maintenance workflow](./orchestration/twitter-maintenance.md) cannot create
credentials after full expiry.

The opt-in VNC container runs raw Firefox ESR with no Playwright or WebDriver.
Its capture service reads the profile's native cookie file through SQLite, requires a
non-expired `auth_token`, and atomically writes the browser-neutral backup. Its
read-only `/status` must reach `state=ready`; merely seeing a logged-in page is
not proof. A `degraded` search state means verification was inconclusive, not
that credentials are proven expired. A `failed` search browser is a separate
lifecycle incident.

Dev recovery uses the [private operator tunnel](./deployment.md#private-dev-login).
The dev capture endpoint is absent while the browser is open. After a clean
close, require ready status and an unexpired snapshot. Check the static
service's reload evidence against the intended dev snapshot before accepting
a forced `/auth/verify` result. A ready capture can reflect an existing profile;
a successful verify alone can reflect a previously loaded browser session.
Neither proves a new account login or permission to search.

Production recovery remains several separately authorized mutations:

1. Verify the [production rollout prerequisites](./deployment.md#browser-account-stop).
   For first use, confirm fresh production storage. For reauthentication,
   check static status, browser-mode maintenance and the existing fingerprint.
   Confirm `unauthenticated`, not merely `degraded`; a skip proves nothing.
2. Request approval to start `found-footy-prod-twitter-vnc` with the reviewed
   release tag and local image. Check any command from `/authenticate` against
   that release. Never use a legacy command or `latest`.
3. Log in through `http://found-footy-prod-twitter-vnc.luv`, then close Firefox
   normally to release its cookie-database lock. The capture service and noVNC
   remain running.
4. Production capture runs alongside Firefox, so readiness can predate login.
   Read the auth container's internal `:8888/status` from an authorized
   diagnostic path. Require `state=ready`, a post-login `last_capture`, a future
   `auth_expires_at`, and a non-empty fingerprint. Never print cookie values.
5. Request separate approval to POST the production static service's
   `/auth/verify`. Require HTTP 200 and a current static backup success.
6. In browser mode, let the next natural event prove a fresh event browser
   reloads and searches. API mode creates no such browser; do not enable one
   or create production discovery work only as a probe.
7. Request separate approval to stop and remove the VNC container.

Do not delete the cookie file, repeatedly restart the fleet, copy the Firefox
profile into a search container, or treat raw capture without static
verification as complete recovery.

## Historical candidate replay

`scripts/replay_clock_rejects` is the narrow FF-057 repair runner. It does not
reset a completed Temporal history, discover new tweets, or directly create an
asset. It selects only terminal candidates with the exact clock-mismatch
reason, preserves their prior verdict, and executes a new deterministic
EventWorkflow identity through the normal download, validation, deduplication,
ranking, publication, and cleanup path.

The runner requires `FIXTURE_ID` and `EXPECTED_EVENT_COUNT`, limits each event
to 50 selected candidates by default, and is dry-run unless
`REPLAY_APPLY=true`. `TARGET_EVENT_ID` and comma-separated
`REPLAY_CANDIDATE_IDS` are an optional coupled selector: set both or neither.
When set, the dry run proves every ID still belongs to that event and exact
terminal reason; apply mode stores the sorted allowlist in checklist metadata
and cannot broaden it on retry. `REPLAY_KIND` and `REPLAY_WORKFLOW_ID_PREFIX`
give each repair class a distinct durable identity. Its Postgres transaction
commits before the Temporal start. If the process stops in that gap, rerunning the same command finds the
existing checklist and resumes the same failed-only identity without resetting
candidate rows again. It also normalizes the exact two-element JSON array shape
produced by the initial FF-057 replay when a duplicate terminal outcome carried
a JSON `null` detail; no other candidate detail is rewritten. Events run
sequentially. A successful command verifies
the checklist, selected count, and zero pending replay rows after each event.

Build the runner from the exact reviewed checkout with the pinned toolchain.
Building is not a production mutation:

```bash
mkdir -p /tmp/found-footy-replay
docker run --rm \
  -e CGO_ENABLED=0 -e GOCACHE=/gocache -e GOMODCACHE=/gomodcache \
  -v "$PWD":/src:ro -v /tmp/found-footy-replay:/out \
  -v "$HOME/.cache/found-footy/gocache":/gocache \
  -v "$HOME/.cache/found-footy/gomodcache":/gomodcache \
  -w /src golang:1.25.11-bookworm \
  go build -buildvcs=false -o /out/replay-clock-rejects \
  ./scripts/replay_clock_rejects
```

Plan against production without mutation. Replace both placeholders with the
reviewed values:

```bash
docker run --rm --network found-footy-prod --env-file .env \
  -e FIXTURE_ID=<fixture-id> -e EXPECTED_EVENT_COUNT=<count> \
  -e TARGET_EVENT_ID=<event-id> \
  -e REPLAY_CANDIDATE_IDS=<candidate-id>,<candidate-id> \
  -e REPLAY_KIND=<repair-kind> \
  -e REPLAY_WORKFLOW_ID_PREFIX=<workflow-prefix> \
  -v /tmp/found-footy-replay/replay-clock-rejects:/replay:ro \
  golang:1.25.11-bookworm /replay
```

The plan must print the expected event identities and exact candidate count.
Stop if any event is absent, has zero selected candidates, or exceeds the
ceiling. Deploy the evaluator fix before applying its historical repair.
Applying the plan performs Postgres DML and starts Temporal workflows, so it
requires separate explicit production approval:

```bash
docker run --rm --network found-footy-prod --env-file .env \
  -e FIXTURE_ID=<fixture-id> -e EXPECTED_EVENT_COUNT=<count> \
  -e TARGET_EVENT_ID=<event-id> \
  -e REPLAY_CANDIDATE_IDS=<candidate-id>,<candidate-id> \
  -e REPLAY_KIND=<repair-kind> \
  -e REPLAY_WORKFLOW_ID_PREFIX=<workflow-prefix> \
  -e REPLAY_APPLY=true \
  -v /tmp/found-footy-replay/replay-clock-rejects:/replay:ro \
  golang:1.25.11-bookworm /replay
```

Keep the command output with the incident. The prior and replacement candidate
evidence remains in `event_search_candidates.outcome_detail.replay`. Existing
active shares stay live during replay. See the
[historical replay decision](./decisions/2026-08-19-historical-candidate-repair-reuses-event-workflow.md).

## Completed discovery recovery

`found-footy-ops replay-event` is the general FF-101 operator entry point for a
stable named event whose original discovery completed. The fixture may remain
active or may already be completed; staging fixtures are rejected because their
event lifecycle has not started. The command does not reset the successful
`event-<event-id>` history. A mandatory operation slug derives a new retry-stable
`event-replay-<event-id>-<operation>` checklist and Temporal ID. The same command
can therefore resume a registration→provision→start partial failure without
creating another replay.

Modes are explicit:

- `fresh-search` gives the new checklist a fresh configured usable-search
  budget. Every existing candidate URL remains excluded.
- `retry-transient` reopens the fixed v1 set of typed transient vision-model,
  Temporal validation-activity timeout and CDN failures, but checkpoints search
  at the schema ceiling. This remains
  search-complete if the configured attempt count later changes.
- `recover` combines both and is the default recommendation after a resource
  outage. It is not “retry everything”: deterministic rejects, untyped failures
  and candidates attached to an asset stay terminal.

The deployed source-pinning extension adds optional `--search-source=twitterapi`
for `fresh-search` and `recover`. It selects only this prepared replay while
global API enablement may remain off. Omission retains worker-configured behavior.
The explicit source is immutable under the same operation slug: retries must
repeat the flag, not change or omit it. Worker input must match the verified
pending checklist before paid discovery starts. The CLI neither parses the
provider key nor provisions Firefox for an explicitly prepared API replay.
This extension and FF-111 are deployed in `942f2a21`; new-event API discovery
was separately enabled on November 24. See the
[release and trial record](./operations/twitterapi-release-preparation-2026-11-23.md).

With the [local route change](./decisions/2026-12-22-discovery-route.md),
the CLI also checks replay mode, configured source and any saved route
before provisioning. Only legacy replay can provision from the CLI.
For [operation-owned Firefox](./decisions/2026-12-22-browser-search-ownership.md)
the worker acquires after recovery, and only for remaining searches.
`retry-transient` never warms Firefox. Use matching
operator and worker configuration. A prepared API override remains a
separate explicit authorization even when the default is disabled. Changing
that default does not cancel an existing operation or change its source.

The command fails closed unless the fixture is active or completed, the named
event is not removed, original discovery is complete, there are no pending
candidates, and no other discovery checklist is open. Active replay uses the
same removal and placement locks as natural discovery, so a later provider
correction remains authoritative. A dry run reads and prints the exact event,
workflow identity and candidate allowlist without provisioning Firefox or
starting Temporal.

Run it through `scripts/prod-ops.sh`. The wrapper reads both live worker image
identities, requires them to agree on one immutable tag, and supplies that tag
to Compose. A bare `docker compose run` resolves `${IMAGE_TAG:-latest}` and can
silently select a stale local image instead of the deployed release. Planning
is read-only:

```bash
./scripts/prod-ops.sh replay-event \
  --event-id <event-uuid> --operation <stable-slug> --mode recover
```

Applying the same plan inserts a production checklist row, can reset the shown
transient candidates, provisions Firefox for the configured browser path and starts
Temporal. It requires explicit approval for that exact operation:

```bash
./scripts/prod-ops.sh replay-event \
  --event-id <event-uuid> --operation <stable-slug> \
  --mode recover --apply
```

The command waits for workflow completion and then requires the exact checklist
to be closed with zero pending candidates. A process failure after registration
does not lose ownership: rerun the same operation. Do not invent a new slug to
escape a failed run. EventWorkflow releases Firefox on normal completion; an
exhausted abnormal run keeps its checklist and browser recoverable under the
existing failed-run contract.

FF-111 is fixed and deployed: completed-search counters are runtime progress, not
immutable operation identity. Repeating an operation after partial or completed
work preserves counters, paid receipts, candidate outcomes and sibling source
metadata. It does not reset a completed replay or authorize a new source.

## Recovery boundaries

Prefer deterministic self-recovery over an ad-hoc write:

| Symptom | First action | Do not do |
|---|---|---|
| Native reader lost acquisition continuity | Inspect durable failure/refusal, retry deadline, lease and latest owner history; let bounded owner recovery and DB-only watchdog assurance act. | Clear refusal, transfer authority or restart workflows based only on age. |
| Legacy active-poll API chunk failed | Let the next scheduled cycle request the missed fixture IDs; inspect again only if that cycle also fails. | Trigger duplicate monitor work immediately. |
| Schedule timing differs from config | Describe the stored Temporal schedule and compare it with config; track under FF-009. | Assume worker restart reconciles an existing schedule. |
| Parent complete, candidate `pending` | Preserve workflow history and candidate evidence; handle under FF-002. | `UPDATE` the candidate outcome manually. |
| Workflow canceled or failed with open checklist row | Correlate Temporal history, checklist, and fleet state; handle under FF-007 or FF-015. | Reset, retry, cancel, or close the row without an issue-specific recovery plan. |
| Terminal score exceeds surviving goal inventory | Keep the fixture/event evidence together; handle under FF-014. | Mark the fixture complete or classify the absent goal as VAR by hand. |
| Firefox container stopped or orphaned | Correlate its scoped labels with Postgres and Temporal, then let the reaper act. | Remove it based only on container state. |
| Browser Twitter `degraded` | Inspect the last browser-mode maintenance run and `/status` cookie error evidence; distinguish network/DOM failure from auth expiry. | Treat an API-mode maintenance skip as health evidence or declare expiry without a login redirect. |
| Browser Twitter `unknown_timeout` / historical `feed_timeout` burst | Inspect downstream `last_search_evidence` and bounded result-state metrics across unrelated events; let the unavailable budget retry at one-minute cadence. | Call it an empty query, re-authenticate without a login state, increase the ten-second bound, or load-test the production account. |
| Browser Twitter `unauthenticated` | Use the raw-Firefox capture and static-verify procedure above; production mutations each need approval. | Restart the entire stack, delete the cookie file, or copy a Firefox profile into search. |
| `twitter.browser_failed` or event-browser restart | Confirm the same container returns healthy before the next Temporal retry; inspect repeated exits for memory pressure or corrupt profile state. | Treat HTTP process liveness alone as browser health, or manually remove an event browser that Docker is recovering. |

Source schedules use Temporal's `SKIP` overlap policy, so a slow cycle does not
create a concurrent copy. Native startup validates existing action identity and
preserves operator cadence/pause state; it creates missing schedules paused.
Legacy and browser-maintenance registration remain create-only. Native owners
recover from durable source state under bounded retry deadlines; the fast
watchdog makes no ESPN request. Legacy API fixture-ID chunk retries belong only
to API-Football mode. See the [scheduling contract](./deployment.md#workflow-scheduling).

`EventWorkflow` is durable Temporal work. New executions run download and hash
activities directly around the exact-MD5 claim; pre-FF-022 histories can still
contain the registered `VideoWorkflow` child. Cancellation stops downstream
work. Normal finalization closes the Postgres checklist and releases the
event's browser instance when that recorded source used one. The slow native
refresh reaper, or legacy staging-poll reaper, handles a crash or failed release.
API-mode events need no browser. The deployed recovery contracts and their
original violations are preserved under
[`FF-002`](./history/issue-register-2026-08-17.md#ff-002--failed-video-child-leaves-candidate-pending),
[`FF-007`](./history/issue-register-2026-08-17.md#ff-007--abnormal-eventworkflow-closure-can-strand-a-fixture),
and [`FF-015`](./history/issue-register-2026-08-17.md#ff-015--canceled-eventworkflow-spins-into-temporal-deadlock-detection).

Native ingestion refreshes complete per-seed memberships with a default 24-hour
TTL. Failed, invalid or empty responses preserve the prior roster and success
time; missing usable coverage fails closed. Legacy API-Football ingestion uses
the separate league/team cache and retains failed league rows for its next
daily retry. Do not bypass either coverage guard with a broad vendor import.

Manual trigger programs under `scripts/` are development and diagnosis tools
unless this runbook names a specific guarded operator procedure. Some insert
checklist rows or start deterministic workflow IDs. Do not point them at
production as an unreviewed recovery shortcut.

## Production rollout and rollback gates

A production rollout is a sequence of separately authorized mutations, not an
extension of a read-only investigation. Before requesting rollout approval:

1. identify the exact commit and affected services;
2. run the relevant unit, integration, and scenario tests;
3. validate the production Compose model without publishing its resolved
   environment;
4. state schema, object-storage, Temporal-history, and Firefox-fleet
   compatibility;
5. define observable success and failure markers; and
6. define a compatible rollback or forward recovery that preserves Postgres,
   Garage, Temporal history and any retained legacy data. The Python archive
   is historical reference, not a supported rollback target.

The approved application rollout is `make deploy-prod`. It builds the exact
clean checked-out commit, selects active production event browsers by their
fleet label plus production-network membership, and checks for them both before
the build and immediately before mutation. It runs the worker permission smoke,
recreates only the application services, and verifies the expected identity on
every recreated process. It does not update source, change schema, restart
infrastructure, clean fleet containers, or roll back on failure. See the
[deployment contract](./deployment.md#deploy-tracking).

FF-013 preserves the two-action production boundary in code. `make
migrate-prod` builds the exact clean commit and runs its dedicated migration
binary on the production network. It applies the ordered checksummed chain in
one transaction and prints `migration verified: <sha>` only after the ledger,
required objects, and schema stamp commit. This is a production database
mutation and requires its own explicit approval. `make deploy-prod` remains a
separate approval; worker/API only verify the already-applied chain. If no
migration is pending, the explicit command is idempotent.

Constraint migrations are deliberately fail-closed. A preflight error means
the existing rows violate the new invariant; the transaction has not applied
DDL or recorded a ledger row. Inspect and repair the reported class under a
separate approved database action, then rerun the same immutable migration.

Rollback must account for the migration ledger as well as SQL compatibility.
An older binary whose embedded chain does not contain a live ledger row fails
closed. Do not delete or rewrite ledger rows to force it through; inspect the
exact change and choose a compatible image or a reviewed forward repair.

If a legacy unscoped `ff-firefox-ev-*` container appears, stop the rollout and
identify its workflow and network ownership. The scoped provisioner cannot
safely adopt or remove it. Legacy cleanup and the production rollout require
separate explicit approvals.

After an approved rollout, verify the built commit identity, worker
registration, stored schedules, browser scope labels, API health, and one
end-to-end event path. Do not declare success from container uptime alone.

If rollback becomes necessary, stop and construct it from the observed failure
and the exact deployed state. Never drop or recreate durable volumes as part of
a routine rollback.

## Authority map

- [`deployment.md`](./deployment.md) owns Compose topology, bootstrap, and
  routing.
- [`api.md`](./api.md) owns the current HTTP and NATS live-feed consumer contracts.
- [`twitter-service.md`](./twitter-service.md) owns the scraper HTTP contract,
  browser state machine, and cookie model.
- [`temporal.md`](./temporal.md) and
  the [`orchestration` ledger](./orchestration/) own workflow registration, retry,
  and lifecycle contracts.
- [`observability.md`](./observability.md) and
  [`logging.md`](./logging.md) own metrics, vocabulary, and log emission.
- [`todo.md`](./todo.md) owns known bugs, recovery hazards, and operational
  holds.
