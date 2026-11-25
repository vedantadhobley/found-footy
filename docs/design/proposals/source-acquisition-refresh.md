# Application review for ESPN and API-based video discovery

**Date:** November 24, 2026. **Status:** proposed except the accepted FF-113
[metadata](../../decisions/2026-11-24-native-metadata-fills-ignore-reader-lifecycle.md) and
[fixture-freshness](../../decisions/2026-11-24-native-fixture-freshness-follows-published-inventory.md)
slices, now [deployed](../../operations/fixture-freshness-rollout-2026-11-24.md).
Wider policies remain proposals. The user requested this design pass after some
future fixtures still lacked bylines following the stage-label release.

This review now covers the whole application, not only source acquisition.
The user explicitly broadened it after the FF-113 metadata slice: examine
implemented and implicit source assumptions, concurrency, performance, recovery,
storage, cleanup and public updates before continuing isolated patches. The
subsequently approved fixture-freshness slice is deployed; wider changes remain proposals.
The focused [live-media design](./live-media-discovery.md) now owns FF-114's
paid search, OCR reuse and support/visibility review; backfill is deferred.
The [exact-media observation slice](../../vision-observations.md) is implemented
locally, default off and not deployed. Other media policies remain proposals.

This is the current architecture/policy review, not another provider migration.
Track the metadata defect as FF-113 and this review as AUD-APPLICATION-SOURCES,
linked to AUD-PROVIDER-ESPN, FF-109, FF-108 and FF-112 in the
[issue register](../../todo.md). Existing ledgers remain as-built authority.

## Outcome and scope

Keep useful native ESPN and durable-pipeline boundaries, subject to evidence;
do not assume every existing implementation must stay or that every limit is
obsolete. Separate responsibilities that currently share too much policy:

1. Discover fixtures and refresh descriptive metadata and unplayed schedules.
2. Own live football observations, incident confirmation and match completion.
3. Acquire media candidates with source-specific coverage and cost bounds.
4. Process, select, retain and publish clips with measured resource limits and
   retry-safe state, independent of how candidates were acquired.

The user wants useful bylines for every fixture, not only imminent ones. That
does not authorize invented matchweeks or acceptance of the previously suggested
season fallback. Metadata acquisition, metadata storage and display fallback
are separate decisions. A nonblank line is not proof of complete round data.

More request capacity removes some old constraints. It does not establish
unlimited ESPN access, free Twitter calls, complete inventories or safe writes.
Do not change all cadences just because the sources changed.

## Verified baseline

At the original review, workers ran `44a17fde`; API was `942f2a21`. The
[stage release](../../operations/espn-stage-label-rollout-2026-11-24.md) preserves
100 ms shared Twitter admission and adds explicit ESPN season-title stages.
The three native source schedules are enabled; API-Football schedules remain
paused. No new paid search, inference call or ESPN probe ran for this review.
The source investigation used existing evidence and scoped read-only SQL.

### Baseline before the FF-113 rollout

| Responsibility | As built | Boundary or retained policy |
|---|---|---|
| Tracked teams | Explicit ESPN league/season memberships, cached for 24 hours by default; track those teams across competitions. | Failed refresh preserves the prior complete roster. |
| Fixture discovery | Daily HTTP inventories for today/tomorrow and timezone lookahead; in quiet periods find the next fixture day, up to 30 days ahead, and its successor. | This is not a populated rolling 30-day calendar. |
| Initial hydration | Each selected fixture receives an exact summary; verified optional country uses a bounded league lookup/cache. | No stage or country is inferred from dates or another fixture. |
| Existing-row import | Validates current source identity and oriented parents; general updates require newer, unowned native staging rows. | Any source-state row or event history blocks that general update. |
| Slow schedule refresh | Every 15 minutes: known staged or disconnected never-started fixtures with stored kickoff at most 24 hours ahead, including old kickoffs. | Does not overwrite played/live-reader football state. |
| Reader admission | A 30-second database-only watchdog assures due owners. Native authority is assigned even before a future fixture needs a reader. | Authority, an active reader and metadata freshness are different facts. |
| Live match data | Per-fixture Fastcast reader, durable continuity/evidence, fenced reconciliation and continuous one-minute confirmation. | This is ESPN-native, not API-Football batch polling in disguise. |
| X candidates | TwitterAPI.io Latest pages, independent per-event state and shared account admission. | Fifteen usable scans, separate unavailable budget, fixed lower time floor. |
| ESPN candidates | Independent per-event polls of fixture video inventory; one-minute worker-local fixture cache. | Fifteen polls by default; not a durable fixture-wide late-publication sweep. |

