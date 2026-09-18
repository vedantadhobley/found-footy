# FF-081 MUSIQ KonIQ-10k benchmark — 2026-09-10

## Disposition

**Do not adopt MUSIQ alone as the keeper score.** It fixes the injected-noise
direction on these two controls, but disagrees with the accepted Adams choice
and tentative Palacios picture preference. Mariano agrees. Preserving native
resolution does not by itself resolve the natural selection failures seen in
the previous benchmarks.

Both complete runs reproduce all 640 picture scores and requested/decoded
sample positions exactly. This is a reproducible disagreement, not evidence
of a nondeterministic inference or sampling failure.

Keep this as measured research evidence. Do not select crops, thresholds, or
an ensemble that happens to fit these three preferences. Any future scoring
proposal needs separate held-out human comparisons and an explicit connection
to content coverage and cadence; no metadata-only or picture-only score has
earned authority to replace the current policy here.

## Scope and method

This is the next offline comparison after the
[NIMA technical benchmark](./video-nima-quality-2026-09-10.md), not a production
selector. It uses Google's official KonIQ-10k v1 TensorFlow2 SavedModel.
The Google-owned Kaggle catalog explicitly labels this exact model instance
Apache 2.0. The [tool contract](../../../scripts/benchmark_video_quality/README.md#musiq-provenance)
records original sources, license evidence, enforced checkpoint hashes, and
reproduction commands. No restricted wrapper or unofficial model port is used.

The frozen `run-02` manifest, ten saved source clips, twenty natural whole/shared
jobs, twenty four-second control jobs, eight samples per job, and separate
full/center views are unchanged. Each source is SHA-256-verified before decoding.
That gives 320 decoded sample frames and 640 picture evaluations per run.
Neither the existing corpus labels nor tentative review notes were changed.

The adapter encodes native BGR frames as lossless PNG and calls the original
exported serving graph. It does not square-resize, sharpen, normalize for
dHash, or reconstruct the network. MUSIQ's graph owns its multiscale picture
preprocessing. Scores are scalar 0–100 predictions, **higher better**; there is
no clipping, fitted threshold, or weighted fusion with another model.

Input tests prove native pixel/dimension preservation and agreement with
independently TensorFlow-encoded RGB PNG input. Export inventory and hashes,
serving signature, score shape/range, and real-model repeatability are checked.
Model tests are service-specific, so a TensorFlow image with the wrong mounted
checkpoint cannot accidentally exercise another model's integration test.

All applicable tests pass: MUSIQ runs 15 and skips the two NIMA-specific
cases; NIMA runs 16 and skips the MUSIQ-specific case; the lightweight image
runs 14 and skips all three model-specific cases. Full regression passes also
reproduce every prior BRISQUE/NIMA score and timestamp, including all 6,400
NIMA probabilities. The final verifier checks complete job/view coverage,
eight samples per row, expected timestamps, summary consistency, and unchanged
model/environment provenance rather than trusting only the completion marker.

No production container, database, Garage object, model node, or policy was
changed. Source media, checkpoints, and previous benchmark outputs are mounted
read-only. Scoring has no network. Work remains under
[FF-081](../../todo.md#ff-081--pairwise-quality-policy-is-not-a-stable-cluster-order).

## Natural pairs

Full-frame median scores; left/right refer to immutable corpus sides, not
review-page order. Whole/shared scopes were fixed before this benchmark.

| Pair | Whole, left / right | Shared, left / right | MUSIQ preference |
|---|---:|---:|---|
| El Khannouss | 42.778 / 45.682 | 44.704 / 46.088 | Right, short encoded-60 copy; no final human label |
| Adams | 45.916 / 41.940 | 46.464 / 43.612 | Left, opposite the accepted shorter-right keeper |
| Palacios | 46.133 / 47.497 | 47.704 / 52.362 | Right, opposite the tentative short-A picture preference |
| Mitchell | 42.738 / 40.416 | 42.762 / 40.595 | Left, longer copy; no final human label |
| Mariano | 42.084 / 33.920 | 42.250 / 33.634 | Left, agrees with the tentative longer-B picture preference |

These are deliberately selected examples, not a representative accuracy test.
Palacios and Mariano judgments still concern presentation, not permission to
discard the other cut. Image scores say nothing about whether nominal 60-fps
frames contain real motion, nor whether added duration is useful context.

Adams and Palacios disagree with the user's preferences in all four scope/view
combinations. Mariano agrees in all four. Center cropping reverses both
El Khannouss and Mitchell in whole and shared scopes. A crop is therefore a
diagnostic, not a universally safer way to ignore overlays.

This does not isolate why a human preferred a moving clip: picture detail,
motion, stutter, framing, and overlays can all contribute. The measured
disagreement means this image score alone does not reproduce the requested
selection behavior, not that it has been proved wrong about every visual
dimension.

## Controls

Full-frame median differences from each source's lossless baseline. Negative
predicts worse; positive predicts better. Raw sample scores remain available.

| Transform | Adams change | Palacios change |
|---|---:|---:|
| Mild blur | −3.840 | −5.737 |
| Strong blur | −18.776 | −12.957 |
| Downscale/upscale | −14.260 | −13.460 |
| H.264 CRF 28 | −0.663 | −1.657 |
| H.264 CRF 40 | −8.576 | −9.913 |
| Added noise | −4.471 | −6.380 |
| Sharpening | +7.374 | +3.782 |
| Translucent overlay | −0.880 | −0.991 |
| Repeated 30→60 frames | +1.032 | +1.167 |

MUSIQ penalizes added noise on both sources. BRISQUE rewarded it on both;
NIMA rewarded it on Adams. MUSIQ also penalizes blur, scaling loss, compression,
and this synthetic overlay. That is useful improvement on these controls,
but it does not fix its natural-pair disagreements.
All eight full-frame noise samples score lower than their corresponding
baseline samples on each source; the effect is not only a median change.

The sharpening bonus is substantial but is **not a measured human-quality
improvement or a proved artifact failure**. These transformed clips have no
human labels. Likewise, the synthetic box does not establish watermark
detection. Different sampled pictures after frame repetition can move a
spatial score; this is not a measurement of temporal smoothness. Keep
[cadence evidence](./video-cadence-review-2026-09-08.md) separate.

## Cost and runtime boundary

The same CPU image as NIMA is reused: Python 3.11.14, TensorFlow CPU 2.15.1,
NumPy 1.26.4, OpenCV 4.11.0. Two CPUs, 4 GiB RAM, 128 PIDs; TensorFlow uses
two intra-op threads, one inter-op thread, deterministic operations, and no
GPU/oneDNN. The unmodified graph invokes XLA. First execution includes cold
compilation. This is an isolated old research runtime, not a production
dependency proposal.

| Measurement | Run 1 | Run 2 |
|---|---:|---:|
| Benchmark wall time | 479.873 s | 490.846 s |
| Process wall time, including startup/exit | 481.98 s | 493.86 s |
| Model import/load and integrity checks | 4.130 s | 4.130 s |
| Source verification and sample decode, once per job | 44.07 s | 44.49 s |
| Both-view inference, including PNG encoding | 431.66 s | 442.20 s |
| Peak process RSS | 4,358.8 MiB | 4,355.6 MiB |
| Cgroup-charged RAM peak | 4,096 MiB | 4,096 MiB |
| Swap charged at the saved mid-run sample | 510.7 MiB | 755.6 MiB |

Docker allowed up to another 4 GiB of swap. Saved cgroup snapshots show
reclaim pressure and swap use, with no OOM kill at those observations; both
processes completed successfully. The `time` utility's `Swaps: 0` does not
override the explicit cgroup swap accounting. RSS includes shared mappings
and is not the same accounting as memory charged to the container. Neither
the sampled swap value nor RSS is a measured no-swap RAM requirement.

In run 1, ten natural whole-clip/full-frame jobs took 3.88 s to verify/decode
and 58.67 s to score: about **6.26 s per clip for eight samples**, excluding
model load. The prior NIMA run measured about 0.58 s per clip. The full
benchmark includes shared scopes, center crops, and expensive lossless-control
decoding; its eight-minute total is not the latency of one clip.
This compares the observed capped CPU runs, including memory pressure. Host
load/caches were not controlled; GPU performance and a larger no-swap budget
were not tested. Faster inference would not resolve the preference failures.

## Evidence identities

Ignored artifacts are under `scratch-audit-2026-09-10/musiq/`: official
checkpoint/source/license downloads, both raw NDJSON files and reports,
resource logs, cgroup samples, image/config/dependency inventories, adapter
tests, baseline regression outputs, and the final verification record.
The same saved manifest is used throughout; source/control bytes remain
untouched. No model or media bytes are committed.

| Artifact | SHA-256 |
|---|---|
| Image ID, identical to the NIMA runtime | `8ce49a62ceb403ab474873c81eb72c2ed1fca6b6c47530fe0921e5b263c654fc` |
| Frozen `run-02/manifest.json` | `ab06892e2ef8e62050672ac47f49f5dfa33f728b1314b4c8d2d5628f97e642b0` |
| `musiq-01.ndjson` | `ff7d6170606b825673d98333425a3cdf1b6df151abf97ffb0011cee5d63e1d26` |
| `musiq-02.ndjson` | `ef67fa3c0f81de345050cdd2219c61960410891fc794be223b945dadb95379ad` |
| `pip-freeze.txt` | `308c02040b26f04e73834153d236784072d674c73e8c1eee57b7ecb978f4cd4c` |
| `tool-sha256.txt`, scorer/test/config identities | `46e35d3f728fb199e7bcfa0592c812bc1c003613f86112f9f670ab6dfc2b4ea7` |
| `verification.json` | `4acb25677f7053f1a58915af50c69804234cdabb04807a8db299c495c678fe70` |

The original public `models.ModelApiService/GetModel` response is saved at
`scratch-audit-2026-09-10/quality-alternatives/musiq-catalog.json`, SHA-256
`6cb9ae23cb976c6e644ce4a98f9862201d5c60c71f775db99039b7cf2c53710e`.
It identifies Google as publisher and KonIQ-10k instance 1121, version ID
1333, version number 1, with `licenseName: Apache 2.0`. The model-card revision
and all loaded export hashes are pinned in the tool contract.
