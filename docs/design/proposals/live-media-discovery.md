# Live media discovery, processing reuse and visibility

**Date:** November 24, 2026; delivery status updated November 30.
**Status:** exact-media OCR reuse is deployed and enabled for new operations
under the fixed-12B/manual-epoch policy, with natural cache-hit acceptance pending. The
[observation ledger](../../vision-observations.md) owns that as-built slice;
its production migration, compatible deployment and activation completed under
separate approvals. Incremental acquisition is separately deployed; the
[collection plan](./twitter-live-windows.md) records its selected baseline and
the broader November 27 policy review. Remaining visibility changes are
proposals. Track delivery in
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

The separately accepted [native-video filter](../../decisions/2026-11-30-api-searches-native-video.md)
narrows only new API query media type; both workers were deployed December 5. A
retained-text comparison of narrower name queries is diagnostic only. No name,
engagement or team-co-occurrence restriction is approved for production.

## Verified November 24 baseline

The [API discovery ledger](../../twitter-api.md) owns the as-built request loop.
At this baseline it targeted fifteen usable scans, with separate unavailable/page/call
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
That baseline added neither time operator. The November 26 deployed v2 policy
uses frozen server-side time bounds; this historical baseline is not its current
contract. Old v1/operator operations retain their recorded behavior.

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
6. The [syndication resolver](../../../internal/infra/syndication/video.go)
   flattens variants across attachments while taking the first available
   dimensions/duration. A multi-video post can therefore pair one item's
   metadata with another item's chosen MP4. This is a code-level risk, not a
   confirmed production incident; keep metadata attached to the selected item.

### November 27: pre-download provider metadata

Historical baseline: the [December 19 decision](../../decisions/2026-12-19-twitter-native-renditions.md)
supersedes the decoder and metadata dependency described below.

