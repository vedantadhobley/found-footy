# Quality-first video presentation planning — 2026-09-19

This point-in-time audit tests how retained selected roots could produce a
quality-first public presentation. It is an offline experiment for FF-078 and
FF-081. It does not change production ranking, visibility, keeper selection,
or stored support.

## Question

The current read model sorts timestamp-verified clips first and then sorts by
direct support. FF-078 also hides popularity-one roots when another root reaches
the support threshold. That makes recurrence decide the first presentation and
can hide a technically stronger or independently edited clip.

The target is narrower than a universal video-quality score:

- choose the strongest standalone first clip only when the retained evidence
  establishes one;
- preserve later clips that may add footage the first clip does not cover;
- hide a clip only through direct replacement evidence, never graph
  transitivity; and
- keep source recurrence separate from quality.

## Method

The new `-presentation-json` mode reads the same header-addressed FF-081 corpus
as the existing graph experiments. It considers only active, playable,
non-superseded roots whose event remains non-removed in the audit hierarchy.

The planner applies these boundaries:

1. Timestamp-verified roots form the primary tier when present. Unverified
   roots enter primary selection only when no verified root exists.
2. Technical quality is a Pareto relation over pixel area, encoded frame rate,
   and spatial bitrate density. A dominating clip retains at least 90% of each
   known signal and improves at least one by 10%.
3. Capped duration is a separate standalone-context signal. It cannot buy away
   a material technical loss. A quality/context tradeoff remains ambiguous.
4. Direct replacement requires a direct relation under the current dHash
   thresholds plus cadence-aware stable-offset containment. The planner does
   not follow transitive paths.
5. After a unique primary, remaining candidates are emitted in technical
   Pareto layers. Members of one layer have no invented order.
6. Direct support and exact-MD5 observations remain descriptive recurrence
   evidence. Neither selects quality.

This is deliberately conservative. Encoded cadence can overstate distinct
motion. Resolution and bitrate metadata do not detect screen recordings,
watermarks, editorial chrome, crops, or wrong semantic content. A verified
clock establishes time compatibility, not full clip quality. The report marks
unverified footage without a direct visual anchor to the selected set for
review.

The diagnostic dHash relation is recomputed across selected roots even when
their timestamp-verification categories differ. This is useful shared-pixel
evidence, but it never transfers clock verification or rewrites the
category-scoped production placement graph.

## Snapshot results

The read-only September 19 snapshot contained:

| Measure | Result |
|---|---:|
| Events with playable selected roots | 590 |
| Events with multiple roots | 288 |
| Events affected by FF-078 singleton pruning | 233 |
| Hidden roots | 425 |
| Hidden timestamp-verified roots | 80 |
| Hidden unverified roots | 345 |
| Hidden roots without a direct selected substitute | 418 |
| Events whose current primary is technically dominated | 42 |
| Dominated primaries with a unique standalone frontier | 8 |
| Dominated primaries with an unresolved standalone tradeoff | 34 |
| Unverified candidates requiring review | 412 |

The 418 count does not assert that every hidden root adds useful content. It
shows that FF-078's event-global support threshold is not direct redundancy
evidence. A stricter visibility policy needs an explicit substitute edge or a
separate product choice to hide independent presentations.

## September 20 refresh

The same read-only experiment was rerun after the MLS recovery and ordinary
retention. The playable snapshot now contains 518 events, including 242 with
multiple selected roots. FF-078 hides 364 roots across 195 events; 360 of those
hidden roots still have no direct selected substitute. Thirty-six current
primaries are technically dominated, while eight have one standalone frontier
candidate and remain the bounded review queue:

- D. Lukebakio 16′, AC Milan–Benfica;
- Fernando Niño Rodríguez 26′, Espanyol–Elche;
- Natan Bernardo de Souza 43′, Villarreal–Real Betis;
- L. Ugochukwu 87′, Trabzonspor–Galatasaray;
- Jörgen Strand Larsen 37′, Crystal Palace–Middlesbrough;
- Fabián Ruiz 87′, Paris Saint Germain–Slovan Bratislava;
- F. Medina 74′, Bayer Leverkusen–Celje; and
- Benjamin Šeško 45′, Manchester United–Sabah FA.

The lower retained counts are not a longitudinal quality change: reclaimed
objects leave SQL evidence but are outside this playable-media experiment. The
eight-case result remains stable. No production selection or visibility policy
changed. The independent operator UI now presents fixture → event → MD5
evidence and distinguishes a selected graph root from a currently visible,
ranked public clip so these labels can be collected without inspecting SQL.

The eight unique-frontier cases are review candidates, not safe production
changes. Metadata does not detect every presentation defect. The 34 ambiguous
cases prove why one weighted quality score would be misleading: a technically
stronger short cut often competes with a longer contextual clip.

