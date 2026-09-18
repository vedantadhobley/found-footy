# FF-081 NIMA technical-quality benchmark — 2026-09-10

## Disposition

The first learned-model comparison is complete. NIMA's technical MobileNet
checkpoint ran twice on the unchanged saved clips and controls from the
[BRISQUE pilot](./video-picture-quality-2026-09-09.md). Every individual rating
probability repeated exactly. **Do not adopt NIMA alone as the keeper score.**
It agrees with the Adams and Mariano preferences, disagrees with the tentative
Palacios preference, rewards injected noise on Adams, and remains sensitive
to which portion of the picture is scored.

Only offline tooling and documentation changed. Production comparator,
deduplication, popularity, visibility, circuit breaker, and shared inference
services are unchanged. Active policy work remains
[FF-081](../../todo.md#ff-081--pairwise-quality-policy-is-not-a-stable-cluster-order).

## Model and reproducibility boundary

Use idealo's original **technical**, not aesthetic, checkpoint. The pinned
repository bundles the weights with an Apache-2.0 license; no narrower
checkpoint restriction was found there. Its inference topology and loader
were inspected before adapting it. The
[tool contract](../../../scripts/benchmark_video_quality/README.md#nima-provenance)
links the source, weights, license, exact hashes, dependencies, and commands.
The original repository is archived; an old Keras-2-compatible CPU runtime is
isolated here for benchmarking, not approved for production deployment.

- Same manifest, ten source MP4s, twenty original whole/shared windows, and
  twenty existing four-second control scenarios. No controls were regenerated.
- All job media hashes are checked on every scoring pass. Original files and
  the previous benchmark outputs are read-only in the NIMA container.
- Same eight bin-center frames per job and the same separate full/center views:
  320 decoded sample frames and 640 picture evaluations per complete run.
- NIMA converts BGR to RGB, resizes to 224×224 using PIL nearest-neighbor, and
  scales to [-1, 1], following the author's prediction loader. Resizing changes
  aspect ratio and can lose fine detail. This is not native-resolution scoring
  or dHash normalization. No extra preprocessing was fitted to these results.
- The softmax predicts a ten-bin rating distribution. The normalized mean is
  a score from 1 to 10, **higher better**. Each distribution, mean, timestamp,
  and aggregate survives in the evidence. These scores cannot be compared
  numerically with lower-is-better BRISQUE scores.
- No training, augmentation, random crops, ImageNet fetch, GPU, shared model
  endpoint, or production access. Dropout is off during inference.

Tests verify exact preprocessing parity with Keras's original PNG loader,
rating direction/normalization, invalid-input rejection, strict checkpoint
identity, real-weight inference, and deterministic repeated output. Twelve
tests pass in the NIMA image. The lightweight BRISQUE image passes ten tests
and skips the two TensorFlow-dependent cases. Its separate regression run
reproduces all 640 original BRISQUE scores and timestamps exactly.

## Natural pairs

Full-frame medians, with whole and shared-section scopes fixed in advance:

| Pair | Whole, corpus left / right | Shared, corpus left / right | NIMA preference |
|---|---:|---:|---|
| El Khannouss | 4.602 / 4.216 | 4.730 / 4.200 | Left, longer copy; no final human preference |
| Adams | 5.165 / 5.201 | 5.190 / 5.248 | Right, accepted shorter copy |
| Palacios | 4.666 / 5.220 | 4.711 / 5.197 | Right, opposite the user's tentative short-A preference |
| Mitchell | 4.814 / 4.794 | 4.964 / 4.779 | Left, longer copy; no final human preference |
| Mariano | 4.858 / 4.685 | 4.997 / 4.764 | Left, user-preferred longer B |

The existing [human notes](../../../scripts/benchmark_video_quality/review-notes.json)
are unchanged. Palacios and Mariano are tentative presentation preferences,
not permission to discard the other cut. No accuracy percentage is meaningful
from this small, deliberately selected set.

The diagnostic center crop reverses **Adams's shared-section** result:
5.259 left versus 5.044 right. Mitchell's whole-clip preference also reverses
under cropping. Palacios remains opposite the user's tentative preference in
all four scope/view combinations. Do not switch aggregation or crop only on
examples where it makes the model agree with a label.

## Controls

Changes from each lossless baseline's full-frame median. Negative means the
model predicts worse; positive means it predicts better.

| Transform | Adams change | Palacios change |
|---|---:|---:|
| Mild blur | −0.092 | −0.122 |
| Strong blur | −0.856 | −0.683 |
| Downscale/upscale | −0.572 | −0.519 |
| H.264 CRF 28 | −0.034 | −0.061 |
| H.264 CRF 40 | −0.430 | −0.410 |
| Added noise | **+0.111** | −0.103 |
| Sharpening | +0.024 | +0.144 |
| Translucent overlay | −0.275 | −0.133 |
| Repeated 30→60 frames | −0.015 | +0.058 |

Blur, scaling loss, compression, and this overlay move in the expected
direction. Unlike BRISQUE, NIMA does not reward noise on both sources, but
the Adams noise bonus remains problematic: +0.111 exceeds its +0.057
shared-section margin between the natural Adams copies. This does not define
a calibrated tolerance; it illustrates why a small score win is not proof of
better footage. Sharpening still needs human judgment.

The overlay penalty measures this synthetic box, not reliable watermark
detection. No picture-only model can establish real frame cadence. Small
repetition-score changes also reflect sampled frame selection. Retain the
separate cadence evidence; do not give encoded 60 fps an unconditional bonus.

## Cost

Two CPUs, 4 GiB, 128 PIDs; TensorFlow has two intra-op threads and one inter-op
thread. Deterministic operations are enabled, oneDNN is disabled, and the
runtime has no network. Primary versions: Python 3.11.14, TensorFlow CPU
2.15.1, Keras 2.15.0, NumPy 1.26.4, h5py 3.10.0, Pillow 11.3.0, OpenCV 4.11.0.

| Measurement | Run 1 | Run 2 |
|---|---:|---:|
| Benchmark wall time | 59.754 s | 59.300 s |
| Process wall time, including startup | 60.38 s | 60.13 s |
| Model import/build/load | 1.426 s | 1.404 s |
| Sample decode, once per job | 43.68 s | 43.35 s |
| Both-view inference, including preprocessing | 14.64 s | 14.54 s |
| Peak process RSS | 547.9 MiB | 542.5 MiB |
| Cgroup-charged memory peak | 1,411.0 MiB | 311.7 MiB |

RSS and cgroup charging differ, including shared/file-backed page accounting;
the cold/warm difference is not a reproducible reservation requirement. Host
load and caches were not controlled. Ten natural whole-clip/full-frame jobs
took 3.82 s to decode plus 1.98 s to score: about 0.58 s per clip, excluding
model load. This measures eight sparse pictures, not full-video analysis or
production pipeline latency. Both runs completed with exit status zero.

## Evidence identities

Ignored artifacts: `scratch-audit-2026-09-10/nima/` contains the model/source
downloads, both NDJSON files and rendered reports, resource logs, dependency
inventories, test logs, BRISQUE regression output, and `verification.json`.
The verification checked all 6,400 probabilities, 640 means, and sample
positions across runs, plus all 640 baseline BRISQUE scores.

| Artifact | SHA-256 |
|---|---|
| NIMA image ID | `8ce49a62ceb403ab474873c81eb72c2ed1fca6b6c47530fe0921e5b263c654fc` |
| Unchanged `run-02/manifest.json` | `ab06892e2ef8e62050672ac47f49f5dfa33f728b1314b4c8d2d5628f97e642b0` |
| `nima-01.ndjson` | `8b3ce4287f0a1fdf27314f694ac2e5fb460ac089221c797a365bdd203fc4ce94` |
| `nima-02.ndjson` | `07b917e2d2cf6ba86f750b63c5025b196019f322fa82a3fc46d86bf2d7d1b2d4` |
| `pip-freeze.txt` | `308c02040b26f04e73834153d236784072d674c73e8c1eee57b7ecb978f4cd4c` |

## Remaining gate

MANIQA's original source license is Apache-2.0 at its KonIQ release commit.
The author also publishes a 543,335,435-byte `ckpt_koniq10k.pt` release asset,
but neither the inspected release text nor training instructions explicitly
state checkpoint licensing. No checkpoint was downloaded or executed. Keep
weight-specific commercial-use permission unconfirmed, not falsely prohibited
or implicitly cleared by a wrapper's different license.

Do not fit a hybrid score, threshold, or crop choice to these three preferences.
A subsequent model needs verified weight terms and the same unchanged controls
before separate held-out human comparisons. Neither BRISQUE nor NIMA resolves
content coverage, useful buildup, the Demirović compilation, or bridge safety.
Those decisions remain distinct from picture-quality measurement.

The subsequent [MUSIQ benchmark](./video-musiq-quality-2026-09-10.md) uses an
official export with explicit model-instance Apache-2.0 terms. It preserves
these inputs and labels and evaluates native/multiscale picture scoring as a
separate candidate; it does not change this report's NIMA findings.
