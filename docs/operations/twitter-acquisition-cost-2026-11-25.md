# Paid Twitter acquisition review — November 25, 2026

**Result:** repeated successful retrieval, not an outage or duplicate candidate
insertion, dominates the sampled high-volume event. The user deferred Control
revision work and prioritized Twitter acquisition cost. No search policy,
production state or deployment changed during this inspection.

## Release and observation boundary

At the inspection, production workers ran `eaa142bd`, API ran `942f2a21`, and
the retained browser service ran `39e94571`. Later local runtime changes add
default-off exact-media OCR reuse, not paid-search savings. Deploying those
changes alone would not reduce Twitter retrieval charges.

The recent approximately thirty-minute worker-log sample ending around
**19:23 UTC** contained 265 successful page calls, five HTTP 503 outcomes and
one transport error. This is an observed adapter-call sample, not an invoice,
daily rate or guaranteed count of physical HTTP transmissions. Concurrent
events explain some traffic; one event explains most repeated pagination.

## Completed Adeyemi 55′ example

Event `2833ba44-28af-4c5c-af6e-4058b975b471`, fixture `1649996`, completed at
**19:22:37 UTC** with `assets_surfaced`. Its retained state records fifteen
usable scans, 161 request reservations and six unavailable attempts. Other
completed goals first detected that afternoon used 18, 18, 28, 32 and 42
reservations each. These are per-operation counts, not a uniform event cost.

The inspector read the completed Temporal history through the internal UI GET
API, pinned run `9f442e02-1b86-4f17-9034-27480edd80a6`, and deduplicated page
receipts by reserved request number. It checked conflicting repeated receipts
and observed the completed-workflow marker. The inspection made 22 history GETs;
it made no search, media-download or model request.

| Measurement | Value |
|---|---:|
| Successful retained page receipts | 155 |
| Parsed tweet/video observations | 2,998 |
| Distinct returned video tweet IDs | 587 |
| Repeated video observations | 2,411 (80.4%) |
| Pages whose video IDs were all previously returned | 101 |
| Pages with three consecutive previously returned IDs and an ineligible stop | 129 |
| Pages reaching the ordered lower time floor | 1 |
| Unordered pages | 5 |
| Durably owned event candidates | 557 |

Receipts span **18:59:12–19:22:34 UTC**. Returned IDs include posts outside the
client-side time floor; they must not be equated with owned candidates. The
previously-returned-ID measurements use all video IDs, not just the owned set
used by the production seen-stop predicate. Failed
partial scans can restart without advancing the usable-scan ordinal, so one
ordinal can contain more than ten successful receipts across cursor chains.