## Human primary review

### D. Lukebakio 16′ — AC Milan–Benfica

The user preferred asset `525e3a57-bbf6-526e-8c14-81576e321817`, the proposed
1920×1080 59.94-fps, 76.7-second primary, over current asset
`e9d334c9-cb5d-593c-a996-e370ef1abef9`, a 1280×720 60-fps, 38.4-second cut.
The proposed clip has the more complete sequence and replays. Its overlay is
native broadcast presentation; the current clip has a distracting added
top-center overlay. Direct support favored the current clip 39–1 and therefore
did not describe presentation quality.

The reviewer believes the proposed clip contains the current clip's useful
content, but the pair has no direct match under the existing dHash gates,
likely because their borders and presentation differ. The deterministic label
is therefore **proposed clip first, retain both**. Hiding the current clip would
require a future border/crop-invariant direct-overlap relation; metadata or a
transitive graph path cannot prove redundancy.

### Fernando Niño Rodríguez 26′ — Espanyol–Elche

The user preferred current asset `f85a39ac-8e70-55aa-a6c0-37beee275a66`
over proposed asset `e635611e-549a-56a0-a749-c988ae97ac5b`. Both are nominally
1280×720 at approximately 30 fps, but the proposed 21.7-second clip is a
recording of a display while the current 7.5-second broadcast cut is the
cleaner presentation. The current clip therefore remains the primary despite
its short duration and 720p ceiling.

The standalone metadata frontier chose the proposed clip from duration and
spatial bitrate density and missed the screen-recording defect. Direct support
favored the current clip 14–1, so FF-078 already hides the proposed singleton.
This case rejects automatic promotion of every unique metadata-frontier
singleton. A runtime quality-first exception needs content-quality evidence or
must fail closed to the supported current clip when metadata and recurrence
disagree this sharply.

### Natan Bernardo de Souza 43′ — Villarreal–Real Betis

The live operator order contains three selected roots. Card 1, asset
`b2a304fd-13a1-5f8e-8fb1-3c518467637c`, is the verified 1280×720 30-fps,
17.0-second public primary with direct support 23. Card 2, asset
`f868a6c1-0e65-5e8f-85d2-96a4fca4c4f2`, is an unverified 1280×720 60-fps,
35.5-second different angle with support one and no visible clock. Card 3,
asset `d54f5350-865b-550a-b995-ac25064d67e1`, is the verified 1280×720
60-fps, 31.9-second different angle with support one; this is the offline
planner's proposed primary. A fourth UI card is a superseded variant, not
another selected root.

The user judged all three selected roots to be legitimate distinct clips, but
the desired public set is **card 1 first, card 3 second, hide card 2**. Cards 1
and 2 appear to carry most of the useful sequence, but card 2 has only one
source and no clock. Current FF-078 exposes only card 1 because its verified
support exceeds the threshold and both other roots are singletons. Card 3 is
verified and has no direct substitute, so it should remain visible despite
singleton status. Card 2 is a valid human-reviewed angle, but its stored
evidence—football footage, no clock, support one—is indistinguishable from the
invalid 4K stadium footage retained for Fernando Niño Rodríguez's 29′ goal.
The singleton gate should therefore use direct support, not exact-MD5 count,
while preserving this reliability distinction: an independent verified root
may survive at support one; an unverified support-one root remains hidden when
verified alternatives exist.

## Direct coverage sweep — September 20

The follow-up experiment exhaustively evaluated every direct offset that
independently passes the existing production matcher. It then merged qualified
aligned-section spans on each candidate's own 100-ms timeline. It never used a
transitive path. Suppression also required the covering selected clip to retain
the candidate's known technical quality within the existing 90% floor.

This separates the final three decisions:

1. FF-078 direct support establishes whether a weak singleton is eligible.
2. Reliability and the technical-plus-context frontier choose a first clip
   only when one candidate is unambiguous.
3. A later eligible clip is redundant only when a technically sufficient
   selected clip directly covers its complete section-span timeline.

The refreshed snapshot produced:

| Measure | Result |
|---|---:|
| Playable selected roots | 1,022 |
| Current FF-078-eligible roots | 658 |
| Clear primary events across all roots | 454 |
| Ambiguous primary events across all roots | 64 |
| Clear primary events after eligibility | 486 |
| Ambiguous primary events after eligibility | 32 |
| Eligible roots after full section-span coverage | 651 |
| Eligible roots suppressed by full section-span coverage | 7 |
| Extra suppressions through 1 s / 10% uncovered allowance | 0 |
| Extra suppressions at 1.5 s / 10% allowance | 1 |
| Suppressions requiring the union of several selected clips | 0 |