The provider's [video-search guide](https://twitterapi.io/blog/twitter-search-videos-api-guide)
describes per-media objects, poster images and MP4 variants with bitrate and
delivery URLs, alongside author and engagement metadata. Its
[native-video examples](https://twitterapi.io/blog/how-to-embed-video-on-twitter)
also show duration, aspect ratio, `media_key` and original-source post identity
for borrowed videos. Examples establish capabilities, not field completeness
for our search cohort; verify actual search-field coverage before enforcing
new filters or relying on media identity. Do not follow the guides' unrelated
search/time/pricing examples over the current endpoint contract and our probes.

The current [decoder](../../../internal/infra/twitterapi/decode.go) retains only
tweet ID/text/time, native MP4 presence and maximum attachment duration. It
discards the richer metadata. Candidate duration is retained as provenance but
is not passed into the download activity as a filter. Browser discovery had
tweet/time/text and best-effort DOM duration; both paths still call syndication
for dimensions, duration and highest-bitrate MP4 selection before download.
Thus richer metadata is available earlier, rather than every field being new
to the application as a whole.

Preserving safe, per-item search metadata could support earlier filtering and
better rendition/source handling. Keep fresh delivery locators worker-local;
do not add signed URLs to durable receipts. Original upload dimensions or URL
resolution hints are not measured rendition dimensions, effective frame rate,
visual quality, or file fingerprints. A source media key is not automatically
proof of identical encoded bytes and cannot silently bypass exact-media OCR
reuse rules or event-specific validation. Tweet engagement is not our direct
source-support score. Earlier client filtering may save resolver/download/GPU
work, but cannot refund the paid search result. No runtime code changed.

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
caches. The accepted [exact-media rule](../../decisions/2026-11-24-ocr-reuse-requires-exact-media.md)
requires exact media identity, identical sampled inputs and the same effective
vision contract. Resolve a valid completed observation or durably join
one in-flight extraction; otherwise perform the normal model call.

The key must identify exact media, input images and effective model/prompt/schema/
sampling controls. A stable public model name alone cannot identify changed
weights or runtime behavior. The user accepted a
[fixed-12B/manual-epoch policy](../../decisions/2026-11-29-ocr-reuse-assumes-fixed-12b.md)
for initial activation and deferred automatic Control invalidation. Do not
claim the epoch proves the served runtime. Do not use dHash similarity as
permission to skip vision. Different videos sharing only the sampled frames
cannot share OCR either; this narrows the original sampled-input-only draft.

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

## Measured recommendation and release order

The seven-history baseline found 525 successful vision completions for 314 raw
files, including 31 same-event repeats after rejection and 116 cross-event file
groups. Shared observations are now a measured processing opportunity, not just
a hypothesis. They do not change which event a clip may be accepted for.

Recommended order, subject to implementation approval:

**November 29 priority update:** resume the existing observation-reuse slice
under the fixed-12B/manual-epoch decision. No Control change is a prerequisite.
Production migration, compatible deployment and new-operation enablement are
complete under separate approvals; natural cache-hit acceptance remains pending.

**Historical November 25 priority update:** the user deferred Control revision work and
selected paid acquisition next. The [fresh cost review](../../operations/twitter-acquisition-cost-2026-11-25.md)
reproduces heavy repeat retrieval. Continue with the versioned live-scan/window
work below; keep OCR reuse off and preserve its handoff. The original order
below records the earlier recommendation, not the current priority.

1. **Reusable observations:** remove repeat inference without changing search,
   visibility, quality, sampling or caller/model concurrency.
2. **Explicit acquisition timing and outcomes:** separate API lifetime from the
   browser timeout and distinguish enumeration from capped/seen-ID completion.
   Pin an independent reservation ceiling; do not lower it arbitrarily.
3. **Windowed live acceptance:** compare actual cost and known-ID recovery before
   enabling advancing bounds. Do not add permanent paired paid traffic.
4. **Public eligibility decision:** keep direct support distinct from exact
   sightings. In today's snapshot an exact-media minimum of two removes all
   clips from three goals; it is not an acceptable automatic replacement.

### First implementation: share observations, not event decisions

This design is deployed with code defaults off and enabled for new production
operations under the fixed-12B/manual-epoch policy. The
[as-built ledger](../../vision-observations.md) records the final policy and
review refinements: pending-only cancellation, runtime-revision dispatch fencing,
first-owner execution limits, and bounded refusal of protected expired work.
The design wording below is retained as implementation rationale, not a second
rollout authorization.

Retain `ValidateClip` unchanged for old histories. Add two typed activities:

- `ObserveClip` runs on the existing capped vision queue. Fetch/probe/sample
  exactly as today, construct the effective request, and key exact-media identity
  plus ordered image bytes and contract. Return ready evidence, join a live claim, or acquire a
  fenced claim before one model attempt. Never hold a slot waiting on another
  owner. A valid result commits before the activity returns.
- `ReadClipObservation` runs on the general activity queue. It reads one exact
  observation generation without S3, ffmpeg or inference. Ready observations
  pass through the existing evaluator for this event and produce the normal
  validation output; pending state returns a bounded next-check time.

Both ready paths share a small evaluator/evidence helper. The recorded event
minute/extra and tolerance remain event-specific. Maintain pending exact
followers and `inFlight` until the final evaluation or exhausted infrastructure
failure, not merely until a waiting activity returns. Workflow timers own joins;
a proposed two-second polling interval adds at most that normal polling delay
after observation completion, plus queue/runtime delays. No NATS waiter bus,
new workflow type or model-admission controller is needed.

Keep the caller's own clip identity, sampling positions and evaluation context
in its prepared receipt. Shared observations do not establish another video's
duration, asset identity, sample positions or full-content equivalence.

The first version intentionally still repeats some download/hash/frame work.
Removing all preparation would require a separate ownership/artifact design;
do not mix that with the measured inference reuse.

### Input identity and the Control boundary

Hash a canonical versioned manifest containing tagged exact-media identity,
ordered image SHA-256 digests
and MIME types, effective model ID/revision, prompt/messages, schema/name/
strictness, sampler/decoder version and request controls. Include omitted versus
explicit defaults. Set the request's model before key construction; the adapter
currently fills it later. Compare the bounded manifest on a hit.

Prefer the existing versioned metadata-insensitive media fingerprint; raw
whole-file MD5 is the fallback when it is unavailable. Neither digest changes.
Do not key by event, URL, expected clock, output observations or dHash. Exact
media identity is required but is not sufficient proof of identical sampled
requests. Evaluator/tolerance versions belong to each
event evaluation, not the generic observation.

On November 24, `/v1/models` exposed real ID `gemma-4-12b` and
`contract_version=5`, but no immutable effective-model/runtime revision. Source
inspection confirms five is the gateway contract-schema version, not a weights
or runtime digest. The [November 25 decision](../../decisions/2026-11-25-model-revisions-follow-control.md)
originally required Control to identify the effective revision and bind actual
requests across independent model changes. The November 29 fixed-12B decision
defers that contract and accepts an explicit local epoch and manual invalidation
for planned changes. Neither the epoch nor a TTL proves served-runtime identity.

Production migration, compatible release and enablement are now complete under
separate approvals; natural cache-hit acceptance is pending. No Control
integration, capacity, prompt or scheduling change is required for the limited
fixed-model release. Future production mutations still need explicit approval.

### Minimal storage and failure protocol

Add one `vision_observations` table in the existing PostgreSQL database:

| Fields | Responsibility |
|---|---|
| Input key, generation UUID, bounded contract/input manifest | Exact observation identity, no images or credentials |
| State: pending, ready or failed | Computation outcome, never a football verdict |
| Owner token and lease deadline | Fenced compute ownership and takeover |
| Reserved attempts, next eligible time, bounded failure detail | Shared finite retries and backoff |
| Frame observations, real-call origin/model/request correlation, completion time | Validated reusable result and provenance |
| Creation and reuse-expiry timestamps | Bounded reuse and indexed cleanup |

Enforce state shape, key lengths, JSON types/sizes, three complete observations,
counter bounds and timestamp relationships in SQL and domain validation. Do not
add event/asset ownership foreign keys to generic observations.

Use short transactions/CAS to read ready state, join a live lease or acquire a
new owner. Reserve each attempt before HTTP; commit only under the exact owner
and generation. An identical completion retry succeeds; stale completions do
not. A process loss after inference but before commit can still repeat work:
this is not exactly-once inference.

Acquire after sampling, so Temporal queue time does not consume a lease. Lease
length must cover the pinned model request deadline and bounded commit margin.
On takeover, callers reprepare their own existing staging and verify the same
key. Cancellation releases only owned work when possible; lease expiry is the
fallback. It never cancels another event's shared observation or grants placement.

Propose sharing the current three-request retry allowance per observation
generation, not multiplying it by waiter count. Joins, polls and replacement
runs do not reset it. A failed generation returns infrastructure failure to
joined callers; a later operation may retry after a defined cooldown with a
new generation. It must not become a cached content rejection. Keep preparation
failure accounting separate from reserved model attempts. These retry semantics
need acceptance before implementation.

Proposed initial reuse lifetime is four hours from completion, not sliding on
hits; it spans the sample's repeated footage. Physically purge small expired,
unleased, unreferenced batches during acquisition, with an indexed bounded query,
rather than adding another scheduler or relying on successful ESPN acquisition.
No new writes means no continuing cache growth. Existing pending bindings keep
their generation readable after reuse expiry. Never replace or purge a referenced
generation. A missing bound generation is a typed invariant failure, not permission
to reset its retry unit. TTL, cooldown and lease numbers remain review choices.

Validate the full current response shape before writing ready state. Existing
`DecodeResponse` rejects unknown fields/trailing JSON but does not independently
require every field or exactly three frames. Strict cached-result validation
must not interpret absent booleans or frames as clean negative evidence.

### Provenance and compatibility

Introduce accepted-evidence version two, retaining version-one reads. Embed
observation identity, input/contract manifest, original extraction time/origin
and fresh-versus-reused mode alongside each new event-specific evaluation.
Rejected candidate details need the same self-contained provenance; do not put
rejections in the accepted-asset ledger or seed old incomplete evidence as cache
entries. Cache expiry must not erase audit. Do not fabricate a new model request
ID for a hit or attach another event's final verdict.

Gate new activity commands with a Temporal version marker and a recorded reuse
policy. Preserve legacy `ValidateClip` registration and command attributes.
That marker protects replay, not a new run after failure. Persist and restore:

- A typed, immutable `metadata.vision_reuse` policy on the exact downstream
  checklist before candidate compute. Retain effective request/evaluation inputs,
  not only hashes that a replacement cannot reconstruct from changed config.
- A bounded `event_search_candidates.vision_processing` receipt containing its
  policy binding, input key, generation, own clip/staging/hash/sampling context
  and evaluation inputs. No image bytes or signed URLs enter this receipt.
- A nullable `vision_observation_id` foreign key protecting only a pending
  candidate's generic observation generation. Acquire/join, ensure candidate
  ownership and bind that generation atomically before any model dispatch.

The existing `RecoveryCandidate` lacks those fields. Extend its load and the
pre-respawn recovery branch so replacement uses the stored policy/generation
and remaining attempt budget, not new config or a fresh cache miss. A late
`StoreCandidate` cannot reset processing state. Terminal outcome/evidence commits
release the pending reference atomically; audit embeds provenance independently
of cache lifetime. Cancellation must terminalize/release its own reference.

An exhausted shared generation settles its bound callers before a fresh
generation can replace it. Missing/stale bindings fail explicitly rather than
reviving exhausted work. Test replacement after config changes, lost ready
results, expiry and cleanup; same-run replay alone is insufficient proof.

The current SQL evidence CHECK hardcodes version one. Add a new immutable
migration and fresh-install schema for the observation table, pending-candidate
bindings and dual-version evidence; no old migration edits or historical rescoring. The verifier
rejects unknown newer ledger entries, so additive SQL is not sufficient rollback
compatibility. Prepare API, worker and rollback images that know the ledger
before approved migration/deployment. Do not promise a worker-only release.

### Concrete code and test map

| Surface | Proposed change |
|---|---|
| `internal/domain/vision/observation.go` (new) | Canonical exact-input key, strict observations and provenance |
| `internal/domain/vision/evidence.go` | Dual-version accepted evidence; keep v1 interpretation |
| `internal/activity/vision/observation_*.go`, existing types/evidence/failure helpers | Observe/read/evaluate; typed ready/wait/failure results |
| `internal/infra/pg/vision_observations.go` (new), schema and immutable migration | Fenced claim/commit/read/retry/expiry operations |
| Candidate/checklist storage, `RecoveryCandidate` and terminal outcome writes | Durable policy/generation/context, protected pending references and failed-run recovery |
| Vision/config composition and worker registration | Default-off recorded policy and explicit contract identity; existing queues/caps |
| `event_pipeline_validation.go`, pipeline state and versioned event config | Join lifecycle, pending followers, timers and unchanged final placement |
| Existing observation/logging vocabulary and ledgers | Real sends versus hits/joins, queue time and failure origin; bounded labels |

Use current pure, HTTP, workflow and disposable-PG tests. Cover parallel workers,
different event clocks, rejected observations, exact key misses, malformed
responses, shared retry exhaustion, cancellation/takeover/stale writes, expired
generations, lost completions, self-contained audit and no duplicate source
credit. Require cache misses for different media with matching dHashes or
matching sample frames alone. Require old-history command replay, unchanged public projections and
real migration/full-suite tests. No inference calls enter ordinary gates.

### Subsequent live policy: specified separately

The [API-native live collection proposal](./twitter-live-windows.md) now owns
this slice's detailed state, candidate timing policy, file map and verification
gates. The user selected source-native redesign after the
[saved-page experiment](../../operations/twitter-acquisition-cost-2026-11-25.md#timestamp-stop-experiment)
showed that first-old stopping alone is not a lossless cost fix.

The refined proposal separates scheduled fresh-head progress from bounded
unfinished windows in existing JSONB. Provider cursor exhaustion inside frozen
bounds means enumerated at that time even when array order is imperfect; it
does not prove full search-index recall. This replaces the earlier draft's
ordered-enumeration frontier requirement, which could perpetuate the same
stuck-floor behavior. Existing production v1 rules are unchanged.

No mandatory extra whole-history catch-up pass is selected. Overlap, wider
revisits, exact horizon, spending policy and near-live acceptance remain explicit
release choices. No paid comparison, query change or deployment is authorized
by the proposal. Preserve existing receipts, pending candidates, account holds,
v1/operator policies and independent asynchronous processing.

### Public policy remains an explicit decision

The baseline's extra direct-support minimum of two and unverified-singleton
filter both leave 66 of 68 clips and no empty event, but this sample has no
power to settle all low-volume or trusted-source cases. Recommend retaining
current FF-078 in the first processing release. If stricter eligibility is
chosen next, prefer direct support over exact-upload frequency and test each
source/verification tier. Public filtering happens after processing and is not
itself an OCR-work saving. No quality comparator or graph rewrite is included.
