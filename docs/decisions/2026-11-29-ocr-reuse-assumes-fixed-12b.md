# OCR reuse assumes a fixed 12B deployment

## Status

Accepted November 29, 2026. The user deferred automatic Control model-revision
tracking and selected the existing `gemma-4-12b` deployment for the first reuse
release. This supersedes the immediate activation requirement in the
[November 25 decision](./2026-11-25-model-revisions-follow-control.md), not its
deferred design for independently changing models.

## Decision

Use the existing manual `VISION_REUSE_MODEL_REVISION` as a local cache epoch,
such as `gemma-4-12b-fixed-v1`. It is not proof of Control's weights or runtime.
No new Control endpoint, request fence, model scheduler or service is required
for this release. Automatic revision discovery and request binding remain
backlogged under FF-114.

- Keep the constructed client's real model ID in the exact-input key and pin
  production requests to `gemma-4-12b`. A sampled November 29 production check
  confirmed both workers' configuration and successful responses use that ID.
- Preserve exact full-media identity, ordered image inputs, prompt/schema,
  sampling and explicit request controls. Never reuse on dHash alone.
- Keep observations and per-event verdicts separate, including rejected clips.
- Retain the four-hour reuse lifetime and finite shared attempt/ownership rules.
  The lifetime limits retention; it does not detect or prove a model change.

## Operational limitation

A same-name change to model weights, vision assets, runtime or effective defaults
is not detected automatically. Cached observations are not necessarily wrong,
but they can continue reflecting the previous configuration. The user accepts
this limitation while the model is held fixed.

Before a planned inference-affecting change, drain affected pending observation
work and change the cache epoch on both workers before admitting reuse against
the changed deployment. Old bound generations remain immutable. Disabling new
reuse alone does not invalidate already-pinned work. Do not delete observations
or rewrite their provenance to make a transition appear complete.

Automatic detection and queued-request revision guarantees belong to the
deferred [Control handoff](../design/audits/control-ocr-observation-revision-handoff-2026-11-25.md).
The [observation ledger](../vision-observations.md) records the separately
approved production migration, compatible API/worker deployment and activation.
This decision alone authorizes no production change; future mutations still
need their own approval.