Implementation anchors:

- [Ingestion and post-commit effects](../../../internal/workflow/football_ingest.go):
  `fetchFootballIngestWindow`, `ensureFootballImportEffects`.
- [Membership and HTTP discovery](../../../internal/infra/espn/schedule.go):
  `Membership`, `Discover`; [ingestion ledger](../../orchestration/football-ingest.md).
- [Shared import/refresh protections](../../../internal/infra/pg/football_fixture_schedule.go):
  `refreshBoundFootballFixtureTx`;
  [early authority assignment](../../../internal/infra/pg/football_feed_management.go):
  `prepareFixtureFeedTx`.
- [Slow refresh](../../../internal/infra/pg/football_feed_management_schedule.go):
  `ListFixtureScheduleRefresh`, `RefreshFixtureSchedule`;
  [metadata helper](../../../internal/infra/pg/football_fixture_metadata.go)
  (country-only in the baseline; deployed FF-113 also fills round).
- [Twitter acquisition](../../../internal/workflow/event_twitter_api.go),
  [policy/state](../../../internal/contract/discovery/twitter_api.go) and
  [API ledger](../../twitter-api.md).
- [ESPN discovery](../../../internal/workflow/event_espn.go),
  [nomination/cache](../../../internal/activity/discovery/espn_media.go),
  [fresh detail resolution](../../../internal/infra/espn/media_download.go) and
  [media ledger](../../media-discovery.md).

### What the current evidence proves

At 18:30 UTC the normal refresh supplied `League Phase` to today's six remaining
UCL fixtures. Tomorrow's 17:45 UTC fixtures also refreshed; its 20:00 UTC fixtures
were outside the 24-hour horizon. At 18:38:28 UTC, SQL found 33 native-bound
staging rows: nine inside the horizon, 24 outside, all 33 with source state,
and 24 with blank rounds. These are dated observations, not standing counts.

The existing importer would fetch new round data for these owned staged rows
but skip its general merge. The country-only exception does not fill rounds.
Re-ingestion alone therefore does not repair this rollout's missing stages.
This interaction also discards newly acquired kickoff corrections until an
eligible slow refresh; it is not only a cosmetic byline problem.

Four completed MLS fixtures have verified explicit playoff stages in their
exact summaries: `1649979`/`401933731` and `1649980`/`401933730` are Eastern
Conference Round One; `1649981`/`401933729` and `1649986`/`401933728` are Western
Conference Round One. Completed-row protection prevents automatic repair.
Domestic matchweek coverage remains unresolved: a title such as
`2026-27 English Premier League` does not contain a matchweek.

The [historical replay](../../operations/liverpool-united-backfill-2026-11-24.md)
also proves that repeatedly paging current Latest is not a historical-search
strategy. Its stopped operation spent 81 requests without establishing coverage
of the old event window. The unrelated public clips were a separate semantic
admission failure; faster API access cannot establish exact-event relevance.

## Findings: defects, policy and safeguards

| Finding | Classification | Proposed response |
|---|---|---|
| Already-fetched metadata is ignored after early ownership assignment. | Confirmed integration gap, FF-113. | Separate descriptive metadata from football-state write eligibility. |
| A 24-hour cutoff delays optional metadata already available upstream. | Application policy, added in the native controller; no documented reason for exactly 24 hours. | Stop using it as a metadata-write gate; choose refresh coverage independently. |
| Daily discovery uses next-fixture-day lookahead rather than a full calendar. | Retained product/cost policy, not an ESPN restriction. | Choose the desired public horizon before broadening HTTP acquisition. |
| Fifteen scans and an API deadline derived from browser timeout remain. | Deliberate compatibility policy needing reassessment. | Define API-native live collection lifetime and budgets explicitly. |
| ESPN clips can arrive well after event intake ends. | Confirmed FF-108. | Design a bounded fixture-shared late acquisition path. |
| Current Latest can exhaust its cap before an old event window. | Confirmed FF-112. | Give historical search explicit bounds and honest coverage outcomes. |
| Unrelated candidates can pass without exact-event proof. | Existing FF-003, not solved by the preceding changes. | Keep semantic admission as its own decision and regression suite. |
| Live identity, continuity and played-history protections reject unsafe writes. | Required safeguards. | Preserve them; do not remove ownership checks wholesale. |

