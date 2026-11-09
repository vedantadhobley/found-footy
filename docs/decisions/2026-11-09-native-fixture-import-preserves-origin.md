# Native fixture import preserves creation origin

**Date:** November 9, 2026. **State:** accepted and implemented locally; not
deployed. Extends [canonical identity storage](./2026-11-07-canonical-football-identity-and-clock.md)
under the [ESPN migration](../design/proposals/espn-primary-provider.md).

## Decision

Use explicit native membership and date inventories for discovery. Resolve
source match/team/competition references, never names or raw ESPN numbers, when
creating canonical fixtures. Existing fixture mappings must be reviewed before
import; discovery does not make an automatic legacy crosswalk.

Store immutable fixture creation origin separately from mutable reader
authority. Legacy backfill reads legacy-origin fixtures only. Without this
distinction, a later pass would falsely register allocated native numbers as
API-Football identities. A small column is sufficient; no second fixture table
or provider abstraction framework is needed.

An import transaction may create a fixture or refresh an unowned native staging
row from a newer observation. It validates oriented identity but does not update
legacy-origin, active, completed or reader-owned rows. Live reconciliation and
authority transfer remain separate commands. Fresh historical terminal imports
keep the direct-complete path.

A future postponed fixture stays staged until its kickoff is due. The old
`APIStatus.Live()` includes postponements because shared batch polling was cheap;
that does not justify activating a native per-fixture reader days early.

Competition priority is stored product metadata and is loaded by shared fixture
reads. Discovery must supply an explicit default for new unseeded competitions;
it cannot silently order them by their provider ID.

## Consequences

Native fixture creation is atomic and retry-idempotent by source match identity.
The noncycling sequence preserves old public numbers but cannot protect against
future concurrent raw vendor-ID creation. Keep the path unwired until legacy
creation retires or becomes source-aware. Production rollout requires separate
approval and the remaining reconciliation/consumer/cutover gates.

The [import ledger](../football-fixture-import.md) owns exact boundaries and
validation. No current production cadence, confirmation or source owner changes.
