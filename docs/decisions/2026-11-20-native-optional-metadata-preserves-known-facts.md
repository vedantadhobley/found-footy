# Native optional metadata preserves known facts

**Date:** November 20, 2026. **State:** deployed in `c1794f5f`; natural country
lookups and the approved retained-data repair are verified. See the
[release and repair record](../operations/espn-resume-preparation-2026-11-20.md#metadata-data-repair).
Follows the [public metadata audit](../design/audits/espn-public-metadata-2026-11-20.md)
and extends the narrow write boundary in
[native fixture import](./2026-11-09-native-fixture-import-preserves-origin.md).

## Decision

The local [FF-113 extension](./2026-11-24-native-metadata-fills-ignore-reader-lifecycle.md)
supersedes the country-only/non-completed exception below with authorized
country/season-bound round blank-fill, including completed fixtures. It is not
yet deployed; the November 20 production record below remains historical.

Missing optional schedule data is not an instruction to erase an existing fact.
Both eligible existing-row schedule writers use the same merge before applying
the existing constructor/lifecycle rules. Known round, country, names, season,
scores, clock and shootout values survive omission. Explicit valid values,
including zero, still correct them. Added time belongs to its clock slot: it
does not survive a new base minute or an explicit half transition.

Initial creation remains strict. Identity, current-reference, observation-time,
played-history and reader-ownership gates remain in force. Ordinary score-derived
winners still clear on a tie. Exceptional outcomes retain a known winner on
same-outcome omission; a rejected status regression cannot revise that winner.
Accepted outcome changes and explicit winner corrections retain their normal
meaning.

Country is optional competition enrichment. The existing schedule client reads
the fixed core league resource only after verifying the fixture header's route
and source competition ID. It never follows a source-provided URL. Enrichment
has a two-second timeout and 64 KiB body limit. Failure cannot reject a healthy
fixture inventory; caller cancellation still cancels the operation.

One client-local cache holds at most 128 route/ID entries, including in-flight
lookups. Same-key calls share work; different competitions do not wait behind a
global network lock. Country and genuine absence cache for 24 hours; failed
lookups retry after one minute or a longer bounded Retry-After. This is per
worker, not a durable or global once-only guarantee. No new workflow, service,
shared cache or configuration is
needed. Bounded metrics distinguish absence from acquisition/decoding failure.
Unexpired failure cooldowns cannot be evicted under capacity pressure; when all
entries are in flight or cooling down, additional enrichment stays unknown.

ESPN does not supply country in every checked competition resource. Preserve
known prior values and otherwise return unknown; do not invent World/USA labels
or restore a paid-provider dependency. Matchweek research remains separate.

An independently verified country may also fill a blank on a protected
non-completed fixture. This exception changes country only. A current native
creation without an owner, or the exact currently selected source authority,
must authorize it; a reviewed legacy reference alone does not. It cannot
overwrite a known country, reopen history, renew a reader, alter scores/clocks,
or advance observation/recency timestamps. Ordinary newer staging projection can
still apply an explicit country correction.
Blank-fill does not compete with live fixture observation timestamps: country
belongs to the independently verified competition, not the match clock.

## Compatibility

Use existing fixture country/round columns, REST fields and notifications.
No migration, frontend cutover or event replay is required. Ingestion/slow
refresh already publishes affected fixture IDs, and country changes are
structural fixture updates. The native domain's optional `country` JSON field
is omitted when empty, preserving old delivery serialization. Raw live source
documents do not receive synthetic cached facts or extra HTTP dependencies.

The [import ledger](../football-fixture-import.md) and
[acquisition ledger](../espn.md) own the implementation and test boundaries.
Production deployment and any historical metadata repair require separate
approval.