There are efficiency opportunities, not grounds for unlimited requests:

- `Discover` rereads adjacent date boards for each window. With no tracked
  fixtures through day 30, the default quiet-day lookahead makes 91 board GETs
  before retries: four for the initial two-day read, then 29 one-day reads of
  three boards each. This is a code-derived bound, not measured production load.
- Slow refresh rereads eligible headers every 15 minutes regardless of semantic
  change. Old postponed kickoffs have no lower date bound. Current acquisition
  has no durable refresh-due time or shared cross-cycle ESPN cooldown.
- Imports and refreshes publish returned identities even on noops, deliberately
  healing lost commit responses. Simply suppressing noop publications would
  trade repeated work for missed updates. Preserve effect recovery.
- Deployed storage allows 1,024 bindings while activities cap at 1,000. The
  deployed follow-up aligns both at 1,000 and rejects incomplete overflow.

## Invariants to retain

- Canonical IDs, event UUIDs, media links and source/play bindings remain stable.
  Names, clocks and array position do not manufacture ESPN occurrence identity.
- Only the current validated source and oriented parents authorize a write.
  Historical references do not grant ownership transfer.
- Metadata updates cannot alter scores, clocks, kickoff, lifecycle, recency,
  events, downstream state, authority epochs, reader leases or health evidence.
- Live incidents still require a continuous qualified minute. More packets or
  HTTP capacity do not shorten it; continuity loss revokes unfinished credit.
- Completed football history stays frozen to ordinary schedule ingestion.
  Any metadata-only enrichment of completed rows needs an explicit new rule.
- Source failure is not an empty inventory or permission to erase known facts.
- Every candidate enters the existing download/probe, fingerprint, OCR/hash,
  graph-selection and placement pipeline. New intake cannot bypass those gates.
- Receipts, owner/revision fencing, spent uncertain requests, idempotent support,
  shared Retry-After and durable waits remain. Do not claim exactly-once paid HTTP.
- New candidates start processing immediately. Finishing acquisition and draining
  processing remain distinct; one failed source cannot block independent intake.

## Whole-application target

This is a code-first boundary review, not a completed line-by-line security
audit or a production load benchmark. Confirmed redundant work is distinguished
from performance hypotheses below. Numerical recommendations are proposed,
not accepted configuration. Use the existing concrete ESPN/X adapters and
Temporal/PostgreSQL infrastructure; no provider framework or new service is
justified by this review.

| Stage | Recommended ownership and behavior | What changes or stays |
|---|---|---|
| Membership and calendar | Explicit tracked teams/seasons; HTTP discovery keeps the published calendar fresh. | Keep cross-competition tracking. Separate calendar breadth from reader activation. |
| Metadata and schedule | Persist verified acquired descriptions immediately; only the schedule writer may correct unplayed kickoff/status. | Deployed FF-113 shares guarded schedule writes and removes the narrower refresh horizon, not live-state fences. |
| Live observations | One fenced native fixture reader; database-only owner recovery. | Preserve the current thirty-second watchdog, five-minute activation and continuous evidence. |
| Confirmation/correction | A qualified continuous minute, independent of packet count and search budget. | Preserve deliberate VAR/reporting stability; do not mistake it for avoidable latency. |
| X discovery | Per-event near-live policy, account-scoped admission and independently bounded historical operations. | Replace browser-derived duration only after policy acceptance; retain receipts and page ownership. |
| ESPN discovery | Shared fixture inventory routed by explicit native play identity; bounded late intake. | Replace repeated per-event reads only after durable submission/overlap is designed. |
| Candidate processing | Immediate asynchronous work for independent media identities, with explicit CPU/model limits. | Keep early exact-media claims and durable vision queuing; do not fan out through local waits without a resource budget. |
| Selection/publication | Serialize event decisions and atomic state changes; separate quality, overlap and source support. | Preserve deployed direct-support/reversible selection. Coverage-weighted quality research is not deployed. |
| Public reads/updates | Backend-owned football projection, bounded batched reads, targeted dirty hints and snapshot recovery. | Keep existing subjects and the frontend's browser/timezone responsibilities; do not add a second domain model. |
| Cleanup/operations | Retention and resource recovery have explicit lifetimes independent of provider health. | Preserve retained history/links; review source-failure cleanup coupling and retire compatibility only after proving it unused. |