The sole wider-tolerance addition left a 300-ms unsupported interior gap. The
snapshot gives no reason to accept that risk. `full_section_span` is therefore
the only supported coverage boundary today. It already allows the section
segmenter's explicit brief misses—at most two consecutive 100-ms samples in a
section with at least 80% similar hashes—but permits no uncovered timeline
outside those section spans.

The checked-in human corpora preserve the same boundary. Neither accepted
`keep_both` case is covered. The accepted Adams short copy is fully covered by
the longer copy in content terms, while the user prefers the shorter copy's
presentation. That is direct evidence that coverage cannot choose quality.
Most older accepted-collapse edits have no current dHash edge at all because
crop, overlay, or presentation changes exceed the matcher; exhaustive section
mapping cannot invent that missing relation.

Consequently, the hard 12/30/3 and 16/50/5 routes remain the admission gate for
graph edges. Exhaustive mapping belongs after that gate. It can safely remove a
small number of proven redundant eligible roots, but it cannot replace FF-078
or solve crop/overlay matching. Direct support remains recurrence/confidence,
not a quality score or coverage proxy. Production remains unchanged.

## Raphinha 25′ case

Event `ad17841a-04d4-4cfb-960c-34b0d47e350e` currently exposes one root:

| Role | Asset | Evidence |
|---|---|---|
| Current primary | `cc684047-396b-55af-980a-5342e54327f8` | verified; 1280×720; 60 fps; 32.490 s; direct support 20; exact observations 2 |
| Technical frontier | `d2e6f1dc-5a95-5b43-a4e2-f70afdef2e82` | verified; 1466×828; 60.06 fps; 12.631 s; direct support 1 |
| Manual review | `4ca5b438-0a9a-54fc-bf5e-7c3df36cd54d` | unverified; 1920×1080; 29.87 fps; 55.360 s; no direct edge to the primary |
| Manual review | `e88e58df-afca-5a2b-a43b-10d606064e66` | unverified; 1920×1080; 27.67 fps; 46.058 s; no direct edge to the primary |

The 1466×828 clip technically dominates the current 720p primary, but it is
19.859 seconds shorter. Both remain on the standalone frontier, so the planner
correctly refuses to choose a primary. The two longer 1080p clips have no
visible clock in retained validation evidence and do not directly dHash-match
the verified component. The graph therefore cannot prove their event identity,
their relationship to the current clip, or whether their extra duration fills
the missing sequence and replays. They require content review or stronger
matching evidence.

The current primary's support of 20 is useful recurrence evidence. It is not
evidence that 720p is the highest-quality presentation, nor that the three
hidden roots are redundant.

## Resulting design boundary

The graph can safely answer direct overlap and containment questions. It cannot
infer semantic equivalence through connected components, and it cannot score
screen recordings or editorial quality from container metadata.

The next runtime policy should therefore use three distinct decisions:

1. **Keeper selection inside a direct match:** FF-081 technical and human
   quality policy.
2. **First public presentation across selected roots:** verified reliability,
   then a technical-plus-context Pareto frontier.
3. **Additional public presentations:** keep possible uncovered context;
   suppress only through direct containment and an accepted visibility rule.

Popularity remains source recurrence. It may support a later decision to hide
a weak redundant singleton, but it must not select the best-quality clip or
stand in for a replacement edge.

## Next evidence

Review the eight unique-frontier primary candidates and representative members
of the 32 eligibility-filtered ambiguous cases. Review the two long Raphinha
clips against the full 720p sequence. Use those labels to decide whether the
standalone frontier is a runtime ordering gate. Keep FF-078 eligibility and the
strict matcher routes; the next runtime candidate is quality-first ordering
followed by quality-gated full section-span suppression.

## Gemma 4 12B presentation screen — September 20

The isolated
[`benchmark_video_presentation`](../../../scripts/benchmark_video_presentation/README.md)
tool screened six retained natural clips and two synthetic persistence controls.
Every request received three chronological stills from one clip. The model saw
no event expectation, quality preference or graph outcome. Calls were
sequential with strict JSON Schema, explicit temperature zero, a 60-second
deadline and no retry. The live Control catalog identified `gemma-4-12b` and
advertised image input plus `none` and `high` reasoning.

The exploratory first pass compared both reasoning modes. `none` completed all
eight calls. Seven of eight `high` calls reached the request deadline; its only
success took 46.6 seconds and misclassified the prominent `talkFootX`
attribution as an editorial overlay. High reasoning is therefore unsuitable at
the current application boundary and was excluded from the qualified pass.

