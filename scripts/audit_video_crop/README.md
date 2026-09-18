# Offline crop-aware matching experiment

This is FF-004 research, not a production matcher or keeper. It reads the
SHA-pinned September review media, Olise files, and historical files retrieved
under separate read-only approval. It cannot contact production: Compose uses `network_mode: none`,
a read-only repository mount, no credentials/socket, and 2 CPUs / 3 GiB RAM
with no additional swap allowance.

The [Olise diagnosis](../../docs/design/audits/video-olise-crop-2026-09-10.md)
proved a measured crop could recover the pair. This experiment instead
**discovers** crop geometry without a supplied rectangle or temporal offset.
Its [results](../../docs/design/audits/video-crop-experiment-2026-09-10.md)
separate shared footage from the right to remove a whole clip.

## Fixed mechanism

1. Verify each original file's SHA-256. Decode the current 10 Hz, grayscale,
   640-pixel working frames. Recompute hashes through the actual Go domain
   implementation and require every stored sample to match exactly.
2. Sample approximately one frame per second, capped at 24 per clip. Extract
   at most 800 SIFT features per image, ignoring the top/bottom 15% and outer
   5% horizontal edges where scorebugs/logos commonly sit. This is a fixed
   feature mask, not an overlay detector or a mask applied to dHash.
3. Match at most 24×24 frame pairs. Ratio-test descriptors at 0.7; estimate
   similarity geometry with RANSAC at 2 working pixels. Require 20 inliers,
   a 40% inlier ratio, spatial distribution, and a convex hull covering 6%
   of the frame. Allow only 1.02–1.35× scale, ≤0.5° rotation, and an in-frame
   axis-aligned crop; perspective, rotation correction, and tiny crops are
   outside this pilot.
4. Require geometry to agree at three distinct moments spanning at least two
   seconds, with normalized crop-coordinate tolerance 0.015 and coarse
   temporal-offset tolerance 0.3 seconds. Retain at most three proposals.
5. Apply each proposed rectangle uniformly across the relevant clip, after
   its bounded grayscale decode. Rehash through Go and test unchanged
   **27/30 at 12 OR 45/50 at 16**. The normal matcher still scans every integer
   temporal offset. Geometry does not itself authorize a match.

These feature/crop settings are frozen diagnostic choices, not calibrated
production thresholds. Cropping after the 640-pixel decode is an experimental
representation; it is not the same preprocessing contract as cropping native
pixels before reduction. Neither replaces stored v2 hashes.

Mariano's long clip produces 151 decoded samples for 150 stored hashes;
the historical Raphinha 37′ direct clip produces 123 for 122. Every stored
value reproduces exactly. The experiment explicitly
records and excludes each additional decoded tail sample, preserving the
historical extent in baseline and transformed comparisons. A changed sample,
missing sample, or more than one extra tail sample fails the run; this is not
permission to ignore arbitrary hash drift. The historical count difference's
cause is not established by this experiment.

## Corpus and boundaries

- Five saved natural pairs, with existing human labels preserved separately
  from current keeper preferences. These are existing shared-footage positives,
  not five new human decisions to collapse.
- Olise's natural crop false negative.
- Three controlled cropped/trimmed Olise sequences at different anchors.
- Fifteen cross-event combinations and one disjoint-time same-match pair.
- Two edited controls: two or four seconds of shared footage plus six seconds
  from another clip. The latter should detect shared footage, but must not be
  treated as whole-video equivalence.

Synthetic controls operate on decoded grayscale samples, not new encoded
videos. They isolate geometry/temporal composition; they do not test codec or
native-frame-rate behavior. Current timestamp-category/event scoping remains
unchanged; cross-event negatives stress the visual mechanism independently.

The historical Raphinha/Pierre **media** was not present for the initial run.
A separately approved lookup retrieved both exact Raphinha 37′ originals;
both comparison directions remain unmatched. Both Raphinha 14′ files and both
exact N. Pierre files return 410 after reclamation. The historical runner
records these cases as `not_tested`, never as successful negatives. Their
saved hashes cannot test newly cropped representations.

## Run

The `found-footy-quality-benchmark:2026-09-09` image supplies pinned OpenCV
4.11.0.86, NumPy 1.26.4 and ffmpeg; see the
[existing image definition](../benchmark_video_quality/Dockerfile).
The native hash helper is built separately with Go 1.25.11:

```bash
mkdir -p scratch-audit-2026-09-10/crop-experiment
docker run --rm --network=none --memory=4g --cpus=2 --pids-limit=256 \
  -e GOMEMLIMIT=3GiB -e GOMAXPROCS=2 \
  -e GOCACHE=/gocache -e GOMODCACHE=/gomodcache \
  -v "$PWD:/src:ro" \
  -v "$PWD/scratch-audit-2026-09-10/crop-experiment:/output" \
  -v "$HOME/.cache/found-footy/gocache:/gocache" \
  -v "$HOME/.cache/found-footy/gomodcache:/gomodcache" \
  -w /src golang:1.25.11-bookworm \
  go build -buildvcs=false -o /output/hashbridge ./scripts/audit_video_crop/hashbridge

docker compose -f scripts/audit_video_crop/compose.yml run --rm \
  --entrypoint python experiment -m unittest discover \
  -s /src/scripts/audit_video_crop -p 'test_*.py' -v

docker compose -f scripts/audit_video_crop/compose.yml run --rm experiment
```

Outputs are create-only. For another run, create a new output subdirectory
and pass `--output /output/<new-directory>`. `--reverse` swaps input clips to
measure order sensitivity. Human labels remain explicitly in their original
corpus orientation; the flag does not reverse or rewrite human judgments.

`sources.json` records input identity, derivation and exact hashes;
`results.ndjson` records every pair and proposal, including failures;
`transformed-evidence.ndjson` preserves rehashed candidate sequences. Trust a
run only after `EXPERIMENT_COMPLETE` and exit zero. Per-pair timings exclude
initial source verification/decode/hash/feature preparation, so they are not
end-to-end production latency. No script chooses a keeper, increments
popularity, mutates media, or publishes an event.

`hashbridge/testdata/crop-evidence.json` is derived, non-media evidence from
the first completed run. `go test ./scripts/audit_video_crop/hashbridge` checks
Olise's recovered full short sequence and the edited control's partial match;
it does not infer that either pair may be automatically consolidated.

## Historical follow-up

`historical.py` consumes the approved six-file lookup's `fetch-results.json`
and checksum-verified downloads from the ignored `crop-regression-media`
directory. It reuses the same crop settings and matches both input orders;
it does not download anything or substitute another share for expired media.
The Raphinha baseline metadata/hashes and human labels come from the existing
reviewed corpus. Pierre's exact pair identity was recovered from the local
hash snapshot; its media is unavailable, so no spatial evaluation is claimed.

```bash
mkdir -p scratch-audit-2026-09-10/crop-experiment/historical
docker compose -f scripts/audit_video_crop/compose.yml run --rm \
  --entrypoint python experiment /src/scripts/audit_video_crop/historical.py
```

Use a fresh `--output` directory for reruns. Outputs remain create-only:
`sources.json` preserves verified hashes and provenance, `results.ndjson`
includes unavailable cases, and `transformed-evidence.ndjson` is empty when
no geometry qualifies. Require `HISTORICAL_COMPLETE` and exit zero, and check
the reported **tested versus unavailable** counts. Completion does not mean
every requested case was testable. Duplicate retrieval identities, changed
stored samples, and drift in the required Raphinha case inventory fail closed.
