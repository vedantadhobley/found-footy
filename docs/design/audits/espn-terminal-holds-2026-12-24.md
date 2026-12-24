# ESPN final fixtures still active — December 24, 2026

Read-only production snapshot at 21:45 UTC, source generation 2. The
[archive recovery](../../decisions/2026-12-23-archive-final-recovery.md)
reduced the observed backlog from 82 finals to 12 (10 FT, two PEN).
Augsburg and Reus retired naturally on December 23. The remaining readers
were parked for hourly retries, not continuously connected. No unfinished
downstream workflow explained them. Five retained searchable incidents had
never launched discovery, a separate [retirement guard](../../../internal/infra/pg/football_source_lifecycle.go).

## Reproduction

Compared stored fixture scores, incident order, play IDs, clocks, actors,
types and shares against fresh ESPN site `all/summary?event={id}` responses
using the [terminal decoder](../../../internal/infra/espn/reader_terminal.go)
at `f03cd5c1`. Checked the eight absent plays and both woodwork incidents
individually via ESPN Core competition play details. These are observations
of mutable upstream data, not evidence that every earlier live report was wrong.

## Four partial summaries (`document`)

Unsupported types prevent [actor enrichment](../../../internal/infra/espn/reader_terminal_roles.go)
even when the individual Core records supply the missing shooter.

| Fixture / ESPN | Match | Archive evidence |
| --- | --- | --- |
| 1650096 / 401936400 | CE Europa–Rayo Vallecano | Types 84–89: extra-time boundaries, shootout start and match end. |
| 1650299 / 401912251 | Napoli–Fiorentina | Types 88–89: shootout start and match end. |
| 1650018 / 401915801 | Freiburg–Twente | Ginter 90+3, play 55736410: live 113 (missed penalty) became 140 (penalty hit woodwork). |
| 1650313 / 401938083 | Real Ávila–Real Madrid | Fustos 90+1, play 56549861: same 113 → 140 change. |

## Eight complete summaries (`protocol`)

The [reader](../../../internal/activity/footballfeed/reader_terminal.go) can retain the
original Fastcast failure when a valid summary fails the
[stored-state comparison](../../../internal/infra/pg/football_source_terminal_revalidation.go).
The label alone does not identify a transport outage.

| Fixture / ESPN | Match | Difference from stored history |
| --- | --- | --- |
| 1649996 / 401915378 | Sabah FK–Barcelona | Gordon 51′, 55657274: 70 → 173 (goal → volley), still a normal goal. |
| 1650330 / 401884695 | Mainz–Cologne | Posch 11′, 56585811: same 70 → 173 change. |
| 1650215 / 401915497 | Rennes–Dinamo Zagreb | Stored 3–1, archive 2–1. Mayenda 84′, 56291852: Core 175. |
| 1650325 / 401879203 | Brentford–Newcastle | Stored 1–5, archive 1–4. Wissa 85′, 56582753: Core 175. Hall assist added to Barnes 34′. |
| 1650102 / 401936415 | Portugalete–Deportivo | Six stored goals for 2–3. Jonlo 55′, 55974324: Core 404. |
| 1650246 / 401876370 | PSG–Paris FC | Vitinha misses 56375528 (404) and 56375737 (175) absent; scored penalty remains. |
| 1650271 / 401888223 | Fenerbahce–Trabzonspor | Muriqi miss 56440292: Core 404. |
| 1650287 / 401882772 | Espanyol–Celta | Puado 56474730 (404) and 56474803 (175) absent; 56474867 remains. |

Core type 175 explicitly means deleted after review. HTTP 404 does **not**
prove cancellation. The eight absent plays had 29 active shares, not
necessarily distinct or publicly visible. Neither score-changing deletion had shares.

## Follow-up

Test narrow archive-only equivalence for 70/173 with every other guard
intact. Cover non-incident markers and 140 separately, then recheck all
retirement gates. Do not relax live matching, infer cancellations from
absence, force completion or remove media. Review confirmed corrections
separately, starting with the two wrong scores.
