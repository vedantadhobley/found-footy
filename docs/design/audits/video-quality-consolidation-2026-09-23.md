# FF-081 quality-planner consolidation audit — September 23, 2026

## Scope and disposition

This is a code-first review of the uncommitted FF-081 worktree and an offline
replay of the frozen September 20 corpus. No production container, database,
object, endpoint, or public selection was touched. The current production
selector remains the duration-first `IsUpgrade` path.

**Hold the runtime quality-shadow slice and its migration.** Keep the offline
evidence and pure experiments, but do not commit or deploy the Temporal
activity, worker wiring, pixel-evidence tables, or additive graph receipt as
one release. Passing tests establishes code behavior, not good clip choices.
This hold is a review disposition, not authorization to delete worktree files.

## Frozen replay

The saved CSV SHA-256 is
`ef261e32108da83474cde307449f4ca0edcc23adbc8e92a3d065211ee2c92f18`.
The four reviewed pixel and presentation input hashes match the frozen
[cumulative audit](./video-cumulative-coverage-2026-09-23.md). I reran the
read-only `-event-planner-json -cumulative` mode in a network-disabled pinned
Go container against these local files.

| Saved evidence | Anchored result | Cumulative result | What it establishes |
| --- | --- | --- | --- |
| Four reviewed pixel records and four presentation observations | Two single-clip replacements: Mbappé 33′, Elche–Real Madrid; Fofana 19′, Sevilla–Barcelona | Same two; no multi-witness suppression or cross-family reorder | Those reviewed direct replacements survive the measured inputs. |
| Broader 37-record pixel file, no presentation observations | Same two anchored replacements | Keeps both incumbents because the cumulative policy lacks the reviewed-pair pixel measurements | Missing joined facts change a verdict; this is not evidence that one rule is more accurate. |

Both runs cover 518 events, 1,022 current selected roots and 584 retained
terminal candidates. The first joins pixel facts to only four of 1,606 eligible
nodes; the broader file joins to 39 nodes. Historical source identity and own
validation are incomplete for some terminal nodes, so the aggregate export
cannot faithfully execute the new runtime `SelectionSnapshot` contract by
inventing source IDs. Its results must remain conditional offline evidence.

The hash-only scout finds 158 anchors with at least two partial direct
witnesses and reports three full-union plus nine near-union cases. None of
those 12 reported cases is the exact proposed **two 1080p clips ahead of one
720p fallback** pattern. The scout filters out other incomplete unions, so it
does not prove that pattern never occurs in the full corpus. The reviewed
Saviolo complete-union case is 720p throughout; its witnesses have weaker
cadence than the 720p anchor. Denkey and Surridge instead have 1080p anchors
and 720p witnesses. No natural case here validates the additive planner's
headline synthetic example.

## Code findings

1. **The model is still a proposal, not final set selection.**
   `PlanQualityShadow` retains the anchored one-for-one result and adds
   `planQualityGraphShadow`. The additive plan places every eligible, strictly
   technically dominant terminal variant ahead of its first directly matching
   current anchor, then retains every current anchor. It reports direct
   intervals and uncovered spans but makes no redundancy or compact-set
   decision. A busy event could therefore propose several near-identical
   promoted variants. The 64-node/3,000-sample skip prevents unbounded
   analysis; it does not make the proposed set good.
2. **Quality evidence is conservative but incomplete.** The runtime shadow
   requires measured active picture, effective cadence and positive bitrate
   density on both sides, with a 90% floor on every dimension and a material
   gain on one. This avoids inventing quality from missing facts. It also
   means an apparently better 1080p clip with substantially lower density
   remains unresolved. Resolution alone does not prove native sharpness,
   screen-capture quality, action completeness or correct-event attribution.
   The presentation model was deliberately not qualified for the runtime
   clock path, so the shadow cannot judge those defects.
3. **Coverage is direct sampled-hash evidence, not viewing equivalence.**
   The same production 12/30/3 and 16/50/5 match routes admit pairwise
   alignments. Diagnostic section mapping then groups sustained similar
   samples on each anchor's own 10-fps timeline. A direct witness can
   contribute a section; a graph path cannot. Full union does not show that
   edits, angles, replays, audio, or a continuous viewing option are
   interchangeable. The additive shadow correctly does not delete a 720p
   fallback solely from a full sample union.
4. **The runtime experiment has operational cost.** A new exact asset starts
   `MeasureQualityShadow` after public `event.update`, redownloads retained
   media, decodes native frames and stores one immutable plan receipt per
   trigger. A per-worker slot bounds measurement concurrency, but
   `EventWorkflow` waits for every quality future before its terminal phase.
   The activity can retry up to three times with a two-minute start-to-close
   timeout. Thus a diagnostic failure cannot roll back a public clip, but it
   can prolong event completion. The tables and migration are not needed to
   answer the current policy question from the already saved corpus.
5. **The experimental implementations overlap.** The offline pair, anchored,
   cumulative, presentation and natural-case scout modes explore different
   hypotheses. The new runtime domain plan repeats overlap/quality logic but
   omits the unqualified presentation layer. They are not one tested policy.
   `video-presentation-selection.md`, the long audit and `todo.md` now also
   restate status in several places. Do not copy these parallel research
   paths into production as a permanent architecture.

## Keep, defer, and next gate

- **Keep as evidence:** the frozen CSV and reviewed pixel/presentation inputs,
  human labels, direct-match and section regressions, and the offline reports.
  Preserve the synthetic two-1080p-plus-720p case as a desired behavior test,
  not a natural validation result.
- **Keep provisional:** the pure additive planner as a comparison hypothesis.
  It has no public writer. Do not treat its `quality_first_order` as an
  approved UI order or its visibility projection as final historical fact.
- **Defer runtime wiring:** the new activity, Temporal version branch,
  Postgres evidence/receipt migration, and worker registrations until a
  natural replay shows that continuous measurement is needed and its terminal
  workflow cost is acceptable. If runtime collection is justified, decide
  separately whether it can be decoupled from event completion.
- **Do not add weighted edges or a persisted graph table.** Directional direct
  sections and per-node facts are sufficient for the present experiment;
  weights would not solve missing quality or semantic evidence.

The next gate is a small, frozen **natural event-level benchmark** with exact
MD5/source identity, verified media availability, measured pixels, and human
labels for default clip, useful extra context, and unacceptable duplicates.
It must include a real 720p anchor with two stronger 1080p partial clips, a
1080p screen-recording counterexample, an A–B–C bridge, and a case where
FF-078 hides a proposed witness. Compare current public order, anchored
replacement, and additive quality-first order on the same inputs. If the
additive proposal demonstrably improves those cases without wrong-event or
redundant floods, consolidate to **one** pure event planner before deciding
runtime collection or public selection. Until then, public behavior stays
unchanged and fallback suppression remains a separate product decision.
