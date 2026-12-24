# Design and implementation audit archive

These are point-in-time evidence snapshots. They are not active punch lists.
Every surviving finding must have a stable disposition in
[`todo.md`](../../todo.md), and any old claim must be verified against current
code before work begins.

- [ESPN final fixture holds — December 24](./espn-terminal-holds-2026-12-24.md)
  — twelve remaining archive disagreements, including two score corrections.
- [Qwen and Gemma scorebug comparison — December 9](./qwen-gemma-clock-comparison-2026-12-09.md)
  — same-frame OCR, clip verdicts and sequential gateway latency; no production model change.
- [Control OCR observation-revision handoff — November 25](./control-ocr-observation-revision-handoff-2026-11-25.md)
  — effective-runtime revision ownership, current manual-guard limits,
  replica/request binding and the production activation gate; no Control change.
- [ESPN multi-day comparison — October 30 through November 9](./espn-multiday-campaign-2026-10-30.md)
  — bounded rolling fixture discovery, repaired collector, resource limits and
  runtime acceptance for the second provider comparison campaign.
- [ESPN weekend results — October 26](./espn-weekend-results-2026-10-26.md)
  — final incident parity across thirteen fixtures, delivered timing and
  concrete parser/transport findings from completed recordings.
- [ESPN provider and enrichment evaluation — October 23](./espn-provider-evaluation-2026-10-23.md)
  — verified public endpoints, retained rich incident/shot/statistic evidence,
  parser corrections, identity migration boundary and the isolated weekend trial.
- [CDN denial and discovery gaps — October 15 UTC](./cdn-and-discovery-gaps-2026-10-15.md)
  — Brunner's two geographic-denial source objects, Keita's three ineligible
  candidates, and separate shared-search budget exhaustion after OCR recovery.
- [Quality-first video presentation planning — 2026-09-19](./video-presentation-planning-2026-09-19.md)
  — current FF-078 visibility replay, technical/context Pareto frontiers,
  graph-aware suppression, and the Raphinha primary ambiguity; offline only.
- [Gemma 12B literal-period qualification — September 18 UTC](./gemma-12b-period-prompt-2026-09-18.md)
  — failed normalized-label and near-zero trials, then a complete 39-call
  exact-runtime screen for literal labels at temperature zero.
- [Control OCR admission handoff — September 18 UTC](./control-ocr-admission-handoff-2026-09-18.md)
  — source diagnosis, bounded-overtaking handoff and completed public Joi
  fairness acceptance without application deadline or concurrency changes.
- [Restored Gemma 12B validation — September 18 UTC](./gemma-12b-restored-validation-2026-09-18.md)
  — restored model availability, natural/synthetic field checks, prompt gaps
  and the original four-client admission timeout.
- [Gemma E4B vision trial — September 18 UTC](./gemma-e4b-vision-trial-2026-09-18.md)
  — ten completed calls, invented period/clock evidence, and the unresolved
  replacement for production's retired 12B model pin.
- [Running stoppage period failure — 2026-09-17](./running-stoppage-period-2026-09-17.md)
  — Gueye's false rejection, July 28 origin, four-boundary probes, and 82
  historical candidate posts with the same first-half failure signature.
- [Period-label recognition — 2026-09-17](./period-label-recognition-2026-09-17.md)
  — Barcelona's false admissions, 52 isolated model calls, retained label errors,
  and the v3 unsupported-offset fix with saved-evidence replay.
- [Clock-normalization implementation — 2026-09-15](./clock-normalization-implementation-2026-09-15.md)
  — v2 historical replay, fixed-image prompt comparison, evidence compatibility
  and remaining OCR limits.
- [Frozen-clock policy screen — 2026-09-15](./frozen-clock-policy-2026-09-15.md)
  — saved-data comparison, Nico wrong-time counterexample and period-end lower bounds.
- [Clock-field failure frequency — 2026-09-14](./clock-field-frequency-2026-09-14.md)
  — retained observations, changed offline verdicts and parser-fix boundaries.
- [Broader clock-tolerance review — 2026-09-12 UTC](./clock-tolerance-broader-review-2026-09-12.md)
  — original-media review, useful replay losses and the running-clock/allowance defect.
