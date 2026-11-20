# Native football incident reconciliation

**State:** implemented locally on `feat/espn-primary-provider`, November 15,
2026, and deployed at `cc977031` on November 20. The
[fixture owner](./orchestration/football-feed.md) calls this path; source schedules
are enabled and production acceptance is recorded in the
[current rollout](./operations/football-source-cutover.md).
This extends [source storage](./football-source-storage.md) and
[canonical storage](./football-canonical-storage.md); the
[decision](./decisions/2026-11-15-native-incidents-use-continuous-evidence.md)
records the accepted timing policy.

## Ordered evidence before workflow notifications

`PersistSourceDelivery` folds every accepted delivery into one bounded incident
episode per source occurrence, in the same transaction as the latest snapshot.
The owner can coalesce notifications without overlooking a withdrawal followed
by a return, or one scorer correction followed by another. A latest snapshot
alone cannot prove uninterrupted stability.

`source_occurrences.evidence` stores versioned normalized facts, the first local
candidate receipt, the current qualifying start, a separate destructive-policy
start, and the last evidence update. `accepted_incident` stores the facts
represented by the current canonical generation. Neither is a raw document or
packet journal. Each envelope is bounded to 16 KiB; an operation rejects more
than 4,096 retained occurrences for one match. Existing rows may have null facts;
reconciliation rejects a current generation whose accepted facts are missing
rather than inventing a historical backfill.

Evidence timestamps use database time, not a caller-supplied receipt or provider
clock. Claims and releases revoke unfinished timer credit. An expired lease
cannot be renewed by a late write, and evidence rolls back with its delivery if
the final fence fails.

## Continuous minute, not socket-message votes

The pure `football.AdvanceIncidentEvidence` reducer records episodes;
`PlanIncidentTransition` plans their canonical consequences. Default confirmation
and removal windows are sixty seconds. The repository accepts explicit positive
durations for tests or future application policy; no runtime configuration has
been added.

| Current evidence | Application consequence |
|---|---|
| Confirmed supported play with a team and usable actor name | Create a detected generation; search after sixty uninterrupted ready seconds. A player ID or clock is not required. |
| Confirmed supported play without a usable actor | Keep an unidentified detected event; do not warm/search or leave a permanent confirmation timer. |
| Provisional play or catching-up checkpoint | Retain candidate facts and first local receipt only; no canonical creation or timer credit. |
| Same actor proven by ID, ID enrichment, clock/assist/subtype edit | Refine the same UUID; do not restart an already triggered search. Ambiguous changed name-only attribution is not assumed to be enrichment. |
| Scorer, credited team, supported kind or scope correction | Keep the old generation during sixty qualified seconds, then atomically retire it and create a confirmed successor. |
| Explicit withdrawal, trusted complete omission, or known untracked reclassification | Distinct negative episodes; retire only after sixty qualified seconds. |
| Partial omission, lost attribution, unavailable source or continuity gap | Revoke pending credit; preserve retained facts and canonical history. |
| A play returns after terminal removal | Allocate a fresh UUID/generation; never revive removed media or workflow identity. |

A partial inventory can still prove a present confirmed play. It cannot prove
absence. Goal omission also requires a known same-snapshot score that does not
still require the omitted goal. Explicit withdrawal remains distinct from that
score-backed omission rule. Quiet valid source controls reuse the retained
snapshot; timers make no extra ESPN request.

First-seen means the first local receipt of the current candidate, including a
catching-up checkpoint. Recovery restarts the qualifying minute, not the tweet
cutoff. A genuine new attribution or return from a negative episode resets the
candidate cutoff. Canonical creation time remains separate.

## Atomic canonical transitions

`FootballSourceRepo.ReconcileSourceFixture` reads the current durable state; a
caller cannot supply an old snapshot or plan. It locks canonical identity,
fixture authority, occurrence and event rows in that order. Event row locks
serialize retirement with media placement. It requires a ready live session
and processing-active fixture, then rechecks database-time lease, session,
authority, delivery ordinal and normalized revision after blocking writes.

