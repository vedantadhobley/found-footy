# Architectural decisions

This directory is the current decision-log entry point. Code and focused
as-built ledgers define what exists; decisions explain why a material contract
changed. Active bugs and deferred work belong in [`todo.md`](../todo.md), not
here.

## Current state

All decisions through 2026-08-16 are preserved, newest first, in the
[frozen archive](./archive-through-2026-08-16.md). The old
[`docs/decisions.md`](../decisions.md) path is a compatibility index that keeps
its historical heading anchors valid.

New decisions after the frozen archive:

- [Use the same NATS subjects on independent brokers](./2026-12-30-local-nats-subjects.md)
  — keep the deployment in the source stamp and route by project, domain and action.
- [Attribute Firefox video shares and reuse the same file within an event](./2026-12-26-firefox-shared-media.md)
  — distinguish post support from original media without storing raw search responses.
- [Separate seeing a Firefox post from resolving its video](./2026-12-26-firefox-deferred-media.md)
  — allow later public files without another search or metadata request.
- [Recognize withdrawals before discovery](./2026-12-26-pending-goal-withdrawals.md)
  — separate an explicit pending-goal reversal from missing stable plays.
- [Isolate production browser storage](./2026-12-24-production-browser-storage.md)
  — keep the account stop shared without sharing login profiles or credentials.
- [Decline playback bytes on guarded search pages](./2026-12-23-firefox-search-playback.md)
  — avoid paused-player memory pressure while preserving the independent worker download.
- [Match rendered Firefox posts to public attachments](./2026-12-23-firefox-root-attachments.md)
  — enrich existing root players from completed search responses without another request.
- [Respect search and media limits](./2026-12-23-respect-search-and-media-limits.md)
  — stop on explicit search exhaustion and avoid multiplying a shared CDN retry budget.
- [Recover a missed regulation whistle](./2026-12-23-archive-final-recovery.md)
  — corroborate archive roles and incident order, preserve recency and start real grace.
- [Separate Firefox session verification from search health](./2026-12-23-session-only-maintenance.md)
  — keep periodic cookie sync without a synthetic search on each run.
- [Share in-flight public MP4 downloads within an event](./2026-12-23-share-in-flight-public-mp4.md)
  — keep one staging owner and one independent outcome per tweet.
- [Serialize Firefox capacity checks through Docker start](./2026-12-22-firefox-capacity.md)
  — coordinate fresh starts and restarts across workers using the same database.
- [Share one headless account stop, isolate session writers](./2026-12-22-browser-account-stop.md)
  — stop searches and maintenance on refusal; prevent stale session publication.
