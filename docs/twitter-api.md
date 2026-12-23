# Twitter API discovery

## Vendor selection

The [route selector](./decisions/2026-12-22-discovery-route.md) shipped in
`200cbadc`. Both workers now use `TWITTER_DISCOVERY_SOURCE=disabled` and
`TWITTERAPI_IO_ENABLED=false`. ESPN remains enabled.
`TWITTER_DISCOVERY_SOURCE=api` selects API acquisition, not
a vendor. A supplied legacy enable flag must agree. With the selector unset,
the older switches below still select the route. Keep credentials for
in-flight API work even if new searches are disabled.

**December 19:** production was configured for TwitterAPI.io, which
returned HTTP 410 and announced discontinuation. The replacement below is
present in the December 23 workers but not enabled. Older rollout and pricing evidence below
describes the original vendor, not current availability.

The [vendor binding](./decisions/2026-12-19-pin-twitter-search-vendor.md)
applies only to fresh natural v2 operations. The existing enablement switches
retain their original names for compatibility. Both must be true for SocialData.
Select `TWITTER_SEARCH_PROVIDER=socialdata` and supply `SOCIALDATA_API_KEY`
privately. Its independent `SOCIALDATA_MIN_REQUEST_INTERVAL` defaults to six
seconds, not the original vendor's paid override. Never set the legacy API
switch to false to select a new vendor: that selects browser mode.

Worker bootstrap registers configured accounts without a network call. A
credential alone never selects a vendor. Queued operations use the saved
policy, not current defaults. Keep old keys through drain. If a pinned client
is missing or its account changed, restore the original configuration before
resuming; an ownership/configuration error can leave the workflow pending.
V1 and operator searches cannot use SocialData. No schema or UI changes.

