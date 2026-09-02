# Event identity clock audit — 2026-09-02

## Scope

This read-only production audit supports the clock-matching boundary in the
[Event identity v2 proposal](../proposals/event-identity-v2.md). It queried the
retained `events` and `event_log` rows only. It did not modify PostgreSQL,
containers, object storage, or workflows.

The durable audit stream covers the Go production period from 2026-08-15
through the audit time on 2026-09-02. It contained 885 `event.detected` and 856
`event.stable` records. Of those, 816 detected generations still had a retained
event row and could be compared with the row's latest clock; 791 also had a
stable transition.

The comparison uses effective match clock:

```text
minute + coalesce(extra, 0)
```

## Results

| Comparison | Events | Unchanged | Delta 1 | Delta 2–5 | Delta over 5 | Maximum |
|---|---:|---:|---:|---:|---:|---:|
| Detected → retained final row | 816 | 732 | 78 | 6 | 0 | 3 |
| Detected → stable | 791 | 743 | 46 | 2 | 0 | 3 |
| Stable → retained final row | 791 | 751 | 36 | 4 | 0 | 3 |

Every observed correction stayed within three effective minutes. Forty events
changed after reaching the stable transition, so using the latest stored clock
for later candidate validation is a real requirement rather than a theoretical
cleanup.

The six retained events that moved by more than one minute were:

| Fixture | Event | Detected | Stable | Final |
|---:|---|---:|---:|---:|
| 1552732 | S. Abdulhamid goal | 57 | 54 | 54 |
| 1623399 | M. Moormann red card | 62 | 62 | 65 |
| 1627558 | L. Ocampos missed penalty | 39 | 39 | 42 |
| 1564801 | I. Cajazzo goal | 98 | 96 | 96 |
| 1570344 | G. Mikautadze goal | 76 | 76 | 78 |
| 1570348 | A. Martin missed penalty | 75 | 75 | 77 |

## Clock-separated generations

The retained corpus had 79 fixture/team/player/type groups with more than one
generation. Sixty-three spanned more than five minutes; these were primarily
ordinary braces or repeated highlight-worthy events. Nineteen groups contained
a removed generation, and eight combined removal with a span over five minutes.

The eight fixtures all retained final durable goal counts equal to their final
aggregate scores. Detailed inspection showed concrete reasons not to erase the
clock boundary:

- Messi retained goals at 52, 83, and 96 after a removed 40-minute attribution.
- Bellingham and Olise each had a later removed attribution alongside a durable
  own-goal correction for another player.
- Turgeman retained a 41-minute goal and a separate removed 74-minute goal.
- Boscagli had a removed 74-minute observation and a durable 86-minute goal.
- The 2026-08-29 provider regression produced same-clock reappearance
  generations; those are provider-integrity and terminal-generation cases, not
  evidence for widening ordinary clock matching.

The data cannot prove whether every removed observation was a true VAR event or
a provider correction. It does prove that collapsing all same-attribution rows
regardless of clock would merge real multi-event histories and can suppress a
new discovery workflow.

## FF-076 corroboration

The same snapshot contained five events with a nonblank player name and null
player ID. All five remained at debounce zero with no downstream trigger:

- Gabriele Bracaglia goal, fixture 1550100;
- J. Wrede goal, fixture 1550704;
- Pellegrino Matarazzo red card, fixture 1570361; and
- two Vakoun Bayo goals, fixture 1628895.

This is the exact state the v2 `Searchable`/`Identified` split must remove.

## Decision evidence

Retain five effective minutes as the automatic matching boundary:

- it covers every retained ordinary correction with two minutes of observed
  margin;
- it prevents an unbounded same-attribution match from consuming a genuinely
  later event; and
- score-backed incomplete inventories continue to require exact clock matching.

The boundary is matching evidence, not primary identity. Within five minutes,
the matcher favors correction continuity. Beyond five minutes, it favors a new
discovery generation and lets the old generation follow protected absence
debounce. The provider-integrity evaluator may suppress destructive absence,
but it must not suppress positive discovery for the new observation.

## Limitations and follow-up telemetry

`event_log` records detected, stable, and removed transitions rather than every
provider observation. The retained-row comparison therefore misses events whose
fixtures were reclaimed or whose placeholder rows were hard-deleted. It also
cannot reconstruct every intermediate clock oscillation.

Event Identity v2 should expose match disposition and clock distance through
structured logs and bounded metrics. Do not use player names, natural keys, or
event IDs as metric labels. This makes a future threshold review evidence-based
without adding a high-volume observation-history table.
