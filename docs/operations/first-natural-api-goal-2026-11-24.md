# First natural API-search goal — November 24, 2026

**Result:** Galatasaray–Aston Villa's Deniz Gül goal at 77′ produced a
clock-verified public share 81.457 seconds after first local detection. That
includes the intentional sixty-second confirmation window; workflow start to
first placement was 21.398 seconds, not 81 seconds of media processing.
TwitterAPI.io supplied every candidate. ESPN supplied the incident but no clip.
The natural event finished successfully with five publicly listed clips.

## Scope and identity

This is a bounded retrospective of the first natural published goal after the
[18:04 paid-pacing](./twitterapi-paid-pacing-rollout-2026-11-24.md) and
[18:18 stage-label](./espn-stage-label-rollout-2026-11-24.md) worker releases,
not an audit of every fixture. SQL ordered all share creations after 18:04:24 UTC;
this was the earliest event, and the same fixture had only this canonical event.
The earlier manual Liverpool/Szoboszlai replay is excluded.

- Fixture `1649987`; ESPN match `401915300`, play `55622709`.
- Event `b92a8fac-17ed-4005-9e40-f492f626f625`, generation one;
  occurrence `688b3116-7c48-4555-8b78-721773fd5421`.
- Workflow `event-b92a8fac-17ed-4005-9e40-f492f626f625`;
  run `e49860a1-a863-4d61-8777-0a0fc60366dd`.
- Both inspected workers run `44a17fde33831501b8d627d4b36bfc6bf732c7dd`;
  API runs `942f2a212361689ad7d20ef7aea992302f821349`.
  Local metadata fix `86d77fab` is not deployed and cannot explain this result.

Evidence: scoped production SQL SELECTs, container image identities, full
retained Temporal history through the read-only UI API, and the event REST GET.
History contains 11,239 events and 2,301 completed activity executions. No
history-limit failure was observed. All times below are UTC on November 24.

## First-clip timeline

| Boundary | Observed time | Interpretation |
|---|---|---|
| First source receipt | 19:19:49.037563 | Stored `first_seen_at`, not the physical goal time. |
| Canonical event insert | 19:19:49.063069 | Detected generation. |
| Stable confirmation | 19:20:49.071477 | `event.stable` payload; 60.034 s after first receipt. |
| Temporal workflow start | 19:20:49.097072 | 26 ms after confirmation. |
| First API-page activity start | 19:20:49.213016 | First page; no provider retry. |
| First page receipt | 19:20:54.871323 | 5.658 s after activity start; includes gate/client/storage work. |
| Candidate observation insert | 19:20:54.914027 | Tweet `2125308674424115239`; API-search Twitter candidate. |
| Download/stage start → complete | 19:20:54.913553 → 19:20:56.205144 | 1.292 s; queued 27 ms. |
| Hash start → complete | 19:20:56.218202 → 19:20:58.014700 | 1.796 s; queued 4 ms. |
| Validate start → complete | 19:20:58.129350 → 19:21:10.469969 | 12.341 s; queued 14 ms. |
| First share row created | 19:21:10.494867 | `s_45ec818632c1`, verified, extracted minute 76. |
| Placement activity complete | 19:21:10.523927 | Placement runtime 32 ms. |
| First update publication complete | 19:21:10.543539 | Producer activity succeeded after durable placement. |

The candidate download starts before its observation insert completes, consistent
with concurrent launch/persistence. Validation runtime includes frame preparation,
model work and evidence handling; it is not isolated inference latency. The
first clip's largest measured post-search stage was validation. Its short queue
wait does not support a first-clip capacity bottleneck. Source-to-display delay,
physical-goal-to-source delay and React receipt/render latency were not measured.

## Search contributions and cost evidence

ESPN completed fifteen available polls with `context_bound=true`,
`clips_seen=0`, `policy_skipped=0`. It contributed no candidate. TwitterAPI.io
used Latest with the unchanged query
`(deniz OR gul OR Galatasaray) filter:videos` and fixed lower boundary
19:16:49.037563. Every one of the 666 stored candidates has the historical
nil-reference Twitter envelope; the workflow's API activities prove acquisition
through the new API path, rather than browser search.

The source completed fifteen usable scans, 44 request reservations and 44
committed page receipts, with zero unavailable requests. There were 58
`FetchTwitterAPIPage` activity executions: fourteen returned without a new paid
page, so activity count is not provider request count. Pinned admission was
100 ms; allowance was 165 reservations, not a credit cap. Pages per scan were
`8,5,8,3,3,3,2,2,2,2,1,1,2,1,1`; no scan reached the ten-page cap.

