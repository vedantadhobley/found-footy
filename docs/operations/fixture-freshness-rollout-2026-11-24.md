# Fixture freshness worker rollout — November 24, 2026

**State:** the approved worker-only release completed at 20:53:07 UTC with
explicit exit zero. Both workers run
`eaa142bd4edfc6791d9628249f0416c81868107b`, build time
`2026-11-24T20:51:34Z`. API remains on `942f2a21`.

## Scope and preparation

The effective source diff from the previous `44a17fde` worker contains only
FF-113 [metadata fills](../decisions/2026-11-24-native-metadata-fills-ignore-reader-lifecycle.md),
[fixture freshness](../decisions/2026-11-24-native-fixture-freshness-follows-published-inventory.md),
regression tests and documentation. It removes the hidden refresh horizon and
reuses acquired headers through one guarded schedule writer. No schema, public
contract, workflow implementation, source configuration or cadence changed.

Focused disposable-PostgreSQL race validation passed in 99.105 seconds, as did
the focused short race suites. The clean rollout job reran normal `check-short`,
built only the immutable worker image and passed the existing non-root scratch/
Docker-socket permission smoke. Neither provider searches nor inference calls
were synthesized for acceptance.

The scoped Compose override preserved the configured fleet image
`found-footy-prod-twitter:942f2a212361689ad7d20ef7aea992302f821349`.
Worker environment comparisons allowed only runtime `IMAGE_TAG` to change.
The private `.env` remained byte-identical. API, Twitter/VNC, both Postgres
services, Garage, Temporal and its UI retained their container IDs, start times
and restart counts. No broad application deployment, schedule trigger, replay,
historical repair or Git push was performed.

Private release/configuration evidence is under
`/tmp/found-footy-freshness-rollout.QtzbCg`; it includes credentials and must not
be printed or committed. Source and configuration were rechecked before
`up --no-deps --no-build --pull never --force-recreate --timeout 75 worker`.

## Discovery and reader recovery

Three API-based discovery workflows were running during preparation, with no
legacy event browser. Compatible histories and the existing graceful shutdown
permitted this reload without waiting for every EventWorkflow to close. An
interrupted activity can still retry; this is not an exactly-once provider-call
or zero-latency guarantee.

Both workers pass exact release/health checks with zero restarts and no startup
ERROR/FATAL emissions at the bounded check. All six live readers (`1649988`–
`1649993`) recovered to `ready`, valid leases and fresh 20:53 deliveries. Their
source bindings and authority epochs are unchanged; each session generation
advanced once. The targeted API returned the same 33 recent live/staged fixtures.

The three pre-existing discovery operations retained their workflow/run identity.
Events `c212c10b-f184-449f-a910-a02063f93a33` and
`882836ab-46a0-4c60-b559-651969e32704` completed after reload at 20:53:37 and
20:53:57 with `assets_surfaced`. Event
`c7db0172-04d8-4fd1-9ed3-70b77204bb23` continued acquiring candidates through
20:54:14. All three had zero pending candidates at 20:54 inspection; the last
workflow was still collecting. This proves actual recovery, not only process
liveness, but does not independently prove React delivery or clip authenticity.

## Natural freshness acceptance

The 20:52 pre-recreation snapshot had 27 staged fixtures; seventeen November 26
fixtures (`1650004`–`1650020`) still had blank rounds. They were outside the old
24-hour acquisition cutoff. No manual refresh was started.

The normal `football-schedule-refresh-scheduled-2026-11-24T21:00:00Z` run
(`b6199d9f-70b6-4736-8b3c-5d47c87e750a`) completed at 21:00:02. All 27 staged
fixtures have the new cycle's poll timestamp. All seventeen previously blank
rounds became `League Phase`; targeted REST returned the same seventeen fixture
IDs with both `round` and `round_label` equal to `League Phase`.
All 27 kickoffs and authority epochs are unchanged, and every staged reader
remains generation zero: metadata freshness did not start readers early.
No blank rounds remained among those staged fixtures at this bounded check.

## FF-113 closure

**Status:** `closed`, P2. Early source-state assignment previously prevented
rediscovery from retaining newer stage/kickoff data, while a separate 24-hour
slow-refresh cutoff hid farther-future metadata. At the original 18:38 review,
all 33 staged fixtures had source state and 24 blank rounds lay beyond that
cutoff. The [application review](../design/proposals/source-acquisition-refresh.md)
preserves the dated diagnosis. Shared guarded schedule writes, independent
metadata fills and horizon-free complete worklists are tested and deployed;
the natural 21:00 refresh supplies production acceptance. Existing event,
reader, identity, terminal-grace and public-update safeguards remain.

Completed-row metadata repair remains a separately reviewed operation. Genuine
domestic matchweek absence remains META-04; this release cannot invent a byline.
