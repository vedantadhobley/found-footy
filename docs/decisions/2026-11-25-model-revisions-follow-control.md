# OCR reuse follows independently managed Control revisions

## Status

Accepted consumer requirement on November 25, 2026. The user confirmed that
Control may change the deployed 12B model independently of Found Footy.
The automatic wire contract and consumer integration are not implemented;
production reuse follows the later fixed-12B/manual-epoch decision instead.

**Superseded for initial activation on November 29:** the user selected a
[fixed 12B assumption and manual cache epoch](./2026-11-29-ocr-reuse-assumes-fixed-12b.md).
The automatic contract below remains deferred design, not a prerequisite for
that explicitly limited release.

## Decision

Do not require coordinated Found Footy deployment, manual revision bumps or
application-wide draining as a condition for Control to change its model.
Control owns effective inference revisions; Found Footy must discover and
verify them through an agreed authoritative contract.

- New reuse decisions must detect the applicable revision, not rely forever
  on the model name or a value read at worker startup.
- Bind real inference to its expected/served revision, including when the model
  changes during admission or dispatch. Never commit new-model observations
  under an old-model key.
- Separate revisions in the exact-input key. Existing observations retain their
  original provenance; a model change does not rewrite history or transfer
  verdicts between events.
- Define old pending work explicitly: finish on its original revision if that
  revision remains available, or receive an explicit revision-change outcome.
  Do not silently relabel a bound observation. Candidate recovery must not reset
  paid discovery state or stop unrelated events.

An immutable owner-issued serving identity may satisfy these guarantees instead
of an additional revision field. Control owns the representation and transition
protocol; no field name or new endpoint is prescribed here.

## Consequences and ownership

The existing manual `VISION_REUSE_MODEL_REVISION` guard is insufficient for this
operating model. Coordinated manual invalidation is no longer an activation
option. The isolated one-call acceptance proves reuse mechanics, not automatic
revision safety.

The [Control handoff](../design/audits/control-ocr-observation-revision-handoff-2026-11-25.md)
now asks for automatic discovery and actual-request binding. Control must record
the producer decision in its owning repository; this record defines only the
Found Footy requirement, not a hidden cross-project standard.
The [observation ledger](../vision-observations.md) retains implementation,
acceptance evidence and separate production approval gates.