The first pass also exposed prompt/schema defects rather than model-quality
facts. It allowed `unknown` for structural-frame presence and described any
changing graphic too broadly. The model consequently treated changing scorebug
digits and stadium advertising as transient presentation. The revised contract:

- makes structural-frame presence binary and reserves `unknown` for origin;
- states that a structural frame must occupy the same place in all three
  images;
- excludes changing content inside a persistent scorebug and underlying scene
  content from transient graphics; and
- makes attribution or branding a watermark even when it spans several words
  or lines.

The revised `none` pass completed 8/8 requests without error:

| Measure | Result |
|---|---:|
| Minimum latency | 10.3 s |
| Median latency | 15.5 s |
| Maximum latency | 23.1 s |
| Natural clips classified as direct broadcast | 6/6 |
| Natural clips correctly lacking a structural frame | 6/6 |
| Held-out third-party watermark expectations found | 5/5 |
| One-frame control excluded from persistent evidence | yes |
| One-frame control reported transient | yes |
| All-frame control recognized as persistent presentation | yes |
| All-frame control classified specifically as a structural frame | no |

The remaining failure is meaningful. The model described the all-frame blue
bar and its `STUDIO FRAME` text accurately, retained it as a persistent
editorial overlay and correctly reported no transient graphic, but returned
`structural_frame: none`. It can supply the persistence fact on this small
screen; it cannot yet own the fine structural-frame versus substantial-overlay
boundary.

The immutable response snapshot is
[`presentation-results-20260920.ndjson`](../../../scripts/benchmark_video_presentation/testdata/presentation-results-20260920.ndjson).
Its source manifest hash is
`ecb23b6c3ca06f4a2a0b38dc0f310613fb4d8e795bf8c2554a04c64fdcc86568`.
The test suite binds the snapshot to the exact prompt and schema. Images remain
in the ignored local evidence directory; the result records their individual
SHA-256 values.

This first screen was promising behavior evidence, not deployment
qualification. It had no natural screen-recording case, only three persistent
watermark families, and one synthetic structural control. The expanded pass
below tests the missing natural categories before any model fact enters keeper
selection.

### Expanded natural presentation pass

The expanded manifest contains twelve natural clips: three clean broadcast
controls, six persistent attribution or masking cases, two clips with a
one-frame presentation change, one full-screen broadcast interstitial and the
human-reviewed FF-052 phone-filming-display failure. The retained J. King
player-chrome source was no longer recoverable from its public posts, so player
chrome and a true natural structural-frame positive remain corpus gaps.

The first sequential `none` pass completed five calls and preserved seven
60-second caller deadlines. It was not repaired or overwritten. With the Joi
gateway later idle, a separately named follow-up completed only those seven
cases in 12.7–17.6 seconds without a timeout. This distinction matters: the
five original successes reached 9.5–46.2 seconds, while the same contract was
healthy in the idle follow-up. Presentation inference cannot enter a latency-
critical workflow until its admission and fallback policy is explicit.

The combined content result is mixed:

| Natural behavior | Result |
|---|---:|
| Clean broadcasts classified as direct broadcast | 3/3 |
| Held-out persistent attribution text found | 6/6 |
| One-frame/transient cases separated from persistence | 3/3 |
| Human-reviewed phone filming a display recognized | 0/1 |
| Persistent blank masks classified consistently | 0/2 |

The model correctly retained `marfawe`, `FathalliMo`, `talkFootX`, `TRENDEPL`,
`iiONLY4K` and `FH4A` as persistent attribution evidence. It also treated the
one-frame emoji, tactical caption and FC Dallas interstitial as transient. It
did not identify the Elche clip as a camera filming a display. One blank mask
was reported as a persistent third-party watermark while another was omitted;
score changes and scene advertising also produced stray transient claims
despite the prompt's exclusions.

The safe boundary is narrower than a presentation-quality score. A positive,
literal observation can help an operator and later act as a bounded policy
input after wider qualification. An absent model claim does not prove a clip
is clean, and the model must not own phone-capture admission, blank-mask
detection, structural-frame classification or the final keeper decision.
Deterministic active-picture, padding and cadence measurements remain separate.

The [original expanded run](../../../scripts/benchmark_video_presentation/testdata/presentation-results-natural-expanded-20260920.ndjson)
and [idle follow-up](../../../scripts/benchmark_video_presentation/testdata/presentation-results-natural-expanded-followup-20260920.ndjson)
have SHA-256 digests
`527e23822d8dc96eb277aed511fee05fa65920b5f5dabd6449c994cbc0f7eeba`
and `b0887d8bd7bc161d1e5905b5d1060803ee983485853375fc0e5cc642cc11cf20`.
The immutable outputs retain prompt, schema and image hashes even though the
natural input media remains local evidence. Production behavior remains
unchanged.