### Recommended first operating policies

1. **One published fixture inventory.** No separate hidden 24-hour freshness
   window inside it. Reuse the existing fifteen-minute coordinator to refresh
   retained eligible schedules, including old deferred IDs; discovery stays daily.
   Use already-acquired data rather than acquiring it again to enter another
   writer. Keep the current public date semantics for the first release; a
   larger rolling calendar is a separate explicit product choice, not a reason
   to withhold descriptions from already published fixtures.
2. **Bound work, not visibility.** Deduplicate date reads within a job, hydrate
   independent summaries concurrently with a small measured cap, and retain
   completeness/identity/error checks. Estimate requests from the retained
   inventory before enabling the wider sweep. A request ceiling must report
   incomplete coverage; it must not silently omit fixtures. Add due-based
   caching/backoff only for a concrete measured need, not by default.
3. **Retain sporting stability and native readers.** Confirmation stays sixty
   qualified seconds. The watchdog stays DB-only. Keep current never-started
   handling and terminal grace until separately reviewed. Video publication
   timing must not decide football completion or fixture recency.
4. **Give live X search an elapsed-time policy.** Proposed baseline: immediate
   search after confirmation, roughly minute-spaced scans and a final scan
   starting around fifteen minutes later. That may mean sixteen starts, not
   fifteen; spell this out rather than silently promising both. Requests and
   candidate draining may finish later. Keep finite call/error bounds initially;
   account holds or exhausted budgets can prevent the final scan and must yield
   an explicit incomplete outcome. Do not change query operators implicitly.
5. **Collect late ESPN media by fixture.** Proposed baseline: one fixture-level
   inventory cadence while eligible incidents exist, continuing through the
   existing terminal observation grace. Keep regular event discovery finite;
   do not leave every event marked searching for the rest of the match. Late
   clips use the ordinary candidate pipeline and targeted updates. Native play
   routing, source-specific submission, overlap with recovery and a hard age/
   request bound must be specified before implementation. A stuck active fixture
   is not authorization to collect forever.
6. **Keep resource and retention limits explicit.** Control owns model admission;
   Found Footy owns durable work and its bounded caller demand. Per-process
   limits must be evaluated across both replicas. Keep current public/media
   retention semantics initially, with a separately reviewed failure-independent
   maintenance path. No orphan/browser/legacy-code removal is implied here.

These are recommended starting policies, not a claim of unlimited ESPN access
or permission to spend more X credits. The final-scan/start-versus-finish rule,
calendar breadth, request/spend ceilings and late-media horizon remain explicit
acceptance choices. Engineering mechanisms are our responsibility, not questions
the user must answer.

### Processing and persistence opportunities

The pipeline is already asynchronous across candidates. The
[intake selector](../../../internal/workflow/event_pipeline_intake.go) starts
downloads immediately, claims exact media before dense hashing and shares
pending work. Serial event decisions prevent duplicate winners; converting that
whole stage to concurrent writes would weaken correctness, not improve it.

The following source-verified work deserves measurement before replacement:

- [Download/hash activities](../../../internal/activity/video/activities.go)
  stage media durably, then fetch it for hashing. The
  [vision activity](../../../internal/activity/vision/activities.go) fetches and
  probes it again and extracts three samples separately. Compare byte/decode
  cost with model and queue time before combining stages or retaining artifacts.
  Garage is a retry/cross-worker boundary; worker-local scratch is not durable.
  Evaluate retaining non-secret API width/height/duration evidence for equivalent
  cheap nomination filters; validate against resolver/probe truth before trusting
  it. Search delivery URLs remain ephemeral, and explicit access denials still win.
- [Selection planning](../../../internal/domain/video/selection.go) caches direct
  comparisons within one immutable snapshot. The
  [placement transaction](../../../internal/infra/pg/video_placement_selection.go)
  reloads before/after snapshots and replans to enforce a current atomic result.
  Measure repeated reads/comparisons at real event sizes before incremental
  caching; any optimization must match the current historical-corpus oracle and
  keep versioned policy, restoration and direct support intact.