- [Release the operation's browser at search end](./2026-12-22-browser-search-ownership.md)
  — separate Firefox demand from candidate draining and protect successor instances.
- [Pin the discovery route per operation](./2026-12-22-discovery-route.md)
  — separate X source selection from fleet capability and keep ESPN independent.
- [Revalidate expired ESPN finals](./2026-12-21-espn-terminal-revalidation.md)
  — let a fresh, matching terminal inventory restore eligibility for normal completion.
- [Retain eligible public MP4s in browser results](./2026-12-19-browser-public-renditions.md)
  — reuse the direct-file path without changing tweet identity or paid receipt policy.
- [Verify browser targets and restrict the dev display](./2026-12-19-verify-browser-dispatch.md)
  — check the session at dispatch and move dev noVNC behind an operator tunnel.
- [Isolate dev browser sessions](./2026-12-19-isolate-dev-browser-sessions.md)
  — separate the dev snapshot and login profile; refuse stale fleet mounts.
- [Pin the X search vendor per live operation](./2026-12-19-pin-twitter-search-vendor.md)
  — share page ownership and media intake without moving paid cursors across accounts.
- [Use public Twitter MP4s from search](./2026-12-19-twitter-native-renditions.md)
  — remove the extra metadata dependency without changing candidate identity or validation.
- [Narrow the final Twitter search with verified ESPN footage](./2026-12-18-espn-verified-final-twitter-window.md)
  — start at minute 6 only after complete paging and an accepted, clock-verified ESPN 1080p variant.
- [Recover ESPN health from live evidence](./2026-12-17-espn-recovery-uses-live-evidence.md)
  — separate match documents from heartbeats and park failed post-grace readers.
- [Use Qwen for production OCR](./2026-12-09-qwen-production-ocr.md)
  — pin the qualified prompt and separate cache epoch; keep worker concurrency unchanged.
- [ESPN placeholders cannot qualify fixtures](./2026-12-05-espn-placeholder-eligibility.md)
  — require a real tracked side without excluding unresolved opponents or changing competition scope.
- [Guard the last Twitter search window](./2026-12-03-guard-final-twitter-window.md)
  — pin a minute-2 lower bound only after complete earlier paging on the measured cadence.
- [API discovery searches for native video](./2026-11-30-api-searches-native-video.md)
  — narrow only new API queries; versioned replay and saved queries preserve
  existing operations. Deployed December 5; provider savings remain unmeasured.
- [OCR reuse assumes a fixed 12B deployment](./2026-11-29-ocr-reuse-assumes-fixed-12b.md)
  — defer automatic Control revision tracking; use the existing manual cache
  epoch under an explicit fixed-model assumption, preserving exact inputs and
  independent event verdicts; new-operation reuse enabled, natural hits validating.
- [Live search pins elapsed-minute schedules](./2026-11-28-live-search-pins-minute-schedules.md)
  — optional CSV offsets, one final wide query, independent retries and retained
  old-policy recovery; support deployed as `e2ff7779`, with explicit cadence
  activated for new natural operations after separate approval.
- [Live search uses incremental ranges](./2026-11-26-live-search-uses-incremental-ranges.md)
  — one-minute cadence/overlap, frozen queries and one final whole-period catch-up;
  deployed as `18ff63a3` for new natural events; code default off.
- [Live search has a minimum duration](./2026-11-25-live-search-has-minimum-duration.md)
  — fifteen minutes is a minimum, not a cutoff or fixed call count; longer
  cost-efficient coverage is welcome, with numerical policy/implementation pending.
- [OCR reuse follows independently managed Control revisions](./2026-11-25-model-revisions-follow-control.md)
  — deferred automatic discovery/request identity for independent model changes;
  its immediate activation requirement is superseded by the fixed-12B decision.

- [OCR reuse requires exact media identity](./2026-11-24-ocr-reuse-requires-exact-media.md)
  — accepted FF-114 design constraint: exact media plus identical sampled
  inputs/vision contract; never dHash or sampled-frame coincidence alone;
  deployed default off, with durable shared attempts and independent event
  evidence; production migration, compatible release and activation complete,
  natural cache-hit acceptance pending.
- [Native fixture freshness follows the published inventory](./2026-11-24-native-fixture-freshness-follows-published-inventory.md)
  — FF-113 removes the hidden refresh horizon and shares guarded schedule writes
  with rediscovery; bounded concurrency and live/played protection remain, deployed.
- [Native metadata fills ignore reader lifecycle](./2026-11-24-native-metadata-fills-ignore-reader-lifecycle.md)
  — FF-113 country/season-bound round blank fills preserve football state on
  owned and completed fixtures; deployed with the guarded schedule follow-up.
- [API retry backoff is independent of account pacing](./2026-11-24-api-retry-backoff-is-independent-of-pacing.md)
  — keeps seconds-scale failure retries when paid request admission increases;
  worker-only rollout complete, no query or schema change.
- [Native stage labels use explicit season titles](./2026-11-24-native-stage-labels-use-explicit-season-titles.md)
  — acquires verified fixture-scoped stage suffixes through shared decoding,
  without inventing matchweeks or adding upstream requests; deployed to workers.
- [Replays pin their explicit search source](./2026-11-23-replays-pin-search-source.md)
  — one prepared API replay with global admission off; source identity stays
  fixed while retryable runtime progress and receipts survive unchanged.
- [Failed API pages yield to fresh searches](./2026-11-22-failed-api-pages-yield-to-fresh-searches.md)
  — abandon only incomplete pagination after bounded retries; preserve owned
  candidates, committed receipts, fixed bounds and cumulative request budgets.
- [Twitter search uses durable API pages](./2026-11-22-twitter-search-uses-durable-api-pages.md)
  — default-off API acquisition, account-scoped admission and acknowledged page
  receipts retain paid progress without changing the candidate pipeline.
- [Media candidates have source provenance](./2026-11-21-media-candidates-have-source-provenance.md)
  — independent ESPN discovery into the existing pipeline, durable references
  and explicit media-access/rollout gates; no production enablement.
- [Twitter cookie writers share one numeric owner](./2026-11-21-twitter-cookie-writers-share-numeric-owner.md)
  — aligns raw/headless UID/GID at 1001 while keeping private snapshots; old
  profile migration and production rollout remain separately approved actions.
- [Search recovery requires a usable feed](./2026-11-21-search-recovery-requires-usable-feed.md)
  — separates search-health audits from login success and recognises reviewed
  legacy/new search operations without deploying a protocol workaround or queue.
- [Native optional metadata preserves known facts](./2026-11-20-native-optional-metadata-preserves-known-facts.md)
  — shares partial schedule merge, acquires bounded optional country metadata
  and permits authority-checked country-only blank fills without lifecycle writes.
- [Cutover binds independent parent catalogs](./2026-11-19-cutover-binds-independent-parent-catalogs.md)
  — requires explicit version-2 parent evidence outside fixture membership,
  with exact-token review and the same atomic batch; no additional migration.
- [Reviewed source cutover is one atomic batch](./2026-11-17-reviewed-cutover-is-one-atomic-batch.md)
  — binds the complete reviewed inventory and eligible never-played transfers
  under an exact preview token, with one global retry receipt and no source enablement.
- [Native mutation and access-recovery permissions are explicit](./2026-11-17-native-mutation-and-recovery-permissions-are-explicit.md)
  — adds one default-off enforcement-only runtime cap and an exact-token,
  audited same-authority refusal recovery without automatic retries or transfer.
- [Confirmation is a public state, not progress](./2026-11-17-confirmation-is-a-public-state-not-progress.md)
  — uses the existing lifecycle state, deprecates public use of the raw counter
  and preserves nullable clocks/name-only actors without new fields or timers.
- [Source cutover requires paused and drained work](./2026-11-16-source-cutover-requires-paused-and-drained-work.md)
  — selects one worker runtime, excludes unused paid dependencies and installs
  native schedules paused behind read-only lifecycle/Temporal prerequisites.
- [Native ingestion owns tracking eligibility](./2026-11-16-native-ingestion-owns-tracking-eligibility.md)
  — caches explicit seed rosters, pins verified reader routes and returns
  never-started fixtures to slow checks after six hours without losing history.
- [Native health keeps source and authority scope](./2026-11-16-native-health-keeps-source-and-authority-scope.md)
  — isolates native causes and whole-source recovery, preserves evidence across
  claims, and fences obsolete mutations and receipts.
- [Native fixture retirement keeps display recency](./2026-11-16-native-fixture-retirement-keeps-display-recency.md)
  — separates ordered terminal evidence from final-whistle recency, retains
  guarded grace retirement and classifies acknowledged public updates.
- [Native feed ownership reuses the video pipeline](./2026-11-15-native-feed-owner-reuses-video-pipeline.md)
  — isolates sockets in Temporal, retains durable source recovery controls and
  dispatches independent existing effects without delaying incident deadlines.
- [Native incidents use continuous evidence](./2026-11-15-native-incidents-use-continuous-evidence.md)
  — confirms/removes/corrects after qualified continuous minutes, preserves
  ordered contradictions and commits canonical transitions atomically.
- [Native fixture import preserves creation origin](./2026-11-09-native-fixture-import-preserves-origin.md)
  — separates source discovery, canonical allocation and immutable provenance
  from live ownership and protected fixture reconciliation.
- [Canonical football identity and clock precision](./2026-11-07-canonical-football-identity-and-clock.md)
  — adds typed entity mappings and native event storage while preserving null
  clocks/names and keeping allocation/confirmation behind runtime cutover gates.
- [Source identity and reader ownership are separate](./2026-11-07-source-identity-and-reader-fences.md)
  — preserves canonical IDs and distinguishes authority, reader claims, delivery
  ordering and latest-only normalized evidence before ESPN runtime integration.
- [ESPN becomes the primary football provider](./2026-11-05-espn-becomes-primary-football-provider.md)
  — selects ESPN, accepts the known Turkish assist/cup coverage tradeoff and
  focuses remaining work on native identity, adaptation and safe cutover.
- [ESPN CDN directives replace documents](./2026-11-03-espn-cdn-directives-replace-documents.md)
  — handles validated same-topic replacement checkpoints in the isolated
  recorder without treating directives as empty patches or changing production.
- [Dismissal icons use a normalized subtype](./2026-10-27-dismissal-icons-use-normalized-subtype.md)
  — exposes explicit second-yellow evidence for consumer icon selection without
  provider parsing, label matching or a database change.
- [Dismissal labels require explicit provider detail](./2026-10-26-dismissal-labels-require-explicit-provider-detail.md)
  — recognizes documented combined-card dismissals, preserves generic-red
  uncertainty and event identity, and uses the existing frontend label contract.
- [Interrupted searches retain their candidates](./2026-10-22-interrupted-searches-retain-candidates.md)
  — separates candidate durability from scan success, preserves timeline failures,
  and closes canceled pages without implementing shared admission.
- [Public source security and third-party references](./2026-10-21-public-source-security-and-references.md)
  — adds isolated staged/outgoing secret gates and keeps full vendor exports
  local without assuming redistribution rights, deleting bytes or rewriting history.
- [Remove historical AI co-author trailers](./2026-10-21-remove-ai-coauthor-trailers.md)
  — records the approved metadata-only rewrite, private recovery backup,
  public revision map, and unchanged application/release identities.
- [Retired Python source leaves the working tree](./2026-10-21-retire-python-working-tree.md)
  — removes unused legacy source and caches, preserves exact Git retrieval,
  and leaves production state and schema checksums untouched.
- [Go development returns to main](./2026-10-20-go-development-returns-to-main.md)
  — promotes the production-tested Go lineage without rewriting history,
  preserves independent research, and separates legacy reference from rollback.
- [Event scores follow the observed timeline](./2026-10-18-event-scores-follow-observed-timeline.md)
  — separates provisional goal boundaries from aggregate scores, keeps genuine
  ambiguity local, and hands off a stable consumer scoreline layout.
- [Control errors and request correlation stay at the HTTP boundary](./2026-10-17-control-errors-and-request-correlation.md)
  — distinguishes admission from availability, preserves bounded response
  metadata, and delegates retry guidance to Temporal without a model scheduler.
- [Twitter admission starts with passive accounting](./2026-10-16-twitter-admission-starts-with-passive-accounting.md)
  — records bounded request identity, quota/timing evidence and explicit
  gaps without routing, admission, healthy-search serialization or new waits.
- [Explicit CDN geographic denials are terminal candidate outcomes](./2026-10-15-explicit-cdn-geographic-denials.md)
  — recognizes only bounded literal denial evidence, preserves unknown-403
  retries, and stores a separate reason without raw bodies or signed URLs.
- [Vision capacity waits in Temporal](./2026-10-15-vision-capacity-waits-in-temporal.md)
  — isolates validation on a capped activity queue inside existing workers,
  preserves old histories, and keeps execution deadlines out of local backlog.
- [Garage syncing and stopped metadata recovery](./2026-10-05-garage-syncing-and-recovery.md)
  — enables metadata/block syncing and requires fresh stopped-state capture,
  identity-preserving reconstruction, checked reads, and private rollback.
- [Local inference does not require Tailscale](./2026-10-03-local-inference-does-not-require-tailscale.md)
  — worker Compose maps the existing Control hostname to Docker's host gateway
  so local inference survives a Tailscale or split-DNS outage.
- [Unknown packet duration preserves conservative media identity](./2026-09-28-unknown-packet-duration-media-identity.md)
  — keeps `media-v1` stable and adds a stream-end-guarded `media-v2` for
  otherwise complete clips whose video packets omit duration.
- [Encoded-media identity is scoped to an event](./2026-09-23-event-scoped-media-identity.md)
  — preserves raw MD5 evidence while joining MP4 metadata-only copies before
  dense hashing, with no cross-event asset sharing or historical rewrite.
- [Engineering gates follow Git and Go module boundaries](./2026-09-19-engineering-gates-follow-git-and-go-modules.md)
  — excludes ignored forensic programs while dynamically validating every
  tracked or ordinary-untracked Go module as independent source.
- [Event recovery reuses EventWorkflow under a new identity](./2026-09-18-event-recovery-reuses-event-workflow.md)
  — FF-101 adds a dry-run-first operator command with idempotent registration,
  bounded transient retry and fresh-search modes without a second pipeline.
- [Public event presentation is producer-owned](./2026-09-18-public-event-presentation-is-producer-owned.md)
  — adds provider-independent event/round semantics and parity-guarded score
  context without opaque sort keys, timezone leakage, schema, or NATS changes.
- [Public search folds accents in PostgreSQL](./2026-09-18-public-search-folds-accents.md)
  — keeps stored display text unchanged while the official `unaccent`
  extension matches plain-keyboard queries and backend-owned provenance drives
  consumer highlights across every search arm.
- [Track Turkish Süper Lig clubs across competitions](./2026-09-18-track-turkish-super-lig.md)
  — adds league 203 as a team-roster seed and makes tracked-team cache refresh
  immediately when the configured league set changes.
- [Vision retains literal period labels](./2026-09-18-vision-retains-literal-period-labels.md)
  — 12B transcribes raw period text at exact temperature zero; Go owns the
  conservative mapping while old normalized observations remain readable.
- [Running stoppage retains the ending period](./2026-09-18-running-stoppage-retains-ending-period.md)
  — FF-097 uses bounded running-clock/allowance evidence without minute arithmetic,
  period-offset guesses, new inference calls or historical evidence rewrites.
- [Relative clocks require visible period evidence](./2026-09-17-relative-clocks-require-visible-period.md)
  — removes API-driven half/extra-time offset guesses while retaining explicit
  reset clocks, added-time normalization and immutable historical evidence.
- [Clock fields preserve visible evidence](./2026-09-15-clock-fields-preserve-visible-evidence.md)
  — FF-094 preserves running timers, bounds secondary arithmetic and removes
  period-only frozen-clock verification without changing tolerance or sampling.
- [Provider policy starts in shadow without disabling atomic writes](./2026-09-17-provider-policy-starts-in-shadow.md)
  — FF-075 defaults all guarded writers to advisory policy, records restricted
  plans separately from actual effects, and requires match-window review before enforcement.
- [Provider policy and canonical mutations share one transaction boundary](./2026-09-16-provider-policy-and-mutations-share-one-transaction.md)
  — FF-075 composes durable health with local observation policy under locks,
  commits each fixture plan atomically, and returns retry-safe effect receipts.
- [Provider health evidence survives polls and retries](./2026-09-16-provider-health-evidence-survives-polls.md)
  — FF-075 adds durable internal progress, causes, and retry receipts to active
  polling; the later transaction-boundary decision makes that policy enforceable.
- [Popularity counts direct source support](./2026-09-13-popularity-counts-direct-support.md)
  — FF-081 separates per-clip matching evidence from exclusive alias routing;
  scores overlap across clips, while quality and singleton rules stay unchanged.
- [Selection commits with incoming placement](./2026-09-12-selection-commits-with-incoming-placement.md)
  — FF-081 integrates object checks, atomic reselection, current-state retries,
  versioned workflow recovery and existing notifications; rollout remains separate.
- [Restored clips keep one source owner](./2026-09-12-restored-clips-keep-one-source-owner.md)
  — FF-081 implements the pure direct-support planner and atomic reselection
  repository; exclusive popularity is superseded by direct source support above.
- [Accepted validation follows exact assets](./2026-09-12-accepted-validation-follows-exact-assets.md)
  — FF-093 retains bounded accepted observations with the observed MD5 in the
  existing placement transaction; no new model call or keeper-policy change.
- [Losing candidates preserve existing keepers](./2026-09-11-losing-candidates-preserve-existing-keepers.md)
  — FF-092 stops a losing bridge from retiring other kept clips, preserves
  old Temporal histories, and leaves broader keeper selection separate.
- [Search windows follow the first event observation](./2026-09-10-search-window-follows-first-observation.md)
  — FF-091 fixes a durable event-relative cutoff, guards known-video early
  stops with scan evidence, and preserves old histories and maintenance.
- [Firefox cleanup follows discovery ownership](./2026-09-09-firefox-cleanup-follows-discovery-ownership.md)
  — FF-073 derives browser ownership from debounce/checklists, pins removal to
  inspected container IDs, and retries sweep failures independently of vendor polling.
- [Search profiles follow container removal](./2026-09-09-search-profiles-follow-container-removal.md)
  — FF-090 removes implicit headless volumes, cleans older anonymous profiles
  on release, and preserves explicit cookie and operator-login storage.
- [Postponed score absence is not play regression](./2026-09-08-postponed-score-absence-is-not-play-regression.md)
  — FF-075 excludes only an unchanged empty PST scoreboard from score-clear
  warnings while retaining event-history, clock, and other regression guards.
- [Vision failures retain stage and timeout kind](./2026-09-08-vision-failures-retain-stage-and-timeout-kind.md)
  — FF-087 preserves bounded exhausted-failure evidence for representatives
  and exact followers, and separates local LLM admission from request timing.
- [Event updates use a coordinated quiet-window cutover](./2026-09-08-event-update-uses-coordinated-cutover.md)
  — FF-085 deploys one wire subject without a dual listener, retains Temporal
  history compatibility, and requires browser-bundle refresh plus REST recovery.
- [Event updates own the asynchronous event projection](./2026-09-04-event-updates-own-async-projection.md)
  — FF-085 replaces the video-specific dirty signal with an event-level
  invalidation and publishes durable downstream completion without routing it
  through fixture monitoring.
- [Accepted variants form direct lineage, not perceptual clusters](./2026-08-31-accepted-variants-form-direct-lineage.md)
  — FF-083 retains every accepted MD5, separates immutable observation from
  movable root credit, and defers losing-byte reclamation to FF-079 without
  treating dHash connectivity as identity.
- [Video cadence is independent quality evidence](./2026-08-31-video-cadence-is-independent-quality-evidence.md)
  — FF-082 persists nullable frame rate for new assets, names spatial bitrate
  density accurately, and keeps cadence separate until FF-081 has reviewed
  pair labels.
- [Exact variants follow the live canonical asset](./2026-08-31-exact-variants-follow-live-canonical-asset.md)
  — FF-080 preserves retired MD5s as aliases of their live supersession root,
  rejects corrupt cycles during recovery, and keeps exact recurrence on the
  atomic placement path.
- [Provider shadow evidence refines trust signatures](./2026-08-31-provider-shadow-evidence-refines-trust-signatures.md)
  — FF-075 makes clocks phase-aware, carries supported corrections through
  debounce, recognizes narrow scorer replacements, and preserves typed fetch
  failure evidence.
- [Retention separates public, media, and audit lifecycles](./2026-08-30-retention-separates-public-media-and-audit-lifecycles.md)
  — FF-079 bounds the public read model and Garage storage by completed UTC
  kickoff dates while preserving SQL history and retry-safe reclamation facts.
- [Popularity prunes public singleton clips asymmetrically](./2026-08-30-popularity-prunes-public-singletons.md)
  — FF-078 treats timestamp verification as stronger evidence: a verified
  popularity threshold affects every tier, while an unverified threshold
  affects only unverified clips.
- [Backend owns fixture presentation](./2026-08-30-backend-owns-fixture-presentation.md)
  — FF-077 gives REST and NATS one status/clock projection, replaces
  `fixture.clock` with `fixture.status`, and leaves presentation-state
  boundaries on targeted snapshot invalidation.
- [Provider fixture responses require a contract and shadow trust assessment](./2026-08-29-provider-fixtures-require-contract-and-shadow-trust.md)
  — FF-075 rejects malformed/incomplete fixture payloads and records
  non-enforcing semantic trust verdicts before durable circuit enforcement.
- [Fixture writers own columns and observation order](./2026-08-28-fixture-writers-own-columns.md) — FF-040 replaces generic full-row upserts with state-guarded, monotonic provider writes and narrow lifecycle transitions.
- [Relational identity is one key](./2026-08-28-relational-identity-is-one-key.md) — FF-071 replaces independent existence checks with correlated aggregate keys plus durable value/state bounds.
- [Ordered migrations own durable schema evolution](./2026-08-28-ordered-migrations-own-durable-schema-evolution.md) — FF-013 replaces manual hash restamps with an explicit transactional migration command and read-only application gate.
- [Required transition audit commits with state](./2026-08-28-required-transition-audit-commits-with-state.md) — FF-070 replaces the best-effort Composer with repository-owned state-plus-audit transactions.
- [Accepted candidates commit as one placement](./2026-08-28-accepted-candidates-commit-as-one-placement.md) — FF-011/FF-048/FF-066 make attribution, popularity, asset/share mutation, supersession, derived rank, and invalidation one retry-safe contract.
- [Tiered perceptual dedup requires local or sustained evidence](./2026-08-28-tiered-perceptual-dedup-requires-local-or-sustained-evidence.md) — production-v2 boundaries select replay-safe 12/30/3 or 16/50/5 matching while retaining the three-second hash-admission floor.
- [Exact-byte followers inherit the representative terminal result](./2026-08-26-exact-followers-inherit-representative-outcome.md) — FF-065 preserves one validation path per MD5 but records followers as duplicates only after an asset wins.
- [Download failures retain bounded stage and class](./2026-08-25-download-failures-retain-bounded-stage-and-class.md) — FF-060 carries retryable download failure evidence through Temporal and persists it without raw errors or a schema migration.
- [Found Footy uses Control's model request contract](./2026-08-25-control-model-request-contract.md) — vision sends public `reasoning_effort: none`, removes backend-private template controls, and inherits model-owned sampling defaults.
- [Terminal observation grace bounds fixture completion](./2026-08-25-terminal-observation-grace-bounds-completion.md) — FF-063 replaces permanent score-parity completion gating with one hour of terminal observation plus settled event/downstream gates.
- [Found Footy uses Control's canonical Joi gateway](./2026-08-25-control-joi-is-production-inference-route.md) — production moves from the legacy `joi.luv` identity to `control-joi.luv` without changing its pinned model, concurrency, or application release.
- [Removed event reappearance starts a new generation](./2026-08-24-removed-event-reappearance-starts-new-generation.md) — FF-062 keeps VAR tombstones immutable while allowing returned provider evidence through a fresh debounce and downstream lifecycle.
- [Twitter search attempts require usable observations](./2026-08-20-twitter-search-attempts-require-usable-observations.md) — FF-061 classifies browser results, separates usable searches from bounded outage probes, and persists secret-free response evidence.
- [Raw Firefox owns operator login](./2026-08-19-raw-firefox-owns-operator-login.md) — FF-059 separates raw-Firefox credential minting and read-only profile capture from Playwright search.
- [Twitter maintenance uses the static fallback](./2026-08-19-twitter-maintenance-uses-static-fallback.md) — FF-058 adds a fixture-independent forced-auth, cookie-sync, and live-search DOM canary without warming the dynamic event fleet.
- [Historical candidate repair reuses EventWorkflow](./2026-08-19-historical-candidate-repair-reuses-event-workflow.md) — exact terminal selectors become auditable pending work under a new deterministic checklist; the normal pipeline reprocesses them without a fresh search.
- [Winner state is derived from canonical scores](./2026-08-19-winner-state-is-derived-from-canonical-scores.md) — FF-055 derives played results from match or shootout scores and clears tied leaders; FF-063 later moved `PEN` decision state from a completion gate to audit evidence.
- [Thin entry points and in-package ownership splits](./2026-08-18-thin-entrypoints-and-in-package-ownership-splits.md) — FF-045 moves worker composition out of `cmd`, splits large files without changing package or Temporal identity, and deletes caller-proven residue.
- [Dense frame hashing uses a versioned bounded working image](./2026-08-17-dense-hashing-uses-versioned-bounded-working-image.md) — FF-041/FF-005 preserve dHash while bounding 4K work, rejecting structurally short sequences, and preventing cross-version comparisons.
- [Live evidence sets landscape aspect admission to 1.73–1.82](./2026-08-17-live-evidence-sets-landscape-aspect-admission.md) — FF-053 admits legitimate 1.739 Elche clips without widening into the known 1.60–1.72 letterbox band.
- [Candidate terminal state is a workflow invariant](./2026-08-17-candidate-terminal-state-is-a-workflow-invariant.md) — FF-034 couples complete evidence to an idempotent terminal UPSERT and blocks parent success until it lands.
- [The read API does not connect to NATS](./2026-08-17-read-api-does-not-connect-to-nats.md) — FF-043 keeps event publication in workers and direct subscription in the BFF without coupling REST startup to the broker.
- [Configuration is binary-owned and fails before external work](./2026-08-17-configuration-is-binary-owned-and-fail-fast.md) — FF-035 typed profiles, semantic validation, and derived env/Compose contract.
- [Engineering gates use pinned tool versions](./2026-08-17-engineering-gates-use-pinned-tools.md) — FF-042 exact Go, golangci-lint, and Air versions plus commit/push check contracts.
- [Compose partitions the fixed ffmpeg host budget](./2026-08-17-compose-partitions-ffmpeg-host-budget.md) — FF-021 stack-wide CPU arithmetic and fixed production replica contract.
- [Stale EventWorkflow recovery requires Temporal progress proof](./2026-08-17-stale-event-recovery-requires-progress-proof.md) — FF-025 exact-run, two-snapshot termination and FF-007 re-drive contract.
- [Exact-byte ownership precedes dense video hashing](./2026-08-17-exact-md5-ownership-precedes-dense-hashing.md) — FF-022 single-claim hashing, claimant failover, and replay-compatible child retirement.
- [CDN download denial is transient](./2026-08-17-cdn-download-denial-is-transient.md) — FF-029 separates retryable variant-fetch 403 from terminal metadata 403.
- [Video redirect cache stays inside the presigned URL lifetime](./2026-08-17-video-redirect-cache-stays-inside-presign.md) — FF-028 derives safe redirect caching from the live S3 TTL.
- [Event sequences match stored identity instead of provider array position](./2026-08-17-event-sequences-match-stored-identity.md) — FF-027 brace, reorder, and removed-tombstone identity contract.
- [Browser death restarts the complete container unit](./2026-08-17-browser-death-restarts-container-unit.md) — FF-017 critical-child health, process exit, and Docker restart ownership.
- [Failed EventWorkflow executions resume durable progress](./2026-08-17-failed-event-workflows-resume-durable-progress.md) — FF-007 Workflow ID reuse, checkpoint, and recovery boundary.
- [Promotion retries complete ranking and staging cleanup](./2026-08-16-promotion-retries-complete-durable-tail.md) — FF-006/FF-023 durable-tail and dirty-signal contract.
- [Twitter client construction is independent of browser readiness](./2026-08-16-twitter-client-construction-is-readiness-independent.md) — FF-016 recovery from worker/Twitter startup races.
- [Event-browser names follow workspace order while labels authorize lifecycle](./2026-08-16-event-browser-names-follow-workspace-order.md) — FF-020 naming and release-selection correction to FF-001.
- [Exhausted video activities return terminal candidate results](./2026-08-16-video-failures-are-terminal-results.md) — FF-002 typed failure, cleanup, and Temporal replay contract.
- [Production releases use one immutable identity from a clean checkout](./2026-08-16-immutable-production-release-identity.md) — FF-019 release provenance and verification contract.
- [Score evidence gates goal removal and played-fixture completion](./2026-08-16-score-backed-goal-removal.md) — FF-014's goal-removal guard remains; FF-063 supersedes its permanent completion-parity boundary.

## New-decision format

Create one file per decision: `YYYY-MM-DD-short-slug.md`. Use one H1 and these
sections when they add value: context, decision, consequences, and superseded
contract. Link the new file at the top of this README. If it changes an old
decision, link both directions; never edit the old rationale into saying
something it did not say.

A decision records a material, landed architectural or behavioral choice. An
idea stays in a proposal. An unresolved defect stays in `todo.md`. Update the
relevant as-built ledger in the same change.
