# Gemma E4B vision trial — September 18 UTC

## Result

**Later checkpoint:** The user subsequently replaced E4B with the restored
12B service. [Application-side validation](./gemma-12b-restored-validation-2026-09-18.md)
records current availability, remaining prompt errors and gateway queueing.
The model preferences and missing-12B statements below describe this earlier
trial, not the final September 18 serving state.

The initial ten-call trial does not qualify `gemma-4-e4b` for production.
All requests completed, but every response differed from the inspected timing
fields. The default production prompt inferred invisible period labels in all
five samples. Correct final verdicts do not excuse fabricated evidence.
The follow-ups below retain E4B as the user-selected target, not an approved
production replacement. Reasoning and shorter wording were subsequently tested;
neither resolves the observed extraction failures.
The later [scorebug-readability pass](./gemma-e4b-scorebug-readability-2026-09-18.md)
tests crops, literal labels, request order and larger full frames with eight
serving slots; it also produces no qualified drop-in replacement.

Control's live catalog supplies `gemma-4-e4b`, not an A4B identifier.
Production still pins the retired `gemma-4-12b`. The application release
does not change that configuration. Vision recovery needs a separately
approved, tested replacement; a code-health check cannot prove inference works.

## Method

The existing fixed-image benchmark used the real LLM adapter, three sampled
frames per request, strict response schema, model-owned sampling, reasoning
`none`, sequential calls and no retries. Expected times and gold annotations
were not sent to the model. Evaluation used FF-097's v4.

Five original-media frame sets were tested under two prompts: current default
and experimental period-role wording. Only the default is production behavior.
Gueye was sampled at 25/50/75% from the public TheGoalsZone clip. The other
four sets are the retained originals from the
[period-label benchmark](./period-label-recognition-2026-09-17.md).
This small, selected trial is not an estimated production error rate.

| Sample | Default prompt | Experimental period-role prompt |
|---|---|---|
| Gueye, 46:35/37/39 plus +4 | Verified, but invents 1H and omits +4 | Same transcription failure |
| Yamal, 44:48/51/53 without label, wrong for 89′ | Rejected; invents 1H and misreads later seconds | Rejected; still invents 1H and misreads one clock |
| Jesus, 77:27/29/31 without label | Rejects because it invents **1H** at minute 77 | Reads no label, but repeats first-frame time |
| Maitland-Niles, 95:04/15/27 plus +5′ | Verified; invents 2H and misreads first clock | Rejects: invents main 90 and secondary 05:00 |
| Fernández, 45:17/25/33 plus +1 | Verified; invents 1H and omits +1 | Same transcription failure |

Jesus is known wrong-fixture footage. The experimental verified outcome is
not a semantic success; the default rejection is also not evidence of
correct recognition, because its first-half observation is false.
Spelling differences such as +5 versus +5′ are less material than the
invented period and secondary timer.

Calls took 3.437–6.379 seconds. The completion marker records ten calls and
no transport failures. The experiment does not establish that E4B is always
worse than the removed model, or that another prompt/model will pass.
A bounded comparison against the catalog's `gemma-4-31b` subsequently ran on
these same inputs; its result and the user's E4B direction are recorded below.

## Evidence and operation boundary

Local artifacts are under the ignored
`scratch-audit-2026-09-18/gueye-45plus2/` directory:

- `e4b-manifest.json`: SHA-256 `ec608431626aad5f8d66f2b34b5822bc0a61939a1cae4ee733cd437b5edac45d`
- `e4b-results.ndjson`: SHA-256 `650261bf4769fdeb0700103d7b11f48415e784d8818d683570eba11236f72970`

No production model configuration, prompt, policy, candidate, or media row
was changed by the trial. The [FF-097 recovery](./running-stoppage-period-2026-09-17.md)
remains separate: four Gueye posts, preserving old evidence and using normal
validation/deduplication rather than force-promotion. The existing fixture-wide
replay command is too broad for this proposed exact-candidate recovery.

## Follow-up: 31B comparison and E4B direction

The user approved a bounded 31B comparison, then clarified that E4B remains
the intended application model. The natural-footage comparison had finished;
no further 31B controls or concurrency probes ran. Neither model was selected
in production. Continue acceptance work on E4B, not a 31B migration.

The identical five samples and two prompts completed ten 31B calls without
request errors. Eight matched timing gold literally; the two Maitland responses
used ASCII apostrophes instead of the annotated prime, with otherwise correct
fields. Calls took 27.161–47.308 seconds. Jesus still passed the matching-clock
gate despite being the wrong fixture; this is not semantic acceptance. The
small sample does not establish broad accuracy or concurrent capacity.

`31b-results.ndjson` lives beside the E4B evidence, SHA-256
`f4d86a48c8d9b59100a30e1e166cebd30bbf227bee04db196398bb89f7096142`.
The default E4B transcription failures remain real. Its catalog supports
reasoning `high` as well as the tested `none`; bounded reasoning/prompt
comparisons are possible next experiments, not implemented fixes or proof
that E4B is ready. Preserve the same frames and wrong-time controls, do not
loosen the parser to compensate for invented evidence, and keep production
configuration and recovery behind their separate approval boundaries.

## Follow-up: E4B reasoning and transcription wording

