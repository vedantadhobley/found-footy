# Twitter cadence support rollout — November 29, 2026

**State:** step one completed and verified at **09:06:12 UTC**. Both production
workers run `e2ff77796b434078e4122e8baaed81d40a5c9db7`, built at **09:03:08 UTC**,
with zero restarts. **The new cadence is not activated.** The production dotenv
is unchanged and `TWITTERAPI_IO_LIVE_SEARCH_MINUTES` remains unset/empty.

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
defines the optional CSV. With it still unset, new operations continue using
the existing fixed policy: immediate search, minute-spaced heads through fifteen,
full-period catch-up at eighteen and new-request cutoff at twenty. Existing
operations retain their saved policy in either case.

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

## Runtime limits and next approval

There were no recent pending discovery operations at the pre/post-roll reads.
Six active-table fixtures already reported full time and retained unavailable/
catch-up reader state with `catch_up_timeout` before rollout. None was a live
ready-reader acceptance control. Those pre-existing retirement/recovery symptoms
were not repaired by this release; do not attribute them to cadence support or
claim that all fixture readers are healthy merely because workers started.

The actual proposed schedule `0,1,2,4,6,9,12,16,20` still requires approval to
set the private worker-owned variable and recreate only the same two workers.
That configuration step needs no new image build. It affects only future
policy initialization, not running events. Natural scheduled-operation timing,
cost and clip-coverage acceptance remain pending activation; no savings claim
follows from this support-only rollout.

Private preparation, gate, environment and container evidence remains under
`/tmp/found-footy-cadence-rollout.NL0Vpu/`; it contains credentials and must not
be printed or committed. The clean release source is its `source/` worktree.
Temporary evidence is not a durable archive.
