# Olise first-goal crop diagnosis — 2026-09-10

Read-only production inspection and offline experiment. No matcher, keeper,
threshold, deployment, or production-data changes. This extends
[FF-004](../../todo.md#ff-004--lens-clips-evade-perceptual-dedup), not FF-081's
choice of keeper after a match.

## Pinned evidence

Bayern München–Bodo/Glimt, fixture `1635632`, Michael Olise's first goal, 83′.
Event `d25c724b-c611-44e5-b04b-b1e3cf9efbdc`. Initial ranks are snapshot labels;
the search was still running, so asset/share identity is authoritative.

| Snapshot rank | Share | Asset | Duration | Stored hashes |
|---|---|---|---|---|
| 1 | `s_e65e71a6ac8d` | `cb18c5bd-f62a-5ef4-9d6b-1a54c67048d3` | 26.133 s | 260 |
| 2 | `s_5b7945bc4dc6` | `8c5fc93a-2e38-5cdf-a681-6cfd5bacfac5` | 10.624 s | 106 |

Both are clock-verified at 82′, report 1280×720 and 60 fps, and use
`dhash-v2-gray640-equalized-area9x8@0.1s`. They were eligible for comparison.
Temporal history confirms **27/30 at Hamming 12 OR 45/50 at Hamming 16**.
The short clip was already kept when the longer one arrived. That placement
successfully replaced another 14.016-second asset, but did not match this pair.

The two media GETs used an explicitly approved, temporary Docker-network
client: 512 MiB, 0.5 CPU, read-only root, no capabilities, no Docker socket.
The client verified each download against the pinned database MD5 and byte
count, then exited with `FETCH_COMPLETE` and automatic container removal.
All subsequent decoding and comparison ran offline on those local copies.

| File | SHA-256 |
|---|---|
| Long | `99b55365665af9c906f253a0a795e841b8e2c22bd1642b0fe5bb4dc75dd4e8a8` |
| Short | `c536363f1018ae7cab8fbbad47239df9b5385a92e22b10c1ed880f930822d056` |

## Cause and controlled test

The short clip contains the same broadcast sequence, enlarged about **1.106×**
from the top-left, excluding part of the right and bottom of the long frame.
It also has different color presentation, an added lower-center `@FH4A`
watermark, and a covered broadcaster logo. Equal output resolution does not
mean equal field of view.

OpenCV SIFT correspondences plus RANSAC similarity transforms measured scales
1.1039, 1.1065, 1.1057, 1.1066, and 1.1068 across five frame pairs, including
wide action shots and a celebration shot. The first four estimates had
700–796 inlier correspondences; the celebration pair had 105. Their temporal
offset was approximately 8.2 seconds. This independently identifies geometry;
it does not derive crop parameters by fitting a desired Hamming result.

The offline probe called the actual Go `video.DHash`, `Match`, and
`BestAlignment`. Its original-media baseline reproduced **all 366 stored
hashes exactly**. It then cropped only the long clip to a top-left
1158×652 rectangle, approximating the measured scale, before the existing
640×360 grayscale/equalization/hash processing. No overlay mask, color
correction, new matching threshold, or quality model was introduced.

| Measurement | Original pair | Measured crop applied to long clip |
|---|---|---|
| Primary longest span, ≤3 misses at Hamming 12 | 3 samples, all misses | 102 samples, 3 misses |
| Sustained longest span, ≤5 misses at Hamming 16 | 10 samples, 5 misses | 106 samples, 1 miss |
| Production acceptance rules | Both fail | Both pass |

The transformed sustained alignment starts at long sample 81 / short sample
0 and covers the short clip's full 106-sample sequence: **105/106** pass at
Hamming 16. Spatial normalization alone is sufficient to recover this pair
despite the remaining color and overlay differences.

Before transformation, the best fixed windows had 0/30 passing samples at
Hamming 12 and 6/50 at Hamming 16. Increasing the threshold alone requires
at least 22 for 27/30 or 23 for 45/50, beyond the existing reviewed false-match
boundaries. These are diagnostic minima, not proposed settings.

## Implications and boundary

- This is a demonstrated crop/zoom false negative, not corrupt hash storage,
  a skipped comparison, category separation, or a keeper-policy choice.
- Current resize/equalization does not undo a crop. The aligned-section
  experiment starts after current match acceptance and cannot recover this
  pair by itself. MUSIQ addresses picture quality, not spatial correspondence.
- A future crop-aware matcher needs independent spatial evidence, bounded
  runtime, and false-positive testing against existing distinct-footage and
  partial-overlap cases. One measured crop is not a validated general policy.
- Keep shared-footage detection separate from containment and keeper quality.
  Recovering a match must not automatically make every cropped clip disposable.

Local ignored artifacts are in `scratch-audit-2026-09-10/olise-83/`: pinned CSV,
two MP4s, contact sheets, representative native frames, registration results,
Go/Python probes, original and transformed hashes, and explicit completion
reports. These local files are not a committed regression corpus. Their
geometry and identity evidence should seed that corpus before implementation.
