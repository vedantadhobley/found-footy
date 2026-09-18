# Cancelo first-goal selection — 2026-09-16

Read-only production inspection plus offline frame review. No production
mutation, search, inference call, keeper change, or deployment. This extends
[FF-081](../../todo.md#ff-081--pairwise-quality-policy-is-not-a-stable-cluster-order).

## Pinned event and public state

Barcelona–Racing Santander, fixture `1570385`, João Cancelo 8′, event
`38e83784-dfcf-48a9-ae77-f0db2860d6fb`. This is his first goal, not the 36′ goal.
Production application images report `8c836e0`.

The event API at approximately 20:22 UTC returns phase `complete` and one
video, `s_2c9a1c7ac739`: verified at extracted minute 7, rank 1, popularity 63.
The latest selection receipt at 20:09:40.021384 UTC has three selected assets:
the public keeper plus verified `3e43cfc6-e7dd-5ea3-841a-58720d1facad` and
unverified `633c5036-13ec-53ea-8a4f-44609b6cf512`, each popularity 1.
FF-078 hides those two singletons; they are not retired by deduplication.

There are 25 retained accepted MD5 assets and 65 accepted candidate sightings
(59 duplicate, three promoted, three superseded). The public keeper's own
MD5 occurred once. Its 63 is direct matching-source support, not 63 identical
copies and not a picture-quality score.

## Four original-media comparisons

| Label | Asset ID | Duration | Dimensions | Reported fps | Bitrate |
|---|---|---:|---|---:|---:|
| Shown | `390ecb96-137d-58a5-b7fb-da174baeaee2` | 58.885 s | 1280×736 | 60.005 | 1,547,317 |
| Previous keeper | `2d409812-d431-5228-aa83-89ed92ee8e37` | 58.474 s | 1280×720 | 60 | 1,579,406 |
| Shorter replay | `362bd708-50aa-59a9-a9fc-53ecc09c4cdc` | 30.278 s | 1434×828 | 60.020 | 3,397,040 |
| Official-account cut | `9204a3c3-de56-5050-b9fc-18eab761a9da` | 9.621 s | 1920×1080 | 25 | 4,974,419 |

The selection receipt at 19:47:53.812627 UTC records the shown asset becoming
the winner. Reproducing the metadata comparator explains the previous keeper's
loss: the duration difference is within 15%; spatial bitrate densities differ
by less than 10%; the final pixel-count comparison therefore favors 1280×736.
Frame rate, decoded picture quality and overlap coverage are not inputs.
The two shorter alternatives lose on duration before later metadata tiers.

Original objects were fetched directly, not through superseded share URLs,
and verified against stored MD5 and byte count. Decoding ran in a capped,
network-disabled container. Local evidence is in the gitignored
`scratch-audit-2026-09-16/cancelo-first/` directory.

Sampled pictures show:

- The previous keeper contains earlier buildup. Its sampled clock starts
  around 06:45, versus 07:10 in the shown clip's corresponding first sample.
  Both samples are approximately four seconds into their respective files.
- The shown clip contains later replays through about 08:03 and a white
  rectangular overlay near the lower-right picture. The previous keeper has
  different broadcast branding. These are different edits, not equal coverage.
- Action frames at displayed 07:10 look clearer/more contrasty in the previous
  keeper to the reviewer. This is a tentative visual observation, not a user
  preference label or an objective full-motion quality measurement. The
  samples are not exact frame registrations.
- The shorter replay contains later replay footage and crowd reaction. Its
  larger bitrate does not establish whether it should replace the main clip.
- The official account's 1080p cut shows celebration in all nine one-second
  samples, not the goal action. Better metadata alone cannot choose the main
  goal video.

SHA-256 identities:

| Label | SHA-256 |
|---|---|
| Shown | `1528b2e798d885cdf87d9035e3e37c0bbeb975ecca6dcde69be0197990c79122` |
| Previous keeper | `e62299ad1e82f18b768d4845efb6c430459fd413579d1f108b9cab0cd1ef7901` |
| Shorter replay | `1bcd620d03150264637a353e6115f3ab753c4b852627d9848c6d64d2de180863` |
| Official-account cut | `18e273c7e097f4b623783a6cdec071e095e6187a858831cdd2fbc10d80749fe0` |

## Selection is not public rank or timeline coverage

Current placement uses the metadata comparator. The restoration planner then
adds eligible variants without a directly matching selected keeper. Existing
keepers seed that planner; public rank and popularity do not choose its seed.
Restoration does not require complete timeline coverage or quality dominance
by the direct match. Public popularity filtering and ranking happen afterward.

Therefore the graph fills gaps in **direct-match support**, not gaps in footage.
It does not currently choose public rank 1 and then retain complementary
segments. The [reversible-selection proposal](../proposals/reversible-video-selection.md)
already separates matching, replacement suitability and set selection.

This case supports testing coverage-aware replacement against known originals.
It does not settle a quality metric, approve minimum-cover selection, change
popularity ranking, or override the user's singleton-visibility rule. Preserve
the previous keeper and shown clip as a new quality/context tradeoff pair;
do not label either a complete substitute merely because both last 59 seconds.

## Complete variant and support investigation

A second read-only snapshot at 20:34:08.879836 UTC still contains 25 assets,
65 accepted sources and the same last receipt. All 25 have their own accepted
validation. All original objects were read and matched their stored MD5 and
byte count (183,756,243 bytes total); the four earlier downloads were reused.
Six-frame contact sheets were inspected for each variant. Native frames and
the earlier denser celebration samples supplement that bounded visual screen.
This is not a full-motion human preference review or a new cadence benchmark.

The offline `analyze.go` uses production `BestAlignment`, the recorded
12/27-of-30 OR 16/45-of-50 policy, own verification and hash-version boundaries.
Each accepted candidate ID is counted once per direct match, including self.
It reproduces all three selected receipt scores exactly: 63, 1 and 1.
No cached popularity on a retired asset is used as its current support score.

The following numbers are **exact tweets / recomputed direct support**.
For hidden assets, the latter is their score **if selected**, not their old
stored aggregate. Per-clip scores overlap and cannot be added as unique tweets.
Indices address the frozen snapshot and local `vN.mp4`/`vN.png` files; asset
prefixes are unique within this event. Frame rates remain reported values.

| N | Asset prefix | Seconds | Dimensions | FPS | Exact | Direct | Sampled footage |
|---|---|---:|---|---:|---:|---:|---|
| 1 | `123e4bcd` | 8.448 | 1280×720 | 60 | 9 | 16 | First replay angle; added watermark |
| 2 | `6330a03b` | 10.688 | 1280×720 | 60 | 1 | 44 | Goal action; added watermark |
| 3 | `929e0d08` | 10.922 | 1280×720 | 60 | 4 | 42 | Goal action; different crop/overlay |
| 4 | `9f3a905f` | 10.645 | 1280×720 | 60 | 13 | 44 | Goal action; most frequent exact file |
| 5 | `2d409812` | 58.474 | 1280×720 | 60 | 9 | 48 | Earlier buildup, goal, celebrations |
| 6 | `146a9546` | 14.037 | 1280×720 | 60 | 6 | 44 | Goal action; different color/branding |
| 7 | `390ecb96` | 58.885 | 1280×736 | 60 | 1 | 63 | Public keeper: goal, celebrations, partial replay sequence |
| 8 | `0c8f7615` | 15.893 | 1280×720 | 30 | 3 | 44 | Goal action; player border and text overlays |
| 9 | `840364ac` | 13.839 | 1254×720 | 42.37 | 1 | 7 | Later replay angle |
| 10 | `aa5bac97` | 58.885 | 1280×736 | 60 | 1 | 63 | Same visible edit as public keeper |
| 11 | `633c5036` | 44.352 | 1920×1080 | 29.66 | 1 | 1 | Replay/celebrations; apparent filmed display, no verified clock |
| 12 | `a5395799` | 15.936 | 1280×720 | 30 | 1 | 44 | Goal action; same branding as 8 |
| 13 | `362bd708` | 30.278 | 1434×828 | 60 | 1 | 17 | Longer replay sequence plus crowd reaction |
| 14 | `8189fd6a` | 21.674 | 1280×720 | 28.04 | 2 | 17 | Replay sequence; alternate branding |
| 15 | `3b66373a` | 10.688 | 1280×720 | 60 | 1 | 44 | Same hash sequence as 2 |
| 16 | `d49470d5` | 14.037 | 1280×720 | 59.86 | 1 | 44 | Goal action; same branding as 6 |
| 17 | `e70cb871` | 8.490 | 1280×720 | 59.99 | 1 | 16 | First replay angle; different added watermark |
| 18 | `17bdc274` | 6.826 | 1248×704 | 35.02 | 2 | 40 | Short goal-action cut |
| 19 | `cffcee43` | 15.082 | 1280×720 | 60 | 1 | 17 | Replay sequence, ending during later angle |
| 20 | `3e43cfc6` | 11.584 | 1280×720 | 60 | 1 | 1 | Later replay angle; no qualifying direct match |
| 21 | `a8ca53e2` | 58.491 | 1280×720 | 60 | 1 | 48 | Same visible buildup/goal edit as 5 |
| 22 | `de940c5d` | 9.621 | 1920×1080 | 25 | 1 | 16 | Celebration-only sampled sequence |
| 23 | `20050567` | 9.621 | 1920×1080 | 25 | 1 | 16 | Same hash sequence as 22 |
| 24 | `9204a3c3` | 9.621 | 1920×1080 | 25 | 1 | 16 | Same hash sequence as 22; official account |
| 25 | `98bd868d` | 9.621 | 1920×1080 | 25 | 1 | 16 | Same hash sequence as 22 |

There is no identified clean 1080p goal-action alternative in this accepted
corpus. Four of the five 1080p variants are the same celebration sequence;
the fifth visibly has display-like texture/distortion and is unverified.
The latter is a reviewer suspicion, not a new automated screen-recording verdict.
It remains selected but filtered at popularity 1. The other filtered singleton,
20, contains genuine-looking replay footage; its missing match is not proof of
a unique angle, and crop/overlay recovery was not tested here.

### A concrete two-clip alternative

The strongest set-level review candidate is **5 + 13**, compared with current
keeper 7. These are hypothetical selected sets, not a repair authorization:

| Public candidates | Direct scores | Unique accepted sources directly supported |
|---|---|---:|
| 7: current combined edit | 63 | 63 |
| 5: buildup/goal + 13: longer replay | 48 and 17 | 63 |

Two source observations support both alternatives: variants 7 and 10. Thus
48 + 17 minus 2 = 63, without exclusive reassignment or double-counting a
source within either clip. Keeping the two existing isolated singletons in
both hypothetical selections accounts for all 65 accepted sources. Both
alternatives pass the unchanged popularity filter; the two singletons remain
hidden. This is direct-match coverage, not proof that every audiovisual segment
is preserved.

The pairwise evidence explains why this is not merely displaying two copies:

- 5 ↔ 7: sustained alignment covers 34.3 s, starting at 24.1 s in 5 and
  0.0 s in 7, with two misses. Earlier buildup in 5 is outside that span.
- 7 ↔ 13: sustained alignment covers 13.7 s, starting at 45.1 s in 7 and
  0.0 s in 13, with five misses. Later replay footage in 13 continues beyond
  that span and beyond the shown clip's ending.
- 5 ↔ 13: neither production route qualifies. Best spans are 0.5 s primary
  and 0.7 s sustained, including tolerated misses; those are not accepted edges.

These are strongest qualifying windows, not exhaustive overlap measurements.
Sampled content independently confirms the earlier buildup and later replay
tradeoff. The current bridge is convenient as one clip, but its overlaps do
not establish complete replacement for both originals.

Source links for human review (superseded share URLs resolve to the current
keeper, so use these or the saved originals to view the alternatives):

- [Current combined edit, 7](https://x.com/ay_ayor/status/2100310450726441112).
- [Buildup/goal alternative, 5](https://x.com/CFC_Janty/status/2100312047556681838).
- [Longer replay alternative, 13](https://x.com/realcabbrizz111/status/2100311203851456798).
- [Most common exact goal cut, 4](https://x.com/AlamyFutbol/status/2100311798394069028).
- [Official celebration cut, 24](https://x.com/FCBarcelona/status/2100314735077908855).

### What this settles and leaves open

Direct support works as designed in this event. A richer edit can match more
source variants without being the best-looking copy. Even celebration-only
variants receive support 16 because accepted longer videos contain that
celebration. Popularity cannot replace goal-content or picture-quality judgment.

Review 5 + 13 against 7 before choosing a new replacement rule. The relevant
tradeoff is one convenient combined cut versus better buildup/replay coverage,
not two hypothetical pristine 1080p goals. Keep the user's singleton rule and
the separate exact/direct support definitions unchanged. No visual preference
is promoted to a user label, and no runtime policy has changed.

The local folder retains `export.sql`, `snapshot.json`, `analyze.go`,
`analysis.json`, `fetch-all.js`, `sha256.txt`, all originals and contact sheets.
Snapshot SHA-256: `53ea044a0925d25b3c80395470bc256fb0a9d72e4c4adede5b93ab4027ef5981`.
Analysis SHA-256: `9334e4aed75a948648d3aa007289821def2446a6e1447c625d23568959d6ea1b`.
