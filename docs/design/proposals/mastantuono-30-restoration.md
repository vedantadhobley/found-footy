# Mastantuono 30′ restoration plan — 2026-09-11

## Scope and approval

**Applied in production with explicit approval on September 12 at 00:09 UTC;
notification and public SSE delivery verified at 00:11 UTC.** See the
[execution record](../../history/mastantuono-restoration-2026-09-12.md).
The user first approved preparing this plan and its isolated rehearsal after the read-only
[FF-092 retrospective](../audits/losing-bridge-history-2026-09-11.md).
Any further production mutation requires new explicit approval.
No deployment, search replay, object mutation, schema change, or
frontend change is needed.

Restore the correct second-goal cut in fixture `1550126`, Venezia–Fiorentina:

- Event: `d7db1660-1055-4651-b3ef-75d4e6dc3ad3`.
- B, correct cut: `3da095d5-23eb-5c83-ac6f-90b9037e17ad`.
- B's existing share: `s_1b640c847760`.
- B's retained descendant: `b170b61c-38a9-545f-9a2d-29477869d886`.
- A, current wrong first-goal root: `86fe5bb9-935f-5cbd-8bba-f7cdf873b6bf`.
- A's existing share: `s_a1029d0a2013`.

Cut only the invalid B→A edge. Keep the descendant→B edge and every other
existing edge. The first-goal event `d0a46df7-e3fc-4892-b748-ee584124f5de`
is outside this repair.

**This restores the missing correct clip; it does not remove the wrong clip.**
A remains public at rank 1, above restored B at rank 2. Removing A for incorrect
event identity is a separately scoped FF-003 correction, not an automatic
consequence of repairing FF-092 lineage. Do not move A's remaining votes onto B
or tighten clock validation as part of this operation.

## Verified pre-repair state

Read-only SQL at 23:03–23:06 UTC confirmed:

- Fixture completed at 21:43:30 UTC; target event is not removed.
- One downstream execution, completed with `assets_surfaced`; no pending
  downstream rows or candidates.
- Temporal independently reports run `5028b90a-7fa2-4e1b-a082-3f199a1e1a99`
  completed at 19:38:53.545653659 UTC.
- Eight assets and four shares. A and the unverified singleton are active;
  B and A's precursor are superseded.
- 124 candidates: 33 duplicate, two promoted, two superseded, 25 rejected,
  and 62 failed. All 37 accepted candidates have observation and credit IDs.
- A has 36 credits/popularity. B has zero current credits and stale retired
  popularity six. The unverified singleton has one credit/popularity.
- B has nine immutable observations; its descendant has five. All fourteen
  currently credit A. One is B's original promoted candidate, now superseded;
  the other thirteen are duplicate candidates.