The bounded experiment used the same five natural frame sets, with four
conditions: default/transcription-first wording crossed with `none`/`high`
reasoning. Each request has the same explicit 2,048-token output budget,
60-second deadline, strict schema and v4 evaluator. Sampling remains
model-owned. The twenty planned calls ran sequentially without retries;
expected event time and gold observations remain evaluation-only.

The shorter prompt retains the soccer/screen rubric verbatim. It removes
numerical clock examples and strengthens literal transcription and null handling.
Neither runtime prompt nor production configuration changes. The benchmark
records prompt/image/schema fingerprints, controls and returned token usage,
but not reasoning text. Failed requests remain in the report.

This is not an isolated latency benchmark. During the run, gateway metrics
showed a 31B request occupying Joi's one shared cold-long permit while E4B
had no admitted slot. E4B's cumulative admission wait for acquired requests
increased from 33.294 to 72.111 seconds between samples. This confirms
contention, but aggregate metrics cannot assign every timeout to a specific
request phase. In particular, they do not include waits from cancelled requests.
Do not call the observed wall-clock times E4B inference times or silently raise
production's deadline to make the experiment pass.

All five natural samples lack visible period labels. Any promising variant
also needs explicit-label controls: returning null for every period could pass
this selected set without correctly recognizing labels that actually exist.
The completion markers and per-request outcomes, not process exit alone,
determine whether the experiment finished.

### Completed results

Both reports contain `complete: true, calls: 10`; the runner exited zero.
This accounts for all twenty attempts, not twenty successful requests.

| Reasoning | Usable responses | Literal timing matches | Request failures |
|---|---:|---:|---|
| none | 3/10 | 1/3 usable | Five 60-second deadlines; two capacity HTTP 429s |
| high | 10/10 | 2/10 usable | None |

The no-reasoning batch cannot support a clean prompt comparison: only the
default Gueye/Maitland and transcription-first Yamal calls returned observations.
Yamal matched gold. Gueye invented 1H and omitted +4. Maitland read all three
main clocks correctly but omitted +5′, yielding unverified rather than verified.
Successful wall times were 9.243, 36.738 and 44.708 seconds. Do not infer a
reasoning-related reliability advantage from these non-concurrent batches
under changing shared load.

All reasoning-enabled requests returned valid three-frame JSON within the
deadline, taking 18.248–27.984 seconds and 754–1,316 completion tokens. No
response exhausted the 2,048-token output budget. More output capacity would
not explain or repair these completed wrong readings.

| Sample | Default + high | Transcription-first + high |
|---|---|---|
| Gueye | Correct clocks, fabricated 1H, omitted +4; verified for the wrong evidential reason | Correct clocks and null period, omitted +4; genuine clip rejected as H2 |
| Yamal | No invented period, but later seconds read 49/51 instead of 51/53; rejected | Main clocks reduced to `44`, dropping visible seconds; rejected |
| Jesus | Exact timing fields; matching-clock gate verifies wrong-fixture footage | Same |
| Maitland-Niles | Reads 90:04/15/27 instead of 95:04/15/27, invents 2H; rejected | Reads `95' 2` for every clock and invents 2H; unverified |
| Fernández | Correct clocks, invented 1H, omitted +1; verified | Correct clocks, invented 1H; allowance `1` on middle frame only; verified |

The two literal matches are both Jesus. They establish transcription only,
not correct event identity. ASCII prime/allowance spelling differences are
retained in the raw differences but do not drive this rejection of the model
configuration: wrong clocks, missing allowances and invented labels do.

No further explicit-label controls or concurrency tests ran after these
natural-footage failures. No prompt/model promotion or candidate recovery ran.
The user offered four E4B slots; this experiment used concurrency one, so extra
backend slots would neither fix transcription nor remove the separate shared
admission constraint. Capacity qualification remains separate from accuracy.

The next useful E4B accuracy experiment is to isolate small-scorebug readability
from field interpretation using the retained originals. A clock-focused input
comparison is a proposal, not implemented preprocessing: it must not replace
full-frame soccer/screen validation, inject expected API time, or assume that
all broadcasters put their scorebug in the same corner. First obtain a quiet
serving window for repeatable comparisons; do not tune around capacity errors.

Artifacts beside the unchanged natural manifest:

- `e4b-transcription-none-2048.ndjson`: SHA-256 `ea5f9508be20d7ff83d995e80970abf446f9e4c67adce9d818deafa9cfe9cc9a`
- `e4b-transcription-high-2048.ndjson`: SHA-256 `83bcae2edc1c1d51b57cb429073560bf2dc5a64dd482da2b8d924a88e4db99e2`
- Default prompt SHA-256 `7b80787118e7ec3f8114a1a8bab2a431831b792bc228cb544fc3e5ee9f38b0e7`
- Transcription-first prompt SHA-256 `a30835c9f0f937c027af617f625666e8d541c002fc54df746b95369d01b520fa`

The benchmark changes passed scoped race tests for the benchmark, vision
domain and LLM adapter, scoped vet, pinned golangci-lint with zero issues,
and `git diff --check`. Runtime prompt, schema, evaluation, production model
pin and inference service configuration remain unchanged by this follow-up.
