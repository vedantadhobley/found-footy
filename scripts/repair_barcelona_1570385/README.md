# Barcelona 1570385 — stalled-feed repair

One reviewed production operation, authorized September 17, 2026. This is not
a general importer, migration, new provider, or change to live event debounce.
Never point the dev `trigger_discovery` program at production.

## Verified facts and scope

[Barcelona's match centre](https://www.fcbarcelona.es/es/partidos/138333/fc-barcelona-racing-de-santander-la-liga-2026-2027)
and [LaLiga's match record](https://www.laliga.com/en-US/match/temporada-2026-2027-laliga-ea-sports-fc-barcelona-r-racing-club-6)
confirm FT 7–2, Raphinha penalty 67′, Gabriel Jesus 79′ (Yamal assist),
and Yamal 89′ (Adeyemi assist). At 04:21 UTC the provider's fixture and event
endpoints still stopped at 65′, 4–2. Existing goals and the penalty miss match
the independent records. Gabriel Jesus's provider ID 643 is also present on
his existing Barcelona event; IDs for the other players already exist here.

`--prepare` changes only this fixture, adds three fixed-identity events and
their pending discovery registrations, and commits one before/after operator
audit. It retains all existing events, candidates, assets, shares, and provider
health evidence. Advisory/row locks follow the live mutation boundary. Stale
active plans cannot reconcile a completed fixture. Conflicting score, kickoff,
event inventory, unsettled debounce, or pending work rejects the transaction.

The manually corroborated goals start confirmed at counter 3; no fake provider
votes are recorded. `first_seen_at` and terminal observation record repair time,
not an invented goal/final-whistle wall clock. The frontend therefore receives
the repair as new activity. Final display is FT/90 with no invented extra value.
The completed processing state stops provider polling but does not prevent
independent event workflows from processing clips or publishing `event.update`.

`--recover` publishes the fixture invalidation, provisions one normal scoped
Firefox instance, waits for readiness, starts the deterministic `EventWorkflow`,
and waits for successful Temporal plus durable completion before the next goal.
Normal 15-usable-search policy, downloads, hashing, vision, selection, ranking,
publication, and browser cleanup remain in the deployed worker. A failure stops
the runner; rerun rejoins active or failed-only restartable workflow IDs without
resetting durable attempts. It never force-closes unfinished checklist rows.

Search windows are explicitly seeded at the known match kickoff (19:30 UTC),
not repair time minus three minutes. No X query operator or global config is
changed. This increases historical coverage but cannot guarantee results beyond
the existing scroll cap, delayed indexing or upstream search availability.

## Limits and verification

Do not re-ingest this historical fixture while the provider is still stale:
ingestion can overwrite provider fields even on completed rows in shadow mode.
The normal daily date window starts today and does not revisit yesterday.
No permanent provider override or circuit-breaker recovery is claimed. The
stalled incident remains evidence; a manual repair is not provider recovery.

Run the SQL regressions only against a disposable PostgreSQL database named
`ff_barca_rehearsal`, via `BARCA_TEST_PG_DSN`. They cover guarded application,
unchanged pre-existing rows, fixed-window initialization, honest timestamps,
retry no-op, missing authorization and conflicting-state rollback. Build/run
with the pinned Docker toolchain and explicit resource caps.

The external runner requires the reviewed production fleet image/network and
worker connection settings. Run with a named, capped one-shot Docker container;
never print credentials. Inspect `BARCELONA_REPAIR_COMMITTED`, then per-event
`RECOVERY_STARTED`/`RECOVERY_VERIFIED`, and final `BARCELONA_RECOVERY_SUCCESS`.
Success means pipeline completion, not a promise that every goal has a video.
Verify REST scores/events and NATS delivery independently after applying.

## Applied operation — September 17

The guarded transaction committed at **04:44:09.200051 UTC** under operation
`ff075-barcelona-1570385-20260917`. The fixture is completed/FT, 7–2, with
`terminal_observed_at` and `completed_at` equal to that confirmation time.
All eight pre-existing event rows were verified unchanged against the audit
snapshot. `last_polled_at` remained 04:44:00.028372 UTC after retirement.

| Goal | Added event ID |
|---|---|
| Raphinha 67′ penalty | `b71a0693-065c-431f-b31e-4290aefc9531` |
| Gabriel Jesus 79′ | `96a507f2-ad12-48cb-bac4-044e63a6ef38` |
| Lamine Yamal 89′ | `c1499da3-81a4-4c9b-9a8d-72ca551d3bce` |

The named runner `found-footy-barcelona-recovery-20260917` published
`fixture.update` and started Raphinha's normal workflow, run
`b3cc579b-d79c-486c-9e7b-89c44676f9e4`. At the 04:48 UTC checkpoint it had
completed four usable searches, with no unavailable attempts and 15 rejected
candidates. No recovered clip was available yet. Jesus and Yamal remained
queued at zero attempts. The REST projection includes all three new goals;
its `searching` phase includes queued discovery registrations and does not
mean all three browsers are searching concurrently. Browser receipt of the
fixture invalidation was not independently observed.

The runner remains detached and advances only after each workflow and durable
checklist complete with zero pending candidates. Inspect its logs for the
explicit final success/failure marker; this checkpoint is **not** a claim that
all three recoveries finished. A historical cutoff does not bypass the normal
scroll cap: observed searches already hit `max_scrolls`, so they need not reach
the original goal tweets.

Disposable-database regression tests, scoped `go vet`, build, and pinned lint
passed. The reviewed runner binary was
`/tmp/ff-barca-repair-build.aTvzYguY/repair-barcelona`, SHA-256
`9684c60b4568a005ca4c2b3bb84e208c632cad7ebec3467e901ffed6efc9f1cf`.
Production workers stayed on `abfea7a`; no application rebuild, schema migration,
or circuit-breaker enforcement change accompanied this operation.

Cleanup pending: the disposable `ff-barca-repair-test-20260917` container remains
running because the approval reviewer requires explicit user approval to remove
it. Inspection confirms `network=none`, no mounts, and only tmpfs rehearsal data
(`ff_barca_rehearsal`); it is not a production database. Removal would discard
only those temporary test rows. Do not remove the separate recovery runner while
it is coordinating the sequential workflows.
