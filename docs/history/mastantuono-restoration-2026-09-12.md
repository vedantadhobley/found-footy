# Mastantuono 30′ production restoration — 2026-09-12 UTC

## Scope and authorization

The user explicitly approved a fresh original-media HEAD check, the guarded
Mastantuono 30′ production database repair, and its `event.update` notification.
This follows the [restoration plan](../design/proposals/mastantuono-30-restoration.md)
and isolated Postgres rehearsal. The correct clip is restored; the wrong
first-goal clip is **not removed**.

Target: Venezia–Fiorentina fixture `1550126`, event
`d7db1660-1055-4651-b3ef-75d4e6dc3ad3`. The first-goal event and all other
historical audit cases were outside this approval.

No production deployment, restart, search/replay, schema change, object write,
media download, or frontend change occurred. The operational repair did not
change the deployed application release.

## Preconditions

- Temporal's running-workflow query returned an empty list.
- The target event remained unchanged and not removed; its fixture was
  completed. Its September 11 kickoff was inside the media window, whose
  current cutoff was August 29 at 00:00 UTC.
- Fresh S3 HEAD at **00:05:57.255 UTC** returned 200 and **2,148,500 bytes**
  for original asset `3da095d5-23eb-5c83-ac6f-90b9037e17ad`, matching storage
  metadata. Only this approved original was probed; no media body was fetched.
- A read-only NATS connection check succeeded before the SQL change.
- A public SSE listener connected through `https://vedanta.systems` and
  received `connected` plus healthy status before the operation.

An initial offline helper build did not execute because the sandbox approval
service lost its connection. A retry with network-disabled, read-only source
mounts succeeded. This caused no partial production mutation.

## Committed repair

The checksum-pinned [repair SQL](../../scripts/repair_mastantuono_30/repair.sql)
executed in one explicit transaction with a 20-second statement timeout,
30-second idle-transaction timeout and five-second lock timeout. Its repair
timestamp is **00:09:56.818323 UTC** (September 11, 20:09:56 Eastern).
All preconditions and full-row postconditions passed; `psql` acknowledged
COMMIT and exited successfully. An independent SQL read confirmed the result.

- Cleared only correct cut B's invalid supersession edge to A.
- Reactivated existing share `s_1b640c847760`, preserving its verified clock
  snapshot, original asset identity and share ID.
- Moved fourteen candidate credits to B: nine original-byte observations and
  five observations of its retained descendant. Immutable observations stayed
  unchanged. The descendant still points to B.
- Restored the evidenced original candidate to `promoted`; thirteen followers
  stayed `duplicate`, with their original verdict times. Only the corrected
  original verdict received the repair timestamp.
- Recomputed A/B popularity as **22/14**, conserving all 37 accepted votes
  including the hidden unverified singleton's one vote.
- Assigned B compatibility rank 4 because rank 3 was occupied. Public rank is
  derived independently and correctly returns B at rank 2.

Exactly two asset rows, one share and fourteen candidate rows changed. The
transaction compared complete before/after rows across the fixture and its
events, shares, assets, candidates and downstream rows, rejecting any
unspecified change. Event update time stayed
`2026-09-11T21:43:30.300933Z`; fixture completion stayed
`2026-09-11T21:43:30.291996Z`. The event still reports `phase: complete`.

## API and live delivery verification

The direct API returned:

| Rank | Share | Popularity | Content |
|---:|---|---:|---|
| 1 | `s_a1029d0a2013` | 22 | Existing first-goal footage; not removed by this repair |
| 2 | `s_1b640c847760` | 14 | Restored correct second-goal cut |

The original share endpoint returned 302 to B's original key. Verification
did not follow the redirect or log its signed URL. Its observed cache policy
was `public, max-age=240`, so a previously cached redirect can keep the former
destination for up to its remaining four-minute lifetime.

At **00:11:21 UTC**, the existing `NatsPublisher` sent one enveloped
`found-footy.prod.event.update` with event and fixture IDs above. Message ID:
`6e000aec-996b-434e-98ac-d8b39638f176`. The broker round-trip succeeded.

The public SSE connection then received exactly one matching `event_update`,
containing both share URLs, ranks 1/2 and popularity 22/14. The BFF's complete
event projection retained completed processing flags. The temporary SSE
listener was closed after verification; no `fixture.update` was sent.

This proves the manual repair's SQL → REST → NATS → BFF → public SSE path.
It does **not** independently prove rendering in an already-open React tab,
nor a natural FF-092 losing-bridge execution. That policy remains validating.
FF-003's adjacent-goal admission and FF-081's broader selection policy remain
open. No additional historical original was restored.

## Retained evidence

Ignored local evidence is under `scratch-audit-2026-09-11/ff092-history/`:
`repair-preflight.ndjson`, `repair-running-workflows.json`, the reviewed
single-object `repair-head.js`, the notification helper, and the records below.
The SQL log retains bounded mutable-field before-images for any separately
approved rollback; do not blindly restore them after later legitimate changes.

```text
repair.sql                  5cf5ed622c0c8c724d62e5c55764fa85a24dff5ab38ec6bf3769098d2df93711
repair-execution.log        1ce3ce6123554c2cb8c468bf17b486e1f1885f8cd5fd1f5bd85762ccd129565f
repair-readback.ndjson      6a377b135c7f970d13e62f025afadf3d93cdfdcfb7d29128cffcf75cde76ac29
repair-api-readback.json    8a89428a88efb739d2dfbadf1962f349639bac00c3e65c457ce01ee29d952767
repair-notification.log     a40a8c5c44c6f5b3352eec203a36f0d33efb8faad5ea8f3cb4168dd312c20b43
repair-sse.txt              a877f73b65d333f5fd04ffc75f6f3cab57e9a61046e4d17e554bfef2d1a71491
```
