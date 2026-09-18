# Crop-aware matching experiment — 2026-09-10

Disposition: **promising shared-footage detector, not safe to attach directly
to current automatic replacement**. The initial pass used local files only;
the historical follow-up used separately approved production reads/downloads.
All matching ran offline. No production mutations, deployments, schema,
thresholds, keeper decisions, or human labels changed.
This extends [FF-004](../../todo.md#ff-004--lens-clips-evade-perceptual-dedup)
and constrains [FF-081](../../todo.md#ff-081--pairwise-quality-policy-is-not-a-stable-cluster-order).

## Question and mechanism

The [Olise diagnosis](./video-olise-crop-2026-09-10.md) established that a
measured crop restores matching. This pass discovers geometry automatically
using bounded SIFT features and RANSAC across several sampled moments, then
checks one consistent crop using the actual Go dHash/matcher and unchanged
**27/30 at 12 OR 45/50 at 16**. It receives no manually selected temporal
alignment, crop rectangle, expected match, or quality winner.

The [tool contract](../../../scripts/audit_video_crop/README.md) records all
fixed geometry bounds, masks, feature budgets, sampling, CPU/RAM limits and
commands. Cropping occurs after the bounded 640-pixel grayscale decode; this
is an experimental representation, not a replacement for v2 stored hashes.

## Corpus and outcome

Twelve local source files were SHA-verified. All 1,322 stored baseline hashes
were reproduced exactly. Mariano's long source decoded one additional final
sample; the experiment records and excludes that sample to retain the stored
150-sample extent. It does not hide any changed hash. The reason for that
historical count difference is not established here.

| Case class | Cases | Current matcher | With proposed crop detection |
|---|---:|---|---|
| Existing natural shared-footage pairs | 5 | All match | All still match |
| Olise natural crop false negative | 1 | Miss | Recovered automatically |
| Controlled trimmed crops: center, top-right, bottom-left | 3 | All miss | All recovered |
| Different-event footage | 15 | No matches | No matches |
| Same-match disjoint time ranges | 1 | No match | No match |
| Two shared seconds + six unrelated seconds | 1 | No match | No match |
| Four shared seconds + six unrelated seconds | 1 | No match | Shared footage detected; **not a whole-video duplicate** |

All 27 baseline/combined match verdicts were unchanged on a second run with
left/right inputs reversed. Geometry estimates and fine alignment statistics
are not exactly symmetric: Olise's primary longest span was 105 samples in
one direction and 100 in the other. Both sustained alignments covered all
106 short-clip samples with one miss. Do not claim the entire estimator is
order-independent merely because these acceptance verdicts agree.

The three synthetic positives are cropped/trimmed decoded Olise sequences,
not three independently observed natural crops. The 15 cross-event negatives
exercise picture matching outside ordinary event scoping; the single same-match
negative is a closer but still small safety sample. Zero failures here does
not establish a production false-positive rate.

## What automatic discovery found

For Olise, four separated feature pairs supported a crop spanning about 90.2%
of the source width/height, near its top-left corner. Coarse spatial evidence
gave an eight-second offset; the unchanged dense matcher found sample 81 in
the long clip aligned with sample zero in the short clip. At Hamming 16,
**105/106 short-clip samples** passed, in both input orders.

The known four-second-excerpt control also passed after spatial correction:
its primary span contains 40 similar samples plus three tolerated misses.
The sustained span reaches only 45 samples and fails its 50-sample rule.
Six seconds of the ten-second edited clip are deliberately unrelated footage.
The primary match is therefore valid as shared-footage evidence but unsafe as
an instruction to discard that edited clip. The current duration-led keeper
policy would favor the 26-second source if this detector were simply inserted
before replacement. This is the concrete reason not to ship that wiring.

## Cost and checks

The reversed run completed all source decoding, feature preparation and 27
pair comparisons in **14.69 seconds** under 2 CPUs, with reported maximum RSS
734,268 KiB (about 717 MiB), no swaps, and exit zero. That RSS is the command
measurement, not a sampled peak of aggregate container memory. The whole
experiment had a 3 GiB memory/swap ceiling.

With source features already prepared, Olise's pair comparison/crop rehash
took about 0.44–0.46 seconds. This excludes decoding and feature preparation;
it is not a production per-candidate latency promise. The pilot uses no GPU
or quality model and makes no online capacity or scaling claim.

- Python guard tests cover valid/invalid geometry, distributed support,
  multi-moment consensus, source immutability, exact-prefix tail handling,
  and unavailable-media classification.
- Existing Go video and reviewed-corpus tests pass, including the preserved
  Raphinha threshold boundary.
- A new derived-hash regression fixture preserves automatic Olise recovery
  and the four-second partial-composition warning without committing media.
  Its tests invoke production matching in both directions.
- Both runs ended with `EXPERIMENT_COMPLETE`; source arrays, every proposal,
  resulting hash sequences and per-case outcomes remain in the ignored
  `scratch-audit-2026-09-10/crop-experiment/` evidence directory.

## Approved historical follow-up

The approved lookup resolved six exact assets, not whichever clip a rank or
superseded share currently leads to. The two retained Raphinha 37′ files
passed the stored MD5 and byte-size checks; SHA-256 pins were recorded before
offline decoding. All four other media requests returned **410 Gone**, in
agreement with `object_reclaimed_at` in the read-only database lookup.

| Reviewed keep-both case | Exact media | Crop-aware result |
|---|---|---|
| Raphinha 14′, Elche–Barcelona | Both reclaimed September 7 | Not tested |
| Raphinha 37′, Barcelona–Athletic Club | Both retrieved and verified | Still separate in both input orders |
| N. Pierre 58′, Philadelphia–Inter Miami | Both reclaimed September 3 | Not tested |

Raphinha 37′ is the direct goal edit versus the tactical-analysis edit with
freeze frames, markings, and explanatory text. Contact sheets confirm shared
goal footage but distinct compositions; the existing human `keep_both` label
is unchanged. Both current routes fail: the longest primary span is 17 samples
with three misses, and the sustained span is 47 with five misses, below the
required 30 and 50. Neither input order yields an eligible spatial pair or
crop proposal, so neither adds a match. This is a passing case for this fixed
detector, **not evidence that it understands tactical edits generally**.

All 381 stored hashes reproduce exactly (122 direct, 259 tactical). The direct
file decodes one extra terminal sample, excluded under the same tested
exact-prefix-only rule used for Mariano. Source hashes/provenance, both pair
results, and the explicit unavailable cases are retained under the ignored
`scratch-audit-2026-09-10/crop-experiment/historical-verified/` directory. The
runner emits `HISTORICAL_COMPLETE tested_pairs=1 unavailable_pairs=2`; an empty
transformed-evidence file is expected because no crop was proposed.

Pinned assets and byte identities:

| Case/side | Asset ID | MD5 |
|---|---|---|
| Raphinha 14′ left | `66bbd0db-39ac-5c16-8c9c-7e4aa345b3bb` | `4bbd4001c4af2f88253557af79ff644b` |
| Raphinha 14′ right | `d671e2d7-10cb-5d2e-891d-c27afcba3431` | `131e11af2673a16f774c864550254c93` |
| Raphinha 37′ direct | `1bf3471a-2edf-5369-8f37-ee0a275739b1` | `76e8ad94ef7875f24a9c52a2b3b07a5a` |
| Raphinha 37′ tactical | `9112a86b-bec0-5f4a-be38-15e96d6da337` | `1fcbfca6c9194b15fd6a00f7b09047e1` |
| Pierre left | `2f2d9279-da29-5c2c-9e4a-46d2f14db7ac` | `412a1e00ff558edec185524630780066` |
| Pierre right | `8dafc77f-0f82-5d1a-91a3-ea5c121cfaf6` | `c8dd1a01908b6109f9ef8ddccbb066de` |

Pierre's exact pair was resolved against the existing local hash snapshot:
it alone reproduced both historical minimum-threshold boundaries, 15 for
27/30 and 19 for 45/50. Production reads then checked only those two assets.
That identifies the regression pair; it cannot supply missing pixels.

The retrieved direct file's SHA-256 is
`0176b83c2c3ca8d20ddbe9fc563738c28a73fb55b1e607b51b179aa475923e60`
(2,756,426 bytes); tactical is
`5a33285c6ddc49dc5e61c49fec179268ce13c08f31d4c8ec29a13b66b70c7fe4`
(1,766,513 bytes). No replacement media, restored objects, or external-source
substitutes were used. Saved hash-only regressions still run, but cannot
validate spatial normalization for reclaimed media.

## Unfinished safety gate and next design boundary

Do not raise the Hamming threshold or attach this detector directly to
`IsUpgrade`. The next boundary is a directional substitute decision using
spatially supported temporal coverage and quality: a shared excerpt can
establish correspondence without justifying replacement. Preserve unsupported
footage as unknown content, not automatically disposable padding. Resolve
geometry-order stability and fill the missing hard-negative media coverage
before proposing a production contract, implementation dependency, or
persisted hash version. A small, bounded regression-media corpus independent
of public playback retention is worth proposing separately; this experiment
does not change retention or preserve production objects indefinitely.

## Parked production-integration sketch

The user chose to return to FF-081 graph selection and the existing dHash
overlap work. Crop detection is deferred; the following preserves the
discussion, **not an approved implementation or deployment plan**:

- Keep exact-MD5 ownership and the current dHash routes as the cheap paths.
  Consider bounded crop analysis for unmatched pairs within the same event
  and timestamp-verification category, not arbitrary cross-event searches.
- Stored dHashes cannot recover geometry. A runtime implementation needs
  source pictures and reusable per-variant features, with explicit CPU,
  memory, I/O, cache lifetime, and pair-count limits. Existing Garage retention
  remains authoritative; missing media is unknown evidence, not a match.
- Decode, feature extraction, and crop rehashing belong in activities, not
  replayed workflow code. Pass bounded, versioned evidence back, not decoded
  frame arrays. The public MP4 is unchanged; the crop is only a comparison
  representation. Original stored hashes remain separately identifiable.
- A possible first rollout is observation-only: record proposed geometry and
  coverage without changing placement, popularity, or visibility. Its full
  decode/storage/scheduling cost must be measured; the 0.45-second Olise pair
  timing is not added latency per incoming clip. Background execution still
  consumes resources and requires a budget.
- A later selector must distinguish a direct shared-footage relationship
  from a justified replacement. Preserve serialized final placement and
  account for assets changing while asynchronous comparisons run; do not
  attach new crop matches directly to today's `IsUpgrade` fold.

Restart at the [tool contract](../../../scripts/audit_video_crop/README.md)
and the results above. Scripts and derived-hash tests do not require live
services, but full spatial reruns require the checksum-pinned MP4s and local
input manifests in the documented ignored research directories. Those files
are not a repository-backed media archive. Do not silently substitute current
ranked clips, count reclaimed originals as passing tests, or repeat the failed
historical fetches expecting the same shares to regain bytes.

The [aligned-section experiment](./video-overlap-review-2026-09-08.md)
continues independently using existing stored hashes. Neither this crop
detector nor adoption of a learned picture-quality model is a prerequisite
for resuming graph/substitution policy design.
