# Replays pin their explicit search source

**Date:** 2026-11-23
**Status:** implemented and tested locally; not deployed.
**Issues:** [FF-109](../todo.md#ff-109--restore-broad-video-discovery-after-x-search-suspension)
and [FF-111](../todo.md#ff-111--replay-retries-mistake-search-progress-for-operation-identity).

## Decision

Use the existing operator replay to opt one prepared operation into API search:
`replay-event --search-source=twitterapi`. The flag is optional; omission keeps
the historical worker-configured choice. It is legal only with `fresh-search`
or `recover`, not candidate-only `retry-transient`. No new source queue, service,
schedule, table, column or global allowlist is introduced.

Preparation stores the explicit choice in checklist metadata as
`replay_search_source`, beside immutable operation/mode/selector identity. It
returns the same optional field in the workflow input. Reusing an operation
cannot add, remove or change an explicit source. Historical rows without that
field remain compatible with an omitted flag.

Workflow input alone cannot authorize an override. New histories use
`ff-109-replay-search-source-v1` to request the prepared source during recovery.
The repository validates the exact pending discovery row's event/workflow ID,
operator kind, operation, mode and selector before returning a nonempty source.
The workflow requires its input and the recovered source to agree before
starting source or candidate work, including rejecting an omitted input paired
with a stored override. Old histories retain their recovery command/payload
shape and cannot gain a new override.

Global API admission may stay disabled. The worker retains its API client when
a private key is configured, as already required for recorded API recovery.
The CLI does not parse the provider key or contact the provider. It skips Firefox
provisioning for a prepared API replay. Ordinary events, ESPN discovery and the
normal download/hash/OCR/placement/publication pipeline stay unchanged.

## Retry identity versus runtime progress

FF-111 compared mutable `attempts_completed` with its initial value, incorrectly
rejecting the same replay operation after a successful scan. Identity checks
now compare immutable operation/mode/selector/source fields. Nonnegative runtime
progress is validated but never reset by planning or preparation retries.
Existing candidate outcomes, paid receipts, cumulative counters and sibling
source progress remain intact, including after checklist completion.

One metadata decoder is shared by idempotent preparation and source authorization.
It rejects malformed identity, unknown explicit sources, invalid suppression
metadata and negative progress instead of turning corruption into a default.

## Evidence and rollout boundary

Tests cover omitted-field wire compatibility, invalid CLI arguments before
dependencies, browser suppression, real-PG partial/completed retries, changed
source rejection, exact-row authorization, old recovery payloads and normal
verified/rejected candidate processing with global API admission off.

This implements the missing control from the
[release preparation](../operations/twitterapi-release-preparation-2026-11-23.md).
It does not execute a replay or authorize production migration, deployment,
configuration changes, model calls or billable API searches. The previous API
gate migration still needs approval before a compatible production release.
