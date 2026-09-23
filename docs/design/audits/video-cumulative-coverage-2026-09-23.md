# Cumulative direct-coverage replay — September 23, 2026

## Question and boundary

Can several directly related, technically sufficient clips jointly cover the
measured footage of one current clip, while leaving independent angles and
uncovered context visible? The offline
[`audit_video_quality`](../../../scripts/audit_video_quality/README.md#cumulative-direct-coverage-experiment)
replay now compares that proposed set with the existing anchored one-clip
proposal on the same event snapshot. Neither is a production selection writer.

The experiment preserves the production dHash match routes and exact-MD5
source observations. Edges carry qualified sections on the incumbent's own
timeline, not a cluster-wide identity. It keeps active-picture resolution,
effective cadence, spatial bitrate density and duration separate. Every
witness must have its own accepted share, a non-reclaimed marker, measured
pixel evidence, matching verification category, and no material quality loss.
Several witnesses need one clear technical gain; a single equivalent-quality
superset can win through context. Missing facts or ambiguous minimum sets keep
the incumbent. Searches stop at eight eligible challengers per anchor and
record that bound rather than guessing.

After proposing a set, the replay projects each new clip's direct support from
known exact-MD5 observations, applies FF-078, removes invisible terminal
witnesses, and restores an incumbent if visible direct witnesses no longer
cover it. A source can support several selected clips, but no clip inherits
another clip's aggregate score. Existing roots retain their stored popularity
because older exports may lack complete source attribution; the report marks
that projection limit explicitly.

## Frozen saved-data comparison

The September 20 CSV snapshot contains 518 events, 1,022 current selected
roots, and 584 accepted unreclaimed terminal challengers. Its SHA-256 is
`ef261e32108da83474cde307449f4ca0edcc23adbc8e92a3d065211ee2c92f18`.
With the four exact pixel measurements and four presentation observations
from the reviewed Mbappé/Fofana pairs, anchored and cumulative replays agree:
two single-clip replacements, no additional multi-witness suppression, and no
cross-family reorder. The pixel and presentation inputs have SHA-256
`a99fb94100c76d78c4a6dcb5753ab9f5a88f73dd384d90cadfb9837fb724b767`
and `377d3d69b588ffb60d1b4290dc80e6f7846c4fc6027a0462442e356d2e758acc`.

A second run joined 39 saved pixel measurements but no presentation calls.
It also found no multi-witness suppression. It disagreed with the anchored
baseline on the two reviewed replacements solely because that input lacks
pixel measurements for the incumbent clips, which the cumulative policy
requires. This is deliberate fail-open behavior, not evidence that the
reviewed replacements are wrong. Most of the 1,606 eligible graph nodes still
lack measured pixel facts in either run. Zero additional replacements under
this evidence is **not** a negative finding about the design.

## Natural-case scout

An independent hash-only pass over the same frozen CSV found 158 anchors with
at least two accepted, retained, same-category partial direct witnesses and
no single full witness. Three anchors have a unique minimum set whose direct
sections fully cover the anchor's **sampled dHash timeline**. Nine more
have a near union (at most ten uncovered samples or at most 5% uncovered),
and none exceeds the eight-witness exhaustive-search bound. This is a scout,
not a quality decision or proof that all video footage is covered.

| Event | Current anchor | Minimum direct witnesses | Encoded dimensions |
| --- | --- | --- | --- |
| Denkey 90+1′, Cincinnati–Charlotte | `972c4f6c-2e0a-5d9d-8293-280593b540ec` | `23e47a3c-956e-5b51-8bd6-1af62e096032`, `ff4a8098-4cba-5061-8bd3-8c7890de5aba` | 1080p anchor; both 720p witnesses |
| Saviolo 39′, Trabzonspor–Galatasaray | `350f2545-c449-54c1-9a00-45ef318857eb` | `6f054808-fa11-5749-8386-923e68aafbc5`, `8f6ed0a5-970d-5068-80b8-ebede2d616b3`, `f7f71f8e-9b2e-5200-85e9-5e258891ba92`, `fee1ed78-893e-5f26-b471-6542ea726e21` | 720p anchor and witnesses |
| Surridge 33′, Nashville–Chicago | `325edf26-4022-501c-bf63-8e183265cd24` | `06ce418a-0df6-56da-b70d-2e9417ac8b0a`, `085575bf-fc77-5103-a019-276292b6a1a5` | 1080p anchor; both 720p witnesses |

The three complete unions contain 11 distinct assets. Before the approved
fetch below, none matched an asset ID or exact MD5 in the bounded local FF-081
media cache. Reported dimensions already caution against replacing the two
1080p incumbents with their 720p witnesses; the 720p-to-720p four-witness case
was measured first. The nine near unions must keep their anchors under the
strict current experiment, regardless of apparent quality. Fetching the other
missing production media or checking its object state requires separate approval.

### Saviolo five-file measurement

With explicit read-only production-media approval, the Saviolo anchor and its
four direct witnesses were fetched through the operator media proxy into a
local temporary directory. Every file matched the saved corpus MD5. The
isolated native-frame pixel pass used a network-disabled worker image; its JSON
SHA-256 is
`47725246d5b1afce4c3a05a12026bd26a0a294f8b1c62ef231caa0df196572ea`.
All five measured full-frame 1280×720 with no persistent black padding and no
dominant periodic repeat pattern in the conclusive windows. That observation
does not certify native capture cadence or presentation cleanliness.

| Asset | Role | Cadence credited by offline policy | Spatial bitrate density (bits/pixel/s) |
| --- | --- | ---: | ---: |
| `350f2545-c449-54c1-9a00-45ef318857eb` | current anchor | 60 fps | 2.065 |
| `6f054808-fa11-5749-8386-923e68aafbc5` | partial direct witness | 30 fps | 1.788 |
| `8f6ed0a5-970d-5068-80b8-ebede2d616b3` | partial direct witness | 30 fps | 1.673 |
| `f7f71f8e-9b2e-5200-85e9-5e258891ba92` | partial direct witness | 50 fps | 1.725 |
| `fee1ed78-893e-5f26-b471-6542ea726e21` | partial direct witness | 30 fps | 1.779 |

The same saved-corpus cumulative replay with those exact five pixel records
keeps the anchor as `kept_uncovered`: quality filtering excludes each weaker-
cadence witness before set cover. The four-way hash union is therefore a real
coverage case but **not** a quality-qualified replacement. No 12B presentation
call was needed to reach that result. The event's four other selected roots
still lack pixel measurements; no conclusion is drawn about their quality.
One diagnostic still per file shows visible watermark, advertisement or QR
overlays across this set. The black-padding pass does not classify those
presentation defects, and one still cannot establish their persistence or
relative intrusiveness; no presentation winner was inferred.
Neither the production selection nor any media object was changed.

## Executable cases and next gate

Pure regressions cover two complementary direct clips, overlapping sections
counted once, an interior gap, real effective-cadence gain versus reported-only
FPS, one longer equal-technical superset, ambiguous minimum covers, FF-078
hidden-witness restoration, a non-transitive A–B–C match triangle, unknown
pixels, reclaimed media, opposite verification category, and input-order
independence. The complete offline audit package passes in the pinned Go
container.

The next evidence gate is measured natural multi-variant events, including
retained challengers with complete provenance and media-availability checks.
If they produce differing proposed sets, review those clips and the recorded
section witnesses before considering a second runtime shadow policy. This
audit authorizes no public rank, popularity, visibility, clip, or media change.