Receipts record 880 parsed tweet observations, all video-bearing, covering 697
distinct IDs and 183 repeated ID observations. Of those observations, 849 were
inside the fixed window, collapsing to 666 unique candidate URLs; 31 observations
were below the floor. Repeated IDs were not processed as new event candidates.
For example, IDs `2125311132080751097` and `2125311101005152591` each appeared
three times. Two pages were unordered; one page established floor coverage.
Paid-page activity runtime was median 2.673 s, maximum 11.992 s. These are
activity durations, not isolated provider network latency.

The 880 parsed observations are evidence of repeated returned inventory, not a
reconciled billable-tweet or credit count. Provider raw inventories/billing rules
may differ from parsed receipts. Actual debits, dollar cost and remaining
credits were not measured. No paid account endpoint, new search or model call
was invoked for this audit.

## Candidate outcomes and measured load

| Final outcome/reason family | Candidates |
|---|---:|
| Promoted | 12 |
| Superseded | 2 |
| Duplicate | 69 |
| Rejected: aspect | 336 |
| Rejected: explicit CDN geographic denial | 164 |
| Rejected: duration | 50 |
| Rejected: resolution | 13 |
| Rejected: not soccer | 18 |
| Rejected: screen recording | 1 |
| Rejected: no video variant | 1 |
| Pending / failed | 0 / 0 |

All 666 `DownloadAndStage` activities completed, but that is not 666 successful
media-byte downloads: resolution, CDN denial and media filters return terminal
outcomes through the same activity. Forty unique processing paths reached hashing
and forty reached validation; exact-media followers avoided repeated work.
Sixty-five placement activities also account for accepted duplicate/support
updates, not sixty-five new shares. Every scheduled activity completed on its
first attempt; history has no activity failure or timeout event and no failed
workflow task. Rejected candidates are expected policy outcomes, not worker
crashes or unavailable API searches.

Across the whole event, validation runtime was median 14.813 s, maximum 26.527 s.
Validation queue wait was median 7 ms, maximum 39.543 s; the longest wait ran
from 19:21:13.041788 to 19:21:52.584509. This proves a later queue burst, not a
need to raise the model concurrency cap. Download activity runtime was median
0.351 s, maximum 47.006 s; maximum queue wait was 0.901 s. Hash runtime was
median 1.360 s, maximum 10.496 s. Broad search plus geographic/shape rejection
was the dominant candidate-volume cost. The event's roughly seventeen-minute
lifetime also includes the intentional one-minute gaps between scans; it is not
seventeen minutes of continuous inference.

## Public result, completion and limits

First share `s_45ec818632c1` was subsequently superseded. Its accepted bytes are
asset `5a910c4a-c78d-5380-9578-354dd748451e`; the original candidate is now
superseded with winner `98e2fd00-48ea-5be9-a237-947d174ac81d`. Fourteen share
rows remain: twelve active and two superseded. REST returned only these five
after the existing singleton-visibility rule, not fourteen public clips:

| Rank | Share | Clock verified | Extracted minute | Direct support |
|---|---|---|---:|---:|
| 1 | `s_31215460b235` | yes | 76 | 67 |
| 2 | `s_fb164ad83a65` | yes | 76 | 11 |
| 3 | `s_5dda172ac180` | yes | 76 | 2 |
| 4 | `s_86765cb811e9` | no | — | 5 |
| 5 | `s_210a8b3bd699` | no | — | 2 |

The top clip was created at 19:21:39.257177. Minute 76 is the observed broadcast
clock accepted against the canonical 77′ event by existing tolerance. Support
scores overlap and must not be summed into distinct event sources. Seven other
active singleton shares are hidden, not removed. Clock-unverified clips remain
a semantic-admission limit: this audit did not visually confirm their relevance.
No media was downloaded for review.

The workflow completed at 19:37:28.044455 with `assets_surfaced`; the checklist
closed at 19:37:28.017201. No candidate, request, saved receipt or checklist
remains pending for this goal. All 66 `PublishEventUpdate` activities succeeded,
including the final completion update. The adapter uses Core NATS `Publish`,
not an acknowledged JetStream publish: activity success proves producer handoff,
not a retained broker receipt or browser delivery. Targeted REST independently
proves the public read projection and `phase=complete`; neither proves React
receipt/render in a particular browser.

At the final bounded fixture check around 19:43 UTC, the score was 1–0,
status `ft`, processing state still active during ordinary terminal grace.
The ESPN reader was ready on session generation three with valid lease, fresh
19:43:47.199744 delivery and no recorded failure. Goal work was drained; fixture
observation/grace work was separate. No deployment, replay, provider request,
model inference, media mutation or production write was performed by this audit.

Relevant contracts: [event workflow](../orchestration/event.md),
[continuous confirmation](../football-reconciliation.md),
[Twitter API acquisition](../twitter-api.md), and
[public visibility/feed contract](../api.md).
