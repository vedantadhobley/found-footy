# Separate Firefox session verification from search health

**FF-109 · accepted in source, not deployed.** This changes the scheduled
search in the [original maintenance decision](./2026-08-19-twitter-maintenance-uses-static-fallback.md).

Verifying the static session already persists any cookie changes. Searching
after every verification spends four extra searches a day at the default
cadence even when there is no match. Keep the six-hour verification and
the existing single attempt. Leave cookie ownership, write-on-change,
account stops and real discovery alone.

New empty workflow inputs check only the session. A caller must supply a
nonblank query to request the additional search check. The tradeoff is
that a quiet period no longer tests the search feed. Never infer that
search works from a successful login, verification or skipped schedule.
Use real search evidence or a separately authorized diagnostic instead.

The [maintenance contract](../orchestration/twitter-maintenance.md) covers
replay and rollout. No new schedule, account permission or migration.