- [Publication](../../../internal/workflow/event_pipeline_effects.go) awaits a
  retryable notification activity from the serialized event path. Measure whether
  that blocks meaningful candidate progress before coalescing or detaching hints;
  preserve durable mutations, recovery and eventual complete projections.
- [Daily ingestion](../../../internal/workflow/football_ingest.go) returns on
  acquisition/owner/publication errors before its retention step. This is a
  confirmed control-flow coupling, not evidence of a current cleanup outage.
  Make maintenance independently executable without accidentally enabling
  retention for manual imports or changing removal/410/history semantics.

Review naming and compatibility alongside these boundaries. New source-specific
policy must not reuse a browser timeout as a meaningful API setting. Historical
Temporal activity/input names and SQL fields cannot be renamed merely for
tidiness; first prove replay/migration compatibility and actual current callers.
Retire the unused import helper, browser controller proposals and paused legacy
source code only after that inventory, not through blind deletion.

### Natural-event baseline and evidence limits

The [first natural API-goal trace](../../operations/first-natural-api-goal-2026-11-24.md)
records Deniz Gül's 77′ goal: first verified placement after 81.457 seconds,
including 60.034 seconds of intended confirmation and 21.398 seconds after
workflow start. All 666 candidates came from Twitter API; ESPN supplied no clip.
Forty-four provider requests returned 880 parsed observations, including 183
repeats. Fourteen additional page-activity executions deferred without sending.
There were 40 validations, no failed/timed-out/retried activities and five public
clips. Most candidate outcomes were cheap shape/duration/access rejections,
not model failures. Peak later vision queue wait was 39.543 seconds; the first
clip waited only 14 ms. This supports input-efficiency work, not automatic cap
increases. The retained history had 11,239 events with no observed history-limit
failure; evaluate workflow history as another budget before broadening intake.

Use this as an initial baseline, not a peak-load or authenticity guarantee.
Workflow wall time includes queues/retries; validation runtime is not pure GPU
time. Core NATS publish success is not a durable broker acknowledgement or proof
that React rendered an update. Parsed tweet totals are not a reconciled invoice.

## Proposed fixture acquisition design

### First slice: use facts we already acquired

**Fixture freshness deployed:** the shared country/round helper fills
authorized blanks on owned/completed rows. Import/refresh also share guarded
unplayed schedule corrections; slow refresh has no hidden kickoff horizon.
Broader acquisition and protected known-value corrections remain proposed.

The implementation uses one narrow, typed country/round merge, reusing the
country-fill pattern and fixture lock. Import and slow-refresh transactions call
it after exact reference/parent validation but before their broader football-state
protections. The live path keeps its existing optional-fact merge; reader fences
are not weakened.

The new bypass initially fills verified blanks and preserves omissions. It does
not overwrite a conflicting known value. Existing eligible full schedule/live
corrections keep their current semantics. Independently correcting protected
known metadata requires a separate freshness/conflict rule; local receipt time
is not a provider revision and `last_polled_at` is not per-field provenance.

This first slice needs no generic metadata framework or new service. Blank-fill
does not itself require a schema migration. If later known-value corrections
require durable field provenance, justify and migrate only that required state.

Already-acquired headers now use the shared never-played schedule writer.
Kickoff belongs to that guarded path, not the descriptive-metadata patch. Live
leases and played history still protect football state; older acquired-header
retries cannot bypass a newer protected observation after its lease expires.

Return recoverable affected identities through the existing fixture publication
path. Preserve normal no-op effect recovery until an explicit durable change
receipt can safely reduce invalidations. A successful metadata-only write emits
`fixture.update`, never a synthetic event or recency bump.

For existing completed fixtures, the accepted rule permits narrowly
scoped metadata-only blank-fill under current native reference/authority and
parent checks, while keeping football-state freeze intact. This extends the
[November 20 metadata decision](../../decisions/2026-11-20-native-optional-metadata-preserves-known-facts.md)
under the separate FF-113 decision; historical repair remains separately approved.
Legacy history without current authority remains a separately reviewed repair.

### Discovery coverage and refresh frequency are separate

Choose the public fixture horizon independently from reader activation. A full
calendar must not start sockets early. Keep the five-minute activation default,
six-hour never-started handling and existing terminal grace unless separately
reviewed. None controls whether acquired descriptive metadata may be saved.