- [Offline clock-tolerance comparison — 2026-09-12 UTC](./clock-tolerance-2026-09-12.md)
  — saved observations, agreement tradeoffs and unchanged compilation limits.
- [Assigned versus direct source support — 2026-09-13](./video-direct-support-2026-09-13.md)
  — fixed-selection comparison, 278 attributable events, conditional restored
  scores, one additional visible clip, and non-additive support semantics;
  offline experiment only.
- [Exact and assigned source support — 2026-09-12](./video-popularity-2026-09-12.md)
  — offline historical count reconciliation, actual-planner restoration
  projections, ambiguous support affecting singleton visibility, and the
  separate keeper-quality/ownership/ranking contracts; no policy change.
- [Direct-match restoration experiment — 2026-09-12](./video-restoration-2026-09-12.md)
  — all-order Mastantuono regression, saved-corpus topology replay, and the
  validation/transaction/visibility boundaries for reversible selection;
  offline only, not a production repair plan.
- [Mastantuono second-goal bridge removal — 2026-09-11](./mastantuono-bridge-removal-2026-09-11.md)
  — exact non-transitive match triangle, wrong incumbent consolidation,
  adjacent-clock admission, and persistent misattribution after removal.
- [Completed MLS search/recovery audit — 2026-09-10 UTC](./mls-search-recovery-2026-09-10.md)
  — full usable-search recovery, public clip outcomes, 429 reset evidence,
  bounded candidate failures, and the next shared-admission design boundary.
- [Twitter search-window experiment — 2026-09-10 UTC](./twitter-search-window-2026-09-10.md)
  — offline moving/fixed timestamp comparison, pre-observation and partial-scan
  counterexamples, real-loop conformance, and remaining coverage/cost limits.
- [Pre-rollout evidence — 2026-09-08](./pre-rollout-evidence-2026-09-08.md) —
  vision timeout/admission burst, deferred-fixture shadow contamination,
  durable download classification, and preserved cadence/variant review data.
- [Natural cadence-pair review — 2026-09-08](./video-cadence-review-2026-09-08.md)
  — five preserved FF-081 first-loss pairs, presentation and motion-cadence
  evidence, executable policy snapshots, and unresolved replacement choices.
- [Aligned-section overlap experiment — 2026-09-08](./video-overlap-review-2026-09-08.md)
  — shared sections, unmatched edges/interior gaps, preserved keeper judgments,
  saved-corpus evidence, and limits of coverage-based replacement.
- [Picture-quality pilot — 2026-09-09](./video-picture-quality-2026-09-09.md)
  — measured BRISQUE baseline, noise/aggregation failure cases, tentative
  Palacios/Mariano preferences, and the separate Demirović compilation boundary.
- [`design-audit.md`](./design-audit.md) — 2026-06-30 analysis that motivated
  the Go rebuild.
- [`workflow-audit-2026-07-09.md`](./workflow-audit-2026-07-09.md) — early
  ingest and monitor comparison.
- [`api-football-audit-2026-07-09.md`](./api-football-audit-2026-07-09.md) —
  early vendor-adapter comparison.
- [`design-improvements-2026-07-23.md`](./design-improvements-2026-07-23.md) —
  intermediate smoke-test improvement backlog.
- [`audit-2026-07-26.md`](./audit-2026-07-26.md) — implementation versus the
  target plan.
- [`audit-2026-08-05.md`](./audit-2026-08-05.md) — Go/Python behavior and
  documentation comparison.
- [`audit-2026-08-13.md`](./audit-2026-08-13.md) — comprehensive pre-cutover
  audit.
- [`audit-2026-08-15.md`](./audit-2026-08-15.md) — cutover-evening production
  readiness audit.
- [`audit-2026-08-17-codex.md`](./audit-2026-08-17-codex.md) — independent
  code-first audit, production-log validation, prior-finding disposition, and
  staged cleanup plan.
- [`provider-integrity-shadow-2026-08-31.md`](./provider-integrity-shadow-2026-08-31.md)
  — FF-075 production shadow corpus, false-trip classification, and enforcement
  gate.
- [`video-quality-2026-08-31.md`](./video-quality-2026-08-31.md) — FF-081
  retained dHash graph reconstruction, arrival replay, total-order comparison,
  and visual bridge review.
