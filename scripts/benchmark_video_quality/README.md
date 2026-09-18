# Offline picture-quality pilot

This is FF-081 research, not a production selector. It reads the five saved
September pairs (ten exact files), verifies SHA-256, and scores their decoded
pictures. It does not call production, Garage, X, or the shared LLM service.
It makes no keeper, popularity, visibility, or schema changes.

## Frozen measurement contract

- OpenCV BRISQUE trained on LIVE-R2 is the initial CPU baseline; lower is better.
  NIMA's MobileNet **technical** checkpoint is the learned comparison; higher
  is better. MUSIQ's official **KonIQ-10k v1** export is a second learned
  comparison, also higher better. No quality-score threshold is fitted here.
- Eight equally spaced bin-center samples from the entire clip and eight from
  the longest qualified sustained-route aligned section. Temporal alignment is
  the prior 100-ms dHash evidence, not exact scene or spatial registration.
- Native decoded BGR frames are passed to OpenCV. No resizing, equalization,
  sharpening, or dHash-sized image enters the natural full-frame baseline.
  NIMA uses the same decoded samples, then follows its author's inference
  transform: RGB, PIL nearest-neighbor resize to 224×224, and scaling to
  [-1, 1]. This distorts aspect ratio and may hide fine detail; it is the
  published model's input contract, not extra normalization applied to BRISQUE.
  MUSIQ receives lossless PNG bytes of the native decoded picture and uses
  its original exported multiscale graph. It does not use NIMA's square resize.
- Center-crop sensitivity (x=10–90%, y=20–85%) is reported separately, never
  fused into the baseline. It can remove actual action as well as overlays.
- All individual scores and requested/decoded sample timestamps survive.
  Median/mean/min/max describe the sample; they are not confidence intervals.
- Each pair retains the existing `human` field unchanged. The separate
  [review notes](./review-notes.json) record tentative Palacios-A/Mariano-B
  presentation preferences by asset ID. Neither authorizes replacement.
- All three metrics are spatial. The separate
  [cadence experiment](../audit_video_cadence/README.md) owns repetition evidence;
  an unchanged picture score on repeated frames is not a failed motion detector.

Two original 60-fps sources generate four-second controls: lossless baseline,
mild/strong blur, downscale/upscale, mild/strong H.264 compression, noise,
sharpening, a translucent overlay, and 30-fps frames repeated into 60 fps.
FFV1 preserves filtered frames without another lossy generation except for the
explicit H.264 controls. All transformed copies are disposable; original
media is mounted read-only. Noise/sharpening/overlay are adversarial stress
cases, not invented human judgments. A baseline is a reference for its own
transform only, not proof of pristine broadcast quality.

## Dependencies and licensing

- Python base digest is pinned in [Dockerfile](./Dockerfile).
- NumPy 1.26.4 and OpenCV-contrib-headless 4.11.0.86 are pinned.
- The optional `nima` and `musiq` targets share tensorflow-cpu 2.15.1, Keras 2.15.0,
  h5py 3.10.0, and Pillow 11.3.0. Keras 2 preserves the archived author's HDF5
  topology. This old runtime is isolated research tooling, not a proposed
  production dependency. Transitive Python packages resolve at build time;
  retain `pip freeze` and the built image ID with every benchmark.
