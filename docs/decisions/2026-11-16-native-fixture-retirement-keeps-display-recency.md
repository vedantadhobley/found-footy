# Native fixture retirement keeps final-whistle display recency

**Date:** November 16, 2026. **Status:** accepted for the local default-off ESPN
runtime; not production deployment or destructive-enforcement approval.

## Decision

Reuse canonical fixture status/results and the existing one-hour terminal grace.
Represent explicit final-result stage independently of an optional source clock.
Persist the current ordered terminal episode in one nullable source-state field.
Use database receipt time; fold every ready delivery so hidden resumption cannot
be erased by a later final snapshot. Gaps preserve the episode without granting
readiness. Keep canonical accepted final-whistle recency separate from retirement
evidence and the later processing-completion timestamp.

Commit active projection, native event changes, terminal assessment, completion
and audit under one final source fence. Completion requires source eligibility,
current/stored destructive permission, elapsed grace and no outstanding native
or downstream obligation. Timer `Pending` alone is insufficient. Do not restore
fixture vote counters or make score parity a permanent gate.

Preserve the public update contract. Compare canonical structural state and
status against the exact last acknowledged publication; publish dirty IDs for
structure and inline status for same-group clock/pause changes. Uncertain sends
recover through a full invalidation. No public sort key or new outbox is needed.

A trusted negative ends the old incident's positive-candidate cutoff while
retaining diagnostic facts. A genuine return starts a new cutoff/UUID; ordinary
recovery preserves a still-live candidate cutoff. This closes the removed-return
edge without a new history table.

## Rationale and limits

The owner can miss intermediate packets; persistence cannot. A single extra
timestamp captures the required fixture episode without storing every packet.
Retirement and frontend recency answer different questions. Coupling them would
reorder a match on recovery or grace expiry. Explicit final stage prevents a
missing period from turning an AET/PEN result into regulation full time.

Native semantic health and legacy-writer isolation remain separate release
gates. The worker still supplies false destructive permission. See the
[as-built lifecycle](../football-fixture-lifecycle.md) and
[native incident decision](./2026-11-15-native-incidents-use-continuous-evidence.md).
