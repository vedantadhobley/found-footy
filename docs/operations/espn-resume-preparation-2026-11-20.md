# ESPN resume preparation and result repair — November 20, 2026

**Disposition:** parser fix committed, replacement images checked and the
separately approved two-row historical result repair applied at 16:23:07 UTC.
The separately approved binding batch committed at 16:33:06 UTC and native
production configuration was added and validated at 17:15:25 UTC. The coherent
runtime release completed at 19:05 UTC and approved initial native ingestion
passed at 19:12:58 UTC. The three native source schedules were separately approved
and enabled at 19:19 UTC. The first live goal reached a verified public video;
discovery completion and terminal fixture retirement remain under validation.
The separately approved metadata follow-up now runs `c1794f5f`; see its
[release checks](#metadata-follow-up-release) below.
The [cutover ledger](./football-source-cutover.md#current-production-rollout)
owns the current runtime state and separate approval gates. Earlier candidates
and manifests remain historical evidence, not current apply instructions.

## Production and today's fixtures

The four application processes now run `c1794f5f` with zero restarts. All three
legacy source schedules remain paused; all three native schedules are enabled.
Schema, bindings and reviewed native configuration are applied. Reader sessions
remain subject to normal eligibility/claims. The old `4a45e2a` processes are no longer running; do not restart
them against the new schema and prepared ESPN authorities.

Before the approved repair, production retained 38 staged fixtures, no active
fixtures and 1,273 completed fixtures. The repair leaves 36 staged and 1,275
completed fixtures, still with no active fixture. A finite ESPN scoreboard GET
independently corroborates today's three
tracked-team kickoffs:

| Fixture | Canonical ID | November 20 kickoff, UTC | New York |
|---|---|---|---|
| Bayern–Köln | 1575221 | 19:30 | 14:30 |
| Troyes–Le Havre | 1552827 | 19:45 | 14:45 |
| Athletic–Espanyol | 1570454 | 20:00 | 15:00 |

These observations do not prove later fixture status. Recheck before enablement.
The queued shared Twitter-maintenance execution has no executed task; leave it
unchanged so compatible workers can drain it. It is not competing source work.

## Missed MLS matches need a different disposition

Two fixtures played while processing was stopped. Before repair their production
rows remained staged, not started and event-free:

- `1649491` / ESPN `401933535`: Orlando City SC 1–3 FC Cincinnati.
- `1649492` / ESPN `401933555`: Seattle 1–1 Real Salt Lake; RSL won penalties
  4–2, with Seattle/RSL shootout values 2/4.

Both are finished in freshly retained source headers. Never transfer them using
the original manifest's `transfer_unplayed` actions. The approved repair writes
only their verified results and completion history, preserving canonical IDs,
kickoffs, parents, names and API-Football origin. It grants no native authority
and creates no incident, event, share or video.

On a full restoration of the sealed pre-migration application dump, followed by
the existing migrations, that repair and lost-response retry passed at
15:55:47–15:55:49 UTC. Exactly the two fixture rows and four lifecycle audit
entries changed; the other fixtures' combined hash and event/media counts did
not change. No authority or occurrence was created. Retry made no change. The
disposable clone and its private volume/network were removed.

The proposed SQL fences the exact two fixtures, current staged/event-free state,
source identities, oriented results, actual kickoff, fresh evidence and a stable
operation UUID. It uses actual repair/observation timestamps, not an invented
historical final whistle.

## Approved production result repair

After explicit approval for these two results only, two fresh bounded ESPN GETs
at 16:21:56 UTC corroborated the same oriented identities, kickoff times and
final results through the corrected application decoder. Both workers were
still stopped and the exact migrated schema hash matched. The applied SQL is
byte-identical to the successfully rehearsed SQL.

The transaction committed at 16:23:07 UTC. The production API returns both rows
as completed with the verified scores, RSL's shootout result and correct winners.
API health passes; neither application container nor schedule changed.

Before/after fingerprints prove all other fixture rows and all event, asset and
share rows are unchanged. Exactly four lifecycle audit entries were added. No
ESPN fixture reference, authority, occurrence or reader state was created. Both
workers remain stopped. No public NATS message was published, goal inserted,
workflow triggered, video stored or credential changed. Existing clients may
need their normal snapshot refresh to observe this direct repair.

Production evidence, including the stable operation UUID, exact SQL/input,
source bodies/receipts, before/after fingerprints and explicit terminal success,
is retained with hashes under
`data/found-footy/provider-cutover-review-2026-11-18/historical-result-repair-2026-11-20/`.

After this repair, the revised manifest must have 28 `bind_completed` and
36 `transfer_unplayed` entries, retaining the reviewed 216-team/27-competition
parent catalog. Refresh transfer observations within their fifteen-minute TTL
and obtain a new production preview token; neither an old token nor this
rehearsal authorizes apply.

The corrected decoder refreshed all 64 reviewed fixture headers after repair.
The real immutable candidate's **production read-only preview** is eligible:
216 teams, 27 competitions, 28 completed bindings and 36 never-played transfers,
with no blocked item or missing fixture. Parent declarations and all other
manifest settings are byte-for-byte equivalent as JSON to the reviewed version-2
proposal. Production before/after snapshots are identical across that preview.
The exact manifest and token were retained privately, revalidated unchanged and
then applied under the separate approval below. The earlier never-played proposal
with two now-finished MLS transfers must not be reused.

## Approved production binding batch

After explicit approval of the 216-team/27-competition/64-fixture batch, the real
candidate operator revalidated the **same** approved manifest/token at 16:33 UTC.
All source observations remained within the transfer TTL; no token or input was
substituted. Both workers remained stopped and old source schedules remained
paused, unbuffered and without running actions. The only running workflow was
the known shared maintenance execution, still with no executed task.

The atomic apply committed at `2026-11-20T16:33:06.647587Z` and postchecks passed:

- All 216 team, 27 competition and 64 fixture mappings match the manifest exactly.
- The 36 unplayed fixtures have epoch-one ESPN authorities and pristine state
  rows: no session, reader generation or lease. The 28 completed bindings grant
  no authority. No occurrence or native event was created.
- All fixture/event/asset/share fingerprints, canonical registries and competition
  priorities, legacy references and four allocator states are unchanged.
- Exactly one `football.cutover_applied` receipt was added. Its retained operation
  UUID makes any lost-response retry return the same receipt, not repeat transfers.
- API health, the two repaired results and today's three staged fixture reads pass.
  Workers stay stopped; old source schedules stay paused. No source runtime,
  ingestion, reader, public notification, new native schedule or deployment ran.

The exact request, before/after fingerprints, same-token final preview, committed
receipt and terminal success are retained with verified hashes under
`data/found-footy/provider-cutover-review-2026-11-18/binding-apply-2026-11-20/`.
Its referenced raw source evidence remains in the historical-repair preview
directory above. The later approved configuration edit is recorded below;
deployment and schedule enablement still require separate approval. This
assignment is not permission to restart legacy workers.

## Approved production configuration

After separate approval, ten previously absent native settings were appended to
the production dotenv. Their values exactly match the reviewed enforce/on
proposal: ESPN source, eight explicit 2026 seeds, 27 competition priorities,
sixteen reader slots per worker, 24-hour membership cache, thirty-day lookahead,
six-hour unstarted grace, fallback priority 100, native mutation permission and
health enforcement. No paid credential or existing pipeline value was changed.

Before/after hashes and byte counts prove the entire original file remains an
unchanged prefix. Only the reviewed non-secret block was appended, each key once;
mode 600 and ownership are unchanged. The real dotenv was neither printed nor
copied into evidence. Compose validates without starting services.

The existing real config-only worker helper, whose configuration source is
unchanged at candidate `cc977031`, accepts the actual settings and Compose worker
overrides at 17:15:25 UTC. Its capped container has no network, constructs no
adapters and makes no source/inference/service request. It confirms enforced
native permission and that the ESPN worker does not consume paid-source settings.

All production container identities/restart counts are unchanged. Both workers
remain stopped, and no schedule, event, media object or runtime was started.
These settings take effect only at the separately approved coherent release.
Secret-free settings, file hashes/metadata and parser/Compose validation proof
are retained with verified hashes under
`data/found-footy/provider-cutover-review-2026-11-18/runtime-configuration-2026-11-20/`.

**Recovery boundary:** these matches contain six goals that were not ingested.
Completing/binding their fixture rows will not recover those events or videos.
Native import no-ops an already retained completed legacy fixture, and the
existing event replay requires an event UUID. Historical incident/video recovery
therefore remains a separate reviewed operation, not an automatic cutover effect.

## Parser fix and replacement images

The first header pass stopped on Seattle's valid JSON numeric shootout values
`2.0` and `4.0`. The shared integer parser incorrectly rejected integral decimal
tokens. Commit `cc9770313581f8e2dd3b04a348f62bc6a95a8cb5` now accepts exact,
bounded integral numeric representations without float rounding; fractional and
overflowing values remain invalid. Decoder and schedule-refresh regressions,
the real two-match headers and normal commit gates pass. No schema changed.

All four images use that full commit tag and baked time
`2026-11-20T15:54:05Z`. Build and offline checks passed at 15:55:43 UTC:

| Image | Local image ID |
|---|---|
| Worker | `sha256:4e344a7747bfe0bdff08fbab4dfc277c4d15f4df3b197be41f60d8d0d4d2c2a5` |
| API | `sha256:bb8e0d24655c8b89d8a4f2ec03359af9eb34c2437636b9439ddccd873662cad5` |
| Twitter | `sha256:5fa63b9e5f05554cd9df0369f0fb1a99911ced5d7862d92b823d5dd1e4e54977` |
| Twitter VNC | `sha256:819870d407ff5cfc0de74ff35810646ac8801926d05ab50f5e1912f13f4649fb` |

Four binary identities, both operator versions, non-root permissions, isolated
storage, synthetic H.264 and manifest-version rejection/acceptance checks pass.
Images are local, not registry-published or deployed. VNC is built but is not a
runtime release target. No production inference, browser search or reader ran.

## Remaining acceptance and separately scoped work

1. Verify discovery completion and terminal retirement. Natural reader readiness
   and the first live goal's confirmation/search/video/publication path passed.
2. Keep old source schedules paused. Missed MLS incident/video recovery, paid
   credential removal, retired composition cleanup and the maintenance startup
   race remain separate work, not implied by source enablement.

Approval of one step is not approval of the adjacent steps. No paid credential
was removed. There is no automatic source flip-back after native allocation.

## Approved production release

The user approved recreation after the compatible tab/PWA reload instruction.
Unchanged approved config hashes, exact local image IDs, paused/unbuffered old
source schedules, stopped old workers and absence of competing source executions
were rechecked. The only queued run was the known shared Twitter maintenance job.

The no-build/no-pull Compose command recreated only the two workers, API and
static Twitter, starting at 19:05:34 UTC. All four processes expose commit
`cc9770313581f8e2dd3b04a348f62bc6a95a8cb5`, its full image tag and the same baked
timestamp above. Worker logs confirm schema/dependency checks and all three
Temporal polling lanes started. API/worker health and targeted fixture reads pass.
Stateful container IDs/start times/restart counts and all football/media database
fingerprints remain unchanged. No VNC service or event browser was started.

New native definitions are paused, unbuffered, on `found-footy`, overlap SKIP,
catch-up 60 seconds: daily ingestion at 00:05 UTC with future discovery/retention
enabled, watchdog every 30 seconds, slow refresh every 15 minutes. Legacy source
schedules remain paused and unbuffered. No initial ingestion was triggered.

**Bounded startup finding:** the old queued non-retrying maintenance probe ran
before Twitter's listener was ready and failed `connect: connection refused` at
19:05:36 UTC. This is a verified startup race, not proof of expired authentication
or a feed failure. Twitter's own startup authentication subsequently succeeded;
read-only status is `healthy`, reason `verified`, not busy. No manual maintenance
retry or canary search was issued. Future startup coordination should preserve
the deliberate no-burst search policy while distinguishing service readiness
from a true canary failure.

Explicit recreation/verification results, runtime identities, schedule definitions,
dependency/database comparisons and maintenance history are retained privately
with verified hashes under
`data/found-footy/provider-cutover-review-2026-11-18/native-deployment-2026-11-20/`.

## Approved initial native ingestion

After separate approval, `football-ingest-cutover-20261120`, run
`3e9c208d-1b01-4354-ad8b-e44e28bd2bfd`, ran from 19:12:51 to 19:12:58 UTC with
`ManualDate=null`, `FetchFuture=true`, `RunRetention=false`. It completed in
7.14 seconds without workflow errors, stale memberships or reclaimed events.

All eight configured rosters refreshed successfully. The existing acquisition
path fetched/returned 60 fixtures, including 38 retained IDs and 22 new fixtures
on November 22. It did not create duplicate canonical matches by oriented teams
and kickoff. Parent registries, competition priorities and existing event/asset/
share fingerprints are unchanged. The workflow ran the existing fixture-batch
publication activity; no retention activity ran.

Today's three matches retain canonical IDs, ESPN routes and epoch-one authority.
They remain staged with no reader session because kickoff is still outside the
five-minute activation window. No reader was assured/started. Targeted REST reads
include those matches and a new Sunday fixture with concrete team IDs. All native
schedules remain paused; this one manual run is not routine tracking enablement.

Exact input/start receipt, completed history/output, membership/new-fixture review,
database/API comparisons and terminal acceptance are retained with verified hashes
under `data/found-footy/provider-cutover-review-2026-11-18/initial-native-ingest-2026-11-20/`.
The two repaired MLS fixtures remain event-free: completed legacy imports do not
automatically recover their six missed goals/videos.

## Approved native schedule enablement

Separate approval enabled exactly the daily ingestion, fast watchdog and slow
refresh schedules at 19:18:58–19:19:00 UTC. All native/legacy definitions were
checked before mutation. The actual native workflow types, task queue, SKIP and
60-second catch-up policies matched the reviewed values, including scheduled
daily retention. Only native pause state and explanatory notes changed; no manual
schedule trigger or backfill was issued. All three legacy definitions remain
unchanged, paused and unbuffered.

The first naturally scheduled watchdog, at 19:19 UTC, completed with
`Considered=0`, `Ensured=0`, correctly before the five-minute pre-kickoff window.
The next daily run is November 21 at 00:05 UTC; slow refresh runs at 19:30 UTC.
Natural event/video proof remains distinct from this control-plane success.
Application processes remain running with zero restarts.

At 19:25:00 UTC, the normal watchdog automatically started
`football-feed-1575221-1` for Bayern–Köln, exactly five minutes before kickoff.
The real acquisition activity accepted ESPN state under the reviewed `ger.1`
route, authority epoch one and session generation one. At 19:25:27 UTC it was
`ready`, with a live lease, revision one, wire MID 44, no refusal and no recorded
failure. No manual fixture/reader start was needed. This proves natural source
onboarding before kickoff, not new-goal/video or terminal-retirement behavior.

Repeated watchdog assurance also emits adapter-level `temporal_start_failed`
warnings for the expected `Workflow execution is already running` response. The
owner remains the same running workflow and the controller accepts this as
success. This is bounded log-severity noise, not a second reader or failed
acquisition; normalizing that expected response is a follow-up, not a release fix.

Exact before/after definitions, toggle outputs, first-watchdog history/output and
explicit terminal success are retained privately with hashes under
`data/found-footy/provider-cutover-review-2026-11-18/native-schedule-enablement-2026-11-20/`.

## First natural goal and public video

Bayern–Köln's Mikey Moore goal at 12′ is the first live native goal, source match
`401884736`, play `55408476`, ordinary event UUID
`80a6a761-2d61-4f79-a183-0941697b4287`, generation one. Production audit records
first receipt at 19:43:28.267723 UTC and confirmation at 19:44:28.300524 UTC:
60.033 uninterrupted seconds before the normal EventWorkflow started.

Its first public share, `s_1e1957c5f3a1`, committed at 19:44:47.437389 UTC,
19.137 seconds after confirmation and 79.170 seconds after first receipt. It is
1280×720, reported 30 fps, 30.72 seconds, timestamp-verified at broadcast minute
11 against the reported 12′ event. The targeted REST projection carries away-side
attribution, correct 0–0 → 0–1 score context, player/assist identities and the share.
The user reports seeing the video in the frontend; this was not a separate
instrumented browser/SSE acceptance test.

At the bounded workflow check, all eighteen event-update publication activities
completed, with no recorded activity failure or timeout. Durable discovery had
rendered usable searches without unavailable attempts; candidate outcomes included
promotion, duplicates and shape rejections, not processing loss. Discovery was
still running normally, so popularity/clip membership may change. The source
reader remained ready with a live lease and no acquisition failure.

Read-only source/audit/candidate/share evidence, event workflow history, REST
projection and checks are retained privately with verified hashes under
`data/found-footy/provider-cutover-review-2026-11-18/first-native-goal-2026-11-20/`.
No production write, replay, restart or manual publication was performed for
this acceptance check. EventWorkflow completion and final fixture retirement
remain separate natural proof.

## Metadata follow-up release

User approval covered deployment of the metadata fixes, not a migration,
historical repair, schedule change or manual ingestion. The clean source was
`c1794f5f7fbc02b492437e08c608061816569ca0`; the preceding real-Postgres,
race and complete commit gates passed. No schema, Compose, dotenv or deployment
operator change was pending. A secret-free comparison found only the intended
image-tag/fleet-image changes in the proposed environment.

The first preflight at 21:39 UTC found live searches. A further 90′ Troyes goal
started at 21:43, so the approved job waited rather than canceling work or
bypassing the release guard. Its quiet gate passed at 22:00:56 UTC. Normal
`make deploy-prod` built all four immutable application/login images with that
timestamp, passed non-root Docker-socket/scratch smoke, rechecked the checkout
and fleet, and recreated only both workers, API and static Twitter. VNC was not
running and was not started. The job exited successfully with
`release verified: c1794f5f7fbc02b492437e08c608061816569ca0`.

Read-only checks at 22:02–22:04 UTC established:

- Both workers and API return HTTP 200 on `/healthz`; all four processes expose
  the exact source/tag/build timestamp, with zero restarts. Twitter's own
  `:8888/status` reports healthy and idle with a successful startup auth check.
  Twitter has no `:8080/healthz`; a connection refusal there is not a failure.
- PostgreSQL, Garage, Temporal, Temporal PostgreSQL and Temporal UI retain their
  exact preflight container IDs/restart counts. No migration, data repair or
  infrastructure restart ran.
- All three native readers are ready with live leases, authority epoch one,
  no access refusal and no acquisition failure after worker replacement.
- The native three schedules remain enabled; all legacy source schedules remain
  paused. The shared maintenance schedule is unchanged. No schedule was manually
  triggered, paused or unpaused.
- REST retains today's final scores 1–1, 3–1 and 0–1, ordinary event identities,
  country values and surviving media. An existing native share returns HTTP 302.
  The old cleared French/Spanish matchweeks remain unknown; rollout did not
  invent or manually restore them.
- The expected watchdog AlreadyRunning warning is still logged as
  `temporal_start_failed`; it is the known observability follow-up, not a new
  startup or acquisition error.

All 22 native-origin future fixtures still have empty country immediately after
rollout. Their next eligible normal discovery/refresh must exercise real
enrichment; deployment alone does not run it. Daily ingestion is due at
00:05 UTC November 21. Keep natural country/merge acceptance and final fixture
retirement separate from startup success. This release adds no new REST or NATS
contract and requires no frontend deployment.

## Metadata data repair

Separate explicit approval then authorized repairing existing metadata and
publishing its fixture updates. This did not reuse deployment approval or start
an ingestion workflow. The reviewed input covered 54 distinct fixtures:

- 34 erased round strings from the retained November 18 production snapshot,
  with canonical home/away/competition/season revalidated. This includes today's
  French Matchweek 11 and Spanish Matchweek 13.
- 20 empty countries from the verified ESPN core competition resources, with
  current source match/competition/route checked against each fixture.

The [bounded operator](../../scripts/repair_fixture_metadata_20261120/README.md)
was rehearsed on isolated current-schema PostgreSQL. It changed exactly 34/20,
made no changes on retry, and rejected a wrong input hash. The production SQL
was identical to the successful rehearsal; input SHA-256 is
`77af6bb9701335c23a3d485341e907ea21b4cfd7992e272f29586eb5c58c0573`.

The acknowledged transaction committed at 23:46:05 UTC. It changed only the
approved round/country fields and normal row `updated_at`; guarded before/after
checks preserve scores, clocks, lifecycle/recency, existing IDs, events, media,
candidates, source state/references and other fixtures. No audit row was written.
All 54 values passed an independent database read-back and targeted REST check.

At 23:46:35 UTC the normal typed publisher emitted one
`found-footy.prod.fixture.update` for all 54 IDs. The exact version-one broker
envelope was observed, ID `7d17ce1b-3eac-4911-97bd-6a4c1abb4dcc`; this is not a
claim of independently observed React rendering. No event/video update,
workflow replay, source toggle, restart, migration or Garage write was needed.

Legacy-origin fixture metadata now has no empty country/round values. The 22
native fixtures still have unknown matchweeks; only the two excluded MLS
countries remain empty. Natural enrichment counters show available countries
and genuine absence without failures, separately from this manual backfill.
Those source gaps were not guessed. The exact input,
source references, before/after receipt, rehearsal seed and publication receipt
are retained privately with verified hashes under
`data/found-footy/provider-cutover-review-2026-11-18/metadata-data-repair-2026-11-20/`.

## Retained private evidence

Finite header bodies/receipts, the original parser failure, exact repair input
and SQL, full-restore rehearsal snapshots/results, image identities/checks and
the inert release plan are retained with verified hashes under
`data/found-footy/provider-cutover-review-2026-11-18/resume-preparation-2026-11-20/`.
No real dotenv, source checkout, copied application binary or duplicate database
dump was added. The earlier migration backup remains at its original location.
