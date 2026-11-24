# Live media cost, processing and visibility baseline — November 24, 2026

**Result:** completed histories confirm repeated paid retrieval and repeated
OCR of identical files. Observation reuse is the recommended first FF-114
implementation. Time windows need separate cost/recall acceptance; exact-upload
frequency is not a safe substitute for direct support in public eligibility.
This is read-only evidence, not a production change or an enabled new policy.
The [live-media proposal](../design/proposals/live-media-discovery.md) owns the design.

## Cohort and method

At **22:47:25 UTC**, SQL found 21 natural discovery checklists for events first
seen after the 18:04:24 paid-pacing release that day. All had completed fifteen
usable scans with `assets_surfaced`. They reserved 1,131 provider calls, with
ten unavailable outcomes. Calls per event ranged from sixteen to 150; the
median was 25. These are durable adapter-call reservations, not invoices or
proof of exactly one physical HTTP transmission per reservation.

Seven completed histories were selected for detailed inspection: the original
Deniz Gül baseline, the singleton case and five Real Madrid events with larger
or overlapping workloads. This deliberately overrepresents high-volume events;
do not extrapolate its percentages to all fixtures or all days.

The inspector read complete Temporal histories through the internal UI's GET
API, linked activity completions to scheduled inputs, and retained only
sanitized measurements. Page receipts were deduplicated by event/request with
receipt-conflict checks. Candidate creation times were reconstructed from the
receipt timestamp and saved age, not from later database insertion times.
Raw file MD5 and encoded-media identity came from existing download/validation
results. No media bytes, provider searches or inference were requested.

An independent offline review reproduced the headline counts. Median uses the
mean of the middle pair for even samples; p95 uses nearest-rank. No raw tweet
text, signed locator, model image, credential or full history is in this report.

## Paid retrieval and processing sample

| Event | Calls | Parsed posts | Repeated video observations within event | Vision completions / distinct raw files | Median vision queue, min |
|---|---:|---:|---:|---:|---:|
| Deniz Gül 77′ | 44 | 880 | 183 | 40 / 40 | <0.01 |
| Lucas Da Cunha 29′ | 35 | 689 | 168 | 50 / 45 | <0.01 |
| Federico Valverde 50′ | 62 | 1,220 | 395 | 57 / 51 | 1.40 |
| Jude Bellingham 60′ | 150 | 2,940 | 1,294 | 130 / 117 | 10.94 |
| Kylian Mbappé 64′ | 150 | 2,984 | 1,989 | 80 / 76 | 12.15 |
| Kylian Mbappé 84′ | 55 | 1,100 | 177 | 86 / 85 | 16.30 |
| Vinícius Júnior 87′ | 150 | 2,945 | 2,103 | 82 / 80 | 16.62 |

The sample reserved 646 calls and committed 641 page receipts. Receipts contain
12,758 parsed posts, including 12,743 video observations. Within-event repeated
video IDs account for 6,309 observations, or 49.5% of that video inventory.
Across the seven events there were 4,892 distinct returned video IDs. Repeated
retrieval across events adds another source of paid duplication; each event's
candidate ownership and clock verdict must still remain separate.

At the provider's [published price](https://docs.twitterapi.io/pricing.md) of
$0.15 per thousand tweets, 12,758 items have a $1.9137 list-price estimate.
Parsed items are not reconciled billable items. No balance change, actual debit,
discount, total-day invoice or cost of unseen results was measured. Repeat
counts identify opportunity, not guaranteed savings from another query.

Bellingham, Mbappé 64′ and Vinícius reached ten pages in fourteen, fifteen and
fourteen scans respectively. The current scanner counts a capped scan as
usable; that does not establish complete enumeration. Bellingham acquisition
lasted 23.37 minutes and the workflow 50.55 minutes; corresponding Mbappé 64′
times were 21.31 and 48.44 minutes. The difference includes candidate draining,
not continuous searching or one long model request.

A 50-call ceiling would have cut seven of the 21 actual event operations,
including Gyökeres, Luis Milla and several Real Madrid goals. This does not prove
every call was useful, but it rejects selecting that ceiling from the first
44-call example alone. Retain the current ceiling until a cost/coverage policy
is explicitly chosen.

## Identical input work and event-specific verdicts

The seven histories contain **525 completed vision activities with 525 distinct
model request IDs**. Every completed activity's recorded Temporal attempt was
one. These acknowledged results do not enumerate attempts whose response or
activity completion was lost.

- There were 314 distinct raw file MD5s: 211 completions repeated file bytes
  already represented elsewhere in the sample, or 40.2% of completions.
- There were 494 distinct event/MD5 pairs. All 31 same-event repeats were
  scheduled after the earlier identical-file evaluation completed as rejected.
  They were not merely concurrent followers waiting on one current claim.
- There were 116 raw-MD5 groups shared across events. The 180 additional
  event/file pairs account for the rest of the repeated workload.
- Every repeated-file group had identical retained frame observations. Thirty-
  nine cross-event groups nevertheless had different event outcomes and
  different expected clocks. This supports observation sharing, not verdict sharing.
- Encoded-media fingerprints yielded 310 distinct identities. They are useful
  content evidence but do not replace an exact sampled-image cache key.