The original B promotion is retained in Temporal scheduled event `310`,
completed at 19:18:49.273676829 UTC. It identifies candidate
`af6f79b0-2d5a-45f1-afc2-979cd2597514`, from
[GoalsXtra's source](https://x.com/GoalsXtra/status/2098491069528785033),
with `promoted` and `{"asset_id":"3da095d5-23eb-5c83-ac6f-90b9037e17ad","verified":true}`.
This is recorded evidence, not a guessed representative chosen from the nine
exact observations.

The approved HEAD check at 22:47:31 UTC returned 200 and **2,148,500 bytes**,
matching B's stored size. No content checksum or fresh visual inspection was
performed. Its hidden descendant was not among the approved HEAD targets;
restoring B does not require serving or copying that descendant's bytes.

## Approved atomic repair

The [bounded repair SQL](../../../scripts/repair_mastantuono_30/repair.sql)
implements one transaction with lock timeout and an exact target allowlist.
The caller supplies the transaction, statement timeout and explicit operation
token. The write implementation passed disposable-Postgres rehearsal and the
approved production execution without changes to the reviewed SQL.

1. Capture a before-image of the affected rows. Lock the event row first,
   following `PlacementRepo`, then lock affected assets/shares/candidates in
   deterministic order. Check identity, removal, downstream settlement,
   original keys, reclamation markers, complete lineage, candidate IDs,
   observation/credit counts, states and ranks against the approved snapshot.
   Stop on drift rather than applying an approximate repair.
2. Set B's `superseded_by` to null. Do not change its immutable media identity,
   hashes, clock snapshot, first-seen time, object key or descendant edge.
3. Move the exact fourteen B-subtree candidates' `credited_asset_id` from A to
   B. Never modify `observed_asset_id` or mint replacement candidate rows.
   Keep thirteen `duplicate` outcomes and update their `winner_asset_id` to B.
4. Restore only the evidenced original candidate to `promoted`, with its
   original asset/verified detail. Preserve any unrelated detail such as
   `replay`. Record the previous outcome/detail/time in the repair evidence;
   set this changed terminal verdict's `outcome_at` to the actual repair time,
   not an invented historic timestamp. Preserve the thirteen duplicates'
   existing outcome times, as normal credit redirection does.
5. Set the two affected live aggregates from their resulting credited rows:
   A = **22**, B = **14**. Do not subtract B's stale popularity six or count
   its nine exact observations without its five descendant observations.
   Leave other assets' stored aggregates unchanged.
6. Reactivate B's existing share. Its old compatibility rank 3 is already
   occupied by active singleton `s_85ad8960787c`; assign the next free slot,
   currently **4**, in the same update. Public rank is derived by the read
   query, so B will display at rank **2**, not 4. Preserve share ID, creation
   time, verified flag and extracted minute 29.
7. Assert the full post-state before commit: exactly two asset rows, one share
   and fourteen candidate rows changed; A/B credit counts equal popularity;
   total live popularity stays 37; no candidate/asset/share was inserted or
   deleted; no unrelated event or fixture row changed. Save an after-image.

The expected candidate outcomes become 33 duplicate, three promoted, one
superseded, 25 rejected and 62 failed. The repair does not change event phase,
fixture completion, timestamps used for fixture ordering, or search budgets.

Canonical MD5 aliases are derived from persisted edges by `LoadEventAssets`;
there is no independent alias table to patch. B and its descendant then resolve
to B; A and its four other variants still resolve to A; the singleton remains
its own root. No running workflow should retain the pre-repair alias map.
Abort if an event recovery/replay has started before execution.

### Retry and failure boundary

The transaction must distinguish the exact pre-state from the complete expected
post-state. A retry on the complete post-state is a no-op; a partial or changed
state is an error. Never perform unconditional decrement/increment repairs.
If the commit response is lost, inspect the post-state before doing anything
else. A failed pre-commit assertion rolls everything back.

Before production execution, recheck workflow settlement and B's original
object metadata, with explicit approval for that fresh HEAD. Confirm the
fixture remains inside normal media retention and no event destruction is
running. Do not pause production or reset a reclamation marker to bypass a
failed precondition. Any rollback after commit is another approved mutation,
using saved before-images only after verifying no later legitimate changes.

## Public result and notification

The SELECT-only counterfactual uses the current FF-078 visibility and
read-derived ordering from `ShareRepo.ListLiveForEvents`:

| Share | Before repair | Verified after lineage repair |
|---|---|---|
| `s_a1029d0a2013` — A, first-goal footage | Rank 1, popularity 36 | Rank 1, popularity 22 |
| `s_1b640c847760` — B, correct second goal | Superseded; link redirects to A | Rank 2, popularity 14; same link resolves B |
| `s_85ad8960787c` — unverified singleton | Hidden, popularity 1 | Unchanged |

After the transaction commits, publish the normal enveloped
`found-footy.prod.event.update` through the existing publisher, with payload:

```json
{"event_id":"d7db1660-1055-4651-b3ef-75d4e6dc3ad3","fixture_id":1550126}
```

Do not publish `fixture.update` or change fixture activity timestamps. The
frontend fetches and replaces this event without bumping the fixture.
The envelope requires ID, timestamp, source, version and subject; do not send
the bare payload on NATS. See the [wire contract](../../api.md#nats-live-feed).

SQL commit and Core NATS publication are separate operations, not an outbox
transaction. If publishing fails, keep the committed repair and retry only
the notification. Confirm the authoritative event response first, then the
notification/SSE path; a successful producer call alone is not proof that an
open browser consumed it. Reconnect/refetch remains the recovery mechanism.
Never print the media endpoint's signed redirect URL during verification.
An existing cached redirect can retain the old target until its cache lifetime
expires; use an uncached request to verify the repaired share's resolution.

## Validation performed and remaining

The read-only snapshot preview at **23:06:20 UTC** passed assertions for two
visible shares ordered 22 then 14, fourteen distinct redirected candidate IDs,
nine/five observation attribution, the original promotion, all 37 accepted
credits, zero pending work and the compatibility-rank collision. That preview
changed no production data or live fanout; the separately approved execution
is recorded above.

Ignored local evidence under `scratch-audit-2026-09-11/ff092-history/`:

- `restore-preview.sql`: SELECT-only projection, SHA-256
  `e2966911d4f62fc2ccdbd64322ce7ff1a20f0224d4a6a405e86b90af7a8f51dc`.
- `restore-preview.ndjson`: fourteen candidate preconditions and projection,
  SHA-256 `fd6115ee81f528f38663f038ea18ba0cb11dc0ef4abcfe430464beda20044ade`.

### Isolated write rehearsal

`TestMastantuonoRestoration` now executes the exact repair SQL against the
current schema in disposable, capped Postgres. It verifies successful
restoration, second-run no-op, stale counts, changed/removed event, occupied
rank, incorrect original candidate, swapped observations, broken/expanded
subtree, reclaimed media, default-disabled execution, event-lock contention,
changed post-state and rollback on injected unexpected or suppressed writes.
The actual `LoadEventAssets`, `ResolveShare` and `ListLiveForEvent` readers
confirm the expected aliases, original-share destination and 22/14 ordering.

The test preserves production identities, accepted-variant metadata and the
fourteen candidate preconditions, but uses synthetic hash samples and remaining
tweet identities. It validates persistence/read models, not a new media or
semantic correctness judgment. Repeated SQL execution covers recovery after
lost commit acknowledgement or missing notification; it performs no NATS I/O.
See the [repair runbook](../../../scripts/repair_mastantuono_30/README.md).
The subsequent production execution had explicit approval and fresh external
checks; further operations need their own approval.

Verification on September 11: the full rehearsal passed, then the rehearsal
and existing independent-keeper credit regression passed three repetitions
under `-race`. Pinned golangci-lint reported zero issues for the changed
Postgres package; local document links, JSON parsing and whitespace checks
passed. Test databases and named tool containers were disposable; none remains
running. No production inspection or mutation was needed for this rehearsal.
Reviewed repair SQL SHA-256:
`5cf5ed622c0c8c724d62e5c55764fa85a24dff5ab38ec6bf3769098d2df93711`.
