# ESPN retained-fixture cutover review — November 18, 2026

**Disposition:** refreshed mapping proposal and isolated operator rehearsal.
No production mutation, source selection, schedule pause, worker stop or release
occurred. Application source is `b895cdbc`; production remains on `4a45e2a` and
API-Football. The [cutover runbook](../../operations/football-source-cutover.md)
owns the separate approvals. All times below are UTC.

## Current retained inventory

A read-only MVCC snapshot at 21:42:13 contains every noncompleted fixture and
completed fixtures with kickoff in `[2026-11-17, 2026-11-23)`: 64 fixtures,
comprising 26 completed and 38 staged. None is active. All selected downstream
checklists are settled. The sole unfinished row outside this scope is the
previously identified August 15 discovery smoke record, not current work; this
review did not repair it.

All 128 distinct canonical participants resolve one-to-one through the retained
November 5 inventory and November 17 header proposals. No canonical-to-source or
source-to-canonical team conflict was found. Membership seed league IDs were
not used as proof of fixture competition. The eleven actual competitions cover
the five major European leagues, Turkey, MLS, friendlies, UEFA Nations League,
African qualification and CONCACAF Nations League.

## Fresh source validation

Six date-wide boards, November 16–21, produced exactly one oriented candidate
for every fixture, with identical kickoff. Adjacent source dates were required
for Canada–Guatemala and the two early-UTC MLS fixtures; the existing acquisition
adapter already accounts for that boundary. This is not a new matching rule.

The reused finite reviewer then called the application's actual
`ScheduleClient.Refresh` once per selected ID. All 64 headers agreed with the
board participants, competition and canonical kickoff. Finished source headers
correspond to all 26 completed fixtures; the 38 staged fixtures remain scheduled.
The review also checked the expected competition ID and verified route for each
canonical competition.

Seven participants previously had membership-name evidence rather than a
retained match header: Newcastle, Brest, Deportivo, Gençlerbirliği, New England,
Portland and Inter Miami. Their fresh oriented headers corroborated the retained
ID proposals. No fuzzy binding, side swap or provider-season equality was used.
These are reviewed proposals, not approved production assignments.

Header acquisition ran from 21:48:54 to 21:49:02. The finite review made 70 HTTP
GETs: six boards and 64 summaries. The summaries total 15,824,210 bytes. Requests
were serial, capped at fifteen seconds and 10 MiB, with redirects refused and
acquisition errors stopping the review. No access or rate-limit failure occurred.
The private reviewer only generalized the earlier thirty-fixture scope to a
maximum of 128; production application code was not changed.

A network-disabled replay validated all 64 retained responses with zero GETs
and identical normalized fixture projections. Recorded summary hashes were
recomputed against their files and matched.

## Operator rehearsal

A disposable PostgreSQL container used the full current schema/migration ledger
and only the 64 exported fixture projections. It had no network, production
dotenv, credentials, volumes, Temporal or media connection. Its 512 MiB memory
cap, explicit PostgreSQL memory settings and process/CPU bounds applied.
The copied fixtures were registered through the existing legacy identity
backfill, not new identity allocation.

The real `prepare-football-cutover` command accepted the complete manifest:

- 26 `bind_completed` entries retain their ownership and historical identity.
- 38 `transfer_unplayed` entries require zero event history, fresh scheduled
  headers, the existing orientation and expected epoch zero.
- Apply committed 64 fixture, 128 team and eleven competition references,
  38 authority rows and one global receipt. No reader was claimed.
- Canonical fixture rows and all canonical allocator values remained unchanged.
- Retrying the same operation returned `already_applied`, the identical receipt
  and current state without repeating writes.

The temporary database was removed. This rehearsal validates the real manifest
and operator on a fixture projection; it is **not** a full production backup
restore, an old-schema migration rehearsal with production event/media history,
a live incident canary or runtime/source enablement. Earlier integration tests
cover migration suffixes and transaction rollback separately.

## Production prerequisites and remaining actions

Read-only checks at 21:57 found no active fixture, running workflow at the
visibility snapshot, invalid fixture/event/alias/cache identity or invalid
legacy clock. The next staged kickoff is November 20 at 00:30. Production has
not acquired native storage; ten ordered migrations remain after its September
28 ledger. All four application containers retain their October 30 release and
startup identities, with zero restarts.

Normal legacy polling continued during this review. The follow-up snapshot has
the same football facts, but all 38 staged rows received new `last_polled_at`
and `updated_at` timestamps from the fifteen-minute poll. A rehearsal token is
not a production token or approval. Pause/drain and exclude legacy writers,
refresh transfer headers, and generate the actual production preview only after
the separately approved migration and drain steps. Fifteen-minute header
freshness still applies; do not blindly apply this retained manifest later.

The next proposed production action is to pause `ingest-scheduled-daily`,
`active-poll-scheduled` and `staging-poll-scheduled`, leaving
`twitter-maintenance-scheduled` unchanged. Pausing is not yet approved or done.
Worker drain/stop, migration, mapping apply, coherent release, old-client bundle
handling and source/mutation/schedule enablement retain their separate gates.
No credential or subscription was removed.

## Retained evidence

Private evidence is stored at
`data/found-footy/provider-cutover-review-2026-11-18/`, owner-only. It contains
the two read-only snapshots, prerequisite/schedule/release observations, source
bodies and receipts, candidate and proposed operator manifests, the finite
reviewer and jq recipes, offline results, rehearsal results and `SHA256SUMS`.
Built binaries and duplicate concatenated board exports were not archived.

| Artifact | SHA-256 |
|---|---|
| `production-snapshot.json` | `5dc261d2de71c72eb18761c9bba8c9183383cc8343cadbd0c038ec6792a05bf0` |
| `review-live.json` | `3f121014f5da4319afbef9715ce7f752a3b3c9311d58470d234c91a6b0fe3ac8` |
| `review-offline.json` | `f98f1b56b62c57603bc058ffb39c5f9fec659bcf2c2127b3c748b11cc10497d2` |
| `cutover-manifest.proposed.json` | `3808a69bcf3552103945a48555382410d20f3a692a6ae70b48dae84c7b116107` |
| `rehearsal-result.json` | `e26e5603e232c59359daa184d245817dc183eaf58cdbc4b732c043f9a194d647` |
