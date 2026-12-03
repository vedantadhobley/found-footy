# Configurable elapsed-minute Twitter search schedule

**Date:** November 28, 2026. **Status:** implemented and verified; support deployed
in the [November 29 rollout](../../operations/twitter-cadence-support-rollout-2026-11-29.md)
as `e2ff7779`, then separately activated with `0,1,2,4,6,9,12,16,20` for new
natural operations. The code default remains empty and no schema changed.
Natural timing/cost/coverage acceptance remains pending. Track this slice under
[FF-114](../../todo.md#ff-114--redesign-live-media-acquisition-processing-reuse-and-visibility).
The [current collector ledger](../../twitter-api.md) owns deployed behavior;
the [incremental-range design](./twitter-live-windows.md) preserves its rationale.
The [December 3 follow-up](../../decisions/2026-12-03-guard-final-twitter-window.md)
supersedes only the full-period final lower bound for fresh guarded policies.

## Operator contract

The worker accepts one optional environment setting:

```dotenv
# Elapsed minutes after discovery activation; last entry is the full-period catch-up.
TWITTERAPI_IO_LIVE_SEARCH_MINUTES=0,1,2,4,6,9,12,16,20
```

These are absolute offsets, not intervals, match-clock minutes, kickoff times,
or counts of paid requests. Zero is the source operation's durable activation,
after event confirmation. The intervals in this example are 1, 1, 2, 2, 3, 3,
4 and 4 minutes. Each opportunity can require multiple paid pages.

- The first value is zero and starts the existing initial query immediately.
- Every interior value starts an ordinary recent-range query.
- The last value alone starts one full-period catch-up. Do not append another
  catch-up using the old collection-duration/delay formula.
- Keep the existing two-minute acquisition grace: this example stops new paid
  sends at minute 22. The last query's frozen upper bound remains minute 20.
  An already-owned response/receipt can settle afterward, and candidate
  processing drains independently; minute 22 is not a hard frontend deadline.
- Unset or empty preserves the existing fixed-cadence policy, including old
  recovery. It does not disable Twitter; the existing enable flags still do that.
- After this feature is deployed, edit the value and gracefully reload both
  workers to change future policy initialization. No image rebuild or API,
  browser, Control or frontend restart is needed for later cadence edits.
  This is startup configuration, not hot reload or mutation of running events.

Keep sixty-second overlap, original event floor, request/page/error ceilings,
shared account pacing and provider Retry-After unchanged. Query terms,
confirmation, candidate processing, support and public updates are out of scope.
The example also extends the final publication bound from minute 18 to 20;
those extra two minutes can add useful posts and cost. It is not merely the
same eighteen-minute inventory retrieved with fewer starts.

## Parsing and validation

Use the existing `caarlos0/env` loader, not a configuration DSL or new package.
Its pinned `v11.4.1` implementation supports typed slices and text unmarshalling,
but its built-in integer-slice path does not trim individual values. A small
config-owned minute-offset type implements `UnmarshalText` to split on commas,
trim surrounding spaces and parse whole nonnegative minutes with the standard
library. This supports both `0,1,2,4` and `0, 1, 2, 4` without changing global
integer parsing or unrelated settings.

Semantic guards:

- Two through twenty entries, including the initial and final opportunities.
  Twenty follows the existing SQL candidate ordinal limit; no migration is needed.
- First entry exactly zero; subsequent entries strictly increasing.
- Final offset at least fifteen minutes, at most thirty minutes as a finite
  configuration ceiling; it is a guard, not a required horizon.
- Reject empty tokens, trailing commas, duplicates, descending values, signs,
  fractions, nonnumeric input and overflow. Do not silently sort, deduplicate,
  repair or fall back on invalid nonempty input.
- Validate and convert before worker dependencies or paid acquisition start;
  retain binary ownership so API/ops processes do not parse this worker setting.

The public example is the candidate configuration, not an automatically enabled
new code default. No production environment edit is authorized by the local
implementation approval. The
[decision](../../decisions/2026-11-28-live-search-pins-minute-schedules.md) and
[collector ledger](../../twitter-api.md#configurable-cadence)
record the implementation and remaining release boundary.

## Frozen query geometry

All bounds continue to use inclusive lower/exclusive upper UTC Unix seconds.
Let `T` be durable activation and `F` the existing immutable event floor.
Interior window lower bounds use the **previous scheduled upper bound minus
overlap**, not the current upper minus a fixed cadence. Otherwise larger gaps
would silently skip publication intervals.

| Scheduled offset | Query range relative to T |
|---|---|
| 0 | Original event floor F through 0 |
| 1 | -1 through 1, clamped to F |
| 2 | 0 through 2, clamped to F |
| 4 | 1 through 4, clamped to F |
| 6 | 3 through 6, clamped to F |
| 9 | 5 through 9, clamped to F |
| 12 | 8 through 12, clamped to F |
| 16 | 11 through 16, clamped to F |
| 20, final | F through 20 |

Preserve existing rounding: do not round upper bounds into the future, and keep
the original fractional event-floor eligibility check after lower-bound flooring.
Each query/cursor chain remains frozen even if execution starts late. Use the
previous scheduled point, not the last successful query: missing acquisition
stays explicit instead of expanding every future query back across old work.

## Durable representation and compatibility

Extend the existing typed live policy with an optional `schedule_minutes` list
and an explicit retry cooldown for new scheduled policies. Preserve the current
fields and fixed-geometry interpretation when the list is absent. Keep the same
source protocol, page/receipt lifecycle and existing downstream JSONB; do not
add a table, workflow, service, queue or scheduler framework.

1. Pin the normalized list, overlap, grace, cooldown and existing request limits
   once through the existing `ResolveTwitterLivePolicy` transaction. Retain the
   explicit disabled/null decision. Current configuration cannot rewrite either.
2. `NewTwitterLiveSearch` constructs nine frozen windows for the example, with
   ordinal 9 as catch-up and deadline T+22m. `Validate` must regenerate exactly
   those windows from saved policy, independent of current process settings.
3. An old policy without a schedule must still regenerate its original seventeen
   windows and T+20m deadline. Do not replace `DefaultTwitterLivePolicy` semantics
   underneath retained JSON or infer a new schedule from current configuration.
4. Adding a slice makes policy non-comparable. Add one explicit policy equality
   helper and deep-copy helper; update the contract and both PostgreSQL pin/start
   comparisons. Clone the list when cloning state or transferring mutable views.
5. Search spacing and failure cooldown are different controls. Existing policies
   retain `Cadence` for historical geometry/retries; new schedules pin a one-minute
   retry cooldown separately. A four-minute gap cannot become a four-minute
   retry wait or change shared account admission.
6. Make legacy geometry fields zero/absent in new-mode policies, and reject
   contradictory mixed forms in the new validator. Old binaries ignore unknown
   JSON fields; valid-looking legacy fields could otherwise initialize the wrong
   schedule. A version label alone would not prevent that silent interpretation.
   This fail-closed guard does not make mixed-worker execution safe.

The EventWorkflow should keep the existing start/fetch/intake/ACK/timer command
sequence. A new Temporal marker is not expected if only recorded policy-driven
geometry changes; real replay tests must prove this, not merely mocked markers.
Replacement runs retain activation, queries, cursors, receipts, retry times,
owner/revision fences and spent budgets. Browser/v1/operator/missing-purpose
operations retain their recorded route and never upgrade automatically.

## Scheduler behavior that does not change

Keep fresh-head priority at acknowledged page boundaries, durable timers,
receipt processing before expiry, future-first-page budget reservation and
bounded continuation recovery. Retain current missed-tick behavior: skip older
unstarted opportunities rather than issue a burst after a process pause, and
report them as missed/unresolved. Exhausted final catch-up may stop acquisition
without claiming that every earlier range enumerated.

Keep the ten-page ordinary cap and cumulative 165-request/fifteen-unavailable
safeguards. Larger ranges may cap more often; measure this explicitly. The final
wide query uses remaining allowance, not a renewed budget. It can end unresolved
at the request/deadline cap. Do not promise that it repairs every earlier gap.

Targeted repair, capped-cursor revival and replacing the full catch-up are
separate policy changes, not prerequisites for configurable cadence. The user
retained the final wider search in the candidate schedule. Do not silently
bundle those changes or shorten overlap while implementing this slice.

## Source and test surface

| Surface | Implementation / proof |
|---|---|
| `internal/config/twitter_api.go`, `validation.go`, config tests | Parse/validate the worker-owned CSV; whitespace, empty/unset, invalid tokens, boundaries and unrelated-binary isolation. |
| `internal/app/worker/twitter_api.go`, composition tests | Build the typed scheduled policy only when configured and enabled; preserve existing nil/legacy selection. |
| `internal/contract/discovery/twitter_live*.go` and tests | Optional schedule, strict old/new validation, exact geometry, policy equality/cloning, independent retry cooldown, T+22m deadline. |
| `internal/infra/pg/twitter_live_state.go` and existing tests | Replace direct comparisons, retain pinning/CAS, old stored JSON and configuration-change/replacement recovery. |
| `internal/activity/discovery/twitter_live*.go` tests | Same one-page reservation/receipt/ACK path; no new sends after deadline, pending receipt and late completion still settle. |
| `internal/workflow/event_twitter_live*.go` tests | Same consumer/commands/timers, irregular opportunities, missed ticks, preempted partial pages, cancellation, candidate drain and caps. |
| Retained-history SDK replay | Browser/v1 fixtures plus a sanitized real 89-event fixed-cadence v2 prefix through first fetch scheduling. No full-operation replay is claimed. |
| `.env.example`, Twitter/deployment ledgers, decision log | Minute units, last-entry semantics, reload/pinning, safe activation and separate local versus production acceptance. |

No production Compose edit is required: worker already uses `env_file: .env`.
Do not edit a prod-loaded environment as part of implementation or planning.
Future configuration-only worker recreation still needs per-action approval.

## Verification and rollout

No provider test or paid search is needed to verify CSV, geometry and recovery.
Use focused unit/workflow/config tests, existing disposable-PG suites and SDK
replay before the scoped release gate. Test the exact proposed list and at least
one alternative so configurability is not hardcoded to this sequence. Include
schedule mutation rejection, deep-copy isolation, midnight/fractional seconds,
multiple overdue offsets, cursor preservation, final pagination and budget
exhaustion. Verification passed: short tests across contract/config/worker/
activity/workflow/PG packages; the focused real disposable-PG live-state/activity
suite; targeted race tests; vet; and a worker build. The browser, v1 API and
fixed-v2 history prefixes replay through the actual Temporal SDK. These are
offline compatibility proofs, not paid cost/recall or production acceptance.
Private test logs are under `/tmp/found-footy-cadence-tests.83LTPI/`.

Before emitting a scheduled policy, deploy compatible readers to **both workers**
with CSV unset and verify them. Only then separately approve the explicit CSV
and worker reload. An older worker must never handle a newly scheduled activity.
Rollback must retain schedule-aware readers until scheduled operations drain;
clearing the CSV affects only future policy initialization.

No SQL migration belongs to this slice. Root HEAD still contains the unrelated,
undeployed vision-observation migration; a migration-free release must use the
reviewed compatible source lineage or obtain separate approval for that schema
release. Reuse the prior scoped-release discipline instead of deploying HEAD
merely because this feature itself needs no migration.

Use natural operations to compare returned-item volume, repeat retrieval,
initial clip latency, later improvements, cap/unresolved outcomes and final
recovery contribution. Do not claim nine scheduled opportunities means nine
paid calls, or proportional savings/unchanged recall. The
[cohort evidence](../../operations/twitter-window-value-2026-11-27.md#november-28-newer-cohort-and-cadence-comparison)
remains the baseline, not a guarantee about the proposed cadence.
