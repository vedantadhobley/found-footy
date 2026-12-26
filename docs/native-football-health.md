# Native football health and source isolation

**State:** implemented locally on `feat/espn-primary-provider`, November 16,
2026, and deployed at `cc977031` on November 20. The
[fixture owner](./orchestration/football-feed.md) uses the health-aware repository.
Production selects enforced health and native mutation permission with native
source schedules enabled. See the
[current rollout](./operations/football-source-cutover.md). Native permission
defaults off; trusted health cannot enable a false cap. The
[explicit-permission decision](./decisions/2026-11-17-native-mutation-and-recovery-permissions-are-explicit.md)
requires enforced health before a configured cap can be enabled.

## Scope and permission

`footballhealth` consumes native matches and stable occurrence IDs, not legacy
natural keys, player matching, vote counts or compatibility status ordering.
Acquisition readiness, authority/session identity and live leases remain
unconditional in every mode. Existing `PROVIDER_INTEGRITY_MODE` selects shadow
or enforce: shadow records semantic recommendations; enforce applies them.
Neither enables the separate default-off `ESPN_MUTATIONS_ENABLED` cap. Native
worker configuration rejects that cap together with shadow mode, rather than
treating advisory warnings as protection against destructive writes. Both
delivery and reconciliation consume the same resolved permission; catching-up
or unavailable delivery never earns destructive credit.

`rejected` performs no fresh canonical mutation, but committed discovery,
cleanup and publication remain recoverable. `positive_only` admits additions
and forward fixture facts, and fills missing event metadata without overwriting
accepted facts. Actor enrichment cannot create hybrid identifiers/names.

## Persistence and transactions

- `football_source_health`: one source-keyed policy/generation, assessment time
  and bounded versioned correlation/recovery evidence.
- `fixture_source_state.health_evidence`: one authority envelope with original
  cause baselines, source generation, ordered delivery time and
  separate ready-document receipt time.

Envelopes are limited to 256 KiB; pure state also bounds causes, plays, coverage
and probes. Unknown versions, malformed state and exceeded limits fail closed.
Migration seeds no historical trust or receipt time. Claims preserve causes;
new authority resets them. API-Football health is never copied into these rows.

`NewFootballSourceRepoWithHealth` is the application boundary. Component-only
claims/deliveries/reconciliation reject retained runtime health. Isolated
`CreateSourceEvent` cannot bypass it; runtime creation uses reconciliation.

Delivery locks source policy before fixture state and folds health before
incident evidence. Existing ordinal/hash receipts provide idempotency; there is
no packet journal. The original delivery hash is unchanged by applied policy.
Health and incident evidence roll back together on the final fence. Canonical
reconciliation locks identity → source policy → fixture → occurrence/event.
No lock encloses HTTP, Temporal, NATS or Garage work.

## Detection and legitimate corrections

Native causes distinguish unavailable acquisition, missing stable plays,
ordinary/shootout score rollback, phase/terminal rollback, material clock rollback
and stalled clocks. Original baselines survive later shadow writes or removal.
The existing thresholds remain: three-minute interior stalls, ten-minute
period-boundary warnings, ninety-second continuity gaps, and material rollback
greater than two minutes. Unknown clocks/actors are not failures; unknown breaks
do not establish extra-time progress. Repeated metadata or rollback/return
oscillation cannot advance a clock high-water mark.

Explicit withdrawal/reclassification is correction evidence, not itself an
outage. One recent same-period goal omission keeps the existing VAR allowance
only with coherent same-snapshot score/inventory proof. Cancellation proof
survives an omitted marker until canonical retirement; positive return ends it.
Ordinary-goal proof cannot explain shootout rollback. Partial inventory cannot
prove omission, but may contain a valid explicit withdrawal.

[Pending-goal withdrawal evidence](./decisions/2026-12-26-pending-goal-withdrawals.md)
also covers a goal accepted before discovery when ESPN explicitly withdraws
that same play without contradicting its team. A missing pending goal alone
is neither a cancellation nor a lost stable play.

## Recovery requires source evidence

Fixture clock recovery needs two real advances or a supported forward phase
with later compatible samples, spaced at least thirty seconds. Assessment-only
database ticks may detect staleness but cannot advance recovery counters.
Integrity causes need restored baseline facts or supported correction, not time
alone or a later canonical change.

At most once per thirty seconds, the existing owner safety path assesses all
current active ESPN authorities, including outages. There is no new workflow,
service or ESPN request. Other packets reuse source policy without rereading
every peer. Queued, expired and unobserved readers remain missing coverage.

Two distinct fixture/authority integrity onsets within two minutes can restrict
the source; stalls remain fixture-local. The [December 17 release](./decisions/2026-12-17-espn-recovery-uses-live-evidence.md)
requires three rounds of at least two independent, complete, cause-free
playing documents. New conflicts or unavailable nonterminal peers reset probes,
except for independently stranded clocks as defined in that decision. Terminal
readers remain in diagnostics. Heartbeats and DB ticks cannot vote.

Source and fixture recovery are intentionally independent: affected fixtures
remain restricted by unresolved causes after the source recovers. Source-policy
generation changes revoke old destructive credit even when a fixture missed
both opening and recovery. Positive confirmation and tweet cutoffs survive.

## Legacy isolation and release boundary

Legacy direct writes and receipts check persisted provenance/current authority
before mutations, cached votes/effects and transition no-ops. Legacy health
locks provider → sorted fixtures before fresh/cached receipts and failed-attempt
writes. Mixed-source polls fail atomically instead of changing immutable poll
coverage. Mapping alone is not ownership; reader expiry restores no old rights.
Legacy selectors exclude native fixtures before HTTP; generic history remains
all-source. Provider-neutral completion cannot change native removal or undo
recorded completion.

Same-authority acquisition refusal now has an explicit audited
[operator recovery path](./operations/football-source-cutover.md#reviewed-access-refusal-recovery).
It resets acquisition eligibility and unfinished credit, not source/fixture
health. Otherwise unresolvable semantic causes still require a reviewed
resolution; access recovery is not a generic "trust this fixture" override.

Reviewed mappings/authority, producer/consumer release prerequisites and explicit
native mutation permission are recorded in the deployed
[source cutover](./operations/football-source-cutover.md). Do not treat an old
local-only checkpoint as current rollout status or infer every browser's reload
from server health. Natural contradiction/recovery, admission and terminal-reader
acceptance remain separate from deployment. This health boundary adds no new
public NATS subject and does not authorize arbitrary credential or source changes.
