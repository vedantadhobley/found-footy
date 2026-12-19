# Narrow the final Twitter search when ESPN already supplied verified 1080p footage

Accepted December 18, 2026. Extends the [guarded final window](./2026-12-03-guard-final-twitter-window.md)
for new natural operations on the measured nine-search schedule. Not deployed.

At the first reservation for minute 20, use the following half-open ranges,
relative to search activation and truncated to whole Unix seconds:

| Evidence | Final range |
| --- | --- |
| Any earlier window did not finish paging | Original floor through minute 20 |
| All eight enumerated, no qualifying ESPN clip | Minutes 2–20 |
| All eight enumerated and qualifying ESPN clip | Minutes 6–20 |

The first eight searches, one-minute overlap, deadline and processing pipeline
do not change. Missing earlier coverage always wins over the savings rule.
Enumeration means provider exhaustion, not proof that indexing was complete.

For the same event, require an accepted ESPN sighting before the scheduled
final search, even when admission is late. Its observed asset must be retained,
1920×1080 and clock-verified. Use the share verdict if present, otherwise the
earliest stored acceptance, as in video selection. Superseded and never-public
variants count; removed shares, credited replacements and pending work do not.
Never wait for ESPN. A Twitter clip cannot supply the evidence on its own.

The reservation transaction reads that evidence once and commits the chosen
query before HTTP. No additional workflow, schema or configuration. The
operation policy pins `espn_final_cutoff`; absent means the old rule. Retries,
cursor pages and replacement owners use the saved query. Drain incompatible
workers before rollout or rollback: older validators reject minute-6 geometry.

## Evidence and limits

December 6–17 UTC: 550 completed natural searches for surviving events.
The read-only replay reproduced 781 public clips and their ranks. Of 520
searches using the minute-2 bound, 88 met the new condition. Excluding their
final-window tweets from minutes 2–6 removed 38 candidate sightings, including
three votes for already represented assets. No accepted variant, public clip
or rank was lost. A blanket minute-3 rule instead lost the only source for
Yuito Suzuki's clip and the leading clip for Francesco Camarda.

Only December 17 had complete page receipts available for cost modeling:
38 searches, 866 successful pages, 6,001 returns and 342 empty pages.
Nine searches qualified. With fixed pages and the
[per-request minimum](https://twitterapi.io/pricing), 270 fewer returns
saved 257 billable units of 6,343 (4.1%, about $0.039). This is not an
invoice or a forecast. Different queries can change pagination and recall.
Check new operations' saved ranges, paid returns and actual clip coverage
after rollout; keep shared retrieval separate.
