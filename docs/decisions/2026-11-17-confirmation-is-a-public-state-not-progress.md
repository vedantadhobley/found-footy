# Confirmation is a public state, not a progress counter

**Date:** November 17, 2026. **State:** accepted for the local provider cutover;
consumer compatibility and production enablement remain separately gated.

## Decision

Use the existing event `presentation_state` as the sole public lifecycle
authority. Render `confirming` without a poll fraction, percentage, browser
countdown or provider-specific branch. Do not add another state, progress DTO,
timestamp or NATS subject for the ESPN cutover.

The API retains numeric `debounce_count` as a deprecated legacy diagnostic for
wire compatibility. Native events truthfully keep zero votes; neither zero nor
three determines their presentation state or search permission. New consumers
need not retain or validate this field in their clean event model.

An actor's usable name is independent of its numeric identity. A name-only
player or assist remains an object with `id: null`; a missing actor remains
`null`. `minute: null` and an empty period preserve unknown precision. Team and
fixture identity are still required. Consumers render the returned state and
names rather than inferring lifecycle from those nullable fields.

## Rationale and consequences

The [continuous-evidence policy](./2026-11-15-native-incidents-use-continuous-evidence.md)
requires sixty uninterrupted eligible seconds, not sixty seconds since the
browser received an event. Source gaps or relevant contradictions can restart
unfinished credit. A client clock or a fabricated `N/3` would imply progress
that the source cannot currently establish.

The producer already derives state independently of counters and clip count.
The reviewed consumer already renders a generic confirmation indicator; it has
no three-step progress widget to remove. Its remaining incompatibilities are
numeric-only actor/minute types and validators, null-unsafe display/OG text,
and retained-target clock ordering. The
[consumer handoff](../design/proposals/espn-consumer-nullability.md) records
those concrete changes and acceptance cases.

This is a presentation-contract clarification, not a new confirmation policy.
It requires no migration, new endpoint, timer publication or inference call.
Deploy the backward-compatible null-safe consumer before releasing nullable
producer responses; source enablement is a separate later gate.
Fixture/event identity, score context, video visibility and existing
`fixture.status`, `fixture.update` and `event.update` responsibilities stay intact.
