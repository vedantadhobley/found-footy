# Twitter cadence support rollout — November 29, 2026

**State:** cadence activated and verified at **17:23:39 UTC**, after step one
completed at **09:06:12 UTC**. Both production
workers run `e2ff77796b434078e4122e8baaed81d40a5c9db7`, built at **09:03:08 UTC**,
with zero restarts. New natural operations use
`TWITTERAPI_IO_LIVE_SEARCH_MINUTES=0,1,2,4,6,9,12,16,20`; existing operations
retain their recorded schedules.

## Scope and immutable source

The user approved deploying schedule-capable code to the two workers first,
then seeking separate approval for configuration activation. No other service
or production setting was included.

- Development implementation: `83af84e7`.
- Scoped release branch: `release/twitter-cadence-20261129`.
- Release parent: the exact prior worker `18ff63a3`.
- Worker image/runtime: `e2ff7779`; API remains `942f2a21`.

The release cherry-picks only the cadence delta. Its schema snapshot and full
migration tree are byte-identical to the prior worker. Existing vision runtime,
model adapter and base configuration are also unchanged. The development
branch's separate OCR-observation implementation/migration was not imported.
Only seventeen cadence-related runtime/test files differ from the release
parent; the remaining changes document the implementation and retained evidence.
No migration ran.

The [schedule decision](../decisions/2026-11-28-live-search-pins-minute-schedules.md)
defines the optional CSV. Step one left it unset, retaining minute-spaced heads
through fifteen, full-period catch-up at eighteen and cutoff at twenty. The
separately approved activation below changes only future policy initialization.

## Preparation and verification

Mandatory commit gates ran on the development and scoped release sources:
secret scans, formatting, module metadata, vet, lint and short tests passed.
The release's unchanged successful gate was reused within the same tracked job.
The immutable worker-image build and focused real PostgreSQL Twitter live/API
regressions then ran in parallel; both exited zero. The existing non-root
image permission smoke also passed. Local race and browser/v1/fixed-v2 SDK
history-prefix checks passed during implementation.

Preparation compared the live schema stamp with the release snapshot and
compared every proposed worker environment value against its actual loaded
value. The rollout preserved the loaded fleet image; only worker image/runtime
identity changed. A source whitelist and clean-source checks excluded unrelated
runtime changes. Pre-commit formatting/staticcheck findings were corrected;
the release worktree's tests received a read-only parent-Git mount. No hook was
skipped and neither issue was a production mutation.

Recreation targeted only `worker`, using the existing Compose project with
no dependency recreation, build or pull in that step. Both health endpoints and
Prometheus release identity samples report the exact release SHA, image tag and
build time. Each worker has zero restarts, and bounded startup logs have no
ERROR/FATAL-level entries.

Protected container IDs, images, start times and restart counts are unchanged:
API, static Twitter/VNC, PostgreSQL, Garage, Temporal, Temporal PostgreSQL/UI,
and the operator UI. The production dotenv is byte-identical before and after.
No frontend or Control deployment, provider/model test, manual replay, schedule
mutation, historical data repair or GitHub push ran.

## Runtime limits

There were no recent pending discovery operations at the pre/post-roll reads.
Six active-table fixtures already reported full time and retained unavailable/
catch-up reader state with `catch_up_timeout` before rollout. None was a live
ready-reader acceptance control. Those pre-existing retirement/recovery symptoms
were not repaired by this release; do not attribute them to cadence support or
claim that all fixture readers are healthy merely because workers started.

## Separately approved configuration activation

At **17:23:39 UTC**, the approved CSV insertion and worker-only reload completed
on the same image and build identity. No build, pull or migration ran. Preflight
proved the proposed worker environment differed by only the schedule variable;
post-roll verification checked every loaded environment value and immutable
image ID. Both health/identity probes passed with zero restarts. All protected
containers retained their IDs, start times, images and restart counts. The dotenv
diff is exactly one new assignment; no other value changed.

Seven discoveries were already active. At **17:24:28 UTC**, all seven remained
on their saved legacy v2 policies; none was rewritten to the new schedule.
No post-activation natural scheduled operation had initialized at that read.
The new schedule has nine opportunities, final full-period coverage through
minute twenty and a minute-twenty-two new-send deadline. Natural timing, cost
and clip-coverage acceptance remain pending; no savings ratio is claimed.

Private activation evidence is under
`/tmp/found-footy-cadence-activation.wk8y6q/`, including exact before/after
environment and container snapshots. It contains credentials; do not print or
commit it.

Private preparation, gate, environment and container evidence remains under
`/tmp/found-footy-cadence-rollout.NL0Vpu/`; it contains credentials and must not
be printed or committed. The clean release source is its `source/` worktree.
Temporary evidence is not a durable archive.
