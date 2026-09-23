# Combined vision-contract benchmark

This isolated command compares two sequential requests over the same three
local images:

1. the exact production clock prompt, schema, decoder and evaluator; and
2. a candidate that retains the production clock contract verbatim and adds a
   bounded clip-wide `presentation` object.

The candidate reports capture type, persistent structural framing and compact
persistent-mark kind/location pairs. It does not rate quality, select a clip,
identify an event, transcribe watermark text or emit free-form evidence. The
clock projection is decoded through the production decoder. This makes any
clock transcription, verdict, latency or token regression visible before the
candidate can be considered for runtime use.

The tool has no database, object-storage, Temporal or NATS client. It reads
explicit local images only, requires `gemma-4-12b`, runs with concurrency one,
preserves model-owned sampling defaults, disables reasoning, uses a 60-second
request deadline and never retries. It writes each call and `fsync`s it before
the next call. Valid raw JSON is retained even when semantic validation rejects
it, so a failed candidate remains auditable. The output path must not exist.

Each manifest entry contains `name`, `provenance`, exactly three `images`, and
optional held-out fields:

- `expected` supplies the API minute to the production evaluator;
- `timing_gold` supplies exactly three literal frame observations; and
- `presentation_gold` supplies only reviewed capture/frame/required-mark facts.

Held-out fields are never sent to the model. A presentation difference is not
automatically a failure: it identifies evidence for review. One call per sample
is a behavior screen, not an error-rate estimate.

Run through the pinned Go toolchain container. Mount the repository and media
read-only, mount a separate writable result directory, and query `/v1/models`
before the run to verify the real model ID. Do not load a production `.env`.
This benchmark changes no runtime prompt, schema, persistence or selection
behavior.

## September 21 result

The final six-pair screen did not qualify the candidate. One combined response
violated the structural-frame invariant, one natural clip gained an invented
`1T` period label, and one direct broadcast was classified as a stadium/fan
camera. Median latency increased from 11.2 to 15.0 seconds. The immutable
[`combined-results-20260921.ndjson`](./testdata/combined-results-20260921.ndjson)
is bound to the exact candidate by unit tests. It records the failure; it is
not a golden set of desired model answers. Production remains clock-only.
