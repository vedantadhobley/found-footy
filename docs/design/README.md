# docs/design/ — design history and audit evidence

Target architecture, design proposals, and point-in-time audits from the Go
rebuild. This directory is not the active backlog; use
[`../todo.md`](../todo.md) for current issues and deferred work. For
**what's already built**, see the
as-built ledgers in [`../`](../) (start at [`../README.md`](../README.md),
the routing index + authority map). For the **legacy Python** system,
see [the frozen Python docs](https://github.com/vedantadhobley/found-footy/tree/bfcbc4247f6c95ab22e75027091b84310ec25438/archive/docs).

Historical `archive/` paths in these documents refer to the
[pre-removal source snapshot](https://github.com/vedantadhobley/found-footy/tree/bfcbc4247f6c95ab22e75027091b84310ec25438/archive)
at commit `bfcbc4247f6c95ab22e75027091b84310ec25438`, not the current working
tree. See the [Python working-tree retirement decision](../decisions/2026-10-21-retire-python-working-tree.md).

## Foundational history

- [`rebuild-plan.md`](./rebuild-plan.md) — original 12,000-line target design.
  It contains substantial superseded topology, naming, schema, deployment, and
  cutover material. Use it as historical intent, never as current behavior.
  Project instructions and the docs authority map now classify it as historical
  evidence rather than mandatory implementation authority.
- [`python-functional-spec/`](./python-functional-spec/) — behavioral spec
  of the retired Python system. Use it with `archive/` as parity evidence, not
  as the Go architecture.
- [`v-phase-orchestration.md`](./v-phase-orchestration.md) — rationale for the
  shipped `EventWorkflow`/`VideoWorkflow` shape. Current workflow behavior lives
  in the [`orchestration` ledger](../orchestration/).

## Point-in-time audits

The [Reddit access investigation](./audits/reddit-media-access-2026-11-22.md)
records direct feed refusal, approval requirements, third-party outage and one
successful Streamable metadata probe; no Reddit source is enabled.

[`audits/`](./audits/) contains the routed archive from the pre-rebuild analysis
through the 2026-08-15 cutover audit. Audits preserve evidence; they are not
backlogs. Surviving findings resolve through [`../todo.md`](../todo.md).
The [Raphinha/Cancelo media inventory](./audits/event-media-identity-inventory-2026-09-23.md)
records FF-102's event-scoped production evidence and early-reclamation boundary.
The [native ESPN acceptance review](./audits/espn-native-acceptance-2026-11-17.md)
records bounded reader/restart acceptance and retained-fixture mapping evidence,
not production enablement.
The [November 18 cutover review](./audits/espn-cutover-review-2026-11-18.md)
refreshes the retained inventory and rehearses the atomic operator against an
isolated fixture projection; it does not apply production mappings or select ESPN.
The [November 20 public metadata audit](./audits/espn-public-metadata-2026-11-20.md)
maps every existing public field to its source or derivation and separates
acquisition gaps, partial-refresh defects and optional source richness.
The [November 27 matchweek research](./audits/espn-matchweek-research-2026-11-27.md)
checks six domestic scoreboards, fixture-linked Core resources and localized
website/embedded JSON; no authoritative domestic matchweek source was found.

## Proposal disposition

The current [whole-application review](./proposals/source-acquisition-refresh.md)
maps deployed ESPN/Twitter API paths through processing, selection, storage,
retention and public delivery. It distinguishes confirmed gaps, performance
hypotheses and undecided policies. The accepted FF-113 metadata and
fixture-freshness slices are deployed; wider proposals authorize no runtime rollout.
The current focused [live-media design](./proposals/live-media-discovery.md)
records FF-114's paid acquisition, OCR demand/reuse and support/visibility review.
The [optional minute-schedule slice](./proposals/twitter-live-cadence.md) is
deployed as `e2ff7779` after separate approval; the explicit cadence is now
activated for new natural operations, with cost/coverage observation pending.
Wider design/measurement remains separate, and historical replay is deferred.

[`proposals/README.md`](./proposals/README.md) classifies every proposal as an
active design, shipped rationale, superseded topology, or a retired subsystem.

## Convention

A design doc describes intent. When the thing ships, truth moves to a focused
as-built ledger and the decision log. Keep historical rationale only while it
remains unique and clearly labeled. Move or delete a historical document only
after checking its unique content and inbound links.
