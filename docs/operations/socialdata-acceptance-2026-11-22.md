# SocialData bounded acceptance — November 22, 2026

## Scope and result

The user supplied a newly created key after requesting an alternative to
TwitterAPI.io. The isolated comparison was capped at six searches and three
clip-download attempts. It made no purchase, signup, production change or model
call. The private helper passed offline Go vet and compilation.

SocialData returned four successful pages and two HTTP-500 failures. Eighty
distinct native-video posts had valid string IDs/timestamps and newest-first
page order. Liverpool completed three pages; Milan's first page recovered on
retry, but its continuation failed at the final permitted call. This is working
access, not a clean reliability result or an application integration.

## Isolation and request contract

The key is stored in an owner-readable, Git-ignored env file excluded from image
builds. It entered the capped disposable container through `--env-file`, not
terminal output or shell arguments. Rotate chat-disclosed keys before persistent
use. The container had 512 MiB/two CPUs, a read-only root, no production network
membership and no database/Garage/Docker-socket mounts or production environment.

The helper called only `https://api.socialdata.tools/twitter/search` with Bearer
authentication, unchanged query-builder output, explicit `type=Latest` and the
opaque cursor. It added no query time operators. Requests waited at least
6.1 seconds after the preceding completion and had a 35-second deadline. Retries
counted toward the six-call cap; account errors would stop the run. A one-shot
marker prevents accidentally rerunning the allowance.

The existing Syndication best-variant resolver, ffprobe and hard filter handled
media with 100 MiB/100-second limits. No OCR, hashing, placement, S3 upload,
event replay, public notification or denial workaround ran. Private raw
responses, sanitized pages/results and MP4s are retained under ignored
`tmp/socialdata-acceptance.ctSzr7/`; credentials, signed locators and tweet texts
are not published here.

## Search evidence

Started November 22 at 23:59:27 UTC and completed November 23 at 00:00:40 UTC
(November 22 local time). Query contexts match the prior
[TwitterAPI.io trial](./twitterapi-acceptance-2026-11-22.md).

| Call | Query context | Page | Result | Duration |
|---|---|---|---|---|
| 1 | Ngumoha / Liverpool | First | 200; 20 videos | 2.214 s |
| 2 | Same | Cursor | 200; 20 videos | 1.763 s |
| 3 | Same | Cursor | 200; 20 videos | 2.439 s |
| 4 | Jashari / AC Milan | First | 500; upstream fetch failure | 25.642 s |
| 5 | Same request unchanged | First-page retry | 200; 20 videos | 1.068 s |
| 6 | Same | Cursor | 500; upstream fetch failure | 5.774 s |

Both errors have `status: error` and the documented failed-to-fetch-data message,
without a tweet array. They are search failures, not individual tweet failures
or empty results. No authentication, balance or rate error occurred.

Observed native media is at `entities.media`, not `extended_entities`; identity
is `id_str`, time is `tweet_created_at`, and text is `full_text`. Native
`video_info` supplies MP4 variant metadata. Future adapter work must use this
observed shape rather than TwitterAPI.io's field paths. Numeric IDs are not
parsed through floating point. Cursor pages advance chronologically, with no
repeated IDs in this sample.

The returned-tweet component is $0.016 at the
[published search price](https://docs.socialdata.tools/getting-started/pricing/),
not an independently measured bill. The vendor runs were several hours apart,
not simultaneous; four versus three successful pages does not establish better
recall or statistically superior reliability. Both providers need error handling.
See the [search contract](https://docs.socialdata.tools/reference/get-search-results/)
and [error contract](https://docs.socialdata.tools/getting-started/errors/).

## Media evidence

| Tweet | Ordinary media-path result |
|---|---|
| `2124624189575291128` | Existing unexplained CDN-403 class; zero bytes, no retry/bypass. |
| `2124615479956492576` | 1,850,306 bytes; 1280 × 720, about 24 fps, 8.128 s; metadata hard filter passed. |
| `2124653243133473222` | 31,841,811 bytes; 1080 × 1350, about 60 fps, 41.771 s; rejected aspect ratio 0.800. |

Sample selection favored scorer-name and eligible-landscape metadata hints;
the previous vendor sample did not use the additional dimension hint. This is
not a controlled quality comparison. A metadata pass does not establish event
correctness: normal OCR/content validation remains required before placement.

## Follow-up

SocialData has no application adapter and is not enabled in production. No
provider selection changed. Any further paired comparison needs a new bounded
allowance; this run's six-search/three-download allowance is exhausted.

Review also confirmed [FF-110](../todo.md#ff-110--failed-api-continuations-can-starve-fresh-searches):
the local API producer can retry one bad continuation until its global budget
ends, without refreshing Latest. This is an undeployed local design flaw, not
evidence that current production uses this path. Settle freshness behavior before
enabling either provider; preserve paid receipts/candidate ownership and finite
cumulative budgets under any correction.
