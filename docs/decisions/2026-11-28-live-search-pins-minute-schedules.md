# Live search pins explicit elapsed-minute schedules

**Date:** November 28, 2026. **Status:** support deployed as `e2ff7779` in the
[November 29 rollout](../operations/twitter-cadence-support-rollout-2026-11-29.md),
then activated with `0,1,2,4,6,9,12,16,20` after separate approval. Running events
retain the fixed policy selected in the
[incremental-range decision](./2026-11-26-live-search-uses-incremental-ranges.md).
Tracked under [FF-114](../todo.md#ff-114--redesign-live-media-acquisition-processing-reuse-and-visibility).

## Decision

Allow new natural Twitter operations to pin an explicit sequence of elapsed
whole minutes through `TWITTERAPI_IO_LIVE_SEARCH_MINUTES`. Unset/empty keeps
the existing fixed policy. The candidate sequence is
`0,1,2,4,6,9,12,16,20`; whitespace around commas is accepted.

Zero means durable discovery activation after event confirmation, not kickoff,
match clock or physical goal time. Each interior offset owns a recent frozen
query whose lower bound is the previous scheduled upper bound minus one-minute
overlap, clamped to the original event floor. The last offset alone owns one
full-period catch-up. Do not append an implicit additional search.

The final offset is a start/boundary, not a completion deadline. Preserve the
existing two-minute grace: a minute-20 final query allows new paid requests
until minute 22. Already-owned responses/receipts settle, and candidate work
drains independently. The final upper publication bound remains minute 20.
Deadline/request/error caps can leave acquisition unresolved; there is no
guarantee that a busy final query finishes within its allowance.

Validate two through twenty strictly increasing offsets, starting at zero and
ending between fifteen and thirty minutes. Reject invalid syntax, overflow,
duplicates and reordering; never silently repair configuration. Keep retry
cooldown independent of search gaps, pinned at one minute for new schedules.

## Ownership and compatibility

Store typed offsets and retry cooldown in existing version-two checklist JSONB.
The current policy pinning and owner/revision fences remain authoritative.
Configuration edits and replacement executions cannot rewrite activation,
queries, cursors, receipts, spent budgets, explicit disabled policy or deadlines.
Old policies without offsets retain their exact seventeen-window interpretation.
Browser/v1/operator/missing-purpose routes do not upgrade.

Use value-based policy equality and owned slice copies. New scheduled policies
leave legacy geometry zero, so old readers that ignore unfamiliar JSON fields
fail validation instead of silently constructing the wrong cadence. This does
not make mixed-worker execution safe: deploy compatible readers to both workers
before enabling the setting, and retain those readers until scheduled work drains.

No new service, workflow, task queue, table, SQL migration, frontend contract
or Control change. Future cadence changes use the private environment plus a
separately approved worker reload, not another image build. Initial release and
configuration activation remain separately approved production actions.

## Rationale and limits

The user wants responsive early discovery, fewer repetitive later queries and
an easily edited schedule. Explicit offsets express that policy directly without
a formula or scheduling framework. Search opportunities are not paid calls;
each can paginate. The twenty-minute example also covers two more publication
minutes than the deployed final query at eighteen.

Keep overlap, query terms, ten-page ordinary cap, shared account pacing and
cumulative request/error ceilings unchanged. The final catch-up receives no
fresh budget. Preserve fresh-head priority, explicit missed/capped/invalid
ranges, receipt-before-expiry processing and asynchronous candidate intake.
Targeted gap repair and removing the final full-period query are separate work.

The [cohort evidence](../operations/twitter-window-value-2026-11-27.md#november-28-newer-cohort-and-cadence-comparison)
establishes useful overlap and late recovery, not lossless savings from the new
cadence. Observe returned volume, caps, time to first clip, later improvements
and final recovery before changing those other policies. The
[implementation plan](../design/proposals/twitter-live-cadence.md) records the
source seams, compatibility and release gates.
