# Source identity and reader ownership are separate

**Date:** November 7, 2026. **State:** local storage foundation implemented;
production migration and provider integration remain separately gated.

Keep canonical fixture numbers, event UUIDs and media references. Bind native
source match/play IDs explicitly; do not manufacture occurrence identity from
actor, team name, clock or array position. A native event is an application
generation of that occurrence, not a second generation-lifecycle table.

Persist one latest normalized source state per fixture under an immutable
authority assignment and a durable reader claim. Keep source ownership, reader
claim, reconnect continuity, delivery ordering and normalized revision separate.
Wire MIDs cannot order heartbeats/failures or fence a replaced worker.

Use compare-and-swap claims, short database-time leases and idempotent ordered
deliveries. Check fences before retry results. Retained ready flags never
override an expired lease. Store bounded versioned normalized observations,
not a raw document or an indefinite packet/reader-session archive.

The [storage ledger](../football-source-storage.md) records exact behavior and
remaining work. This foundation intentionally does not allocate canonical
team/player/competition identities, create native events, alter confirmation
policy or fence the existing provider writer. Those boundaries must be completed
before source integration; no production protection is claimed by unused tables.
