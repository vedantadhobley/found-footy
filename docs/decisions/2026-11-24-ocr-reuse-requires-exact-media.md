# OCR reuse requires exact media identity

## Status

Accepted for FF-114 on November 24, 2026; implemented locally on November 25,
default off. Production migration, compatible application deployment and
new-operation enablement completed November 29; natural cache-hit acceptance
remains pending. The
[observation ledger](../vision-observations.md) owns the implementation and
release gates; the [live-media proposal](../design/proposals/live-media-discovery.md)
retains the separate acquisition and visibility proposals.

## Decision

Reuse generic OCR/vision observations only within an exact-media identity:

- Prefer the existing versioned encoded-media fingerprint, which ignores
  descriptive MP4 tags and mux ordering but retains encoded audio/video and
  playback timing. Raw whole-file MD5 remains the fallback when that identity
  is unavailable. Do not compare different fingerprint versions as equal.
- Also require the same exact ordered image inputs and effective vision
  contract. Exact media identity alone does not permit reusing another prompt,
  sampling configuration or model-contract revision.
- Never use a dHash match, graph path, partial overlap or quality replacement
  as authority to reuse OCR. Distinct media with identical sampled frames alone
  does not qualify either.

The draft previously keyed reuse on sampled inputs and effective contract
without a full-media identity gate. This decision narrows that proposal.

## Consequences

This changes no hashing or selection algorithm. MD5/media fingerprints retain
their exact-identity role; dHash still supplies perceptual match evidence.
Equivalent metadata-only files can share OCR, while a crop, trim, re-encode or
compilation needs its own model observations unless exact identity is proven.

Observations may be reused across events, but each event applies its own
expected clock and evaluation policy. Never reuse the final event verdict or
merge event assets/source support. Rejected-content observations may be reused
under these same constraints; infrastructure failures are not observations.

Tests must prove that matching dHashes or matching sampled images cannot
authorize reuse across distinct exact identities, and that exact media plus
changed sample inputs/contract also misses. Existing provenance, durable
ownership and recovery requirements remain. The
[fixed-12B decision](./2026-11-29-ocr-reuse-assumes-fixed-12b.md) now governs
revision handling: the initial release accepts a manual cache epoch;
automatic Control revision tracking is deferred.

## November 25 implementation

Use one PostgreSQL observation table, finite shared attempt reservations and
fenced leases. Pin the enabled/disabled policy on the workflow checklist and
the exact generation/context on pending candidates. Preserve schema bytes as
a string through JSONB. Existing Temporal queues and workflow timers handle
owners and joiners; Control still owns shared inference admission.

Terminal candidate writes release pending references atomically. Evidence v2
embeds the original observation and this event's separate evaluation; v1 stays
valid. Default-off and legacy histories retain `ValidateClip`. The original
activation requirement was Control-owned effective revision/invalidation;
the November 29 decision replaces that prerequisite with an explicitly fixed
12B/manual-epoch policy. A public API schema version is still not a model revision.
