# TwitterAPI.io bounded implementation acceptance — November 22, 2026

## Scope and result

The user approved at most six billable search requests and three discovered
clip downloads, with no production changes, purchases or model calls. The
isolated run used the new `internal/infra/twitterapi` adapter, explicit Latest,
the existing query builder and the existing Syndication/ffmpeg media path.

Result: explicit Latest pagination recovered after a 503, sixty distinct native
video posts decoded, and three discovered MP4s downloaded and probed. All three
were portrait and correctly failed the existing aspect-ratio filter. No clip
was promoted, no OCR ran and no production state changed.

This closes the basic cursor-recovery and permitted-download access checks.
It does not prove sustained vendor reliability, event correctness, landscape
clip coverage, an end-to-end promotion or browser receipt. Three of six search
calls returned HTTP 503. The integration remains local and default off.

## Isolation and budget

- One private, single-use launcher marker prevents accidentally repeating the
  same six-call allowance. The credential was read from an ignored private env
  file, not printed or placed in process arguments.
- One capped disposable runtime container, no production network membership,
  database/S3/Docker-socket mounts, or loaded production environment. The runtime
  image supplied ffmpeg; the probe linked the new local adapter implementation.
- At least 6.1 seconds after each preceding search completed. No other manual
  caller ran as part of this test. The shared PG gate was tested separately
  offline, not claimed as exercised by this isolated single-client run.
- Maximum 100 MiB and 100 seconds per selected media attempt. Resolution chose
  the ordinary highest-bitrate variant on the normal media host. No alternate
  geography, proxy, account, host or quality retry was used after a denial.
- Sanitized pages, final result and MP4s remain ignored private artifacts under
  `tmp/twitterapi-final-acceptance.60bP6I/`, outside image/Git inputs. No raw
  provider response body, API credential or signed MP4 locator was published.

## Search evidence

Each query was the unchanged builder result for the player and canonical team,
with `filter:videos`, no query age operators and explicit `queryType=Latest`.
Failed cursor calls retained the exact cursor. Calls used the real adapter's
35-second request deadline and sanitized typed failures.

| Call | Query context | Page | Result | Duration |
|---|---|---|---|---|
| 1 | Rio Ngumoha / Liverpool | First | 200; 20 videos, newest-first | 11.717 s |
| 2 | Same | Cursor | 503, retryable upstream error | 6.262 s |
| 3 | Same cursor unchanged | Cursor retry | 503, retryable upstream error | 6.762 s |
| 4 | Ardon Jashari / AC Milan | First | 200; 20 videos, newest-first | 8.159 s |
| 5 | Same | Cursor | 503, retryable upstream error | 4.350 s |
| 6 | Same cursor unchanged | Cursor retry | 200; 20 videos, newest-first | 4.879 s |

The Jashari first page spans 20:51:00–19:17:02 UTC; its cursor page continues
19:15:53–18:41:19 UTC. All sixty parsed IDs were distinct and valid, with no
within-page time reversals. The Ngumoha first page spans 21:01:16–20:58:31 UTC;
its cursor remained unavailable within the approved allowance.

The returned-tweet component is $0.009 at the previously verified list price.
This is not a measured bill or a claim about what the three failures cost.
The test made no account-balance/top-up request. A successful cursor retry
proves a viable request, not that every unavailable cursor will recover.

## Media evidence

Candidates were native videos after the fixed event boundary, prioritizing
the scorer's name in the tweet text. Their relevance was not inferred from
successful download; the ordinary downstream OCR/content checks remain required.

| Tweet ID | Bytes | Probed dimensions | FPS | Seconds | Existing filter |
|---|---|---|---|---|---|
| `2124609112042287500` | 8,140,479 | 1080 × 1920 | 25 | 31.417 | Reject: portrait aspect |
| `2124608840637313055` | 11,034,518 | 1080 × 1920 | 50 | 42.517 | Reject: portrait aspect |
| `2124608827790360602` | 368,477 | 368 × 640 | 23.790 | 5.718 | Reject: portrait aspect |

These three successes show that the earlier explicit geographic denial is not
a blanket media-path failure. They do not override that earlier denial, prove
rights to rehost, or justify changing the content/shape filters.

## Release boundary

Local validation passed `make check-short`, `make build`, affected-package
offline race tests and the new real-Postgres gate/state/activity race tests.
The accepted/rejected API workflow pipeline tests also passed race, vet and lint.

The full `make test` root run reported one failure in
`TestMediaCandidateReferenceMigration`: its fixture removed only its historical
ledger entry while leaving the newer gate migration recorded. That correctly
triggered the ledger-gap guard. The fixture now removes the complete suffix,
matching other historical migration tests; its real-Postgres race rerun passed.
No migration or gap protection was weakened. Unaffected passing root results
were reused, and the two nested-module full test stages passed separately. The
entire nineteen-minute PG package was not repeated after this test-only fix;
do not describe the original `make test` invocation as green.

The [API ledger](../twitter-api.md) owns configuration and recovery behavior.
Production migration, exact image rollout and source enablement remain separate
approvals. Rotate the chat-disclosed trial key before persistent use. Natural
candidate validation/promotion and publication remain post-enable acceptance;
no frontend or NATS cutover is required.
