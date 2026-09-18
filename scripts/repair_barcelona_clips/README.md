# Barcelona wrong-clip removal — September 17, 2026

Bounded, manually approved share revocation for fixture `1570385`:

| Event | Remove | Preserve |
|---|---|---|
| Gabriel Jesus 79′ | `s_80a1d7ebe2e8` — MIA–CAZ footage | `s_a584fb5c0d3e` |
| Lamine Yamal 89′ | `s_f1fab5939d08` — first-half missed penalty | `s_aa728bed82cd` |

The [rollout record](../../docs/history/clock-validation-rollout-2026-09-17.md)
explains the two distinct causes. This is an operator correction, not a new
model result or a VAR reversal.

`repair.sql` uses existing `removed/policy` share state. It changes only the
two shares' state, reason and removal time in one transaction. Bytes, original
acceptance, candidate outcomes, popularity, graph ownership, fixture and event
timestamps remain unchanged. Each surviving clip becomes public rank one
through the existing read model; stored compatibility ranks are not rewritten.

The script locks the exact fixture/events and their dependent rows, requires
completed discovery and no pending candidates, and verifies four independent
assets/shares with one accepted source each. Changed topology, attribution,
MD5, score, identity, media availability or partial repair aborts the transaction.
A complete retry is a no-op. This is not a general moderation endpoint.

## Execution boundary

Production execution requires explicit approval, a fresh Temporal live-work
check, and a retained before-image. Execute with `psql -1 -v ON_ERROR_STOP=1`,
setting transaction-local statement/lock/idle timeouts and
`found_footy.repair_approval=barcelona-two-clips-20260917`. Never interpret the
ready notice as proof of commit: require command success and independent reads.

After commit, verify each event returns only its preserved share and both
removed media endpoints return 410. Publish one normal `event.update` per
event; no fixture update, restart, replay or Garage mutation is needed.
An already issued signed media URL or cached redirect can remain usable until
expiry; this revokes future API resolution, not already downloaded bytes.

## Graph boundary

The current graph deliberately refuses reselection when a root's share is
removed (`ErrSelectionMedia`). It cannot silently restore these shares. These
events are finished; no replay is part of this repair. A future replay or
reselection must handle the policy exclusions explicitly before running.
Preserved accepted evaluations describe the original decisions, not a claim
that the removed clips are valid. Do not delete those evaluations or invent a
supersession edge to the surviving clip.

The integration rehearsal in `internal/infra/pg/barcelona_clip_removal_test.go`
uses real Postgres, the exact SQL, public reads and the graph planner. It tests
commit, retry, transaction rollback, stale guards and retained evidence.
