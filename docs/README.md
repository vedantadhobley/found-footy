# found-footy docs — routing index + authority map

**This is the entry point.** Use it to reach the right doc in ≤1 hop
instead of grepping. If you're an agent about to state how something
works: read the authoritative source first (see the map below), don't
reconstruct from memory.

## Authority map — where truth lives

| Question | Source of truth |
|---|---|
| Data model — tables, columns, constraints | [`../internal/infra/pg/schema.sql`](../internal/infra/pg/schema.sql) |
| How the system behaves **as built today** | the as-built ledgers in this directory (below) |
| Active bugs and deferred project work | [`todo.md`](./todo.md) |
| Closed issue and release evidence | [`history/README.md`](./history/) |
| **Why** a choice was made | [`decisions/README.md`](./decisions/) — current index plus frozen archive |
| Target designs and point-in-time audit evidence | [`design/`](./design/) |
| The retired **Python** system | [Historical source and retrieval](./decisions/2026-10-21-retire-python-working-tree.md) and [functional specification](./design/python-functional-spec/) |
| External API-Football behavior | [`api-football/`](./api-football/) — attributed integration notes and official sources |

Precedence when sources disagree: **code > ledger** (if a ledger is
wrong, fix the ledger); **decision record > design doc** (a landed
decision supersedes an older target design).

## Current and historical documentation

- **`docs/` (here) — as-built.** What has actually shipped in the Go
  rebuild. The ledgers below.