For example, raw MD5 `f4da45c493d7f471b351ce249dc18e5e` verified Valverde's
50′ event but was rejected for Mbappé 64′ and Bellingham 60′; Bellingham also
evaluated it twice. The observations were identical in all four evaluations.
Extracting once and evaluating each expected clock would preserve that distinction.

The aggregate vision schedule-to-start median was **657.352 s**, p95
**1,559.991 s**, and maximum **1,692.777 s**. These are durable Temporal queue
waits, not inference or Control admission durations. Repeated work contributed
to the load; this record does not prove that reuse removes every capacity limit.

The 211 repeated completions are not 211 guaranteed cache hits or a prediction
of 40.2% GPU-time savings. Actual image hashes and immutable runtime revisions
were not retained. Old evidence must not be seeded into a new cache as though
that provenance existed. Pure GPU execution time was not measured.

## Timing-window evidence limits

Later scans supplied thousands of new candidates; stopping after the first
clip or scan would discard observed intake. Across the sample, 911 candidates
were first received more than fifteen minutes after workflow start. This does
not prove they were posted after minute fifteen or would be missed by a final
bounded scan. A shorter horizon is an explicit product policy, not a proven
equivalent optimization.

An offline moving-floor check found nine later first-observed Bellingham
candidates older than the preceding scan's start minus sixty seconds. None of
the sampled later first-observed candidates was older than that prior start
minus 120 seconds. This is an observed discovery-age check, not a replay of
filtered requests or proof that two minutes bounds indexing delay.

The existing seen-ID shortcut often stops before enumerating all older matches.
Fully paging overlapping windows can return more posts than that shortcut.
Changing query bounds therefore needs a separate bounded live cost/known-ID
comparison; the [two-case filter test](./twitter-fixed-window-comparison-2026-11-24.md)
does not settle it. No extra paid acceptance ran for this baseline.

### Why the seen-tweet shortcut did not stop repeated paging

Current code tracks owned tweet IDs immediately, but three consecutive known
video IDs stop another page only when `AllowSeenStop` is enabled by earlier
ordered floor coverage. A cap or exhausted unavailable burst disables it.
Mbappé 64′ never reached the floor in fifteen ten-page scans. Of its 150 pages,
108 contained three consecutive known IDs; the coverage gate prevented stopping.
Tracking prevented repeated candidate work, not repeated retrieval.

An offline comparison kept the original first scan, scan times and recorded
pages, processed each retained page completely, and rebuilt the hypothetical
seen set from only retained candidates. Later scans then used relaxed stops:

| Rule on recorded pages | Pages retained / original | Candidate tweets retained / original | Omitted accepted duplicate rows |
|---|---:|---:|---:|
| Current history | 641 / 641 | 6,289 / 6,289 | 0 |
| Three consecutive known IDs without prior floor coverage | 383 / 641 | 6,184 / 6,289 | 28 |
| Entire video page already known without prior floor coverage | 428 / 641 | 6,279 / 6,289 | 1 |

The omitted candidates had duplicate, rejected or failed outcomes, not promoted
rows. That does not establish unchanged quality, retained variants, popularity
or future visibility: accepted duplicate evidence still affects support. Known
pages can precede unseen tweets. This does not predict a real query's changed
timing, returned inventory, charge or recall. No live requests were issued.
Retain the guard until an API-native interval/stop policy is tested; the three-
known heuristic alone does not prove complete enumeration. Private artifacts
are `relaxed-stop-counterfactual.json` and `relaxed-stop-outcomes.json` in the
same `corrected/` directory as the baseline.

## Public eligibility snapshot

At **22:56:01 UTC**, the same 21-event cohort had zero pending candidates and
68 publicly eligible clips under the current rule. A read-only counterfactual
applied alternative filters only to that current public set:

| Additional filter | Clips remaining | Events losing every public clip |
|---|---:|---:|
| None; current FF-078 | 68 | 0 |
| At least two direct supporting sources | 66 | 0 |
| Hide only unverified direct-support singletons | 66 | 0 |
| At least two exact-media sightings | 50 | 3 |

The exact-media minimum removes all current clips from Lucas Da Cunha 29′,
Højlund 55′ and Nusa 90+4′. Eighteen currently public clips have only one exact
accepted media sighting; only two have direct support one. These are different
tests. Matching-footage support can protect a higher-quality variant uploaded
once. The baseline does not visually adjudicate clip relevance or picture quality.

The two true public singletons remain the unverified Da Cunha clips identified
in the proposal. No policy was changed. This cohort does not establish the right
rule for low-volume fixtures or trusted incident-bound ESPN footage.

## Artifacts and next action

Private collector/analyzer source, inventory, per-event sanitized receipts and
vision results, terminal markers, analysis and public counterfactual remain in
Git/image-excluded `tmp/live-media-baseline.mr64Wz/`. Use its `corrected/` results:
the initial projection used wrong field names for candidate ages and request
correlation; it was preserved, corrected and reread. No provider/model call ran
in either attempt. Collector completion was explicit; no production data changed.

Implement observation reuse first after contract review. Keep live query bounds,
numerical lifetime and singleton policy as separately verified switches. Neither
another concurrency increase nor an arbitrary lower request cap is supported
by these measurements.
