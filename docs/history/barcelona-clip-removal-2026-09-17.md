# Barcelona wrong-clip removal — September 17, 2026 UTC

## Result

The separately approved correction committed at approximately **08:35:50 UTC**
for completed fixture `1570385`, Barcelona–Racing Santander, FT 7–2.

| Event | Removed share | Remaining share, public rank 1 |
|---|---|---|
| Jesus 79′ | `s_80a1d7ebe2e8` | `s_a584fb5c0d3e` |
| Yamal 89′ | `s_f1fab5939d08` | `s_aa728bed82cd` |

The [incident evidence](../design/audits/period-label-recognition-2026-09-17.md)
establishes wrong-match footage for Jesus and an earlier first-half missed
penalty for Yamal. The [clock release](./clock-validation-rollout-2026-09-17.md)
fixes Yamal's unsupported-offset path for fresh evaluation. Jesus's semantic
admission remains FF-003; this correction is not a general prevention fix.

Only each wrong share's `state`, `removed_reason` and `removed_at` changed:
`removed`, `policy`, and `2026-09-17 08:35:50.756499+00`. Full before/after
comparison verified identical fixture, event, asset, candidate, downstream,
validation and selection-receipt rows, plus all other share fields.
The four independent assets each retained popularity one. Public ranks derive
from the remaining active set; compatibility ranks were not rewritten.

No restart, deployment, migration, replay, new model call, Garage deletion or
fixture invalidation occurred. Bytes and historical acceptance remain intact.
This revokes public availability without fabricating a replacement edge or
rewriting the historical candidate result as a model rejection.

## Safety and verification

The [bounded operator SQL](../../scripts/repair_barcelona_clips/README.md)
checks exact fixture/event/share/MD5 identities, independent graph roots,
single-source attribution, retained media and settled downstream work. The
fresh Temporal check found no running EventWorkflow. Eleven negative rehearsal
cases, including a failure on the second write, preserved the complete seeded
database after rollback. Commit, repeat/no-op, public ranks, media resolution
and graph refusal to restore revoked roots passed against real Postgres.

The production transaction exited zero. Independent API reads show both events
complete, each with only its correct verified clip at rank one/popularity one.
Both revoked media endpoints return 410; both correct endpoints return 302.
Public BFF target reads preserve each event and report the removed share's
media state as `removed`.

At **08:36:33 UTC**, the normal producer published one `event.update` per event:

- Jesus: `f7a037f0-b361-4d6c-846b-887796b67648`.
- Yamal: `6a0597f3-fa1c-4f86-8aff-159fbcb80441`.

Both broker round-trips passed. BFF diagnostics confirm both receipts and
successful targeted fetches. They report `sse_delivery=no-clients`; the bounded
test listener had expired before publication. This proves BFF processing, not
delivery to an open React browser. Reconnect/initial snapshots read the corrected
state. Previously issued redirects/signed URLs may work until their expiry.

## Retained artifacts and future boundary

Ignored before/after snapshots, REST results, transaction log, notification
receipts and BFF diagnostics are under
`scratch-audit-2026-09-17/barcelona-clip-removal/`.

- SQL SHA-256: `d01247feb160451d7850e3777e456b0430932fc0657483b7998a85d7cbebf892`.
- Before-image: `67907de9ebb89c1c3b93311210f6bfe5bb031c034b10a750189a4dcda759c89b`.
- After-image: `f6ea8e83286e36b8e5a87d104949191eb1b719ad978a97e6d008a0b9a8796202`.

These finished events are not being replayed. The current selector fails closed
with `ErrSelectionMedia` when a root's share is revoked; a future replay or
reselection needs explicit policy-exclusion handling first. Do not revive these
shares or remove their audit evidence to get around that guard. The approval
is consumed; any further production action requires separate approval.
