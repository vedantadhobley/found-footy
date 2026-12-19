# Qwen and Gemma scorebug comparison — December 9 UTC

## Method

This is an isolated comparison, not a production rollout. Joi's public catalog
advertised image input for both `qwen4-35b-a3b` and `gemma-4-12b`. Each model
received the same three images per case, via the [fixed-image benchmark](../../../scripts/benchmark_clock_prompt/README.md).
The request contained no case name, expected minute or human annotation.
The production prompt, strict schema, temperature zero, reasoning disabled,
60-second request deadline and v5 evaluator were held fixed. One request ran
at a time, in alternating model order across cases. There was no retry,
production cache access, workflow replay or candidate publication.

The [September qualification](./gemma-12b-period-prompt-2026-09-18.md) has five distinct
broadcast cases and 24 generated timing-role controls. This comparison uses each
once per model, not three repetitions of the broadcast cases. A sixth broadcast,
[Farrington](./clock-normalization-implementation-2026-09-15.md), tests two absent
clocks. For Yamal and Jesus, the original JPEGs were unavailable: the retained
lossless, uncropped 2× nearest-neighbor copies were returned to their original
dimensions as PNG. Re-expansion reproduced every saved RGB pixel; the encoded
bytes differ from the September JPEGs. Both models received identical PNGs.
The diagrams test OCR, not whether a clip depicts live football.

## Broadcasts

Both models read the visible main clocks correctly on all six broadcasts.
Both preserved the two null clocks on Farrington. The only difference from the
human timing annotations was an ASCII apostrophe instead of the prime on
Maitland-Niles's `+5′`; both models did this on all three frames.

| Case | Evaluator result on both models |
| --- | --- |
| Gueye 45+2′ | Verified: running 46:35/37/39 with a separate +4 allowance. |
| Maitland-Niles 90+6′ | Verified: running 95:04/15/27; +5 is an allowance, not a second timer. |
| Fernández 45′ | Verified: running 45:17/25/33 and +1; no invented half label. |
| Yamal, wrong half | Rejected: 44:48/51/53 cannot establish an 89′ incident. |
| Farrington, missing clocks | Rejected: both returned 29:53/null/null; Gemma failed the soccer-vote gate, Qwen the clock gate. |
| Jesus, wrong fixture | Incorrectly verified: the visible clocks are within tolerance. Clock agreement does not prove fixture identity. |

## Comparison

All 60 planned requests completed without a request, schema or timeout error.
Each row below uses paired inputs. Timing-role success requires all three
frames' main clocks, recognized periods, announced allowances and secondary
timers to match gold. Only equivalent allowance punctuation is ignored.
Unrecognized period text is not credited as an explicit period.

| Measure | Qwen | Gemma |
| --- | ---: | ---: |
| Broadcast cases with correct timing roles | 6/6 | 6/6 |
| Diagram cases with correct timing roles | 18/24 | 21/24 |
| Diagram frames with correct main clock, including seconds | 60/72 | 72/72 |
| Graphics-only diagrams classified as non-soccer by majority | 23/24 | 0/24 |
| Median gateway request, all cases | 6.15 s | 8.07 s |
| Median gateway request, broadcasts only | 6.64 s | 8.92 s |
| p95 gateway request, nearest rank | 9.33 s | 8.98 s |
| Slowest request | 17.29 s | 10.83 s |

Qwen was faster on 27/30 pairs. Its timing misses were the French `2e`
label, the clock beside a bare `2`, lowercase `1p` and `2p`, and the
two extra-time controls. On `ET2` it put the main clock in the secondary
timer field. Gemma read the main clocks and periods but invented a secondary
timer on the no-half-label and two extra-time controls. Its extra plus on
a bare announced `2` was not a substantive error. These are correlated
frames, not 90 independent examples or a production failure-rate estimate.

Qwen more often followed the content instruction on graphics-only frames.
Its lower diagram publication rate is not a reason to prefer Gemma. The
latencies are single-outstanding-request, end-to-end measurements through
Joi, not isolated GPU timings or measurements of sustained throughput.

**Baseline recommendation:** retain Gemma in production pending a qualified change. Test the failing
period/secondary-timer layouts on actual broadcasts and include real
graphics-only and unreadable examples in a paired offline or bounded shadow
comparison. No change to the [production cache contract](../../decisions/2026-11-29-ocr-reuse-assumes-fixed-12b.md)
or evaluator follows from this screen. The local paired manifests, image
hashes, per-request timing and observations are under
`/tmp/ff-clock-compare-uzA6oE/`; this report does not depend on their retention.

## Qwen-only prompt follow-up

