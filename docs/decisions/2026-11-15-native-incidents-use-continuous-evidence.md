# Native incidents use continuous evidence

**Date:** 2026-11-15. **Status:** accepted for the local ESPN implementation;
production cutover remains separately gated.

## Decision

Preserve the deliberate minute before searching without translating socket
messages into poll votes. Confirm after sixty uninterrupted ready seconds with
usable source-confirmed attribution. Use sixty qualified seconds for removal
and semantic correction. Restart pending credit after relevant contradictions
or source gaps. Same-person identity enrichment and metadata edits retain the
UUID; semantic correction creates a new application generation only after its
window. A removed UUID never returns to service.

Fold ordered source deliveries into one bounded episode per occurrence before
workflow notifications can coalesce. Persist both current source evidence and
the facts accepted by the canonical generation. This prevents a withdrawal and
return between owner reads from inheriting an old confirmation start.

Use database time and current authority/session fences. Commit trigger,
discovery checklist, event generation, accepted facts and audit atomically.
Recover post-commit work from canonical/checklist state instead of adding a
second lifecycle or receipt system. Do not fabricate legacy debounce counters.

## Consequences

Compared with API-Football's gradual vote/decay behavior, an interruption now
restarts the full minute. Quiet healthy subscriptions can preserve continuity
without another football update or HTTP request. Unknown actors remain visible
but cannot launch a search. First local receipt remains distinct from confirmed
or created time, so recovery does not silently move the tweet cutoff forward.

Destructive permission is explicit and defaults off. Transport readiness alone
does not establish trustworthy absence. Goal omission needs complete inventory
and a coherent same-snapshot score. Native health policy, fixture completion,
reader ownership and external effect dispatch remain integration gates, not
features implied by this local transaction layer.

The [as-built reconciliation ledger](../football-reconciliation.md) defines the
transition table, schema bounds, validation and remaining runtime work. The
[runtime proposal](../design/proposals/espn-native-runtime.md) owns the larger
cutover plan.
