# Provider shadow match-day review — September 17, 2026 Eastern

Read-only production SQL, retained Temporal histories and code inspection for
[FF-075](../../todo.md#ff-075--successful-provider-responses-can-destructively-regress-live-state).
No provider request, production mutation, mode change or deployment occurred.
Production still runs `a2a6830`; the provider policy remains in shadow.

## Window and outcomes

The fixed accounting window is September 17 04:00 UTC through September 18
00:28 UTC, exclusive. Eight fixtures kicked off in this window and all completed.
Their event inventory contains 29 retained goals, two cards and one removed
goal. All 32 downstream checklists are settled; no candidate remains pending.
These counts do not prove every surfaced clip depicts the correct event.

- 2,452 finalized health polls and 11,191 mutation receipts.
- All mutation receipts applied `trusted` in `shadow`, with `Stale=false`.
- Active recommendations: 5,059 trusted, 2,870 positive-only, none rejected.
- Staging: 3,199 trusted receipts; ingest: 63 trusted receipts.
- Of the positive-only observations, 2,451 belong to the known rescheduled
  Cincinnati–DC fixture and 89 to the prior Barcelona freeze. These are repeated
  observations, not thousands of new incidents.
- Today's three newly affected fixtures account for the remaining 330:
  Betis 33, Manchester City 155 and Málaga 142.
- Provider-wide policy stayed trusted/generation zero. The 16:00 UTC onward
  match window had complete finalized coverage and no stalled-clock cause.
  Provider-wide trip/recovery and a new in-play freeze remain untested naturally.

At 13:01:30 UTC, the two old NS/PST fixtures had an unclassified failed-fetch
observation; usable coverage returned at 13:03. This is not evidence of a
match-day vendor outage. At 21:25, one retained transport attempt failed for
seven fixtures; the same logical poll recovered all seven on retry.

## Correction/recovery blockers

All times below are UTC. The retained activity is `FetchLiveFixtures` in
`active-poll-scheduled-2026-09-17T<time>Z`. Its saved typed response retains
lowercase event types and VAR detail; it is not a fresh provider lookup.

### Real Betis–Getafe, fixture 1570386

At 17:32:30 the score briefly became 1–0 without a stored scoring event. At
17:33 it returned to 0–0. `score_decreased` restricted the fixture for 16.5
minutes, resolving at 17:49:30 when the score reached 1–0 again. Abde's actual
45′ event first appeared at 17:50. The old score returning is not evidence
that the earlier score correction was an outage recovery.

### Manchester City–Norwich, fixture 1635564

At 20:01 the provider score became 4–1 while listing only City's four goals.
At 20:01:30 it corrected to 4–0 with the same goal inventory. No Norwich goal
was ever stored. The `score_decreased` cause remained unresolved through the
5–0 finish and the 21:19:30 completion transaction.

That final receipt recommends positive-only and `CompletionCheck=true`, but
actually completes the fixture in shadow. Enforcement on those observed inputs
would withhold the completion check. Merely waiting for the old Norwich score
to return cannot be the only way to resolve a transient score-only increment.

### Málaga–Villarreal, fixture 1570390

Carlos Romero's 82′ goal was detected at 21:14 and confirmed at 21:15.

1. At 21:16:30, the score fell from 1–3 to 1–2. Romero's goal remained in
   the event list alongside a VAR entry with empty detail.
2. At 21:17, the goal entry disappeared and that VAR entry explicitly read
   `goal cancelled` for Romero, team 533, minute 82. The score stayed 1–2.
3. `score_decreased` resolved, but `confirmed_events_missing` opened against
   `533_184420_goal_1`. The recommendation missed the coherent cross-poll
   cancellation. Shadow allowed normal absence votes and removal at 21:18:30.
4. A separate Pape Gueye 86′ penalty brought the score back to 1–3. The missing
   Romero cause still persisted through the 22:27 fixture completion.

Both the removal receipt and final completion receipt identify restricted
operations. The retained recommendation is therefore an enforcement blocker,
not evidence that production lost a goal through the new gate. Shadow receipts
are not a complete counterfactual replay: enforcement would change later state.

## Code explanation and next design slice

[`supportedGoalCorrection`](../../../internal/domain/providerintegrity/evaluate.go)
requires one missing goal plus a compatible one-goal score decrease in the same
comparison, or an already-decaying event with unchanged score. It cannot join
the score-first and event-later observations above. A score-only correction
has no missing goal at all. The collector retains original baselines, which
correctly avoids silently forgetting contradictions, but cannot resolve these
cases from correction evidence that never enters its comparison contract.

Keep enforcement off. The next bounded FF-075 design/replay should cover:

- score-only transient increments and later inventory-coherent corrections;
- explicit, correctly scoped VAR cancellation across successive polls;
- cause-specific resolution without requiring the cancelled goal or incorrect
  score to return; and
- the known untouched NS/null-score Cincinnati false restriction.

Use these exact retained poll sequences as regression inputs before changing
permissions. Do not add a blanket timeout, clear every cause at full time, or
equate repeated identical snapshots with trust. Dedicated metrics, provider-wide
recovery proof and incident-linked search recovery remain separate open work.

## Other workstreams

Today's accepted asset evidence contains 120 natural `vision-evaluate-v3`
evaluations: 85 verified and 35 unverified. This confirms production execution,
not visual correctness or coverage of every added-time/reset-clock edge case.
The two Barcelona share corrections are complete separately.

FF-095/096 extraction fixes remain local and undeployed. FF-081's parked
[Cancelo quality/coverage comparison](./cancelo-first-goal-selection-2026-09-16.md)
remains the main selection-policy discussion after the correction/recovery
slice; direct support does not itself establish picture quality or full footage
coverage. Shared Twitter-budget scheduling remains FF-038, not part of this audit.