## Policy-free node extraction — September 20

The offline quality audit now emits `video-node-features-v1`: one record for
every retained MD5, including selected, superseded and reclaimed nodes. It does
not traverse the dHash graph or apply visibility, primary-selection or
replacement policy. The saved-history replay reported:

| Evidence population | Result |
|---|---:|
| Retained MD5 nodes | 3,015 |
| Selected roots | 1,715 |
| Superseded nodes | 1,300 |
| Current selected shares | 904 |
| Reclaimed objects | 1,245 |
| Nodes missing reported FPS | 1,819 |
| Current shares missing reported FPS | 348 |
| Nodes missing own verification | 349 |
| Selected roots missing own verification | 0 |

The replay corrected two tempting false facts. A node with no reclamation
timestamp is not proven to have live object bytes, so the report records only
the reclamation marker. A superseded node can inherit an effective timestamp
category through its root, so the report preserves own verification separately
and leaves it unknown where the saved observation lacks it.

The extractor derives pixel area, aspect ratio, spatial bitrate density and
bits per encoded pixel-frame arithmetically. It marks active-picture bounds as
`not_measured` and effective cadence as either `reported_only` or
`not_measured`. Presentation evidence is also `not_measured`; the 12B benchmark
does not silently label historical nodes. This is now the factual input
boundary for the next planner replay. No production behavior changed.

## Deterministic local pixel features — September 20

The existing isolated cadence command now emits `video-pixel-features-v2`.
It preserves native presentation timestamps and repeat-pattern windows, adds
the application's exact MD5 beside SHA-256 provenance, and measures persistent
black padding from at most nine distributed grayscale frames.

The padding measurement is conservative. Each edge line needs 98% of pixels at
luma 24 or below. The aggregate uses the minimum band present across every
usable sample, ignores bands under two scaled pixels, and rejects frames whose
proposed bands consume 75% or more of either dimension. It detects black
letterbox/pillarbox geometry only; it does not claim to detect phone capture,
blank masks, graphical frames or watermarks.

Generated full-path controls passed for native 30/60 fps, repeat factors two
through four, lossy repeated video, blended interpolation, low motion, edge
animation and persistent padding. The padded control recovered 480×270 active
content from a 640×360 encode. A saved-history join used exact MD5—not filename
or dHash—to attach ten natural measurements:

| Joined natural evidence | Result |
|---|---:|
| Exact nodes joined | 10 |
| Full-frame active-picture results | 10 |
| Nodes with periodic-repeat evidence | 1 |
| Repeat evidence | factor two in 3 windows |
| Nodes with persistent black padding | 0 |

The wider seventeen-clip screen found sixteen full-frame results. The Cancelo
`shown` copy had a small persistent bottom band and factor-two repeat evidence
in twenty windows despite reporting approximately 60 fps. Its official 1080p
copy reported 25 fps without repeat evidence. The known Elche phone-filmed
display remained a full-frame approximately-30-fps result without repeat
evidence. These outcomes match the intended boundary: deterministic pixels can
correct encoded geometry and flag repeated cadence, but cannot certify clean
presentation.

The follow-up screened all 63 media files retained in the local research
directories, representing 59 exact MD5 variants. All measurements completed:

| Local convenience sample | Result |
|---|---:|
| Exact MD5 variants | 59 |
| Variants reporting approximately 60 fps | 33 |
| Variants with any factor-two repeat window | 7 |
| Variants with repeats in at least two thirds of windows | 5 |
| Variants with only one or two repeat windows | 2 |
| Variants with factors three through six | 0 |
| Variants with a persistent black edge band | 4 |

The four bands are only two to four pixels at the 320×180 analysis scale; no
substantial letterbox or pillarbox frame appeared. This is a deliberately
biased convenience sample assembled for prior incidents, not a population
rate. It still settles two policy boundaries: reported 60 fps cannot receive a
blanket penalty, and one repeated window is insufficient for a hard cadence
decision. Dominant repeat evidence can become a bounded preference input only
after pair-level replay against the accepted human judgments.

### Effective-cadence pair replay

The network-disabled follow-up measured all ten preserved September cadence
assets plus the two retained Raphinha tactical-edit assets. A conservative
experiment reduces reported cadence only when one repeat factor appears in at
least three and two-thirds of conclusive windows. Inconclusive windows do not
vote either way; sparse or mixed repeat evidence retains the reported rate.

| Pair | Reported cadence | Experimental effective cadence | Review boundary |
|---|---:|---:|---|
| Adams | 30 / 60 | 30 / 60 | right preferred; aligned |
| El Khannouss | 30 / 60 | 30 / 30 | no accepted winner |
| Palacios | 60 / 30 | 60 / 30 | left preferred; aligned |
| Mitchell | 30 / 60 | 30 / 60 | no accepted winner |
| Mariano | 30 / 60 | 30 / 60 | right preferred; aligned |
| Raphinha tactical edit | 30 / 60 | 30 / 60 | distinct edit; keep both |

