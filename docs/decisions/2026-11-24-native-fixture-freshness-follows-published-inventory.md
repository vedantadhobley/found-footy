# Native fixture freshness follows the published inventory

**Date:** November 24, 2026. **State:** deployed for FF-113 as `eaa142bd`;
[rollout and acceptance](../operations/fixture-freshness-rollout-2026-11-24.md).
Extends the [metadata decision](./2026-11-24-native-metadata-fills-ignore-reader-lifecycle.md)
and accepts the fixture-freshness slice of the
[application review](../design/proposals/source-acquisition-refresh.md).

## Decision

The existing fifteen-minute schedule coordinator refreshes every retained,
eligible upcoming/deferred native fixture, not only kickoffs within twenty-four
hours. It still uses exact stored source IDs, including postponed fixtures with
old kickoffs. It does not rescan completed history, populate a larger calendar,
discover a new fixture universe or change source schedules.

Keep four concurrent refresh branches and the existing per-request timeout and
bounded retry policy. Storage and activities share one 1,000-fixture worklist
limit. Storage reads one extra row and rejects overflow explicitly rather than
publishing a successful incomplete inventory. This is a request/work bound, not
a new date-visibility rule or a claim of unlimited upstream access.

Reuse already-acquired rediscovery headers through the same transaction-local
schedule writer as slow refresh. Early source authority does not itself mean
that a live reader owns the fixture projection. No new endpoint, workflow,
service, generic provider framework or persistent cache is needed.

## Guarded writes

Under the existing fixture lock, validate the exact current source reference and
oriented canonical team/competition mappings. Full schedule updates require:

- Native creation provenance or the exact current selected source authority.
- No completed fixture, event/source-occurrence history or affirmative prior
  play evidence, including scoreless live status and positive clock/score facts.
- No live reader lease, including a reader with no event yet.
- An observation newer than the last applied fixture poll and not older than
  the latest acquired header's `route_observed_at`.

A newer protected header can advance route freshness without changing the
schedule. An older retry cannot overwrite it after the lease expires. An equal
latest header that was never applied remains eligible; this is not permission
to repeat a schedule already applied at that timestamp. Existing independent
country/round blank-fill remains available even when schedule writes are gated.

Read prior played and lease state before persisting the incoming route/play
evidence. Otherwise the first resumed/live header would protect itself from its
own valid update. Route validation and its existing revocation behavior remain
independent responsibilities of the callers.

Schedule merges preserve canonical identity, creation provenance, competition
priority, known omitted facts and `last_activity_at`. A still-active fixture
keeps its activation timestamp. A future unplayed reschedule may return to
staging; a previously retained terminal fixture becomes active with terminal
observation, never directly completed. Fresh historical creation keeps its
existing direct-complete path.

Import does not acquire or manufacture a grace policy, assign authority or start
a reader. Existing post-commit owner assurance applies the configured activation
and six-hour unstarted rules; slow refresh retains its existing policy-aware
preparation. Source-health/fixture lock ordering is not inverted by the shared
writer. Continuous event confirmation and terminal settlement are unchanged.

Both paths return the affected binding even after a no-op retry. Existing
`fixture.update` publication and independent owner assurance can recover a lost
commit acknowledgement. No NATS subject or REST/consumer contract changes.

## Validation and operational boundary

Target regressions first reproduced discarded owned-fixture kickoff corrections,
the twenty-four-hour exclusion, the storage/activity inventory-limit mismatch
and stale-header retry ordering. Coverage includes leased/played history,
concurrent live commits, resumption, terminal grace, protected metadata and exact
inventory bounds using existing offline/disposable-PostgreSQL tests.
The final focused PostgreSQL race suite passed in 99.105 seconds. Offline short
race suites passed for domain, ingestion activities, workflows, PostgreSQL unit
tests, API and fixture presentation. Independent source review found no remaining
concrete correctness issue in this slice.

A read-only production count at 20:39:15 UTC on November 24 found 27 eligible
fixtures rather than the existing cutoff's ten: seventeen additional summaries
in a successful no-retry sweep, not an unbounded season scan. There were
no overdue candidates in that snapshot. Counts are dated evidence, not config.

No upstream probe, loaded configuration, schema, schedule or production data was
changed by implementation. The approved worker-only deployment is recorded above.
The next normal sweep can fill
available descriptions for included fixtures after release; completed-row repair
and genuinely absent domestic matchweeks remain separate concerns.
