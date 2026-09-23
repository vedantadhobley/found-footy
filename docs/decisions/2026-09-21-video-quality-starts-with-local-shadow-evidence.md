# Video quality starts with local post-placement shadow evidence

**Status:** Implemented locally; schema migration and production rollout are
not applied.

The later [additive graph-shadow decision](./2026-09-23-quality-graph-shadow-keeps-fallbacks.md)
replaces the receipt policy version before rollout. This anchored result
remains in each receipt as a comparison, not as the whole recommendation.

## Context

FF-081's retained-media replay qualified a narrow anchored replacement rule,
but rejected event-wide technical reordering. Disconnected clips can depict a
different action even when their encoded metadata looks better. The combined
clock/presentation model experiment also changed clock answers, added latency,
and failed its semantic controls. Neither result authorizes a public keeper
change or another inference call on the acceptance path.

The accepted local signals need native pixels that the fixed-interval dHash
stream does not preserve: persistent black padding and repeated-frame cadence.
Computing them during `HashVideo` would delay vision and publication for every
candidate.

## Decision

New Temporal histories start a separate quality-shadow activity only after a
new exact asset has committed. A required `event.update` is published before
the shadow activity is scheduled. Candidate processing and later placements
continue while it runs.

The activity downloads the retained Garage object and performs one bounded
native-frame pass at 320×180. One process-local admission slot serializes the
object download and native decode within each worker, so this diagnostic path
cannot fan out against that worker's shared ffmpeg capacity. It persists:

- nine-sample persistent-black-padding evidence;
- native presentation timestamps and bounded repeat-window evidence; and
- the conservative effective-cadence interpretation used by the reviewed
  replay.

Facts are immutable under `video-pixel-features-v2`. A changed measurement
algorithm must use a new version rather than overwrite evidence.

The activity then evaluates `anchored-technical-shadow-v1` against one
repeatable event selection snapshot. It preserves the current anchor order and
can propose a slot replacement only when the challenger:

- has its own accepted exact-asset evidence and at least one exact source;
- is not marked reclaimed and uses a compatible dHash version;
- has the same timestamp-verification category as the anchor;
- directly covers the anchor's complete measured section under the recorded
  matcher routes; and
- retains every technical dimension while being materially better under the
  reviewed partial order.

Ambiguity keeps the incumbent. A selected bridge must independently cover each
anchor; graph paths never create substitution authority. The first receipt for
one trigger asset, evidence version, and policy version is immutable, so an
activity retry cannot reinterpret later event state as the original decision.

The activity has no public selection writer. It does not modify assets,
supersession edges, shares, popularity, visibility, rank, NATS output, the
clock prompt, or the public API.

## Consequences

The public clip appears before this work starts. EventWorkflow still waits for
its outstanding shadow activities before marking the downstream checklist
complete, so a late final candidate can delay only the terminal phase. Shadow
failure is logged and does not roll back an accepted clip or fail the event.

Only newly retained exact variants receive evidence. Historical values remain
unknown until an explicit, separately reviewed backfill exists. Production
requires the ordered schema migration before the worker release. Any later
public quality policy needs a separate decision based on durable shadow
receipts; this decision does not approve either historical repairs or live
selection changes.