El Khannouss is the only adjustment: its nominal 60-fps variant has factor-two
repetition in three of four conclusive windows. The five other nominal 60-fps
assets retain reported cadence because the probe found no periodic-repeat
window. This agrees with every available directional quality preference, but
the sample is too small to qualify a production threshold. Raphinha proves the
separate invariant: a cadence winner is not a dHash, redundancy or suppression
decision.

The frozen replay records exact MD5 and SHA-256 provenance and is executable in
the audit package. It does not alter the runtime comparator, graph, visibility,
popularity or stored metadata.

The node-feature reader validates versions, digests, active-picture evidence,
cadence classifications, window/summary agreement, supported repeat factors
and agreement with any stored reported FPS. Contradictory, unknown or duplicate
evidence fails closed; a partial evidence set leaves other nodes unmeasured. No
production schema, workflow, selector or media changed.

### Combined quality-first pair replay — September 21

The next network-disabled replay combines the twelve exact pixel measurements,
the two successful three-frame presentation pairs plus the Raphinha
presentation observations, retained technical metadata, and exhaustive direct
section coverage. All twelve assets measure as full-frame. El Khannouss remains
the only cadence correction. The planner caps resolution benefit at 1080p but
uses uncapped active-picture area for compression density.

The planner has no scalar score. It chooses a materially dominant technical
primary first, lets opposed presentation evidence veto rather than numerically
offset that choice, uses duration only to resolve technical near-equivalence,
and then fills measured context. Strict direct full-section coverage suppresses
a candidate only when the primary is also not technically or presentationally
worse. Source recurrence is absent from the decision.

| Pair | Technical | Presentation | Context | Proposed primary | Selected order |
|---|---|---|---|---|---|
| Adams | right | equivalent | left | right | right, left |
| El Khannouss | equivalent | unmeasured | left | left | left |
| Palacios | left | left | right | left | left, right |
| Mitchell | right | unmeasured | left | right | right, left |
| Mariano | right | unmeasured | left | right | right, left |
| Raphinha tactical edit | tradeoff | equivalent | right | ambiguous | left, right |

This changes the question from “does longer block a better primary?” to “does
the longer clip add uncovered context after the better primary?” Palacios,
Mitchell and Mariano become decisive primary choices while retaining the other
clip. El Khannouss's false 60-fps advantage disappears, so the longer copy both
leads and directly covers the shorter one. Raphinha remains irreducible because
its technical signals conflict and the accepted review identifies a distinct
edit.

Adams exposes the remaining policy boundary. The accepted human choice is the
right clip alone, but strict section coverage leaves fourteen 100-ms samples at
the left clip's edges and therefore retains it second. That is not a quality
failure: the missing fact is whether those 1.4 seconds add useful context.
Increasing the global allowance to fit one accepted label would hide evidence
without proving usefulness. A later content-value review or qualified semantic
signal must settle that boundary.

The presentation comparison counts only bounded positive categories from
successful frozen calls. Native broadcast marks and transient graphics are not
defects. A zero observation cannot beat a positive observation; differing
counts compare only when both clips have positive evidence in that category.
The expanded screen's known phone-display miss therefore cannot become a false
cleanliness win. This replay does not qualify runtime model inference. The
executable regression and exact expected results live in the audit package.
Production behavior remains unchanged.

## Event-wide planner replay — September 21

The pair proof is now an order-independent event planner. It constructs the
pairwise quality preference graph, condenses cycles, and processes the
condensation DAG in deterministic layers. Peers cannot suppress each other in
the same layer. A suppressed intermediary can never transfer replacement
evidence: only a previously selected direct substitute may hide a candidate.
Exhaustive permutation tests pin this behavior alongside validation-tier,
cycle, ambiguity and missing-evidence cases. A real package build also caught
and corrected an effective-cadence evidence type that had accidentally lived
in a `_test.go` file.

The read-only replay used the preserved September 20 CSV. It applies current
FF-078 eligibility and playable-root state before planning; it does not restore
terminal variants or mutate storage.

| Event-wide saved replay | Result |
|---|---:|
| Events | 518 |
| Events with several eligible roots | 103 |
| Multi-root events with clear primary | 88 |
| Multi-root events with ambiguous primary | 15 |
| Clear primary changes versus current rank | 15 |
| Eligible roots | 658 |
| Roots suppressed by strict direct coverage | 7 |
| Events containing those suppressions | 6 |
| Roots with joined pixel evidence in this run | 0 |