- OpenCV source/model commit:
  `0e5254ebf54d2aed6e7eaf6660bf3b797cf50a02` (4.11.0).
  [BRISQUE model](https://github.com/opencv/opencv_contrib/blob/0e5254ebf54d2aed6e7eaf6660bf3b797cf50a02/modules/quality/samples/brisque_model_live.yml),
  [range data](https://github.com/opencv/opencv_contrib/blob/0e5254ebf54d2aed6e7eaf6660bf3b797cf50a02/modules/quality/samples/brisque_range_live.yml),
  and [Apache-2.0 license](https://github.com/opencv/opencv_contrib/blob/0e5254ebf54d2aed6e7eaf6660bf3b797cf50a02/LICENSE).
  Both model SHA-256 values are enforced in `evidence.py`.
- Debian packages resolve at build time; save the image ID, ffmpeg version,
  package inventory, and build date beside the report. An image digest and
  model hashes make this run identifiable, not an indefinitely hermetic apt build.

DOVER/DOVER-Mobile and the PyIQA implementation of learned image metrics are
not installed by this baseline. Their published licenses restrict commercial
use. Non-commercial purpose or separate permission must be confirmed before
using them. Do not silently equate a published research model with a permissive
production dependency. Sources:
[DOVER license](https://github.com/VQAssessment/DOVER/blob/f1ddc96215bc7fbcf8f315c65d47905f339c3419/LICENSE),
[PyIQA license](https://github.com/chaofengc/IQA-PyTorch/blob/main/LICENSE).

### NIMA provenance

Use idealo's original implementation, not the restricted PyIQA wrapper.
Pinned source: `dceaf7c2d218bc6e80b21d6e147e3b56a21b7f31`.
The [technical checkpoint](https://github.com/idealo/image-quality-assessment/blob/dceaf7c2d218bc6e80b21d6e147e3b56a21b7f31/models/MobileNet/weights_mobilenet_technical_0.11.hdf5)
is bundled in the repository under its
[Apache-2.0 license](https://github.com/idealo/image-quality-assessment/blob/dceaf7c2d218bc6e80b21d6e147e3b56a21b7f31/LICENSE),
retained locally as [NIMA-LICENSE](./NIMA-LICENSE). No narrower checkpoint
restriction was found in this repository. The technical model was trained on
TID2013; the separate aesthetic model is not used.

The adapter follows the original
[network](https://github.com/idealo/image-quality-assessment/blob/dceaf7c2d218bc6e80b21d6e147e3b56a21b7f31/src/handlers/model_builder.py),
[test generator](https://github.com/idealo/image-quality-assessment/blob/dceaf7c2d218bc6e80b21d6e147e3b56a21b7f31/src/handlers/data_generator.py),
and [image loader/mean](https://github.com/idealo/image-quality-assessment/blob/dceaf7c2d218bc6e80b21d6e147e3b56a21b7f31/src/utils/utils.py).
It loads all weights strictly with `weights=None` on construction (no hidden
ImageNet download), uses `training=False`, and preserves all ten rating
probabilities plus their normalized 1–10 mean for each sample. It does not
train, augment, or tune against the human labels. TensorFlow uses two intra-op
threads, one inter-op thread, deterministic operations, and no oneDNN/GPU.

| Artifact | Enforced SHA-256 |
|---|---|
| `weights_mobilenet_technical_0.11.hdf5` | `78c8bb95098fd27695de4147465f4fd504d0ca5e11699a487534854b5aeb3036` |
| Original `LICENSE` | `835bc2574a1aa994f6adaa3ae62c47fb700c1e03ec5d33af81824406aa2aa494` |

MANIQA remains a separate candidate, not an installed scorer. Its original
[source license](https://github.com/IIGROUP/MANIQA/blob/52bde81e0038ad154e50f07db1832d3cd8bbf644/LICENSE)
is Apache-2.0, and the author publishes `ckpt_koniq10k.pt` as a
[release asset](https://github.com/IIGROUP/MANIQA/releases/tag/Koniq10k).
The release text does not explicitly state checkpoint licensing. The source
license is verified; checkpoint-specific commercial permission remains
unconfirmed. Do not claim that a restricted wrapper is required or that the
original checkpoint is proven non-commercial-only.

### MUSIQ provenance

Use Google's original
[KonIQ-10k TensorFlow2 version 1 export](https://www.kaggle.com/models/google/musiq/TensorFlow2/koniq-10k/1),
not AVA, a single-scale checkpoint, or an unofficial port. The Google-owned
Kaggle catalog explicitly lists **Apache 2.0 for this model instance**.
Its public `GetModel` response is retained with the benchmark evidence; this
is a checkpoint-specific license statement, not a wrapper-license inference.

The pinned [model card](https://github.com/tensorflow/tfhub.dev/blob/afaf3dec988478da4ab81cf690c2caed55cec7c2/assets/docs/google/models/musiq/koniq-10k/1.md)
specifies JPEG/PNG bytes and a scalar 0–100 score. The adapter loads the
downloaded SavedModel locally with `tf.saved_model.load`. No TensorFlow Hub
client, Kaggle account, runtime network, JAX port, or model-node call is needed.
OpenCV encodes decoded BGR as lossless PNG; the exported graph owns all
normalization, aspect-preserving scales, and patches. The
[original inference config](https://github.com/google-research/google-research/blob/e6890f85757dd84e27ca6df2dd30651dafad28e0/musiq/run_predict_image.py)
uses native resolution plus 224/384 longer-side scales and 32-pixel patches.
We do not alter or independently recreate that preprocessing graph.

| Artifact | SHA-256 |
|---|---|
| Official `koniq-10k-v1.tar.gz` download | `28e058b06b4d65f8367066b4bda81ce517e6550448d5b80380879be9f67e126e` |
| `saved_model/saved_model.pb` | `1186283c7abbdfc06f4186291ff7f23cf4d5c082e9c2e79f7986fd683d7c2b67` |
| `saved_model/variables/variables.data-00000-of-00001` | `39943618e43e40617b9816f3e319cac2300f258fac632be96ca5de096d661aa3` |
| `saved_model/variables/variables.index` | `1a6371f6096ad26dd6ae262deeb1395e2aa31357835a5455dec7b6d6385e9578` |
| Original Google source `LICENSE` | `cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30` |

`musiq.py` requires exactly those three export files and verifies each plus
the license before loading TensorFlow. The serving signature is checked
explicitly; malformed or nonfinite scores fail instead of being clamped.

## Execution

The saved input is `scratch-audit-2026-09-08/`; ignored outputs belong under
`scratch-audit-2026-09-09/quality-benchmark/`. Download the two pinned OpenCV
YAML files and its license into that output's `downloads/` first. No weights or
media are committed. [Compose](./compose.yml) declares the disposable runtime:
2 CPUs, 4 GiB, 128 PIDs, no network, no GPU, no host socket or credentials.

From the repository root:

```bash
DOCKER_BUILDKIT=0 docker build --memory=4g --cpu-period=100000 --cpu-quota=200000 \
  -t found-footy-quality-benchmark:2026-09-09 scripts/benchmark_video_quality
docker compose -f scripts/benchmark_video_quality/compose.yml run --rm -T \
  --entrypoint python benchmark -m unittest -v
docker compose -f scripts/benchmark_video_quality/compose.yml run --rm -T \
  benchmark prepare --output /output/run-01
docker compose -f scripts/benchmark_video_quality/compose.yml run --rm -T \
  benchmark score --manifest /output/run-01/manifest.json \
  > scratch-audit-2026-09-09/quality-benchmark/brisque.ndjson
docker compose -f scripts/benchmark_video_quality/compose.yml run --rm -T \
  --entrypoint python benchmark report.py /output/run-01/manifest.json \
  /output/brisque.ndjson
```

`prepare` requires a new output directory and never overwrites controls.
Failures are nonzero exits; success requires `prepare_complete` or
`benchmark_complete`, not merely process disappearance. The report rejects
missing/duplicate results and absent completion markers. Decode, inference,
model load, and process RSS are distinct; end-to-end wall time and container
peak memory should also be captured externally. Re-run scores to check
repeatability, without regenerating controls or moving the reference labels.

### Run the learned comparison

Save the pinned raw NIMA checkpoint and original license under
`scratch-audit-2026-09-10/nima/downloads/`, using the original filename and
`LICENSE`. The scorer verifies both hashes before loading TensorFlow.
The Compose `nima` service inherits the same limits. Existing BRISQUE outputs
and all source/control media are read-only; new results have a separate mount.

```bash
DOCKER_BUILDKIT=0 docker build --target nima --memory=4g \
  --cpu-period=100000 --cpu-quota=200000 \
  -t found-footy-quality-nima:2026-09-10 scripts/benchmark_video_quality
docker compose -f scripts/benchmark_video_quality/compose.yml run --rm -T \
  --entrypoint python nima -m unittest -v
# Use the existing successful run-02 manifest, not incomplete run-01 controls.
# noclobber prevents replacing a previous measurement.
set -o noclobber
docker compose -f scripts/benchmark_video_quality/compose.yml run --rm -T \
  nima score --metric nima-technical --models /models \
  --manifest /output/run-02/manifest.json \
  > scratch-audit-2026-09-10/nima/nima-01.ndjson
docker compose -f scripts/benchmark_video_quality/compose.yml run --rm -T \
  --entrypoint python nima report.py /output/run-02/manifest.json \
  /results/nima-01.ndjson
```

Repeat to a distinct results filename. Compare raw distributions, sample
positions, and manifest hash, not timing fields, across complete runs. Model
load includes TensorFlow import/network construction/strict weight loading;
the first inference includes cold execution overhead. Preprocessing is included
in inference time. Tests compare the BGR adapter against the original Keras
PNG loader, reject malformed distributions/artifacts, and require deterministic
real-checkpoint inference. BRISQUE-only tests skip the TensorFlow-specific cases.

### Run the native-resolution comparison

Download the [official archive](https://www.kaggle.com/api/v1/models/google/musiq/tensorFlow2/koniq-10k/1/download)
under `scratch-audit-2026-09-10/musiq/downloads/`. Verify its hash and inspect
its member list before extracting the three files into a new `saved_model/`
directory with `--no-same-owner --no-same-permissions`. Save the pinned
[Google source license](https://github.com/google-research/google-research/blob/e6890f85757dd84e27ca6df2dd30651dafad28e0/LICENSE)
as `downloads/LICENSE`. Never overwrite a previous run or silently use another
checkpoint. Preserve the catalog response and model card beside the download.

```bash
DOCKER_BUILDKIT=0 docker build --target musiq --memory=4g \
  --cpu-period=100000 --cpu-quota=200000 \
  -t found-footy-quality-musiq:2026-09-10 scripts/benchmark_video_quality
docker compose -f scripts/benchmark_video_quality/compose.yml run --rm -T \
  --entrypoint python musiq -m unittest -v
set -o noclobber
docker compose -f scripts/benchmark_video_quality/compose.yml run --rm -T \
  --entrypoint /usr/bin/time musiq -v python benchmark.py score \
  --metric musiq-koniq --models /models --manifest /output/run-02/manifest.json \
  > scratch-audit-2026-09-10/musiq/musiq-01.ndjson \
  2> scratch-audit-2026-09-10/musiq/musiq-01.resources.txt
docker compose -f scripts/benchmark_video_quality/compose.yml run --rm -T \
  --entrypoint python musiq report.py /output/run-02/manifest.json \
  /results/musiq-01.ndjson
```

Repeat into a new filename and compare all scores and sample positions.
Model-specific inference tests run only in their corresponding Compose service,
selected by `QUALITY_BENCHMARK_MODEL`; pure adapter tests run in every image.
MUSIQ tests also compare against independently TensorFlow-encoded RGB PNG
bytes. No extra dependency or resize is needed for this export.

The service retains the same 4-GiB RAM cap. Docker's default also allows up to
4 GiB of swap here; the native-resolution benchmark reaches the RAM ceiling
and swaps. Retain cgroup counters with timing evidence. A successful capped
run is not proof that this is an inexpensive or deployable worker dependency.

## Boundaries

This is a small, editing-family-biased pilot, not a representative accuracy
study. Shared footage may still differ in crop/geometry. Fixed samples miss
localized defects. A useful quality metric cannot by itself resolve the
Demirović compilation or determine whether buildup outweighs presentation.
Compare any eventual proposal against the older accepted corpus and
independent examples; do not choose weights from these three preferences.
