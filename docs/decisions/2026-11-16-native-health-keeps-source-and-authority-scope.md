# Native health keeps source and authority scope

**Date:** November 16, 2026. **Status:** accepted locally, not deployed.

Use native match/occurrence facts rather than the legacy polling matcher.
Persist source policy in one source-keyed row and causal fixture evidence on
the current authority. Preserve original baselines through shadow writes and
reader replacement; a new authority starts a new fixture-health namespace.

Fold health before incident qualification in ordered delivery transactions.
Reuse database receipt time and ordinal/hash idempotency, not a packet journal.
Database-only assessments may detect elapsed staleness, but cannot manufacture
source samples or fixture/source recovery. Source correlation counts distinct
fixture/authority onsets; recovery needs three fresh whole-coverage assessments,
at least thirty seconds apart. It does not clear unresolved fixture causes.

Reuse existing thresholds and semantic modes. Keep partial-list absence unsafe
while preserving explicit native cancellation proof. Revoke old destructive
credit across policy-generation changes without resetting positive confirmation
or tweet cutoffs. Component-only APIs cannot bypass retained runtime health.

Fence obsolete direct writers and health receipts before effects/no-ops, not
only before fresh SQL. Scope legacy selectors before HTTP while retaining
all-source history reads and safe provider-neutral completion.

Keep native runtime default-off and destructive caps false pending reviewed
onboarding and live acceptance. Public NATS/presentation contracts are unchanged.
The [as-built health ledger](../native-football-health.md) records policy, bounds,
transaction order and remaining release gates.
