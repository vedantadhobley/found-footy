# Active work and issue register

This file is the canonical project backlog. It contains only current bugs,
accepted improvements, and deferred decisions or validation. Closed issue
evidence is routed through the [history index](./history/README.md); the
release-day register remains preserved as a frozen snapshot.
Point-in-time audits under [`design/audits/`](./design/audits/) are evidence,
not parallel task lists.
The completed FF-103/FF-104 recovery is recorded in the
[October restart recovery](./history/restart-recovery-2026-10-05.md).
FF-113 is closed in the [November 24 fixture-freshness receipt](./operations/fixture-freshness-rollout-2026-11-24.md#ff-113-closure).

The latest independent code-first review is the
[2026-08-17 Codex audit](./design/audits/audit-2026-08-17-codex.md). It
revalidated the unresolved 2026-08-13 and 2026-08-15 findings and is the
evidence source for FF-034 through FF-049.

Code remains the authority for current behavior. Before promoting an audit
claim into the confirmed backlog, reproduce it or verify the cited path against
the current branch.

## Working rules

- Work one issue at a time from **Next** unless production evidence changes
  the priority.
- Give every accepted issue a stable ID. Do not reuse IDs.
- Keep evidence concrete: fixture/event/workflow IDs, timestamps, code paths,
  or a deterministic test.
- A fix is complete only when code, regression tests, and affected as-built
  documentation land together.
- Production deployment and production data repair are separate operations;
  each still requires explicit user approval.
- Preserve completed entries in a dated history snapshot instead of leaving
  them in this active register.

### Status and severity

| Value | Meaning |
|---|---|
| `next` | The single issue selected for implementation. |
| `confirmed` | Reproduced or verified against current code; ready to schedule. |
| `triage` | Preserved from an audit but not yet re-verified against current code. |
| `mitigated` | Still present in code, with an operational guard reducing current impact. |
| `implemented` | Code, regression tests, and docs are complete locally; commit or rollout remains. |
| `validating` | Code and production rollout are complete; a natural workload still owes the stated proof. |
| `closed` | Fix is committed and its production release completed successfully. |
| `blocked` | Requires a decision or external dependency before implementation. |
| `P0` | Active outage, corruption, or broad clip loss. |
| `P1` | User-visible correctness failure or material resource/lifecycle leak. |
| `P2` | Bounded failure-state bug, operability gap, or performance debt. |
| `P3` | Cleanup or improvement without a current correctness failure. |

## Accepted provider migration

### AUD-APPLICATION-SOURCES — review the whole application for current sources

- **Status:** `confirmed` review/improvement scope; FF-113 fixture freshness is
  accepted and deployed; FF-114's default-off OCR-reuse implementation is also
  approved. No wider policy or production change is approved. The user broadened the November 24
  acquisition review beyond individual compatibility fixes.
- **Plan:** the [application target review](./design/proposals/source-acquisition-refresh.md)
  covers calendar/metadata ownership, native evidence, source-specific media
  lifetime/coverage/cost, pipeline concurrency and I/O, selection/SQL work,
  recovery, cleanup, public reads and notifications. It distinguishes shipped
  direct-support selection from unshipped quality/coverage experiments.
- **Evidence:** the [first natural API-goal trace](./operations/first-natural-api-goal-2026-11-24.md)
  anchors real source/processing behavior. The current-doc pass corrects false
  undeployed/native-schedule/maintenance/model-route claims; dated historical
  reports remain evidence, not parallel current backlogs.
  This natural goal completed with 44 provider requests, 666 unique candidates,
  40 validations and five public clips; first placement took 81.457 seconds,
  including the deliberate confirmation minute. Provider/processing success
  does not prove exact-event relevance, invoiced cost or React delivery.
- **Next:** FF-113 is closed; the user selected FF-114's live acquisition,
  processing reuse and support/visibility design. Historical backfill is
  deferred. Prioritize duplicated work and discarded inputs before
  speculative CPU/graph rewrites. Preserve proven invariants and test equivalent
  behavior; request/spend bounds and production operations remain explicit.
  Daily retention currently follows successful acquisition/effects, so early
  source failures can skip it; this verified coupling is a design follow-up,
  not an observed cleanup outage. Oversized ledgers and unverified historical
  acceptance claims remain documentation debt; this is not a full archive audit.

### FF-114 — redesign live media acquisition, processing reuse and visibility

- **ESPN-aware final window (implemented, not deployed):** the
  [December 18 decision and replay](./decisions/2026-12-18-espn-verified-final-twitter-window.md)
  extend the guarded cutoff to minute 6 with verified ESPN 1080p evidence.
  After worker rollout, verify the three saved ranges, retries, coverage
  and list-price impact across a representative match mix.
- **Guarded final window:** the [December 3 decision and receipt replay](./decisions/2026-12-03-guard-final-twitter-window.md)
  specify a minutes 2–20 final search after complete earlier paging, otherwise
  the full period. Both workers were deployed December 5 as `28fae773`.
  Check live per-page costs and clip coverage; do not treat the replay as measured savings.
- **Shared fixture retrieval (research only):** in 65 recoverable operations, 26
  pairs had overlapping searches for the same club in the same fixture; none had
  identical windows. Grouping known tweets by fixture and team instead of event
  removes 1,761 repeated event/tweet identities, not necessarily 1,761 billable
  returns. Compare query-union pagination, player-only recall, first-clip latency
  and independent event attribution before changing the acquisition owner.
- **Status:** `confirmed`, P2 improvement/design scope. Exact-media OCR reuse
  is deployed behind a default-off flag. Its separately approved production
  migration was applied November 29 at 22:39:30 UTC; compatible API and workers
  were deployed as `d35e5bdb` at 23:01:16 UTC. A separately approved worker-only
  activation enabled new operations at 23:13:30 UTC with epoch
  `gemma-4-12b-fixed-v1`. Natural cache-hit/processing-savings acceptance is pending.
- **Native-video filter (November 30):** deployed December 5 for
  fresh API operations only, with legacy replay and exact saved-query recovery.
  No cadence, name, budget, processing or schema
  change is included. The [decision](./decisions/2026-11-30-api-searches-native-video.md)
  records provider-documented GIF/external-card exclusion, not measured savings.
  The [retained-text estimate](./operations/twitter-query-precision-2026-11-30.md)
  covers 265 completed natural operations: dropping the first significant player
  token prunes 8.53% of retained Twitter candidates but removes all accepted-source
  evidence for two events. This is not a safe surname policy or an invoice forecast;
  no narrower name policy is selected.
- **Incremental acquisition (November 26):** the user selected
  [recent frozen ranges and one final catch-up](./decisions/2026-11-26-live-search-uses-incremental-ranges.md).
  Local implementation is default off: immediate intake, one-minute cadence and
  overlap through fifteen minutes, one whole-period catch-up at eighteen, and
  a twenty-minute request deadline. Natural/operator purpose and enabled/disabled
  policy are durable; old v1/replays cannot upgrade. Existing processing and public
  contracts remain. Fast gates, focused race tests, real browser/v1 API prefix
  replay and scoped PostgreSQL regressions pass. The
  [worker-only rollout](./operations/twitter-live-rollout-2026-11-26.md) deployed
  `18ff63a3` and enabled new natural operations without a migration. All eight
  current readers recovered; Álvaro Rodríguez's first v2 operation completed
  its initial range in one request and produced a verified public clip.
  The [completed-cohort review](./operations/twitter-window-value-2026-11-27.md)
  reconciles fourteen surviving operations: overlap first found 38 accepted
  sightings; final catch-up found three older and twelve newly created accepted
  sightings. Even 45-second overlap excludes Olaitan's current primary exact
  variant in retained pages. The older full-period revisit has lower observed
  yield; compare recent-tail intake and explicit unfinished-range repair next.
  Two busy operations retain capped/unresolved ranges. Exhaustive recall and
  realized savings remain unproven; no policy change is approved by this review.
  The user requested a broader [acquisition-policy rethink](./design/proposals/twitter-live-windows.md#november-27-reopen-the-acquisition-policy-not-only-overlap-constants),
  comparing front-loaded/batched discovery and delayed publication ranges,
  query breadth and conditional fixture sharing—not only trimming catch-up.
  Preserve early clips and later improvements; evaluate paid returned volume,
  recall evidence and discovery latency before selecting new settings.
  The [November 28 follow-up](./operations/twitter-window-value-2026-11-27.md#november-28-newer-cohort-and-cadence-comparison)
  compares early minute-spaced collection then two-minute ranges. The newer
  124-operation cohort has 114 accepted first discoveries in final catch-up
  and 26 variants with no other accepted source. Separate cadence from removing
  old-period recovery; no lossless-saving claim or new policy is approved.
  Larger ranges increase cap pressure; targeted repair needs explicit capped
  cursor retention and final-tail termination behavior before implementation.
  The user then proposed `0,1,2,4,6,9,12,16,20`, keeping a final full-period
  catch-up, and requested [configurable-cadence planning](./design/proposals/twitter-live-cadence.md)
  initially **without implementation**, then approved the local slice. It now
  accepts `TWITTERAPI_IO_LIVE_SEARCH_MINUTES` with an empty default; new scheduled
  operations own their offsets, while old policy/query/cursor recovery stays
  pinned and retries remain independent of search gaps. This narrower slice
  does not require targeted-repair revival. The
  [decision](./decisions/2026-11-28-live-search-pins-minute-schedules.md) records
  the [support-only rollout](./operations/twitter-cadence-support-rollout-2026-11-29.md)
  as `e2ff7779`, with schema, dotenv and protected services unchanged. The CSV
  was separately activated as `0,1,2,4,6,9,12,16,20` on the same image at
  17:23:39 UTC November 29. The seven existing discoveries retained their saved
  policies; natural timing, cost and clip-coverage acceptance remain pending.
  Include [pre-download media metadata](./design/proposals/live-media-discovery.md#november-27-pre-download-provider-metadata):
  current decoding drops richer fields, known-duration checks depend on dimensions,
  and the legacy resolver can mix metadata/variants across attachments. Validate
  optional per-item fields before new filtering; metadata cannot replace file
  identity, clock validation or measured quality. No runtime change is approved.
- **Plan:** the focused [live-media design](./design/proposals/live-media-discovery.md)
  separates paid live-window acquisition, exact-input OCR observation reuse,
  source support and public eligibility. It owns the current design detail;
  this register owns delivery status. Preserve sixty-second confirmation and
  the existing pipeline rather than implementing a new source migration.
- **Accepted reuse constraint:** [exact media identity](./decisions/2026-11-24-ocr-reuse-requires-exact-media.md)
  plus matching sampled inputs and effective model contract. Never reuse on a
  dHash edge or sampled-frame coincidence between distinct media. Event clock
  verdicts remain independent; MD5/fingerprint and selection behavior do not change.
- **Evidence:** the first natural API goal used 44 provider requests,
  880 parsed observations including 183 repeats and forty validations. At the
  21:53 UTC November 24 inspection, workers completed 92 successful calls over
  ten minutes with no model-call failures; Control had two occupied 12B slots
  and two waiters. Code permits repeated inference for later exact copies of
  rejected media and repeats event-independent extraction across events.
  The completed baseline below measures repeated work; actual cache-hit and
  GPU-time savings remain unmeasured.
- **Visibility concern:** current popularity includes direct dHash support, not
  exact-MD5 frequency alone. At 21:59 UTC, two unverified true singletons were
  visible for Lucas Da Cunha's 29′ goal because no support-three clip existed
  in that event. Forty-eight cohort singletons were hidden. This confirms the
  policy distinction, not a proven filter defect. Review exact/media identity,
  source types, direct support and the public projection before selecting a new
  minimum. No blanket minimum-two rule or clip deletion is approved.
- **Measured follow-up:** the [completed-history baseline](./operations/live-media-baseline-2026-11-24.md)
  covers 21 completed natural events and seven detailed histories: 525 vision
  completions for 314 raw files, including 31 same-event repeats after rejection.
  The sample had 6,309 repeated video observations within events; queue median
  was 657.352 s. These are measured duplication/delay, not guaranteed savings.
  An exact-media minimum of two would remove all clips from three cohort events.
- **Paging diagnosis:** the [seen-stop follow-up](./operations/live-media-baseline-2026-11-24.md#why-the-seen-tweet-shortcut-did-not-stop-repeated-paging)
  finds Mbappé 64′ reached no floor across 150 pages; 108 pages had three known
  IDs but could not use the shortcut. Relaxing the guard in saved pages omits
  known candidates and accepted duplicate evidence. Keep this as an explicit
  live-acquisition fix, not permission to remove the guard or raise page caps.
- **Implemented slice:** [durable exact-media observations](./vision-observations.md)
  share complete model responses, not event verdicts. A pinned policy, fenced
  generation/attempt budget, pending candidate binding and versioned workflow
  recovery preserve ownership. Legacy/default-off paths and evidence v1 remain;
  evidence v2 retains original inference provenance. No query, support,
  popularity, visibility, dHash, prompt or model-setting changes are included.
- **Resumed processing priority (November 29):** the user selected completing
  exact-media OCR reuse after cadence activation. The existing implementation
  was already implemented default off. The user then explicitly selected the
  [fixed-12B/manual-epoch policy](./decisions/2026-11-29-ocr-reuse-assumes-fixed-12b.md)
  and backlogged automatic Control revision tracking. Both workers' loaded
  model and sampled successful responses are `gemma-4-12b`, not 31B. Preserve
  exact media/images/contracts and independent event verdicts. The separately approved
  [cache migration](./vision-observations.md#november-29-production-migration)
  and [compatible release](./vision-observations.md#november-29-compatible-apiworker-deployment)
  and [worker activation](./vision-observations.md#november-29-production-enablement)
  are complete. Only the release identities and two approved OCR settings changed;
  protected services and all other settings stayed unchanged.
- **Isolated acceptance:** one real 12B call produced a verified Gueye result;
  the exact copy reused it, and another event's 70-minute expectation rejected
  those same observations. One shared attempt served three evaluations; no
  production writes or paid searches ran. See the
  [recorded result](./vision-observations.md#november-25-isolated-public-gateway-acceptance).
- **Historical priority (November 25):** the user deferred Control work to focus
  on paid Twitter acquisition. The [fresh review](./operations/twitter-acquisition-cost-2026-11-25.md)
  found 2,411 repeats among 2,998 returned observations for Adeyemi 55′;
  161 reservations completed fifteen usable scans. The approved
  [timestamp-stop experiment](./operations/twitter-acquisition-cost-2026-11-25.md#timestamp-stop-experiment)
  reduces 796 saved pages to 698 but omits 49 Mbappé candidate posts, including
  eighteen accepted duplicates; Adeyemi saves only one page because a later
  upstream failure revokes the shortcut. This is not a proven lossless fix.
  The [API-native collection proposal](./design/proposals/twitter-live-windows.md)
  now maps frozen windows, head/unfinished-work ownership, finite budgets,
  compatibility and tests. The later November 26 decision selects its initial
  settings; live-provider acceptance remains limited.
  [Fifteen minutes is a minimum](./decisions/2026-11-25-live-search-has-minimum-duration.md),
  not a cutoff or required call count, with only a small late-check allowance.
  The selected implementation preserves v1/operator behavior and existing storage
  fencing, with one whole-period late catch-up replacing the earlier recent-only
  proposal. It is deployed for new natural events; code defaults remain off. Existing
  saved cases reject a blind three-known stop as lossless. An OCR-only release
  would not reduce paid retrieval. The separately approved
  [near-live comparison](./operations/twitter-acquisition-cost-2026-11-25.md#terminal-result)
  completed nine successful calls and exhausted every chain, but missed a known
  interior ID and lost another on the delayed repeat. Both stored outcomes are
  rejected. A separately approved single batch-details lookup returned neither
  ID despite HTTP 200/provider success; this does not establish deletion or
  explain the earlier omissions. No source-policy change or production deployment
  ran, and both bounded tests have stopped.
- **Deferred automatic revision tracking:** the
  [Control-owned revision contract](./design/audits/control-ocr-observation-revision-handoff-2026-11-25.md)
  and its FF consumer integration remain unimplemented. The manual epoch cannot
  detect an unchanged-model-name backend transition. The user accepts that limit
  for the fixed-12B release; automatic discovery, request fencing and transition
  tests are not its prerequisites. Revisit before allowing independent runtime
  changes with automatic invalidation. Production migration is complete;
  compatible API/worker release and fixed-model enablement are complete. Live
  elapsed timing, bounded-query acceptance and stricter singleton policy remain
  separate switches. No new paid acceptance is included. Weighted graph
  quality, query aliases, fixture lifecycle and historical repair remain separate.

### FF-112 — historical replay can exhaust pages before reaching the event window

- **Status:** `confirmed`, P2; deferred while FF-114 prioritizes live media.
  No runtime fix or query-policy change approved.
- **Evidence:** the approved
  [Szoboszlai backfill](./operations/liverpool-united-backfill-2026-11-24.md)
  started November 24 for November 22's event
  `8535ddcb-e49c-4376-8bd8-ce1ad2d5afbe`. Six successful scans consumed sixty
  requests, each reaching the ten-page cap before the old event window. All
  five promoted tweets were newer posts; sampled media proves four unrelated
  clips. Existing FF-003 permits clock-unverified material without exact-event
  semantic proof. This is not an upstream 503 or OCR-capacity failure.
- **Cause:** ordinary `fresh-search` starts at current Latest with the original
  lower timestamp boundary, no historical upper boundary and unchanged broad
  query. `AcknowledgeTwitterAPIPage` counts a capped scan as usable but only
  enables the seen-ID shortcut after trustworthy floor coverage. Repeating
  capped scans can reread paid pages without ever reaching the desired date.
- **Filter acceptance:** the approved November 24
  [fixed-window comparison](./operations/twitter-fixed-window-comparison-2026-11-24.md)
  recovered all 21 fresh known in-window tweets and both historical Milan IDs,
  including the prior interior absence. It excluded all 19 known outside-window
  controls. Seven searches returned HTTP 200 and both filtered chains ended
  with explicit no-continuation. This supports both operators for a bounded
  historical design; it does not prove exhaustive recall or change live queries.
- **Next:** design a source-pinned, bounded historical window/coverage contract
  using the accepted sample before changing queries. Retain account/request/credit
  bounds and idempotency;
  distinguish capped coverage from actual historical exhaustion. Do not raise
  page limits or launch more old-event replays to mask the failure. FF-003's
  semantic gate remains a separate issue; new near-live recall is not disproved
  by this historical test. The separately approved cancellation completed at
  17:20:20 UTC after 81 requests/eight scans/one unavailable request, with zero
  pending candidates or in-flight request. A later separately approved cleanup
  completed at 17:27:17 UTC: four visually confirmed wrong shares are policy-
  removed, their endpoints return 410, and the exact cancelled checklist is
  closed as `canceled`. The fifth unconfirmed clip and all retained media/audit
  evidence remain unchanged; REST and one targeted event-update broker receipt
  pass. This repairs the trial's public output, not the historical query or
  semantic-admission policy. Further replays/repair need separate approval.

### FF-106 — add ESPN video candidates with durable source provenance

- **Status:** `closed`; production `39e94571` is enabled for US/desktop and
  [natural processing/publication](./operations/video-coverage-2026-11-22.md)
  passed for nine ESPN clips. Code default remains off; browser receipt was
  not inspected by that producer-side acceptance.
- **Scope:** optional ESPN discovery feeds the existing processing pipeline.
  Stable references survive PostgreSQL/Temporal recovery; independent source
  progress cannot block other intake or count repeated polls as popularity.
- **Evidence:** pinned-summary/policy/CDN tests, native occurrence/play and cache
  tests, joined-producer X-outage regressions, real PostgreSQL migration/removal/
  replay-scope tests. Existing nil-reference X commands remain compatible.
- **Authority:** [media ledger](./media-discovery.md) and
  [decision](./decisions/2026-11-21-media-candidates-have-source-provenance.md).
- **Release:** the [production rollout](./operations/espn-media-rollout-2026-11-22.md)
  passed; inventory gaps and late publication are separate from this adapter.
  The [live acceptance](./operations/espn-media-acceptance-2026-11-22.md)
  records positive MP4 evidence and the Valiente 53′/55′ routing distinction.
  Reddit and replacement-X access/implementation are separate follow-ups, not
  delivered adapters. A strict wall-clock discovery policy is also undecided.

### FF-107 — Reddit media requires an accepted fresh-post feed

- **Status:** `blocked` on feed access, not on the processing pipeline.
- **Evidence:** [November 22 research](./design/audits/reddit-media-access-2026-11-22.md)
  records a bounded direct listing GET returning 403, a reported third-party
  Reddit outage, and successful Streamable metadata only. No fresh feed, account
  or authenticated provider was accepted.
- **Next:** acquire an approved working feed, validate pagination/crosspost/
  removal/native-video samples, then implement one shared durable feed with
  host-specific resolution into the same candidate pipeline. No per-event
  subreddit polling, proxy/account workaround or paid signup is authorized.

### FF-108 — ESPN clips can arrive after event discovery completes

- **Status:** `confirmed`, P2. Yamal's 23′ missed-penalty clip was published
  65 minutes after his discovery workflow completed. Native match/play binding
  and US/desktop eligibility are verified in the
  [coverage review](./operations/video-coverage-2026-11-22.md#confirmed-late-publication-miss).
- **Next:** separately approve the exact existing replay, then design a bounded
  fixture-shared late sweep. Do not extend every X/ESPN event search to hours or
  claim that an absent source inventory can be recovered.
  The [acquisition review](./design/proposals/source-acquisition-refresh.md)
  separates source-bound late intake from broad fresh-search replay and live X
  collection policy; it does not approve a sweep or numerical cadence.

### FF-109 — restore broad video discovery after X search suspension

- **December 26 — [attributed media](./testing.md#ff-109-attributed-media), local only.**
  Verify file yield and repeated transfers after the FF-089 release. No
  changes to search cadence, account limits or the paid route.
- **December 26 — [natural discovery confirmed](./testing.md#ff-109-natural-firefox-baseline).**
  Five of ten goals surfaced clips. Search worked; the metadata path did
  not. Follow FF-089 for file resolution and post-release validation.
- **December 24 — [Firefox enabled on both workers](./deployment.md#compose-files).**
  Both workers, API and both browser images match. Fresh login, capture,
  static verification and backup passed. The login terminal was removed
  without deleting either volume. ESPN stays on and paid search stays off.
  [Natural search and delivery](./operations.md#first-natural-firefox-discovery)
  were unproven at activation.

- **December 24 — [repeated browser checks](./testing.md#ff-109-repeated-browser-checks)
  passed in dev.** Fifteen offline scans released each search page. Three
  live scans in one browser peaked at 1,137 MiB with no duplicate candidates
  or OOM. Review the [rollout gates](./design/proposals/discovery-route-and-browser-ownership.md#acceptance-and-rollout)
  before activation. Check full-duration memory, player retry volume and
  new candidate coverage on a natural goal; the live control had no new
  posts on the second and third scans.

- **December 23 Eastern — [integrated dev control passed](./testing.md#ff-109-playback-suppression-acceptance),
  not deployed.** After the [browser OOM](./testing.md#ff-109-integrated-dev-acceptance)
  and [offline memory profile](./testing.md#ff-109-offline-browser-memory-profile),
  search-only playback suppression kept the control at 1,095 MiB peak
  under the unchanged 2 GiB limit. Both eligible public files passed the
  cookieless worker probe.

- **December 23 — [root attachment integration](./decisions/2026-12-23-firefox-root-attachments.md)
  implemented and [tested offline](./testing.md#ff-109-integrated-attachment-regressions);
  not deployed.** The worker contract stays unchanged. The live experiments
  used disposable builds; FF-089 coverage remains open.

- **December 23 — [broadcast transfer control](./testing.md#ff-109-broadcast-transfer-control):**
  14 matched references, 13 prefilter rejections, one transfer and one
  hard-filter pass. Dev experiment only. Keep the downloader
  cookieless and verify coverage separately on live-event candidates.

- **December 23 — [isolated worker handoff](./testing.md#ff-109-cookieless-worker-handoff):**
  both fresh references reached the worker but failed the aspect prefilter.

- **December 23 — [disposable Firefox check](./testing.md#ff-109-firefox-attachment-check):**
  five of ten video candidates had eligible public MP4 shapes in the
  corresponding search results, none in the player elements.
  Require exact root identity and reject ambiguous or conflicting ownership.
  Keep passive search accounting body-free. No production switch.

- **December 23 — [two dev searches](./testing.md#ff-109-dev-search-acceptance)
  passed; media acceptance blocked (FF-089).** Neither scan yielded direct
  files. The diagnostic scan found 11 browser-local handles, seven on
  unambiguous root players. Validate a supported source of downloadable
  renditions before rollout. Do not relax attachment identity checks or
  supply browser credentials to the downloader.

- **December 23 — [quota safeguards](./decisions/2026-12-23-respect-search-and-media-limits.md)
  tested offline, not deployed.** An explicit zero on a successful timeline
  response stops peers. FF-089 joined transfers share the final CDN 429
  outcome. The browser no longer alters automation identity or randomizes
  scroll timing. None of these changes enables a source.

- **December 23 — [X-off transition](./deployment.md#ff-109-stop-new-x-requests-without-starting-firefox)
  active on both workers at `200cbadc`.** Verify the next natural discovery
  uses ESPN without X requests. From December 19 06:00 UTC to the December 23
  09:26 UTC check, all 209 natural operations recorded X source failure and
  zero returned items. Both workers logged HTTP 410. ESPN supplied 86
  candidates and 31 promotions in that interval. Inter–Lazio's three
  operations each recorded 15 ESPN polls with an available, bound final
  response and no clips. Do not use the old dev
  `trigger_discovery` smoke script to check explicit routing: it inserts
  a checklist without enrollment. Use the route tests until it is retired
  or updated; never auto-enroll ambiguous historical rows.

- **December 23 — [session-only maintenance](./decisions/2026-12-23-session-only-maintenance.md)
  deployed in `200cbadc`, inactive with X disabled.** Scheduled verification no longer
  tests the search feed. Dev operator capture reached ready on persistent
  storage. Session readiness alone does not prove search access.

- **December 22 — [fleet capacity](./decisions/2026-12-22-firefox-capacity.md)
  deployed on workers only; no browser rollout.** Shared admission and memory checks now
  cover both cases below. Verify all provisioning callers use the same
  database, network and limits before activation.

- **December 22 — initial offline runtime checks.**
  The [isolated browser check](./testing.md#ff-109-offline-runtime-check)
  verified the two browser roles and closed-account behavior. With one
  test slot, both stopped-owner resumption and two
  concurrent workers reached two running instances in synthetic tests.
  No real session, source enablement or production deployment.

- **December 22 — [route selection](./decisions/2026-12-22-discovery-route.md)
  X disabled December 23.** Explicit X-off keeps ESPN and candidate
  recovery. Firefox retains the local FF-091 floor and guarded seen-stop;
  neither API query ranges nor its cadence transfer. [Browser lifecycle](./decisions/2026-12-22-browser-search-ownership.md)
  is operation-scoped in source. [Shared refusal handling and session ownership](./decisions/2026-12-22-browser-account-stop.md)
  are now implemented offline. Before activation: confirm permission, provision
  and verify the shared stop across both environments and maintenance, capacity,
  image compatibility and the [staged rollout gates](./design/proposals/discovery-route-and-browser-ownership.md#acceptance-and-rollout).

- **December 21 — browser review, no enablement.** Leave the alternate API
  trial on hold. Manual login and fresh visible posts do not establish usable
  media delivery or permission for automation. See the [offline results and
  routing risks](./twitter-service.md#browser-readiness-review).
  Prioritize an explicit X-off selection for new work, excluding browser
  provisioning and maintenance while preserving ESPN and recorded workflows.
  Remove ambiguous cross-session transport retries and stop shared-account
  traffic on restrictions before considering any authorized browser trial.

- **December 19 — blocked, P1.** TwitterAPI.io returned HTTP 410 across
  search, lookup and account endpoints. The first 80 affected natural
  operations returned no X candidates. ESPN remained independent. The
  [vendor binding and SocialData adapter](./twitter-api.md#vendor-selection)
  passed offline decoder and provider isolation checks; shipped December 23 but not selected.
  December 19's six-call live trial failed: one empty page, five HTTP 500s.
  If revisited: compare plain Latest against the video filter and Unix bounds, then
  verify paging, terminal cursor, media and charges before any switch.

- **Natural acceptance:** Deniz Gül's 77′ goal completed on November 24 with
  [44 provider requests, 666 unique candidates and five public clips](./operations/first-natural-api-goal-2026-11-24.md).
  There were no unavailable API requests or failed/timed-out activities; all
  candidate/checklist work drained. ESPN supplied no clip. First placement was
  81.457 seconds after detection, including deliberate confirmation. This is one
  ordinary-event success, not sustained multi-event reliability, invoiced spend,
  exact-event proof for unverified clips or independently observed React receipt.
- **December 19 Firefox audit (source only):** The same account is intentional;
  [dev session isolation](./decisions/2026-12-19-isolate-dev-browser-sessions.md)
  prevents cross-environment writes. Terminal failures now reach the supervisor.
  [Private dev login and dispatch checks](./decisions/2026-12-19-verify-browser-dispatch.md)
  passed offline checks. No account migrated or source enabled. Before any
  authorized trial, verify fresh dev mounts and address the metadata failure
  in FF-089. Production display access still needs separate review. Keep the
  retired session out of tests and deployments.
- **Paid pacing follow-up:** verified purchase and approved
  [worker-only rollout](./operations/twitterapi-paid-pacing-rollout-2026-11-24.md)
  completed at 18:04:24 UTC with worker `de256d0d`. The later
  [stage release](./operations/espn-stage-label-rollout-2026-11-24.md) moves
  workers to `44a17fde` and retains that fix; API remains `942f2a21`.
  The shared production interval is 100 ms (roughly ten requests/second), with
  one-/two-second failure backoff independent of throughput. Native reader
  recovery passes; new natural multi-event throughput/reliability acceptance
  remains. Queries, budgets and semantic gates are unchanged; FF-112/FF-003
  remain open. Stage acquisition shipped separately at 18:18:32 UTC.
- **November deployment:** replacement integration was deployed in production
  API/workers at `942f2a21`, enabled for new events on both workers. Both loaded
  the retained key, and the approved source-pinned Bouanga trial completed with a public
  clock-verified clip and no pending candidates. The user
  initially tried TwitterAPI.io and supplied a private trial credential;
  the user approved TwitterAPI.io for the first controlled trial on November 23,
  without production enablement. SocialData remains an alternative. Account
  authentication passed on retry, reporting bonus credits. Three representative
  queries and two simple controls (with and without the video filter) returned
  HTTP 503 with explicit non-charge responses. A sixth search using the vendor's
  exact homepage example returned twenty tweets and a cursor. A separately
  approved batch obtained forty distinct videos across two default-mode curl
  pages. Initial explicit Latest/Top probes returned 503; a later approved
  three-call run produced 503, then twenty correctly ordered explicit Latest
  tweets on an identical retry, then 503 on the cursor page. Latest exists;
  reliable cursor recovery remained unverified at that point. One selected clip
  resolved but its CDN returned explicit geographic denial. The subsequent
  [implementation acceptance](./operations/twitterapi-acceptance-2026-11-22.md)
  recovered an explicit-Latest cursor after 503 and downloaded/probed three
  discovered MP4s; all three correctly failed the portrait filter. Three of six
  calls still returned 503. Today's
  [coverage review](./operations/video-coverage-2026-11-22.md) distinguishes
  working ESPN processing from empty inventories across most other leagues.
- **Next:** the user requested online investigation before provider contact. The
  [support/research record](./operations/twitterapi-search-support-2026-11-22.md)
  confirms our format against the published SDK and now retains the approved
  retry's explicit Latest success. The [API ledger](./twitter-api.md)
  records shared account admission, finite request/cadence/retry bounds,
  durable paid-page receipts and owner-fenced recovery into the unchanged
  candidate pipeline. Fast gates, builds and affected offline/real-PG/workflow
  race tests passed. The full run exposed one historical migration-fixture
  ledger-gap assumption; its correction passed a targeted real-PG rerun, with
  unaffected results reused as recorded in the acceptance report. The fresh
  November 23 [full test/build run](./operations/twitterapi-release-preparation-2026-11-23.md#fresh-local-validation)
  now passes across all modules, including the corrected migration fixture.
  Keep support on
  hold. The separately approved six-search/three-download live allowance is now
  spent; its basic access gates passed, not sustained reliability or promotion.
  Next: keep the existing unbounded query, use the deployed
  source-pinned replay control described in the [trial preparation](./operations/twitterapi-release-preparation-2026-11-23.md),
  review the completed [Bouanga trial](./operations/twitterapi-release-preparation-2026-11-23.md#final-acceptance)
  and monitor ordinary events following the separately approved new-event
  enablement at 16:29:11 UTC. The trial finished fifteen usable
  scans with 25 requests, one recovered 503 and stable support seven on its
  public verified clip. No new query policy or purchase is approved.
  The user chose to retain the current key after rotation was explained as a
  precaution; private credential storage and the Bouanga dry run are recorded
  in the same preparation report. The separately approved gate migration
  and compatible API/worker rollout completed on November 24; static Twitter,
  VNC and then-loaded production configuration were preserved. No purchase,
  signup or further paid probe is authorized by this implementation.
- **Acceptance:** repeated IDs cannot add support, provider failures cannot
  become empty searches, pagination/rate/spend are bounded, and at least one
  real discovered candidate must resolve/download through the retained path.
  The later [SocialData trial](./operations/socialdata-acceptance-2026-11-22.md)
  used the newly supplied key: four successful pages, two upstream 500s, eighty
  distinct native-video posts and two downloads, including one metadata pass.
  It is not an implemented application adapter or a proven reliability winner.
  FF-110 is fixed/tested and deployed, with API discovery enabled for new events.
  The
  approved
  [paired follow-up](./operations/twitter-provider-comparison-2026-11-22.md)
  used six search calls each: TwitterAPI.io succeeded six times, SocialData four
  with two recovered upstream errors. One TwitterAPI.io page was unordered;
  existing chronology guards remain required. Its immediate balance read still
  reports zero purchased credits; SocialData's trial grant/balance is unverified.
  No purchase or production change occurred. The comparison allowance is spent;
  sustained reliability and natural publication remain unproven.
- **Query-time comparison:** a separately approved
  [eight-call-per-vendor run](./operations/twitter-time-filter-comparison-2026-11-22.md)
  returned 5/8 TwitterAPI.io and 4/8 SocialData successes. Both accepted the
  documented `since_time:` operator. One known Milan native-video ID was absent
  inside both filtered pages' returned clock range; unvisited continuations
  prevent declaring permanent suppression or complete recall. No query-policy
  change is cleared. That allowance is spent. The user subsequently approved
  TwitterAPI.io for the first controlled trial, then separately approved and
  applied new-event enablement on November 24. Query-time filtering stays unchanged.

### FF-110 — failed API continuations can starve fresh searches

- **Status:** `validating`, P1; fixed, tested and deployed at `942f2a21`, with API
  discovery enabled for new events. This flaw was found before production enablement.
- **Cause:** the new page producer retains a continuation across failed retry
  bursts and normal-cadence yields. Every later request retries that cursor,
  so newer first-page posts cannot be discovered until it works or the total
  request/unavailable/deadline budget stops the source. Already-owned candidates
  still process, and ESPN remains independent. The old browser path starts a
  fresh Latest search on each outer retry.
- **Local fix:** one shared pure transition retains pagination within the burst,
  then abandons only the incomplete scan and resumes fresh Latest at normal
  cadence. Candidates, committed receipts, fixed floor, cumulative budgets,
  ownership fences and deadline survive. No request refunds or usable-scan
  increments occur. Fresh scans may reread billable results; no extra cursor
  queue or schema is added. See the
  [decision](./decisions/2026-11-22-failed-api-pages-yield-to-fresh-searches.md).
- **Validation:** pure/activity and real disposable-PG race regressions pass for
  normal failures, same-owner uncertain sends and replacement-run recovery.
  Workflow race coverage proves fresh-head discovery, one-time old candidate
  ownership, cadence timers, cancellation and finite unavailable-budget stops.
- **Next:** the gate migration and compatible worker/operator release are
  deployed, and both workers loaded the key. Review the approved Bouanga trial,
  which completed with one recovered 503 and public placement. Exhausted-burst
  recovery and sustained multi-event behavior remain unproved live; keep those
  distinct from the offline regression evidence and FF-109 enablement decision.

### FF-111 — replay retries mistake search progress for operation identity

- **Status:** `validating`, P2; fixed, tested and deployed at `942f2a21`. The
  existing browser replay path is affected; production incidence was not measured.
- **Cause:** `validateStoredReplayMetadata` requires `attempts_completed = 0`
  for search modes. Normal browser/API progress increments that same mutable
  field. Retrying an identical operation after a usable scan therefore fails
  identity validation instead of resuming or returning its completed result.
- **Local fix:** shared metadata validation compares immutable operation/mode/
  selector/source identity separately from nonnegative mutable progress. Real-PG
  regressions preserve partial API receipts, counters, candidate outcomes and
  ESPN progress across retries and completion; changed-source/mode requests fail.
  Source-less legacy and candidate-only operations stay compatible. See the
  [decision](./decisions/2026-11-23-replays-pin-search-source.md).
- **Next:** the compatible operator/worker release and credential are loaded;
  partial and completed same-operation dry runs passed against advanced trial
  progress without resetting state. A deliberate live prepare/restart recovery
  was not exercised. See the
  [trial preparation](./operations/twitterapi-release-preparation-2026-11-23.md).

### AUD-PROVIDER-ESPN — migrate the primary football provider

**December 26 — [two reviewed VAR corrections](./design/audits/espn-terminal-holds-2026-12-24.md#two-score-corrections-december-26).**
Applied in production; scores and event projections verified. Rennes retired
naturally. Resolve Brentford's separate archive assist discrepancy. The
[pending-goal withdrawal fix](./decisions/2026-12-26-pending-goal-withdrawals.md)
shipped on both workers in `d4630770`. Verify a natural explicit withdrawal
before discovery. Omission alone still cannot explain a pending-goal rollback.

**December 24 — [twelve final fixtures still active](./design/audits/espn-terminal-holds-2026-12-24.md).**
Augsburg and Reus retired naturally. Review two confirmed score corrections
separately from archive-only goal subtype changes and unsupported play types.
Distinguish explicit deletions from missing records; do not force retirement.

**December 23 — [archive recovery](./decisions/2026-12-23-archive-final-recovery.md)
deployed in `7b3c8af5`, validating.** A read-only comparison with
fresh ESPN site/Core responses matched all nine stored incidents across
Augsburg and Reus, including the own goal and dismissal. The three Reus
plays retained relative order despite archive positions 2/13/15 vs live
2/11/13. Disposable PostgreSQL tests covered the grace and retirement gates.
After the [API-first rollout](./deployment.md#compose-files), Reus advanced
to FT 1–2 on its first natural retry at 10:14 UTC. The three event IDs,
three workflows, seven shares and December 16 public activity time were
unchanged. No active nonterminal fixtures remained. No manual edits or replays.

**December 21 — [terminal revalidation](./decisions/2026-12-21-espn-terminal-revalidation.md)
deployed December 23 in `200cbadc`, validating.** Source trust recovered (generation 2), and
ordinary finals retired both with and without clips. The production snapshot
still had 82 active finals older than two hours (78 protocol, four catch-up
timeouts). None had pending downstream work; 57 had active shares. Two public
summary/Core comparisons matched all nine stored goals, including players,
assists, clocks, order and score progression. This is not a count of eligible
fixtures. After the worker release, verify natural expiry
of retry holds, completion without event/media churn, and the remaining
disagreements. Nonterminal stalls remain separate.

**December 23, 09:55 UTC — two separate retirement problems.** Three of 82
finals retired after rollout. No active fixture had pending downstream work.
The remaining finals had not all retried yet. Do not force completion or
replay media to repair either case.

- **Augsburg–Paderborn** (`401884696`, FT 3–2): expired Fastcast topic,
  then a rejected HTTP document. Core labels own goal `56598139` as
  `scorer` and dismissal `56600536` as `carded`. The live decoder expects
  `own-goal` and `red-carded`. At the archive join only, verify type,
  play, team and athlete identity before mapping roles. Athlete `366370`
  also changed display spelling; strict metadata equality independently
  blocked retirement before the local change.
- **Reus–Real Sociedad** (`401938082`, December 16): still 2H 90+5,
  neither terminal timestamp set. The expired topic returns protocol 404
  about once a minute. [ESPN's summary](https://site.api.espn.com/apis/site/v2/sports/soccer/esp.copa_del_rey/summary?event=401938082)
  reports FT 1–2 and the same three goal IDs. The prior terminal-only
  fallback could not establish a first final.

**December 17 — production incident, deployed in `4f0b97ff`.** Source
`positive_only` since December 16 19:33 UTC; 79 terminal fixtures remained
active and one stayed at 90+5. [Recovery and reader parking](./decisions/2026-12-17-espn-recovery-uses-live-evidence.md)
break the whole-coverage dependency without bypassing fixture permissions.
Both workers passed health and queue checks. All 66 unavailable readers
(62 protocol, four catch-up timeouts) acquired durable one-hour retry holds;
14 ready readers recorded document times. Parking did not retire fixtures.
Source remained `positive_only` at generation 1 at that inspection.
Separately reconcile expired finals against authoritative match history;
do not mass-complete by age, force trust or replay media on a stale event.
Review Reus–Real Sociedad (1650296, stuck clock), Atalanta–Mjällby
(1650308, withdrawn 76′), Panathinaikos–Brighton (1650305, inconsistent
final inventory), and Real Ávila–Real Madrid (1650313, actor/penalty
correction with partial inventory). Recheck before any approved repair.

November 22 [read-only acceptance](./operations/espn-media-acceptance-2026-11-22.md#separate-lifecycle-finding)
found three terminal fixtures still active while readers repeat
`catch_up_timeout`. Retirement/recovery remains an unresolved runtime symptom,
separate from the suspended account's failed video searches. No fixture was
manually completed or reader reset during that inspection.

The November 24 [API enablement check](./operations/twitterapi-release-preparation-2026-11-23.md#production-api-enablement--november-24)
also mapped protocol-404/transport warnings to ten November 21–22 matches still
`active` despite `ft`. That rollout changed only Twitter source configuration;
it did not repair native reader retirement or establish its root cause.

The November 27 match-day inspection at approximately **19:00 UTC** found twenty
older terminal fixtures still `active`, with accepted final timestamps from
November 21–26. In the **17:00–18:57:30 UTC** worker-log window, their readers
generated 1,844 warnings, mainly protocol 404 and catch-up timeouts; the two
current Turkish readers were fresh and outside that warning set. Duplicate
feed-start warnings were `AlreadyStarted`, not failed event discoveries. This
remains a retirement/recovery follow-up, not evidence of a new outage in today's
video pipeline. No fixture state or reader was manually changed.

- **Status:** `validating` — ESPN selected; pure observations, native decoder and
  bounded reader implemented/tested offline November 6; source-storage foundation
  added locally November 7; atomic native incident reconciliation added locally
  November 15. The local opt-in owner now connects acquisition, confirmation
  and existing pipeline effects. Native status/results and guarded terminal
  lifecycle added locally November 16; native semantic health and legacy-writer
  isolation are now local as well. Default-off native ingestion, durable
  membership, reviewed onboarding and fast/slow tracking are implemented.
  Source-exclusive composition is deployed at `cc977031` with startup gates
  passed; initial ingestion succeeded and native schedules were enabled at
  19:19 UTC. Natural reader/event/video/completion validation remains.
- **Decision:** [ESPN becomes the primary provider](./decisions/2026-11-05-espn-becomes-primary-football-provider.md).
  Remove API-Football after a controlled cutover, not a permanent dual-provider
  platform. The known Turkish assist and Turkish Cup coverage loss is accepted.
- **Plan:** [Native ESPN integration and migration](./design/proposals/espn-primary-provider.md).
  Preserve public identities and media; replace provider-shaped inputs and
  heuristic ESPN event matching with source-native identity and explicit
  application generations.
- **Post-cutover design:** [Source acquisition](./design/proposals/source-acquisition-refresh.md)
  maps current metadata ownership, discovery/refresh horizons and source-specific
  media coverage/cost policy. The user requested this focused design pass; it
  does not approve new cadences, query operators or production mutations.
- **Runtime recommendation:** [Owned feed and cutover plan](./design/proposals/espn-native-runtime.md)
  records the November 6 HTTP findings, per-fixture reader/queue ownership,
  replay-end readiness, typed identity storage, stale receipt-effect fencing and
  the missed Monday, November 9 target. The accepted
  [continuous-evidence decision](./decisions/2026-11-15-native-incidents-use-continuous-evidence.md)
  retains the deliberate minute without translating packets into votes.
- **Evidence:** [Independent discovery](./design/audits/espn-independent-discovery-2026-11-05.md)
  supports tracked-team lookup across competitions and retains kickoff and
  national-team orientation disagreements for migration tests. The
  [bounded comparison](./history/espn-cdn-continuation-2026-11-04.md) ended at its
  November 10 05:00 UTC deadline; it is not a running live trial.
- **Implemented slice:** [Pure football observations](./football-observations.md)
  validate source ownership/availability and compare lifecycle, attribution and
  semantic changes. The pure native rich-document decoder preserves explicit
  lifecycle, roles, credited sides, source order/score context and added-time
  periods. Missing clocks do not block searching. These pure packages do not
  change the current matcher or start application workflows.
- **Reader slice:** [Native acquisition](./espn.md) now supplies explicit replay/
  catch-up readiness, bounded recovery, HTTP/protocol failures and instruments.
  Local HTTP/WebSocket/race regressions do not grant durable ownership or replace
  live-source/canonical acceptance. Production and the campaign are unchanged.
- **Storage slice:** [Match/play identity and reader fences](./football-source-storage.md)
  preserve canonical identities, add native-generation constraints and latest-only
  normalized evidence under durable CAS/lease/ordinal checks. The default-off
  owner now calls this boundary. The legacy mutation repository rejects native-origin or ESPN-owned
  fixtures before writes/cached effects. Direct legacy writer/health boundaries
  now share that ownership fence, and selectors isolate source IDs before HTTP.
- **Canonical slice:** [Entity identity and native event storage](./football-canonical-storage.md)
  now supplies local mappings/allocation, native nullable reads and fenced
  generation creation. The new public nullability has a coordinated consumer
  handoff; only the local default-off owner calls the native path.
- **Fixture slice:** [Native fixture import](./football-fixture-import.md) adds
  bounded membership/date discovery, guarded canonical creation and immutable
  origin locally. Reviewed mappings retain IDs; raw-ID creation still blocks
  runtime enablement. No production migration or authority transfer occurred.
- **Reconciliation slice:** [Continuous incident evidence](./football-reconciliation.md)
  now preserves ordered contradictions before owner reads, starts qualified
  minute windows, and atomically confirms/refines/retires/replaces native
  generations with audit and checklist state. Retrying owners can recover work
  from committed state. This now has a local opt-in workflow and native browser
  warm-up protection. Guarded fixture lifecycle and native health are connected
  locally; live acceptance and reviewed cutover still gate destructive enablement.
- **Owner slice:** [Native fixture ownership](./orchestration/football-feed.md)
  supplies a capped reader lane, durable source retry/refusal controls,
  ordinal-aware recovery, precise timers and independent existing effects.
  Real disposable Temporal/Postgres acceptance confirms one native generation
  and actual downstream dispatch, not live ESPN or production readiness.
- **Lifecycle slice:** [Native fixture lifecycle](./football-fixture-lifecycle.md)
  projects canonical status/results, independently represents explicit final
  stage, records ordered terminal episodes and assesses grace/debt atomically.
  It preserves final-whistle recency and existing status-versus-dirty messages.
  Retirement remains permission-gated and false in worker composition.
- **Ingestion slice:** [Native ingestion and tracking](./orchestration/football-ingest.md)
  now retains complete seed/season rosters, pins verified competition routes,
  assures owners after retried/no-op imports and bounds never-started tracking.
  Six-hour NS/PST deferral preserves identity/history and slow refresh; legacy
  transfers require explicit per-fixture review. Native schedule installation
  now creates paused native jobs only; the separately approved legacy production
  schedule pauses are recorded in the cutover ledger.
- **Removal recovery:** Trusted negatives now clear the ended candidate cutoff,
  preserving diagnostic facts; removal/reclaim/return tests prove fresh cutoff,
  UUID and full minute. Ordinary gaps preserve live candidate cutoffs.
- **Health slice:** [Native semantic health](./native-football-health.md) now
  records source-keyed policy/generation and authority-scoped causal evidence,
  independently of API-Football. Ordered delivery time remains distinct from
  DB-only assessment time; whole-source recovery cannot be accelerated by one
  stream or watchdog ticks. Shadow remains observe-only; configured native
  mutations now require enforce and still default off. Source-generation changes revoke
  old negative credit without resetting positive confirmation/tweet cutoffs.
- **Cutover slice:** [Source selection and startup gates](./operations/football-source-cutover.md)
  use one `FOOTBALL_PROVIDER`; native mode parses no paid settings and registers
  neither legacy source workflows nor writers. Read-only DB/Temporal gates precede
  every poller; opposite work must pause/drain, and new native schedules start
  paused. Canonical allocation/authority history blocks an unsafe raw-ID rollback.
  Old replicas still require a coordinated stop; visibility is not exclusion.
- **Live acceptance:** The November 17
  [real-reader and mapping review](./design/audits/espn-native-acceptance-2026-11-17.md)
  passed all five eligible goals through the full minute and disposable
  PostgreSQL/Temporal dispatch. Graceful reader replacement retained canonical
  UUIDs/generations and discovery runs. It used a terminal historical baseline
  with fake downstream effects, not new-goal latency or abrupt-crash failover.
  All thirty scoped retained fixtures have unique header-validated counterparts;
  sixty team/four competition/thirty fixture assignments remain proposals.
  No stale active NS/PST carryovers remained at the snapshot.
- **Consumer contract:** [Nullable event and state-only confirmation handoff](./design/proposals/espn-consumer-nullability.md)
  is settled and endpoint-tested locally. Existing presentation state is enough;
  the raw counter is a deprecated diagnostic, not progress. Review of consumer
  source `1014a09` identifies numeric-only guards/types, null-unsafe subtitle/OG
  formatting and retained-target sorting. Consumer implementation/tests are
  reported at `f6bc61e` with compatibility correction `d7643c9`; the scoped
  frontend and BFF are deployed and verified at `0361595`. Old-tab/installed-app
  bundle handling remains pending; no Found Footy source cutover occurred.
- **Safety controls:** One default-off `ESPN_MUTATIONS_ENABLED` now feeds ready
  delivery and reconciliation; true requires health enforcement. Existing
  SQL/health/evidence/settlement gates remain. The exact-token, audited
  [access-recovery operator](./operations/football-source-cutover.md#reviewed-access-refusal-recovery)
  preserves Retry-After, health, terminal evidence and accepted history while
  revoking the old reader and unfinished qualification. The constraint/index
  migration adds no table or column; no Found Footy production state changed.
- **Reviewed preparation:** The local
  [atomic cutover operator](./operations/football-source-cutover.md#reviewed-identity-and-never-played-preparation)
  previews the complete bounded retained inventory and binds reviewed parents/
  completed fixtures plus eligible never-played transfers under one exact token
  and operation UUID. It starts no readers and allocates no IDs. The reviewed
  production apply is recorded below. Its receipt index/scope constraint add no
  table or column.
- **Next:** Natural discovery completion and fixture terminal acceptance. The
  first live Moore 12′ goal passed 60-second confirmation and reached a verified
  public video 19 seconds later, with correct 0–0 → 0–1 score context and completed
  event-update publications. Storage migration,
  bindings, configuration, runtime release, initial ingestion and separately
  approved native source schedule enablement are complete. Legacy jobs stay paused.
  Remove retired paid composition and
  credentials after accepted cutover. Test safe
  cutover, not identical coverage or provider selection. Do not use timer Pending
  alone as a health gate.
- **Refreshed review:** The November 18
  [cutover inventory and isolated rehearsal](./design/audits/espn-cutover-review-2026-11-18.md)
  corroborated the expanded retained inventory through fresh headers and offline
  replay. The real operator's preview/apply/retry passed on copied fixture
  projections without allocating IDs or starting readers. Production remained
  unchanged; legacy poll timestamps changed during review, so pause/drain,
  fresh transfer evidence and the actual production token still gate apply.
- **Production preparation:** At November 19, 03:12 UTC, the approved three
  legacy source schedules are paused and their latest runs are complete;
  Twitter maintenance is unchanged. No container was stopped/recreated and no
  schema, mapping or provider changed. The separately approved stop/drain at
  06:09:30 UTC then cleanly stopped both old workers, with no running work and
  API/Twitter still online; the
  [schema migration](./operations/espn-schema-migration-2026-11-19.md) then applied
  the ten pending files with verified unchanged historical facts/API output.
  No ESPN mappings or authority were created. The
  [rollout ledger](./operations/football-source-cutover.md#current-production-rollout)
  records the bounded checks and remaining approval gates.
- **Parent-catalog cutover blocker:** [Image/config preparation](./operations/espn-release-preparation-2026-11-19.md)
  found that the fixture-window manifest omits available known parent mappings:
  88 available team pairs, including 84 tracked teams, and six known competition
  parents. Native import would allocate new canonical parents for missing ESPN
  references instead of reusing their existing IDs. No production duplicate was
  created. Version-2 explicit parent catalogs are now implemented locally in the
  guarded operation, with token-bound registry/reference review, atomic receipts
  and an outside-window import regression. They allocate no parent IDs and do
  not weaken fixture inventory coverage. The
  [version-2 preparation](./operations/espn-parent-catalog-preparation-2026-11-19.md)
  now records available crosswalk review, rebuilt candidates and successful
  projected preview/apply/retry. All tracked teams/current fixture parents are
  covered, not all historical opponents; three retained competitions remain
  explicitly unmapped. The separately approved production apply is recorded
  below; runtime release still gates enablement.
  Do not substitute priority settings, fuzzy matching or unrelated historical
  fixture entries. Old version-1 rehearsal inputs are historical, not apply-ready.
- **November 20 resume:** Both old workers/source schedules remained stopped or
  paused after migration; native bindings/release were not applied. Orlando–
  Cincinnati and Seattle–RSL consequently passed through their scheduled times
  without ingestion. They are now terminal source matches, not eligible for the
  original never-played transfer. Their separately approved fixture-result-only
  historical repair does not recover events/videos; a completed legacy
  import will not do that automatically. The refreshed Seattle header exposed a
  shared numeric-parser defect: integral JSON `shootoutScore` values `2.0/4.0`
  were rejected by `strconv.Atoi`. Exact bounded integer normalization and both
  decoder/refresh regressions are implemented locally; fractions/overflow remain
  rejected and no source integer is rounded. The
  [resume preparation](./operations/espn-resume-preparation-2026-11-20.md) records
  checked replacement images at `cc977031` and a successful full-database
  result-repair/retry rehearsal. The separately approved two-fixture result repair
  committed at 16:23:07 UTC, with unchanged other fixture/event/media fingerprints
  and correct API results. The separately approved binding batch then committed
  at 16:33:06 UTC: 216 teams, 27 competitions, 64 fixtures and 36 pristine unplayed
  authorities. Historical rows, canonical registries, priorities and allocators
  are unchanged; no readers or native events exist. The separately approved
  enforce/on runtime block then passed exact-byte-preservation, Compose and
  network-isolated real-parser validation at 17:15:25 UTC; existing pipeline
  settings/credentials are unchanged. At 19:05 UTC, the approved four-process
  `cc977031` release passed runtime identity, health, worker-polling, unchanged
  dependency/database and paused-native-schedule checks. The separately approved
  initial ingestion then completed at 19:12:58 UTC in seven seconds: eight fresh
  memberships, 60 returned fixtures (22 new), no errors, no reader starts and
  unchanged existing event/media rows. Separate approval enabled only the three
  native schedules at 19:19 UTC; their first natural watchdog passed, before
  activation windows. At 19:25, Bayern's owner then started naturally and accepted
  real ESPN state: ready, live epoch-one lease and no acquisition failure. Legacy
  definitions remain unchanged and paused. New-goal/video/final-retirement proof
  remains. The queued shared
  maintenance probe hit a verified cold-start listener race; Twitter's startup
  authentication subsequently passed. Readiness-aware maintenance startup remains
  a bounded follow-up, without adding burst canary retries. Historical
  incident/video recovery remains explicit work, not an automatic import effect.
- **Native startup observability follow-up:** Repeated watchdog assurance accepts
  the existing owner, but the Temporal adapter emits `temporal_start_failed` WARN
  for expected AlreadyRunning responses every thirty seconds. Normalize that
  expected log severity without changing owner idempotency. The first live reader
  remains ready; this is not acquisition failure or duplicate reader creation.
- **Public metadata follow-up:** The completed
  [field-by-field audit](./design/audits/espn-public-metadata-2026-11-20.md) separates
  available source data, deliberate derivations and unresolved coverage.
  META-01/02/03 are deployed in `c1794f5f`: shared optional-fact
  merge, exceptional-winner preservation, bounded country acquisition/cache,
  and authority-checked country-only blank fills without protected football
  writes. The [decision](./decisions/2026-11-20-native-optional-metadata-preserves-known-facts.md)
  preserves existing identities, old empty-country delivery JSON, schema and
  consumer contract.
  Matchweek/stage coverage (META-04) remains partly unresolved. The
  [explicit-stage slice](./decisions/2026-11-24-native-stage-labels-use-explicit-season-titles.md)
  is deployed to both workers at `44a17fde`: exact season/league
  title suffixes supply UCL/MLS stage labels through schedule and live decoding,
  with no extra HTTP request, migration or consumer change. Wrong/ambiguous
  titles stay unknown; protected/completed rows need a separately approved repair.
  The [stage rollout](./operations/espn-stage-label-rollout-2026-11-24.md)
  verifies `League Phase` on live Galatasaray–Villa and all six remaining UCL
  fixtures after the normal 18:30 refresh. The later FF-113 rollout removed the
  old horizon and independently fills verified blank descriptions when normal
  acquisition visits the exact current source; manual historical repair remains
  separate.
  New-fixture domestic matchweeks remain unsourced. Six checked European
  domestic league resources expose country; four checked MLS/international
  resources do not.
  The [November 27 diagnosis](./espn.md#domestic-byline-diagnosis--november-27)
  confirms seven domestic rounds remain blank despite fresh polling, while MLS
  playoff labels reach REST. Fresh EPL/Bundesliga/Ligue 1 summaries still supply
  no explicit matchweek in the checked fields. Tests permit these unknowns; they
  do not prove nonblank-byline coverage. This is an unresolved sourcing gap,
  not a recurrence of the repaired erase/refresh defect or a frontend mapping fix.
  [Expanded research](./design/audits/espn-matchweek-research-2026-11-27.md)
  subsequently found no authoritative fixture matchweek in six domestic
  scoreboards, alternate summaries/team schedule, four fixture-linked Core
  graphs or accessible localized website/bootstrap data. Ticket descriptions
  and past cup rounds are false-positive sources. Next select a truthful
  byline fallback or research a supplementary round source; neither is approved
  or implemented by the investigation. Do not guess numbers from dates/counts.
  The [November 28 mapping pass](./design/audits/espn-matchweek-research-2026-11-27.md#november-28-fixture-to-matchweek-mapping-pass)
  still finds no ESPN-only mapping after exact Core/query/client checks, but
  verifies official Premier League `matchWeek=12` for ESPN `401879225` and
  explicit weeks on the first 100 official season fixtures. This is a separate
  supplementary source, not implemented or proven across all competitions;
  identity, access/stability and remaining-league coverage need review.
  On November 28 the user parked this metadata-sourcing work in favor of
  FF-114's Twitter cost improvements; no byline fallback or supplementary
  provider integration was selected.
  The report's historical provenance pass traces Bayern/Troyes/Athletic/Newcastle
  numbered rounds to pre-cutover state and the explicit November 20 snapshot
  restoration, not demonstrated ESPN delivery/removal. October summaries and
  fresh same-fixture comparisons also lack header rounds. Four older completed
  MLS fixtures (`1649979`–`1649981`, `1649986`) instead have verified explicit
  playoff stages upstream and remain eligible for a separately approved targeted
  metadata fill/publication; no repair ran during the research. Source score/order
  and team-abbreviation use remain distinct improvement opportunities below.
  All 22 native-origin staging fixtures had blank country/round at 20:38 UTC.
  No fixture matchweek was found in the bounded resources for today's three
  domestic games; do not infer it from dates or stage IDs. Legacy preservation
  cannot supply new-fixture metadata. Source incident score/order and richer
  labels (META-05/06) are separate presentation opportunities, not proven clip
  loss. The [release checks](./operations/espn-resume-preparation-2026-11-20.md#metadata-follow-up-release)
  pass. The separately approved [metadata data repair](./operations/espn-resume-preparation-2026-11-20.md#metadata-data-repair)
  restored 34 retained round values and filled 20 verified countries at 23:46 UTC,
  then published normal fixture updates. No ingestion was manually triggered.
  All 54 REST projections pass; the two unsupported MLS countries and 22 native
  matchweeks remain unknown. Any further repair/publication needs new approval.
  The [November 22 follow-up](./espn.md#november-22-round-label-follow-up)
  confirmed preservation still held while round acquisition was missing.
  The deployed slice now acquires MLS's verified fixture-scoped Round
  One and UCL's League Phase; the checked EPL source still has no explicit matchweek.
  A November 26 read-only check found the November 27 domestic fixtures
  `1650021`–`1650027` still have unknown round projections after the 09:45 UTC
  refresh; both MLS playoff fixtures `1650028`/`1650029` have their explicit
  conference playoff labels. Checked Turkish/German/English summaries omit
  matchweek. Workers `eaa142bd` include the deployed parser/freshness fixes;
  this is the unresolved source gap, not the retired refresh horizon or a
  frontend-only omission. No inferred labels or production repair was applied.
- **Writer-isolation slice:** Guarded legacy mutations, direct fixture/event
  writes and health receipts now reject native provenance/current authority
  before mutations, cached receipts and transition no-ops. Mixed health polls
  fail atomically; their coverage is not rewritten. Passive staging uses an
  explicit legacy selector before HTTP, while generic history reads remain
  all-source. Provider-neutral completion preserves native removal state.
  Binding alone is not ownership; expired leases do not restore legacy rights.
- **Boundary:** No production migration, provider-authority change, credential
  removal, historical repair or new recording campaign is authorized here.

## Confirmed issues

### AUD-TWITTER-SEARCH-OUTAGE — unusable search exhausts every event independently

- **Status:** `confirmed` — November 21 outage and retry/health coordination gap;
  operation recognition and independent search-health audits are implemented
  locally, not deployed. The upstream rejection remains `triage`; no tested
  compatibility workaround or recovery replay is deployed. The operator has
  now confirmed an explicit permanent-suspension/read-only notice; its causal
  relationship to the search rejection remains unproven.
- **Severity:** P1
- **Impact:** At 19:16:42 UTC, today's 70 detected/triggered events across 22
  fixtures included 66 goals and one removed event. There were zero stored
  video candidates, 68 completed `twitter_unavailable` discoveries and one
  open discovery. No candidate reached downloads/OCR. This is not evidence
  that every event would otherwise have a source clip.
- **Corrected canary timeline (UTC):** 00:17 passed with 16 tweets/10 videos.
  06:17 failed with a rendered error and zero tweets despite timeline HTTP 200;
  do not call that a successful search. 12:17 and 18:17 failed with HTTP 404.
  Authentication verification succeeded before each failed canary. Existing
  event browsers independently return unavailable searches with quota left.
- **Bounded reproduction:** At 18:49:52–18:49:56 UTC, a disposable browser
  using the deployed Firefox/settings made one initial search, without scroll
  or shared-cookie writes. Its own frontend generated
  `vLHjqbDv7TPFMBkIIO1nOA/SearchTimeline`; response was 404, zero bytes,
  16/50 allowance remaining, login indicator present and no tweet articles.
  The earlier read-only-root diagnostic could not start Firefox; its timeout
  is not upstream search evidence.
- **Protocol research:** Public X documents use the new `x-web` frontend;
  this account's home/search HTML still serves legacy `responsive-web`
  assets. Its current `main.9ee9fca0f8949e1ca.js` declares the exact failed
  operation. Changing the HTTP user-agent to Chromium or omitting ancillary
  cookies in memory did not change that document; no shared cookie was edited.
  Locally fulfilled retained HTML, with all API requests aborted before send,
  generated GET search with a 94-character transaction header, no encoded
  generator error and no script error in the successful blocked replay.
  Header presence is not proof of server-side validity.
- **Read-only protocol controls:** At 19:09 UTC, one browser-signed GET still
  returned 404/zero bytes; one POST returned HTTP 200 but only 198 bytes,
  `Internal server error`, and zero tweet markers. At 19:15 UTC, one Chromium
  GET also returned 404/zero bytes. Other API calls in those local-page controls
  were blocked; their resulting HTTP-0 console errors are synthetic, not an
  explanation for production. POST's HTTP 200 is **not** recovery. No restart,
  re-authentication, account restriction or universal X outage is established
  as the cause or remedy by these controls.
- **Follow-up controls, 19:47–20:12 UTC:** Matching the documented modern
  client's HTML request headers still selected the old frontend. Both standard
  and mixed POST (variables in URL, features in body), including a fresh real
  document/signature, returned the same 198-byte GraphQL internal error. A
  plain `football` query also failed. The native REST branch selected by X's
  own `search_timelines_graphql_enabled=false` flag returned HTTP 200 with zero
  body bytes, not a feed. A visible Firefox without custom preferences/stealth
  also returned empty 404. By contrast, an exact page-derived public-profile
  lookup succeeded with a concrete `User` result and no errors. These are
  search-specific failures, not proof of expired authentication. An HTML GET
  to `/account/access` was blocked with 403 and no explicit account notice;
  it does not establish that the account is locked. Only disposable diagnostic
  state changed; no shared cookie, production setting or event was changed.
- **Raw-browser control, 20:50 UTC:** Uninstrumented Firefox ESR 140.14 with
  an ephemeral profile and read-only imported credentials visibly logged in
  as the existing account, then rendered “Something went wrong. Try reloading”
  on the ordinary latest-search page. No Playwright, remote automation, stealth,
  capture service or shared-cookie writes ran. This excludes automation as the
  sole cause, not all session/account/network-specific failures. Earlier raw
  captures with startup/profile/rendering problems were invalid controls;
  the final launcher and seeded renderer passed an offline HTTP-page check.
  The later fresh-login control below also failed; login is not a remedy proven
  by this raw-browser control.
- **Separate credential fix:** The
  [numeric-owner correction](./decisions/2026-11-21-twitter-cookie-writers-share-numeric-owner.md)
  makes raw/headless writers interoperable without widening `0600` permissions.
  The corrected production login terminal is deployed; fresh capture and
  cross-image private-file access pass. This does not repair the search error.
  Application containers and the local search-health changes remain unchanged.
- **Fresh login, 21:10–21:12 UTC:** After login, the operator reported X's
  explicit permanent-suspension/read-only notice. The new backup captured at
  21:10:39 contained 18 cookies, a future token expiry and private `0600`
  ownership at UID/GID `1001`; the production search user could read it. One
  isolated deployed-image search using that backup still returned the same
  empty `SearchTimeline` 404, with the login indicator present, zero tweets and
  49/50 quota remaining. No scroll, Found Footy endpoint call or shared-cookie
  write ran. Credential capture is repaired; source usability is not. Do not
  infer that suspension began today, that it caused every failure, or that
  read-only mode guarantees search access.
- **Manual fresh-session check:** The operator reopened raw Firefox in the
  same logged-in VNC profile and manually searched the normal latest-search
  page. X again displayed “Something went wrong. Try reloading.” The failure
  therefore also exists outside our scraper after fresh login; it still does
  not isolate account enforcement from network or X-side service failures.
- **Primary research:** Other clients have fixed
  [GET-versus-POST search failures](https://github.com/the-convocation/twitter-scraper/pull/191)
  and reported [empty 404s despite valid cookies/quota](https://github.com/vladkens/twscrape/issues/306).
  The [November 17 migration report](https://git.nite07.com/nite/x-mcp/commit/9657d6feb8ec29e9385c2141469ce87b2d6e1d74)
  describes `SearchByRawQuery` with page-derived IDs and full Relay variable
  templates. That report is not proof of this account's accepted contract;
  its synthetic test IDs must never become guessed live replacements.
- **Independent incident:** A separate provider's own
  [November 21 Twitter search incident](https://www.socialcrawl.dev/status/incidents/qdjbsx9p2n)
  began at 06:07 UTC, reported recurring search failures, and resolved at
  16:26 UTC in that provider's fresh status document. Our later failure persists;
  do not describe their incident as ongoing or assume identical remediation. This
  corroborates broader degradation near our first failed canary, not an
  official X-wide outage or proof of a shared technical cause.
- **Confirmed local gaps:** Maintenance retains failure in Temporal but writes
  no shared searchable-health state that discovery reads. Each EventWorkflow
  independently spends 15 unavailable probes, then completes; re-running its
  exhausted identity restores that spent budget. `StateDegraded` has no
  actionable transition audit emission. External alert configuration was not
  inspected. `isSearchTimelineURL` matches only `SearchTimeline` and legacy
  adaptive URLs, so a new `SearchByRawQuery` frontend would escape its failure,
  quota and interrupted-scan evidence.
- **Implemented local corrections:** Match only reviewed HTTPS X/Twitter
  search routes, including `SearchByRawQuery`; preserve sticky failure/quota
  evidence and partial candidates. Record `twitter.search_unavailable` and
  `twitter.search_recovered` transitions independently of authentication.
  Only the final classified usable feed can report recovery; partial rendering
  or successful auth cannot. Repeated failures are deduplicated per process.
  This adds observability, not a shared gate, automatic retry or source repair.
  Unit, handler and race tests pass; release and production acceptance remain.
- **Next:** Establish a request contract that returns real usable results
  before any compatibility deployment or batch replay. Resolve the confirmed
  restriction through X's [official appeal path](https://help.x.com/en/forms/account-access/appeals)
  rather than rotating accounts or creating replacements; no appeal was filed
  by the agent. A successful appeal or another login is not search acceptance.
  Keep the tested passive
  corrections separate from source recovery; never infer success from
  authentication or HTTP status alone. Reuse FF-038's proposed shared admission
  authority for a shared outage gate, bounded recovery probe and durable queued
  demand, rather than adding another per-event timer. Waiting on that shared
  outage must not spend every event's unavailable budget. This is a proposed
  contract change, not permission to enable it silently.
- **Recovery:** Once search works, review exact named, non-removed events for
  [FF-101 fresh-search/recover replay](./operations.md#completed-discovery-recovery).
  Preserve original UUIDs/history and use stable per-event operation identities;
  do not reset completed histories or delete failed evidence. Production
  compatibility rollout and replay remain separately approved actions.
  Raw account documents and diagnostic artifacts remain outside Git; only
  secret-free findings belong here. ESPN's separate final-reader catch-up
  stalls are not the cause of this outage.

### FF-105 — failed browser recovery snapshots are not retried on healthy SSE

- **Status:** `implemented` — consumer reports commit `c2807d5`; production
  rollout and acceptance remain pending
- **Severity:** P1
- **Evidence:** In Chromium and WebKit, a successful initial snapshot followed
  by SSE reconnect and one HTTP 502 recovery snapshot left the fixture at the
  old minute. Healthy stream heartbeats continued, but no snapshot retry
  occurred during the observation window. Reload acquired the new minute.
  This reproduces a failure that can explain the manual-refresh symptom; it
  does not prove what happened in the user's original browser tab.
- **Cause:** The Vedanta Systems snapshot failure path retains stale data and
  marks the backend offline, but does not retain a retry obligation. Stream
  heartbeats prevent the separate stale-stream watchdog from firing. Targeted
  dirty signals do not guarantee recovery of the full missed fixture window.
- **Implementation:** The consumer reports capped retry delays until snapshot
  success, safe cancellation, and preservation of the selected date and open
  panels. Its Chromium/mobile-sized WebKit checks, focused tests, type-check,
  build, and documentation update passed. These are consumer-reported results;
  Found Footy has not deployed or independently validated that release.
- **Next:** The consumer agent owns rollout alongside its calendar fix. Verify
  a failed recovery snapshot retries successfully after healthy SSE returns,
  without changing date or disclosure state. No Found Footy redeploy is needed.

### FF-101 — completed event discovery has no safe general replay entry point

- **Status:** `closed` — deployed in `d256c7e`; the first approved recovery
  completed cleanly
- **Severity:** P2
- **Evidence:** A completed EventWorkflow restores its exact checklist metadata.
  Starting `event-<event-id>` again therefore restores fifteen completed search
  attempts and does no useful work. The dev-only `trigger_discovery` program
  omits production safeguards, while `replay_clock_rejects` intentionally
  reprocesses one exact deterministic reject class without a fresh search.
- **Implementation:** `found-footy-ops replay-event` is dry-run-first and uses a
  mandatory operation slug to derive one retry-stable Temporal/checklist ID.
  It requires an active or completed fixture, a named non-removed event,
  completed original discovery, zero pending candidates and no competing
  discovery owner. Staging fixtures remain ineligible. The
  command commits registration before provisioning the normal scoped Firefox
  instance and starting the existing `EventWorkflow`; normal download, vision,
  dedup, ranking, publication and cleanup remain unchanged.
- **Modes:** `fresh-search` resets only the new checklist's usable-search budget
  and retains every old URL as an exclusion. `retry-transient` reopens only a
  fixed v1 allowlist of typed model-admission/request, Temporal validation-
  activity timeout and CDN failures while pinning the attempt checkpoint at the
  schema ceiling so config drift cannot reopen search. `recover` combines both.
  Prior terminal evidence is retained under `outcome_detail.replay`;
  deterministic content/clock rejects,
  untyped failures and candidates already attached to assets cannot be reset.
- **Operational boundary:** The binary ships inert beside worker and migrate.
  Operators run it in a one-shot worker-image container; there is no admin HTTP
  surface or permanent service. Planning is read-only. `--apply` performs
  production Postgres, Docker and Temporal mutations and requires one explicit
  approval for that named replay operation.
- **Production evidence:** Operation `kane-54-20260918` selected 19 typed
  transient failures, then completed all 15 usable searches with zero
  unavailable observations and zero pending candidates. It evaluated 48 new
  candidate URLs but produced no public asset: all candidates ended in a
  deterministic reject or download failure. The exact checklist closed and its
  scoped Firefox instance was released.
- **Active replay evidence:** Operation `lautaro-46-20260919` ran while its
  fixture remained active, completed all 15 usable searches, evaluated 69 new
  candidate URLs, promoted two new assets, increased the event from one to
  three active public shares, closed with zero pending candidates, and released
  its scoped Firefox instance. The match-day report now excludes pending work
  while any discovery checklist still owns the event.
- **Batch recovery evidence:** The approved `mls-recovery-20260919` operation
  completed sixteen event replays with all 15 usable searches and zero pending
  candidates per event. Fifteen events surfaced assets; one ended with only
  deterministic media-shape rejects. The batch selected 158 typed transient
  candidates, finished with 20 active shares, preserved attempts across twelve
  unavailable probes, and released every scoped container. See the
  [production record](./history/mls-recovery-2026-09-20.md).

### FF-100 — public event presentation still passes through the legacy adapter

- **Status:** `implemented` — additive Found Footy producer contract is
  deployed in `d256c7e`; the coordinated Vedanta Systems consumer cleanup and
  rollout remain
- **Severity:** P2
- **Evidence:** Found Footy already exposes canonical `phase` and explicit
  video `share_id`, but the BFF converts phase into Python-era
  `_monitor_complete`, `_download_complete`, and `_removed` flags and discards
  `share_id` before React reparses it from a URL. It also parses event/round
  strings, sorts competitions by API-Football league ID, fabricates
  `_first_seen`, and reconstructs event scorelines from the visible event list.
- **Risk:** A partial provider event inventory can make that reconstructed
  scoreline wrong. Compatibility fields also leave two semantic authorities
  and keep API-Football vocabulary embedded in the browser.
- **Producer implementation:** The additive API exposes provider-independent
  event `kind`, complete `presentation_state`, normalized `presentation`
  label/team side, originally ambiguity- and parity-guarded score context, normalized
  round label/kind, and producer-owned competition priority. Existing `phase`
  remains for additive compatibility and `share_id` remains authoritative.
  Equal-clock goals receive null score context because provider-array position
  is not stored; their aggregate still advances later score boundaries. Fixture
  event arrays have a documented match-clock order; no opaque sort key is added.
  `GET /events?ids=` loads parent/sibling context so an event-only refetch has
  the same projection as a fixture snapshot, including a directly requested
  removed event. No schema or NATS change is required.
- **Consumer boundary:** The BFF validates/proxies, resolves dirty signals,
  recovers an authoritative parent when an `event.update` target or parent is
  missing, and rewrites public media URLs while preserving `share_id`. React
  owns explicit-field sorting, Local/UTC bucketing, and visual composition.
- **Score policy follow-up (backend deployed 2026-10-18 as `02f071a`):** Málaga–Real
  Sociedad `1570418` temporarily had 3–4 stored goals against a 2–4 scoreboard
  during a scorer correction, then a 2–5 scoreboard before the seventh event.
  The global parity gate blanked every goal's score context. Production now derives
  provisional event boundaries independently, preserves local ambiguity and
  isolates removed historical targets. The consumer must keep a scoreline layout
  with unknown values rather than using its team-only fallback. No schema,
  debounce, completion or NATS change is included. The
  [decision and handoff](./decisions/2026-10-18-event-scores-follow-observed-timeline.md)
  define the contract and regression cases. The separate consumer layout change
  remains pending; the [rollout record](./history/control-and-event-score-rollout-2026-10-18.md)
  records backend acceptance without a data repair.
- **Next:** Land and test the Vedanta Systems removal of the underscore adapter,
  then deploy that consumer against the already-live additive contract.

### FF-099 — search highlighting reconstructs backend matching incorrectly

- **Status:** `closed` — Found Footy `b7cdb0d` and Vedanta Systems `10c73a1`
  are deployed
- **Severity:** P1
- **Evidence:** Production Found Footy correctly matches `mbappe` to `Mbappé`
  after the September 18 accent-folding rollout. Its response discarded match
  provenance, and the Vedanta Systems BFF independently derived
  `matchedEventIds` with accent-sensitive `toLowerCase().includes()`. The full
  fixture appeared while Mbappé's event was not highlighted.
- **Cause:** Search selection and presentation metadata had separate matching
  authorities. The BFF could not reproduce PostgreSQL `unaccent` semantics
  from the plain fixture DTO.
- **Implementation:** `GET /api/v1/search` keeps returning each complete
  fixture and adds typed competition, home-team, away-team, and event-field
  provenance from the same SQL statement that selects it. The BFF removes all
  text matching and translates only those flags into its existing `_search`
  shape. React behavior and result scope remain unchanged. No schema or NATS
  change is required.
- **Verification:** Found Footy's complete `make check` gate passes, including
  the real PostgreSQL suite. Vedanta Systems passes type-check, 40 focused
  Found Footy tests (one real-NATS test skipped without credentials),
  changed-file lint, production build, and both production image builds. Its
  repository-wide lint retains unrelated pre-existing failures outside the
  changed files.
- **Verification:** Production `GET /api/v1/search?q=mbappe` returns complete
  fixtures and field-level provenance for accented `Kylian Mbappé` scorer and
  assist matches; the deployed BFF consumes that provenance without repeating
  text matching.

### FF-097 — running stoppage clocks inherit the next period

- **Status:** `validating` — V4 deployed as `06524ff`; V5 as `e2aa4a9`;
  bounded recovery support and the first scoped repair as `280fddc`
- **Severity:** P1
- **Evidence:** [Gueye's 45+2′ rejection and historical screen](./design/audits/running-stoppage-period-2026-09-17.md)
  establish accurate `46:35` plus `+4` observations rejected as second half.
  Four posts for fixture `1570390`, event `5956a72d-75cc-4f7e-bf54-bdf1afc83cd7`,
  have in-window clocks. Fifteen searches completed normally; no clip surfaced.
  The historical signature appears on 82 rejected posts across nine events,
  earliest August 20 UTC; these are not 82 independently verified unique clips.
- **Cause:** `periodOf` classifies API period bases and already-running broadcast
  minutes identically. Unlabelled 46:xx becomes 2H, 92:xx becomes ET1, and
  106:xx becomes ET2. Running clocks bypass allowance interpretation. This
  dates to July 28's initial Go evaluator, in production since August 15.
  FF-094's arithmetic correction did not resolve period inference.
- **Boundary:** H1/H2 conflicts hard-reject; ET conflicts can instead downgrade
  to unverified. Explicit correct labels avoid the issue. 120+ running clocks
  retain ET2 but still need coverage. Historical verdict stability is not proof
  of correct admission; the missing test combined running stoppage, allowance,
  and no explicit label.
- **Implementation:** V4 recognizes positive-allowance running clocks
  within bounded post-boundary windows, preserving measured minute, explicit
  labels, frozen/compact behavior and allowance overruns. Four-boundary tests,
  Gueye activity evidence and old-proof durability pass. See the
  [decision and recognition limits](./decisions/2026-09-18-running-stoppage-retains-ending-period.md).
- **Replay:** On 721 accepted and 7,128 eligible rejected records, v3-to-v4
  changes 63 rejected outcomes to verified and twelve unverified outcomes to
  verified; no included accepted outcome is lost. Four are Gueye posts.
  Nineteen of the original 82 signatures have changed event expectations and
  remain excluded, not silently repaired. These are evidence rows, not unique
  footage or semantic correctness labels.
- **Next:** Match-day validate the V5 literal-period contract. The first scoped
  historical recovery is complete; any additional repair remains a separate,
  evidence-bounded operation and approval.
- **Release/model checkpoint (September 18 UTC):** The
  [application rollout](./history/running-stoppage-rollout-2026-09-18.md)
  passed exact-release gates. The later exact Gueye recovery promoted one
  V5-verified asset from four retained sources and preserved its selector in
  the completed downstream checklist. The
  [E4B trial](./design/audits/gemma-e4b-vision-trial-2026-09-18.md) completes ten
  calls but invents timing evidence. Control subsequently restored the pinned
  `gemma-4-12b` service and completed its admission-fairness rollout without
  changing Found Footy's model, deadline or concurrency contract.
- **V5 qualification:** Stronger normalized-period wording and the SDK's
  smallest-positive temperature workaround both fail retained allowance cases.
  The literal `period_label` contract at exact temperature zero passes the
  complete 39-call runtime screen. Go maps only explicit label aliases; old
  normalized observations remain readable. Evidence now retains temperature
  and reasoning controls. See the [qualification](./design/audits/gemma-12b-period-prompt-2026-09-18.md)
  and [decision](./decisions/2026-09-18-vision-retains-literal-period-labels.md).
- **V5 rollout:** Release `e2aa4a9` passed full gates, storage/permission
  smokes, exact-identity verification and clean startup on both workers, API
  and Twitter. Both workers selected `gemma-4-12b`; infrastructure was not
  recreated. See the [release record](./history/vision-v5-rollout-2026-09-18.md).

### FF-094 — added-time announcement incorrectly unpins a running clock

- **Status:** `validating` — deployed September 17 as a2a6830
- **Severity:** P1
- **Evidence:** The [broader timestamp review](./design/audits/clock-tolerance-broader-review-2026-09-12.md#ff-094-added-time-label-discards-a-running-clock)
  observes `45:17, 45:25, 45:33` with a visible `+1` announcement on the
  Fernández 45′ original, fixture `1570361`, share `s_63b1332db2fb`.
  The offline characterization reproduces the current parser defect; the
  historical model's `added` fields are unavailable, so incident frequency
  and this clip's original path are not established.
- **Cause:** `parseFrameClock` sets `ExactMinute=false` whenever `Added` parses
  and no stoppage clock was parsed. It never establishes that the main timer
  is frozen. Against API 45′/no-extra, the complete observations reject at ±1
  while main-timer-only observations verify. Against a constructed API 45+4′
  target, they wrongly verify on period alone at both ±1 and zero tolerance.
- **Required invariant:** An announced added-time allowance must not erase
  usable running-clock evidence. Distinguish running clocks from genuinely
  frozen/ambiguous displays; preserve true frozen-clock, reset-period and
  no-clock behavior without inventing elapsed time from announced duration.
- **Related extraction boundary (September 13):** The
  [Maitland-Niles fresh revalidation](./design/audits/maitland-niles-selection-preview-2026-09-13.md#fresh-clock-failure--not-a-historical-rejection-claim)
  produced a false rejection when the model reported a visible `+5` allowance
  as `stoppage_clock: "05:00"` beside `95:xx`. The parser added five minutes
  to the already running clock. Clearing only the invented secondary field
  changes that saved response to unverified. This differs from the `Added`
  branch above; cover both in clock-contract regressions. No frequency claim,
  runtime fix or historical outcome rewrite follows from this one fresh run.
- **Production frequency screen (September 14):** The
  [read-only follow-up](./design/audits/clock-field-frequency-2026-09-14.md)
  finds the exact Maitland-Niles pattern on four September 6 rejects. Across
  retained evidence since August 31, 50 rejected rows have positive secondary
  minutes beside a non-frozen main timer. Removing the suspect secondary fields
  changes 20 rows across nine events to accepted in offline controls; these are
  not twenty established lost clips. Three of 74 newly retained natural accepted
  evaluations, all Adžić 90+4′, change to rejected when faulty secondary/allowance
  fields stop overriding their running `90:xx` clocks. Candidate repeats, missing
  older accepted evidence and unreviewed footage preclude an overall error rate.
- **Research proposal (September 14):** [Clock-field normalization](./design/proposals/clock-field-normalization.md)
  keeps the existing independent observations and inference cost, retains
  seconds until composition, and permits secondary addition only at a compatible
  period-ending boundary. Constructed probes also expose wrong reset-clock
  alternatives and invalid seconds/compact-base acceptance. Accepted evidence
  needs a new evaluator identifier; rejected evidence should retain it too.
- **Agreed transcription rule (September 14):** Do not invent `:00` for a
  minute-only allowance. Preserve absent secondary timers as null. This does
  not authorize runtime changes or settle the frozen-clock acceptance policy.
- **Isolated policy replay (September 15):** The
  [frozen-clock screen](./design/audits/frozen-clock-policy-2026-09-15.md)
  leaves all included outcomes unchanged with a period-end lower-bound guard.
  Blanket soft acceptance would admit the saved `90:00 +2` reading for Nico's
  46′ target as unverified. Preserve that contradiction. None of 159 natural
  accepted evaluations exercises the proposed downgrade; missing older raw
  evidence limits the no-public-impact finding. Parser and prompt remain unchanged.
- **Implementation (September 15):** User approved the bounded unverified
  frozen-clock policy. `vision-evaluate-v2` retains seconds, validates full
  timer syntax, preserves running main clocks and permits secondary addition
  only at a compatible period-ending boundary. Prompt wording forbids invented
  seconds; field identification may use the existing three images without a
  progression gate. New rejections carry evaluator provenance; old evidence
  and completed activity outputs remain unchanged. No migration or extra call.
  See the [decision](./decisions/2026-09-15-clock-fields-preserve-visible-evidence.md)
  and [implementation replay](./design/audits/clock-normalization-implementation-2026-09-15.md).
- **September 17 follow-up:** Local `vision-evaluate-v3` retains this
  normalization and removes the unlabelled relative-offset fallback under
  FF-003. See the [visible-period decision](./decisions/2026-09-17-relative-clocks-require-visible-period.md).
- **Rollout:** The [September 17 clock release](./history/clock-validation-rollout-2026-09-17.md)
  deployed v3 after full gates, with healthy processes and resumed polling.
- **Next:** Observe a natural v3 evaluation. Existing exact-byte v1 acceptances
  are not revalidated by deployment. Any historical repair needs its own
  media/selection review and approval.

### FF-093 — accepted vision evidence expires with workflow history

- **Status:** `implemented` locally; not deployed
- **Severity:** P2
- **Evidence:** The September 12 fourteen-date review found no raw frame
  arrays on 909 promoted, 471 superseded or 7,486 duplicate
  candidate rows. Rejected rows do retain them. Live Temporal retention is
  24 hours with archival disabled; an ordinary September 10 Cristante workflow
  no longer returns its history. Counts are candidate outcomes, not separate
  evaluations or confirmed bad clips.
- **Cause:** `onVisionDone` persists full validation observations for rejects;
  accepted placement retains compact identity/verification results. A share's
  first matching minute cannot recover the other samples, original API time,
  or model response after workflow-history expiry.
- **Required invariant:** Preserve bounded validation evidence once per actual
  evaluation, associated with the event/MD5 and exact followers, including the
  original expected time, observations, verdict and evaluation provenance.
  Do not replicate JPEGs/full histories on every tweet or invent past readings.
- **Implementation (2026-09-12):** A bounded record now follows each acknowledged
  accepted evaluation into `video_asset_validations` in the existing placement
  transaction. It carries the exact event/MD5, original model observations,
  expected time, verdict, actual returned model identity and sampling/provenance.
  Exact followers share the asset association; later exact sightings do not
  invent evaluations. Retry conflicts roll back; reclamation preserves SQL
  evidence; old histories and old assets acquire no fabricated proof. See the
  [decision](./decisions/2026-09-12-accepted-validation-follows-exact-assets.md).
- **Validation:** Full Go/Postgres suite, affected race tests, saved clock/quality
  regressions and both saved incident SDK replays pass. No fresh production
  query or model call was used.
- **Next:** Apply the pending migration chain and release the worker with
  FF-081 after separate approvals; verify a natural accepted losing variant,
  exact followers and retry before closing. This fixes an auditability gap,
  not failed Temporal execution durability or keeper selection.
  The [reversible-selection proposal](./design/proposals/reversible-video-selection.md)
  shares this foundation: never-public variants need their own acceptance
  evidence before promotion, not a timestamp inherited from their old keeper.

### FF-092 — losing bridge retires a kept clip that the winner does not match

- **Status:** `implemented`
- **Severity:** P1
- **Observed:** Venezia–Fiorentina fixture `1550126`, Mastantuono 30′ event
  `d7db1660-1055-4651-b3ef-75d4e6dc3ad3`, September 11 at 19:23:16 UTC.
  The correct second-goal cut B was already public. A later two-goal bridge C
  matched both B and an admitted first-goal cut A. C lost the duration-led
  comparison to A, and placement nevertheless retired B onto A.
- **Reproduction:** Stored hashes show A/B fails both routes; C/A passes only
  45/50 at Hamming 16; C/B passes both current routes. The result is unchanged
  with inputs reversed. Temporal records A as the selected existing winner
  and B in `LoserAssetIDs`. Five later B observations credited A, so the
  mistake persisted beyond the original placement. See the
  [exact incident](./design/audits/mastantuono-bridge-removal-2026-09-11.md).
- **Cause:** `dedupAndCommit` and the compatibility path build the loser list
  from assets matched by the incoming candidate, not by the eventual winner.
  A shared intermediary is incorrectly sufficient to retire an unmatched
  incumbent. Clock tolerance admitted adjacent first-goal footage, but a
  better validator would only mask this independent graph correctness bug.
- **Required invariant:** A losing bridge cannot retire other kept clips
  solely because it matches them. Never infer a winner-to-loser replacement
  edge through another candidate. Direct evidence is necessary but does not
  settle FF-081's broader content/quality policy.
- **Implementation:** New executions collapse only the losing candidate and
  its exact followers onto their chosen keeper. Other kept assets retain
  shares, popularity and aliases. `ff-092-preserve-incumbents-on-loss` preserves
  the previous atomic and compatibility commands for old histories. No schema,
  hash-threshold, quality, clock, visibility or frontend change. See the
  [decision](./decisions/2026-09-11-losing-candidates-preserve-existing-keepers.md).
- **Verification:** The checked-in A/B/C hashes reproduce the original failure;
  the corrected workflow tests pass, including all arrival permutations,
  recovery, exact followers, retries and public updates. The saved Mastantuono
  and Lens histories pass offline SDK replay. Full `make check`, including
  real-Postgres credit/recovery coverage, passed; targeted workflow/video race
  checks and 20 repeated bridge-regression runs also passed. Changed-document
  local links and whitespace checks passed.
- **Next step:** Commit/release after verification. Production data repair is
  separate and requires explicit approval; do not repair only the share flag.
  Old executions already past the version marker retain the old policy.
- **Source relation:** This isolates a concrete public-content loss from
  FF-081's known non-transitive bridge risk. Keep FF-081 open for selection
  policy and FF-003 open for adjacent-event semantic admission. No production
  repair or deployment has occurred. Winning-bridge arrival orders
  remain an explicit FF-081 boundary, not solved by this losing-branch fix.

### FF-091 — Moving search age window can skip outage-period posts

- **Status:** `validating`
- **Severity:** P1
- **Evidence:** `TestSearchWindowPolicies/five_minute_outage` reproduces unseen
  posts falling below the moving cutoff before a successful retry. The real
  scroll-loop conformance test pins the deployed baseline. September 9 Eastern
  traffic also recorded a multi-event HTTP 429 window; later searches recovered,
  but those summaries do not prove that a specific unique goal clip was lost.
- **Cause:** Every extraction recalculates tweet age against wall time.
  FF-061 preserves 15 usable observations but does not preserve their time
  coverage. Three known-video IDs already stop a scan; an earlier partial scan
  can therefore hide an older unseen post even with a fixed timestamp.
- **Research (2026-09-10 UTC):** Offline cases compare rolling three minutes,
  fixed `first_seen_at - 3m`, exact `first_seen_at`, and a bounded no-seen-stop
  reference. Removing all pre-observation allowance excludes posts that precede
  our poll observation. Tests and limits are in the
  [experiment](./design/audits/twitter-search-window-2026-09-10.md).
- **Implementation (2026-09-10 UTC; deployed as `e344cf6`):** New histories initialize
  a fixed cutoff from stored event `first_seen_at` minus the configured buffer,
  default three minutes, in existing downstream metadata. The known-video
  shortcut starts disabled; reaching the floor grants it, an eligible seen-stop
  preserves it, and capped/empty/unavailable results revoke it. Failed-run
  recovery restores the cutoff but disables the shortcut because uncheckpointed
  URLs may already be durable. Usable browser responses must acknowledge the
  applied window. Old histories and maintenance retain their relative windows.
  See the [decision](./decisions/2026-09-10-search-window-follows-first-observation.md).
- **Verification:** Full `make check`, targeted race checks, synthetic HTTP and
  real scroll-loop cases, and real-Postgres initialization/progress/recovery
  regressions passed. Changed-document link targets and whitespace checks passed.
- **Rollout:** All four application processes verified `e344cf6`; health, REST,
  authentication, cookie backup, and resumed polling passed. See the
  [release evidence](./history/search-window-and-cleanup-rollout-2026-09-10.md).
- **Next:** Observe a natural fixed-window search, shortcut transition, and recovery;
  measure actual timeline requests before claiming a rate/cost benefit.
- **Completed baseline:** The [MLS audit](./design/audits/mls-search-recovery-2026-09-10.md)
  reconciles 821 pre-fix probes; age stopped 636 of 712 later usable probes.
  All 50 surviving events still completed 15 usable observations. This is not
  post-fix recall validation.
- **Boundary:** No migration, query-string change, frontend change, or production
  data repair. Three minutes is an initial buffer, not a guarantee against very late
  vendor reporting. X ordering/indexing/hydration still limit recall. Wider live
  captures need separate approval; shared rate admission remains FF-038.

### FF-090 — Firefox container removal leaves anonymous profile volumes

- **Status:** `validating`
- **Severity:** P1
- **Evidence:** The September 9 storage inspection verified that the deployed
  Twitter image declares `/data` as a volume and the static production
  container has an anonymous volume mounted there. The pre-fix
  `docker/twitter/Dockerfile` declared `VOLUME ["/config", "/data"]`;
  the fleet binds only `/config`.
  `internal/twitter/browser.go` opens a persistent profile under `/data`.
- **Pre-fix cause:** `Fleet.Release` removed containers with `Force: true` but omitted
  `RemoveVolumes`. Docker retains the anonymous volume after container removal.
  Comments claiming profiles lived in the disposable writable layer were wrong.
- **Implementation (2026-09-09, deployed as `a7c9f53`):** Remove the headless image's
  implicit volumes and request anonymous-volume deletion on owned fleet release.
  Cookie binds and explicit VNC profiles remain persistent. Unit, real-Docker,
  Compose-contract, and built-image smoke tests cover storage ownership and
  lifecycle. Correct comments that confused container restart with replacement.
  Exclude local audit scratch directories from image build contexts. See the
  [decision](./decisions/2026-09-09-search-profiles-follow-container-removal.md).
- **Verification:** `make check-short`, `make test`, isolated real-Docker
  release checks, and the built-image storage smoke passed. The smoke verified
  legacy-mount cutover, restart versus recreation, and persistent synthetic
  cookie/named-profile sentinels. It did not perform authenticated X searches.
- **Rollout:** All four application processes verified `a7c9f53`; static
  Twitter authenticated and refreshed its cookie backup with only the `/config`
  bind mounted. The exact release image passed the isolated storage smoke.
  See the [release evidence](./history/storage-and-diagnostics-rollout-2026-09-09.md).
- **Acceptance:** Confirm the next natural event browser has no `/data` mount
  and its workflow removes the container normally. Audit
  existing anonymous volumes without assuming an unreferenced volume belongs
  to this project; deletion requires separate approval for proven targets.
- **Tooling fix (2026-09-10):** The storage smoke now uses `index`/`with` to treat
  omitted/null/empty volume maps as zero. Declared volumes still fail the guard;
  missing image configuration and inspection errors do not become successful
  checks. Regression cases reproduced the omitted/null failures before the fix.
  This makes the rollout's invocation-only workaround durable without changing
  runtime storage or requiring a deployment. The fast gate and unmodified-script
  real-Docker smoke passed; declared-volume and missing images failed before
  resource creation. Original evidence is in the
  [September 10 release evidence](./history/search-window-and-cleanup-rollout-2026-09-10.md).
- **Boundary:** The separately approved legacy named-volume cleanup reclaimed
  roughly 102 GB but does not fix this current path. Current anonymous-volume
  disk usage has not been attributed. See the
  [cleanup evidence](./history/storage-cleanup-2026-09-09.md).

### FF-087 — vision failure exhaustion discards the actionable cause

- **Status:** `validating`
- **Severity:** P2
- **Evidence:** September 4 produced 80 failed vision representatives and
  167 failed candidate outcomes after exact-copy propagation. All 167 durable
  details are JSON null. Worker logs show 319 60-second LLM request timeouts;
  229 activity completions arrived after timeout. The shared gateway also
  logged 97 Gemma admission waits exceeding its 60-second limit. See the
  [pre-rollout audit](./design/audits/pre-rollout-evidence-2026-09-08.md#ff-087-vision-failure-burst-and-missing-durable-cause).
- **Cause:** `onVisionDone` replaces every exhausted activity error with
  `vision_error` and nil detail. Fetch/probe/extraction, local admission,
  model failures, and Temporal timeout types cannot be distinguished from SQL.
- **Implementation (2026-09-08; deployed 2026-09-09 as `a7c9f53`):** Typed activity details now
  retain stage/class; Temporal-owned timeouts take precedence over earlier
  retry causes and retain a bounded subtype. New histories persist identical
  detail for representatives and exact followers; the version marker preserves
  old null payloads. LLM telemetry separates local waiting from HTTP time and
  queued from admitted calls. No schema, retry, prompt, or acceptance change.
- **Verification:** `make check` passed, including real-Postgres integration
  tests. Targeted race checks passed for vision activities, the LLM adapter,
  and workflows; documentation links and anchors also passed.
- **Acceptance:** Verify a natural terminal vision
  failure retains bounded detail and correlate admission/request measurements.
  Historical rows are not rewritten. Unit, workflow, serialization, and
  Postgres regressions cover the contract. See the
  [decision](./decisions/2026-09-08-vision-failures-retain-stage-and-timeout-kind.md).
- **Natural evidence (2026-09-10):** Bruno Damiani 49′ retained a terminal
  `model_request/timeout` cause; its event still surfaced other assets. The
  [MLS audit](./design/audits/mls-search-recovery-2026-09-10.md) records the event
  and timestamp. Admission/request correlation and other subtypes remain open.
- **Boundary:** Diagnosis alone does not fix saturation. FF-037 owns the
  work-lane/admission follow-up; shared gateway changes need a Control handoff.
  Do not bypass vision, globally extend deadlines, or replay old events as
  part of this diagnostic slice.
- **Control contract follow-up (deployed 2026-10-18 as `02f071a`):** Distinguish
  429 `capacity_exceeded` from generic limiting and unavailable 503 responses;
  preserve bounded request ID/status/code/retry guidance in the adapter and
  vision evidence. Valid transient `Retry-After` drives Temporal's next delay,
  never a client-side wait loop. INFO success logs and candidate-phase logs
  enable request-ID correlation. Regression tests cover SDK wire behavior,
  serialization, and exact followers. See the
  [boundary decision](./decisions/2026-10-17-control-errors-and-request-correlation.md).
  Production identity and health passed; natural request-ID correlation and
  transient retry-guidance validation remain pending.
- **Remaining timing boundary:** Control already logs admission `waited_ms`
  and backend dispatch `ms` by request ID. These are not pure GPU execution
  timings. Direct phase metrics here require a separately accepted Control
  response contract; requests ending before headers may lack an observable ID.
  Keep unknown values unknown and do not infer timings from aggregate averages.

### FF-088 — long-postponed fixtures never leave active polling

- **Status:** `confirmed`
- **Severity:** P2
- **Evidence:** Cincinnati–DC United `1490439`, scheduled September 5 at
  23:30 UTC, still polls every 30 seconds on September 8 with PST status,
  no events, and no terminal observation. Terminal grace does not apply.
- **October 9 evidence:** Cincinnati–DC United `1490439` and Levante–Athletic
  Club `1570389` now have NS status and future October 21 kickoffs at 23:00 and
  18:00 UTC respectively, but remain active and poll every 30 seconds. This is
  also a rescheduling/reactivation defect, not only an overdue-PST policy gap.
- **November 6 cutover inspection:** Five active rows repeat this pattern: one
  PST, one overdue NS and three future NS kickoffs after rescheduling. None had
  a playing status. The [ESPN carryover plan](./design/proposals/espn-native-runtime.md#cutover-gates-and-observed-carryovers)
  records exact IDs; source transfer needs explicit reviewed disposition, not a
  requirement to wait for zero processing-active rows. No repair was made.
- **Cause:** PST is considered `Live()` for short delays, with no bounded
  deferred policy. `Reschedule` has no runtime caller; moving the row to
  staging alone fails because past-kickoff activation and PST emergency
  activation would return it to active polling.
- **Required design:** Define deferred polling and reactivation across active
  polling, staging, and ingestion. Preserve the same fixture and resumption
  path; do not force-complete/delete it or introduce a new lifecycle state
  without an explicit need. Pin short delay, stale kickoff, future reschedule,
  resumed play, and existing-event cases before implementation.
- **Native implementation:** The default-off ESPN controller now uses six hours
  for genuinely never-started NS/PST, then staging plus intended fifteen-minute
  known-match refresh. Future reschedules stop fast readers; explicit play
  reactivates even with an obsolete kickoff. Monotonic play/history proof prevents
  false deferral of played fixtures. See [native ingestion](./orchestration/football-ingest.md).
  Legacy production behavior remains open until reviewed provider cutover.
- **Related, not identical:** The pre-fix FF-075 evaluator compared retained
  0–0 against repeated provider null scores and emitted the same anomaly every
  poll. The September 8 repair, deployed September 9 as `a7c9f53`, excludes
  only an empty unchanged PST scoreboard, preventing it from amplifying another fixture's warning. That
  classification fix does not change this polling/reactivation gap. See the
  [recorded observation and code trace](./design/audits/pre-rollout-evidence-2026-09-08.md#ff-088-and-ff-075-postponed-polling-pollutes-circuit-evidence).

### FF-089 — video-CDN denials still exhaust download retries

- **Status:** `confirmed`
- **December 26 — [attributed Firefox files](./decisions/2026-12-26-firefox-shared-media.md), not deployed.**
  A valid source post and media ID can qualify a shared root attachment.
  Reuse the same file across scans within one event execution. Apply the
  [migration and matched release](./deployment.md#compose-files) before
  checking distinct media, download reuse, unresolved posts and promotions.
  This does not resolve CDN access denials.
- **December 26 — [deferred Firefox files](./decisions/2026-12-26-firefox-deferred-media.md)
  [deployed as 17eab5e0](./deployment.md#compose-files).** All 568 anonymous metadata attempts in
  the [ten-goal sample](./testing.md#ff-109-natural-firefox-baseline) failed
  before CDN transfer. Validate later resolutions, unresolved closures and
  actual promotions on new events. CDN denials remain separate.
- **December 23 — [broadcast transfer control](./testing.md#ff-109-broadcast-transfer-control):**
  one fresh public MP4 downloaded and passed the hard filter. No separate
  metadata lookup ran. Neither metadata nor CDN denials are resolved generally.
- **December 23 — [dev acceptance](./testing.md#ff-109-dev-search-acceptance):**
  the first sampled lookup failed at metadata (403), not at the media CDN.
  All 11 follow-up sources were browser-local handles; no worker download
  test ran in the follow-up. Do not infer an MP4 from a blob or poster.
- **December 19 paired check:** All three promoted controls (fixtures
  `1650318`, `1650319`, `1650323`) failed cookieless tweet resolution with
  HTTP 403. All three retained public MP4s matched the original raw MD5
  (1,919,946; 789,568; 88,105,524 bytes). Only the last direct transfer
  needed a rerun after the initial 64 MiB test cap. No discovery or login ran.
  The deployed browser image supplies only tweet links. This does not
  establish availability for other clips or the cause of metadata denials.
- **Download sharing (workers `200cbadc`):** [In-flight sharing](./decisions/2026-12-23-share-in-flight-public-mp4.md)
  avoids repeating identical concurrent public-file work. It does not
  resolve a 403. Measure joins net of independent fallback after rollout.
- **Browser direct evidence (source only):** The [public rendition change](./decisions/2026-12-19-browser-public-renditions.md)
  passed the offline Firefox DOM cases, PostgreSQL round trip and workflow
  retry/recovery tests. No production rollout. Measure eligible
  files and actual downloads separately before enabling. Use 50–100
  authorized video candidates, unique by event and tweet ID, including
  partial results. Report direct versus metadata-only candidates, distinct
  event/file pairs, prefilters and confirmed transfers. Old permalink-only
  captures cannot establish the direct-file rate. Metadata-only
  candidates and generic CDN refusals remain unresolved.
- **December 18 metadata incident (workers fixed in `69ea627e`):** 555 candidates
  across 25 events recorded the old `geo_restricted` label. Of these, 408
  candidates (322 distinct tweets) belonged to 22 surviving events without
  video. This was a metadata 403, not proof of CDN geography. The
  [direct rendition change](./decisions/2026-12-19-twitter-native-renditions.md)
  found allowed MP4s for all 52 distinct native video tweets in five saved
  pages. One of four affected posts yielded a complete 720p download, one
  exceeded the test size limit, one lacked video and one returned CDN 403.
  December 19: batched lookups returned 308 of those 322 tweet IDs, including
  295 with eligible public MP4s. A targeted recovery selected 380 exact
  candidate IDs across the 22 events, retaining original outcomes and disabling
  both discovery sources. Twenty-eight rows without an eligible link stayed
  closed. All 22 checklists closed, with zero pending rows and zero metadata
  denials. Of 380 candidates, 273 failed duration/aspect checks, 31 had CDN
  denials (three explicitly geographic), 31 failed other validation and 45
  were accepted including duplicates. Six events had public clips; local
  frame review found two scoring sequences (Laborda and likely Thuram) and
  [four false placements](#ff-003--candidate-can-pass-without-exact-event-semantic-evidence).
  Check the first natural search receipt separately: a replay proves
  the downloader works but does not exercise live page decoding.
- **Severity:** P2
- **Evidence:** All 1,149 pre-rollout September `download_error` outcomes
  across 148 events are durably classified `cdn_download/forbidden`.
- **Disposition:** This is the previously deferred CDN recovery work, not a
  new failure introduced by the event-update rollout. FF-060's diagnostic
  fix is [validated and closed](./history/issue-closures-2026-09-08.md).
- **October 15 evidence:** Brunner's seven failed posts referenced two media
  objects, six CANAL+ references and one TNT reference. Fresh metadata worked,
  but both objects returned explicit `Geo Forbidden`; tested high/low MP4 and
  HLS paths were denied while an accepted same-family control worked. This
  identifies geographic denial for these samples, not every historical 403.
  Keita's separate missing-video result had only three pre-download rejects,
  with no CDN or OCR failure. See the [bounded investigation](./design/audits/cdn-and-discovery-gaps-2026-10-15.md).
- **Deployed October 16 as `6ffee6b`:** Recognize only a complete, bounded
  plain-text `Geo Forbidden` CDN response as typed `ErrCDNGeoRestricted` and
  persist terminal `rejected/cdn_geo_restricted` after one download attempt.
  Unknown or incomplete 403s retain all four attempts and FF-060 failure detail.
  Response inspection has byte/time bounds and retains no raw body or signed
  URL. See the [decision](./decisions/2026-10-15-explicit-cdn-geographic-denials.md)
  and [rollout record](./history/cdn-denial-rollout-2026-10-16.md). Health,
  identities, REST and retained playback passed; natural-denial proof remains.
- **Next investigation:** Preserve representative denial evidence, determine
  which remaining generic denials are recoverable, and test a bounded recovery
  path before changing their four-attempt policy. Do not infer cause from path
  family or assume cookies or variant fallback will work. Explicit geographic
  denial is not recovered by this classification. X search HTTP 429 belongs to
  FF-038, not this media-CDN issue.

### FF-075 — successful provider responses can destructively regress live state

- **Status:** `implemented` — guarded protection local; rollout and follow-ups remain
- **Severity:** P1
- **Observed:** On 2026-08-29, API-Football continued returning nominally
  successful active-fixture responses while event, score, and status state
  regressed across several unrelated fixtures. Ten confirmed events reached
  debounce zero, 26 public shares were revoked, and their Garage objects were
  reclaimed. The omitted state returned roughly 75 minutes later.
- **Original cause:** At the incident, the adapter did not validate envelope
  `errors`, `results`, paging, or exact requested-ID coverage; those wire checks
  have since shipped. Production still passes each freshly decoded fixture
  through the pre-guard path until the pending rollout. `last_polled_at` rejects
  response reordering but accepts a newer semantically corrupt snapshot. The
  three-poll absence debounce measures persistence, so persistent bad data was
  incorrectly treated as correction evidence.
- **Invariant:** Provider observations must receive a trust policy before any
  write. A systemic or isolated anomaly may not cast absence votes, regress
  canonical fixture state, remove events, destroy public assets, or complete a
  fixture. Polling and positive event discovery must continue so recovery and
  new real events remain observable.
- **Design direction:** Durable fixture/provider evidence must govern writes
  without stopping polls. The September 16 proposal revision replaces the
  original combined circuit-state table with independent availability,
  freshness, and consistency causes. Mutation policies remain `trusted`,
  `positive_only`, and `rejected`; they are not health labels. Cause-specific
  recovery must preserve unresolved fixture conflicts after broader recovery.
  Durable collection and the cross-writer atomic enforcement boundary are now
  implemented locally.
- **Implementation order:** Wire validation and the shadow evaluator have
  shipped, and the shadow corpus has been reviewed. The local collector and
  guarded writer now precede an approved migration/rollout. Dedicated telemetry,
  audited operator controls, raw correction evidence, and search recovery remain
  follow-up work. Do not wrap the fetch in an in-memory breaker that suppresses
  calls.
- **Implemented locally (2026-08-29):** The typed fixture wire contract now
  rejects invalid envelopes, paging, identity, scores, event presence, and
  exact by-ID coverage before reconciliation. A pure provider-independent
  evaluator compares the stored pre-write snapshot with each validated
  observation; ActivePoll aggregates and logs typed shadow verdicts. The
  evaluator does not alter mutations, and no circuit/quarantine state exists
  yet. Review live shadow evidence before the migration and enforcement slice.
- **Production checkpoint (2026-08-30):** Commit `fe7db30` passed the immutable
  rollout and release-identity verification. The shadow evaluator is now
  collecting natural provider observations; enforcement remains intentionally
  absent until that evidence is reviewed.
- **Shadow audit (2026-08-31):** The first live corpus contained four genuine
  regression episodes and exposed normal halftime resets, correction
  continuation, scorer replacement, typed fetch provenance, and isolated
  rejection gaps. The branch now repairs those non-enforcing classifications
  and pins the exact observations as tests; the complete engineering gate
  passes. Deploy the repair and run one more live shadow window before the
  durable enforcement migration. See the
  [focused audit](./design/audits/provider-integrity-shadow-2026-08-31.md).
- **Shadow-repair rollout (2026-08-31):** Release `424ce66` deployed after its
  full engineering gate passed. Both workers, API, and Twitter exposed the
  exact release identity; API and workers verified schema hash `d4691198111b`.
  Enforcement remains absent while the repaired evaluator collects one more
  natural match window.
- **Second shadow window (2026-09-08):** Reviewed. Stable postponed null-score
  observations repeatedly compare against retained zero scores and can combine
  with unrelated anomalies to recommend a global restriction. The exact
  Cincinnati input and a two-fixture aggregate are in the
  [pre-rollout audit](./design/audits/pre-rollout-evidence-2026-09-08.md#ff-088-and-ff-075-postponed-polling-pollutes-circuit-evidence).
- **Second shadow repair (2026-09-08; deployed 2026-09-09 as `a7c9f53`):** An unchanged
  non-terminal PST observation with zero/null scores, absent clocks, and no
  event evidence no longer reports score clearing. Monitor includes pending,
  anonymous, and removed history plus untracked provider events in that
  evidence. Nonzero scores, played clocks, missing confirmed events, cleared
  names, and identity/phase changes keep their existing rules. Regression tests
  pin the exact input, repeated refresh, and isolated/global aggregate boundary.
  Thresholds, score storage, polling, and enforcement mode remain unchanged.
  See the [decision](./decisions/2026-09-08-postponed-score-absence-is-not-play-regression.md).
- **Repair verification:** `make check`, targeted domain/Monitor/workflow race
  checks, and changed-document link/anchor checks passed. The new reproduction
  tests failed against the old classifier before the repair.
- **Rollout:** The 22:00 UTC active poll completed with two tracked fixtures,
  including postponed Cincinnati–DC, and a trusted aggregate with no regression
  or fetch errors. Enforcement remains off. See the
  [release evidence](./history/storage-and-diagnostics-rollout-2026-09-09.md).
- **Stalled-feed incident (2026-09-16):** Barcelona fixture `1570385` still
  reported `2H`, 65′, 4–2 at 21:23 UTC, about twenty minutes after its 65′ goal
  first reached us. Direct by-ID and live endpoints returned HTTP 200 with no
  errors; three other fixture feeds demonstrably progressed. The user reported
  a later goal that the API had not supplied. The evaluator has no freshness
  history and did not flag Barcelona; `trusted` only means no implemented
  regression rule fired. Recovery time and actual clip loss remain unknown.
  See the [incident evidence and resume checklist](./incidents/2026-09-16-api-football-stalled-fixture.md).
- **Design pass (2026-09-16):** Proposed 3-minute interior-clock staleness,
  10-minute boundary warnings, distinct-fixture correlation, and cause-specific
  recovery. These are initial policy choices, not calibrated guarantees. The
  code trace found pre-check active writes, post-write aggregation, all-failed
  fetch exits, ingest/staging bypasses, and missing raw correction evidence.
  Enforcement must cover all provider writers and commit each fixture's plan
  atomically. Preserve bounded terminal grace for never-reported events rather
  than restoring permanent score-parity gates. A separate proposed incident
  recovery window has a 90-minute cap; ordinary Twitter searches stay unchanged.
- **Policy/test slice (2026-09-16, local):** Added pure freshness, distinct-onset
  correlation, cause-specific recovery, and policy-composition helpers. Tests
  pin exact thresholds, observation gaps, phase changes, repeated/frozen
  successes, duplicate receipts, rolling recovery, and direct recovery into FT.
  Monitor and real-Postgres characterization reproduce unsafe current writes;
  these are not enforcement tests. The later collector slice below wires these
  helpers into new poll histories. See the [test ledger](./testing.md).
- **Verification:** Provider-integrity, Monitor, and workflow short suites pass
  with the race detector; targeted real-Postgres boundary, ownership, and
  completion tests pass. Targeted vet and pinned lint pass. No production
  operation, schema migration, or deployment was performed for this slice.
- **Durable collector (2026-09-16, local):** Three internal tables persist typed
  clock/phase/observation cursors, independent causal baselines, provider scope
  and recovery, and fourteen-day compact poll receipts. Failed fetch attempts
  remain visible after successful retries. A versioned pre-reconciliation
  activity handles all-failed fetches; old histories retain their path. Receipt
  retries do not count as new probes, and late results cannot overwrite current
  state. Canonical rows, event votes, public recency, and cleanup are unchanged.
  See the [ledger](./provider-health.md) and
  [decision](./decisions/2026-09-16-provider-health-evidence-survives-polls.md).
  The production migration, commit, and rollout remain pending. Already-removed
  event generations need explicit recovery handling; do not invent a second
  identity matcher to clear their retained missing-key causes.
- **Atomic enforcement boundary (2026-09-16, local):** A shared guarded
  repository now covers active reconciliation, passive staging, and daily
  ingest. It composes provider, fixture, and local policy under provider and
  fixture locks; verifies exact active-poll health and canonical baselines; and
  commits fixture fields, event operations, debounce votes, audits, downstream
  checklist rows, and completion in one transaction. A fourth table stores
  retry-safe mutation results. External Temporal/NATS/Garage work remains after
  commit. New Temporal histories use `provider-mutation-guard-v1`; old histories
  replay their recorded path. See the
  [decision](./decisions/2026-09-16-provider-policy-and-mutations-share-one-transaction.md).
- **Enforcement verification:** Disposable-Postgres tests replay the August
  score/status/event regression, require positive event insertion while
  destructive changes are suppressed, roll back a late invalid audit, prevent
  ingest bypass, commit staging activation with its audit once, and reject a
  health assessment whose canonical baseline changed before commit. Focused
  domain/Monitor/ingest/workflow suites pass. The full scenario corpus also
  passes through the guarded path: pending and stable events both support a
  score-coherent goal cancellation, while only stable disappearance contributes
  outage evidence. Completion grace starts after coherent terminal evidence
  resumes, and the harness closes only pre-registered downstream checklist
  rows. Final review also pins receipt-preserved frontend notifications,
  retained missing clock data, winner derivation after restricted score gains,
  and incident recovery against the original event inventory. See the
  [verification checkpoint](./provider-health.md#verification-checkpoint--september-16).
- **Collector verification:** All repository package suites, full disposable
  Postgres/scenario suites, focused race checks, vet, and scoped lint pass.
  The exact staged snapshot also passed unchanged `make check` from a clean
  temporary export. The original workspace's gitignored scratch programs with
  duplicate `main` functions were left untouched. See the
  [verification checkpoint](./provider-health.md#verification-checkpoint--september-16).
- **Schema prepared (September 17 UTC):** Approved `make migrate-prod` from
  `89d1d7c` applied exactly the two provider-health/receipt migrations. Ledger,
  schema hash, and four tables were independently verified; old application
  processes stayed running and polling until the application rollout below. See the
  [migration checkpoint](./provider-health.md#production-schema-checkpoint--september-17-utc).
- **Shadow rollout (September 17 UTC, deployed `abfea7a` at 02:35):** Worker-only
  `PROVIDER_INTEGRITY_MODE` defaults to `shadow`; all three writers record
  recommendations/limited operations separately from actual committed effects.
  Atomicity, baseline guards, and retry receipts remain active. No new migration
  is required. Cross-mode retries preserve the original decision. See the
  [rollout decision](./decisions/2026-09-17-provider-policy-starts-in-shadow.md).
  Full `make check`, storage/permission smokes, health/identity, and natural
  active-poll receipt checks passed; see the
  [release evidence](./history/provider-shadow-rollout-2026-09-17.md).
  First review item: rescheduled Cincinnati–DC `1490439`, active `NS`, repeats
  `populated_field_cleared` for retained zero scores versus provider null scores
  with no clock/events. The current exception is `PST`-only. Review this possible
  false restriction without coupling it to FF-088's polling-policy repair.
- **Kane missed-penalty loss (2026-09-26):** England–Spain fixture `1528891`
  first reported Harry Kane's 54′ missed penalty at 20:00:30 UTC; it stabilized
  at 20:01:30 and briefly had public clips. The provider then omitted that
  event. At 20:02:00, 20:02:30, and 20:03:00 the shadow policy recommended
  `positive_only` and explicitly listed its absence vote for suppression, but
  the applied `trusted` writes drove debounce to zero. At 20:03:00 the event
  and four shares were marked removed and all four Garage objects were
  reclaimed. The same provider event reappeared at 20:14:00 as a new immutable
  event `ae07e84d-dc51-4ceb-84bd-40a9766844b0`. Its search workflow started
  at 20:15:00 with a fixed earliest-tweet boundary of 20:11:00, excluding the
  original near-20:00 clip posts; it had no public share after its first search.
  By 20:18:30, four usable searches had produced five new public shares from
  later candidates, but the original event and share links remained tombstoned.
  Fixture health still recorded `confirmed_events_missing` at 20:15:00 because
  the original missing key remains unresolved. The persisted
  `removed_reason=var` is our generic absence label, not evidence of an
  explicit VAR ruling. Accepted candidate posts describe a real missed kick;
  confirm any later official correction before treating this as a settled false
  removal. This natural case demonstrates both the cost of shadow-only
  enforcement and the search-window consequence of reinsertion; retain it in
  the pre-enforcement and recovery review corpus.
- **Next:** Review at least one complete match window, including natural
  active/staging/ingest observations, restriction scope, false restrictions,
  and cause-specific recovery. A quiet window alone does not validate recovery;
  enforcement requires a separate decision and approval. Search-window recovery,
  raw correction evidence, operator controls, and dedicated health metrics can
  follow separately; FF-038 quota scheduling, FF-088 deferred polling, and
  FF-081 ranking remain separate.
- **Design:** [Provider health and reconciliation protection](./design/proposals/provider-integrity-circuit-breaker.md).

### FF-076 — scorer name without provider ID is treated as anonymous

- **Status:** `confirmed`
- **Severity:** P1
- **Observed:** Fiorentina–Frosinone fixture `1550100`, Frosinone 38′ goal,
  event `d93cbb8a-33e0-47b2-a0e1-973731550828`, first observed
  2026-08-29 17:12 UTC. API-Football supplied
  `player.name="Gabriele Bracaglia"` but `player.id=null`. Production stores
  that name, yet the event remains `512_unknown_goal_1`, debounce 0, with no
  downstream workflow. The read API emits `player:null`, so the portal also
  hides the available name. Frosinone's Antonio Raimondo searches belong to
  separate 26′ and 68′ goals.
- **Cause:** `event.Player.Known()` requires both ID and name. That one predicate
  currently controls identity completeness, debounce eligibility, discovery,
  public DTO population, recency, placeholder deletion, and completion. A
  usable name with a missing provider ID is therefore treated exactly like no
  scorer evidence.
- **Impact:** Unless the provider later adds an ID before fixture retirement,
  this real named goal never runs the required 15-search discovery workflow.
  It can retire after terminal grace because a debounce-0 placeholder is
  intentionally non-blocking.
- **Required design:** Separate at least `Searchable` (nonblank player name)
  from provider `Identified` (ID plus name). A name-only event should be able to
  debounce, search, emit its name publicly, and block completion while work is
  pending. The implementation must also define stable identity when a later
  provider ID arrives, so refinement cannot create a duplicate event/workflow
  or reuse a natural key incorrectly. The API DTO must represent a present
  player name with nullable ID instead of collapsing the whole player to null.
- **September evidence:** Four additional named goals with missing IDs never
  searched: Wrede 34′ (HEBC–Dortmund), Bayo 34′ and 53′ (Udinese–Venezia), and
  Mamadou Kone 54′ (Lens–Lorient). Exact IDs are in the
  [pre-rollout audit](./design/audits/pre-rollout-evidence-2026-09-08.md#existing-failure-classes-and-coverage-gaps).
  This reinforces the separate identity-v2 proposal; the event-update rollout
  does not change matcher or identity behavior.
- **Prior-decision boundary:** The 2026-08-05 placeholder decision rejected a
  noisy team-only fallback for events with no scorer. This event does have a
  player search term, so that rationale does not apply. Do not weaken searches
  to team-only queries as the fix.

### FF-077 — frontend interprets provider status and clock taxonomy

- **Status:** `validating`
- **Severity:** P2
- **Observed:** `ReconcileFixture` treated every status-code change as a
  structural invalidation. `1H -> HT`, `HT -> 2H`, and extra-time breaks
  therefore triggered `fixture.update` and a complete frontend refetch instead
  of updating the right-hand indicator inline. Vedanta Systems separately maps
  API-Football codes for playing/finished/upcoming/deferred grouping, clock vs
  status display, penalty formatting, winner highlighting, and deferred labels.
- **Cause:** Found Footy exposed provider facts but not its product
  presentation. The monitor returned independent `ClockChanged` and
  `Structural` booleans, while the `fixture.clock` subject was too narrow to
  carry a frozen-clock status transition. The BFF also discards the IDs already
  present in `fixture.update` and converts the signal to a full-window refresh.
- **Invariant:** Found Footy is the sole API-Football status interpreter. REST
  and inline NATS use one derived projection:
  `presentation_state`, `clock`, `status`, and `display`. Consumers render the
  selected generic value and group by presentation state; they do not maintain
  provider-code sets. Found Footy's processing state remains separate.
- **Implemented locally (2026-08-30):** `internal/contract/fixturepresentation`
  derives the shared REST/NATS projection. Monitor emits one typed action:
  `status`, `update`, or no-op. `fixture.status` replaces
  `fixture.clock`; `fixture.update` remains an ID-only targeted invalidation.
  `1H -> HT -> 2H` and `ET -> BT -> ET` stay inline, while `NS -> 1H`,
  `2H -> FT`, `P -> PEN`, and `PST -> NS` require a snapshot.
- **Production checkpoint (2026-08-30):** Found Footy release `e26966a`, shared
  schema `fb04fee`, and Vedanta Systems `81db099` deployed together. The public
  snapshot exposed one fixture collection with the four-field projection, no
  legacy buckets or nested elapsed value; portal health and the BFF production
  NATS subscription passed. No legacy producer path remains. Natural match-day
  validation still owes an inline period transition, a targeted fixture
  refetch, and a targeted video replacement.

### FF-078 — repeated-source evidence prunes public singleton clips

- **Status:** `validating`
- **Severity:** P3
- **Product rule:** A timestamp-verified active clip with popularity at least
  three suppresses all popularity-one clips for its event. An unverified clip
  at the same threshold suppresses only unverified popularity-one clips; it
  cannot hide a verified singleton. Popularity-two clips remain visible.
- **Implementation:** `ListLiveForEvents` derives the rule from each event's current live
  set before assigning contiguous public ranks. Suppressed assets and shares
  remain durable, active, and directly resolvable. The behavior is reversible
  if a threshold clip leaves the live set. No schema, workflow, or frontend
  implementation changes are required.
- **Production checkpoint (2026-08-30):** Release `1da93e1` deployed with both
  workers, API, and Twitter exposing its exact identity. A read-only scan found
  304 suppressed singletons across 166 events while all 942 live durable shares
  remained stored. Targeted REST reads returned one contiguous rank-1 verified
  clip for both currently affected 2026-08-30 events: T. Muller at 40′
  (`popularity: 7`) and A. Pellegrino at 70′ (`popularity: 3`). Each event's
  unverified popularity-one alternative remained durable but absent from the
  projection.
- **Quality-review checkpoint (2026-09-19):** The read-only
  [presentation audit](./design/audits/video-presentation-planning-2026-09-19.md)
  reconstructed the rule across 590 events with playable selected roots. It
  found 425 hidden roots across 233 events; 418 have no direct selected clip
  that satisfies the experimental stable-offset containment rule. Eighty of
  the hidden roots are timestamp-verified. This does not prove that every root
  contains useful independent footage, but it proves that event-global support
  is not a redundancy test. Production remains unchanged while FF-081 settles
  quality-first ordering and direct-cover presentation policy.
- **Completion condition:** Verify that the next natural threshold-crossing
  popularity bump emits `event.update` and causes an already-open consumer to
  replace the event with the newly pruned, contiguous list.

### FF-079 — shareless fixture retention destroys failure evidence

- **Status:** `validating`
- **Severity:** P1
- **Observed before FF-079:** The daily IngestWorkflow ran retention at 00:05 UTC with a
  hardcoded 14-day cutoff. `PruneCompleted` hard-deletes every completed
  fixture older than that cutoff when no `video_shares` row exists below it.
  The fixture delete cascades through events, candidate observations,
  downstream-workflow records, and assets. "No share" therefore means only
  that no candidate entered the public clip set; it does not mean that the
  fixture contains no operational or product evidence.
- **Production evidence:** A read-only 2026-08-30 audit of the next eligible
  set found two shareless fixtures. Liverpool–Como (`1550631`) contains no
  events or candidates. Tottenham–Hoffenheim (`1598622`) contains five events
  and 36 rejected candidate records. The current policy treats both fixture
  hierarchies identically and would permanently erase the latter failure
  corpus on the next eligible retention pass.
- **Cause:** Retention uses public URL existence as the root-row durability
  test. That is sufficient to decide whether deleting a share would produce a
  `404`, but it is not sufficient to decide whether fixture, event, search, or
  validation history has durable value. The policy systematically retains
  successful discovery histories while deleting failures, biasing the corpus
  used to improve search and validation.
- **Accepted contract:** Separate four independent concerns:
  1. The unfiltered public snapshot includes active and staging fixtures plus
     at least the most recent 14 distinct fixture-bearing completed dates. The
     cutoff is a read-model rule, not a delete boundary. Its canonical date
     basis must match the presentation consumer; do not silently replace it
     with elapsed `14 * 24h` time.
  2. Media remains available while its fixture is inside that public window.
     After the fixture exits, shares become durable `410` tombstones and
     Garage bytes are reclaimed.
  3. Fixture, event, candidate, validation-outcome, and workflow rows remain
     durable. Do not cascade-delete the fixture root during routine retention.
     Any later audit-data expiration requires measured growth, its own explicit
     policy, and a narrower deletion/archive boundary.
  4. Every minted share row remains indefinitely so a known public URL never
     changes from `410` to `404`.
- **Former reclaim durability gap:** `ListReclaimableEventIDs` selected an
  event through a non-removed share. `DestroyEvent` removes shares before it
  deletes Garage objects. If object deletion exhausts its Temporal retries,
  the removed share can keep the event off the next daily worklist even though
  bytes remain. An asset created before public share placement is also not a
  share-derived work item. Share state is therefore not durable proof of byte
  reclamation.
- **Implementation:** Routine retention no longer exposes or calls a fixture
  delete. `PUBLIC_HISTORY_COMPLETED_FIXTURE_DATES` defaults to 14 and is shared
  by API and worker profiles. Snapshot and search select all staging/active
  fixtures plus the newest N distinct completed UTC kickoff dates in one SQL
  statement. Request assembly batches fixtures, events, discovery state, and
  clips. The media planner selects events through unreclaimed assets below the
  same cutoff. `DestroyEvent` stamps `video_assets.object_reclaimed_at` only
  after each successful Garage delete; later attempts select only unstamped
  objects regardless of share state. The old Temporal activity name remains
  replay-compatible. FF-024 still owns abandoned `staging/` objects, while
  FF-072 owns final objects that never acquired a database owner.
- **Regressions:** Prove that an old shareless fixture with rejected
  candidates and an old empty fixture both retain their rows; an unshared
  asset is reclaimed without deleting its audit hierarchy; a shared asset
  produces a removed share plus a reclaimed object marker; a partial Garage
  failure leaves only failed assets eligible for retry; and the unfiltered API
  window is bounded without affecting targeted retained-row lookup or direct
  share resolution.
- **Production checkpoint (2026-08-31):** Migration
  `20260830_01_separate_retention_lifecycles.sql` and release `424ce66`
  deployed successfully. The migration added only the nullable reclamation
  marker, its temporal check, and three partial lookup indexes; it deleted or
  rewrote no application rows. The migration runner and every database-backed
  application process verified schema hash `d4691198111b` before serving.
- **Completion condition:** Verify that a natural expiry preserves SQL history
  while reclaiming only media outside the public window, including a durable
  retry after any partial Garage failure.

### FF-080 — recurring superseded MD5 can fail accepted-candidate placement

- **Status:** `implemented`
- **Severity:** P1
- **Observed:** On 2026-08-31, Raphinha's 19′ event in Barcelona–Rayo
  (`75288d5d-5af7-474d-b5e5-cb511ccb9405`) rediscovered bytes whose
  deterministic asset already existed but had been superseded. Recovery had
  restored only live assets, so the workflow classified the MD5 as new and
  `CommitClipPlacement` correctly refused to make the retired asset live
  again. The activity exhausted retries and restarted the workflow. A later
  live winner happened to arrive, after which the same candidate could receive
  duplicate credit; without that arrival the checklist could have remained
  open.
- **Cause:** Asset identity is deterministic on `(event_id, md5)`, but the
  in-memory exact set forgot every MD5 when its asset left the active share
  set. Supersession changed the public representative without preserving the
  retired exact variant as an alias of that representative.
- **Invariant:** Every accepted persisted MD5 represented in an event's active
  dedup set has one live canonical root. Rediscovering any variant in that
  root's supersession history must credit the live root through the normal
  atomic placement transaction. It may not recreate, reactivate, or place
  against the retired asset.
- **Implementation:** `LoadEventAssets` now follows each event asset's
  `superseded_by` chain, fails closed on a cycle or cross-event edge, and
  returns aliases only when the terminal root is an active public asset. New
  EventWorkflow histories restore that map and redirect all aliases whenever
  placement supersedes a loser. A known variant skips repeated hash/vision but
  still commits candidate attribution, popularity, derived rank, cleanup, and
  `event.update` invalidation against the live root. The Postgres live-winner
  guard remains defense in depth. The command change is gated by
  `ff-080-canonical-exact-alias`.
- **Regressions:** Activity tests cover live-root restoration through a retired
  variant and explicit three-node cycle rejection. Workflow coverage
  rediscovers a retired MD5, requires placement against the restored live root,
  and permits no hash or vision call.
- **Completion condition:** Release the worker change, verify one natural
  recurring retired variant credits its live root without workflow restart,
  and separately repair the one known legacy supersession cycle after an
  explicit production-data approval. See the
  [decision](./decisions/2026-08-31-exact-variants-follow-live-canonical-asset.md).

### FF-081 — pairwise quality policy is not a stable cluster order

- **Status:** `confirmed`
- **Severity:** P2
- **Observed:** Production contains one three-asset supersession cycle on K.
  Danso's 67′ Tottenham–Charlton event
  (`fa9af5bb-f842-47df-9ecf-cd44c16d0e75`). Under the current comparator,
  the 8.4 s clip beats the 8.9 s clip on density, the 10.1 s clip beats the
  8.4 s clip on duration, and the 8.9 s clip beats the 10.1 s clip on density.
  The cycle predates FF-066. Direct resolution fails closed at its bounded
  traversal guard; a separate active share keeps the event visible.
- **Cause:** `IsUpgrade` is a thresholded pairwise relation, not a total order.
  Selecting the best member by folding it over `matchAssets` can therefore
  depend on current evidence order. A dHash bridge may consolidate several
  incumbents onto a winner that another arrival order would not select.
- **Current boundary:** FF-066's event-locked transaction requires the selected
  winner to be live and prevents the old compatibility sequence from creating
  another persisted cycle. It does not make keeper quality order-independent.
  FF-080 prevents recurring exact variants from exercising a retired winner;
  it deliberately does not change public keeper policy.
- **Urgent correctness slice:** [FF-092](#ff-092--losing-bridge-retires-a-kept-clip-that-the-winner-does-not-match)
  now has a concrete Mastantuono second-goal loss: an incoming bridge lost,
  but two nonmatching incumbents still consolidated. The bounded placement
  correction is implemented locally, independently of this issue's unresolved quality and
  public-set policy; no further crop or model benchmark is needed for it.
- **Research checkpoint (2026-08-31):** The read-only retained corpus contains
  1,815 assets and 376 reconstructed match/supersession components. Only the
  legacy Danso component has a quality cycle. Fifty-four components contain a
  dHash bridge and twelve remain arrival-sensitive under exhaustive or 100,000
  deterministic replay orders. Component-anchored bands do not remove that
  topology sensitivity. Strict ordering misses 38 current terminal sets;
  fixed logarithmic bands disagree with 17 anchored winners. Even the best
  bounded log-linear fit reverses 11 acyclic historical supersessions and
  chooses five non-terminal component winners.
- **Rejected direction:** Do not persist a transitive perceptual cluster or
  collapse full dHash connected components. Visual review found both true
  subset duplicates and distinct broadcasts/edits in the same connected
  graphs, plus FF-003 false-semantic clips connected through shared broadcast
  segments. Transitive closure would trade extra videos for false data loss.
- **Current work:** Keep the current production comparator. The read-only
  audit command now emits one stable row per direct dHash match with separate
  `dedup_decision` and `quality_winner` labels plus cadence, compression,
  completeness, resolution, source, and topology evidence. FF-082 retains
  frame rate for new assets; old corpus rows remain unknown. The prioritized
  review classified every arrival-sensitive component that still had visible
  bytes and five retained threshold cases. Comparable duplicate bridge leaks
  favored the current keeper, while J. King proved that duration-first
  metadata can prefer a longer screen/player-chrome copy over a cleaner short
  copy. Cadence did not reverse a reviewed keeper. Ten accepted judgments now
  form an executable non-media corpus with full derived dHash sequences,
  retained metadata, human labels, and snapshots of current behavior. Tests
  replay current behavior without redefining it as the desired result.
- **Picture-quality pilot (2026-09-09):** The isolated OpenCV BRISQUE baseline
  completed two identical-score runs on ten saved clips and twenty generated
  control scenarios. Shared-action scoring agrees with the Adams judgment and
  tentative Palacios-A/Mariano-B presentation preferences, but added noise
  improves its scores substantially; whole-clip/crop aggregation can reverse
  preferences. Do not adopt it as a standalone keeper score. Learned-model
  comparison is pending license-use confirmation. The same
  [report](./design/audits/video-picture-quality-2026-09-09.md) records today's
  Demirović hat-trick compilation replacing a dedicated third-goal cut: real
  overlap plus unrelated extra duration must not imply a better substitute.
  Palacios/Mariano replacement choices and all production policies remain open.
- **Coverage-policy checkpoint (2026-08-31):** `Match` now delegates to a
  behavior-preserving `BestAlignment` primitive that also returns left/right
  offsets, aligned frames, and tolerated gaps. The offline audit reports each
  side's contiguous aligned coverage and replays an explicitly experimental
  rule: 90% coverage is required to treat a presentation as covered, and a
  replacement may lose at most 10% in every available technical dimension.
  On the retained corpus, 538 of 1,051 direct edges are partial overlaps and
  the experiment keeps both sides on 674 edges. It rejects 454 of 661 prior
  supersessions that still match. The reviewed Mbappé 80′ collapse also
  appears partial under this measurement. This falsifies longest contiguous
  match coverage as a sufficient production substitution rule; no runtime
  behavior changed.
- **Stable-offset checkpoint (2026-08-31):** Aggregating every similar frame
  along the primary or sustained route's qualified offset recovers 237 former
  partial edges. With an experimental 80% bilateral coverage boundary and 75%
  full-overlap similarity floor, the corpus has 73 equivalent, 75
  left-containing, 602 right-containing, and 301 partial edges. The rule keeps
  both sides on 490 edges and rejects 329 of 661 still-matching historical
  supersessions. It also increases arrival-sensitive components from twelve
  to twenty, so directional pairwise substitution remains unsuitable as the
  public-set reducer. The reviewed Mbappé pair now classifies correctly as
  right-containing (84.2% of the short cut at 85.9% similarity). With its
  retained 30/50 fps evidence, the independent 90% per-frame compression floor
  still keeps both even though human review prefers the 1080p50 clip. Coverage
  and technical preference are now separate measured failures.
- **Cadence/direct-cover checkpoint (2026-08-31):** A second technical relation
  treats pixel area, reported cadence, and spatial bitrate density as
  independent evidence. It does not divide density by cadence. This changes
  the reviewed Mbappé outcome from `keep_both` to the accepted longer 1080p50
  winner. The historical production export cannot measure the wider effect
  because its frame-rate column is uniformly unknown; its pair counts remain
  identical to the stable-offset baseline. An exact direct-cover experiment
  then selected the smallest set for which every hidden asset has a selected
  direct substitute. It follows no transitive paths and solved every retained
  component exactly (largest size nine). The result selected 672 assets versus
  400 historical terminal assets, changed 223 of 376 components, and had 17
  equally small covers before the experimental exact-observation/asset-ID
  tiebreak. The solver removes arrival order, but the current evidence relation
  would expose far too many historical variants and its tiebreak is not an
  accepted product rule.
- **September checkpoint:** The
  [new audit](./design/audits/pre-rollout-evidence-2026-09-08.md#ff-081082083-quality-evidence-now-supports-the-next-review)
  exports the expanded corpus and preserves five natural cadence-comparison
  pairs, including never-public variants, outside ordinary media cleanup in a
  local research copy. The cadence-aware experiment changes 128 direct-pair
  decisions, but these are unreviewed predictions, not accepted winners.
- **Bounded review (2026-09-08):** The
  [five-pair review](./design/audits/video-cadence-review-2026-09-08.md)
  verified all ten saved files and replayed current/experimental outcomes.
  Every keeper has the same conspicuous watermark/framing family and more
  exact-MD5 observations than its losing copy; frequency alone preserves all
  five choices. Four win on duration; Palacios survives a tie despite cuts
  with different footage. El Khannouss's 60-fps encoding contains alternating
  near-repeated motion. The cadence experiment prefers Adams's cleaner copy
  but keeps both on the other four. Derived hashes and metadata now form a
  separate executable corpus; only Adams has a subsequent explicit user label.
- **Adams acceptance and cadence experiment (2026-09-08):** The user chose
  the shorter Adams copy as the sole keeper because it retains essentially all
  useful content and looks better. Its label is pinned independently of current
  behavior. The offline native-frame experiment detects factor-two repetition
  in three El Khannouss windows but none in the four Adams 60-fps windows.
  Controlled repeated, re-encoded, static, and interpolated motion demonstrates
  the distinction between repeat evidence and proof of native FPS. No runtime
  behavior changes. See the [results and limitations](./design/audits/video-cadence-review-2026-09-08.md#adams-acceptance-and-cadence-experiment).
- **Aligned-section checkpoint (2026-09-08):** The offline report now exposes
  each route's shared sections, unsupported edges/interior gaps, and supported
  versus span coverage beside unchanged quality predictions and human labels.
  Replaying both review corpora and 2,030 saved direct pairs confirms the
  Palacios partial-overlap and Mariano containment distinction. Adams and the
  accepted Mbappé keeper also show that stricter measured support must not
  become a new automatic replacement threshold. No runtime changes. See the
  [experiment and remaining boundaries](./design/audits/video-overlap-review-2026-09-08.md).
- **Quality-policy follow-up:** Agree replacement and presentation judgments for
  Palacios and Mariano before changing the technical-quality relation.
  The [content-tradeoff review](./design/audits/video-cadence-review-2026-09-08.md#palacios-and-mariano-content-tradeoffs)
  also identifies the keep-both interaction with FF-078 singleton pruning,
  public ordering, and single-credit popularity attribution. Retaining two
  roots alone does not guarantee two public clips. These are policy questions,
  not new accepted labels or runtime changes.
  Account for misleading encoded cadence, presentation defects, and the
  current format-level (not video-only) bitrate proxy. Do not change
  `IsUpgrade` or adopt direct-cover visibility until reliable presentation evidence
  resolves the FF-052 screen-detection gap. Any replacement must be a
  documented product policy, not fitted metadata weights. Separately repair
  the three legacy Danso edges onto the clear 62.159 s active winner after
  explicit production-data approval. See the [focused
  audit](./design/audits/video-quality-2026-08-31.md).
  Correct the offline report's unconditional legacy limitation labels: cadence
  and first-loss evidence are absent in old rows, not in every exported row.

- **Restoration checkpoint (2026-09-12):** The user agreed to start reversible
  selection: A must be reconsidered when A → C → B leaves selected B without
  direct replacement evidence for A. The new offline mode preserves both
  endpoints in all six saved Mastantuono arrival orders; FF-092 alone does so
  in four. Across 479 saved multi-node components, five first-observation-order
  final sets change; these are simulations, not confirmed production losses.
  General arrival dependence remains. The
  [audit](./design/audits/video-restoration-2026-09-12.md) records the full scope
  and the [proposal](./design/proposals/reversible-video-selection.md) separates
  overlap, replacement suitability and selected-set enforcement.
- **Implementation checkpoint (2026-09-12):** FF-093's accepted evidence and
  FF-081's pure planner plus atomic reselection repository are implemented.
  The new operation handles already accepted data,
  preserves share/clock identity, splits complete observed-source credit and
  records immutable previous topology with retry-safe receipts. Incomplete
  historical attribution returns a typed error instead of a fabricated split.
  See the [decision](./decisions/2026-09-12-restored-clips-keep-one-source-owner.md).
  Saved-data topology matches the experiment across 479 components and 1,490
  prefixes using explicitly synthetic acceptance/votes; PostgreSQL tests cover
  actual credit, visibility, retries, stale plans, rollback and removal.
- **Workflow integration (2026-09-12):** Incoming placement and reselection now
  share one transaction, with bounded real object checks, retry receipts and
  current-state recovery. The workflow replaces roots/aliases before publication,
  and exact recurrence does not double-increment the returned source count.
  Revocation shares the event lock; removed-event retries do not require staged
  bytes. Incomplete old attribution explicitly skips only graph repair, keeping
  ordinary accepted placement durable. See the
  [integration decision](./decisions/2026-09-12-selection-commits-with-incoming-placement.md).
  No never-public variant inherits its winner's clock. The user confirmed on September
  12 that FF-078 stays unchanged: restoration and independent content do not
  exempt a popularity-one keeper from the existing threshold/asymmetry rule.
  Test visibility from the recomputed credits, including a restored clip moving
  from one to two. This visibility question is settled, not an implementation
  blocker; credit assignment is now specified, while whole-video replacement
  suitability remains separate from the direct-support topology correction.
  A learned quality model is not a prerequisite for the topology correction.
  The selector is now wired behind a Temporal marker; review also adds the
  event-leading accepted-validation index to prevent unrelated-history scans
  during placement. Its index-only migration leaves evidence and votes unchanged.
  Targeted index/migration and saved-corpus checks pass. The complete PostgreSQL
  package rerun also passed with an explicit 30-minute budget and retained output,
  clearing the earlier ten-minute timeout without a source correction; see the
  [review verification](./design/audits/video-restoration-2026-09-12.md#review-correction-event-local-validation-lookup).
- **Support-scoring review (2026-09-12):** The user requested correct exact and
  assigned support semantics, independently of keeper quality and compatibility.
  The [offline historical audit](./design/audits/video-popularity-2026-09-12.md)
  reconciles 278 September 11 events and projects the actual local planner.
  Two restoration cases expose ambiguous support; conditional reassignment in
  Maitland-Niles changes singleton visibility without changing quality. The
  missing own validation remains unknown; this is not an approved repair.
  The initial review preserved one source owner and the current FF-078 threshold.
  Representative ownership remained separate from popularity feedback or an
  accidental old aggregate. No owner/quality policy was adopted in that review.
  The offline tool and regression tests are local only.
- **Direct-support comparison (2026-09-13):** At the user's request, compared
  exclusive assigned popularity with non-exclusive direct source support on
  fixed recorded and restoration-projected sets. In the 278 attributable
  events, conditional scores agree for 276. After restoration, Maitland-Niles
  changes from 31/1 to 31/6 and exposes one more clip; Mastantuono changes from
  27/9 to 22/19 without changing order. Missing own validation remains explicit;
  these are not safe historical repairs or proven display improvements. The
  [audit](./design/audits/video-direct-support-2026-09-13.md) records the counting
  semantics, evidence gaps and tests. This reopens discussion of the public
  score's meaning, not the graph foundation or keeper quality. The one-owner
  runtime policy was the baseline for this experiment; the subsequent decision
  below changes scoring, while FF-078 thresholds remain unchanged.
  The pending migration chain remains unapplied. Production is unchanged.
- **Direct support adopted (2026-09-13):** The user chose direct rather than
  assigned support. The local planner now counts accepted observations once per
  directly matching selected clip, independently of canonical alias routing.
  Scores overlap across clips and cannot be summed into unique event sources.
  Exact repeats, multi-keeper replacement, recovery and notifications use the
  existing combined transaction; quality and FF-078 are unchanged. Own acceptance
  is required, while missing/reclaimed source bytes do not erase retained evidence.
  Unknown attribution retains the explicit legacy fallback; deployment does not
  automatically rescore old events. See the
  [decision](./decisions/2026-09-13-popularity-counts-direct-support.md).
  No new fields are needed; a migration extends the receipt-version CHECK and
  updates column descriptions without rewriting scores or receipts.
  The complete race-enabled Go/integration suite, saved-corpus checks, build,
  vet and scoped lint pass. The saved comparison report remains byte-identical.
  Commit `8c836e0` and its four migrations were deployed on September 13; the
  [rollout record](./history/direct-support-rollout-2026-09-13.md) preserves
  execution and natural-acceptance evidence.
- **Presentation-planning checkpoint (2026-09-19):** The new read-only
  [quality-first report](./design/audits/video-presentation-planning-2026-09-19.md)
  separates technical quality, standalone context, direct replacement, and
  source recurrence. In the current snapshot, 42 event primaries are
  technically dominated by another root in the same reliability tier. Thirty-four
  remain honest duration/quality ambiguities; eight have one standalone
  metadata frontier and are bounded review candidates, not approved automatic
  replacements. The Raphinha 25′ event demonstrates the intended boundary: a
  hidden verified 1466×828 60-fps cut technically dominates the popular
  720p60 primary, but the latter has 19.9 seconds more context, so no primary is
  selected. Two longer 1080p roots lack both clock verification and a direct
  dHash anchor and remain manual-review evidence. Support does not choose
  quality, direct containment never follows a transitive path, and no runtime
  behavior changes.
- **Review-surface checkpoint (2026-09-20):** A fresh read-only corpus after
  normal retention still yields eight bounded primary-change candidates. The
  operator UI is now fixture-first and distinguishes selected roots, hidden
  roots, current public visibility and derived rank. The refresh found 360
  playable hidden roots without a direct selected substitute, confirming that
  FF-078 support pruning is not a redundancy relation. Review evidence is
  recorded in the [quality-first report](./design/audits/video-presentation-planning-2026-09-19.md#september-20-refresh).
- **Direct-coverage checkpoint (2026-09-20):** Exhaustive direct-offset section
  mapping confirms that graph coverage belongs after FF-078 eligibility and
  quality selection. Of 658 currently eligible roots, quality-gated full
  section-span coverage suppresses seven; allowances through one second add
  none, while a 1.5-second/10% rule adds only one clip with a 300-ms interior
  gap. No saved event needs several selected clips to cover one candidate.
  Human regressions keep both accepted distinct presentations and show Adams's
  content containment does not decide its preferred presentation. Retain the
  hard matcher routes, direct-support eligibility, and separation of content
  coverage from keeper quality. Production remains unchanged. See the
  [coverage evidence](./design/audits/video-presentation-planning-2026-09-19.md#direct-coverage-sweep--september-20).
- **Next:** Review the eight bounded primary candidates, the two long Raphinha
  clips, and representative eligibility-filtered ambiguous frontiers before
  accepting quality-first runtime ordering. The bounded coverage candidate is
  full direct section-span suppression after eligibility and quality gating;
  do not add uncovered-footage tolerance or apply simulated historical repairs.

### FF-082 — retain cadence as independent keeper-quality evidence

- **Status:** `validating`
- **Severity:** P3
- **Observed:** Before FF-082, `DownloadAndStage` probed and returned frame
  rate, but `clip`, `video.Asset`, and `video_assets` did not retain it. The
  retained FF-081 corpus therefore cannot
  distinguish a 30 fps encode from a 60 fps encode except indirectly through
  bitrate. The former `bitsPerPixel` helper name described bitrate divided by
  spatial pixels—bits per pixel per second—not per-frame density.
- **Boundary:** Presentation defects such as screen capture, editorial chrome,
  crop, and wrong-event footage remain FF-003/FF-004. Cadence is a narrower
  missing input and must not be treated as a proxy for those semantics.
- **Implementation:** Migration `20260831_01_add_video_frame_rate.sql` adds a
  nullable positive `DOUBLE PRECISION` column without rewriting old rows. New
  histories carry the existing ffprobe value through the
  `ff-082-cadence-metadata` marker, atomic placement, recovery projection, and
  asset domain. The old density helper is now named spatial bitrate density;
  its calculation and keeper threshold are unchanged.
- **Review contract:** The FF-081 direct-pair manifest exposes frame rate,
  spatial bitrate density, and derived bits per pixel per frame independently.
  Human labels decide both collapse and quality. No single field is treated as
  the answer.
- **Regressions:** Domain, activity, workflow-version, migration, Postgres
  asset/placement, and manifest tests cover nullable old rows and positive new
  cadence.
- **Production validation (2026-09-08):** Deployed before this audit. All 590
  accepted assets first seen in the September pre-rollout window retain
  cadence, including natural 30/50/60 fps values. Five approximately-60-fps
  variants and their 30-fps keepers are preserved locally for FF-081 review.
- **Remaining acceptance:** Natural cadence cases now have executable
  snapshots and a bounded source-frame review; user quality judgments remain
  open before changing `IsUpgrade`. Persistence itself has natural production
  evidence. See the
  [quality checkpoint](./design/audits/pre-rollout-evidence-2026-09-08.md#ff-081082083-quality-evidence-now-supports-the-next-review).
- **Decision:** [Video cadence is independent quality evidence](./decisions/2026-08-31-video-cadence-is-independent-quality-evidence.md).

### FF-083 — accepted losing variants disappear before quality review

- **Status:** `validating`
- **Severity:** P2
- **Observed:** Before FF-083, a distinct MD5 that passed vision but lost its
  first dHash/quality comparison never entered `video_assets`. Atomic placement
  credited its candidates directly to the selected winner and deleted staging.
  The retained FF-081 corpus therefore contained only former public winners,
  not every presentation the comparator rejected.
- **Impact:** Direct source-to-variant attribution, hashes, cadence, metadata,
  and reviewable bytes were lost. The remaining graph could explain later
  supersession between public roots but could not measure ordinary first-loss
  decisions, which biases keeper-policy research toward clips that once won.
- **Invariant:** Every vision-accepted distinct MD5 is one event-scoped asset
  node. Its `superseded_by` edge records only the direct committed placement
  decision. Candidate `observed_asset_id` stays on those exact bytes while
  `credited_asset_id` follows the live root. Graph connectivity is never
  transitive content identity.
- **Implementation:** New histories use
  `ff-083-accepted-variant-evidence`. The placement activity copies a missing
  observed variant to its deterministic asset key even when an incumbent wins;
  the event-locked transaction inserts the node and edge, records stable
  observation plus retry-idempotent root credit, and leaves exact-MD5 frequency
  derivable from candidate observations without overloading aggregate root
  popularity. Hidden variants receive no public share.
  Recovery reads every event asset for exact aliases. Immediate loser deletion
  is gone; FF-079 reclaims all event bytes after the fixture leaves the public
  window while SQL evidence remains.
- **Regressions:** Activity coverage proves a losing variant copy survives
  placement and retry without recopy. Postgres coverage proves node/edge,
  observed-versus-credited attribution, aggregate root popularity,
  public-root-only reads, and exact recurrence idempotency. Recovery includes shareless accepted
  variants. Migration and schema gates require the nullable correlated FK and
  partial lookup index.
- **Production validation (2026-09-08):** Deployed before this audit. The
  September window contains 184 accepted variants that never had a public
  share, with stable observed-versus-credited attribution. Five such variants
  and their keepers were downloaded from exact Garage keys; all ten sizes and
  MD5s matched. The full metadata/hash export and review manifest are saved.
- **Remaining acceptance:** Visually review the preserved natural pairs under
  FF-081; Adams now has a user label, but the other four pairs and a new keeper
  policy remain unaccepted. See the
  [preserved evidence](./design/audits/pre-rollout-evidence-2026-09-08.md#preserved-local-review-material).
  Historical first-loss variants cannot be backfilled.
- **Decision:** [Accepted variants form direct lineage, not perceptual clusters](./decisions/2026-08-31-accepted-variants-form-direct-lineage.md).

### FF-085 — asynchronous event completion has no live invalidation

- **Status:** `validating`
- **Severity:** P1
- **Observed:** Mbappe's 90+4′ missed-penalty workflow for Real Betis–Real
  Madrid on 2026-09-04 committed its final video update about 12 seconds before
  `MarkDownstreamComplete`. The API subsequently derived `phase=complete`, but
  no NATS message represented that last public projection change. More
  generally, a no-candidate event can remain `searching` until a full REST
  snapshot.
- **Cause:** `event.video` was named and invoked as a clip-set dirty signal even
  though it was the only asynchronous event-level invalidation lane. Workflow
  completion writes `event_downstream_workflows.completed_at` outside fixture
  reconciliation, so no later `fixture.update` is guaranteed.
- **Accepted contract:** Replace `event.video` with `event.update`, retain its
  `{event_id, fixture_id}` payload, and emit after both accepted placements and
  durable workflow completion. The consumer refetches and upserts the event;
  it recovers the parent fixture through a targeted fetch when absent.
  Provider-owned event additions, removals, and corrections remain
  `fixture.update`.
- **Implementation:** New histories use the `ff-085-event-update` Temporal
  marker and `PublishEventUpdate` for placement and completion. Existing
  histories preserve their command graph through the registered
  `PublishEventVideo` compatibility activity, which forwards to the current
  wire subject. Shared schemas and producer goldens use `event.update`.
- **Pre-rollout gates (2026-09-08):** Producer `dbc2a76` and shared schemas
  `fcfb28f` were committed. Consumer `ca1f8e5` passed its 38 tests, type-check,
  and both production image builds before the coordinated deployment below.
- **Production rollout (2026-09-08):** Found Footy `3723ce2` and Vedanta Systems
  `ca1f8e5` deployed together with zero active discovery workflows. Release
  identities, public REST, the production NATS subscription, and public SSE
  connection passed; natural completion delivery remains unverified. See the
  [rollout evidence](./history/event-update-rollout-2026-09-08.md).
- **Remaining acceptance:** The
  [coordinated hard cutover](./decisions/2026-09-08-event-update-uses-coordinated-cutover.md)
  is deployed, with no dual-subject consumer. Refresh already-open browser
  bundles and verify authoritative snapshot recovery. Prove a natural
  no-candidate event changes from `searching` to `complete` without a refresh.
- **Decision:** [Event updates own the asynchronous event projection](./decisions/2026-09-04-event-updates-own-async-projection.md).

### FF-086 — live event delivery cannot identify or recover a silent no-op

- **Status:** `validating`
- **Severity:** P1
- **Observed:** The same Mbappe event received many successful Found Footy
  `event.video` publications while the production BFF retained its wildcard
  NATS subscription, but the browser exposed the videos only after a date
  toggle forced a REST snapshot. Durable data and the API were correct.
- **Unknown boundary:** Neither the BFF nor browser records the successful
  NATS-receive, targeted-fetch, SSE-write, browser-receive, and React-apply
  sequence. The incident therefore cannot be assigned to one exact hop.
- **Known consumer defect:** The pre-cutover React handler replaced only an event
  already present in its fixture. If an earlier fixture hint was missed, every
  later event notification is silently discarded. Core NATS and SSE do not
  replay that missing hint.
- **Required work:** Vedanta Systems must upsert an event update, recover an
  absent parent fixture, and expose bounded counters or logs for each live-feed
  hop plus rejected/no-op client patches. Preserve full REST recovery on
  initial connection and reconnect. Do not infer that FF-085's completion
  signal alone explains or fixes this incident.
- **Frontend checkpoint (2026-09-08, agent-reported):** Consumer `ca1f8e5`
  implements event upserts, missing-parent recovery, stale-response protection,
  and bounded delivery diagnostics. Its 38 passing tests include real NATS/SSE
  and reconnect coverage. Natural end-to-end validation remains after the
  deployment below; the historical Mbappe incident's exact failed hop is still
  unproven.
- **Production rollout (2026-09-08):** Consumer `ca1f8e5` is now live with the
  matching producer. Public snapshot and SSE handshake passed, and the new
  BFF holds the production subscription. Event receipt through actual browser
  application remains the natural-match acceptance gate; deployment alone
  does not close the historical delivery investigation.

### FF-084 — event removal can leave or recreate pending candidates

- **Status:** `implemented`
- **Severity:** P2
- **Observed:** A read-only production audit on 2026-08-31 found 53 candidate
  rows still `pending` after their discovery parent had completed. Fifteen
  belonged to removed events and the newest was created that day. The other 38
  are older pre-FF-034 residue under `no_candidates`,
  `candidates_no_assets`, or `assets_surfaced`; none of the 53 carried an
  asset credit. This issue owns only the 15 removal-derived rows.
- **Cause:** `RegisterEventAbsence` marked the event removed and closed its
  downstream checklist in one transaction, then the monitor requested
  Temporal cancellation. It did not terminalize candidate rows. Cancellation
  is cooperative, so an observation or terminal activity already running
  could also commit after removal and create or restore a pending row.
  Historical replay preparation had the same reopen window.
- **Invariant:** Once `events.removed` is true, that event has no pending
  candidates. Removal, observation, ordinary terminal persistence, replay
  preparation, and accepted placement serialize on the event row. Terminal
  outcomes that committed before removal remain immutable; only pending or
  newly observed rows become `rejected/event_removed`.
- **Implementation:** Candidate observation and outcome writes now use one
  Postgres repository that locks the event before mutation. The removal
  transaction terminalizes all pending candidates before closing the parent
  checklist. A late writer retains its immutable evidence but commits directly
  as `event_removed`. Replay preparation rejects removed events, and placement
  uses the same helper without overwriting an earlier uncredited terminal
  verdict. Migration
  `20260831_03_terminalize_removed_event_candidates.sql` repairs only pending
  rows joined to removed events; it deliberately leaves the 38 unrelated
  historical rows for their owning recovery policy.
- **Regressions:** Postgres integration coverage proves removal closes pending
  candidates while preserving terminal rows, every late activity path remains
  terminal, removed events cannot enter replay, and the bounded migration does
  not touch a live event's pending candidate.
- **Completion condition:** Apply the data migration, release the worker, then
  verify removed events have zero pending candidates and that a natural late
  cancellation records `rejected/event_removed` without reopening its parent.

### FF-003 — candidate can pass without exact-event semantic evidence

- **Status:** `confirmed`
- **Severity:** P1
- **December 19 FF-089 recovery:** Bayern–Bremen fixture `1650318`,
  Upamecano 66′. Two posts naming the player supplied the same clockless
  6.8-second clip. Sampled footage shows a celebration, not the goal.
  Restoring download access and finding multiple matching posts cannot prove
  that a clip depicts the scoring play. In contrast, the Laborda 62′ clip
  in fixture `1650323` showed the correct match, score transition and replays.
  The same recovery exposed an identical clockless stadium shot at Ortega
  Conde 55′ and 60′ (`1650322`), and a reaction close-up for Bonny 83′
  (`1650319`). Count real goal footage separately from successful placement.
- **November 24 backfill:** [FF-112's replay](./operations/liverpool-united-backfill-2026-11-24.md)
  promoted newer clock-unverified footage while trying to reach Sunday's goal.
  Sampled media confirms a Uruguay talk show, old Newcastle football, Saudi
  celebrations and a tennis reaction. These pass generic football/frame votes
  without establishing the exact event. No automatic repair or new rejection
  policy follows from tweet text alone.
- **Observed:** Lens–PSG fixture `1546791` on 2026-08-16,
  Barcelona–Al Ahly fixture `1604797` on 2026-08-19, and Atletico
  Madrid–Malaga fixture `1570334` on 2026-08-19.
- **Invariant:** A candidate should not surface as footage of an exact event
  solely because a broad team/player term, generic football imagery, or a
  matching scorebug clock passed independently. Stronger evidence that the
  media depicts another event, an edited substitution, or a non-match meme
  must prevent exact-event attribution. The same genuine clip may legitimately
  represent multiple events; cross-event reuse is not itself a defect.
- **Cross-event evidence:** Tweet
  `https://x.com/FH4A/status/2089071008082784644`
  (`md5=059e019aafd963d208782d35e8d1eb12`, 11.9 seconds) was promoted as
  unverified for both Thauvin's 32′ goal and Antonio's 39′ red card. Its Arabic
  text explicitly describes Antonio's red card. It appeared immediately after
  that event and Antonio's `(antonio OR Lens)` search found it on attempt 1.
  Thauvin's older `(thauvin OR Lens)` workflow found it on attempt 8 through
  the generic `#lens` match. With no readable broadcast clock, both workflows
  accepted it as unverified.
- **Edited-event evidence:** Gordon's missed-penalty event
  `51fcd0ba-fe31-4164-bd7d-676149341652` promoted tweet
  `https://x.com/ThomX77/status/2090170818001018909` as share
  `s_531b03a142e9`. It is rank 1, clock-verified at 90′, and has popularity 20.
  User visual review found that the clip is a meme which edits Gabriel's
  Champions League penalty miss over Gordon's miss. The clock gate and generic
  football gate therefore behaved as specified, but the sampled evidence did
  not establish that the depicted kick was Gordon's event.
- **Non-event meme evidence:** Lee Kang-in's 70′ goal event
  `8f04ffe7-9207-4727-b093-98cf3013c6f4` promoted tweet
  `https://x.com/neferlipa/status/2090176941257044133` as share
  `s_1a6954f47c3e`. It is rank 2, unverified, and has popularity 7. Its text
  strongly names Kang-in, but user visual review found a K-pop artist dancing
  in an Atletico shirt rather than goal footage. Rank 1 remains the legitimate
  clock-verified goal, so this is a secondary-result precision failure rather
  than total event coverage loss.
- **Multi-goal presentation evidence:** The
  [Lens 90+3′ winner investigation](./design/audits/lens-winner-selection-2026-09-11.md)
  records a two-goal source replacing a focused cut after one sampled 92:44
  clock and a strong dHash overlap. A clip-level timestamp verdict does not
  establish which action opens the video. FF-081 owns the replacement-policy
  failure; exact visual scene boundaries remain unconfirmed pending media
  inspection approval. Do not infer a cross-event ownership or parser defect.
- **Adjacent-goal admission:** Mastantuono's 29′ and 30′ goals have overlapping
  allowed clock windows under the intended API-minus-one ±1 rule. First-goal
  footage with 28:xx readings was accepted into the second event, alongside
  the genuine 29:xx second-goal cut. The
  [September 11 incident](./design/audits/mastantuono-bridge-removal-2026-09-11.md)
  distinguishes that semantic ambiguity from FF-092, which then removed the
  genuine second-goal clip through a losing bridge. Clock arithmetic did not
  fail; do not globally remove buildup tolerance as an untested shortcut.
- **Cause:** Search intentionally permits team-only matches for recall. The
  video validator receives frames plus the expected minute, but not the stored
  tweet text, and it classifies football/screen/clock rather than semantic
  relevance or authenticity for the event's player and action. Independent
  per-event workflows therefore have no evidence-resolution step when the
  clock is absent. A matching clock is also only timestamp evidence: the fixed
  three-frame sample can validate a genuine wrapper while missing an inserted
  scene, and the pipeline has no edit/scene-consistency check.
- **Offline tolerance comparison (September 12 UTC):** The
  [saved-observation experiment](./design/audits/clock-tolerance-2026-09-12.md)
  reproduces all 108 recorded vision verdicts across thirteen event workflows.
  Zero tolerance rejects four Mastantuono cross-admissions between the 29′ and
  30′ goals; the other 104 outcomes stay unchanged. This incident-selected
  sample does not establish a production false-positive/negative rate. The
  existing legitimate Abdelkarim `28:56`/API-30′ regression would reject,
  multi-goal compilations with an exact-minute sample still pass, and special
  clock fallbacks remain active. No production acceptance change. Preserve
  FF-081 replacement suitability as a separate problem. The broader review
  below adds original-media evidence without enlarging this exact replay.
- **Agreed timestamp direction:** Prefer narrowing the minute window over
  requiring clocks in all three frames. The follow-up on the same sample keeps
  31/39 verified candidates under mandatory three-frame agreement, versus
  35/39 at zero tolerance, while removing only one of the four known
  cross-admissions. Agreement among usable readings remains a separate design
  question; missing clocks and ambiguous frozen timers must not automatically
  count as contradictions. The [comparison](./design/audits/clock-tolerance-2026-09-12.md#follow-up-require-agreement-across-frames)
  records the cases and experimental semantics. Production remains unchanged;
  this direction did not authorize a global zero-tolerance rollout.
- **Broader review (September 12 UTC):** A
  [fourteen-date screen and eight preselected original clips](./design/audits/clock-tolerance-broader-review-2026-09-12.md)
  show why strict timing is a tradeoff. Three goal-footage main-timer controls
  reject at zero; two non-goal sequences and a sideline-reaction cut also
  reject. Sancet retains an exact later sample despite its earlier stored
  minute. Farrington's visible `29:53` conflicts with its stored minute 25 and
  source attribution; cause remains unresolved. These are agent-read controls,
  not recovered OCR or population correctness rates. FF-093 prevents a faithful
  older accepted-candidate replay; FF-094 independently bypasses minute checks
  for some running-clock/added-label inputs. Fix that parser defect and retain
  evidence before deciding a global allowance change. No production change.
- **FF-094 prompt benchmark (September 15):** The
  [fixed-image comparison](./design/audits/clock-normalization-implementation-2026-09-15.md#fixed-image-prompt-test)
  avoids invented secondary timers on the two original allowance examples but
  both prompts invent a bare `35` on a Farrington frame with no visible clock.
  Both also classify a graphics-only vendor scorebug diagram as soccer.
  Neither is a new production incident; they show remaining transcription and
  content-gate limits. Farrington remains rejected; no additional policy change.
- **Barcelona recovery and period-label benchmark (September 17):** The
  [52-call comparison](./design/audits/period-label-recognition-2026-09-17.md)
  confirms that Jesus's wrong-fixture clip passed on accurate 77:xx timing,
  while Yamal's earlier 44:xx penalty miss was soft-kept for his 89′ goal
  through an unlabelled half-relative fallback. Neither was a dedup replacement
  or OCR-time error. Experimental role wording distinguishes several ordinal,
  superscript and P/p labels from allowances, but still reads `1re` as `ET1`.
  Require positive evidence for half-relative offsets; validate label recognition
  independently of added-time composition. The benchmark itself changed no
  runtime policy; the implementation below is a separate approved step.
- **Unsupported-offset fix (September 17):** Deployed as a2a6830; natural
  candidate validation remains open.
  `vision-evaluate-v3` removes hypothetical H2/ET1/ET2 offsets for unlabelled
  clocks. Yamal's correct 44:xx reading now rejects for his 89′ goal. Explicit
  reset clocks, continuous clocks and added-time handling remain supported;
  no experimental period prompt or schema change. The
  [decision](./decisions/2026-09-17-relative-clocks-require-visible-period.md)
  and [replay](./design/audits/period-label-recognition-2026-09-17.md#implementation-follow-up)
  record tests, evidence limits and the tradeoff for unreadable half labels.
  Jesus's wrong-fixture admission remains unresolved. Old acceptances and
  exact-byte reuse are unchanged; existing public clips need separate repair.
- **Constraints:** Keep event-scoped perceptual dedup; fixture-scoped exact or
  fuzzy uniqueness would incorrectly reject a goal-plus-card sequence,
  compilation, or another genuine multi-event clip. Do not implement
  first-claim-wins ownership. Do not hard-reject on meme keywords or tweet text
  alone; ordinary football posts use jokes, edits, and unrelated references.
- **Design directions:** Evaluate search-query precision separately from
  downstream validation. Pass tweet text and event context alongside video
  frames to multimodal validation; combine explicit player/event-type mentions,
  clock evidence, tweet-time proximity, scorebug/team evidence, and visual
  action semantics. Investigate scene-change-aware time coverage so one
  verified wrapper frame cannot authenticate an unsampled edit. Keep
  `timestamp_verified` scoped to its literal meaning; a matched clock must not
  imply exact-event authenticity or dominate ranking without a separate
  semantic result. Multiple event assignments must remain valid when evidence
  supports them; ambiguous candidates need an explicit confidence/fallback
  policy rather than forced exclusive ownership. Preserve the Lens, Gordon,
  and Lee Kang-in assets as three distinct regression classes.
- **Rollout:** Broader semantic validation remains design work. The September
  17 offset fix is deployed; it performed no historical media removal or
  revalidation. This issue did not block the August 17 release.
- **Source relation:** Cross-event dedup was discussed and rejected on
  2026-07-25. The 2026-08-17 audit preserves FF-003's architectural evidence;
  the two 2026-08-19 meme samples expand its scope from no-clock attribution
  to exact-event authenticity, including a candidate with a matched clock.

### FF-004 — Lens clips evade perceptual dedup

- **Status:** `confirmed`
- **Severity:** P1
- **Observed:** 2026-08-16, Thauvin 32′ event
  `1be4d2a5-961f-4cfb-91c9-ce7558017ec0`.
- **Invariant:** Re-encodes of the same broadcast clip should consolidate
  without raising thresholds enough to merge different footage.
- **Corrected sample:** Only ranks 1 and 2 are the Thauvin goal pair. Rank 3 is
  the Antonio red-card candidate described in FF-003; it should not deduplicate
  with goal footage, and its distances must not tune this matcher. The initial
  three-way comparison conflated attribution and dedup defects.
- **Evidence:** Rank 1 is a verified 59.9-second Sport TV clip; rank 2 is an
  unverified 15.3-second Just Football clip. Both source texts identify
  Thauvin's goal and both stored assets are 1280×720. Production requires a
  30-frame window with at least 27 frames at Hamming ≤10. This pair's longest
  qualifying window is only 4 frames and the minimum per-frame threshold needed
  for 27 of 30 frames is 27. Across every possible frame pairing, only 1 of
  rank 2's 152 frames has any rank-1 frame at Hamming ≤10, so integer-offset
  timing drift is not the primary failure.
- **Category detail:** Rank 1 is verified and rank 2 unverified, so production
  intentionally did not compare them across the category boundary. The stored
  hashes show that a comparison would not have collapsed them anyway.
- **Transform checks:** Hash-only probes for contrast inversion, horizontal or
  vertical mirroring, and 180° rotation did not recover a match. The remaining
  likely class is a layout-changing crop/zoom/overlay or a color transform that
  the current grayscale-equalized full-frame dHash does not normalize. Stored
  hashes cannot distinguish those causes without representative frames.
- **Required work:** With approval to retrieve the two public source clips,
  preserve their frame-hash sequences and minimal representative frames as a
  regression corpus. Measure crop/layout and color-normalization variants before
  choosing a matcher change. Do not raise the global threshold toward 27: prior
  calibration places different footage around 23. Preserve category safety and
  treat cross-category consolidation as a separate evidence-policy decision.
- **2026-08-28 calibration:** A read-only production-v2 scan plus whole-video
  review rejected a single global-threshold increase. Two distinct-composition
  boundaries now constrain the matcher: N. Pierre's different fan-shot videos
  first pass 27/30 at Hamming 15 and 45/50 at 19; Raphinha's direct goal clip
  and tactical-analysis edit first pass at 14 and 18. The accepted policy is
  therefore **27/30 at 12 OR 45/50 at 16**, retaining two bits of separation
  from the nearer Raphinha boundary. The Raphinha aligned hashes are preserved
  as a regression fixture. This improves conservative within-category recall;
  it does not solve the original Lens crop/layout transform or the intentional
  verified/unverified boundary.
- **Remaining semantic/quality work:** Shared-footage containment is not the
  same as whole-video equivalence, and the keeper comparator cannot penalize a
  screen recording, player chrome, editorial overlay, or content crop. The
  selected thresholds avoid the reviewed Raphinha/King boundaries, but a
  future solution needs explicit coverage/presentation evidence rather than a
  broader Hamming increase. J. King's rank-2/rank-3 pair proves that current
  `IsUpgrade` would keep the longer overlay-bearing clip after a correct match.
- **Rollout:** Calibration work only; the safe current failure mode is an extra
  clip, so this did not block the 2026-08-17 release.
- **Source relation:** New live calibration finding; no prior audit contained
  this sample or failure measurement.

### FF-005 — high-resolution dense hash extraction times out

- **Status:** `validating`
- **Severity:** P2
- **Observed:** Same Huijsen candidates as FF-002.
- **Invariant:** A clip that passes download and metadata gates should either
  hash within its bounded budget or receive a deterministic terminal reason
  without repeating an operation that cannot succeed.
- **Evidence:** The same 3808×2146, 44.6-second file timed out in dense frame
  extraction three times for each of two candidate children. The final attempt
  logged `extract_dense elapsed_ms=100045` and `signal: killed`, exactly the
  adapter's 100-second dense deadline. The adapter starts that elapsed timer
  after acquiring its semaphore, so this sample did not spend the measured
  interval waiting for admission.
- **Cause:** Dense extraction emits roughly 446 full-resolution lossless PNGs.
  For every 8.2-megapixel frame, Go then decodes PNG and performs full-frame
  grayscale conversion, histogram equalization, and area reduction before
  retaining only a 64-bit dHash. That work is resolution-dependent even though
  the dedup signal is 9×8. FF-021 host oversubscription aggravates it, and
  FF-022 repeats it for byte-identical candidates.
- **Implemented:** ffmpeg now samples, converts to grayscale, and area-reduces
  each hashing frame to 640 pixels wide before lossless PNG serialization. Go
  still performs histogram equalization and the final 9×8 area reduction, so
  the dHash definition remains grayscale → equalize → 9×8 → adjacent
  differences. `hash_version` persists the algorithm, preprocessing, and sample
  interval; only identical versions compare. Existing and rolling-old-binary
  rows become `dhash-v1-unversioned`. New 0.1-second sequences use
  `dhash-v2-gray640-equalized-area9x8@0.1s`. A sequence shorter than the
  configured 30-frame match window returns terminal
  `insufficient_hash_frames`; byte-identical waiters share that verdict instead
  of repeating deterministic work.
- **Bounded benchmark:** On a synthetic five-second 3808×2146 source at 10 fps
  under four CPUs and 2 GiB, the old ffmpeg stage emitted 40,075 KiB in 1.549
  seconds with 1,259,812 KiB max RSS. The bounded stage emitted 779 KiB in
  0.457 seconds with 139,128 KiB max RSS: 51× less pipe data, 3.4× lower wall
  time, and 9× lower ffmpeg RSS. This isolates preprocessing; the Huijsen source
  remains the required production proof.
- **Rollout:** Migration and release `201cdf1` completed successfully at
  03:11 UTC on 2026-08-18. The new worker/API processes accepted the schema;
  both workers, the API, and Twitter exposed the exact release identity. A 4K
  source or equivalent natural candidate still owes the production latency
  proof. Thresholds and category scoping are unchanged. Re-hash the FF-004
  pair under v2 before considering any matcher change.
- **Source relation:** The 2026-08-13 audit identified heartbeat coverage and
  shared-semaphore contention. It did not demonstrate this post-heartbeat 4K
  failure or invalidate the full-resolution hashing cost assumption.

## Confirmed and mitigated backlog

| ID | Severity | Status | Summary | Completion condition |
|---|---|---|---|---|
| FF-008 | P2 | `confirmed` | Worker `/scratch` has no orphan sweep after process/OOM failure. | Bounded startup or scheduled sweep with active-path exclusions and tests. |
| FF-009 | P2 | `confirmed` | Temporal schedules are create-only, so changed cron, overlap, or workflow arguments do not reconcile on redeploy. FF-079 removed history policy from serialized ingest args. | Describe→Update reconciliation tested and documented without overwriting intentional operator state. |
| FF-010 | P2 | `confirmed` | Completed fixtures are not revisited for late assist backfill. | Bounded completed-fixture refresh policy with vendor-call budget and tests. |
| FF-011 | P2 | `implemented` | New placement histories use `(event_id, tweet_url)` candidate attribution as the vote key, so an activity retry observes the prior credit instead of incrementing popularity again. | Apply the FF-066 migration, release worker/API together, and verify a natural duplicate increments once through an induced or observed retry. |
| FF-013 | P2 | `implemented` | An explicit migration binary now owns one advisory-locked transaction, immutable checksums, target hashes, a required-object manifest, and durable ledger. Worker/API perform read-only verification; dev Compose gates on migration and production retains a separately approved `make migrate-prod` action. | Release by running the migration action before the application deploy; verify the ledger and clean worker/API startup. |
| FF-024 | P2 | `confirmed` | The Garage `staging/` prefix has no bounded orphan sweep after abnormal termination. | Protect active keys and delete only proven age-bounded orphans. |
| FF-035 | P2 | `implemented` | Each binary now parses only its owned typed sections and rejects semantic or cross-field violations before external work. A derived contract test keeps Go tags, `.env.example`, Compose overrides, environment scope, and cookie mounts aligned; dead config keys were removed. | Roll out the committed release and verify clean startup for worker, API, Twitter, and one VNC config parse. |
| FF-036 | P2 | `implemented` | FF-079 bounds snapshots/search to configured completed UTC kickoff dates while keeping targeted SQL history. Fixture assembly uses request-wide event, discovery, and clip batches instead of N+1 reads. | Release worker/API with the FF-079 migration, then verify the public cutoff and query latency against retained production history. |
| FF-037 | P2 | `mitigated` | October 14 local chat waits consumed 150–178 s of a three-minute validation attempt. The [vision-queue slice](./decisions/2026-10-15-vision-capacity-waits-in-temporal.md) is deployed in `55c2afd`: new histories wait durably behind capped Temporal execution slots; legacy routing stays registered. Control separately enabled two concurrent 12B calls on October 15. | Validate natural queue/admission latency without raising chat caps or deadlines. General ffmpeg admission and reserved shared-model capacity remain separate; do not close the whole issue on this slice. |
| FF-038 | P2 | `implemented` | [Network-scoped admission](./decisions/2026-12-22-firefox-capacity.md) fixes the two [offline overshoots](./testing.md#ff-109-offline-runtime-check) locally. Running owners retain their slot; restarts and new owners must qualify. | Verify coordinated provisioning with the release images before browser activation. Shared account request admission and worker Docker socket isolation remain separate controller work. |
| FF-039 | P2 | `confirmed` | API/worker/Twitter lifecycle, readiness, metrics identity, and error classification diverge. | Shared lifecycle contract, real readiness, correct error classes, standard identity labels. |
| FF-040 | P2 | `implemented` | Generic fixture upserts let delayed ingestion or poll responses overwrite newer provider state, active/staging polling omitted mutable display metadata, and competing activators lacked one explicit write contract. Fixture storage now separates ingest, active refresh, staging refresh, and audited lifecycle transitions; every provider write is state-guarded and monotonic on a pre-request `last_polled_at` observation version. | Release the worker, then verify a natural team/league/kickoff correction emits `fixture.update` while a delayed response leaves the newer snapshot and lifecycle untouched. No schema migration is required. |
| FF-042 | P2 | `implemented` | Lint/tool versions, formatting, and module state were not reproducible. | Go 1.25.11, golangci-lint 2.12.2, and Air 1.65.3 are pinned; format, tidy, vet, lint, short, full, and race gates pass. |
| FF-043 | P2 | `implemented` | The public API now starts from Postgres and S3 only; NATS remains worker-owned and the BFF subscribes directly. The API profile ignores shared NATS env and Compose drops its API-specific override, while `luv-*` remains for real BFF HTTP calls. | Roll out the committed release and verify API startup plus REST health while the NATS broker is unavailable. |
| FF-044 | P3 | `confirmed` | Recovery repeats start/describe work every 30 seconds for healthy discovery workflows. | Durable next-check lease or scheduled supervisor with bounded checks. |
| FF-045 | P3 | `implemented` | Zero-caller packages, Temporal signaling, telemetry vocabulary, and stale comments are removed. `cmd/worker` is thin; worker composition lives in `internal/app/worker`; shared discovery payloads live in `internal/contract/discovery`; event, activity, Twitter-search, Postgres, and large test files are split by responsibility without changing package or Temporal identities. | Fast and full Docker gates passed; deployed and release-identity verified in `e2e181a`. |
| FF-046 | P2 | `confirmed` | Ancillary persistence blocks the serialized EventWorkflow selector consumer. | Serialize only dedup state; model durable effects with explicit futures/idempotency. |
| FF-047 | P3 | `confirmed` | Empty tracked-team state still burns fixture lookahead calls whose results are discarded. | Short-circuit before vendor fixture calls and emit degraded-state telemetry. |
| FF-048 | P2 | `implemented` | The FF-066 migration adds `(event_id, asset_id)` uniqueness and atomic placement uses conflict-safe share insertion inside the event transaction. The old check-then-insert path remains only for replay. | Apply the migration, release the compatible worker/API, and verify the unique index plus one-share retry invariant in production. |
| FF-049 | P3 | `implemented` | The orchestration ledger, Python functional reference, and historical video-dedup proposal are split into routed topic sets whose leaves stay within the shared size standard. The EventWorkflow ledger now also makes the dedup-keeper versus public-ranking boundary explicit, resolving `AUD-0813-P3-4`. | Link checks passed and the normalization shipped in `e2e181a`; no separate runtime rollout applies. |
| FF-050 | P2 | `investigate` | Live Elche timing shows 23.6 seconds from valid-candidate observation to publication, dominated by 12.6-second hashing and 9.7-second vision; durable effects add milliseconds. | Measure the deployed bounded-hash latency before considering pipeline concurrency. |
| FF-052 | P1 | `confirmed` | Vision accepted a phone filming a display as a clean Elche broadcast with `screen=false` on all three sampled frames. | Preserve the clip as a regression sample, calibrate the prompt/model against varied display recordings, and prove rejection without increasing clean-broadcast false positives. |
| FF-053 | P1 | `validating` | The 1.75 minimum aspect gate discarded four 1.739 Elche candidates before download even though at least three contained legitimate goal footage; the minimum is now 1.73 and deployed in `201cdf1`. | Prove a natural 1.73–1.749 candidate reaches download while the known ≤1.72 letterbox band remains rejected. |
| FF-054 | P3 | `confirmed` | Zero-caller webhook tables and the outbox cursor remain in the flat schema and durable databases. Removing them during FF-045 would create a second schema-hash migration boundary while FF-041 is still converging. | After durable environments converge on FF-041, drop the three tables through one explicit in-place migration, refresh stale schema comments, update `schema.sql` and its contract test, then flatten the migration file. |
| FF-055 | P1 | `validating` | API-Football winner flags describe the live leader; nil-guarded updates retained an earlier leader when a match returned to a tie, so completed draws could expose the wrong winner. Score-derived state is deployed and the ten stale draws are repaired. | Verify a natural lead-to-tie update clears both winners through the production API and frontend. |
| FF-056 | P1 | `validating` | The Go vision port computed `elapsed + extra - 1` but then clamped normal-time results back to `elapsed`, shifting the intended ±1 clock window one minute late. Abdelkarim's API-30' goal therefore rejected genuine clips whose sampled clock read 28'. The unclamped normalization is deployed in `136e2d2`. | Verify a natural API-minus-two sampled buildup frame enters the verified pool without admitting an outside-tolerance API-minus-three frame. |
| FF-057 | P1 | `validating` | Period-aware reset clocks and exact `45:xx 2H` / `15:xx ET2` boundary alternatives are deployed. The corrected historical replay completed all 104 Barcelona–Al Ahly clock rejects across four events, normalized the 31 malformed audit envelopes from the interrupted first run, closed all four checklists, and left zero pending rows. | Verify the next natural reset-clock goal; the deterministic repair and its production exercise are complete. |
| FF-059 | P1 | `implemented` | VNC now uses a separate raw Firefox ESR image and read-only profile-capture service; Playwright remains headless and search-only. Invalid or expired profiles cannot overwrite the shared backup. The immutable production VNC image built successfully in release `e2143ac`, but the optional service was not running and was not recreated. | Prove raw login → atomic capture → static `/auth/verify` → fresh fleet-instance reload in dev, then repeat production recovery only on a real authorized expiry. |
| FF-062 | P1 | `validating` | A real goal that returned after reaching a removed tombstone was mapped back to that terminal row and skipped while its identity stayed exact. Leipzig fixture `1550681` initially retained five active goals against API-Football's coherent 0–6 result. Before release `e2143ac`, a provider clock correction from 45+2 to 45+1 made the return non-exact, so old code allocated generation 2 and completed the fixture. | Prove one natural exact-identity post-removal reappearance receives a new UUID and completes its own debounce/downstream lifecycle under `e2143ac`. |
| FF-063 | P1 | `validating` | A played terminal fixture whose provider event inventory remains permanently inconsistent had no bounded exit from active polling. The additive terminal observation field, one-hour grace, settled event/downstream gates, completion audit evidence, and stable recency shipped in release `5c105af`. | Verify one coherent and one incomplete natural terminal fixture. Do not remove the rollback-compatible `completion_counter` column until FF-013. |
| FF-064 | P3 | `implemented` | Production uses Control's canonical `control-joi.luv` identity with `gemma-4-12b` pinned. Found Footy release `e4ae2d7` passed its exact three-image request against Control contract-v3 digest `0fc304bc…`; the typed catalog, constrained response, and strict rejection checks all matched the application contract. | Control retains `joi.luv` as a rollback route until observed legacy use reaches zero; no Found Footy work remains. |
| FF-065 | P2 | `implemented` | Exact-byte followers became terminal `duplicate` while their representative still awaited vision, so a later content rejection left duplicate rows without an asset winner. New histories retain followers until the representative terminates and share its rejection/failure unless an asset actually wins. | Release the worker change and verify a natural rejected exact-byte cluster contains no duplicate outcome, while a promoted cluster retains one validation path and its full popularity. |
| FF-066 | P2 | `implemented` | Popularity-only duplicate placements changed a public ranking input without rank repair or an event invalidation; ten shares across five production events were stale. Accepted clusters now commit attribution, retry-safe popularity, share identity, supersession, and candidate outcome in one transaction; the API derives rank on every read and every successful placement invalidates consumers. | Apply `20260828_01_add_atomic_clip_placement.sql`, release worker/API together, verify schema identity, then prove a natural duplicate changes popularity/order once and emits `event.update`. Remove stored rank only after old Temporal histories age out. |
| FF-067 | P1 | `implemented` | VAR removal and accepted-clip placement raced through independent operations. The shared event-row lock now makes removal authoritative: a late placement terminalizes uncredited candidates as `rejected/event_removed`, creates no public rows, reclaims destination plus staging bytes, and emits no invalidation. | Release the worker change, then verify a natural VAR cancellation leaves no post-removal active share or Garage object. |
| FF-068 | P2 | `implemented` | `DestroyEvent` revokes shares, attempts every unreclaimed key, stamps each successful delete, and aggregates failures. Temporal retries only unstamped assets, and later FF-079 ingests retain the same durable worklist after exhaustion. | Release worker/schema together and induce or observe one partial delete failure followed by a successful retry. |
| FF-069 | P2 | `implemented` | Downstream completion previously treated zero updated rows as success. The event repository now locks and classifies the exact checklist identity as `completed_now`, `already_completed`, or typed not-found; only the first two succeed. | Release the worker change and verify a natural completion reports its stored outcome; no schema, API, or frontend change is required. |
| FF-070 | P2 | `implemented` | Typed activation, completion, detection, stability, and removal records now commit inside the owning Postgres state transaction. The standalone Composer and ignored-error call sites are gone; audit failure rolls state back for activity retry. | Release the worker and verify one natural event produces detected/stable rows while an idempotent monitor retry does not duplicate either transition. |
| FF-071 | P2 | `implemented` | Composite foreign keys now enforce event/fixture identity across assets, shares, candidates, credits, and supersession. Named checks enforce complete removal state, media/hash shape, non-negative candidate measurements, and positive popularity; domain validation mirrors local value/state rules. The ordered migration preflights historical rows and refuses ambiguous repair. | Run the FF-071 migration before the application rollout; verify its ledger/stamp and one natural placement under the positive-popularity contract. |
| FF-072 | P2 | `confirmed` | A new accepted candidate is copied from Garage `staging/` to its deterministic final `assets/` key before the placement transaction. An exhausted or ambiguous database failure can therefore leave final bytes without a `video_assets` owner row; FF-024 covers only `staging/`. | Make final-object reconciliation explicit: either prove retry ownership before copy or sweep only age-bounded final keys that have no matching durable asset, without deleting an in-flight placement. |
| FF-073 | P2 | `validating` | Browser ownership now follows debounce/checklists; sweeps pin inspected Docker IDs, preserve concurrent-not-found success, and join removal failures. Versioned staging cleanup has bounded retries and survives vendor-poll failure. | Deployed as `e344cf6` on September 10. Full and targeted race gates passed; verify normal browser release and a natural eligible-orphan sweep. No schema change or old-volume deletion. |
| FF-074 | P3 | `confirmed` | The post-release audit must include durable-data minimization, not only code paths: unused tables/columns/indexes, duplicated or derivable fields, compatibility residue, retention gaps, and aggregates that should be combined may still remain after the rebuild. | Run a code-first schema ownership audit plus read-only production cardinality/null/age/index evidence. Turn each accepted removal or combination into a bounded migration issue; do not mutate production during the audit. |

### FF-062 — removed event reappearance was swallowed by its tombstone

- **Observed:** In production fixture `1550681`, Baku's goal appeared, was
  absent long enough for its first generation to reach
  `removed_reason='var'`, and then returned in API-Football's score-coherent
  six-goal inventory. The fixture showed 0–6 and three coherent terminal
  provider votes, but Postgres held only five surviving goals. The independent
  durable completion gate therefore kept the fixture active.
- **Cause:** FF-027 correctly retained removed sequences to prevent key reuse,
  but it also matched exact returned evidence to the terminal tombstone.
  Reconcile skipped that key. Temporal durability was not the failure: no new
  event UUID or EventWorkflow was created for Temporal to run.
- **Implemented:** Provider evidence now matches only active rows. Removed rows
  still contribute to the historical maximum, so a reappearance allocates the
  next sequence and a new UUID. It enters the ordinary count-1→3 debounce and
  launches a fresh downstream workflow. The old row, removal audit, revoked
  shares, deleted objects, and Temporal history remain immutable.
- **Regression:** A focused monitor test reproduces the Baku lifecycle and
  proves the new generation triggers after three observations. The scenario
  corpus runs the same appeared→removed→reappeared trace through real activity
  code and Postgres, retaining both generations with distinct natural keys.
- **Decision:** [Removed event reappearance starts a new generation](./decisions/2026-08-24-removed-event-reappearance-starts-new-generation.md).
- **Rollout:** Release `e2143ac` deployed successfully on 2026-08-24 at
  08:30 UTC. Both workers, the API, and static Twitter verified the exact
  immutable release identity. No schema or object-storage mutation was needed.
- **Pre-release recovery:** Production validation found that fixture `1550681`
  had already completed at 04:20 UTC. API-Football changed Baku's returned clock
  from the removed generation's 45+2 to 45+1; FF-027's old matcher therefore
  treated it as non-exact, allocated `_goal_2`, ran its complete discovery
  workflow, and completed the fixture. This proves a removed event can return,
  but it does not naturally exercise FF-062's corrected exact-match branch.
- **Remaining proof:** A natural exact-identity reappearance under `e2143ac`.
  Existing completed or provider-pruned fixtures need an explicit repair path;
  this change does not synthesize missing provider evidence.

### FF-063 — terminal fixture can remain active on a permanently incomplete inventory

- **Observed:** The 2026-08-24 post-release report found Zaragoza–Athletic
  fixture `1607295` still `active` with API status `FT`, score 3–1,
  `completion_counter=0`, zero stored events, and a current `last_polled_at`.
  Kickoff was 2026-08-21, so ordinary polling had not repaired it after three
  days.
- **Correct behavior retained:** FF-014's score-backed absence guard must not
  classify a stored goal as VAR while the score still requires it. The system
  must never fabricate four unknown goals to force score parity.
- **Recovery gap:** The fail-closed state has no age-bounded exit. A provider
  that never returns a coherent event array leaves the fixture active
  indefinitely even though continued 30-second polling cannot create missing
  upstream evidence.
- **Provider boundary:** On 2026-08-24, the exact production
  `/fixtures?ids=1607295` request returned one valid `FT` fixture, score 3–1,
  and `events=[]`. The dedicated `/fixtures/events?fixture=1607295` endpoint
  independently returned zero events. The adapter and parser did not discard
  the inventory; API-Football does not provide it for this match.
- **Implemented contract:** `terminal_observed_at` starts on the first
  successful terminal active poll, survives later terminal responses, and
  clears on a successful non-terminal response. The typed one-hour grace plus
  named-event debounce and downstream checklist gates own completion. Provider
  parity, durable parity, and `PEN` decision state are audit evidence; score
  still protects goal removal and incomplete-array identity. Historical
  terminal ingests keep direct completion, public recency stays anchored to the
  first terminal observation, and Vedanta Systems retains finished
  classification/order across process rebucketing. See the
  [decision](./decisions/2026-08-25-terminal-observation-grace-bounds-completion.md)
  and [rollout proposal](./design/proposals/terminal-observation-grace.md).
- **Rollout:** The additive migration committed successfully on 2026-08-25,
  then release `5c105af` recreated and verified both workers, the API, and
  Twitter at 13:03 UTC. Vedanta Systems requires no runtime release for this
  producer change; its documentation and ordering regression remain a
  consumer-repository handoff. Natural coherent and incomplete terminal
  fixtures are the remaining validation evidence.
  The first post-release terminal poll for fixture `1607295` set
  `terminal_observed_at=2026-08-25 13:04:00 UTC`; subsequent successful polls
  retained it. Zero events and zero downstream workflows mean neither
  settlement gate blocks completion. Its first eligible completion poll is at
  or after 14:04 UTC. This naturally exercises the incomplete-inventory grace
  path but still owes the resulting completion observation.

### FF-065 — exact-byte followers could name a nonexistent winner

- **Observed:** The 2026-08-25 production audit found eight byte-identical
  Awoniyi candidates stored as `duplicate` even though their representative
  failed the wrong-clock vision gate and no clip promoted for the event. Across
  production since the Go cutover, duplicate outcomes appeared on 303 events;
  that broad count is normal dedup activity. Only six events had duplicate rows
  without any surviving asset, totaling 22 ambiguous rows.
- **Impact boundary:** None of those six events had a post-download hash,
  vision, or promotion infrastructure failure. Their representatives received
  deterministic content rejections. No unique clip loss is demonstrated, and
  the exact-byte collapse itself was correct. The defect was durable audit
  semantics: `duplicate` promises a winner that did not exist.
- **Cause:** FF-022 retained one representative per MD5 for hashing and vision,
  but hash-successful waiters and later matches against a vision-pending clip
  became terminal `duplicate` immediately. Their popularity moved to the
  representative before its terminal result was known.
- **Implemented:** New histories still delete redundant staging objects and
  perform one hash, one vision call, and one promotion attempt unit per exact
  cluster. The representative now retains follower URLs in workflow memory.
  A successful promotion records the representative as `promoted` and followers
  as `duplicate` with `winner_asset_id`. Collapse onto an existing asset records
  the same winner evidence immediately. Content rejection records every member
  `rejected` with the shared reason/evidence; exhausted vision or promotion
  records every member `failed` with the shared bounded reason. Popularity still
  includes every sighting.
- **Compatibility and proof:** Change ID `ff-065-exact-follower-outcome`,
  version 1, keeps in-flight histories on their former command sequence.
  Workflow tests cover promotion after a late pending match, shared content
  rejection, one bounded vision retry unit, one bounded promotion retry unit,
  and the pre-version path. No schema, API, frontend, or historical repair is
  required; old rows do not retain enough linkage for a deterministic rewrite.
  See the [decision](./decisions/2026-08-26-exact-followers-inherit-representative-outcome.md).

### FF-066 — ranking inputs changed outside the public placement contract

- **Observed:** A production read audit found ten misplaced shares across five
  events. Their stored ranks no longer matched the current verified,
  popularity, size, age, and share-ID order. Thauvin retained popularity order
  22, 2, 5 instead of 22, 5, 2.
- **Cause:** Promotion and supersession rewrote stored ranks and emitted
  `event.video`, but an exact or perceptual duplicate used the independent
  `BumpAssetPopularity` activity. That path changed popularity without rank
  rebalance or publication. Its raw increment was also unsafe under Temporal
  activity retry (FF-011), while share minting remained check-then-insert
  without a database event/asset identity (FF-048).
- **Implemented:** New histories submit one `CommitClipPlacement` activity per
  accepted candidate cluster. A Postgres event lock and transaction own
  candidate terminal state plus `credited_asset_id`, newly credited popularity,
  conflict-safe asset/share creation, and optional loser supersession. Candidate
  identity makes retry a no-op for vote count. Every success emits
  `event.update` after the S3 cleanup tail.
- **Derived view:** `ListLiveForEvent` assigns `ROW_NUMBER()` from current
  ranking evidence. The old `rank` column remains only for histories selected
  by Temporal's default version, so existing stale values stop affecting the
  API immediately without a destructive data rewrite.
- **Compatibility and proof:** Change ID `ff-066-atomic-clip-placement`, version
  1, preserves old command histories. Integration tests retry popularity and
  promotion/supersession placements, require one candidate credit per source,
  one share per event/asset, a single popularity merge, and fresh read-derived
  order. Workflow coverage proves an exact duplicate uses only the atomic
  activity and publishes once. See the [decision](./decisions/2026-08-28-accepted-candidates-commit-as-one-placement.md).

### FF-067 — removed event can accept a late clip placement

- **Race:** `RegisterEventAbsence` can commit `events.removed=true` while an
  already-started `CommitClipPlacement` activity continues. The monitor asks
  Temporal to cancel the EventWorkflow before `DestroyEvent`, but cancellation
  is asynchronous and cannot revoke an activity that has already crossed a
  durable side-effect boundary.
- **Missing gate:** Atomic placement locks the event row to serialize candidate
  votes and ranking mutations, but it currently checks only `(id, fixture_id)`.
  It can therefore create an asset/share after removal. If `DestroyEvent`
  already listed the event's objects, the late share and object survive the
  teardown entirely.
- **Required invariant:** Removal and placement must serialize on the same
  event row. If placement commits first, removal waits and its teardown removes
  the committed share. If removal commits first, placement must terminalize
  the uncommitted candidates as `event_removed`, publish nothing, and reclaim
  staging plus any final object copied before the transactional gate.
- **Boundary:** Temporal cancellation remains useful load shedding. It is not a
  correctness lock. The database owns whether public placement is still legal.
- **Implemented:** `CommitClipPlacement` now reads `events.removed` under its
  existing `FOR UPDATE` lock before any asset, share, popularity, or
  supersession write. A removed event preserves attribution from a placement
  that already committed, but terminalizes every uncredited cluster member as
  `rejected/event_removed`. The activity deletes both the deterministic final
  key and staging key before returning `EventRemoved`; the workflow treats that
  result as terminal but neither mutates its keeper set nor emits a
  placement-caused `event.update`.
  No schema, API, or frontend change is required.
- **Proof:** A real-Postgres concurrency test holds the removal update open and
  proves placement blocks until its commit, then observes removal with zero
  assets/shares and one rejected candidate. The inverse-order test commits a
  placement first, removes the event, preserves its audit attribution, and
  leaves no live share after teardown. Activity and workflow tests prove both
  object keys are reclaimed and publication is suppressed.

### FF-068 — event teardown can abandon known Garage objects

- **Verified path:** `DestroyEvent` revokes all shares, lists the event's asset
  keys, logs each delete error, and still returns success. Retention selects
  reclaimable events through their live shares; after revocation, the failed
  keys are no longer selected for another teardown attempt.
- **Required invariant:** A known delete failure must keep the activity
  retryable without restoring public serving. FF-024 remains the broader
  age-bounded reconciliation problem for keys whose owning activity died
  before a durable asset/share record existed.
- **Implemented:** Share revocation still commits first. The activity then
  attempts every event object, aggregates all failures with their bounded keys,
  and returns an error after the loop. Temporal retries the idempotent activity;
  already-removed shares and already-deleted objects are harmless. A unit test
  proves one attempt reaches every key, returns failure, retains removed shares,
  and succeeds when the full key set is retried. FF-024 still owns exhausted
  retries and process-death orphans; FF-068 no longer falsely acknowledges a
  known failed delete.

### FF-069 — missing downstream checklist row is accepted as complete

- **Verified path:** The completion store uses an `UPDATE` through `Exec` but
  does not inspect `RowsAffected`. `Exec` does not return `pgx.ErrNoRows`, so a
  nonexistent `(event_id, workflow_type, workflow_id)` row returns nil and the
  EventWorkflow reports completion.
- **Required invariant:** Retry of the same completed checklist identity is a
  success. Absence or identity mismatch is a durable orchestration error, not
  an idempotent completion.
- **Implemented:** A narrow domain completion port now owns the transition.
  `pg.EventRepo` locks the exact `(event_id, workflow_type, workflow_id)` row,
  returns its stored result when already terminal, updates it when pending, and
  returns typed `ErrDownstreamWorkflowNotFound` when absent. The activity
  exposes `completed_now` versus `already_completed` plus stored outcome/time;
  it no longer performs raw SQL or interprets `Exec` behavior. Real-Postgres
  coverage proves first completion, retry with a conflicting requested outcome
  preserving the authoritative stored value, and missing-identity failure.

### FF-070 — durable transition audit is best-effort

- **Verified path:** Monitor emission mutates fixture/event state and inserts
  `event_log` in separate repository calls. Insert errors are ignored. This
  allows the state transition to survive while its promised durable audit row
  is lost permanently.
- **Implemented:** `internal/contract/auditlog` owns the five current kinds and
  typed payloads. Monitor builds a record before mutation; `FixtureRepo` and
  `EventRepo` commit it in the same transaction as activation, completion,
  detection, the first stable crossing, or debounce-zero removal. A failed
  insert rolls back the state mutation for Temporal retry. Duplicate workflow
  votes do not create another row.
- **Simplification:** The standalone Composer, its nil-safe ignored-error
  surface, the unused `event.rank_recalculated` audit kind, and composer-only
  metrics/vocabulary were removed. Live NATS invalidation remains the separate
  `infra/event.NatsPublisher` path.
- **Proof:** Real-Postgres coverage forces an `event_log` constraint failure
  and observes the fixture transition roll back. A second test drives
  detected→stable→removed, retries the transition votes, and requires exactly
  one row of each kind.

### FF-071 — relational identity is only partly schema-enforced

- **Verified path:** Independent foreign keys allow an asset's event and
  fixture to disagree, a share's event to disagree with its asset, and a
  candidate's event/fixture/credited asset to cross identities while every
  referenced row still exists. Some removed-state, media-shape, and popularity
  bounds also rely only on application code.
- **Ordering:** Land this after FF-013. These constraints require an ordered,
  repairable migration and preflight checks over existing rows; they should not
  be another manual schema-hash boundary.
- **Implemented:** Correlated foreign keys now prove asset→event/fixture,
  share→asset/event, candidate→event/fixture, candidate→credited
  asset/event/fixture, and supersession→successor/event/fixture identity.
  Named checks require complete removal reason/timestamp pairs, structurally
  valid stored media/hash data, non-negative candidate measurements, positive
  popularity, and no self-supersession. New placements seed the first vote at
  asset insertion and add only the remaining credited delta, so no statement
  creates a temporarily invalid zero-popularity row.
- **Migration behavior:** Existing inconsistent rows abort the whole ordered
  migration with a bounded preflight class/count. The migration does not guess
  a fixture, successor, credited asset, or removal timestamp. Real-Postgres
  tests prove repair of a partial prior shape, fail-closed preflight rollback,
  and every correlated/value boundary.

### FF-072 — final Garage bytes can outlive a failed placement transaction

- **Verified path:** `CommitClipPlacement` checks for the deterministic asset,
  copies `staging/` to the final `assets/` key when absent, and only then calls
  the Postgres placement transaction. A database error returns without deleting
  that final key because the activity cannot know whether the transaction
  committed. A retry can adopt a durable asset, but exhausted retries or an
  ambiguous failure before the row exists leave an unowned final object.
- **Boundary:** FF-024 is necessary but not sufficient: it names only the
  `staging/` namespace. VAR/removal cleanup handles a known removed-event
  result, not an unknown placement result.
- **Required invariant:** Every final object must have a durable asset owner or
  remain inside a bounded in-flight grace window. Reconciliation must derive
  the deterministic asset identity and exclude active/retryable placement work;
  an eager delete on database error would risk deleting bytes for a transaction
  that actually committed.

### FF-073 — Firefox reaper acknowledges failed releases

- **Pre-fix path:** `ReapOrphans` continued after each `Release` failure and
  returned only the successful names with a nil error. The Temporal activity
  therefore recorded success and did not retry the failed set. A later
  15-minute sweep was the only recovery path.
- **Pre-fix lease ambiguity:** `ListLiveFleetEventIDs` kept every non-removed event
  whose fixture remained active, even after its EventWorkflow should have
  released the browser. A failed happy-path release could therefore stay outside
  the orphan set until fixture completion. The pending-downstream branch is
  still load-bearing for late-match discovery and must remain.
- **Required invariant:** The keep set must describe browser lease ownership,
  not merely event liveness. Reaping must attempt all eligible containers and
  return aggregated failures. Concurrent/double release must treat Docker
  remove-not-found as success after ownership has already been established.
- **Implementation (2026-09-09; deployed 2026-09-10 as `e344cf6`):** The existing rows now project
  warmup ownership across the debounce/spawn handoff and keep every pending
  downstream. Completed discovery no longer inherits fixture-wide ownership.
  The reaper targets the listed immutable Docker ID, rechecks its scope, and
  joins failures after independent attempts. Container-not-found is success;
  missing ownership evidence fails closed. No new lease table or schema.
- **Additional reproductions:** A same-name replacement was deleted using the
  old container's age; staging skipped cleanup after vendor failure and allowed
  only one attempt. New histories use up to three attempts inside a 3min total
  deadline, independent of vendor-poll success. The version marker preserves
  old command paths. See the [decision](./decisions/2026-09-09-firefox-cleanup-follows-discovery-ownership.md).
- **Verification:** New adapter, real-Postgres, and workflow reproductions failed
  before the fix and passed after it. Race checks passed for the fleet adapter,
  fleet activities, workflows, and targeted PG ownership cases. `make check`
  passed, including full integration/scenario tests; changed-document file links
  and whitespace checks also passed.
- **Rollout:** Both production workers verified `e344cf6` with their existing
  schedules and successful post-release polls. Natural eligible-orphan removal
  and failure retry remain unobserved. See the
  [release evidence](./history/search-window-and-cleanup-rollout-2026-09-10.md).
- **Boundary:** Pending checklists are still conservative ownership, not proof
  of Temporal liveness. No data repair or detached-volume cleanup was performed.

### FF-074 — post-release durable-data minimization audit

- **Scope:** Trace every table, column, constraint, and index from schema to
  current readers/writers. Classify durable values as authoritative,
  compatibility-only, derived cache, audit evidence, or unowned. Measure
  production cardinality, null rate, age, and index use through read-only
  queries where that evidence changes the decision.
- **Known candidates, not pre-decided deletions:** FF-054's webhook/outbox
  residue, `fixtures.completion_counter`, deprecated
  `fixtures.last_activity_at`, stored compatibility rank, legacy event state,
  redundant identity indexes accepted by FF-071, and candidate evidence whose
  retention may exceed its operational value.
- **Output:** Keep the audit as evidence. Give each accepted cleanup a stable
  issue, migration order, rollback/compatibility boundary, and retention rule.
  Do not combine unrelated destructive changes into one opaque migration and
  do not mutate production during discovery.

### FF-059 — VNC recovery uses the login path X already rejected

- **Evidence:** The locked
  [2026-07-22 decision](./decisions/archive-through-2026-08-16.md#2026-07-22--playwright-login-validation-twitter-blocks-playwright-login-raw-firefox-subprocess-fallback-confirmed-required)
  records X rejecting the username step in Playwright-instrumented Firefox and
  requires raw Firefox for login. Compose, the Twitter Dockerfile, entrypoint,
  and `cmd/twitter` instead ran the same Playwright browser with
  `headless=false` in VNC mode.
- **Prior impact:** Existing cookies could scrape and be maintained, but a full
  expiry could still require an out-of-band cookie import. The documented VNC
  procedure was not an evidence-backed recovery contract.
- **Implemented:** The search image is now headless Playwright only. VNC builds
  from `docker/twitter-auth/Dockerfile`, runs raw Debian Firefox ESR, and uses a
  two-second read-only SQLite capture loop. Firefox holds an exclusive database
  lock while open, so the operator closes it after login; the lock is an
  expected waiting state and capture follows the graceful close. The loop
  requires a non-expired `auth_token`, filters expired cookies, preserves the
  full cookie shape, and publishes through the existing strict-domain atomic
  writer. `/health` and `/status` expose capture evidence and build identity
  without cookie values. Invalid or unreadable profiles leave the prior backup
  untouched.
- **Local proof:** The raw image builds at 358 MB versus 1.03 GB for the
  existing Playwright search image. A disposable network-isolated container
  with no mounts proved the open-Firefox lock state, the post-close empty-
  profile state, and end-to-end conversion of synthetic Firefox rows into a
  mode-0600 backup plus `state=ready`. The container and fake profile were
  removed after the test. This does not claim a live X login.
- **Lifecycle:** The container-local supervisor owns only its raw Firefox and
  capture service. Raw login and automated search remain different containers;
  environment/network ownership continues to authorize search-fleet lifecycle.
- **Rollout boundary:** The immutable raw-Firefox VNC image built successfully
  as part of release `e2143ac`. The optional production VNC service was not
  running, so the release correctly did not create or recreate it.
- **Proof gate:** From a deliberately logged-out dev profile, authenticate in
  raw Firefox, require atomic capture, force static `/auth/verify`, then prove a
  fresh headless instance reloads and searches without copying the profile.
  Production proof requires separate authorization and a real expiry.

### FF-056 — normal-time clock normalization was cancelled by a clamp

- **Observed:** Abdelkarim's Barcelona–Al Ahly goal arrived from API-Football
  as 30'. Thirty rejected candidates retained a last-readable clock of 28',
  while Barcelona's official timeline labelled the goal 29'. Production
  checked 28 against a center of 30 and rejected it as two minutes away.
- **Cause:** The Python baseline and Go design normalize the provider's ordinal
  minute to the broadcast's completed-minute clock with
  `elapsed + extra - 1`. The Go implementation then clamped that result to at
  least `elapsed`; with no stoppage extra, the clamp always undid `-1`.
- **Implemented:** Remove the clamp without widening the configured ±1
  tolerance. Tests assert both `ExpectedMinute` and outcome for 1', 30',
  45+2', 47', and 90+4', including the accepted lower edge and a rejection one
  minute beyond it.
- **Validation evidence:** Among the already verified non-stoppage production
  shares, 143 of 165 sampled clocks were exactly `API elapsed - 1`, 20 equalled
  the API minute, and two were one minute ahead. This sample is
  validator-selected but confirms that minus one is the dominant live shape.
- **Rollout:** Release `136e2d2` deployed successfully on 2026-08-19 at
  19:10 UTC. Both workers, the API, and Twitter verified the exact immutable
  release identity. No database or object-store repair was required; existing
  completed discovery workflows remain historical, and new validations use the
  corrected clock center.

### FF-057 — scorebug period evidence was discarded before clock validation

- **Live evidence:** The Barcelona–Al Ahly broadcast used a reset clock with an
  explicit period label. Abdelkarim's API-30′ first-half goal showed
  `28:56 1st`; Zizo's API-51′ second-half goal showed `05:25 2nd`. The VLM wire
  contract requested only `MM:SS`, so the latter reached the evaluator as bare
  minute 5, was classified as first half, and rejected genuine-looking clips.
- **Earlier boundary evidence:** The integer parser also discarded the
  distinction between a bare running boundary, explicit `2H`/`ET`, and compact
  stoppage. `2H 00:30` became integer 45 and was classified H1; compact `45+2`
  became integer 47 and was classified H2. A normal API-46′ event normalizes to
  clock minute 45 and exposes the same collision.
- **Cause:** `FrameObservation` had no period field even though the parser
  understood period text embedded in `clock`. The constrained prompt required
  the model to emit only clock digits, guaranteeing that adjacent `1st`/`2nd`
  evidence disappeared before `Evaluate`.
- **Implementation:** The model now returns a nullable visible-period enum
  (`1H`/`2H`/`ET1`/`ET2`) per frame. A structured `ClockReading` retains the
  normalized absolute minute, pinned period, stoppage precision, frame index,
  and ambiguity. Visible `05:25 + 2H` normalizes to minute 50; continuous
  `50:25 + 2H` remains 50. Explicit wrong halves still reject. A plausible
  relative interpretation without visible period evidence can only enter the
  lower unverified pool—the API expectation never manufactures verification.
  Clock rejects persist all raw observations and normalized readings in the
  existing JSONB outcome detail; no schema migration is required.
- **Exact reset boundary:** An explicit `45:xx 2H` is structurally ambiguous:
  it can mean continuous time at the start of H2 or a clock that reset to
  `00:00` and reached the end of H2. The parser now retains both visual
  interpretations, 45 and 90, and lets the expected period/minute select a
  match within the unchanged ±1 tolerance. `15:xx ET2` similarly retains 120
  and 105. No ordinary minute gains a second interpretation.
- **Compatibility:** The model call count and 25/50/75 frame strategy are
  unchanged. The activity output is additive and nullable, so old Temporal
  payloads decode with `period=nil`; workflow command structure is unchanged.
- **Verification:** Focused domain, activity, and workflow suites cover both
  live scorebugs, continuous clocks, explicit conflicts, absent-period
  ambiguity, compact stoppage provenance, old payload decoding, and diagnostic
  persistence. On 2026-08-19, the deployed `gemma-4-12b` model accepted the
  strict nullable-period schema and correctly labelled all nine frames across
  three production-candidate replays. Abdelkarim's `28:51`–`28:57` frames were
  labelled `1H` and verified against API 30′; two Zizo clips with
  `05:24`–`05:29` clocks were labelled `2H`, normalized to minute 50, and
  verified against API 51′. Natural production validation remains before
  closure.
- **Boundary probe:** A real Gordon API-90′ reject was resolved and processed
  through the current three-frame/model/evaluator path. Gemma read
  `45:00`, `2H`, and a `00:10` stoppage sub-clock. The follow-up retained
  `[45, 90]` and verified minute 90; the previous evaluator had retained only
  45 and rejected the same shape.
- **Historical repair:** `scripts/replay_clock_rejects` plans the exact
  `clock present but does not match expected` selection, then—only in explicit
  apply mode—registers a separate deterministic checklist, preserves every
  prior verdict in `outcome_detail.replay`, checkpoints all search attempts,
  and runs the normal EventWorkflow sequentially. The Barcelona fixture plan
  is four events and 104 candidates.
- **First replay result:** Release `72f4f81` deployed at 21:12 UTC. The first
  replay workflow processed all 39 Abdelkarim candidates: 31 duplicates, one
  promotion, one intermediate promotion subsequently superseded, and six
  remaining clock rejects. The surviving verified clip is rank 1 at extracted
  minute 28 with popularity 30; the two prior unverified shares remain active.
  The runner then failed its audit-count assertion and did not prepare
  Raphinha, Zizo, or Gordon.
- **Replay audit boundary:** A nil terminal detail reached Postgres as JSON
  `null`, not SQL `NULL`. Concatenating the replay object therefore produced
  `[null, {"replay": ...}]` for 31 duplicate outcomes. No evidence was lost,
  but the promised object path was malformed. The terminal UPSERT now treats
  either null representation as an empty object. Rerunning the same identity
  normalizes only the exact two-element arrays owned by that workflow before
  verification; focused and full integration gates pass.
- **Completed repair:** Release `70fca8f` deployed at 21:27 UTC with its exact
  identity verified in both workers, the API, and Twitter. The resumed run
  normalized exactly 31 Abdelkarim envelopes, verified the completed 39-row
  identity, and processed the remaining 15 Raphinha, 18 Zizo, and 32 Gordon
  candidates sequentially. All four checklists closed as `assets_surfaced`;
  the persisted replay counts are `39/15/18/32`, with zero pending candidates
  and zero malformed arrays. Active shares now number `3/4/3/6` respectively;
  verified rank-one clips exist for Abdelkarim, Zizo, and Gordon, while
  Raphinha retains two verified clips at ranks one and two. The workflows
  emitted every promotion through the normal publication activity, logged no
  warnings or errors, and created no Firefox fleet container. Natural
  production validation remains required before closure.
- **Rollout:** Release `e9c3c54` deployed successfully on 2026-08-19 at 20:21
  UTC. Both workers, the API, and Twitter verified the exact immutable release
  identity. Both workers registered, all three Temporal schedules remained
  active, and the first post-release active-poll cycle completed with zero
  errors. The release changed no database schema or object-store state and
  stranded no Firefox fleet instance.

### FF-055 — live leader flags survive a drawn result

- **Observed:** A 2026-08-19 production audit found 12 completed draws among 60
  played completed fixtures. Ten retained a non-null winner inconsistent with
  their tied score. No sampled non-draw completed fixture had a winner that
  contradicted its score.
- **Cause:** API-Football reports `teams.*.winner` for the current leader during
  live play and returns `null` / `null` while tied. `Fixture.UpdateWinners`
  ignored null inputs, so an equalizer could not clear the stored leader. The
  archived Python implementation carried the same incorrect final-only
  assumption.
- **Implemented:** Ordinary and `AET` winner state now derives from aggregate
  score; `PEN` derives from the shootout; ties and incomplete scores produce
  `null` / `null`. Exceptional terminal results use the provider's exact
  nullable flags because their scores are not authoritative. Ingest and active
  reconcile share this domain operation. FF-063 later retained `PEN` decision
  state as completion audit evidence but removed it as a permanent retirement
  gate.
- **Tests:** Domain tables cover home/away/tied/missing, shootout, and
  exceptional outcomes. Monitor regression covers a stored 1–0 leader followed
  by a 1–1 response. FF-063's completion tests cover absent, tied, and decided
  shootouts under terminal grace.
- **Rollout:** Release `5962dd2` deployed successfully on 2026-08-19 at
  17:52 UTC. Both workers, the API, and Twitter verified the exact immutable
  release identity. A guarded transaction then cleared winner state on the ten
  verified stale `FT` draws and aborted unless all ten still matched the tied
  score and stale-winner predicates. A single production `fixture.update`
  invalidation reached the connected subscriber; direct API verification
  returned `winner: null` for both teams on all ten fixtures. A natural future
  lead-to-tie transition remains the production behavioral proof. See the
  [decision record](./decisions/2026-08-19-winner-state-is-derived-from-canonical-scores.md).

### FF-054 — remove dormant webhook and outbox schema surfaces

- **Proof:** Production code has no query, repository, handler, or worker for
  `webhook_subscriptions`, `webhook_deliveries`, or `outbox_cursor`; only
  `schema.sql` and its schema-shape test reference them.
- **Boundary:** Deleting them from `schema.sql` changes the embedded hash and
  blocks worker/API startup against every durable database until an explicit
  migration drops the live objects and stamps the new hash.
- **Sequence:** Finish the current FF-041 hash-version migration convergence,
  then use the existing one-migration-at-a-time flat-schema contract. Do not
  conceal this operational change inside a code-layout rollout.
- **Schema-comment debt:** `schema.sql` still describes provider winner flags
  as final-only and mentions the removed completion fast-path. The schema hash
  fingerprints comments, so correcting those bytes by itself would block every
  durable environment. Refresh them inside this same planned migration and
  stamp change rather than manufacture a comment-only production migration.

### FF-053 — legitimate 1.739 landscape clips failed the metadata gate

- **Observed:** Elche's 76′ goal in Deportivo La Coruna–Elche, fixture
  `1570337`, event `a80e663d-178a-4b65-99f5-734f724ccf67`, on 2026-08-17.
- **Evidence:** Four candidates from `imov_31`, `FoudeLiga`, `ci3xii`, and
  `tikitakafut_` were rejected as `aspect_too_narrow_1.739`. Manual review
  confirmed legitimate goal footage in at least three. Because `PreFilter`
  rejects from syndication metadata, none reached download, dHash, or vision.
- **Decision:** Admit 1.73–1.82. The lower boundary sits below the observed
  legitimate 1.739 cluster but above the prior 1.60–1.72 letterbox/social
  band. This changes admission only; dHash Hamming and run thresholds remain
  unchanged. See the [decision record](./decisions/2026-08-17-live-evidence-sets-landscape-aspect-admission.md).
- **Verification:** Domain tests pin 1.739 and exactly 1.730 as accepted,
  1.729 as rejected, and 16:10 as rejected in both pre- and post-download
  gates. Release `201cdf1` deployed successfully at 03:11 UTC on 2026-08-18;
  the next natural candidate in the changed band still owes live proof.

### FF-052 — phone-of-display clip passed vision validation

- **Observed:** The sole surfaced asset for the same Elche event came from
  the [XimoSantanaaa source tweet](https://x.com/XimoSantanaaa/status/2089451963997933625)
  and is a phone recording of a display.
- **Evidence:** The durable Temporal result classified all three frames as
  `soccer=true, screen=false` (`ScreenVotes=0`) and read clocks `42:28`,
  `75:39`, and `75:42`; two clocks supported the 76′ event, so the candidate
  was promoted as verified. The intended majority screen gate exists and
  works when the model supplies positive votes; this is a classifier false
  negative, not a missing workflow branch.
- **Constraint:** Do not remove or bypass vision, and do not reject all
  fan-shot footage. Calibrate with positive phone/TV examples plus clean
  broadcasts so a tighter rubric does not trade this false accept for broad
  clip loss.

### FF-050 — measure and shorten event-to-surface latency

- **Outcome:** Surface the first valid clip as soon as the required evidence is
  available. Preserve search coverage, Temporal durability, exact-byte
  ownership, serialized perceptual-dedup decisions, and the LLM/ffmpeg
  admission limits.
- **Live evidence:** Elche event
  `a80e663d-178a-4b65-99f5-734f724ccf67` began 60.0 seconds after first
  provider observation, consistent with the three-poll debounce. The first
  candidates arrived on search attempt 2; the eventual survivor arrived on
  attempt 3 at event elapsed 126.635 seconds. From that observation to frontend
  publication took 23.638 seconds: download 1.392 seconds, dense hash 12.575
  seconds, vision 9.652 seconds, and promotion plus publication 45 milliseconds.
  Observation and terminal persistence added only tens of milliseconds.
- **Interpretation:** The post-discovery path does not contain an unexplained
  queue or persistence pause in this sample. Hashing and vision are the
  critical path. Running them concurrently could save at most the shorter
  stage. Category-scoped perceptual dedup already runs after vision, so every
  hash-successful MD5-unique clip receives the model call today; overlap would
  add vision work only for clips whose hash later fails or returns an
  insufficient sequence. It would still couple the two shared ffmpeg lanes and
  require a durable per-candidate join/cancellation policy. FF-041/FF-005 now
  bound and version hashing locally; measure the deployed result before
  reconsidering overlap.
- **Rollout:** Commit `0e1bbdf` deployed successfully on 2026-08-17 at
  14:10 UTC. Both workers, the API, and Twitter reported the exact release
  identity; all schedules were active, Twitter was authenticated and healthy,
  and no scoped fleet instance was running or stranded. The Elche workflow is
  the first representative production measurement after that rollout.
  Bounded hashing then deployed in release `201cdf1` at 03:11 UTC on
  2026-08-18. Immediate health and schema checks passed; no active fixture was
  available for the before/after candidate-path measurement.
- **Completion boundary:** Record before/after critical-path and saturation
  evidence for each accepted change. Prefer the smallest change that removes
  the measured bottleneck; do not add a streaming protocol, queue, service, or
  concurrency layer without a demonstrated benefit. FF-034 owns candidate
  durability, FF-037 owns work-lane isolation, and FF-046 owns selector-blocking
  durable effects.

### FF-102 — metadata-only MP4 copies consume distinct exact-variant work

- **Status:** v1 deployed in `ee4eafb` and the unknown-packet-duration v2
  repair deployed in `6264693` on 2026-09-28. First-match-day v1 validation
  found unknown packet durations suppressing identity for many valid clips;
  post-v2 natural-traffic validation is pending.
  See the [release record](./history/event-media-identity-rollout-2026-09-28.md)
  and [follow-up decision](./decisions/2026-09-28-unknown-packet-duration-media-identity.md).
- **Observed:** Barcelona retained uploads can have different raw MD5s while
  encoded video, audio, packet timing, and playback metadata are identical.
  Container creation/modification tags alone caused separate dense hashes,
  model calls, and accepted objects. Identical sampled dHashes alone are not
  proof: four reviewed pairs had real media differences. In a 2026-09-28
  read-only post-release snapshot, 202/731 fingerprint probes failed and
  60/95 new retained assets had NULL identity. Four locally probed fallback
  assets from different events omitted duration on every video packet while
  retaining timestamps and stream end evidence. No accepted different-byte
  alias had been observed yet, so natural join behavior remains unproven.
- **Invariant:** One accepted encoded-media asset per event and versioned
  fingerprint; never share an asset across events. Preserve each tweet's raw
  MD5 and support vote. Missing fingerprint evidence falls back to raw MD5;
  existing histories and retained objects are not rewritten.
- **Implementation:** FFmpeg adapter probes every audio/video packet and
  playback-relevant stream metadata; EventWorkflow gates exact claims and
  legacy replay; accepted metadata-only followers reuse the original asset;
  Postgres enforces the event-scoped unique identity and stores candidate
  `raw_md5`. See the [decision](./decisions/2026-09-23-event-scoped-media-identity.md).
- **Validation:** Full test suite (including disposable Postgres migration and
  event-scope checks), fast formatting/vet/lint gates, and the reviewed local
  MP4 corpus passed. The opt-in real-media regression now asserts all sixteen
  reviewed files form exactly four fingerprint groups despite different raw
  bytes; normal unit tests assert metadata-only equivalence and playback
  differences with fake ffprobe evidence.
- **Historical inventory:** A separately approved read-only
  [Raphinha/Cancelo inventory](./design/audits/event-media-identity-inventory-2026-09-23.md)
  verified four exact-media groups, sixteen retained objects, and at most
  53.51 MiB of early-reclaim opportunity in three events. It changed no
  production state. Legacy SQL evidence and share IDs cannot be hard-deleted;
  ordinary FF-079 retention will reclaim their media after the public window.
- **Remaining:** Measure v2 probe coverage and actual different-byte
  same-asset joins on new production candidates. Neither migration rewrote
  historical assets or replayed events; v2 does not backfill those assets.

## Deferred decisions and validation

These are not accepted correctness bugs. They stay visible until measurement or
product direction justifies promotion. The complete prior-audit mapping is in
the [2026-08-17 Codex audit](./design/audits/audit-2026-08-17-codex.md#prior-audit-disposition).

| Source | Decision or evidence still required |
|---|---|
| Historical credential exposure | New staged/outgoing scans do not prove old credentials revoked. October 21 read-only comparison found no historical API value in current config and neither historical Twitter cookie in persisted prod cookies. Owner-side revocation/session review remains; no authenticated validity probe, rotation or history purge ran. See the [source-security ledger](./security.md). |
| `FF-104` follow-up | Define scheduled Garage metadata snapshots, off-volume backup coverage, and a restore test. The completed repair and enabled syncing do not protect this single-node store against disk loss. |
| `AUD-0813-CF-153` | Promoted to FF-059: current VNC contradicts the locked raw-Firefox recovery decision; implement and prove the corrected path before waiting for another expiry. |
| `AUD-TWITTER-COOKIE-WRITER` | FF-109 implements read-only event sessions and conditional static publication locally. Deployment and real rotation validation remain gated. |
| `AUD-0813-CF-175` | Decide whether national-team coverage needs an explicit seed beyond league-derived rosters. |
| `AUD-0813-CF-179` | Measure public playback before restoring unused `ffmpeg.Faststart`. |
| `AUD-0813-CF-SLO` | Define a match-coverage SLO before adding summary storage or alerts. |
| `AUD-0813-CF-SCORE` | Decide whether clients need score-at-detection history. |
| `AUD-0813-P3-14` | Measure rank-rebalance cost at real event sizes before replacing the simpler full rebalance. |
| `AUD-DESIGN-TRACING` | Add distributed tracing only when a concrete cross-service diagnostic requires it. |

Do not schedule global coverage floors or a generated log catalog. FF-061 now
classifies page/network evidence and preserves usable-search accounting. Its
natural validation measured HTTP 429, limit 50, remaining 0, and a roughly
15-minute reset window on the shared account/IP path. Any admission or backoff
policy belongs inside FF-038's atomic fleet controller, not in an independent
limiter.

The [October 15 shared-admission proposal](./design/proposals/twitter-shared-admission.md)
compares existing limiter/queue patterns and proposes a durable resource
coordinator behind the fleet's HTTP boundary. A network-isolated real-Firefox
probe verified that request routing can block a timeline fetch before it
reaches a local fake upstream. This is not an implemented controller or a
production policy change. The research also identifies rendered-then-429
classification and partial-candidate handling that must change together;
restarting a page on every fair turn could repeatedly consume the same prefix.
The private Temporal 1.24.3 Signal/receipt probe passed retry, worker replacement
and history rotation. Default Workflow Updates were disabled in that test
namespace, so no server feature change is proposed. The
[implementation plan](./design/proposals/twitter-shared-admission-implementation.md)
preserves the fifteen-usable-search target and proposes a thirty-minute
cumulative admission-wait budget, without long-held X pages.
It also identifies a checkpoint sequencing/fencing change: deliberate deferral
advances neither counter currently used to decide which evidence is newest.
The October 16 review withdrew whole-search serialization: atomic request
reservations, not a one-active-scan cap, protect quota; preserve healthy
concurrency and review scarce-request fairness against measured evidence.
Passive request accounting deployed October 16 as `62af131` in the browser's
existing event listeners and optional search evidence, with bounded records,
explicit gaps, correlated diagnostics and no routing/waits. Health, identities,
polling, REST and retained playback passed. The October 21 retained-traffic
review found 1,927 physical requests across 1,767 scans, including 582 HTTP
429s; shared exhausted windows are now measured, not hypothetical. See the
[current evidence](./design/proposals/twitter-shared-admission.md#problem-and-current-evidence).
See the [accounting decision](./decisions/2026-10-16-twitter-admission-starts-with-passive-accounting.md)
and [rollout record](./history/twitter-accounting-rollout-2026-10-16.md).
Admission runtime changes, scheduling review, natural coverage evidence, and
explicit production approval remain; this is not an admission release.

October 22 interruption safety deployed October 30 as `4a45e2a8`. Sticky
timeline failures produce unavailable partial results; versioned workflows
persist their candidates before handling outage counters, without checkpointing
failed observations. Candidate-bearing partial responses require an applied
fixed-window echo, and canceled navigation closes only its own page. The
[decision](./decisions/2026-10-22-interrupted-searches-retain-candidates.md)
records the coordinated worker/browser release gate. A test-only quota model
exercises conservative reservations and recovery; no controller, scheduling
policy, enforced quota wait or new service is included. Health, release
identities, resumed polling and retained playback passed; natural interrupted
searches remain to validate. See the
[rollout record](./history/twitter-interruption-rollout-2026-10-30.md).

The [completed September 9 MLS audit](./design/audits/mls-search-recovery-2026-09-10.md)
extends FF-038's evidence: 35 HTTP 429s across six reported reset values, with
all surviving discoveries recovering their usable budget. Some observations
arrive after their reset header. Model shared cooldown/recovery offline before
choosing a policy; do not equate search attempts or scrolls with HTTP requests.

## Behavior that is intentional

- Goals, red cards, and missed penalties are intended to run the full discovery
  workflow, including 15 usable Twitter search observations. FF-061 enforces
  that contract; unavailable feeds and activity errors consume only the
  separate bounded outage budget.
- Perceptual dedup is event-scoped and category-scoped. Do not classify the
  lack of general cross-event fuzzy dedup as a bug without new evidence.
- The archived Python implementation is a behavioral reference, not the Go
  architecture template.
