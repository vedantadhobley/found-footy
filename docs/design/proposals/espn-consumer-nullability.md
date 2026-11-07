# ESPN consumer nullability handoff

**State:** producer implemented locally; no coordinated consumer deployment yet.
The [canonical storage ledger](../../football-canonical-storage.md) owns backend
behavior. This changes nullability, not who interprets football semantics.

## DTO delta

Event identity, kind, phase, presentation and videos remain. Missing precision
can now be represented without losing a known name:

```json
{
  "minute": null,
  "extra": null,
  "period": "",
  "player": { "id": null, "name": "Named scorer" },
  "assist": { "id": null, "name": "Named assister" }
}
```

`minute` is `number | null`. Player/assist remain nullable objects, but an
object's ID can be `number | null`. Do not discard a name-only object or invent
an ID. Period is `""`, `first_half`, `second_half`, `extra_first`, `extra_second`
or `shootout`; empty means unknown, not first half. Do not infer period from
minute or display unknown minute as `0′`.

Backend labels, presentation state, team side and historical scores remain
authoritative. Null score context never falls back to final fixture score.
Render an unknown clock without dropping the event or its known name.

The same shape serves targeted events, fixture event arrays and search. Existing
legacy non-null values remain numbers. `fixture.status`, `fixture.update` and
`event.update` keep their subjects/responsibilities. Missing-parent recovery
still fetches the authoritative fixture.

## Cutover

Adapt/test BFF and browser nullability before enabling real native rows. Cover
unknown clocks, name-only scorer/assist, numeric legacy rows, targeted updates
and removed history. No sort token, provider parser or client score calculation
is required.

Native confirmation display is a separate pending policy/contract choice. Do
not fabricate a three-step progress bar from a native creation's zero counter:
creation has passed no confirmation vote or timer.
