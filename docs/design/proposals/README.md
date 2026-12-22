# Design proposal archive

These documents record designs considered during the Go rebuild. They explain
rationale but do not own current status. Use the as-built ledgers under
[`docs/`](../..) for shipped behavior and [`todo.md`](../../todo.md) for active
work.

## Active proposals

- [Discovery source selection and Firefox ownership](./discovery-route-and-browser-ownership.md)
  — FF-109's two slices implemented locally, not deployed; preserve separate search semantics,
  pin routes across recovery and end browser ownership before video processing drains.
- [Configurable Twitter cadence](./twitter-live-cadence.md) — FF-114's
  comma-separated elapsed-minute schedule, frozen ranges, policy pinning,
  old-v2 compatibility and scoped activation; support deployed as `e2ff7779`,
  blank by default, with the explicit schedule activated for new natural events.
- [Live media discovery and reuse](./live-media-discovery.md) — FF-114's focused
  live-search cost, reusable OCR observations, source-support semantics and
  singleton-visibility design; historical backfill is deferred, with no runtime
  policy, migration or deployment approved.
- [Whole-application target review](./source-acquisition-refresh.md) — current
  November 24 review from football acquisition through public delivery, including
  discovery coverage/cost, validation, selection, storage and operations. It
  distinguishes deployed behavior, unshipped research and the accepted FF-113
  metadata/schedule slices; wider proposals authorize no production change.
- [ESPN primary provider](./espn-primary-provider.md) — `AUD-PROVIDER-ESPN`
  accepted and now deployed provider choice. The migration and
  [native runtime/cutover](./espn-native-runtime.md) documents preserve planning
  rationale, including the missed November 9 target; their historical local-only
  statements are not current rollout status. Use the
  [source-cutover ledger](../../operations/football-source-cutover.md) and focused
  as-built ledgers for deployed behavior and remaining validation. The
  [consumer-nullability proposal](./espn-consumer-nullability.md) preserves that
  coordinated contract design; the current wire shape is in the
  [API ledger](../../api.md).
- [Shared Twitter request admission](./twitter-shared-admission.md) — FF-038
  existing-pattern research, verified Temporal 1.24 Signal/receipt and Firefox
  seams, partial-scan defects, and proposed first-release policy;
  [implementation plan](./twitter-shared-admission-implementation.md) covers
  contracts, file changes, recovery and enforcement gates. Passive accounting
  is deployed as `62af131`; the browser admission controller is unimplemented.
  TwitterAPI.io's deployed PostgreSQL account gate supersedes this browser-only
  proposal for currently enabled API search, not for retained browser histories.

## Shipped rationale

- [API-native live Twitter collection](./twitter-live-windows.md) — FF-114's
  frozen ranges, bounded unfinished work and v1 compatibility; deployed to the
  workers as `18ff63a3`, enabled for new natural events. Savings and full-operation
  acceptance remain observations, not consequences of the design alone.
- [Reversible video selection](./reversible-video-selection.md) — FF-081 direct
  selected-substitute invariant, retained own validation, atomic reselection and
  versioned workflow integration shipped with direct-support popularity as
  `8c836e0` in the [September 13 rollout](../../history/direct-support-rollout-2026-09-13.md).
  Natural restoration acceptance and broader weighted-coverage/picture-quality
  research remain separate; the shipped graph does not settle those policies.
- [`provider-integrity-circuit-breaker.md`](./provider-integrity-circuit-breaker.md)
  — FF-075 wire checks, durable evidence, versioned collector and atomic guarded
  writes shipped in shadow as `abfea7a` in the
  [September 17 rollout](../../history/provider-shadow-rollout-2026-09-17.md).
  Shadow is advisory, not semantic enforcement; delayed-event search recovery
  and operator follow-ups remain unresolved. Native ESPN health is a separate
  deployed contract, not proof that the legacy collector passed enforcement gates.
- [Clock-field normalization](./clock-field-normalization.md) — FF-094 literal
  timing fields, bounded secondary arithmetic and frozen-clock policy;
  deployed within v3 on September 17, natural-event validation pending.
- [`terminal-observation-grace.md`](./terminal-observation-grace.md) — FF-063
  bounded terminal retirement while retaining event debounce and downstream
  settlement; deployed as `5c105af` on August 25. Natural coherent/incomplete
  terminal-fixture acceptance remains open.
- [`twitter-port.md`](./twitter-port.md) — Go Twitter service port.
- [`twitter-scaling.md`](./twitter-scaling.md) — per-event Firefox fleet; the
  post-ship environment correction is FF-001.
- [`twitter-search-query.md`](./twitter-search-query.md) — query-construction
  rationale; current strings live in code and later decisions.
- [`completion-contract.md`](./completion-contract.md) — fixture completion;
  FF-014 records the post-ship score-consistency defect.
- [`vision.md`](./vision.md) — clip validation design.
- [`nats-producer-rebuild.md`](./nats-producer-rebuild.md) — three-topic live
  feed; current wire contract is [`api.md`](../../api.md).
- [`test-corpus.md`](./test-corpus.md) — regression corpus design.

## Superseded topology

- [`monitor.md`](./monitor.md) — superseded single-monitor topology.
- [`discovery.md`](./discovery.md) — superseded standalone discovery topology.
- [`video-dedup/`](./video-dedup/) — superseded multi-workflow V-phase
  topology; some dedup rationale remains useful.

## Retired subsystem

- [`team-aliases.md`](./team-aliases.md) and
  [`alias-entity-resolution.md`](./alias-entity-resolution.md) describe the
  Wikipedia/Wikidata resolver removed on 2026-08-16.
