# Source cutover requires paused and drained work

## Decision

Use one worker-only `FOOTBALL_PROVIDER`, initially `api-football`, to select
configuration, acquisition, source writers and schedules. It replaces the
undeployed `ESPN_RUNTIME_ENABLED` flag. This is a migration switch, not a
dual-source fallback platform. Changing it never transfers fixture authority.

ESPN mode neither parses unused paid settings nor constructs/probes the paid
client. Legacy ingestion/monitoring workflows and executors are not registered
there; even a reset with cached results cannot reach shared publication through
the native poller. The event/media,
retention, live-feed, browser and authentication paths stay shared. Retained
legacy source and payload types remain available for historical investigation;
source-specific work must drain before switching its executors.

Before any poller starts, read the database and Temporal prerequisites. Opposite
schedules must be absent or explicitly paused with no buffered actions. Follow
their running/recent workflow references to the latest execution, and inspect
paginated manual runs. Unknown/unavailable state fails closed. A missing activity
registration is not a substitute for draining an unfinished workflow.

The database rejects ESPN startup while legacy active fixtures lack a current
ESPN owner. They must finish or receive an explicit reviewed disposition.
API-Football startup rejects native fixture/authority history or canonical
identities without their original raw-ID mapping. Surviving parent identities
remain relevant after fixture deletion. Ordinary reviewed ESPN aliases of legacy
raw IDs alone are not new allocation. This prevents an unsafe automatic rollback
to a namespace whose future vendor IDs can collide with local allocation.

Install distinct native daily/fast/slow schedules **paused**. Installation is
not enablement. Preserve an existing operator's pause/cadence; reject incompatible
action, queue or input rather than overwriting it. Revalidate a concurrent
creation. Never auto-pause/delete the other source's schedules. Native slow
refresh retains independent Firefox orphan cleanup, including source failures.

## Limits and release boundary

These are read-only startup guards, not distributed exclusion against an old
binary, a racing manual start, or another operator. Stop/drain all old replicas
and exclude new source operations during cutover. Visibility is eventually
consistent; a successful query does not prove process absence.

Review every retained fixture mapping in the intended native import window
before ingestion. The startup check does not certify those crosswalks or permit
fuzzy matching. Consumer nullability, bounded live/restart acceptance, exact
migration/release approval and explicit schedule enablement remain. Both native
destructive permission caps stay false. This local implementation changes no
production source, schedule, credential or data.

The [source-cutover ledger](../operations/football-source-cutover.md) records the
implemented gates and ordered release responsibilities.
