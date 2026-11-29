# API-native live Twitter collection

**Date:** November 25, 2026; policy selected November 26. **Status:** local
implementation deployed as `18ff63a3`, enabled for new natural events; code
default off. The [rollout record](../../operations/twitter-live-rollout-2026-11-26.md)
owns production acceptance. Planning details below preserve implementation rationale.
The [November 29 rollout](../../operations/twitter-cadence-support-rollout-2026-11-29.md)
subsequently deployed `e2ff7779` and activated the explicit
`0,1,2,4,6,9,12,16,20` schedule for new natural operations. The fixed numerical
policy below remains retained history/default, not the newly configured schedule.
The user approved the [incremental-range policy](../../decisions/2026-11-26-live-search-uses-incremental-ranges.md),
followed by separately approved production enablement. This is the
paid-search slice of [FF-114](../../todo.md#ff-114--redesign-live-media-acquisition-processing-reuse-and-visibility);
the [live-media proposal](./live-media-discovery.md) retains processing and
visibility scope. Historical replay and Control integration are deferred.

## Outcome and non-goals

Find new live clips promptly without repeatedly buying the whole event history.
Provide at least fifteen minutes of live collection, durable ownership
and immediate asynchronous candidate processing. Bound spending and report gaps.
Neither the provider nor this application can promise exhaustive search recall.
The user clarified that fifteen minutes is a minimum, not a strict cutoff;
longer coverage with fewer searches is welcome. See the
[accepted product constraint](../../decisions/2026-11-25-live-search-has-minimum-duration.md).

Do not change ESPN incident confirmation, queries' player/team terms, the media
resolver, fingerprints, dHash, OCR, selection, popularity, public DTOs or NATS.
No new service, account scheduler, broker or database table is proposed.

## Evidence and its limits

### November 27: reopen the acquisition policy, not only overlap constants

The user requested a broader review of how and when paid discovery runs. The
[completed-cohort measurement](../../operations/twitter-window-value-2026-11-27.md)
does not settle that design: ordinary overlap recovered useful sources, while
the old-period catch-up mostly repeated inventory. Useful recovery is not proof
that the current scheduling policy is cost-effective.

Keep the selected deployed policy below as the production baseline. Reassess
cadence, range geometry, query breadth and overlapping event acquisition together
before choosing a replacement; do not silently adopt another overlap constant
or treat fifteen searches as a product requirement. The existing minimum live
collection horizon and immediate post-confirmation intake remain constraints.

Compare two candidate strategies against the same outcomes:

- **Front-loaded acquisition, then less frequent larger ranges.** Preserve an
  early responsive phase, then batch newly published inventory while continuing
  to seek better-quality alternatives. Fewer requests save materially only if
  they reduce repeated returned inventory. Later clips may arrive more slowly.
- **Immediate seed, then delayed non-overlapping ranges.** Give each publication
  interval time to become searchable before querying it once, with a bounded
  recovery policy. This reduces intentional rereading but adds discovery delay;
  no observed settlement interval guarantees stable provider results. Optional
  fast-head checks also reintroduce paid overlap and must justify their cost.

Treat query precision separately from cadence. Timing cannot eliminate unique
but unsuitable results, and a blind player-AND-team replacement excludes accepted
source evidence in retained captions. Shared fixture retrieval is a conditional
option for simultaneous incident searches, not a settled new workflow/service.
An offline join of the same surviving cohort found 4,030 event/tweet pairs and
3,891 fixture/tweet pairs; the two busiest Beşiktaş operations shared no owned
tweet IDs and did not overlap in collection time. Fixture sharing alone does
not explain or solve this cohort's dominant repeat retrieval.

Evaluate time to first usable clip, latency of later quality improvements,
accepted variants/support retained, incomplete ranges and estimated paid volume.
Do not optimize request count alone or stop discovery when the first clip
appears. An early phase must be bounded independently of slow candidate/OCR
completion. Preserve immediate candidate processing, event-specific validation,
exact-media identity, direct support and public update behavior.

Different-time/bound queries can change provider inventory; retained filtering
can identify tradeoffs but cannot certify live recall or exact future charges.
Concrete timings and cost/latency acceptance targets remain to be selected.
No replacement policy, implementation or production mutation is authorized by
this review.

The [configurable-cadence plan](./twitter-live-cadence.md) records the user's
later candidate `0,1,2,4,6,9,12,16,20`, with the last entry as the full-period
catch-up. The user subsequently approved local implementation of the CSV
setting, stable per-operation policy, old-v2 compatibility and T+22m request
cutoff. Support is deployed as `e2ff7779` and the setting was activated for new
natural operations after a separate approved configuration-only reload.

The [November 28 follow-up](../../operations/twitter-window-value-2026-11-27.md#november-28-newer-cohort-and-cadence-comparison)
compares early minute-spaced heads followed by two-minute ranges as the next
design candidate. Eleven versus seventeen opportunities is not eleven versus
seventeen paid pages, and wider ranges increase cap pressure. The newer 124-event
cohort has 114 accepted first discoveries in final catch-up and 26 variants with
no other accepted source; do not assume old-period recovery is negligible.
Cadence and removing the full revisit are separate coverage decisions. Targeted
repair requires explicit cursor/cap/termination behavior, not just new bounds.
The numerical replacement, compatibility tests and rollout remain unapproved.

The [current API ledger](../../twitter-api.md) owns production behavior. Same
tweet IDs within an event are skipped before download/OCR, including terminal
candidates restored on recovery. Repeated retrieval still incurs provider cost.
Distinct posts and different events remain separate candidate identities.

The [cost/stop experiment](../../operations/twitter-acquisition-cost-2026-11-25.md)
reproduced repeated paid pages, real within-page timestamp inversions, and the
failure of first-old or ungated-known shortcuts to preserve every sampled
candidate. An accepted duplicate is still evidence; an omitted post is not
necessarily an omitted distinct clip. Do not infer unchanged public output.

The provider documents [both-bound time slicing](https://docs.twitterapi.io/api-reference/endpoint/tweet_advanced_search#collecting-large-result-sets-search-in-time-slices)
and warns that cursor progress can jump toward newer results. A prior
[two-case probe](../../operations/twitter-fixed-window-comparison-2026-11-24.md)
recovered known in-window tweets with Unix-second bounds. It did not qualify
live recall or indexing delay.

The original seven-event receipts had no later first-observed candidate older
than the preceding scan start minus 120 seconds. Adding Adeyemi finds an
exception: tweet `2125667733207687453` was posted around 19:07:35 UTC and first
returned around 19:19:58, over twelve minutes later. Its stored outcome is
rejected. This is first-discovery age, not proven provider indexing latency;
earlier paging/caps may explain it. A two-minute overlap is not a recall guarantee.

In the expanded eight-event sample, 984 candidates were first received after
fifteen minutes from workflow start: 788 were actually posted after that point,
while 196 were posted earlier. Final receipts occurred 15.63–23.44 minutes after
workflow start. A hard fifteen-minute publication cutoff is therefore a product
restriction, not a behavior-equivalent efficiency fix. These are post candidates,
not adjudicated useful clips. The timing policy must be accepted separately;
initial query comparisons retain the current recorded timelines.

## Distinct responsibilities

- **Publication range:** which tweet creation times a query requests.
- **Enumeration:** whether the provider's cursor chain ended for that fixed query
  at that observation time. It does not prove that every matching post was indexed.
- **Discovery deduplication:** whether this event already owns that tweet ID.
- **Processing:** whether the candidate has a final video/content outcome.

Known IDs prevent duplicate processing. They are not an enumeration boundary.
Three-known and first-old retrieval stops remain v1 behavior only. A bounded v2
window ends normally after valid `has_next_page=false` and receipt acknowledgement,
even if the returned array is not chronological. Disorder remains a diagnostic.
This supersedes the earlier draft's ordered-enumeration/frontier requirement,
not production behavior. Never sort one page and infer what later pages contain.

## Selected initial scheduling policy

| Setting | Selected implementation |
|---|---|
| Initial lower bound | Existing event `first_seen_at` minus three minutes |
| Activation | First durably initialized live API operation after confirmation |
| Cadence | One new head opportunity per minute; first is immediate |
| Minimum collection target | Through at least activation plus fifteen minutes |
| Ordinary opportunities | Immediate, then minute-spaced through the minimum; not a sixteen-start lifetime cap |
| Limited extension | One whole-period catch-up at minute eighteen; no adaptive extension loop |
| Ordinary overlap | Sixty seconds: ordinary windows cover two minutes |
| Acquisition grace | Two minutes after catch-up starts: stop new paid sends by minute twenty |
| Event reservation ceiling | Keep 165 as an independent initial safety ceiling |
| Unavailable ceiling | Keep fifteen; failures do not reset it |
| Per-window page/retry caps | Ten successful pages for ordinary windows / three-send burst; catch-up uses remaining total budget |

Fifteen starts at one-minute intervals run from minute zero through minute
fourteen. An immediate start plus a start at minute fifteen is sixteen
opportunities, but neither that count nor minute fifteen is the operation's
mandatory endpoint. This corrects the earlier strict-cutoff draft. The user then
clarified that there should not be many checks after the minimum. The selected
policy has one catch-up at minute eighteen, for seventeen stable window
ordinals total. Its frozen range spans the original floor through minute
eighteen, including the gap after the preceding head. All catch-up pages/retries
use the same remaining request/error budget, not a second allowance. One scan
can still require several paid pages. Seventeen ordinals fit SQL's limit of
twenty without a migration. The catch-up can exceed ten pages without exceeding
the existing cumulative request ceiling; busy retained events exceed two hundred
distinct posts, so the ordinary page cap would defeat this catch-up's purpose.

The November 26 decision supersedes the earlier recent-only late-check draft.
One full-period catch-up is now selected to revisit unusually late-indexed posts,
not an open-ended second discovery phase. No further whole-period pass or budget
reset is allowed. Release and enablement still need separate approval.

## Frozen windows and new results

The initial window is `[original_event_floor, initial_upper)`. It includes the
existing pre-observation lookback and the confirmation/queue interval; it is
not necessarily exactly three minutes long.

Ordinary heads use a recent bounded range ending at a frozen upper time:

```text
upper = min(current eligible head time, accepted maximum collection cutoff)
lower = max(original event floor, upper - current phase cadence - overlap)
query = base query + since_time:<lower> + until_time:<upper>
```

Use Unix seconds and half-open bounds. Round a fractional lower boundary down
rather than skip its second; retain the original event-floor eligibility check.
Do not round an upper bound into the future. Test exact seconds and adjacent
window edges. Retain the same bounds and effective query for the cursor chain.
The request-length check includes the added operators; never truncate names or
remove filters silently to fit the provider's query limit.

Every page is accepted into a durable receipt before returning. Process all
eligible in-window candidates, exclude already-owned IDs, then acknowledge.
Only acknowledgement advances the cursor or completes the window. New candidates
start the existing pipeline immediately; enumeration does not wait for OCR.

Keep small timestamp/identity witnesses for all parsed rows, not just videos,
so bounds and order diagnostics do not depend on reconstructing candidate ages.
Unexpected out-of-window results are explicit protocol degradation: retain
valid in-window intake, but do not certify the window from an invalid result.
Malformed pages and cursor loops are failures, not empty/exhausted coverage.

## Incomplete windows without blocking new footage

Keep one active paid request/receipt and a bounded list of original window
records in the existing source JSONB. A single contiguous coverage frontier is
not the scheduling gate: one failed early interval must not expand every later
head back to the event floor or prevent fresh-head searches.

- New heads take priority at page boundaries. Persist and acknowledge an owned
  receipt before switching; do not cancel it merely because a tick became due.
- Save an interrupted window's exact query, cursor, page budget, retry due time
  and stable identity. Between fresh heads, resume eligible unfinished windows.
- Coalesce missed ticks rather than burst missed searches. Bound the new head's
  width; represent skipped earlier opportunities as explicit unqueried windows,
  not silent coverage or one giant head query.
- Window retry delays are local to that window. Shared account admission and
  provider `Retry-After` still apply to every window.
- Reaching a hard page cap records a capped unresolved range. It does not reset
  the cap or restart its already-read prefix indefinitely. Whether to split a
  persistently busy window is a separate bounded policy, not an automatic fix.
- A request with an uncertain send remains spent. Recover an existing receipt
  without another send; retain owner/revision fencing and cancellation rules.
- At acquisition expiry, settle the pending receipt and stop further paid sends.
  Retain unresolved reasons in the final report. Already-owned candidate work
  drains independently; never label incomplete acquisition exhaustive success.

Head progress and enumeration status are separate. The bounded record count
follows the accepted start schedule, not an unbounded queue. Completed windows
can retain compact summaries rather than cursor histories. If overlap later
touches part of a gap, do not silently certify the entire older window.

Reserve remaining request capacity for at least one send per remaining head
opportunity before allowing older-window work or extra pages to exhaust it.
This does not guarantee success during a provider outage. It prevents early
pagination from consuming the entire budget before the final scheduled heads.

## State, purpose and compatibility

Keep v1 structs/activity outputs and old command sequences readable. Add a
separate typed v2 live state, not a version-constant bump or a struct full of
ambiguous optional legacy/live fields. The same source lane can decode by its
version; recovery exposes the appropriate typed result.

Pin before paid work:

- Natural-live purpose, account scope, base query, event floor, activation time,
  collection cutoff, acquisition deadline and the exact numerical policy.
- Head ordinal/next due time, cumulative reservations/failures and final reason.
- Each window's stable ordinal, frozen bounds/effective query, current cursor,
  bounded cursor history, page/attempt counts, retry due time and disposition.
- Current reservation, owner/revision and single pending page receipt bound to
  the exact window/query. Keep candidate ownership separate from cursor progress.

Natural-live purpose must be explicit in durable checklist metadata. An empty
operator override is not proof of a natural event. Missing-purpose rows, existing
v1 operations and operator replays stay on their recorded behavior across owner
replacement. No production metadata backfill is implicit in enabling v2.

Candidate `SearchAttempt` is the stable scheduled window ordinal, including on
resume. SQL currently permits only 1–20, so do not increment it for every page,
retry or internal chain generation. Bind candidate `Query` to its effective
window query; v1 keeps the existing root-query/attempt checks. Preserve sibling
ESPN progress and public completion obligations.

## Cost evidence

Count actual adapter outcomes, raw returned items before parser deduplication,
eligible new/known IDs, out-of-window items, window starts/completions/gaps and
request reservations separately. Use bounded labels, not event/query/account
identities on metrics. Keep correlated details in existing logs/checklists.

List-price estimates must apply the provider's minimum successful-request charge
as well as returned-item pricing. They are not reconciled debits. One balance
snapshot cannot explain daily cost or attribute shared-account consumption.
Do not add an account-info call to every search or a new monitoring service.

The 165-request ceiling is safety, not the optimization. Narrow windows should
reduce repeated returned items, but exhaustive overlapping windows can cost more
than an early known-ID shortcut. Measure rather than promise a savings ratio.

## Implementation surface

### Why not provider-managed push first?

The provider offers query-filter webhook/WebSocket delivery as well as account
timeline streaming; these are different products. Its
[pricing](https://twitterapi.io/pricing/details) lists the same fifteen-credit
per-tweet price for query-filter push and advanced search. Its
[monitoring guide](https://twitterapi.io/blog/monitoring-twitter-via-api-guide)
describes a minimum charge per rule check and webhooks with a one-second timeout
and no delivery retries. Its
[WebSocket guide](https://twitterapi.io/blog/using-websocket-for-real-time-twitter-data)
permits one connection per API key and instructs clients to wait ninety seconds
after disconnect before reconnecting.

No complete initial-history, disconnected-message replay or active-rule-cap
contract was verified. Push could reduce application-side polling but has not
proved lower total cost or lossless delivery; bounded recovery reads would still
be required. Do not add a rule-management/leader/webhook subsystem to solve the
current repeated-pagination defect without that evidence. No rule was created
or socket connected during this read-only documentation review.

### File changes

The code-level review confirms one EventWorkflow, the existing account gate,
candidate consumer and exact-checklist CAS storage can remain. This is not merely
appending operators: query immutability, progress counters and recovery selection
must change together. Local implementation follows this surface; no production
mutation or new paid comparison is included.

1. **Typed live policy/state and pure transitions.** Keep
   `TwitterAPISearchVersion=1` and all current DTOs unchanged. Add focused
   `twitter_live*.go` files under `internal/contract/discovery/` for live policy,
   frozen windows, query construction, action planning, receipts and final
   acquisition summary. Query construction validates the complete 512-byte
   query including both operators. Explicit state transitions, not cumulative
   counters alone, enforce frozen bounds, legal window dispositions, one pending
   receipt, nonrefundable budgets and at most twenty candidate ordinals.

2. **Shared storage mechanics, separate protocol validation.** In
   `internal/infra/pg/twitter_api_state.go`, reuse
   `loadTwitterAPIStateMetadata`, `saveTwitterAPISearch` and `writeTwitterAPIState`
   row locking, sibling-metadata preservation and compare-and-swap SQL through a
   small private version-aware envelope. Keep lane-root `revision` and
   `owner_run_id` because the SQL fence reads them. Add typed live start/load/
   reserve/save wrappers and v2 initial/claim/immutable/transition validators;
   do not duplicate whole transactions or introduce a persistence framework.
   Existing persisted state always wins over replacement config. A v2 uncertain
   send uses its own failure transition, not v1 `YieldUnavailablePage`, which
   discards pagination. V1 alone retains legacy root-counter mirroring. V2
   source-local started/enumerated/unresolved counts are authoritative; never
   checkpoint it through unfenced `RecordDiscoveryProgress`.

3. **Exactly one logical page per activity execution.** Add
   `StartTwitterLiveSearch`, `FetchTwitterLivePage` and `AckTwitterLivePage` as
   methods on the existing discovery Activities. The fetch transition selects
   the due frozen window through pure policy, returns a durable timer deadline
   when nothing can run, and persists window selection with request reservation
   before HTTP. It can also close acquisition without sending. No separate
   scheduler activity is needed. Reuse `AcquireTwitterAPIRequest`,
   `DelayTwitterAPIAccount`, the one-page client and typed failure classes.
   A pending saved receipt is returned before selection or expiry. ACK changes
   only the receipt's window after candidate ownership; cross-window ACKs fail.
   Retry exhaustion suspends the same cursor locally instead of erasing it;
   successful-page caps and cumulative unavailable/reservation limits never reset.

4. **One new producer branch, same candidate consumer.** Add
   `internal/workflow/event_twitter_live.go` with the existing initialize/fetch/
   intake/ACK/timer pattern. Pure policy schedules, activities perform I/O, and
   Temporal owns waits; there is no sleeping goroutine/account coordinator.
   Extract only the common validate/deduplicate/spawn/store receipt-intake body
   from `acceptTwitterAPIReceipt`, retaining its v1 wrapper and command order.
   V2 supplies its frozen effective query and stable ordinal for validation.
   Keep download, hash, vision, placement and source-support behavior unchanged.
   `assets_surfaced` remains a pipeline result independent of an acquisition
   summary that may still contain gaps; caps are not automatically provider outages.

5. **Explicit purpose and pinned enablement, including disabled.** Add a typed
   downstream discovery purpose alongside domain-event checklist types and pass
   it through `EventRepo.RegisterDownstreamWorkflow`, its port and test fakes.
   `monitor/emission.go` supplies natural-live purpose. Production native
   confirmation separately inserts its checklist in
   `football_source_reconcile_mutation.go:confirmNativeSourceEventTx`; stamp it
   there too. Both inserts keep `ON CONFLICT DO NOTHING`, never upgrading old
   missing-purpose rows. `PrepareEventReplay` and `PrepareCandidateReplay` stamp
   operator on new rows; historical operator metadata stays readable. No new
   workflow-input field or CLI source behavior is required.

6. **Config, recovery and replay routing.** Add a single default-off live flag
   on `config.TwitterAPIConfig`; validate the typed default policy in the worker path
   and wire a nonsecret typed policy through `configureTwitterDiscovery` and
   `GetDiscoveryConfig`. Add a new `EventWorkflow.GetVersion` marker before
   constructing recovery arguments. Only marked histories request new purpose/
   policy resolution and version-aware state reads. Pin explicit disabled/null
   decisions as well as enabled policy on the exact checklist before paid work,
   following the existing policy-pinning principle without depending on OCR
   tables. Recovery returns v1 or a distinct optional live snapshot. Existing
   v1 state, operator/missing purpose and suppressed discovery stay legacy;
   recovered v2 uses its saved policy even if current enablement is false.
   Include recovered live state in API/fleet selection. `worker.go` already
   registers the complete Activities struct: no new workflow type, task queue,
   service or `cmd/worker` dependency is needed.

7. **Cost and progress evidence.** Extend the one-page adapter's internal Page
   with raw returned count before duplicate-ID merging. Persist v2 timestamp
   witnesses and raw counts; do not modify v1 receipt fields. Add bounded
   returned/new/known/out-of-window and window-disposition observations. Retain
   correlated event detail only in logs/metadata. Clarify logical adapter calls
   versus reservations and physical transport retries; do not promise exactly-once
   HTTP or an invoice ceiling. No new NATS subject or public REST field is needed.

### Release and rollback boundary

Search state fits existing JSONB without a SQL migration. However, the current
branch embeds `20261125_01_vision_observations.sql`; worker and API startup both
call `VerifyMigrations`. That verifier rejects pending/unknown migrations and
requires an exact schema stamp and OCR objects. Disabling OCR does not bypass
it. A search-only release must use a reviewed source lineage matching the deployed
schema, or obtain separate approval for the wider migration-compatible release.
Do not edit `schema.sql`, even comments, in the migration-free search slice.

No-schema is not the same as old-binary rollback compatibility. A rollback image
must retain live readers/activities while disabling new live initialization, or
all v2 operations must first finish. Never silently convert saved v2 to v1.

## Verification and release gates

Implementation should proceed as three reviewable slices: (a) typed policy,
purpose, storage and their tests; (b) live activities/producer/recovery behind the
default-off gate; (c) cost evidence, operator documentation and scoped release
acceptance. Intermediate commits are not production releases. Each includes its
affected ledger and tests; no stub should claim that live integration exists.

Keep the existing v1 suites intact. Extend the existing test environments rather
than create another harness:

| Test surface | Required proof |
|---|---|
| Contract/query/policy unit tests | Exact seconds, complete query limit, seventeen-or-less ordinals, bounded missed-tick gaps, stable tail range, future-head budget reservation and timer/cap transitions |
| `twitterapi/client_test.go`, `decode_test.go`; activity tests | Latest and exact query/cursor forwarded, raw versus merged counts, unordered exhausted pages accepted, bounds violation retains valid intake but not enumeration credit |
| `pg/twitter_api_state_test.go`, `twitter_api_activity_test.go` | Existing v1 results unchanged; cross-pool CAS/reservation, frozen-window mutation, cross-window ACK, committed-receipt takeover, uncertain-send-once, preserved page caps, sibling ESPN metadata |
| Natural registration/reconciliation and replay tests | Both natural insert paths stamp purpose once; operator/missing purpose cannot upgrade; retry-only remains suppressed |
| Config/worker tests | Default off, validated immutable policy, no secret payloads, configured client retained when new discovery is disabled |
| `event_twitter_api*_test.go` plus new live tests | Old marker/inputs/commands unchanged, pending receipt before window switch, new head during old-window cooldown, cancellation, flag/config replacement, last head/grace/candidate-drain independence |
| Small retained-history replay | Actual SDK WorkflowReplayer against a sanitized v1/operator history, not only mocked GetVersion tests |

Run focused short/race suites first in the pinned Go container, then the existing
fast gate and relevant disposable-PG integration tests. A full release gate uses
the reviewed release source and unchanged operational inputs; do not rerun
expensive suites for later documentation-only edits. No provider/model calls
belong in ordinary gates.

1. Offline tests: exact seconds, late discovery, disordered exhausted pages,
   duplicate ownership, missed ticks, failed old work followed by fresh head,
   saved receipt recovery, stale owner, uncertain sends, page caps, future-head
   reservation, final opportunity/grace/draining, purpose and v1/operator recovery.
2. Near-live provider comparison: use production's already-returned IDs as
   controls, freeze the actual tested bounds and compare filtered recovery,
   pagination end markers, returned-item cost and later discoveries. No video
   download, inference, publication or production configuration change is needed.
3. The user selected numerical policy on November 26. A known omitted accepted source cannot
   be dismissed merely because its historical outcome was duplicate. Unknown
   provider inventory prevents an exhaustive-recall claim even if controls pass.
4. Validate the default-off implementation with focused/full gates proportional to source
   and any schema changes. Verify old-history replay and failed-run replacement.
5. Separately approve release/enablement for new natural events after both worker
   replicas support v2. Do not migrate an in-flight v1 operation to another query
   or add permanent paired paid traffic. Public pipeline and Control stay unchanged.

Any billable comparison requires its own bounded approval. The user approved
at most twelve additional search sends on one natural live event, with frozen
windows, conservative pacing and every error/retry counted. Test scope must
not expand because results disagree. That comparison completed with nine HTTP-200 calls and
explicit exhaustion for all three chains, but
[known-control recall did not pass](../../operations/twitter-acquisition-cost-2026-11-25.md#terminal-result):
one known interior ID was missing throughout and the delayed identical query
dropped another ID. Both were rejected production candidates. A separately
approved single batch-details request later returned HTTP 200 with an empty
tweet array for those two IDs. Their absence from that endpoint does not prove
deletion or explain search omissions. Mechanics success is not permission to
enable the policy or assume that query filters caused every absence. Both tests
have stopped; no further paid call or production change is authorized by their
results.
