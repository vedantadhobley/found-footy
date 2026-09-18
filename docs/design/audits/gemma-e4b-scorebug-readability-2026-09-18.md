# E4B scorebug readability — September 18 UTC

## Result and boundary

**Later checkpoint:** The user chose to restore 12B in place of E4B.
The [restored-model validation](./gemma-12b-restored-validation-2026-09-18.md)
supersedes the next-step model direction below, not the recorded E4B results.

No tested variant qualifies E4B as a drop-in production vision replacement.
The user authorized investigating a fix and increased E4B's serving capacity;
the gateway reported eight slots during this experiment. Found Footy sent one
request at a time. All 55 calls completed without request errors, but accurate
JSON did not imply accurate image observations.

This follows the [initial model and reasoning trials](./gemma-e4b-vision-trial-2026-09-18.md).
The FF-097 Go normalization fix is already deployed. These experiments concern
the replacement model's extraction, not another change to minute tolerance.
No production application configuration, model service, database, recovery
workflow or media object was changed by this work.

## Inputs and method

Retain the same five original three-frame sets: Gueye, Yamal, Jesus,
Maitland-Niles and Fernández. Expected event times and gold never enter model
requests. All natural scorebugs in this set lack explicit period labels.
Three representations were prepared from each source:

- Original JPEG bytes, unchanged.
- Manually located, complete scorebug region, enlarged 3× by nearest-neighbor
  pixel replication and encoded as PNG. This is an oracle location, not a
  detector. It tests readability without generating digits or supplying gold.
- The complete frame enlarged 2× by the same pixel-only method. No crop,
  sharpening, generated detail or scene removal.

The default and prior transcription-first prompts use the unchanged runtime
schema and evaluator. All calls use `gemma-4-e4b`, reasoning `none`, 2,048 output
tokens, model-owned sampling, a 60-second deadline and no retries. Each batch
has a successful explicit completion marker; failures would have remained
recorded. These are selected diagnostic samples, not a production error rate.

Cropping intentionally removes scene context. Do not use the resulting
soccer/screen votes as clip-validity evidence. In particular, the model still
called these graphics-only crops soccer footage. A crop cannot replace the
full-frame content checks. Jesus remains known wrong-fixture footage even
when its timing fields match gold.

## Comparisons

| Experiment | Calls | Literal timing matches | Meaning |
|---|---:|---:|---|
| Text-first, original versus crop, two prompts | 20 | 1/10 original; 3/10 crop | Crops help some digits, but labels/allowances remain unreliable |
| Images-first, originals, two prompts | 10 | 1/10 | Modality ordering alone does not fix extraction |
| Images-first, literal label field, original/crop | 10 | 0/5 original; 3/5 crop | Promising separation of transcription from normalization; still not reliable enough |
| Images-first, complete 2× frames, two prompts | 10 | 2/10 | More visual input does not resolve the problem |
| Images-first, literal labels, complete 2× frames | 5 | 0/5 | No qualifying complete-frame variant |

Literal counts retain punctuation differences. Missing allowances, invented
labels and incorrect clock digits—not apostrophe/prime spelling alone—prevent
qualification. One call per condition cannot establish repeatability or prove
that one condition is generally better than another.

### Readability versus interpretation

- Gueye: both original-frame prompts omit +4. Enlarging the scorebug makes
  both read +4, but the default invents 1H and transcription-first invents 2H.
  A readable allowance therefore does not solve label invention.
- Yamal: both crop prompts accurately read 44:48/51/53 without a half label.
  Some original-frame calls misread later seconds or invent a label.
- Maitland: the crop with transcription-first wording reads the main clocks
  correctly with a null period; original wording can read 90:xx instead of
  95:xx. Other variants still confuse the allowance and elapsed timer.
- Fernández: enlarging the scorebug does not make either prompt reliably
  retain the visible +1. Resolution alone is insufficient.

### Literal-label wire experiment

An isolated SDK probe replaces only the model's normalized `period` enum with
nullable `period_label_text`, plus the corresponding prompt line. It asks for
printed text, without translation or inferred half. It retains the default
main-clock, allowance, secondary-timer and content instructions. Raw replies
and finish reasons remain recorded; the probe does not normalize labels or
promote clips through a new application contract.