Confirmation commits the trigger latch, stable audit and pending discovery
checklist together. Native `debounce_count` remains zero. Correction also
commits old-event retirement, pending candidate/checklist closure, successor
generation, accepted facts and audit together. Actor IDs resolve or allocate
inside that transaction; missing IDs remain null. A rollback leaves no partial
generation or actor allocation.

The result returns current events, eligible warm-up work, pending discovery
work, removed generations needing cleanup, and the next qualified deadline.
Retries recover work from committed state, not from a new transition-receipt
table. Discovery/workflow IDs must remain deterministic. `PublicChanged` is an
edge diagnostic, not a durable notification obligation. The owner compares
current canonical structure/status with its last acknowledged publication and
recovers canonical membership during gaps, so a lost commit response cannot
lose an update. See the [fixture lifecycle](./football-fixture-lifecycle.md).

`Pending` describes qualified transition work, not fixture health. In particular,
an untrusted correction without timer credit is not a running deadline. It must
not be used alone as a completion predicate.

## Ownership and release gates

Destructive evidence defaults to disallowed. An application-supplied delivery
permission controls earned negative/replacement credit; reconciliation also
requires current server permission AND the stored permission AND trusted applied
native health policy. No provider field supplies that permission. The worker
uses the [native health boundary](./native-football-health.md); API-Football
health history is not reused as an ESPN baseline. `ESPN_MUTATIONS_ENABLED`
defaults off and requires health enforcement when enabled. Composition supplies
the same cap to ready reader delivery and current reconciliation; the SQL gates
still apply independently. The [permission decision](./decisions/2026-11-17-native-mutation-and-recovery-permissions-are-explicit.md)
does not shorten or bypass the qualified minute. The plain repository
constructor remains for explicit component callers, not application bypass.

Health is folded before ordered incident evidence and rechecked under the same
transaction at reconciliation. Partial inventories cannot prove omission but can
carry explicit withdrawals. Source-policy generation changes revoke unfinished
negative/replacement credit; positive confirmation and first-seen cutoffs survive
a policy-only reset. Source gaps still reset qualification continuity.

The legacy `ProviderMutationRepo` now rejects native-origin fixtures or current
ESPN-owned fixtures before reading cached mutation receipts. A reviewed mapping
alone does not transfer authority; an expired reader does not transfer it back.
Direct legacy fixture/event writers and health receipts now use the same
ownership fence before mutations and retry/no-op handling. Passive staging
selectors exclude native rows before HTTP, while public/history readers remain
source-independent. Provider-neutral downstream completion preserves native
removal state. These guards are deployed with the source-exclusive runtime.

Deployment and acceptance boundaries:

- The deployed owner/reader lane, claim bridge, acquisition holds and independent
  effects use reviewed onboarding. Natural live event/video and terminal
  acceptance remain distinct from successful runtime startup.
- Native status/results, guarded grace/completion, semantic policy and legacy
  ownership fences are deployed. Permission defaults off but production
  explicitly enables it with enforced health. Named warm-up has
  counter-independent browser ownership; retirement checks obligations without
  timer credit.
- Explicit treatment of later clock/name edits in immutable downstream workflow
  inputs; updating a database row does not update an already running search.
- Removed-return cutoff recovery is deployed: trusted negatives clear the
  ended positive-candidate cutoff, gaps preserve that nil state, and the next
  positive candidate starts a fresh cutoff. Diagnostic incident facts remain.
  Ordinary positive/provisional recovery keeps its cutoff. Real PostgreSQL
  regressions cover removal/reclaim/return and a fresh generation/full minute.
- Reviewed mappings, nullable consumer, source-exclusive startup and production
  migration/deployment are recorded in the current rollout. Old raw-ID source
  jobs remain paused; removing their retired code/credentials is separate work.

## Validation

Pure tests cover interruption/reset, hidden contradictions, quiet continuity,
provisional/checkpoint first-seen, unknown attribution and destructive holds.
Disposable PostgreSQL tests cover ordered evidence, lease-expiry rollback,
canonical lifecycle, concurrent retries, audit failure, event-row blocking,
recoverable checklist work and old-provider ownership rejection. Migration
tests cover a missing suffix, bounded JSON and retained event/media identity.
These tests use no live subscription or production mutation.
