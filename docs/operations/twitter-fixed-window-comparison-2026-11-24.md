# Twitter fixed-window comparison — November 24, 2026

**Result:** TwitterAPI.io recovered every known in-window tweet in both tested
cases using `since_time:` and `until_time:` together. The fresh case excluded
all known outside-window controls. Seven search requests returned HTTP 200;
both filtered searches reached provider-reported pagination exhaustion. This
supports a bounded historical-replay design, not a guarantee of complete recall.
Production queries, configuration and data are unchanged.

## Method and boundary

The [earlier comparison](./twitter-time-filter-comparison-2026-11-22.md) tested
only a lower bound and stopped before completing pagination. One known Milan
native-video tweet was missing inside the returned time range. This follow-up
tests the provider's documented Unix-second operators together, using
`queryType=Latest` and a new cursor chain for each query. See the official
[advanced-search contract](https://docs.twitterapi.io/api-reference/endpoint/tweet_advanced_search).

For the fresh case, two unfiltered control pages supplied forty distinct
tweet IDs and creation times. Bounds were selected inside that inventory, not
from the filtered response. The analysis treats the lower bound as inclusive
and the upper bound as exclusive. It checks known positives, known negatives,
timestamp conflicts, duplicate IDs, within-page order and new-ID chronology
across filtered pages. There were no conflicts or ordering violations in the
sample. Production must retain its chronology checks; this is not proof that
all provider pages are ordered.

The user approved an isolated comparison alongside production searches. Calls
were serial and spaced at least 6.1 seconds after the prior response. The
sixteen-request search ceiling was an experiment/runaway guard, not the paid
account's rate limit or a new production policy. Only seven were needed.
No repeated balance gating was used after the user rejected that extra step.

## Fresh Cucho / Real Betis case

Base query:

```text
(cucho OR hernandez OR "Real Betis") filter:videos
```

Filtered query suffix:

```text
since_time:1795555533 until_time:1795556269
```

The window is **2026-11-24 21:25:33 UTC inclusive through 21:37:49 UTC
exclusive**. The unfiltered control horizon was frozen at 21:42:47 UTC, before
its first request. The upper bound is deliberately earlier than that horizon
so newer known tweets test exclusion as well as older tweets.

| Check | Observed result |
|---|---|
| Known control tweets inside the window | 21 recovered out of 21 |
| Strict-interior native-video positives | 20 recovered out of 20 |
| Tweet exactly at the lower bound | Recovered |
| Known tweets below the lower bound | All 14 excluded |
| Known tweets at or above the upper bound | All 5 excluded |
| Filtered page sizes | 20, 1, 0 |
| Filtered unique tweets / repeated observations | 21 / 0 |
| Returned tweets outside the window | None |

The final empty page explicitly reported no continuation. The two-page
unfiltered control was deliberately capped; it is a known-ID oracle, not a
claim that those forty tweets exhaust the unfiltered search.

## Historical Jashari / AC Milan case

```text
(ardon OR jashari OR "AC Milan" OR ACM) filter:videos since_time:1795383480 until_time:1795383780
```

The window is **2026-11-22 21:38:00 UTC inclusive through 21:43:00 UTC
exclusive**. Both retained native-video IDs were recovered:

| Tweet ID | Creation time on November 22, UTC |
|---|---|
| `2124618906073800950` | 21:39:55 |
| `2124619165491212699` | 21:40:57 |

The second ID is the interior absence from the earlier experiment. Filtered
page sizes were two and zero, ending with explicit no-continuation; neither
tweet was outside the window. One batched
[direct lookup](https://docs.twitterapi.io/api-reference/endpoint/get_tweet_by_ids)
also returned both IDs with matching timestamps. A direct lookup proves current
retrievability, not search eligibility. The historical search oracle is the
retained earlier result plus that lookup, not a contemporary exhaustive
unfiltered search.

## Execution and retained evidence

The corrected run completed at **21:43:40 UTC** with explicit exit zero. It used
the real application's `SearchPage` adapter in a disposable, non-root container
with a read-only root and a 512 MiB cap. It had no production network attachment,
Docker socket, database, Garage or model access. Only the search credential was
passed privately. No media was downloaded, replayed, validated or published.

Before search began, the initial harness stopped on its first balance request.
Its error path did not retain the exact response, so that response is unknown.
A separate offline TLS test reproduced a probe-only HTTP/2 ALPN mismatch. The
probe transport was corrected and tested against a local TLS server before
continuation; that reproduction does not establish the initial API response.
The initial artifacts were preserved, not overwritten. No application client
or production transport was changed.

Totals across both attempts: seven search requests, one two-ID lookup and one
failed balance attempt. No successful balance snapshot or attributable charge
was collected; production used the same account concurrently. Parsed search
observations total 63, including the unfiltered controls and repeated retrieval
across arms. That number is not a reconciled invoice.

Private source, offline tests, preserved initial attempt, dispatch journal,
sanitized page observations, fixed windows, lookup, terminal result and analysis
remain under Git/image-excluded `tmp/provider-fixed-window.JYKncf/`.
The completed run and `comparison.json` are in its `continued/` directory.
No credentials, signed media URLs, raw response bodies or tweet text are included
in this public record.

## Decision boundary

This sample supports using both bounds for a narrowly scoped
[FF-112 historical-replay implementation](../todo.md#ff-112--historical-replay-can-exhaust-pages-before-reaching-the-event-window).
It does not prove exhaustive recall, future provider reliability, exact-event
video relevance or benefit from filtering near-live searches. The earlier
absence is recovered now; its original cause remains unknown.

Next: define immutable historical bounds, source-pinned query/cursor ownership
and honest capped/failed/exhausted coverage outcomes. Keep application-side time
validation, request/deadline safeguards and the normal candidate pipeline.
Live queries remain unbounded; this experiment authorizes no replay, query
change, deployment or public-data repair.
