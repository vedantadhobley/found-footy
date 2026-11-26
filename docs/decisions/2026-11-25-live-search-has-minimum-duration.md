# Live search has a minimum duration, not a fifteen-minute cutoff

**Date:** November 25, 2026. **Status:** accepted product constraint;
implementation, numerical policy and production rollout remain pending under
[FF-114](../todo.md#ff-114--redesign-live-media-acquisition-processing-reuse-and-visibility).

## Decision

Fifteen minutes is the minimum intended live collection period, not a strict
publication-time cutoff or a required count of paid searches. The user welcomes
longer coverage if the source-native design can provide it with fewer searches.
The subsequent clarification limits that extension: do not schedule many more
searches after the minimum. Prefer a small, explicit late-check allowance over
an open-ended or adaptive long tail. Its exact settings remain proposed.

Preserve immediate discovery and processing. Choose cadence, overlap, maximum
duration and request bounds from cost/coverage evidence. Do not end an otherwise
healthy operation merely because minute fifteen or the fifteenth scan arrived.
Failures or exhausted safeguards must remain explicit incomplete outcomes;
this constraint does not authorize unbounded spend or promise provider recall.

## Rationale and consequences

The existing fifteen usable scans span more than fifteen wall-clock minutes.
The [retained-data review](../operations/twitter-acquisition-cost-2026-11-25.md#expanded-publication-time-check)
found later-created as well as later-discovered candidates. A hard fifteen-minute
cutoff would change product coverage rather than merely remove duplicate reads.

The [API-native proposal](../design/proposals/twitter-live-windows.md) owns the
candidate implementation. Its earlier strict-cutoff/sixteen-start-lifetime draft
is superseded by this minimum-duration constraint. The exact timing anchor and
extension policy still need review; no runtime or production setting changes here.