**December 19 live trial: failed.** Six isolated Latest requests used the
worker client and Unix bounds with `filter:native_video`. Raphinha 1′ full
catch-up returned HTTP 200, zero tweets and explicit null cursor. Raphinha 5′
and Woltemade 42′ initial windows each returned HTTP 500 twice, including
the identical retry. A deliberately empty control using the same operators
also returned 500. No pagination, downloads, OCR, publication or production
changes occurred. Returned-item count was zero; billing was not measured.
The [search contract](https://docs.socialdata.tools/reference/get-search-results/)
documents both time operators and distinguishes server errors from empty
results. No plain-keyword control ran, so this does not distinguish upstream
availability from operator-specific failures. Compare plain Latest, video
filter and bounded queries before another acceptance attempt.

Acceptance before enabling:

1. Verify account access, allowance and intended spend separately. The
   [November trial](./operations/socialdata-acceptance-2026-11-22.md)
   provided six retained responses. The new decoder recovered 80 distinct
   posts with approved MP4s and durations from four pages and rejected both
   error envelopes offline. This does not test fresh URLs or search recall.
2. Run a separately approved bounded live probe: native video with both Unix
   time bounds, continuation, exhaustion (including empty results), media
   delivery and observed charges. Missing cursor fields currently fail closed.
3. Install compatible code on **both** workers before selecting SocialData.
   Keep both accounts available for any retained work. Check a new natural
   operation for provider, pinned interval, bounds, receipts, candidate outcomes,
   publication and terminal completion. Never roll back to an unaware reader
   with a SocialData policy pending.

## Incremental collector — enabled for new natural events

The FF-114 implementation defaults to `TWITTERAPI_IO_LIVE_WINDOWS_ENABLED=false`.
Production enables it on both workers, now running `d35e5bdb` with API after the
[compatible OCR release](./vision-observations.md#november-29-compatible-apiworker-deployment).
That rollout preserved all Twitter settings; the subsequently approved
worker-only OCR activation also leaves search behavior unchanged. The
[November 29 cadence rollout](./operations/twitter-cadence-support-rollout-2026-11-29.md)
deployed support first, then activated `0,1,2,4,6,9,12,16,20` for new natural
operations at 17:23:39 UTC. Existing operations retain their saved policy.
The [November 26 rollout](./operations/twitter-live-rollout-2026-11-26.md)
verified reader recovery and a first natural v2 clip. The
[incremental-range decision](./decisions/2026-11-26-live-search-uses-incremental-ranges.md)
supersedes the numerical draft. Existing v1 operations keep their behavior below.

New natural operations pin either disabled policy or v2 state in the existing
downstream JSONB. Native confirmation and legacy registration stamp natural
purpose; operator preparation stamps operator. Missing-purpose, existing v1 and
operator operations cannot upgrade. `ff-114-twitter-live-windows-v1` preserves old
Temporal commands. `StartTwitterLiveSearch`, `FetchTwitterLivePage` and
`AckTwitterLivePage` reuse shared admission and the immediate candidate consumer.

The retained fixed policy starts immediately, then queries recent frozen ranges every minute
through fifteen minutes, with one minute of overlap. One full-period catch-up
starts at eighteen minutes; requests stop by twenty. Every query pins both Unix
bounds and its own cursor. Normal windows cap at ten pages; catch-up may use the
remaining cumulative 165-request budget. Neither that safety limit nor the
fifteen-unavailable limit is a billing ceiling. Known IDs avoid processing, not
paging; valid provider exhaustion ends a range even when results are unordered.

Receipts commit before return and acknowledge only after candidate ownership.
New heads take priority at page boundaries; retries retain exact cursor/local
cooldown, and spent budgets survive uncertainty/replacement. Missed/capped/invalid
or unresolved ranges remain explicit. Acquisition summary and raw returned-item
counts do not alter clip selection or imply exhaustive recall. Existing media,
hash, vision, support, selection and public contracts remain unchanged.

V2 cursor history retains SHA-256 digests; only the resumable current cursor is
raw. Retained candidate text is UTF-8 bounded to 1 KiB per tweet, without dropping
candidate identities. The complete encoded state is capped at 1.5 MiB to leave
room below Temporal payload limits. V1 retains its existing text/cursor contract.

### Configurable cadence

The [minute-schedule decision](./decisions/2026-11-28-live-search-pins-minute-schedules.md)
adds worker-owned `TWITTERAPI_IO_LIVE_SEARCH_MINUTES`. Blank/unset retains the
fixed default policy. Production uses `0,1,2,4,6,9,12,16,20`, which creates nine
opportunities: an immediate initial range, seven recent ranges and one final
full-period query at minute twenty. Existing two-minute grace sets the new-send
cutoff at twenty-two; already-owned receipts and candidate processing still drain.

Offsets are relative to durable activation. Ordinary lower bounds use the
previous scheduled upper minus overlap, not a fixed two-minute width. The list
and independent one-minute retry cooldown are pinned in existing v2 JSONB;
future config/restarts cannot change a running event. Old v2 JSON still generates
seventeen windows. Typed slice copying and value-based equality preserve the
existing ownership fence. New policy forms reject contradictory old geometry.

Spaces around commas are accepted. Invalid/non-increasing offsets, missing
initial zero, more than twenty entries or a final offset outside 15–30 minutes
fail worker validation. The API and other binaries do not parse this setting.
After compatible readers are deployed to both workers, future schedule changes
need an environment edit and approved worker reload, not an image rebuild.
After the support-only rollout, the separately approved configuration-only
reload activated that list on both workers without rebuilding. The initial
seven active discoveries retained their old policies; natural new-policy
timing, clip coverage and cost acceptance remain to be observed.

**Deployed December 5 in `28fae773`:** the [guarded final window](./decisions/2026-12-03-guard-final-twitter-window.md)
keeps those nine opportunities. New operations on this exact cadence narrow only
the last window, to minutes 2–20, if all earlier windows finished paging before
the first final reservation. Otherwise it searches the full period. Its chosen
query stays fixed for retries and cursor pages. Older operations do not upgrade.

**Local, not deployed:** the [ESPN evidence rule](./decisions/2026-12-18-espn-verified-final-twitter-window.md)
narrows the eligible final range to minutes 6–20 only if this event already
has a clock-verified 1920×1080 ESPN asset accepted before the final due time.
Without it, the minute-2 rule stands. Incomplete earlier paging always keeps
the original floor. The database checks once at reservation, not on each page.

## Retained version-one collector

**Prior release:** workers ran `eaa142bd` after the
[fixture-freshness release](./operations/fixture-freshness-rollout-2026-11-24.md), retaining the
[stage parser](./operations/espn-stage-label-rollout-2026-11-24.md) and
[paid-pacing fix](./operations/twitterapi-paid-pacing-rollout-2026-11-24.md);
API remains on `942f2a21`. API discovery was enabled for new production events on
both workers on November 24. Both workers loaded the retained key, and the separately
approved Bouanga trial completed through a public clock-verified clip. The
additive gate migration is also applied; static Twitter and VNC were not
replaced. See the
[enablement receipt](./operations/twitterapi-release-preparation-2026-11-23.md#production-api-enablement--november-24).
The initial TwitterAPI.io release replaced only X search. The
[direct MP4 change](./decisions/2026-12-19-twitter-native-renditions.md)
also uses the returned rendition; validation, selection, storage and public
updates stay unchanged. Live explicit
Latest succeeded after an unchanged retry; its cursor request returned 503.
The subsequent [bounded live run](./operations/twitterapi-acceptance-2026-11-22.md)
passed cursor recovery and three ordinary MP4 downloads. All three were portrait
and correctly rejected by the existing filter. The later
[production trial](./operations/twitterapi-release-preparation-2026-11-23.md#final-acceptance)
completed fifteen usable scans with 25 calls, one recovered 503 and one public
verified clip. The [first post-release natural goal](./operations/first-natural-api-goal-2026-11-24.md)
then completed with 44 provider requests, no unavailable requests and five public
clips. Sustained multi-event reliability remains unproven. See
[FF-109](./todo.md#ff-109--restore-broad-video-discovery-after-x-search-suspension)
and the [probe evidence](./operations/twitterapi-search-support-2026-11-22.md).

The FF-113 release preserves API policy/configuration and verifies compatible
reload recovery during natural discovery. Initial release identities below
remain historical evidence, not the latest worker tag.

[FF-110](./todo.md#ff-110--failed-api-continuations-can-starve-fresh-searches)
is fixed in the deployed code: an exhausted unavailable-page burst abandons its
incomplete scan and returns to fresh Latest after normal cadence. Owned candidates,
committed receipts and spent budgets remain intact. The
[decision](./decisions/2026-11-22-failed-api-pages-yield-to-fresh-searches.md)
records the reread/billing tradeoff. Both providers have returned upstream
search failures; changing providers alone would not have fixed this flaw. A
[paired follow-up](./operations/twitter-provider-comparison-2026-11-22.md)
returned six successful TwitterAPI.io pages and four SocialData pages with two
recoverable errors; this small sample does not establish long-term reliability.
The subsequent [time-filter comparison](./operations/twitter-time-filter-comparison-2026-11-22.md)
used eight calls each and recovered upstream errors on unchanged retries.
Both accepted `since_time:`, but incomplete continuations and one interior
known-ID absence did not clear filtered recall. A November 24
[both-bound follow-up](./operations/twitter-fixed-window-comparison-2026-11-24.md)
recovered all 21 fresh known in-window tweets and both historical Milan IDs,
including that prior absence; all 19 fresh outside-window controls were excluded.
Seven searches returned HTTP 200, ending both filtered chains with explicit
no-continuation. This supports bounded historical replay, not exhaustive recall
or a live-query change. The application query remains unbounded.
TwitterAPI.io is now the selected production X-search source;
SocialData remains an alternative, not an automatic fallback.

The [post-migration acquisition review](./design/proposals/source-acquisition-refresh.md)
proposes separate live/historical coverage and cost policies. The user selected
the focused [live-media design](./design/proposals/live-media-discovery.md) next:
paid live search, processing reuse and support/visibility; historical backfill
is deferred. The fifteen-scan policy, existing query and pinned running state
below remain unchanged.

The [API-native collection design](./design/proposals/twitter-live-windows.md)
superseded this historical v1 baseline in the November 26 rollout described
above. Configurable cadence is now active for new natural operations;
already-recorded fixed policies and retained v1 histories are not rewritten.

On November 24 the user forwarded a provider incident notice: recent search
503s were acknowledged, recent recovery was reported at 98–99% success, and
failed requests were said not to be charged. Those are provider statements, not
application success rates or a reconciled invoice. The notice recommends low
necessary QPS and avoiding synchronized hourly/half-hourly batches; it links
[search status](https://twitterapi.io/status/search) and
[scheduling guidance](https://docs.twitterapi.io/scheduling). Our event-triggered
searches do not create a fixed hourly batch. The existing shared admission cap
is not continuous traffic; keep retries and observation rather than adding
minute-scale delay or changing queries on this notice alone. No runtime
setting changed in response. Independent live recovery and billing acceptance
remain separate from this provider notice.

On November 23 the user approved TwitterAPI.io for the first controlled trial,
local review and commit, not production enablement. SocialData remains an
alternative. The [trial preparation](./operations/twitterapi-release-preparation-2026-11-23.md)
records the deployed replay-specific selector and remaining production approval
boundaries. The user chose to retain the current key on November 24; it is saved
privately. Both workers loaded it on November 24, and the first source-pinned
production trial completed with `assets_surfaced` and no pending candidates.
The user then separately approved enablement for new events and a worker-only
reload, completed at 16:29:11 UTC. This does not replay earlier missed events.

## Request boundary

### Native-video query selection

The [November 30 decision](./decisions/2026-11-30-api-searches-native-video.md)
selects `filter:native_video` for new API operations only. Its implementation
shares existing query terms, adds a history version gate and preserves the exact
base query from recovered v1/v2 state. Legacy browser and old-version histories
keep `filter:videos`; saved paid operations never upgrade their filter. No
configuration variable, schema, time-window, cadence, name-policy, source-support
or processing change is part of the filter switch. Both production workers run
the new filter as of the [December 5 release](./deployment.md#compose-files);
provider recall and savings have not been measured for the new filter.
After native histories exist, rollback must retain the new version marker and
saved-query handling; a pre-change worker is not a proven rollback. The
[retained-text estimate](./operations/twitter-query-precision-2026-11-30.md)
does not approve a narrower name policy or establish bill savings.

### HTTP and candidate contract

`internal/infra/twitterapi` issues one `SearchPage` call per admitted request.
TwitterAPI.io uses its fixed `/twitter/tweet/advanced_search` endpoint,
`queryType=Latest` and `X-API-Key`. [SocialData search](https://docs.socialdata.tools/reference/get-search-results/)
uses `https://api.socialdata.tools/twitter/search`, `type=Latest` and Bearer
authentication. Both get the frozen query and opaque cursor (initially empty).
SocialData uses `id_str`, `full_text`, `tweet_created_at` and root `entities.media`.
Explicit null or empty `next_cursor` means exhaustion; a nonempty value
continues. HTTP 410 is terminal `endpoint_gone`, not a query syntax failure.
Redirects are refused. The client has no retry loop, quota semaphore or sleeps.
Errors omit response bodies, request URLs, cursors and credentials.

The parser requires explicit tweet inventory and pagination shape. Malformed
pages, semantic error objects, invalid timestamps and cursor loops are failures,
not empty searches. Non-video tweets remain available for chronology checks.
Duplicate tweet IDs merge native-video evidence only when their timestamps
agree; conflicting timestamps reject the page. Page bodies are capped at
4 MiB, parsed tweets at 100 and opaque cursors at 8 KiB.

Only native root video metadata nominates a candidate. Quoted/retweet nested
videos are not a new resolver feature. API candidates use the existing nil
source-reference Twitter envelope and canonical `https://x.com/i/status/<id>`
identity. Historical author/domain URLs collapse by native tweet ID. Repeated
results cannot add another candidate or support credit within the event.
Signed delivery URLs are never stored in receipts or Temporal payloads.

For new results keep the highest-bitrate allowlisted public MP4 and its own
duration. Both the paid receipt and pending candidate retain it in
`VideoPageURL`, distinct from the canonical tweet identity. Only missing or
unsupported renditions still require Syndication metadata. All paths share
download, probe/filter, encoded-media fingerprint, dHash, OCR, graph selection
and placement. API search metadata proves neither media access nor that the
clip depicts the event. Existing content and clock gates remain mandatory.

## Account admission and durable pages

The two existing workers share one PostgreSQL gate keyed by a private SHA-256
credential fingerprint. `twitter_api_request_gates` contains only that scope
and the next admission time. A transaction admits a caller now or returns a
future time; it does not reserve a future turn. The workflow waits with a
durable Temporal timer instead of holding an activity or sleeping in a worker.
Admissions are spaced; this is not a fair FIFO queue or an atomic network-send
transaction. Unusual process pauses can separate admission from dispatch.

A valid provider `Retry-After` extends the shared hold monotonically. An event's
deadline may stop that event before the hold expires, but cannot shorten the
hold for other callers. The gate coordinates only callers sharing this database
and credential. Manual probes or a separate environment using the same key are
outside it and must not run concurrently during acceptance.

Search progress lives in the existing downstream checklist metadata under
`sources.twitterapi`, beside independent ESPN progress. It retains the owner
run, revision, immutable query/window/policy, current cursor, counters, deadline
and at most one sanitized page receipt.

The page lifecycle is:

1. Commit account admission and a strict, revision-fenced request reservation.
2. Make one page call. Persist its receipt or classified failure before returning.
3. Launch every new candidate immediately, then await concurrent observation
   inserts. Existing candidate processing runs alongside the next page/scan.
4. Acknowledge the receipt only after durable candidate ownership. Only that
   acknowledgement advances the cursor or completes the scan.

Repeated reservation delivery cannot authorize another request. Checkpoint and
acknowledgement retries are idempotent. A replacement run claims the exact prior
owner/revision, preserves budgets and pending receipts, and fences stale writes.
Saved receipts replay without another API call. A crash after dispatch but before
receipt commit leaves an uncertain request: its budget stays spent. This does
not promise exactly-once paid HTTP or recovery of an uncommitted response.

## Bounds and stopping rules

The initial policy retains fifteen usable scans and fifteen unavailable
requests, not a new fifteen-minute discovery window. Successful later pages
continue the same scan; a failed later page retains its cursor only within its
bounded retry burst. Already-owned candidates survive every failure. Ordinary
completed scans wait the existing one-minute spacing.

The fixed lower boundary remains event `first_seen_at` minus the configured
lookback, normally three minutes. It never slides forward, and no timestamp
operator is added to the query. An ordered page reaching that boundary may end
the scan. Three consecutive already-owned video IDs may stop later scans only
after trustworthy prior boundary coverage. Unordered pages cannot establish
either shortcut. The whole paid page is processed before a permitted stop.

Defaults cap each scan at ten pages and each fast retry burst at three calls.
Retryable transport, timeout, upstream, rate and response failures consume the
cumulative unavailable budget. Within a burst, bounded workflow delays retain
the cursor. Exhaustion clears only the cursor, cursor history, page count and
burst count, disables the already-seen shortcut, then waits normal cadence for
a fresh Latest scan. The incomplete scan does not count as usable. Cumulative
budgets, fixed floor, deadline and candidate ownership never reset. One shared
pure transition enforces this in normal failures and uncertain-send recovery
under either the same owner or a replacement run. Committed receipts replay
before any abandonment. Authentication,
credit, redirect and invalid-request failures stop this source. Quota deferrals
consume no request or unavailable allowance.

The database pins a finite source deadline from the existing search-loop budget:
`(usable + unavailable) × (browser query timeout + scan spacing)`. This prevents
quota-only waits from leaving discovery open indefinitely. It does not cancel
already-owned clip processing. A pending saved receipt is processed before
budget/deadline completion.

The request-reservation allowance is remaining usable scans × page cap plus remaining
unavailable requests: at defaults, at most 165 page reservations for a fresh
event. Requests are counted before dispatch and never refunded. This is a call
bound, not a dollar cap: the vendor charges returned tweets, including repeats.
It does not deduplicate billing across scans, events or separate clients.
Abandoning a failed continuation may therefore reread and bill earlier results;
the existing finite request allowance still applies without refunds.

## Configuration and history compatibility

The worker and replay CLI share the first two settings in
[`.env.example`](../.env.example). Only workers need the vendor settings:

```dotenv
TWITTER_DISCOVERY_SOURCE=disabled
TWITTERAPI_IO_ENABLED=
TWITTERAPI_IO_LIVE_WINDOWS_ENABLED=false
TWITTER_SEARCH_PROVIDER=twitterapi_io
SOCIALDATA_API_KEY=
SOCIALDATA_MIN_REQUEST_INTERVAL=6s
TWITTERAPI_IO_API_KEY=
TWITTERAPI_IO_REQUEST_TIMEOUT=35s
TWITTERAPI_IO_MIN_REQUEST_INTERVAL=6s
TWITTERAPI_IO_MAX_PAGES=10
TWITTERAPI_IO_MAX_PAGE_ATTEMPTS=3
```

The checked template disables X. **Omitting the selector does not disable X**:
it restores the legacy API/browser choice. The previously approved production
override is `TWITTERAPI_IO_ENABLED=true` on both workers.

Failure retries start at one second and double within the existing page retry
burst, independently of this admission interval, capped by normal scan spacing.
The account gate and provider Retry-After still apply before every send. The
[paid-pacing decision](./decisions/2026-11-24-api-retry-backoff-is-independent-of-pacing.md)
records the deployed 100 ms production override after verified credit purchase.
This allows roughly ten admissions/second across both workers, with headroom
below the published twenty/second allowance. Existing operations retain their
pinned interval; code/template defaults remain six seconds for trial use.

The six-second interval is conservative for the observed trial limit of one
request per five seconds; it is not a paid-plan throughput claim. Approved
operator tuning may change it after allowance acceptance. Construction does
not call the vendor. The key never enters workflow configuration/history.
Disabling new API discovery retains the client when a key is configured so
recorded API work can finish. Keep that credential until such work drains;
changing credentials mid-search fails the pinned account check.

`ff-109-twitterapi-page-search` preserves old browser command histories. New
enabled histories use `StartTwitterAPISearch`, `FetchTwitterAPIPage` and
`AckTwitterAPIPage` inside the existing `EventWorkflow`. No service, task queue,
workflow type, public endpoint, NATS subject or frontend cutover is added.
ESPN remains an independent producer, and completion still joins both sources
and owned candidate work. Candidate-only replays continue to suppress fresh discovery.

An operator search replay may explicitly select `--search-source=twitterapi`
while global enablement stays off. Preparation pins that choice to its exact
operation; input alone cannot grant it. The `ff-109-replay-search-source-v1`
marker enables recovery of the verified pending-row source and requires it to
match input before discovery or candidate work. Missing-source historical rows
retain worker-configured behavior. The CLI skips Firefox only for the prepared
API source and does not parse its credential. See the
[source-pinning decision](./decisions/2026-11-23-replays-pin-search-source.md).

API mode suppresses new event-browser provisioning and browser maintenance
traffic. Already-scheduled maintenance returns an explicit skipped result.
Legacy activities and fleet cleanup dependencies remain for historical work;
this change neither removes nor stops the Twitter/VNC containers.

## Validation and release gates

Offline adapter tests cover exact request shape, refusal/redaction, bounded
parsing, native video metadata and Retry-After. Real PostgreSQL tests cover
shared-worker admission, migration/reapply, owner fencing, strict reservation,
receipt/ack retry, uncertainty, cancellation, cursor progress and long holds.
Workflow tests cover immediate processing before acknowledgement, later-page
recovery, lost completions, quota timers, legacy histories, ESPN joining and
observation-write failure without premature completion. Accepted/rejected API
candidates also traverse the normal hashing, vision, placement and publication
workflow checks; vision rejection cannot place a clip.

Release and acceptance boundaries:

- Complete repository gates and review the exact source/diff.
- The approved [bounded live test](./operations/twitterapi-acceptance-2026-11-22.md)
  passed explicit-Latest cursor recovery and discovered MP4 downloads. Three of
  six searches still returned 503; passing this access gate is not a sustained
  reliability or promotion claim. No denial was bypassed.
- Rotation was recommended for the chat-disclosed key; the user explicitly
  chose to retain it on November 24. Keep it private; see the
  [credential receipt](./operations/twitterapi-release-preparation-2026-11-23.md#private-credential-and-dry-run-preparation--november-24).
- Migration `20261122_01_twitter_api_request_gate` and compatible API/worker
  images are deployed and verified in production. Private credential storage is
  complete. The separately approved worker-only recreation enabled API discovery
  for new production events on November 24. No Compose file changed.
- Verify source selection, request/candidate accounting and natural downstream
  publication. The controlled trial passed through public REST and measured
  placement/completion publication. The natural Deniz Gül event subsequently
  passed source/page/candidate accounting, drained processing and public REST;
  its linked trace distinguishes Core NATS handoff from browser delivery.
  Sustained concurrency/coverage acceptance remains. Keep old-browser dependencies
  until their histories drain.
- A true single-event trial uses an explicitly prepared source-pinned replay.
  The global enable flag, one enabled replica or an alternate task queue does
  not isolate an event. The compatible operator/worker code and credential are
  loaded. The exact approved Bouanga operation completed; subsequent new-event
  enablement was separately approved and applied. Additional historical replays,
  purchases and provider switches still require their own authority. See the
  release preparation above.

The account gate and finite request budget do not prove vendor reliability,
coverage, redistribution rights or a particular browser's receipt of updates.