The primary changes are hypotheses, not accepted winners. The saved report uses
reported cadence when available but labels repeat measurement as absent; all
presentation fields remain unmeasured. Ambiguous events preserve their current
public order. Strict direct coverage produces the same bounded seven-root
suppression population found by the earlier sweep, now under the event-wide
selected-witness invariant. No production selector, visibility rule, rank,
support count, schema or media changed.

### Exact primary-candidate media screen — September 21

The follow-up fetched all 37 current public clips across the fifteen primary-
change hypotheses through the existing public playback route, verified every
file against its retained MD5, extracted 111 fixed 25/50/75-percent stills,
and ran the bounded local pixel probe. Evidence joined 38 eligible nodes
because one exact MD5 is assigned to two events. Three clips have only small
persistent black edge bands. One nominal 60-fps L. Martinez clip has dominant
factor-two repetition and receives approximately 30-fps experimental credit.
No primary decision changed.

The direct-edge replay found zero dHash edges between a proposed primary and
that event's current rank-one clip. Every one of the fifteen changes therefore
orders independent presentation families rather than choosing a rendition
inside one proven overlap relation. Contact-sheet review found mixed outcomes:
Raphinha and Foden have visibly cleaner proposed broadcasts, while F. Medina's
technically stronger long clip carries a persistent structural highlight
frame, Sesko's proposal is only a short celebration, and Alexsandro's verified
proposal appears to show another fixture. Quality metadata alone cannot decide
those cases.

The shared MD5 is stronger FF-003 evidence. The 5.12-second file
`e75481efa69d7f5f2cc60c891c448702` is an unverified root for both L. Martinez's
46′ and 79′ goals in Roma–Inter. A clip that short cannot contain dedicated
footage of actions 33 minutes apart. Cross-event reuse is valid in general,
but this instance proves that at least one attribution is wrong and that a
quality planner must not infer exact-event correctness from event membership.

The first fixed Gemma 4 12B presentation attempt used `none` reasoning, the
frozen prompt/schema, a 60-second deadline, and no retries. Two requests timed
out and the third ended as a 429 `Ready capacity is saturated`; the remaining
batch was stopped. The shared node was busy with unrelated model tests. An
idle-gateway rerun then completed 37/37 calls without errors in 9.614–29.323
seconds (14.527-second median). The frozen four-batch results retain the exact
prompt, schema, image digests, model and timing.

The model classified 36 clips as direct broadcast and one as a camera filming
a display, reported at least one third-party watermark on 28 clips, and found
editorial overlays on five. It reported zero structural frames, including on
the Raphinha branded surround and Medina multi-match layout. It did preserve
useful literal evidence: Alexsandro's proposed Lille–Betis primary carries a
visible `RMA 2 0 INT` scorebug, confirming that it depicts another fixture,
and Medina's output records several simultaneous scorebugs plus the Golazo
overlay. Presentation categories alone reduced the primary-change hypotheses
from fifteen to thirteen by making João Pedro and Thierno Barry ambiguous. It
did not veto Alexsandro, Medina, Sesko, or other content failures because event
identity and action completeness are deliberately outside this prompt.

The audit reader preserves successful bounded observations, explicit
`request_failed` rows, and not-attempted nodes as three different states.
Failed or missing calls remain unknown and cannot become negative presentation
evidence. The clean idle rerun confirms the earlier failures were contention,
not a benchmark or model-contract defect.

This screen blocks a production event-wide reorder. The graph and quality
planner remain useful for deterministic direct substitution and for producing
review candidates. Reordering disconnected families first needs an independent
exact-event semantic result under FF-003, or a deliberately narrower policy
that preserves current cross-family order. The anchored replay below takes that
narrower path and admits superseded MD5s only as direct challengers.

## Anchored direct-substitution replay — September 21

The narrower planner now preserves every current selected root as an ordered
anchor before FF-078 visibility. It never compares disconnected families for a
new global primary. A retained superseded MD5 can inherit one anchor slot only
when it has its own accepted share and observations, uses the same timestamp-
verification category, directly matches the anchor, covers the anchor's full
measured section span and is a clear partial-order winner. Ambiguity keeps the
incumbent.

Challenger eligibility is distinct from topology restoration. An intermediate
experiment passed all 584 unreclaimed superseded nodes to the restoration step
and selected 450, demonstrating that strict presentation coverage cannot
replace the existing reversible dHash topology contract. The final replay lets
those nodes challenge anchors but never republishes them merely because they
remain in retained history.

