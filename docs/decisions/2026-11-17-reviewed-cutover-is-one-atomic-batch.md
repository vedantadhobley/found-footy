# Reviewed source cutover is one atomic batch

**Date:** November 17, 2026. **State:** implemented locally; not applied or
deployed to production.

## Decision

Use one database-only operator command to prepare a reviewed retained-fixture
crosswalk. Default to a consistent read-only preview. Apply the complete bounded
manifest in one transaction, not a loop of independently committed repository
calls. Reuse existing parent binding, fixture binding and never-played transfer
checks through transaction-local helpers.

The manifest names canonical IDs, oriented ESPN participants, competition,
kickoff, normalized source header, observation time, retained evidence hash and
expected authority epoch. No fuzzy matching or provider calls run in apply.
Parent registry rows must already exist; preparation cannot allocate identities,
change names/priorities or renumber historical fixture/event/media references.

Every noncompleted retained fixture and every completed fixture inside the
explicit import interval needs a reviewed entry. Bound one interval to fourteen
days, one manifest to 128 fixtures and input to 2 MiB. Extra reviewed historical
entries outside the interval are allowed. Omission or conflicting one-to-one
parent/source mappings blocks the whole batch rather than silently risking a
duplicate native fixture.

Completed fixtures receive identity bindings only. Transfer requires a legacy
NS/PST fixture without play, event/occurrence history or a live reader lease,
plus a source NS/PST header observed within fifteen minutes. The manifest's
explicit activation/unstarted windows drive the existing preparation policy:
due staging fixtures can activate and overdue never-played active fixtures can
return to staging. No reader or workflow starts, and no public update is sent.
The schedules must remain paused until the separate reviewed runtime cutover.

## Approval and retry boundary

Apply requires the exact normalized-manifest/database-state token, a stable
operation UUID and explicit mapping-review/writer-drain attestations. Take the
existing namespace, source-health and sorted fixture locks, then recompute the
plan. Changed state fails instead of silently replanning. Clock time affects
freshness/lease eligibility but is not itself hashed into every token.

Commit one global `football.cutover_applied` receipt in `event_log` beside all
bindings and ownership/lifecycle changes. The receipt has no invented fixture
anchor. A partial unique operation index and scope/operation constraint enforce
this boundary without a new table or column. Audit failure rolls back all
transactional changes. The same request/UUID returns the original receipt and a
separate current plan; it does not repeat preparation after play begins or clear
a newer acquisition/health hold. A different request with that UUID fails.

The evidence hash identifies operator-reviewed retained data. The command does
not authenticate that evidence, verify access to ESPN, inspect Temporal or
prove competing processes are stopped. External pause/drain and exclusion of
manual writers remain mandatory. This is preparation, not runtime selection,
schedule enablement, production authorization or a claim that legacy rollback
remains safe.

See the [operator runbook](../operations/football-source-cutover.md#reviewed-identity-and-never-played-preparation)
for input, dry-run/apply and rollout boundaries.