With oracle crops, Gueye, Yamal and Jesus match all timing gold. Maitland loses
the allowance in its middle frame; Fernández loses +1 in all three frames.
Original Maitland also reports score text `12` as a period label and `GOAL`
as an allowance. Literal fields make errors inspectable, but do not eliminate
misclassification. No positive visible-label controls or content corpus was
run because the natural-frame qualification still failed.

### Request order and image budget

[Google's model guidance](https://ai.google.dev/gemma/docs/core/model_card_4)
recommends images before instructions and higher visual token budgets for OCR.
The application adapter currently places text first. A small local change and
HTTP-wire regression test verified images-first ordering without changing
image sequence, text-only calls, sampling, schema or timing rules. Scoped race
tests passed, but the live comparison did not qualify the change as the fix.
The adapter and type comments were restored byte-for-byte; the experimental
test remains only in the ignored evidence directory.

The pinned runtime uses a dynamic image-size range rather than always
spending the configured maximum. Its
[token-limit conversion](https://github.com/ggml-org/llama.cpp/blob/91f8c9c5fb038c086e13e9cd823c29b33b07ba54/tools/mtmd/clip-model.h)
sets pixel bounds, and its
[image preprocessing](https://github.com/ggml-org/llama.cpp/blob/91f8c9c5fb038c086e13e9cd823c29b33b07ba54/tools/mtmd/mtmd-image.cpp)
retains dimensions inside those bounds, subject to patch alignment. Thus
`--image-max-tokens 1120` is a ceiling, not a per-image allocation promise.

The whole-frame probe increased the default prompt's reported input from
1,928 tokens for the original 720p sets to 4,013. Even then Gueye still lost
+4, Fernández lost +1, and some calls copied earlier frame times or changed
95:xx to 90:xx. The literal-label whole-frame variant also retained these
problems. Raising the visual budget is not an established solution.

## Disposition

Do not deploy the crop, ordering, upscaling or literal-label experiments as a
finished fix. No additional runtime complexity remains from this pass. The
user's E4B preference remains; no fallback model was selected automatically.
Eight slots can change throughput, not establish observation accuracy. The
new batch's lack of timeouts is not proof that eight slots caused it: shared
load also changed from the preceding trial.

A further attempt needs an explicit extraction design: how to locate/read the
scorebug, preserve full-frame content classification, retain literal evidence,
and reject ambiguous field roles without guessing. Dedicated OCR is a possible
next experiment, not a selected dependency or guaranteed fix. Alternatively,
restoring a previously accepted model is a separate Control/application
operation. Agree that direction before adding a detector, second inference
stage, new service or production model setting. Historical recovery remains
separate and unexecuted.

## Reproduction evidence

Ignored artifacts live under `scratch-audit-2026-09-18/scorebug-readability/`.
`generate.go` produces the oracle views by default and complete-frame views
with `full2x`; source hashes, rectangles and scales are in each
`provenance.json`. `literal.go` records its full experimental prompt/schema.
Both scripts are excluded from ordinary Go package discovery. Run them as
explicit files in the pinned Go container; the literal probe must resolve
through the source module path for its internal-domain import.

The first literal-probe launch used the wrong module path and failed before
any network request or report creation. Its failed preparation log is retained
separately from the completed run. All originals and earlier reports remain
unchanged. The earlier compiled text-first and new experimental images-first
binaries are separate artifacts, so the application revert cannot rewrite
which request order produced the recorded results.

| Artifact | SHA-256 |
|---|---|
| `views/manifest.json` | `b13e55669cadca01a9bcccd67a7e1e930faebd37c0480470bb9157cd51f3c950` |
| `full2x/manifest.json` | `7b36af1ecea071550b5f8943a14f047337e25a9869349eaa774553b2bd8bda33` |
| `paired-none-2048.ndjson` | `fbfbe3321ece56de9528ea37e0688a8aa1f7c87203f31f0f37fe39aacd1da7d7` |
| `images-first-original-none-2048.ndjson` | `f1f7b274013c5ce124fad5a55912c66f7c33b1e0af15cff20e95322a3161527b` |
| `literal-period-none-2048.ndjson` | `f874cd78cabe850d4dbfb7aaae4a2c2c7e411734d5ca36d7ee4392d9a0f0a1c2` |
| `full2x-none-2048.ndjson` | `ae02fb9f3da42ecfb82db3027707921581effc50342e5010a400a52b289f603c` |
| `full2x-literal-none-2048.ndjson` | `80b3034f2b0912c538c309fe97f19a756c5963d6798bd1673159c5b1920f973d` |
