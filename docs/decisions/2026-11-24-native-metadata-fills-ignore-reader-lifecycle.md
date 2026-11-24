# Native metadata blank fills do not depend on reader lifecycle

**Date:** November 24, 2026. **State:** deployed for FF-113 with the
[worker-only `eaa142bd` rollout](../operations/fixture-freshness-rollout-2026-11-24.md).
Extends the [optional-metadata decision](./2026-11-20-native-optional-metadata-preserves-known-facts.md)
and implements the first metadata slice of the
[acquisition review](../design/proposals/source-acquisition-refresh.md).

## Problem

Native onboarding assigns source authority before a future fixture needs a
reader. Rediscovery then treats that source-state row as protection against
general fixture updates. Slow refresh only acquires fixtures within its existing
24-hour horizon. Consequently ingestion can fetch an explicit stage and discard
it on an otherwise ordinary owned staging fixture.

The country-only exception already separates one descriptive fact from live
football state. Its completed-row exclusion also blocks independently verified
metadata after football tracking ends.

## Decision

One transaction-local, typed helper may fill blank country and round values
after the caller validates exact current source identity and oriented canonical
parents. It uses the existing fixture/row locks, not another service or writer.
It operates on staging, active and completed rows under either:

- Native ESPN creation provenance with no source-state owner; or
- The exact currently selected ESPN authority for that fixture and match.

A historical reference, reviewed legacy mapping alone, superseded authority or
different owned match does not authorize a fill. Completion freezes football
state, not missing descriptions. The helper cannot transfer source authority or
reopen a fixture.

Fill country and round independently. Empty/invalid input never clears a value;
the new bypass does not replace a conflicting known value. Round additionally
requires an explicit positive incoming season equal to the canonical season;
SQL rechecks that equality. Country remains competition-scoped as before.
Normal eligible full schedule/live merges retain their existing correction
rules. Protected known-value correction needs a separate freshness policy.

Update the locked in-memory fixture snapshot with both persisted values before
any later normal full-row write in the transaction. Otherwise that write could
restore the old blank. Report the existing `ImportUpdated` outcome on a fill;
retry with no remaining blank returns the ordinary no-op outcome.

The helper changes only the two descriptive columns and database-owned
`updated_at`. It does not write kickoff, status, scores, winners, clocks,
activation/completion/observation/recency times, incidents, candidates, shares,
source authorities, leases, continuity, recovery or health evidence.

## Existing caller responsibilities

Import and slow refresh still perform their independent, pre-existing source
route maintenance. A newer header can advance route observation/first-play
metadata; a verified changed route retains its existing revocation behavior.
The metadata helper does not invoke or authorize that operation. Do not claim
the entire import command is metadata-only or infer route eligibility from the
shared `ImportUpdated` result.

General importer ownership guards and slow-refresh eligibility remain intact.
This slice does not apply owned-fixture kickoff corrections through ingestion,
change the 24-hour acquisition horizon or adjust any schedule or reader cadence.
Those are the remaining FF-113/acquisition-policy follow-ups.
The subsequent [fixture-freshness decision](./2026-11-24-native-fixture-freshness-follows-published-inventory.md)
implements the owned-schedule and refresh-horizon follow-up; it does not
broaden this metadata-only helper's permissions.

Existing post-commit publication returns affected identities through
`fixture.update`, including no-op retry identities needed to recover a lost
commit response. No event is created or replayed, and public recency does not
advance. No new NATS subject, API field, configuration or schema is needed.

## Limits and rollout

This stores only verified facts in headers already acquired by the normal
workflow. It does not supply missing domestic matchweeks, invent stages, copy
another fixture's round or introduce a season fallback. Completed fixtures not
visited by an existing acquisition are not automatically rescanned.

The new regression first failed against the old code for an early-owned distant
round and a completed country fill. The focused real-Postgres race suite now
passes, including active/completed/current-source cases, independent fills,
season fences, repeat writes, concurrent live projection and existing fixture/
feed guards. Offline short race suites also pass for fixture presentation, API,
native ingestion activities and workflows. Tests use disposable databases and
no provider/model calls. The approved deployment is recorded above; existing-data
repair/publication remains a separate explicitly approved operation.