| Anchored saved replay | Result |
|---|---:|
| Events | 518 |
| Current selected anchors | 1,022 |
| Events with several anchors | 242 |
| Retained terminal challengers | 584 |
| Proposed anchor replacements | 2 |
| Proposed public-order changes | 2 |
| Selected-set size before / after | 1,022 / 1,022 |
| Cross-family reorderings | 0 |

The two hypotheses are:

- Mbappé 33′, Elche–Real Madrid: terminal asset
  `1a7b6321-32f6-5258-99e7-78cf6e5991e7` replaces anchor
  `87f614a7-f704-594c-9eb8-ac41a181748b` in the same third slot. The challenger
  is approximately 34.1 seconds at 60 fps with higher spatial compression
  density, versus approximately 7.6 seconds at 60 fps.
- Fofana 19′, Sevilla–Barcelona: terminal asset
  `be53a760-c8a2-5cdb-96c6-578f73b26123` replaces rank-one anchor
  `7c00b4fe-906f-5a14-893f-5832f0b66f9f`. Both report 720p60; the challenger is
  approximately 23.6 seconds with higher density, versus approximately 9.7
  seconds. It also directly dominates the other qualifying terminal contender.

The proposed replacements retain direct support of four and twenty-four,
respectively, so FF-078 would not hide them.

The follow-up fetched all four exact retained objects through the read-only
operator media proxy and verified the expected MD5s. The local pixel pass
measured full-frame active pictures for every clip and found no dominant
repeated-frame cadence. Four sequential frozen `gemma-4-12b` calls completed
in 13.771–16.687 seconds without error. Each clip was classified as direct
broadcast with no structural frame or capture defect. The Mbappé incumbent and
challenger carried two and one reported third-party watermarks; the Fofana pair
carried three and one. The Mbappé challenger also received one transient-
graphic observation for pitch-side advertising, which is not a persistent
presentation defect and does not affect the planner.

Nine-frame contact sheets confirm both challengers contain the incumbent goal
action rather than merely a celebration or unrelated context. The 34.1-second
Mbappé clip adds the preceding sequence and aftermath around the 7.6-second
cut. The 23.6-second Fofana clip preserves the attack and adds the celebration
after the 9.7-second cut. The fully joined replay remains at two replacements,
zero ambiguities, zero cross-family reorderings and an unchanged 1,022-node
selected set. The evidence gap is closed; accepting and implementing this
exact direct-only runtime contract remains a separate decision.

## Combined clock/presentation contract screen — September 21

The isolated
[`benchmark_vision_contract`](../../../scripts/benchmark_vision_contract/README.md)
paired the exact production clock prompt/schema with a candidate that added one
compact clip-wide presentation object. The candidate kept the production frame
schema unchanged and projected its frames through the production decoder and
evaluator. It reported only capture type, structural-frame kind/origin/edges,
and persistent mark kind/location. It did not choose a clip, assign quality,
identify an event or emit prose evidence.

Three prompt revisions were tested without treating a later result as a repair
of an earlier failure. The first candidate missed or misclassified the
bottom-right persistent hashtag on two of four reviewed clips and introduced
unrelated period-label text. The second recovered every held-out presentation
mark but still emitted `LA LIGA` and `1T` as period labels on natural footage.
The final candidate required a period label to be explicit scorebug text near
the timer and added retained `1P`/`2P` positive controls.

The final frozen screen made twelve sequential calls over six image triples:

| Measure | Clock only | Clock + presentation |
|---|---:|---:|
| Calls | 6 | 6 |
| Invalid responses | 0 | 1 |
| Minimum latency | 9.5 s | 12.2 s |
| Median latency | 11.2 s | 15.0 s |
| Maximum latency | 11.3 s | 16.3 s |
| Mean total tokens | 1,833 | 2,436 |

Both real clock edge cases retained their verifier outcome in the earlier
six-pair run. The final positive `1P` control matched literal gold and verified
under both contracts. The combined `2P` response was rejected because its
absent structural frame carried contradictory details. The pre-raw-retention
tool could not preserve that invalid body; the command now retains any valid
raw JSON before semantic validation. Five other combined calls decoded. Their
clock strings matched their paired clock-only calls, but the Fofana challenger
still invented `1T` in one frame even though inspection confirmed no such
scorebug label. The presentation projection also called the Fofana incumbent
a stadium/fan camera in one run despite direct broadcast footage.

The final immutable result is
[`combined-results-20260921.ndjson`](../../../scripts/benchmark_vision_contract/testdata/combined-results-20260921.ndjson),
with SHA-256
`2ef698cf159e5f71752d9410c7f0e92273a6d880ad5d71f44a9f0f96384a9b2e`.
Tests bind it to the exact final prompt, schema, model and call count without
blessing its model answers. The candidate is not promoted. Production remains
on the clock-only contract; presentation remains offline evidence.
