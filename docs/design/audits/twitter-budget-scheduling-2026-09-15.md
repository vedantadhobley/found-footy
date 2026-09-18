# Twitter quota, cadence, and coverage research — 2026-09-15

## Scope and disposition

Research only. Production remains on `8c836e0`; no search query, runtime policy,
workflow, database, shared cookie, or deployment changed. The separate local
FF-094 clock implementation is not part of this experiment.

The user authorized investigation during the quiet window, not implementation.
At 22:19–22:21 UTC, read-only checks found no running event discovery or Twitter
maintenance workflow and no dynamic production Firefox container. The active
fixture rows were Elche–Real Madrid `1570388` in terminal grace and the old
Cincinnati–DC `1490439` scheduled row. Maintenance was next due at 00:17 UTC.

An isolated Compose browser used the existing cookie file read-only, copied its
session into private tmpfs, and called the actual search handler. It did not
join production networks or expose a port. The safety cap was **20 timeline
requests across this investigation**, with early stop on 429 or reported
remaining allowance ≤10. Actual use was **14 timeline requests**, all HTTP 200,
with no rate-limit response. Temporary browsers and their private profiles
were removed. No LLM or video-download job ran.

Findings extend **FF-038**. Two independently verified extraction boundaries
are recorded as **FF-095** and **FF-096** in the
[issue register](../../todo.md). No scheduling decision has landed.
The separately authorized local extraction fixes are recorded in
[the follow-up](#local-extraction-follow-up); they were not part of the live
research measurements below and are not deployed.

## Why Gallagher stayed extracting

Gallagher 69′, Liverpool–Tottenham, fixture `1635563`, event
`3dce68d6-6796-456b-a715-3688fe5fa4e4`:

- First observed: 20:29:30.402477 UTC.
- Discovery: 20:30:30.3449–20:51:59.5758 UTC, about 21m29s.
- Fifteen usable searches plus five unavailable searches with HTTP 429.
- Four consecutive denials ran at approximately 20:42:55, 20:44:06,
  20:45:16, and 20:46:27 before the reported 20:46:42 quota reset.
- All 127 candidates were terminal: 21 duplicate, 16 failed, three promoted,
  85 rejected, two superseded. This delay was not an outstanding vision queue.

Gallagher, Merino, Mehmeti, and Gnonto responses shared a reset value and
interleaved declines in remaining allowance. That supports a shared
account/session budget, not independent allowance per event browser. These
observations do not distinguish account-only limits from account-plus-IP limits.

The existing recovery preserves fifteen usable observations but retries each
event independently after its delay. It therefore spends requests discovering
that a shared budget is still empty and extends the wall-clock search window.

The displayed Gallagher share `s_b06072157437` came from a tweet estimated to
have been posted 14.85 minutes after first observation and discovered at 18.06
minutes. A hard 15-minute deadline changes real eligibility/discovery behavior;
it is not merely a faster way to run the current fifteen attempts.

## Current code boundary

- [`EventWorkflow`](../../../internal/workflow/event.go) owns usable/outage
  counts and post-attempt spacing. It does not share a quota reservation.
- [`search_evidence.go`](../../../internal/twitter/search_evidence.go) keeps
  the latest timeline status/headers, not a per-request ledger.
- [`search_scroll.go`](../../../internal/twitter/search_scroll.go) starts a
  fresh Latest scan, with ten default scrolls and no pagination continuation.
- [`SearchWindow`](../../../internal/contract/twittersearch/window.go) keeps
  the event-first-seen-minus-three-minutes floor fixed. It permits the
  three-known-video shortcut only after an age stop or an already-permitted
  known stop. Capped, empty, exhausted, or unavailable scans do not establish it.

One search can make several timeline requests. One scroll can make none.
Completing a request does not replenish a quota token as it would release a
concurrency slot. Existing defaults remain unchanged.

## Measured browser cost

Six Gallagher reference scans ran one minute apart from 22:27:22 to 22:32:20
UTC, followed by a quiet Gnonto control and a deeper Gallagher control.
Queries retained the current OR construction and `filter:videos`; the service
added `f=live`. No date or age constraint entered the X query.

The reference cutoff was 22:21:32 UTC, chosen before browser setup. These are
post-match query observations, **not** a live fifteen-minute goal replay.
Reference scans disabled the known-ID shortcut so alternative policies could
consume the same bounded DOM observations offline.

| Capture | Scrolls performed | Timeline requests | Result |
|---|---:|---:|---|
| Six reference scans | 7, 7, 7, 9, 9, 10 | 1 each | Five age stops; last hit cap |
| Gnonto quiet control | 0 | 1 | Age stop, no candidate |
| Gallagher deeper control | 10, cap 40 | 1 | Age stop, 15 candidates |
| Original Gallagher floor, first deep scan | 39 captured extraction batches | 3 | Handler error; cause not retained |
| Original Gallagher floor, repeat | 40 | 3 | Cap reached, 31 candidates |

The original event floor was 20:26:30.402477 UTC. Forty scrolls still did not
reach it during the successful deep scan. Latest searches do not necessarily
recover the whole outstanding interval just because the timestamp stays fixed.

Remaining allowance declined from 49 after the first request to 36 after the
fourteenth, with the same reset value `1789512143`. No observed request was
blocked by the research guard. Counts refer to SearchTimeline-family requests,
not all page resources or a promise about every X quota.

Measurement limits: Playwright request routing disables HTTP caching; the
isolated session and repeated query can differ from a long-lived event browser.
This was a small, quiet-window sample. It does not establish match-day mean
request cost or a universal 50-per-15-minute contract.

## FF-095: partial rendering plus early stopping loses candidates

Two observed tweet IDs illustrate a deterministic extraction failure:
`2099987394518741356` and `2099987113278116053`.

1. In reference scan zero, extraction batch four includes both IDs with
   `has_video=false`.
2. Batches five through seven show those same IDs with `has_video=true`.
3. Production marks an ID processed **before** checking its video eligibility.
   Later observations of that ID in the same scan are skipped.
4. The scan reaches the time floor anyway, enabling the known-ID shortcut.
5. On the next scan, three known candidates occur above these two posts. The
   shortcut stops extraction before recovering them.

Offline replays of the actual Go HTTP handler, not just the Python model,
produce these results from the saved batches:

| Schedule over captured observations | Known-ID shortcut | Candidate IDs collected |
|---|---|---:|
| All six scans | Current guarded rule | 13 |
| Scans 0, 2, 4, 5 | Current guarded rule | 15 |
| All six scans | Disabled in replay request | 15 |
| Scans 0, 2, 4, 5 | Disabled in replay request | 15 |

Skipping scan one happens to leave fewer known IDs in scan two, allowing it to
reach the missing posts. **This does not establish that slower searching is
better.** It shows that observing an ID is not the same as extracting its video,
and early stopping can prevent a later correction.

These are video-bearing tweet candidates, not fifteen validated goal videos.
The captures prove the rendering transition; they do not identify late indexing
as its cause or measure how often production loses unique footage. A separate
synthetic delayed-indexing case also defeats the three-known shortcut even
after a prior scan reached its floor. Treat that shortcut as a heuristic,
never a proof of complete coverage.

## FF-096: non-finite duration can fail the whole scan

The first deep capture returned a handler error after three successful timeline
responses. Its raw error was not retained, so its cause remains **unclassified**.
The repeat succeeded. Do not label the first failure a confirmed duration error.

Code review and a separate constructed handler replay establish another defect:
`duration_seconds=Infinity` reaches the Go JSON decoder and causes an HTTP 500,
discarding previously collected candidates from that call. The JavaScript
guard rejects NaN but accepts Infinity. The defensive decoder also fails on NaN
if passed one; this is not a claim that the current JavaScript emits NaN.

An infinite duration is a valid browser representation for media with unknown
duration, including live streams. See [the browser duration reference](https://developer.mozilla.org/en-US/docs/Web/API/HTMLMediaElement/duration).
Normalize non-finite optional metadata at the extraction boundary rather than
failing unrelated candidates. Production frequency and impact are not measured.

The research wrapper was also adjusted to sanitize only allowlisted metadata
before serialization, so it does not introduce this failure itself. The original
production decoder still sees the unmodified browser result.

## Historical scheduling experiment

The retained input contains 79 event arrivals since the September 13 rollout:
74 surviving discoveries and five later removed events. It preserves first
observation, downstream start, and removal timestamps, not hypothetical future
arrivals. Independent earlier outcome reads found 346 accepted MD5 variants,
22 first discovered after minute fifteen: 13 estimated posted by minute fifteen
and nine posted later. MD5 counts are not unique-footage loss estimates.

The simulator compares four **hypotheses**, not production implementations:

- Current: fifteen usable searches, six-second successful scans and sixty
  seconds between results; denied scans cost eleven seconds plus that delay.
- Fixed two-minute: desired scans at discovery start, every two minutes, and a
  final start at first observation plus fifteen minutes.
- Naive shared pacing: globally space grants at the quota's average rate.
- Adaptive: reserve allowance for near-term final scans and a small new-event
  margin; spread ordinary scans over 60–180 seconds according to known demand.

The adaptive margin is two modeled searches. That number is an experiment
parameter, not an accepted production value. Future events are not consulted
to size a reservation. All deadline policies stop at a hard final-start cutoff.

One-request-per-scan sensitivity, across three quota-window phase offsets:

| Policy | Issued requests | Denied attempts | Missed final starts, 74 survivors |
|---|---:|---:|---:|
| Current fifteen | 1,133 | 18–26 | Not deadline-based |
| Fixed two-minute | 604 | 0 | 0 |
| Naive shared pacing | 1,071 | 0 | 34 |
| Adaptive | 1,091–1,106 | 0 | 0 |

Naive pacing delayed a first scan by up to 342 seconds. Avoiding 429s alone is
not a sufficient scheduling objective. At two requests per scan, fixed cadence
missed 1–4 final starts; the adaptive model missed none. At four requests per
scan, fixed cadence missed 22–27 finals and adaptive missed 0–1. No controller
can guarantee deadlines when available request capacity is insufficient.

The 604-versus-1,133 comparison is modeled request reduction, **not measured
savings or a proven recall-preserving rollout**. Inputs assume a fixed cost
per whole search, six-second duration, a known 50/900-second bucket, and no
manual/maintenance traffic, header lag, transport retries, or cursor costs.
They do not simulate variable per-page admission, restart recovery, or browser
rendering. Some real historical reset headers arrived already expired, so a
clock-based simulation cannot validate the recovery protocol.

Synthetic feed controls show why cadence and coverage must be studied together:
slower scans preserve a quiet stable feed with enough depth; lose posts when
the bounded prefix is too shallow; and can miss briefly visible content.
Increasing depth repairs the constructed shallow-prefix case, not all cases.
X itself does not promise every post will appear in search:
[X search guidance](https://help.x.com/en/using-x/x-search-not-working).

## Proposed next design slice — not yet accepted

1. Repair FF-095 and FF-096 with the saved/constructed handler regressions.
   Neither requires a scheduling redesign or a query-string change.
2. Define a discovery **time horizon**, distinct from scan count, and agree
   whether the final scan may run late after upstream denial or late indexing.
   Recommended starting point: first-seen anchor, quick initial scan after
   debounce, adaptive intermediate scans, and explicit final-scan priority.
3. Give the shared-account admission state one owner within FF-038. Keep
   desired searches queued until grants arrive; do not make each goal probe
   exhausted allowance. Use durable workflow timers/signals for due times and
   grants. Event-driven coordination still needs a timer when only time can
   replenish the vendor quota; there is no vendor push signal in our current
   browser path.
4. Account for actual timeline requests and pagination. A search grant is not
   one network token. Couple depth to outstanding coverage and headroom; avoid
   restarting forever at the same capped prefix. Settle bounded continuation
   and partial-result ownership before implementation.
5. Model unknown/missing/stale headers, out-of-order responses, in-flight
   reservations, shared maintenance traffic, one coordinated recovery probe,
   cancellation, worker/controller restart, overload, and clock skew. No
   assumption of free allowance queries or magically available capacity.

Open user choices: hard versus bounded-late final search; whether posts after
the nominal horizon remain eligible in a late sweep; and what explicit
incomplete-coverage outcome to use when capacity is insufficient. Scheduler
mechanics can then be selected against those requirements.

Public [X API rate-limit documentation](https://docs.x.com/x-api/fundamentals/rate-limits)
explains its published headers, but its endpoint limits are **not** authority
for the private web SearchTimeline behavior measured here.

## Reproduction

[Research tools and retained sanitized corpus](../../../scripts/audit_twitter_budget/README.md)
include the isolated capture, exact production-handler replays, offline model,
arrival timestamps, and DOM/quota observations. Race tests, vet, and Python
tests cover this research surface. No full-system or production rollout test
is implied. The artifact files contain no cookies, captions, usernames, media
URLs, request headers, or raw response bodies.

## Local extraction follow-up

The user subsequently approved FF-095/096 implementation. The runtime now
rechecks incomplete articles during existing extraction passes while handling
eligible video IDs only once. Browser and Go boundaries normalize unusable
numeric duration to unknown without swallowing other extraction errors.
See the [decision](../../decisions/2026-09-15-search-extraction-keeps-incomplete-observations.md).

Current-handler replays recover **15 candidates in every compared policy**;
both affected IDs are recovered in the first scan. Unique counters, known-ID
streaks, and existing stop/availability rules have separate regressions.
Non-finite duration no longer loses the earlier batch. A network-free Firefox
test also executes the real extraction JavaScript, including duration fallbacks
and later video insertion. The historical Python model and the tables above
remain the measured pre-fix baseline, not claims about repaired production.

Verification passed: race-enabled search/service/client/contract and saved-feed
tests; scoped pinned lint; the wider `-short` Go suite across `cmd`, `internal`,
`test`, and `scripts`; all application binary builds; nine historical-model
tests; and the real Firefox synthetic DOM test with network disabled and no
credentials. Database integration and authenticated live searches were not run
for this implementation; no storage contract changed.

No production deployment, query change, scheduler, or quota policy followed
from these local fixes. Late indexing and incomplete scan coverage remain
separate design work.