The existing seen set avoids duplicate candidates. It does not avoid the charge
for receiving the same post again. Its stop requires prior trustworthy floor
coverage; unavailable/disordered/capped scans can prevent that shortcut. This
reproduces the [earlier busy-event finding](./live-media-baseline-2026-11-24.md#why-the-seen-tweet-shortcut-did-not-stop-repeated-paging),
not a new missing-set bug. Removing the guard is not lossless in the saved cases.

At the provider's [published price](https://docs.twitterapi.io/pricing), the
2,998 observations have a **$0.4497 list-price estimate**, including $0.36165
attributable to repeated observations. These are not measured debits or promised
savings. Filtered queries can change inventory, latency and coverage.

## Timestamp-stop experiment

The user approved a retained-data comparison before a larger redesign. Eight
completed event histories supply **796 successful receipts**: the earlier seven
events plus Adeyemi. The current-rule model reproduced all original pages and
candidate membership before any alternative was evaluated. Six direct Node
characterization tests passed for whole-page intake, eligibility, disorder,
failure/reset behavior and the per-page known-ID streak. Independent source and
model review checked the reconstruction boundaries.

The alternative changes only timestamp stopping: an ordered page containing
any video older than the floor ends its scan and enables the existing known-ID
shortcut. Every eligible candidate on that paid page is still processed.
It does not discard the page suffix or bypass permission for three-known stops.

| Sample | Original pages | Alternative pages | Candidate IDs omitted |
|---|---:|---:|---:|
| Adeyemi 55′ | 155 | 154 | 0 |
| Mbappé 64′ | 150 | 57 | 49 |
| Other six events | 491 | 487 | 0 |
| Total | 796 | 698 | 49 |

For Mbappé, the original tenth page already contained old tweets but did not
qualify as an entirely-old page. First-old stopping grants permission for later
known-ID stops; those account for most of the reduction. A read-only join of
the 49 omitted candidates found **18 accepted duplicate outcomes, 25 rejected
and six failed**, with no promoted rows. These are post candidates, not 49
distinct clips. Accepted duplicate evidence can affect support and visibility;
the result does not prove unchanged public output or an acceptable recall loss.

For Adeyemi, the first scan already reached the floor. The new condition saves
only its final old-only page. A subsequent upstream failure at **19:00:57 UTC**
revokes permission; later scans fail to reestablish it. Requiring an entirely-old
page is therefore not the main cause of this event's 155-page workload.

The run retains original scan starts, page contents and usable-scan ordinals.
After a hypothetical stop it skips that ordinal's remaining pages, including
any abandoned retry chains; it does not invent earlier scans or replacement
responses. Old fixture request gaps revoke permission, but a gap across scan
boundaries has incomplete failure-placement evidence. The primary alternative
does not change retention in those failure-bearing scans. Fifteen pages omit
nonvideo timestamps, so an old nonvideo stop cannot always be reconstructed;
the experiment uses positively identified old videos and flags that uncertainty.
This is an API-page adaptation, not a replay of an actual browser DOM.

### What the out-of-order flag means

`twitterAPIReceipt` sets the flag when a later item within one page has a newer
parsed creation time than its immediately preceding item. Equal times are
allowed. The flag is not a failed HTTP request, arrival-order check or model
clock result. No comparison across page boundaries is performed.

Adeyemi's five flagged pages contain 7–10 reconstructible adjacent inversions
each. One sequence is **19:01:15 → 19:01:40 → 19:00:31 → 19:01:31 UTC**.
Another pair goes from **18:59:26 to 19:18:20 UTC**. Times are reconstructed
from receipt time minus retained positive tweet age, rounded to seconds; raw
provider bodies and missing timestamps are not reconstructed. The
[`decodePage` implementation](../../internal/infra/twitterapi/decode.go) reads
root `createdAt`, normalizes instants and preserves first-occurrence array
order; it does not sort or take timestamps from quoted media. This establishes
disorder in retained parsed results, not the upstream cause of that disorder.

The application explicitly sends `queryType=Latest` for the first page and
every continuation; the request-boundary test covers both. The provider's
[current advanced-search guidance](https://docs.twitterapi.io/api-reference/endpoint/tweet_advanced_search#collecting-large-result-sets-search-in-time-slices)
also warns that cursor pagination can jump back toward newer tweets and
recommends bounded time slices or a new upper-bound query. That warning concerns
cross-page progress; our retained example separately establishes within-page
inversions. Do not interpret requesting `Latest` as a reliable strict-order
guarantee, or locally sorting one page as proof about subsequent pages.

No flagged page in this sample contains an old video, so ignoring the ordering
check for timestamp stops produces the same alternative totals. That is not
evidence that ignoring order is generally safe. One old result does not prove
that later pages contain no newer unseen results.

The collector, sanitized Adeyemi receipts, six tests, comparison report and
read-only outcome query are retained privately under
`/tmp/found-footy-paging-review.AStcm3/`; earlier fixtures remain in the baseline
artifact directory. The run made no paid search or model call and changed no
production state. Do not deploy the first-old condition alone as a proven
lossless cost fix. Windowed acquisition still needs its own cost/recall acceptance.

## Account visibility and next slice

### Expanded publication-time check

A separate read-only analysis of the same eight histories deduplicated 6,846
candidate IDs per event and reconstructed creation times from positive retained
ages; no first observation had a clamped zero age. Of the 5,727 candidates first
observed after scan one, the counts older than the preceding scan's start minus
60/120/180/300 seconds were **12/1/1/1**. Relative to the current scan's start,
the corresponding counts were **1,571/109/3/1**. Adeyemi lacks fetch-start times,
so its first-receipt proxies make marginal thresholds less precise.

The persistent outlier is tweet `2125667733207687453`, created about
**19:07:35 UTC** and first returned at **19:19:58 UTC**. It did not appear in
earlier retained video inventories; its stored outcome is rejected. Prior
capped/disordered scans prevent attributing this solely to indexing latency.
Do not turn these first-discovery-age counts into a measured overlap recall rate.

There were **984 candidates first received after fifteen minutes** from workflow
start: **788 actually created after fifteen minutes** and **196 created earlier**.
The original seven-event report's 911 late discoveries split into 720 later-created
and 191 earlier-created posts. Final receipts span 15.63–23.44 minutes after
workflow start; every event's final scan introduced new candidates. A strict
fifteen-minute publication horizon changes current coverage and needs an explicit
product decision. Candidate counts do not identify useful or unique clips.

### Source and billing interpretation

Source comparison found that preserving fifteen scans did not preserve a fixed
retrieval volume. The browser caps ten viewport scrolls; the API caps ten full
result pages. These are not equivalent units. The browser's
[`scrollAndExtract`](../../internal/twitter/search_scroll.go) ends at the first
eligible organic tweet older than its floor. The API's
[`twitterAPIReceipt`](../../internal/activity/discovery/twitter_api.go) requires
the entire page to be older and ordered before granting floor coverage. The
conditional seen-stop already exists in both paths; it is not a newly missing
API seen set. No matched browser/API run measured a before/after volume ratio.
Browser retrieval incurred no vendor per-tweet charge; repeated successful API
retrieval does. Existing broad queries also overlap between events, with separate
candidate ownership and clock verdicts still required.

An additional aggregate read found 1,237 request reservations across 23 November
24 operations and 377 across eleven November 25 operations, with eighteen
unavailable attempts in total. This includes retained operations, not just the
sampled event, and does not reconstruct manual probes, actual returned-item
totals or the account's payment/debit history. Do not equate these reservations
with a reconciled balance decrease.

One authenticated [account-info GET](https://docs.twitterapi.io/api-reference/endpoint/get_my_info)
succeeded. It returned only `recharge_credits` and `total_bonus_credits`, not
daily usage, payment history or the dashboard's runway calculation. Do not
infer the forecast's averaging period from this response. Account-specific
balances remain outside public documentation. The published starter allowance
is up to $1; a particular grant requires account evidence, not an assumption.

The next slice is the [API-native collection design](../design/proposals/twitter-live-windows.md):
freeze each query window, keep cursors attached to that exact query, and separate
new-head scheduling from acknowledged enumeration and unfinished ranges.
Pin existing v1/replay behavior and retain incomplete intervals honestly.
Verify live known-ID recovery and returned-item cost before enabling bounds.
Do not substitute an arbitrary lower request cap, blind three-known stop,
slower concurrency or an OCR-only redeploy for that work. Numerical cadence,
overlap and horizon remain separate decisions. The retained-data diagnostic
passes above made no paid search; the separately approved comparison follows.

## Near-live frozen-window comparison

The user approved **at most twelve additional search sends**, including retries,
for one live event. The search test uses existing production receipts as controls;
it includes no paid unfiltered control searches, tweet-details lookups, balance
reads, media downloads, model calls, production writes or configuration changes.
A separately approved metadata-only lookup follows below.

Target: Isak 82′, event `4c705ffb-cb90-4080-8b16-9250a45a3db6`, fixture
`1649998`. A read-only source/history capture completed at **22:00:08 UTC**,
retaining 247 previously observed native-video candidate IDs. Creation times
are reconstructed from receipt nanoseconds minus positive retained age, rounded
to milliseconds; all captured control creation times land on whole seconds.

All three arms use the production base query, explicit `Latest`, and the same
frozen exclusive upper bound of **22:00:08 UTC**:

| Arm | Inclusive lower bound | Known initial in-window IDs |
|---|---|---:|
| 120-second overlap plus one-minute cadence | 21:57:08 UTC | 21 |
| 180-second overlap plus one-minute cadence | 21:56:08 UTC | 29 |
| Delayed repeat of the first arm | 21:57:08 UTC | 21 |

The last arm starts at least 120 seconds after the first request. Each chain
has at most four sends and stops early at provider exhaustion; caps remain
inconclusive. Every send is journaled before dispatch and spaced at least
6.1 seconds after the preceding completion. Persistent connection/HTTP2 retries
are disabled in the isolated probe transport. A consumed marker prevents an
automatic rerun or budget reset. No fallback provider or extra call allowance
is included.

The sender's offline tests and binary build passed in the pinned Go container
without external network access. The live executable runs non-root in a capped,
read-only container on the ordinary bridge, without production-network attachment
or Docker socket. Private source, binary hashes, controls, dispatches and result
artifacts are under `tmp/live-window-acceptance.A7poC0/`.

### Terminal result

The probe started at **22:00:35 UTC** and finished at **22:02:50 UTC** with
explicit process/launcher exit zero. It made **nine searches**, all HTTP 200;
each arm used three calls and reached explicit provider exhaustion. No 503,
429, malformed response, cursor cap, timestamp conflict or range violation was
observed. The delayed repeat started **120.066 seconds** after the first arm.
No unused allowance was spent on filler calls or an automatic rerun.

| Arm | Calls | Parsed returned tweets | Frozen initial controls recovered |
|---|---:|---:|---:|
| Three-minute range | 3 | 28 | 20 / 21 |
| Four-minute range | 3 | 37 | 28 / 29 |
| Delayed three-minute repeat | 3 | 27 | 20 / 21 |

Later read-only production history supplied additional controls already observed
before the probe requests. Against all those known-before-request IDs, recovery
was **28/29, 36/37 and 27/29** respectively. These are known controls, not the
entire matching inventory. The same initial control is missing from all arms:
`2125710924069896626`, created **21:59:12 UTC**, first observed by production at
**21:59:26 UTC**. It is 124 seconds above the smaller lower bound and 56 seconds
below the common upper bound, not an exact-boundary ambiguity.

The delayed repeat additionally omitted `2125710837750906914`, created
**21:58:52 UTC**, which both earlier filtered arms returned. The repeat added
no IDs relative to the first smaller-range arm. The windows and query were
unchanged, so observed search inventory was not monotonically increasing.
The cause is not established: removal or changing search eligibility can also
explain absence. This does not prove that time operators caused it.

Both omitted candidates have stored `rejected` outcomes. No accepted-clip loss
was demonstrated for these two; that does not qualify recall for other posts.
Two subsequent **unpaid metadata-only Syndication GETs** returned HTTP 200
without matching tweet/video metadata. They do not establish deletion, ongoing
search eligibility or a general Syndication failure; no positive control was
requested and no media bytes were fetched.

### Separately approved batched lookup

At **22:34:47 UTC**, the user-approved follow-up made exactly one
[tweet-details request](https://docs.twitterapi.io/api-reference/endpoint/get_tweet_by_ids)
containing both omitted IDs. It completed at **22:34:48 UTC** with HTTP 200,
provider status `success`, and an empty `tweets` array. Neither requested tweet
was returned. There were no retries, searches, balance checks, media downloads,
model calls or production writes. Sanitized request/result records are retained
alongside the private comparison artifacts; no credentials, tweet text or media
URLs are retained in those records.

This establishes that the provider did not return either tweet through its
details endpoint at that time. It does **not** establish deletion, explain
their earlier search absence, or prove that time filters caused omissions.
Changing availability remains a possible explanation; current search eligibility
and the omission cause remain unresolved. The batch does not turn the earlier
known-control comparison into a recall pass.

### Search-call cost boundary

The nine responses contain **92 parsed items**. Including the minimum charge
for three successful empty terminal pages, their list-price estimate is
**$0.01425**. This is not a reconciled debit or raw billable-item count. The
latest completed production scan in the initial snapshot had one 20-item page;
it was not a simultaneous exhaustive reference, so this test cannot claim a
measured production savings ratio.

### Interpretation and next gate

The request, both-bound filtering, cursor exhaustion and budget mechanisms worked
in this sample, but the strict known-control recall acceptance **did not pass**.
A successful process exit is not a recall pass. Keep the windowed policy default
off; do not describe it as lossless or fully validated. The later details lookup
also returned neither omitted post, leaving their availability/search-eligibility
history unresolved. This is not permission to expand either completed test.
No further paid calls are running.

Private `comparison.json` retains controls-before-request, later controls,
identity-level omissions, inventory changes, timing and limitations. The
[implementation plan](../design/proposals/twitter-live-windows.md#verification-and-release-gates)
remains a proposal; no runtime or production change resulted from this test.
