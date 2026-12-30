# deployment.md — Go rebuild ledger

**Purpose.** Compose file reference + Caddy routing catalog + first-time
bootstrap steps for adapters that require operational provisioning
(NATS accounts, Garage cluster layout, etc.).

The [rebuild plan](./design/rebuild-plan.md) §10 preserves historical deployment
intent, not the current contract. Current rationale lives in the
[decision index](./decisions/README.md).

**Update rule.** Any change to compose services, Caddy routes, first-time
bootstrap steps, or workflow scheduling updates this doc in the same
commit.

## Compose files

**Pending, not deployed:** [attributed Firefox media](./decisions/2026-12-26-firefox-shared-media.md)
requires migration `20261226_01_browser_media.sql` before new workers read
or insert candidates. It adds nullable JSONB and a shape check; no backfill.
Use the normal migration gate and a drained discovery/fleet window for the
matched worker and browser release. Verify [natural discovery](./operations.md#first-natural-firefox-discovery)
before inferring any improvement in delivery.

On December 26 at 19:07 UTC the guarded production rollout moved both
workers, API and static Firefox to `17eab5e000afcbfc05de50fd6f8769dbc087fe22`
for [deferred Firefox files](./decisions/2026-12-26-firefox-deferred-media.md).
The Egan discovery finished on the previous build before rollout. All four
processes matched Compose and the release identity with zero restarts.
Workers and API returned 200; the live match feed advanced. Both workers
select the matching Firefox fleet image, ESPN media on and paid search off.
Worker permission smoke passed before recreation; isolated Firefox storage
smoke passed afterward. The static browser retained the expected mounts and
private snapshot, with the account stop clear. Its initial health was 503
(`starting`): startup does not contact X. No forced verification, replay,
migration or schedule change ran. Check [natural discovery](./operations.md#first-natural-firefox-discovery)
for actual file recovery.

On December 26 at 09:20 UTC only the two production workers moved to
`d463077005f9c91fae0d1bca96dd048f673c776f` for
[pending-goal withdrawals](./decisions/2026-12-26-pending-goal-withdrawals.md).
No event/video workflow or event browser was running at recreation. The
permission smoke passed. Both workers reported the expected build, healthy
responses and zero restarts. Only the worker image tag changed in their
environment. Firefox remained selected with fleet image `f03cd5c1`; ESPN
media stayed enabled. Other containers kept their IDs. No migration, replay
or further data repair ran. Natural withdrawal and search checks remain open.

On December 24 at 21:32 UTC both production workers reloaded on
`f03cd5c1` with only `TWITTER_DISCOVERY_SOURCE` changed to `firefox`.
ESPN media stayed enabled and `TWITTERAPI_IO_ENABLED=false`. No event
workflow or browser was active. The unfinished August 15 smoke checklist
belongs to a completed fixture, not a running discovery. Both workers
matched Compose, returned HTTP 200 and started all three queues with zero
restarts. No other running container changed. The static browser was
healthy and the shared stop clear. No search was triggered. Check the
[first natural Firefox operation](./operations.md#first-natural-firefox-discovery).

On December 24 at 21:03 UTC both workers, API and static Twitter moved to
`f03cd5c1b5538fd6022d5f460ae2d5db921005ad` from the staged images built at
20:52:30 UTC. The short gate, worker permission and disposable storage
checks passed. No open workflows or event browsers at recreation. All four
processes matched the release with zero restarts. The API and workers
returned HTTP 200; both workers started all three queues and selected the
matching fleet image. ESPN media stayed enabled; X discovery stayed disabled.
No migration, login, verification or search ran. VNC and dependencies
retained their container IDs. See [browser readiness](#browser-account-stop).

On December 23 at 10:13 UTC the API moved from `d35e5bdb` to
`7b3c8af5e666b4af5b6dca7b83472436b7479e10` before both workers moved from
`200cbadc` to the same release. This order lets the API honor historical
activity times before [archive recovery](./decisions/2026-12-23-archive-final-recovery.md)
can write them. All three processes matched the rendered configuration and
release metrics, returned HTTP 200 and had zero restarts. Both workers
started all three queues. Reus and Augsburg retained the same nine event
IDs and fixture activity times. No other container changed, no migration
ran and no operator edited fixtures. ESPN media remains enabled; X is off.

On December 23 at 09:49 UTC both workers reloaded on the same `200cbadc`
image with only the [two X-off flags](#ff-109-stop-new-x-requests-without-starting-firefox)
changed. No event discoveries or event browsers were running. Both replicas
matched the rendered configuration, returned HTTP 200, started all three
queues and had zero restarts. No other container changed. ESPN media stayed
enabled. Verify the next natural event before closing the routing check.

On December 23 at 09:43 UTC both workers moved from `69ea627e` to
`200cbadc3247fb2efe18802b730eab00f3f60f34`. The pre-commit gate, targeted
race and disposable PostgreSQL tests, worker build and non-root smoke passed.
Temporal had zero running event discoveries and Docker had no event browsers.
Both workers returned HTTP 200 and matching release metrics, started the
general, ESPN reader and vision queues and had zero restarts. Other production
containers retained their IDs and start times. No migration or source switch.
The scoped Compose override retained the prior `942f2a21` fleet image.
That first release retained ESPN media and the failing TwitterAPI.io route.
Browser images were not deployed or started.

On December 5 both production workers moved from `d35e5bdb` to `28fae773`.
This worker-only release includes the [ESPN fixture eligibility rule](./decisions/2026-12-05-espn-placeholder-eligibility.md)
and the [new Twitter search policy](./twitter-api.md#native-video-query-selection).
The full gate passed before rollout. Both replicas reported the target SHA,
healthy HTTP probes and all three Temporal queues. There was no migration,
change to loaded settings other than the release tag, or historical fixture repair.

The [November 29 OCR-cache migration](./vision-observations.md#november-29-production-migration)
applied `20261125_01_vision_observations` without recreating any application or
stateful service. The subsequently approved
[compatible API/worker rollout](./vision-observations.md#november-29-compatible-apiworker-deployment)
deployed the prepared `d35e5bdb` images at 23:01:16 UTC, preserving every loaded
value except release identity and all adjacent services. The separately approved
[worker-only activation](./vision-observations.md#november-29-production-enablement)
enabled reuse for new operations at 23:13:30 UTC with exactly two OCR settings
and unchanged images. Natural cache-hit acceptance is pending. Pre-migration images are not valid
restart/rollback binaries against the new ledger.

The [November 29 support-only rollout](./operations/twitter-cadence-support-rollout-2026-11-29.md)
deployed `e2ff7779` to both workers with no migration or initial dotenv change.
The separately approved configuration-only reload then activated
`0,1,2,4,6,9,12,16,20` on the same image. API,
Twitter/VNC, stateful services and Control were not recreated.

The [November 26 worker-only rollout](./operations/twitter-live-rollout-2026-11-26.md)
deploys `18ff63a3` and enables `TWITTERAPI_IO_LIVE_WINDOWS_ENABLED` for new
natural operations. It uses the existing service/replicas, unchanged schema and
model contract, preserves the fleet image and does not redeploy API or dependencies.

Both files are explicitly named — bare `docker compose` from this
directory has no default file and errors out, preventing a typo from
targeting prod. Every command must pass `-f docker-compose.{prod,dev}.yml`.

- `docker-compose.dev.yml` — hot-reload dev stack. The worker/api
  binaries run via `air` with source bind-mounted; twitter uses the
  reconciled `docker/twitter/Dockerfile` (Playwright base + driver
  install) without air — iterate via `docker compose build twitter`.
  The deployed binaries are worker, API, and Twitter; there is no scaler. Includes
  opt-in `twitter-vnc` service under `profiles: [vnc]` for manual cookie
  re-auth.
- `docker-compose.prod.yml` — **LIVE.** Runs the Go binaries — worker
  (`replicas: 2`) + api, both built from `./Dockerfile` — on Postgres +
  Garage. The cutover from the Python stack completed 2026-08-15 (La Liga
  match day). Static Twitter and fleet instances build from the headless
  Playwright `docker/twitter/Dockerfile`; opt-in `twitter-vnc` builds from the
  raw-Firefox `docker/twitter-auth/Dockerfile`. The static service is the
  fleet's image builder + single browser fallback. Production now uses
  TwitterAPI.io for new-event search; per-event browsers remain available for
  recorded browser histories and cleanup, not new API-mode discovery.

The read-only [operator video-evidence UI](../operator-ui/README.md) is a
deliberately separate nested module and companion Compose project under
`operator-ui/`. It does not add a service to either application Compose file,
import application Go packages, or alter the public API. Its prod container
joins the existing `found-footy-prod` and `proxy` networks to read PostgreSQL
and Garage and serve `found-footy-prod-ui.<BASE_DOMAIN>`; it does not join NATS
or `luv-prod`. Its dev twin uses `found-footy-dev` and `proxy`. Starting either
UI is explicit and independent of application deployment. Production source
commit `96cbc1f` is deployed at the internal-only
`found-footy-prod-ui.<BASE_DOMAIN>` route. Its application container remains
separate and can be replaced without recreating any Found Footy API, worker,
Twitter, database, Garage, or Temporal container.

### Configuration contract

Compose remains the deployment owner: both stacks inject the repository's
gitignored `.env` and set environment-specific overrides such as the fleet
network and event source identity. Application code does not infer dev or prod.
At startup, `config.LoadFor` selects the sections owned by the worker, API, or
Twitter binary, parses only those variables, and validates semantic and
cross-field invariants before opening listeners, external connections, or a
browser. A malformed worker-only value therefore cannot stop the API, while
the worker rejects impossible values such as a search attempt beyond the
database range or an enabled fleet with no capacity.

Worker-only `FOOTBALL_PROVIDER` defaults to `api-football`; production explicitly
selects `espn`. Only the selected football provider's settings are parsed; ESPN
mode has no API-Football key/client/probe dependency. Before polling it checks
database and opposite-source Temporal prerequisites, and installs missing native
schedules paused. The [source-cutover ledger](./operations/football-source-cutover.md)
records the approved schema, bindings, source configuration, November 20 runtime
cutover and separate native schedule enablement. All three legacy source
schedules remain paused. These applied steps do not authorize future mutations.

Native mutations additionally require explicit `ESPN_MUTATIONS_ENABLED=true`
with `PROVIDER_INTEGRITY_MODE=enforce`; default-off and shadow cannot authorize
them. The database-only access-recovery subcommand parses the PostgreSQL config
profile rather than requiring valid Temporal, Firefox or source credentials.
The [cutover ledger](./operations/football-source-cutover.md) owns its dry-run,
migration and exact-token apply boundaries.

`found-footy-ops prepare-football-cutover --manifest <file>` also loads
only PostgreSQL configuration and verifies migrations, with one connection and a
thirty-second bound. Its default dry run uses a consistent read-only MVCC
snapshot. Before configuration/DB access it validates one strict JSON document
in a regular file: at most 2 MiB, 128 fixtures and a fourteen-day import window.
Apply requires the reviewed lowercase SHA-256 `--expected-token`, stable
`--operation` UUID, `--mappings-reviewed`, `--writers-drained` and `--apply`; it never pauses writers
or enables the runtime for the operator. The
[reviewed preparation runbook](./operations/football-source-cutover.md#reviewed-identity-and-never-played-preparation)
defines mapping/evidence review, external writer exclusion and atomic apply.
Migration `20261117_02_reviewed_football_cutover` adds only the global receipt's
unique operation index and scope CHECK, no columns or tables. It was applied in
the [November 19 schema migration](./operations/espn-schema-migration-2026-11-19.md),
before the separately approved November 20 binding batch. The command never
changes source flags, schedules, Compose or loaded environment.

Production routes vision through `http://control-joi.luv` and pins the real
model ID `qwen4-35b-a3b` with the [qualified prompt and cache epoch](./decisions/2026-12-09-qwen-production-ocr.md). The private `.env` owns the loaded endpoint; the
checked `.env.example` records the intended value. The legacy `joi.luv` route
is an external rollback surface, not a second application configuration. See
the [Control Joi cutover decision](./decisions/2026-08-25-control-joi-is-production-inference-route.md).

Both worker services map `control-joi.luv` to Docker's `host-gateway` through
Compose `extra_hosts`. Caddy listens on the local host and forwards that
hostname to Control's gateway. This keeps the existing model and gateway
contracts while removing Tailscale DNS from the local inference path. It
assumes the worker and Caddy share this Docker host; a remote gateway needs a
different deployment route. See the
[local inference routing decision](./decisions/2026-10-03-local-inference-does-not-require-tailscale.md).

Discovery has two independent worker-owned budgets. `DISCOVERY_MAX_ATTEMPTS`
counts only rendered or explicit-empty X observations.
`DISCOVERY_MAX_UNAVAILABLE_ATTEMPTS` bounds additional login, upstream-error,
unknown-timeout, and exhausted-activity probes. Both default to 15 and validate
to 1–20. At the default one-minute spacing, an outage can extend discovery but
cannot hold fixture completion indefinitely.

`PUBLIC_HISTORY_COMPLETED_FIXTURE_DATES` is jointly owned by worker and API and
defaults to 14. It counts distinct UTC kickoff dates containing completed
fixtures, not elapsed days or empty calendar dates. The API applies it to
snapshot/search reads; ingest applies it to Garage reclamation. SQL audit rows
are not expired by this setting.

`.env.example` is the canonical checked template, not a second source of
runtime defaults. `internal/config/contract_test.go` derives variable ownership
from Go struct tags and verifies the template, both Compose files, required
interpolation, explicit per-service overrides, environment-scoped fleet
network, worker-only `EVENT_ENV`, and cookie-directory mounts. New settings
must update their typed config, semantic validation when the type alone is not
enough, and the template or Compose route when operators must supply or
override them. Unknown legacy keys in a private `.env` are ignored; remove them
through a separately approved environment edit.

ESPN media was introduced at `39e94571` and remains enabled with explicit
US/desktop context. The [media ledger](./media-discovery.md) describes its worker-owned
settings and in-flight dependencies. The
[November 22 rollout](./operations/espn-media-rollout-2026-11-22.md) records the
additive migration and scoped Compose release that preserved an open VNC session;
it does not change the default release script's VNC behavior below.

[Twitter API discovery](./twitter-api.md) was introduced in API/both workers at
`942f2a21` and remains enabled for new events on both workers. The existing API
credential was saved privately and loaded through an approved worker-only
recreation on November 24; its worker-owned
`TWITTERAPI_IO_*` settings are in `.env.example`. No production Compose file
changed. `TWITTERAPI_IO_LIVE_SEARCH_MINUTES` is now explicitly
`0,1,2,4,6,9,12,16,20` after a separately approved configuration-only reload; its
[decision](./decisions/2026-11-28-live-search-pins-minute-schedules.md) requires
compatible readers on both workers before activation. Later cadence-only changes
need an approved environment edit and worker reload, not a new build; existing
events retain their recorded policy. Only the schedule assignment and worker
containers changed during activation. Migration
`20261122_01_twitter_api_request_gate` adds one credential-scoped admission
table; page progress uses existing checklist metadata. The separately approved
migration was applied and verified on November 24; see the
[migration receipt](./operations/twitterapi-release-preparation-2026-11-23.md#production-migration-receipt--november-24).
The separately approved [application rollout](./operations/twitterapi-release-preparation-2026-11-23.md#production-application-deployment--november-24)
replaced only API and workers, preserving static Twitter, VNC and stateful services.
It also built the matching future-fleet image referenced by the new workers.
The separately approved [Bouanga trial](./operations/twitterapi-release-preparation-2026-11-23.md#final-acceptance)
completed with a public clock-verified clip, successful update publication and
no pending work. Subsequent [new-event enablement](./operations/twitterapi-release-preparation-2026-11-23.md#production-api-enablement--november-24)
changed only the private enable flag/comment and recreated both workers at the
same image. API, static Twitter, VNC and stateful services remained untouched.
Later replay, purchase and worker-only release receipts are separate from that
initial enablement; none grants standing authorization for another action.

### FF-109: stop new X requests without starting Firefox

Both workers now understand the [explicit selector](./decisions/2026-12-22-discovery-route.md).
Steps 2 and 3 shipped on December 23. Firefox activation superseded the
disabled window on December 24 without a natural acceptance sample. Recheck step 1
before any transition. Do not simply disable
the old API flag: legacy workers can reject the remaining live-window
settings or fall back to browser discovery.

1. Confirm no running EventWorkflow or event browser. Recheck just before
   recreation. Resolve current unfinished operations separately from legacy
   audit rows. Record the current worker image and non-secret source flags.
2. First release compatible workers with the selector **unset** and existing
   mode unchanged. Use a scoped worker-only build, permission smoke,
   Compose recreation without dependencies and identity checks on both
   replicas. The full release script starts static Twitter even when stopped.
   Do not use it for this transition. Keep the API and both browser services
   unchanged. Use the matching operations binary.
3. Once both workers understand pins, separately change
   `TWITTER_DISCOVERY_SOURCE=disabled` and `TWITTERAPI_IO_ENABLED=false`
   together. Keep `MEDIA_ESPN_ENABLED=true` and the reviewed territory.
   Keep retained clients and cleanup capability for previously bound work.
   Reload both workers and verify their effective flags. Each production
   change requires its own approval.
4. [Check the next natural operation](./operations.md#first-natural-discovery-with-x-disabled)
   for a disabled route, advancing
   `metadata.sources.espn.polls_completed`, no new X requests and terminal
   candidate outcomes. Look at ESPN poll states, not just `no_candidates`:
   unavailable reads also consume polls. Confirm placement and an event
   update if an eligible clip appears. Never roll back to a binary that
   ignores outstanding operation pins.

Disabling the failed source does not restore video coverage. Enabling
Firefox requires the [separate browser safeguards](#browser-account-stop).

### November API rollout and service dependencies

The bounded [Latest/cursor and media acceptance](./operations/twitterapi-acceptance-2026-11-22.md)
passed at the time. The [first natural API-goal trace](./operations/first-natural-api-goal-2026-11-24.md)
verified ordinary publication and accounting, not ongoing availability.
Keep the private key configured until recorded API histories drain, even after
disabling new producers. API mode suppresses new browser provisioning and
maintenance traffic, not legacy activities or container cleanup dependencies.

The [November 24 pacing rollout](./operations/twitterapi-paid-pacing-rollout-2026-11-24.md)
set credential-shared request admission to 100 ms. The subsequent
[stage-label rollout](./operations/espn-stage-label-rollout-2026-11-24.md)
left both workers at `44a17fde`. The later
[FF-113 rollout](./operations/fixture-freshness-rollout-2026-11-24.md) puts both
workers on `eaa142bd`, including metadata fills and shared schedule freshness.
The API and future fleet image retained their `942f2a21` tags at that rollout.
Verify each live process rather than inferring one deployed SHA from HEAD or
Compose defaults. Historical repair remains separate; see the
[issue closure](./operations/fixture-freshness-rollout-2026-11-24.md#ff-113-closure).

The API starts from Postgres and S3 only. It does not connect to NATS or
Temporal: workers publish live-feed events and `vedanta-systems` subscribes to
them directly. The API retains `luv-dev` / `luv-prod` because the BFF calls
`found-footy-{env}-api:8081` over that shared network; removing an unused NATS
client does not remove the real cross-project HTTP route.

Production Compose also owns FF-021's fixed host-wide ffmpeg CPU contract. Its
32-thread budget is partitioned across the two workers as 16 concurrent
one-thread processes per replica. Explicit worker environment entries override
the single-worker `.env` defaults. The `x-ffmpeg-stack-budget` declaration and
the release contract test bind the budget, replica count, semaphore slots, and
per-process thread count together. Elastic worker counts require a shared
admission controller or dedicated Temporal queue; a process-local semaphore
cannot enforce a changing host-wide limit.

FF-037 adds vision execution isolation inside each existing worker container.
An activity-only Temporal worker polls `<TEMPORAL_TASK_QUEUE>-vision` with
execution slots equal to that process's existing `LLM_CHAT_CONCURRENCY_CAP`.
Production config sets two slots per worker process, four aggregate local slots
across its two replicas. This is not a shared model-capacity reservation.
General activity/workflow caps do not change.
No new container, env setting, host port, schedule, or migration is needed.
Control independently limits shared model admission. Introduction/removal of
this lane needs its own discovery-drain gate; routine compatible API-worker
reloads do not require zero discovery workflows. Rollback without this lane
requires draining its queued tasks. See the
[vision queue decision](./decisions/2026-10-15-vision-capacity-waits-in-temporal.md).

**Per-event fleet ownership:** Compose owns the deployment partition through
the explicit `found-footy-dev` / `found-footy-prod` network and passes its
actual name as `FIREFOXFLEET_NETWORK`. The Go provisioner treats that string as
an opaque scope; it has no dev/prod branch. Dynamic browsers are raw Docker API
children rather than Compose service replicas, so the provisioner must stamp
and enforce their ownership itself:

- daemon-global name: `<network>-firefox-ev-<full-event-uuid>` (for example,
  `found-footy-prod-firefox-ev-<uuid>`), matching the workspace
  `<project>-<env>-<role>` convention;
- ownership label: `found-footy.fleet.scope=<network>`;
- network-local workflow alias: `ff-firefox-ev-<event-uuid-prefix>`.

The deterministic name locates a specific event container. Capacity, listing,
reaping, and release still require the fleet label, scope label, and configured
network; a matching name alone is not deletion authority. Lifecycle operations
inspect that ownership before starting or deleting the container. This lets dev
and prod share one Docker daemon without either stack seeing or removing the
other's browsers, while preserving existing Temporal workflow addresses.

Each dynamic event container carries Docker `restart: on-failure` (FF-017).
Firefox/context loss makes the Go service publish failed health and exit PID 1
non-zero; Docker then rebuilds the process unit in the same container from the
shared cookie backup. Explicit fleet release uses Docker stop/remove and does
not trigger the restart policy. Compose-managed headless Twitter retains
`restart: unless-stopped`; the opt-in VNC service intentionally retains
`restart: no` because the operator owns that session.

FF-090 makes the headless profile writable-layer data: restart keeps it;
removing/recreating the container clears it. The headless image must declare
no implicit volumes. Named session and operator profile volumes persist
across container removal. Before rollout, run
`bash scripts/smoke_twitter_storage.sh <built-headless-image>` against the
candidate image. It uses isolated synthetic sentinels, not real authentication.
The metadata guard treats omitted/null/empty image-volume maps as zero; declared
volumes and image-inspection failures still fail before any test resources start.
After an approved rollout, verify static and newly provisioned search containers
have only the expected session and account-control mounts and no `/data` mount. Already detached anonymous
volumes require a separate ownership audit and deletion approval; rollout is
not authorization for a volume prune. See the
[storage decision](./decisions/2026-09-09-search-profiles-follow-container-removal.md).

If a legacy `ff-firefox-ev-*` container appears, stop before deployment and
identify its workflow and network ownership. The scoped provisioner
intentionally ignores legacy unscoped containers because it cannot prove which
stack owns them; running old and new containers together could also duplicate
the preserved network alias. Any legacy removal remains a separate, explicitly
approved production action.

**Twitter image shape:** login and scraping are separate runtime boundaries.
`docker/twitter/Dockerfile` contains the headless Playwright search service and
no VNC packages. `docker/twitter-auth/Dockerfile` contains raw Debian Firefox
ESR, Xvfb/noVNC, SQLite, and the capture-only `cmd/twitter-auth`; it contains no
Playwright driver or search endpoint. The
[raw-login decision](./decisions/2026-08-19-raw-firefox-owns-operator-login.md)
supersedes the 2026-07-22 one-image implementation because X rejected login in
the instrumented browser.

### Private dev login

Use only for an authorized session. Recreate the dev services from the
isolated configuration before use. Verify that static Twitter uses the
dev session volume and that the worker uses the same volume name; starting
the login target alone does not rebuild either one. Do not import old cookies.

```bash
make twitter-vnc-up
make twitter-vnc-tunnel
```

Run both on the Docker host. The tunnel requires the host `socat` CLI.
Run the printed SSH forward from the trusted workstation (adjust the SSH
host alias if needed), then open the printed loopback URL. No shared Caddy
route serves the dev display. Do not expose the forward on a LAN address.
Close Firefox normally and stop both forwards with Ctrl-C. Capture starts
only after the browser closes. Check [session evidence](./operations.md#twitter-authentication-and-cookie-re-auth)
before removing the terminal with `make twitter-vnc-down`. A new container
requires a new tunnel.

The production static service advertises a tagged login command through
`/authenticate`. Before an approved login, verify that `IMAGE_TAG` is the
reviewed full release SHA and the corresponding login image exists locally.
Reject `latest` or an untagged command. Use `docker-compose.prod.yml` with
`--profile vnc up -d --no-deps --no-build --pull never twitter-vnc` (FF-018).

### Browser account stop

**Deployed; Firefox selected for new production events.** The [shared stop](./decisions/2026-12-22-browser-account-stop.md)
uses external volume `found-footy-twitter-account-guard` at `/account` on
the same Docker daemon. Both Compose files require the volume to exist. An empty
volume denies all headless access. The binary checks `/account/browser.permit`
and cannot grant permission. Raw login does not mount it. The external volume
and initial permit were provisioned for the [December 23 dev test](./testing.md#ff-109-dev-search-acceptance).
Verify current state before use; a previous test never authorizes another run.

**December 24: static Firefox authenticated; search untested.** The new
production session directory was empty and owned by `1001:1001`. Static
`/status` reported `starting`, writer access and no account stop. Its
`/health` returned 503: readiness requires a verified session, not just a
running process. At 21:06 UTC the matching VNC image replaced the stopped
legacy container with a fresh operator profile. After Firefox closed,
capture reported ready and published a private snapshot. At 21:18 UTC
one approved static verification returned HTTP 200. Reload and backup
succeeded, health returned 200 and the account stop was clear. The login
container was then stopped and removed. Both named volumes persisted,
static health remained 200 and the other containers retained their IDs.
Both workers still had X disabled. This did not test search or media transfer.

Do not enable browsers with mixed versions. Verify all
headless images, workers and capture writers together. Verify the static
browser is the only headless writer (`TWITTER_SESSION_READ_ONLY=false`),
event sessions mount `/config:ro`, and dev and prod do not share sessions.
Old writable event browsers must drain; they cannot be reused. A missing
permit or HTTP 423 is a stop, not a reason to replace the account or browser.

**FF-109 preflight, December 23 Eastern.** After the [dev browser OOM](./testing.md#ff-109-integrated-dev-acceptance),
the [guarded dev control](./testing.md#ff-109-playback-suppression-acceptance)
passed at the fleet's 2 GiB event limit. This is not a production release. Neither
worker overrides the 2 GiB or 16-instance defaults. The static service's
8 GiB cap does not apply to per-event browsers.
Both workers ran `7b3c8af5` with ESPN enabled, X disabled
and fleet image `942f2a21`; static Twitter was stopped at `39e94571`.
Do not start that old service or reuse a retired session. Before source
enablement, verify isolated production login storage and an approved
session, review the guard/writer Compose changes separately, and stage
matching worker, fleet and static browser images with X still disabled.
Check the effective fleet tag on both replicas, not only the Compose default.
Check `/status` for account stop and writer/reader roles, not only build
identity. Recheck running discoveries and browser ownership immediately
before each transition. Activation is a separate approval.

**Cookie storage.** Compose declares `found-footy-dev-twitter-session` and
`found-footy-prod-twitter-session` separately. Each worker receives its own
volume name through `FIREFOXFLEET_COOKIE_VOLUME` from the same declaration.
Only raw login mounts the project-local `twitter-login-profile` at `/data`.
Neither browser service loads the application environment file.

Mount the whole session directory at `/config` for atomic replacement, not
a single file. Both writers need directory write access and the same
[numeric owner](./decisions/2026-11-21-twitter-cookie-writers-share-numeric-owner.md)
(`1001:1001`). Keep snapshots private (`0600`). Check capture and static
`/status` separately; a mounted volume does not prove a usable login.

For the [first production rollout](./decisions/2026-12-24-production-browser-storage.md),
verify fresh storage before login. Do not copy the dev session or reuse
`~/.config/found-footy` or `found-footy-prod_twitter-vnc-profile`. Changing
Compose neither migrates nor deletes them. A fresh login requires approval.

Cross-project external networks that must exist before either stack
comes up (created once at workspace bootstrap):

```bash
docker network create luv-dev
docker network create luv-prod
docker network create proxy
```

Caddy routes live centrally at `~/workspace/proxy/caddy/caddy.d/found-footy.caddy`
until the workspace-owned migration changes that contract. The Go read API
is fronted at `found-footy-<env>-api.<BASE_DOMAIN>` → `reverse_proxy
found-footy-<env>-api:8081` — the Chi read surface; `:8080` is internal
metrics/healthz, never exposed. The production operator surface is fronted at
`found-footy-prod-ui.<BASE_DOMAIN>` → `found-footy-prod-ui:8080`. The in-repo
`caddy/found-footy.caddy` is the documentation copy (not read by Caddy).

Every Go binary must bind its configured internal metrics/health address
before it starts application work (FF-026). Port conflicts fail the container
non-zero, and a later listener failure cancels and drains the binary so the
Compose restart policy can replace it. A running container without its
`/metrics` and `/healthz` listener is not a supported degraded state.

## Prod image hardening (non-root)

The prod image (`./Dockerfile`, worker + api) runs **non-root** — `adduser
--uid 1000 app` + `USER app`. Two runtime writes that dev (root) got for free
then need explicit grants; both bit the 2026-08-15 cutover before they were
added:

- **docker.sock for the Firefox fleet.** The worker provisions/releases per-event
  Firefox via the Docker API, so it must write `/var/run/docker.sock`
  (root:docker on the host). The host docker gid can't be baked into the image,
  so the prod compose grants it at runtime: `group_add: ["984"]` (luv's docker
  gid). Missing → every Provision/Release/Reap is "permission denied" and no
  clip is ever searched. luv-specific; reparameterize if prod moves host.
- **`/scratch` for video staging.** `app` can't `mkdir` under root-owned `/`,
  so the image bakes the dir it needs: `mkdir -p /scratch && chown app:app
  /scratch` (`VIDEO_SCRATCH_DIR` default). Keeps it a COMPLETE non-root image —
  no runtime chown / env-redirect hack.

**Deploy gate:** `scripts/smoke_prod_perms.sh [image]` (default
`found-footy-worker:latest`) runs the real prod worker image as `--user app
--group-add <host-docker-gid>` and asserts both — docker.sock writable +
`/scratch` writable — failing loud so a half-configured non-root image can't
ship. Run it before a prod deploy; it's the check that would have caught the
cutover perm bugs.

## First-time dev bootstrap

Some adapters require one-time operational setup on a fresh dev host
before the corresponding Go binary can connect. Data lives in named
Docker volumes → surviving `docker compose down`, wiped on
`docker compose down -v`.

### Postgres

Automatic in dev. `internal/infra/pg/schema.sql` is bind-mounted into
`/docker-entrypoint-initdb.d/01_init.sql`; Postgres runs it on first
startup with an empty volume. Re-provision: `docker volume rm
found-footy-dev_postgres-data` then `docker compose up -d postgres`.

**Ordered migrations (FF-013).** `schema.sql` remains the authoritative
fresh-install snapshot. Every durable change also adds one immutable SQL file
under [`migrations/`](../migrations/). Filenames sort in application order; the
first line binds the migration to the resulting `schema.sql` SHA-256. The
runner rejects invalid names, edited applied checksums, unknown newer ledger
rows, explicit transaction control, concurrent indexes, and a newest target
that differs from the embedded snapshot.

`cmd/migrate` applies all pending files and their `schema_migrations` rows in
one Postgres transaction under an advisory lock. It verifies the pre-adoption
baseline and final required-object manifest before stamping `schema_version`.
A failed or interrupted file leaves neither its DDL nor its ledger row. Worker
and API never mutate schema: `VerifyMigrations` takes a shared lock, checks the
exact chain, stamp, and required objects, then refuses startup on any mismatch.
Migrations that add relational constraints preflight existing rows and abort
with a bounded inconsistency class/count instead of inventing parent identity
or removal timestamps.

Dev Compose runs the one-shot `migrate` service after Postgres health and gates
worker/API on successful completion. An existing dev volume is repaired in
place; an empty volume still receives `schema.sql` through `initdb.d` first.

Production keeps database mutation separate from application rollout. With
explicit approval for each action, run `make migrate-prod`, verify its exact
commit and success marker, then separately run `make deploy-prod`. The
migration script builds the clean commit's image and runs only
`/usr/local/bin/migrate` on the production network. Routine deploy does not
apply migrations.

### NATS

Production workers use a dedicated publisher credential mounted read-only
and selected by `NATS_CREDS_FILE`. The portal uses a separate subscriber.
Use a development broker for local work. Set `EVENT_ENV` to `prod` for
production and `dev` for development. See the [subject contract](./api.md#nats-live-feed)
before updating the broker, worker and portal together.

### Garage (S3-compatible blob storage)

The shared `garage.toml` explicitly enables `metadata_fsync` and `data_fsync`.
Garage v1.0.1 defaults both to false; the October 5 storage-only recovery
landed the [syncing and recovery contract](./decisions/2026-10-05-garage-syncing-and-recovery.md).
The SQLite metadata backend remains in use. Syncing is not replication or a
backup, and startup reachability does not prove metadata integrity. Use the
[recovery runbook](./operations/garage-recovery.md)
before considering any metadata replacement.

One-time setup after `docker compose up -d garage`:

```bash
# 1. Get the node ID.
NODE=$(docker exec found-footy-dev-garage /garage status \
  | grep -oE '^[0-9a-f]{16}' | head -1)

# 2. Assign a cluster role to the node.
docker exec found-footy-dev-garage /garage layout assign \
  "$NODE" -z dc1 -c 10GB -t dev

# 3. Apply the staged layout (version 1 = first commit).
docker exec found-footy-dev-garage /garage layout apply --version 1

# 4. Create the app bucket.
docker exec found-footy-dev-garage /garage bucket create found-footy

# 5. Mint an access key.
docker exec found-footy-dev-garage /garage key create found-footy-key

# 6. Grant the key read+write+owner on the bucket.
docker exec found-footy-dev-garage /garage bucket allow \
  --read --write --owner found-footy --key found-footy-key

# 7. Fetch the secret (only visible via --show-secret).
docker exec found-footy-dev-garage /garage key info --show-secret found-footy-key
```

Copy the `Key ID` and `Secret key` from step 7 into `.env`:

```
S3_ACCESS_KEY_ID=GK...
S3_SECRET_ACCESS_KEY=...
```

Restart worker + api (`docker compose up -d --force-recreate worker api`)
— you should see `s3_connected` on both. Re-provision the whole cluster:
`docker volume rm found-footy-dev_garage-{data,meta}`.

#### Garage (prod)

Same procedure against `found-footy-prod-garage`, with two prod deltas:

1. Config is the shared `garage.toml` (committed, secret-free) — the same file
   dev uses. The 3 garage secrets are injected from `GARAGE_*` in the gitignored
   `.env`; there is no per-env garage config file.
2. **Import** dev's S3 key rather than minting a fresh one, so the shared
   `.env` `S3_ACCESS_KEY_ID` / `S3_SECRET_ACCESS_KEY` authenticate against
   prod too. Each Garage is a separate instance — sharing the key *value*
   grants no cross-instance access; both are internal, single-node.

```bash
NODE=$(docker exec found-footy-prod-garage /garage status \
  | grep -oE '^[0-9a-f]{16}' | head -1)
docker exec found-footy-prod-garage /garage layout assign "$NODE" -z dc1 -c 50GB -t prod
docker exec found-footy-prod-garage /garage layout apply --version 1
docker exec found-footy-prod-garage /garage bucket create found-footy
# Import dev's key (values sourced from .env) instead of `key create`:
docker exec found-footy-prod-garage /garage key import --yes -n found-footy-key \
  "$S3_ACCESS_KEY_ID" "$S3_SECRET_ACCESS_KEY"
docker exec found-footy-prod-garage /garage bucket allow \
  --read --write --owner found-footy --key found-footy-key
```

No `.env` change — the imported key matches what's already there. Worker +
api should log `s3_connected`. Reprovision:
`docker volume rm found-footy-prod_garage-{data,meta}`.

## Deploy tracking

`make deploy-prod` is the repository-owned application release command. It is
a production mutation and requires explicit approval for that invocation. It:

1. resolves the full SHA of the clean commit already checked out and one UTC
   build time; it does not fetch, pull, or switch branches;
2. refuses uncommitted or untracked files, then rechecks HEAD and tree
   cleanliness immediately before recreation;
3. selects running event browsers by the fleet label plus production-network
   membership, and refuses rollout both before the build and immediately
   before application recreation;
4. builds worker, API, Twitter, and Twitter VNC with that `GIT_SHA`, `BUILT_AT`,
   and full-SHA `IMAGE_TAG`, then runs the non-root worker permission smoke;
5. recreates worker, API, and static Twitter without touching durable
   dependencies; if VNC was already running, it recreates VNC too; and
6. verifies the two workers and API through
   `found_footy_deploy_git_sha_info{binary,git_sha,image_tag,built_at}`, and
   verifies Twitter plus an already-running VNC through `/status.build`.

Worker and API also put the identity in their startup log. Twitter puts it in
`service_starting`. The routine release sets `FIREFOXFLEET_IMAGE` to the same
full-SHA Twitter tag. Separately approved worker-only releases can retain the
previous compatible fleet image, as the November 24 receipts above record; do
not infer its tag from the worker SHA. The Compose defaults
remain `unknown`/`latest` so the model can be inspected without release
variables; those defaults are not a valid production release.

The exact contract and its divergence from the historical deployment sketch
are recorded in the
[immutable-release decision](./decisions/2026-08-16-immutable-production-release-identity.md).

## Workflow scheduling

Production selects ESPN. Its three native source schedules were enabled on
November 20; the legacy API-Football schedules remain paused. Each worker
registers only its selected source's coordinators. The
[source-cutover ledger](./operations/football-source-cutover.md#native-schedule-installation)
owns installation and enablement gates.

| Schedule | Workflow | Cadence and responsibility |
|---|---|---|
| `football-ingest-scheduled-daily` | `FootballIngestWorkflow` | `5 0 * * *` (00:05 UTC); membership refresh, bounded new-fixture discovery/import and retention |
| `football-feed-watchdog-scheduled` | `FootballFeedWatchdogWorkflow` | Every 30s by default; DB-only activation and eligible owner assurance, no ESPN request |
| `football-schedule-refresh-scheduled` | `FootballScheduleRefreshWorkflow` | `*/15 * * * *` by default; known inactive fixture refresh and orphan-Firefox reaping, not broad discovery |

The daily action explicitly sets `FetchFuture=true` and `RunRetention=true`.
Fast and slow actions have empty typed inputs; their initial cadence comes from
`WORKFLOWS_ACTIVE_FIXTURE_POLL_INTERVAL` and `WORKFLOWS_STAGING_POLL_CRON`.
`WORKFLOWS_ACTIVATION_WINDOW` defaults to five minutes. The one-hour
`WORKFLOWS_TERMINAL_GRACE_PERIOD` is a retirement policy, not a schedule cadence.
The deployed
[FF-113 freshness follow-up](./decisions/2026-11-24-native-fixture-freshness-follows-published-inventory.md)
removes the old 24-hour horizon and reuses guarded unplayed-schedule writes
during ingestion. The worker-only rollout requires no schema/config/schedule/
consumer change; its natural-refresh acceptance is tracked in the linked receipt.

Native installation in `internal/app/worker/football_schedules.go` creates
missing schedules paused, with overlap `SKIP` and a one-minute catch-up window.
It validates an existing action's workflow, queue, ID and input, but preserves
operator cadence/pause state. Restarting does not enable or reconcile schedules.
All production schedule changes require separate explicit approval.

**TwitterMaintenanceWorkflow — browser compatibility.** The retained schedule
`twitter-maintenance-scheduled` has default cron `17 */6 * * *`, configured by
`WORKFLOWS_TWITTER_MAINTENANCE_CRON`, overlap `SKIP` and one activity attempt.
With legacy API selection or [explicit disabled/API selection](./decisions/2026-12-22-discovery-route.md),
startup creates no new maintenance schedule; existing runs skip before any
authentication or DOM work. In browser mode only, it verifies and refreshes
cookies through static `TWITTER_SERVICE_URL`. New scheduled checks omit search;
upgrade all workers before relying on that behavior.
See the [maintenance ledger](./orchestration/twitter-maintenance.md).

**Legacy source compatibility.** API-Football mode retains `IngestWorkflow`
(`ingest-scheduled-daily`, daily 00:05 UTC, `FetchFuture=true`),
`ActivePollWorkflow` (`active-poll-scheduled`, default 30s) and
`StagingPollWorkflow` (`staging-poll-scheduled`, default fifteen minutes).
Their create-only installation preserves existing definitions; changed config
is not reconciled ([FF-009](./todo.md#confirmed-and-mitigated-backlog)). They
are not registered by the selected ESPN worker and are not production's current
polling loops.

Schedules live in Temporal and survive worker restarts. Read-only verification:

```bash
docker exec found-footy-prod-temporal tctl \
  --address found-footy-prod-temporal:7233 --namespace default schedule list
```

**EventWorkflow — not scheduled.** The native owner starts deterministic
`event-{id}` work through the Temporal client after continuous confirmation;
legacy mode uses `ReconcileFixture`. Both retain the same durable downstream
checklist. See the [orchestration ledger](./orchestration/).

**Legacy dev-only manual trigger.** This script starts `IngestWorkflow`, not
native ingestion. Use it only with a dev worker selecting API-Football:

```bash
docker exec found-footy-dev-worker sh -c 'cd /src && go run ./scripts/trigger_ingest'
```

It bypasses the schedule and makes real API-Football requests. It is not a
production recovery command or an ESPN-mode trigger.

Cross-refs:

- [Plan §10 (deployment)](design/rebuild-plan.md#10-deployment) — historical design
- [Orchestration ledger](./orchestration/) — workflow inventory + wire-up
- [temporal.md](./temporal.md) — Client/Worker adapter shape