- **`docs/design/` — design history and evidence.** Target architecture,
  proposals, and point-in-time audits. Index: [`design/README.md`](./design/README.md).
  Active provider work: [ESPN primary-provider proposal](./design/proposals/espn-primary-provider.md)
  — identity compatibility, discovery/transport gates and staged removal of
  API-Football; [native runtime follow-up](./design/proposals/espn-native-runtime.md)
  covers feed ownership, recovery and remaining cutover gates. The missed
  November 9 target is historical; neither proposal describes deployed behavior.
  The [whole-application review](./design/proposals/source-acquisition-refresh.md)
  is the current target-model proposal from calendar discovery through processing,
  selection, retention and public updates. It distinguishes proposed policies,
  deployed behavior, the shipped FF-113 metadata/schedule slice and wider proposals.
  Its focused next slice is the [live-media design](./design/proposals/live-media-discovery.md)
  — paid live search, OCR reuse, support semantics and singleton visibility;
  historical backfill is deferred. Exact-media OCR reuse is enabled for new
  production operations; code defaults remain off. The
  [Qwen production contract](./decisions/2026-12-09-qwen-production-ocr.md)
  retains manual model-revision tracking, exact-input checks and
  independent event verdicts. Natural cache-hit acceptance is pending. The focused
  [API-native Twitter collection plan](./design/proposals/twitter-live-windows.md)
  specifies frozen windows, overlap, unfinished work and cost/recall acceptance;
  its November 26 implementation is deployed for new natural events; the
  [worker rollout](./operations/twitter-live-rollout-2026-11-26.md) records the
  migration-free source and first natural clip. Code defaults remain off.
  The [configurable-cadence plan](./design/proposals/twitter-live-cadence.md)
  records comma-separated elapsed-minute offsets and old-policy recovery;
  support is deployed. The prior API cadence was `0,1,2,4,6,9,12,16,20`;
  new X discovery is disabled. See the
  [ESPN-only acceptance check](./operations.md#first-natural-discovery-with-x-disabled). The
  [discovery route and Firefox ownership plan](./design/proposals/discovery-route-and-browser-ownership.md)
  records local source selection, operation-scoped cleanup, shared refusal
  handling and remaining activation gates.
- **Retired Python source and docs — Git history.** The old `archive/` tree
  is preserved at revision `bfcbc42`; use the retrieval guide above. The frozen
  behavioral specification remains under `docs/design/`. Neither is a supported
  operational rollback; production runs the Go stack.

## As-built ledgers (this directory)

- [`architecture.md`](./architecture.md) — `internal/` + `cmd/` tree, per-package status
- [`api.md`](./api.md) — REST DTOs, playback redirects, NATS subjects, and consumer rules
- [`orchestration/`](./orchestration/) — workflows + activities as shipped,
  routed by workflow family
- [`observability.md`](./observability.md) — vocabulary + logging + metrics substrate
- [Provider health and guarded writes](./provider-health.md) — durable polling evidence, cause-specific recovery, atomic provider mutation policy, and retry receipts
- [Normalized football observations](./football-observations.md) — pure source-ID,
  match/incident validation/comparison and native ESPN rich-document decoding;
  deployed native decoding, validation and semantic comparison contract.
- [ESPN acquisition adapter](./espn.md) — native reader, replay/catch-up readiness,
  bounded recovery, typed failures and offline HTTP/WebSocket tests; connected
  to the deployed owner; runtime acceptance lives in the source-cutover ledger.
- [Football source storage](./football-source-storage.md) — reviewed match/play
  bindings, durable reader claims, ordered bounded episodes and latest normalized
  state; reviewed bindings and deployed native ownership boundary.
- [Canonical football storage](./football-canonical-storage.md) — typed entity
  mappings/allocators, nullable native reads and fenced generation creation;
  deployed native caller and preserved public identities.
- [Native incident reconciliation](./football-reconciliation.md) — continuous
  confirmation/removal/correction, durable ordered evidence and atomic canonical
  transitions; deployed native generation lifecycle.
- [Native fixture feed ownership](./orchestration/football-feed.md) — source-selected
  reader lane, durable acquisition recovery, precise timers and existing pipeline
  dispatch; deployed reader admission and recovery.
- [Native fixture lifecycle](./football-fixture-lifecycle.md) — active status and
  results, ordered terminal evidence, guarded grace retirement and existing
  public update classification and completion obligations.
- [Native football health](./native-football-health.md) — source/authority health,
  evidence-based recovery and legacy-writer isolation; deployed in enforce/on.
- [Native fixture import](./football-fixture-import.md) — bounded ESPN membership/
  schedule discovery and atomic canonical fixture creation; locally tested,
  deployed membership discovery and guarded canonical import.
- [Native ingestion and tracking](./orchestration/football-ingest.md) — source-selected
  roster caching, smart lookahead, reviewed onboarding and fast/slow tracking;
  native schedules, ingestion and fast/slow tracking responsibilities.
- [Football source cutover](./operations/football-source-cutover.md) — one worker
  source, paid-client exclusion, atomic reviewed identity/never-played preparation,
  pause/drain prerequisites and initially paused native schedules; records the
  completed source cutover and separate production mutation approvals.
- [`logging.md`](./logging.md) — Emit reference (how to add a Module/Action)
- [`temporal.md`](./temporal.md) — Client/Worker adapter + registration flow
- [`twitter-service.md`](./twitter-service.md) — Playwright search, raw-Firefox login, maintenance, and shared-cookie fleet contract
- [Twitter API discovery](./twitter-api.md) — vendor selection, shared admission,
  durable receipts and recovery; TwitterAPI.io discontinued, SocialData awaiting acceptance.
- [Media discovery](./media-discovery.md) — stable candidate provenance and
  optional ESPN media; deployed, enabled and naturally verified through publication.
- [Exact-media vision observations](./vision-observations.md) — default-off code,
  shared inference, independent event verdicts, durable ownership and release gates;
  migration, compatible release and new-operation enablement completed November
  29; natural cache-hit acceptance remains pending.
- [`testing.md`](./testing.md) — test tiers and git test gates
- [Public repository security](./security.md) — staged/outgoing secret gates,
  scanner isolation, historical credential limits and third-party references
- [`deployment.md`](./deployment.md) — compose files + Caddy + first-time bootstrap
- [Operator video-evidence UI](../operator-ui/README.md) — removable, read-only
  companion module for retained MD5 review; not part of the public application
- [`operations.md`](./operations.md) — environment lifecycle, production diagnostics, recovery boundaries, cookie re-auth, and rollout gates
- [Garage recovery](./operations/garage-recovery.md) — metadata diagnosis,
  isolated reconstruction, stopped capture, and storage cutover safety
- [`todo.md`](./todo.md) — canonical active issue register and deferred work
- [`decisions/`](./decisions/) — **the "why" authority**; individual new records plus the frozen pre-normalization archive

## Historical evidence

- [Retained query-precision estimate](./operations/twitter-query-precision-2026-11-30.md)
  — offline name-query pruning versus accepted-source/variant risks; not provider
  search replay, public reselection or invoice savings.
- [Twitter cadence support rollout](./operations/twitter-cadence-support-rollout-2026-11-29.md)
  — worker-only `e2ff7779`, unchanged schema/protected services, followed by
  separately approved CSV activation on the same image.
- [Overlap and catch-up value](./operations/twitter-window-value-2026-11-27.md)
  — reconciled completed v2 receipts, accepted-source/variant contribution,
  shorter-overlap counterfactuals and old-revisit versus new-tail cost.
- [Incremental Twitter rollout](./operations/twitter-live-rollout-2026-11-26.md)
  — worker-only v2 enablement, unchanged schema/model/services, reader recovery
  and the first natural bounded search through public clip projection.
- [Paid Twitter acquisition review](./operations/twitter-acquisition-cost-2026-11-25.md)
  — fresh busy-event repeat retrieval, balance-versus-usage visibility, and paid
  acquisition priority while the Control revision dependency is deferred.
- [Live media processing baseline](./operations/live-media-baseline-2026-11-24.md)
  — completed-event search repetition, repeated identical-file OCR, queue delays
  and support-threshold counterfactuals; informs FF-114 without a runtime change.
- [Twitter fixed-window comparison](./operations/twitter-fixed-window-comparison-2026-11-24.md)
  — both Unix-time bounds recovered all sampled known IDs and excluded fresh
  outside-window controls; historical-replay evidence, not a live-query change.
- [Fixture freshness rollout](./operations/fixture-freshness-rollout-2026-11-24.md)
  — worker-only FF-113 release during API discovery, live reader/candidate
  recovery, unchanged dependencies/configuration and natural-refresh acceptance.
- [First natural Twitter API goal](./operations/first-natural-api-goal-2026-11-24.md)
  — source-attributed search, candidate, processing and public-selection evidence;
  separates intentional confirmation, deferrals, provider sends and queue time.
- [ESPN stage-label rollout](./operations/espn-stage-label-rollout-2026-11-24.md)
  — worker-only deployment, verified natural live and scheduled bylines,
  and separate completed-row repair and domestic-matchweek limits.
- [TwitterAPI paid pacing rollout](./operations/twitterapi-paid-pacing-rollout-2026-11-24.md)
  — isolated retry fix, verified credit purchase, 100 ms shared admission and
  worker-only rollout with live ESPN reader recovery; no stage-label deployment.
- [Liverpool–United single-event backfill](./operations/liverpool-united-backfill-2026-11-24.md)
  — approved Szoboszlai replay under existing API limits, candidate/public
  acceptance and separate local stage-label implementation.
- [TwitterAPI.io release preparation](./operations/twitterapi-release-preparation-2026-11-23.md)
  — source-pinned replay, applied gate migration, scoped API/worker deployment
  plus private credential preparation, completed Bouanga acceptance and new-event enablement.
- [Twitter query-time filter comparison](./operations/twitter-time-filter-comparison-2026-11-22.md)
  — eight capped requests per vendor, supported Unix-time filters, one interior
  known-ID absence and incomplete continuation coverage; no query-policy change.
- [Paired Twitter provider comparison](./operations/twitter-provider-comparison-2026-11-22.md)
  — six capped searches each, trial-credit limits, recovered SocialData errors,
  unordered TwitterAPI.io pagination and unchanged production.
- [SocialData bounded acceptance](./operations/socialdata-acceptance-2026-11-22.md)
  — working Latest/cursors, four successful pages and two upstream errors,
  permitted media bytes and a metadata-pass sample; no application integration.
- [TwitterAPI.io implementation acceptance](./operations/twitterapi-acceptance-2026-11-22.md)
  — bounded real-adapter Latest/cursor recovery and three ordinary MP4 downloads;
  portrait filters held, intermittent 503s remain, production unchanged.
- [November 22 video coverage](./operations/video-coverage-2026-11-22.md) —
  natural ESPN processing/publication, empty league inventories, a verified
  late-publication miss and replacement-X access/acceptance gates.
- [TwitterAPI.io search support request](./operations/twitterapi-search-support-2026-11-22.md)
  — redacted reproductions and client-source research; provider contact is on hold.
- [ESPN media rollout](./operations/espn-media-rollout-2026-11-22.md) — approved
  additive migration and scoped application release, US/desktop enablement,
  preserved login/stateful services and remaining natural-event acceptance.
- [Reddit media access](./design/audits/reddit-media-access-2026-11-22.md) — bounded
  feed refusal, approval/provider constraints and external-host metadata evidence;
  no working Reddit feed or adapter.

- [ESPN real-media acceptance](./operations/espn-media-acceptance-2026-11-22.md)
  — isolated 1080p MP4 success, new MLS/X failures, verified clip-detail play
  bindings, missing-policy semantics and terminal-reader follow-up; no rollout.

- [ESPN public metadata audit](./design/audits/espn-public-metadata-2026-11-20.md)
  — field-by-field source/derivation coverage, country/matchweek acquisition,
  partial-refresh losses and the tests needed to close those gaps.
- [ESPN November 20 resume preparation](./operations/espn-resume-preparation-2026-11-20.md)
  — missed MLS dispositions, integral-decimal parser fix, checked replacement
  images, approved result repair/bindings/config and coherent runtime deployment;
  initial ingestion acceptance, native schedule enablement and the completed
  metadata release/data repair.
- [ESPN schema migration](./operations/espn-schema-migration-2026-11-19.md)
  — approved production schema/backfill, owner-only recovery dump and full-restore
  rehearsal; no ESPN bindings, runtime release or source enablement.
- [ESPN parent-catalog preparation](./operations/espn-parent-catalog-preparation-2026-11-19.md)
  — reviewed version-2 identities, rebuilt immutable images and isolated real
  operator rehearsal; no production apply or source enablement.
- [ESPN release preparation](./operations/espn-release-preparation-2026-11-19.md)
  — immutable image checks, inert configuration and the complete-parent-binding
  blocker; not deployed or cleared for source enablement.
- [ESPN cutover inventory and operator rehearsal](./design/audits/espn-cutover-review-2026-11-18.md)
  — refreshed retained-fixture crosswalk, fresh header/offline validation and
  isolated atomic-apply/retry evidence; no production change.
- [Native ESPN acceptance and retained mappings](./design/audits/espn-native-acceptance-2026-11-17.md)
  — bounded application-owned reader/restart acceptance and current retained
  fixture crosswalk review; no production cutover.
- [ESPN independent discovery audit](./design/audits/espn-independent-discovery-2026-11-05.md)
  — tracked-team membership, independent fixture lookup, Turkish Cup gaps,
  kickoff disagreements and historical national-team orientation evidence.
- [ESPN multi-day campaign](./design/audits/espn-multiday-campaign-2026-10-30.md)
  — October 30 through November 9 rolling comparison, coverage gaps, bounded
  resources and runtime acceptance; independent of the production provider.
- [ESPN weekend results](./design/audits/espn-weekend-results-2026-10-26.md)
  — thirteen completed windows, final incident parity, timing, attribution
  parser gaps and Fastcast continuity failures.
- [ESPN provider evaluation](./design/audits/espn-provider-evaluation-2026-10-23.md)
  — October 23 endpoint and enrichment research, normalization findings and
  the isolated weekend trial design; no provider cutover.
- [Attribution rewrite](./decisions/2026-10-21-remove-ai-coauthor-trailers.md)
  — the approved metadata correction, revision map and private-backup recovery
  boundary; historical production release IDs remain unchanged.
- [`history/`](./history/) — completed project roadmaps and delivery snapshots.
- [October restart recovery](./history/restart-recovery-2026-10-05.md) — closed
  FF-103 inference routing and FF-104 Garage recovery with exact validation.
- [API-Football stalled fixture — 2026-09-16](./incidents/2026-09-16-api-football-stalled-fixture.md)
  — Barcelona's frozen HTTP-200 feed while other fixtures progressed; FF-075
  freshness, scope, recovery, and mutation-protection design gaps.
- [`incidents/2026-08-20-twitter-feed-suppression.md`](./incidents/2026-08-20-twitter-feed-suppression.md)
  — live MLS evidence for FF-061's synchronized Twitter feed loss, retained
  resource correlation, and post-release 429 validation.
- [`history/issue-register-2026-08-17.md`](./history/issue-register-2026-08-17.md)
  — closed issue narratives and the completed documentation-normalization
  register from the 2026-08-17 release.
- [`history/issue-closures-2026-08-17.md`](./history/issue-closures-2026-08-17.md)
  — post-release validation and closure evidence for completed issues.
- [`design/`](./design/) — target designs, proposals, and point-in-time audit
  evidence, classified by [`design/README.md`](./design/README.md).

## After-session checklist

Before wrapping a session that changed code:

- Does any ledger here now describe something untrue? Update it in the
  same change.
- Did a decision land (→ [`decisions/`](./decisions/)) or work get
  deferred (→ [`todo.md`](./todo.md))?
- Did you move or rename a doc? Grep for inbound references and fix them
  (broken links rot quietly).