Recommendation: reuse complete acquisitions first; deduplicate adjacent boards
within a job while retaining identity/conflict/completeness validation. Do not
introduce a fleet-wide cache or another workflow just for this optimization.

If the wider sweep creates measured excess work, give retained schedules explicit
due-based freshness: distant fixtures can refresh less often, while overdue
postponements need bounded rechecks. Use the existing slow workflow. Do not
discard identity or declare a postponed match completed to save requests.
Exact horizon, cadence and retry budgets remain decisions, not new defaults.
Persistent due/cooldown state may be necessary for cross-worker correctness;
that is a later schema decision, not an automatic requirement of the first fix.

Metadata completeness must be visible independently of reader readiness. A
reader can be healthy while matchweek data is unknown, and owned staging rows
can still need fresh descriptions or schedules. No HTTP runs in public reads.

### Byline contract remains a product decision

Prefer an acquired matchweek/stage. Do not copy another fixture's round, infer
from dates/games played, rename League Phase, or misread opaque season-type IDs.
Research other fixture-scoped ESPN evidence for domestic matchweeks; missing
fields in checked resources are not proof that all ESPN surfaces lack them.

If actual round data is unavailable, an always-present display line needs an
explicit alternative. A producer-owned season label was suggested but is not
approved. Do not populate `round`/`round_label` with a season to disguise missing
round data. Any new byline field or fallback requires API/consumer agreement.

## Proposed media acquisition design

### Twitter: separate live collection from historical coverage

Keep source-specific state machines and shared account admission. Production
100 ms spacing describes admission capacity, not an in-flight cap, FIFO fairness
or monetary budget. Faster intake can increase download/OCR backlog; measure
that before adding another scheduler or changing worker/Control limits.

Current defaults are fifteen usable scans, fifteen unavailable requests, ten
pages per scan and three calls per retry burst: at most 165 initial request
reservations. The API HTTP timeout is 35 seconds, but its acquisition deadline
uses `(usable + unavailable) × (browser QueryTimeout + spacing)`, or 90 minutes
at defaults. Neither source promises a strict fifteen-minute collection window.
Repeated tweets may be billed again; request count alone is not a dollar cap.

Recommendation: define immutable API-native policy separately for near-live
and historical searches: collection lifetime, scan cadence, maximum pages/calls,
error allowance, time window and explicit coverage stop reason. Stop deriving
API lifetime from browser timeout. Set numerical policies only after choosing
the desired collection horizon and spend ceiling.

Historical search must freeze both time bounds and report whether it reached
the floor, exhausted the provider, or stopped at a page cap, deadline, budget or
failure. A successful capped page sequence is not proof of covered history.
The [both-bound acceptance](../../operations/twitter-fixed-window-comparison-2026-11-24.md)
recovered all sampled known IDs and excluded outside-window controls. It supports
bounded historical replay, not lossless recall or changing near-live queries.
Do not reuse cursors across different windows or queries.

Retain page receipt replay, immediate candidate launch, durable observation
before acknowledgement, monotonic account holds and bounded failure backoff.
Retry timing stays independent of healthy throughput. Provider 503 is not an
empty result or automatically a rate-limit response.

The paid search returns video metadata, but delivery locators are deliberately
discarded; download still uses X Syndication. A native-ID refresh resolver could
remove that separate dependency only after its endpoint, cost, expiration,
policy and recovery semantics are verified. Do not persist signed search URLs
as durable identity or claim that such an endpoint was proven in this review.

### ESPN: fixture inventory, incident-bound candidates

Current per-event discovery nominates eligible fixture-summary clips against
each expected play; fresh clip detail checks actual game/play membership before
bytes. It does not already route every clip to its matching incident upstream.
The one-minute cache is per worker, not globally durable sharing.

Recommendation: evaluate fixture-level inventory/detail acquisition that routes
explicit native play IDs to current canonical generations, with event-scoped
candidate ownership and support. Retain final fresh policy/binding checks at
download. Moving nomination proof earlier changes the
[November 21 boundary](../../decisions/2026-11-21-media-candidates-have-source-provenance.md)
and needs its own decision, tests and budget; it is not a prerequisite for FF-113.