The follow-up changed only the prompt: append one newline and the following
paragraph to the baseline. Resulting SHA-256:
`e3cf983cc18995b561ceb6791e7df102dc1e7865b82d5fde99c944ca410cbe44`.
No scorer, expected minute, example answer, region coordinates or alternative
images were supplied. There was no second OCR pass or reasoning-mode change.

> Scorebug transcription and footage classification are independent. Even for a graphic, or when soccer is false or screen is true, read every visible timing field; never invent a clock on a frame that lacks one. A single running timer belongs in clock, including during extra time. Use stoppage_clock only for a distinct second timer printed in the same frame. Look immediately beside the timer for a short printed period marker: it can be a digit with a small letter in any language or case, or letters followed by a digit. Copy exactly what is printed in period_label; a lone digit never authorizes adding a letter or inferring a half. An allowance is not a period marker.

Before inference, the expansion gate required recovery of at least three of
six previously failed diagrams, no new timing-role error on the six
broadcasts and two guard diagrams, no invented broadcast period label, and
unchanged broadcast verdicts. All six failures recovered and all eight guards
passed. The remaining 16 cases used the same frozen wording without retries.

**Outcome:** all 30 Qwen requests completed. Timing roles matched on all six
broadcasts and all 24 diagrams, up from 18 diagrams. All 24 diagrams were
classified as non-soccer. The Maitland-Niles minute-mark punctuation still
differed. The bare `2` was omitted rather than turned into a half label;
this matches the unknown-period policy, not exact glyph transcription.
Median/p95/maximum gateway latency was 6.26/9.45/17.54 seconds.
The six broadcasts alone had a median of 9.32 seconds; the many small diagrams
make the combined median a poor forecast of production throughput. The known
wrong-fixture Jesus verdict did not change.

This passes the corpus gate for a **Qwen-only cutover**, not a claim of
perfect field accuracy on new fixtures. Use the exact tested prompt and a
fresh model-specific cache epoch, drain Gemma-bound work before switching
both workers, and validate natural traffic and latency. Keep Gemma as a
manual rollback, not an additional inference call. No production configuration
or state was changed by this experiment. Local reports are under
`/tmp/ff-qwen-prompt-6iGBUG/`.

## Four callers are not four executing requests

After the [worker cutover](../../decisions/2026-12-09-qwen-production-ocr.md),
an isolated caller used the deployed prompt against Joi's public gateway.
Gueye alone finished in 4.46 s. Four simultaneous callers (Gueye, Yamal,
Maitland-Niles and Farrington) finished at 4.14, 8.55, 12.97 and 17.36 s
in completion order. All four returned the same frame observations and
verdicts as the prompt qualification. One wave is not a throughput estimate.

Across 86 burst samples, both gateway in-use and backend requests processing
peaked at **one**, with zero requests deferred inside the backend. All four
calls reported 3,505 input tokens. The public route advertised two slots, but
Control's Qwen long-prompt class shares one node permit. Its acquired counter
rose by five relative to the pre-test inspection; the short counter did not
move. Adding worker concurrency or backend slots alone would not remove that
constraint.

No private four-slot gateway was running. The earlier trial temporarily
reconfigured Joi's Qwen backend before restoring two physical slots. This run
did **not** repeat that service change or bypass public admission. The next
Control trial should first isolate admission on the existing two physical
slots, verify two actually execute, then compare four only with a separately
approved Qwen service maintenance window or an isolated backend. Keep the
public shared guard intact. The repeatable caller and traces are on luv under
`/tmp/ff-qwen-slot-ab-MZhnNi/`; readiness, memory and restart measurements
on Joi belong to Control.

### Repeat on the same two physical slots

On December 9 an isolated gateway admitted two long OCR calls against the
existing Qwen backend. Its public-traffic guard saw no public admission during
the private wave. No model restart or production setting change was needed.
After removing the temporary gateway and network, the public one-permit
control repeated the same workload. Each arm used the qualified prompt,
Gueye alone, then the same four simultaneous callers as above.

| Policy | Peak executing | Single clip | First of four | All four |
| --- | ---: | ---: | ---: | ---: |
| Two private permits | 2 | 9.85 s | 10.79 s | 26.80 s |
| One public permit | 1 | 4.48 s | 4.14 s | 17.34 s |

Both gateway and backend showed two active requests in 130/133 private
samples. Neither arm deferred requests inside the backend. Every clip
reproduced its qualified frames and verdict in both arms. This confirms
concurrency, not a consistent speedup: Control's earlier private two-permit
wave finished in 11.94 s with a 4.45 s single control. The single-control
difference in this repeat exists before any concurrency; cache/warmth and
order were not controlled. Keep the public guard unchanged pending repeated,
alternating matched-warm waves and a mixed-workload check. Repeat traces:
`/tmp/ff-qwen-pair-repeat-Z4U4Of/`.
