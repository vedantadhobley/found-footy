# Canonical identity and clock precision survive the provider boundary

**Date:** November 7, 2026. **State:** implemented locally; no production
migration, provider cutover or confirmation-policy change.

Use typed canonical team/player/competition parents and source-reference tables.
Retain legacy numbers through explicit backfill/crosswalks; allocate new IDs
locally only after creation paths are source-aware or legacy creation retires.
A sequence cannot predict later raw vendor numbers. Fail on identity conflicts,
do not infer identity from names or silently retarget references.

Keep native occurrence/generation identity separate from player attribution.
Retain absent event minute and player ID as null. A usable player name does not
require an ID. Share one canonical clock validator between observations and
stored events; preserve period instead of deriving it from elapsed minute.
Convert unavailable minute to zero only at the existing discovery/vision input.

Native event creation requires a live source fence, pinned normalized revision,
confirmed tracked source play and resolved canonical references. Event,
generation pointer and audit commit together. Creation records zero confirmation
votes; it is not permission to launch discovery or reuse the legacy poll counter.
Keep legacy voting/matching explicitly legacy-only.

The [canonical storage ledger](../football-canonical-storage.md) records APIs,
tests and remaining runtime gates. The [consumer handoff](../design/proposals/espn-consumer-nullability.md)
owns nullable read-contract coordination. Native confirmation/correction and
fixture-completion policy remain explicit follow-up decisions, not accidental
behavior of a storage primitive.
