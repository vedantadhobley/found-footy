# Live media discovery, processing reuse and visibility

**Date:** November 24, 2026. **Status:** design and read-only measurement approved;
no runtime policy, schema change or deployment approved. Track delivery in
[FF-114](../../todo.md#ff-114--redesign-live-media-acquisition-processing-reuse-and-visibility).
This is the focused next slice of the
[application review](./source-acquisition-refresh.md), not another provider
migration or implementation of the older weighted-coverage experiments.

## Scope and boundaries

The user prioritized new live events over historical replay. Review paid
Twitter acquisition, GPU demand and public clip eligibility together, but ship
separately testable changes rather than one combined behavior switch.

Keep ESPN's continuous sixty-second incident confirmation and immediate search
after confirmation. Keep candidate processing asynchronous, event ownership,
validation, exact identity, direct-support selection, retained links and public
update recovery. Use existing Temporal/PostgreSQL infrastructure; do not add a
service or a GPU scheduler. Control continues to own shared model admission.

Historical queries/backfill are deferred. Query names/aliases, fuzzy-match
thresholds, graph quality/coverage policy, prompts, model settings, concurrency
limits, fixture lifecycle and retention policy are not implicitly changed.

## Verified current behavior

The [API discovery ledger](../../twitter-api.md) owns the as-built request loop.
It still targets fifteen usable scans, with separate unavailable/page/call
bounds, an unchanged query, a fixed client-side lower floor and a finite
lifetime derived from the browser timeout. It is not a strict fifteen-minute
collection contract. Production account admission is 100 ms across workers;
that is neither continuous traffic nor a monetary budget.

The [first natural API goal](../../operations/first-natural-api-goal-2026-11-24.md)
used 44 provider requests and 880 parsed tweet observations, including 183
repeated observations, to nominate 666 candidates. Forty paths reached vision
and five clips were publicly listed. These are one event's observations, not
the application's normal rate, an invoice or a recall benchmark. Deduplicating
after retrieval prevents repeated candidate work, not repeated paid retrieval.

The [fixed-window test](../../operations/twitter-fixed-window-comparison-2026-11-24.md)
recovered every known in-window tweet in its two cases and excluded the fresh
outside-window controls. It supports designing live windowing experiments; it
does not establish complete live recall or a safe indexing-delay allowance.
Production still adds neither time operator.

At the bounded production inspection around **21:53 UTC**:

- Both worker processes had two local chat slots and zero restarts.
- Their preceding ten-minute logs contained 46 successful model calls each,
  with no `llm_chat_failed` records. Request medians were 25.341 and 25.822 s;
  local semaphore waits were zero. Request time includes remote waiting.
- Control reported two occupied 12B slots, a limit of two and two waiters.
  Those are a point-in-time shared-gateway snapshot, not reserved application
  capacity, pure model execution time or a GPU-utilization measurement.
- The two-hour event cohort had 846 pending candidates. Pending is a pipeline
  outcome, not proof that all 846 were queued for vision. The same cohort had
  472 wrong-clock and 192 not-soccer rejections; these are candidate outcomes,
  not counts of distinct model calls or identical rejected files.

The user reports sustained GPU saturation. Existing telemetry confirms sustained
OCR demand, not its complete hardware attribution or how much reuse will save.

## Processing protections and gaps

The [intake pipeline](../../../internal/workflow/event_pipeline_intake.go)
applies resolver/media filters, download/probe and encoded-media fingerprinting
before its event-local exact claim. Accepted and concurrent exact copies avoid
repeated dense hashing and OCR. The
[vision queue](../../../internal/workflow/event_vision_queue.go) leaves excess
work in Temporal before its execution timeout; Control independently admits
HTTP requests. Increasing intake capacity is not a reason to raise either cap.

Code-verified opportunities, not yet measured savings:

1. [Vision completion](../../../internal/workflow/event_pipeline_validation.go)
   removes pending ownership before a deterministic rejection. Exact matching
   searches accepted assets and current work, not a durable negative-content
   record. A later different tweet with the same rejected media can repeat hash
   and vision; concurrent followers already share the result.
2. [ValidateClip](../../../internal/activity/vision/activities.go) sends a generic
   three-frame model request, then evaluates observations against the event's
   expected clock. Different events repeat extraction of the same visual facts
   because claims are event-local. Sharing observations must not share verdicts.
3. [Acceptance evidence](../../../internal/activity/vision/evidence.go) excludes
   rejected results. Rejected outcome details retain observations but not the
   complete reusable input/model provenance. Existing rows cannot automatically
   become a trusted global observation cache.
4. Exact followers still repeat download, probe, packet fingerprinting and
   staging before the claim. Vision fetches/probes the staged object again and
   extracts three frames separately. Measure CPU/I/O before changing durable
   staging or sample preparation.
5. The [pre-filter](../../../internal/domain/video/prefilter.go) returns early on
   unknown dimensions before checking known duration. Search decoding currently
   drops dimensions and combines multiple media durations. Any earlier rejection
   needs per-media evidence; the longest attachment cannot disqualify a valid
   shorter attachment. Missing metadata must remain unknown.

## Support and visibility: separate concepts

Current public `popularity` is **not exact-MD5 frequency alone**. The deployed
[direct-support contract](../../api.md#resource-composition) counts each accepted
source once for each selected clip its observed variant directly matches.
Exact sightings are included once, not added again as a bonus. No transitive
graph path creates support. Scores can overlap and cannot be summed into unique
event sources. A source is a candidate post/native item, not a unique publisher,
viewer, endorsement or independent proof that the goal is correct.

Keep these measurements distinct:

| Concept | Meaning |
|---|---|
| Raw-byte sightings | Accepted source posts with the same downloaded file MD5. |
| Exact-media sightings | Accepted source records attributed to the same encoded-media asset; harmless MP4 metadata variants may share it. |
| Direct footage support | Accepted sources whose own variant is identical to or directly dHash-matches a selected clip. Current public popularity. |
| Quality | Clip metadata/visual evidence used to choose a representative, not a vote count. |
| Public eligibility | Which selected clips the read policy lists. Separate from acceptance, storage, support and ranking. |

The current [FF-078 rule](../../decisions/2026-08-30-popularity-prunes-public-singletons.md)
does **not** ban support-one clips. A verified clip at support three hides all
support-one alternatives; an unverified clip at three hides only unverified
support-one alternatives. Without qualifying stronger evidence, singletons can
remain visible. Hidden clips remain active and their share links remain valid.

At **21:59:04 UTC**, a read-only snapshot of surviving events first seen in the
preceding three hours found two visible support-one clips. Both belonged to
Lucas Da Cunha's 29′ goal, fixture `1649989`, event
`882836ab-46a0-4c60-b559-651969e32704`:
`s_38158fbfe6b9` and `s_1ae81d675520`. Each had one exact Twitter source and
was unverified. Neither verified nor unverified threshold evidence existed for
that event. The same snapshot found 48 hidden support-one clips across the
cohort. Other visible variants had one exact source but higher direct support.
The subsequent targeted REST GET confirmed `phase=complete` and three public
clips with support two, one and one, including both singleton share IDs.
This corroborates the concern; it does not establish a broken SQL filter or
authorize deleting clips or adopting a blanket minimum-two rule.

Verify representative examples against the public projection and the canonical
source ledger before changing policy. Preserve the distinction between exact
frequency and direct support, and between independent posts and publishers.
Decide explicitly whether trusted incident-bound ESPN footage should follow
the same frequency rule as Twitter; do not silently make two reuploads a global
requirement or let OCR-cache hits manufacture source support.

## Proposed live acquisition contract

Specify, then test:

- An elapsed collection horizon anchored explicitly to confirmation/search
  start or detection, rather than deriving duration from browser timeout. The
  first search remains immediate after confirmation. Define final-scan start,
  request completion and candidate draining separately.
- Each scan freezes its own upper publication-time bound. The first retains
  an explicit lookback; later lower bounds may advance only against recorded
  covered intervals, with deliberate overlap. `first_seen_at` is local source
  receipt, not the physical goal time.
- Query plus bounds own their cursor chain. Never carry cursors into another
  window. Preserve receipts, durable candidate ownership and spent uncertain
  requests before advancing any coverage marker.
- Failures, disorder, page limits, budget limits and expiry do not prove an
  interval covered. Fresh head discovery must not be indefinitely blocked by
  an old failed continuation. Represent incomplete coverage honestly.
- Choose overlap and any bounded wider reconciliation from observed discovery
  lag and recall evidence. Tweet creation time is not search-index availability;
  existing receipts cannot establish the delay of tweets never returned.
- Keep finite request/error/deadline safeguards and shared Retry-After. Report
  returned items, repeats and estimated versus measured charges separately.
  Fewer calls alone does not prove a lower bill or equal coverage.

No numerical cadence, overlap, horizon or spending policy is settled here. The
earlier roughly fifteen-minute proposal remains a candidate, not deployed policy.

## Proposed reusable vision boundary

Use one observation-reuse mechanism, not separate unrelated positive/negative
caches. A candidate supplies the exact ordered image inputs and an effective
vision-contract identity. Resolve a valid completed observation or durably join
one in-flight extraction; otherwise perform the normal model call.

The key must identify exact input images and all effective model/prompt/schema/
sampling controls. A stable public model name alone cannot identify changed
weights or runtime behavior; define explicit invalidation/version ownership
with Control before enabling persistent reuse. Do not use dHash similarity as
permission to skip vision.

Store validated raw frame/content/clock observations, including observations
that yield a content rejection. Evaluate them separately for each event using
its recorded expected clock and evaluator/tolerance contract. Do not cache
transport/capacity/timeout failures as observations or treat invalid output as
a clean clip. Do not reuse an event's final accepted/rejected verdict across
events. Repeated interpretation may be cheap; repeated inference is the target.

Design durable claim ownership, bounded lifetime/retention, cancellation,
worker loss, lost responses and retry recovery using existing facilities.
Preserve separate event assets, acceptance evidence, support attribution and
public mutations. Record whether evidence originated in a real call or reuse;
never invent a new model request or imply cached evidence is fresh inference.
This likely needs a narrowly scoped schema addition; table/column design is not
yet finalized, and no migration is authorized by this proposal.

## Delivery and verification plan

1. **Baseline and semantics:** use retained receipts/logs and scoped SQL to
   compare paid results, repeats, exact-media occurrences, direct support,
   visibility, actual model attempts and queue age. State attribution gaps;
   do not run paid or model benchmarks under this read-only approval.
2. **Precise implementation design:** list affected files, data ownership,
   schema changes, Temporal replay compatibility, cancellation/recovery,
   numerical policy options and expected cost/latency effects. Review the
   singleton truth table and trusted-source exceptions before changing it.
3. **Observation reuse:** after approval, test same/different events, accepted
   and rejected observations, concurrent callers, source support, model/input
   changes, lease/owner failure, transient errors and existing outcome evidence.
4. **Live windows:** after approval, test boundary seconds, delayed discovery,
   overlap dedupe, paging disorder, incomplete gaps, saved receipt recovery,
   account holds, cancellation, final scan and independent candidate draining.
5. **Public policy:** if the user approves a changed eligibility rule, test it
   independently of quality ranking and acquisition. Cover first/only clips,
   both verification tiers, support two/three, direct versus exact support,
   mixed sources, removal, restoration, targeted REST and dirty updates.

Use current unit/workflow/HTTP/disposable-PG suites; no new test framework or
infrastructure is assumed. Implementation must update the affected ledgers and
record accepted policy decisions. Approve and verify each production release
separately; old running policies and retained public URLs remain compatible.
