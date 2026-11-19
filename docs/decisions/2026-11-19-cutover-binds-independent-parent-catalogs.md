# Cutover binds independent parent catalogs

**Date:** November 19, 2026. **State:** implemented locally; not applied or
deployed to production. Extends the [atomic batch decision](./2026-11-17-reviewed-cutover-is-one-atomic-batch.md).

## Decision

Require version-2 cutover manifests with explicit team and competition entries
independent of fixture membership. A retained fixture window cannot carry every
known parent: an absent ESPN reference makes later native import allocate a new
canonical identity, even when the old provider's identity already exists.
Do not add artificial fixtures, fuzzy name matching or a separate binding job.

Each parent entry pins its canonical ID, typed ESPN source ID, observation time
and retained evidence SHA-256. The operator does not authenticate that evidence.
Reject repeated canonical/source IDs, including identical repeated pairs; each
fixture must agree exactly with its declared parent mappings. Parent evidence
can be historical but not future-dated. Keep the fifteen-minute freshness rule
for never-played fixture transfers, where recent lifecycle facts matter.

Bound the complete atomic review to 512 teams, 128 competitions, 128 fixtures
and 2 MiB. The existing fourteen-day retained-window and complete outstanding
fixture inventory gates stay mandatory. Zero fixture entries are valid only
when that required inventory is empty. No parent-only bypass or partial-apply
mode is introduced. Missing canonical registry rows block preparation; this
operator never creates them or changes display names or competition priority.

## Snapshot, transaction and compatibility

Preview includes each declared catalog row and both directions of its source
reference, even for parents outside the fixture window. All enter the exact
approval token alongside the normalized manifest and existing fixture/health
state. Apply retains identity → health → sorted fixture locking, then locks
sorted team and competition catalog rows before recomputing the plan. The
identity namespace already serializes normal reference writers. External writer
pause/drain remains required; these locks do not replace it.

Bind each declared parent once, then bind fixtures and prepare eligible
never-played transfers. Commit them with one version-2 global receipt containing
separate team, competition and fixture summaries. Any failure rolls back the
whole operation. Same-request retries return that immutable receipt with a
separate current plan; changed evidence under the same operation UUID fails.

No new migration, public REST/NATS field or runtime setting is required. The
never-deployed version-1 operator format is rejected, not silently upgraded by
inferring parents from fixtures. Preserve its old manifests, tokens, rehearsal
results and prepared images as historical evidence; regenerate the reviewed
manifest and rebuild before apply. The complete real crosswalk still requires
evidence review and separate production approval.

Disposable PostgreSQL regressions cover extra-parent drift/conflicts, rollback,
retry and later unseen fixture import reusing known canonical parents without
new parent allocation. This is an implementation gate, not production canary
evidence or authorization to enable native ingestion.
