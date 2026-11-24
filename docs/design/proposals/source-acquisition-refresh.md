# Source acquisition after the ESPN and Twitter API migrations

**Date:** November 24, 2026. **Status:** proposed except the subsequently accepted
[FF-113 metadata slice](../../decisions/2026-11-24-native-metadata-fills-ignore-reader-lifecycle.md),
now implemented locally, not deployed. No schedule, query, schema or production
data changed. The user requested this design pass after confirming that some
future fixtures still lacked bylines following the stage-label release.

This is the current acquisition-policy review, not another provider migration.
Track the metadata defect as FF-113 and the broader work under
AUD-PROVIDER-ESPN, FF-109, FF-108 and FF-112 in the
[issue register](../../todo.md). Existing ledgers remain as-built authority.

## Outcome and scope

Keep the native ESPN reader and the shared video-processing pipeline. Separate
three responsibilities that currently share too much policy:

1. Discover fixtures and refresh descriptive metadata and unplayed schedules.
2. Own live football observations, incident confirmation and match completion.
3. Acquire media candidates with source-specific coverage and cost bounds.

The user wants useful bylines for every fixture, not only imminent ones. That
does not authorize invented matchweeks or acceptance of the previously suggested
season fallback. Metadata acquisition, metadata storage and display fallback
are separate decisions. A nonblank line is not proof of complete round data.

More request capacity removes some old constraints. It does not establish
unlimited ESPN access, free Twitter calls, complete inventories or safe writes.
Do not change all cadences just because the sources changed.

## Verified baseline

Production workers run `44a17fde`; API remains on `942f2a21`. The
[stage release](../../operations/espn-stage-label-rollout-2026-11-24.md) preserves
100 ms shared Twitter admission and adds explicit ESPN season-title stages.
The three native source schedules are enabled; API-Football schedules remain
paused. No new paid search, inference call or ESPN probe ran for this review.
The source investigation used existing evidence and scoped read-only SQL.

### Current acquisition map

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
- [Import protections](../../../internal/infra/pg/football_fixture_repo.go):
  `importBoundFootballFixture`;
  [early authority assignment](../../../internal/infra/pg/football_feed_management.go):
  `prepareFixtureFeedTx`.
- [Slow refresh](../../../internal/infra/pg/football_feed_management_schedule.go):
  `ListFixtureScheduleRefresh`, `RefreshFixtureSchedule`;
  [country-only exception](../../../internal/infra/pg/football_fixture_metadata.go).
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
- Controller storage allows 1,024 bindings while the activity validation caps
  1,000. Align those existing bounds before expanding discovery coverage.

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

## Proposed fixture acquisition design

### First slice: use facts we already acquired

**Metadata portion implemented locally:** the shared country/round helper now
fills authorized blanks on owned and completed fixtures. Its decision above
owns the landed boundary. The following schedule-correction, acquisition-policy
and known-value freshness recommendations remain proposed.

Add one narrow, typed descriptive-metadata merge, initially country and round.
Reuse the current country-fill pattern and existing fixture lock. Call it from
the import and slow-refresh transactions after exact reference/parent validation
but before their broader football-state protections. Preserve the live path's
existing optional-fact merge; do not weaken reader fences to make this work.

The new bypass initially fills verified blanks and preserves omissions. It does
not overwrite a conflicting known value. Existing eligible full schedule/live
corrections keep their current semantics. Independently correcting protected
known metadata requires a separate freshness/conflict rule; local receipt time
is not a provider revision and `last_polled_at` is not per-field provenance.

This first slice needs no generic metadata framework or new service. Blank-fill
does not itself require a schema migration. If later known-value corrections
require durable field provenance, justify and migrate only that required state.

Reuse already-acquired headers for never-played schedule corrections through
the slow writer's existing eligibility checks. Kickoff belongs to that schedule
path, not the descriptive-metadata patch. A live lease or played history must
still prevent ingestion from replacing live football state.

Return recoverable affected identities through the existing fixture publication
path. Preserve normal no-op effect recovery until an explicit durable change
receipt can safely reduce invalidations. A successful metadata-only write emits
`fixture.update`, never a synthetic event or recency bump.

For existing completed fixtures, the accepted local rule permits narrowly
scoped metadata-only blank-fill under current native reference/authority and
parent checks, while keeping football-state freeze intact. This extends the
[November 20 metadata decision](../../decisions/2026-11-20-native-optional-metadata-preserves-known-facts.md)
under the separate FF-113 decision; production enablement remains pending.
Legacy history without current authority remains a separately reviewed repair.

### Discovery coverage and refresh frequency are separate

Choose the public fixture horizon independently from reader activation. A full
calendar must not start sockets early. Keep the five-minute activation default,
six-hour never-started handling and existing terminal grace unless separately
reviewed. None controls whether acquired descriptive metadata may be saved.

Recommendation: reuse complete acquisitions first; deduplicate adjacent boards
within a job while retaining identity/conflict/completeness validation. Do not
introduce a fleet-wide cache or another workflow just for this optimization.

Then give retained schedules explicit due-based freshness: distant fixtures can
refresh less often than imminent ones, and overdue postponements need bounded
rechecks and visible unresolved state. Use the existing slow workflow. Do not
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
The [time-filter experiment](../../operations/twitter-time-filter-comparison-2026-11-22.md)
does not establish lossless filtered recall. Require a bounded, approved
known-ID/continuation acceptance before changing production query operators.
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
| Descriptive metadata writes | Accepted/implemented locally: country and season-bound round blank-fill under current authority, including completed rows. Production deployment/repair remain separate. |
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

1. **FF-113 first:** metadata blank-fill is implemented locally after the
   create → early authority → rediscovery regression. Owned-fixture schedule
   corrections remain a follow-up. Pin staging beyond
   24 hours, active leased fixtures, completed/legacy authority, omissions,
   conflicts, concurrent live writes, retry after lost commit and full unchanged
   football/source-state snapshots. Use the existing disposable-PG suites.
2. **Repair separately:** prepare exact verified fixtures/labels, rehearse the
   same guarded metadata writer, then request production repair/publication
   approval. Verify SQL and targeted REST; no replay, reader restart or score edit.
3. **Refresh policy:** decide the visible horizon/freshness targets; deduplicate
   acquisition and test due selection, postponed resumption, shared Retry-After,
   controller caps and request ceilings. No unconditional full-season polling.
4. **Media policy:** prioritize FF-112 historical coverage and FF-108 late native
   intake separately from the live X lifetime choice. Preserve old Temporal
   histories/version markers and pinned running policies. One policy change per
   measured release; approved bounded provider acceptance precedes activation.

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
or broad repository refactor is part of this document-only step.