Address FF-108 with a bounded late sweep, not hours of repeated per-event X
search. First define fixture horizon, cadence, request ceiling and current-event
eligibility. Removing/replacing a generation must fence late submissions.
Native footage can have valid match/play identity without a player name, but
the current confirmation/searchability guard requires one. Source-specific
eligibility is a separate semantic change, not permission to bypass confirmation.

Current replay selectors do not express ESPN-only intake: `--search-source`
selects the X branch while enabled ESPN also runs; broad `fresh-search` reopens
configured sources. Retry-only/allowlisted repair suppresses fresh intake for
both. A late sweep needs an explicit source-bounded submission/recovery contract,
not repeated broad replay. No new scheduler/service is assumed here.

## Decisions to settle before implementation

| Decision | Recommendation and unresolved choice |
|---|---|
| Descriptive metadata writes | Deployed: country and season-bound round blank-fill under current authority, including completed rows. Historical repair remains separate. |
| Published schedule freshness | Deployed: all eligible retained schedules share the existing slow cadence; rediscovery reuses the same guarded writer. Calendar breadth is unchanged. |
| Known-value corrections | Preserve existing permitted merges; new protected-row corrections wait for a freshness/conflict rule. |
| Always-present byline | Prefer real round data. Decide the truthful display when it is genuinely unavailable; season fallback is not yet approved. |
| Published fixture horizon | Choose the desired visible calendar and freshness, then size acquisition; do not equate lookahead with reader concurrency. |
| Live X duration and spend | Prefer an explicit elapsed-time contract over browser-derived lifetime. Decide its start time, final-scan obligation and per-event/account budget before choosing numbers. |
| Historical X coverage | Require fixed bounds, honest incomplete outcomes and filtered-recall acceptance; no more broad old-event replays as a substitute. |
| Late ESPN intake | Approve a fixture-level horizon/budget and source-specific replay/submission boundary; no numeric cadence settled yet. |
| Unknown-actor native clips | Review source-specific eligibility after metadata/replay work; no global name/confirmation change now. |

These decisions do not require the user to choose implementation mechanisms.
Bring back a small number of concrete, measured options for each delivery slice.

## Delivery and verification

1. **Keep broader policy decisions explicit:** fixture freshness is accepted
   and deployed. Calendar breadth, media lifetime and other recommendations still
   need their own agreement before implementation.
2. **FF-113 fixture freshness is deployed:** preserve create → early
   authority → rediscovery; include all retained eligible schedules in slow
   refresh with four concurrent branches and complete 1,000-fixture bounds.
   Pin live/played/completed authority, older acquired/applied headers,
   omissions, concurrency, resumption, grace and lost-commit retry effects with
   existing disposable-PG suites. No source schedules or consumer changes.
3. **Repair separately:** prepare exact verified fixtures/labels, rehearse the
   same guarded metadata writer, then request production repair/publication
   approval. Verify SQL and targeted REST; no replay, reader restart or score edit.
4. **Refresh policy:** decide the visible horizon/freshness targets; deduplicate
   acquisition and test due selection, postponed resumption, shared Retry-After,
   controller caps and request ceilings. No unconditional full-season polling.
5. **Media policy:** prioritize FF-114's live acquisition, OCR reuse and public
   eligibility design; FF-112 backfill is deferred. FF-108 late native intake
   remains separate. Preserve old histories/version markers and pinned running
   policies; stage measured releases and source acceptance independently.
6. **Processing/maintenance improvements:** measure the hypotheses above, then
   choose one equivalent-behavior improvement at a time. Keep quality-policy
   changes separate from throughput, storage and cleanup work.

Measure acquisitions, applied changes, protected/noop outcomes, unknown metadata
and conflict reasons separately. Measure source coverage/stop reason, returned
and repeated items, first-candidate/first-publication latency, request/credit
usage and processing backlog. Existing `Refreshed` counts successful apply calls,
not semantic changes. Use low-cardinality metrics and bounded identity-bearing
logs; neither source response bodies nor credentials belong in them.

Terminal readers stuck in catch-up/transport recovery remain an existing
AUD-PROVIDER-ESPN runtime finding. This design does not declare their cause fixed.
Reddit feed access, clip-quality selection and exact-event authenticity remain
separate issues. No production operation, new infrastructure, provider purchase
or broad repository refactor is authorized by the remaining proposals.
