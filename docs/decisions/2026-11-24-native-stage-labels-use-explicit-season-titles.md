# Native stage labels use explicit season titles

**Date:** November 24, 2026. **State:** deployed to both workers at `44a17fde`;
live UCL stage verified in the [rollout receipt](../operations/espn-stage-label-rollout-2026-11-24.md).
Extends the [optional-metadata decision](./2026-11-20-native-optional-metadata-preserves-known-facts.md)
and the [round-label investigation](../espn.md#november-22-round-label-follow-up).

## Decision

The shared ESPN header decoder acquires an explicit stage from `season.name`
only when the title matches the validated header's positive season year and
exact league name. Accepted prefixes are `YYYY <league>, ` and consecutive
`YYYY-YY <league>, `. A nonempty suffix of at most 256 bytes becomes
`Match.Competition.Round`, preserving source wording.

This is the existing fixture-scoped summary/rich document, not a new metadata
request. Missing, malformed, padded, control-bearing, oversized or ambiguous
titles leave the round unknown without rejecting an otherwise valid match.
An additional comma is ambiguous. Wrong years, nonconsecutive ranges and league
aliases are not silently corrected. A retained AFCON title names a different
tournament year from its header season; this narrow parser deliberately omits
that stage rather than guessing which year convention applies.

Fresh primary-source checks corroborated the explicit labels:

- UCL event `401915300`: `2026-27 UEFA Champions League, League Phase`.
  Its exact core season-type resource also names `League Phase`.
- MLS event `401933731`: `2026 MLS, Eastern Conference Playoffs - Round One`.
  Its exact core season type supplies the same stage.
- EPL event `401878755`: `2026-27 English Premier League`, with no stage suffix
  or explicit matchweek in the checked summary/core resources.

Core season-type URL IDs and summary `season.type` values are different
identifiers, not matchweek numbers. Unscoped groups can name stale seasons.
Neither supplies fallback round data. Dates, games played and other fixtures
also cannot establish the missing matchweek. Do not rename `League Phase` to
`Swiss Stage` or add a paid-provider dependency.

## Compatibility and limits

Initial schedule decode, exact schedule refresh and rich live decode share the
same parser. Existing initial projection and eligible schedule/live merges
carry the acquired stage into the current round column. Sparse later documents
preserve a known value. Existing REST `league.round`, `round_label` and
`round_kind` carry the result; there is no new field, migration, network call,
service, configuration or consumer cutover.

This does not bypass protected/completed-row write rules. Existing fixtures
receive metadata only through an eligible normal refresh; a historical or
protected-row repair needs separately approved, verified writes. Deploying this
code alone does not repair all existing rows. Domestic matchweek acquisition
remains open under META-04 in the [issue register](../todo.md).

Offline regressions cover strict title parsing, rich/schedule/refresh decoding,
live omission preservation and snapshot/search/targeted API projection. No
provider or inference calls are required by these tests. The approved worker
rollout completed at 18:18:32 UTC; historical repair remains a separate approval.
