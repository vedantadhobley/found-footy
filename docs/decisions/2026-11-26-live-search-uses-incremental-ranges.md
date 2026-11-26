# Live API search uses incremental ranges and one final catch-up

**Date:** November 26, 2026. **Status:** deployed as `18ff63a3`, enabled for new
natural events; code default off. The
[rollout](../operations/twitter-live-rollout-2026-11-26.md) records the scoped
source, unchanged schema and first natural clip. Tracked under
[FF-114](../todo.md#ff-114--redesign-live-media-acquisition-processing-reuse-and-visibility).

## Decision

New natural-event operations may use a separate version-two Twitter acquisition
protocol. Existing scans, operator replays and missing-purpose operations retain
their recorded version-one behavior. This changes acquisition, not candidate
validation, support, selection or public updates.

The selected initial policy is:

- Search immediately from the original event floor.
- Schedule recent-range opportunities every minute through minute fifteen.
- Include one minute of overlap: ordinary queries cover two minutes.
- Freeze inclusive lower/exclusive upper Unix-second bounds for every cursor chain.
- At minute eighteen, make one logical catch-up over the original floor through
  that time. It can require multiple page requests; it is not one billable call.
- Stop new requests by minute twenty. Previously owned candidates still drain.
- Keep a cumulative 165-request safety ceiling and fifteen unavailable outcomes.
  These are not dollar ceilings. Preserve shared account admission and cooldown.
- Ordinary windows retain the ten-page ceiling. Catch-up can use remaining
  cumulative requests rather than truncate at ten pages, because retained busy
  events exceed two hundred distinct posts. It gets no additional allowance.

Each new candidate starts the existing pipeline immediately after receipt.
An existing good clip never stops discovery. Known tweet IDs suppress repeat
processing, not enumeration of a requested range. Three-known and ordered-old
shortcuts remain version-one behavior only.

## Recovery and ownership

Use the existing EventWorkflow, activities, account gate and downstream JSONB.
The database pins natural/operator purpose and an explicit enabled or disabled
policy before paid work. A replacement owner retains that policy, exact queries,
cursors, receipts, spent requests and deadline. Old rows do not acquire purpose
or upgrade merely because configuration changes.

Retain cursor-history digests rather than all raw cursors, bound v2 tweet text
to 1 KiB without dropping candidates, and reject state above 1.5 MiB encoded.
These guards keep a busy final catch-up below Temporal payload limits; v1's
retained wire shape does not change.

New heads take priority at acknowledged page boundaries. Interrupted ranges keep
their cursor and local cooldown; missed unstarted opportunities are explicit,
not replayed in a burst. Reserve future head opportunities before spending the
remaining budget on continuation work. Saved paid receipts are processed before
expiry and need no repeat HTTP request.

Acquisition completeness is separate from `assets_surfaced`. Retain explicit
enumerated, missed, capped, invalid and unresolved window outcomes. Provider
exhaustion means the cursor chain ended, not that every matching post exists in
the response. The final catch-up does not erase prior evidence gaps.

## Evidence and tradeoffs

The [retained-data review](../operations/twitter-acquisition-cost-2026-11-25.md)
establishes paid repeated results, unordered pages and occasional much older
first discoveries. It does not reconstruct differently filtered provider
responses or prove that every late first observation was indexing latency.
The final catch-up replaces the earlier proposal's recent-only late check so
older late-indexed posts receive another opportunity.

Wide overlap is not automatically cheaper: current known-ID stops already save
work in some events. Synthetic comparisons support choosing narrow ranges, not
claiming measured invoice savings. Successful requests have a minimum charge;
returned tweets, including repeats, dominate busy-event cost. Record raw returned
counts, owned candidate counts and window outcomes separately.

The [near-live comparison](../operations/twitter-acquisition-cost-2026-11-25.md#terminal-result)
did not qualify strict known-control recall. Its two omitted posts also returned
no data through a later direct lookup; deletion or changing availability remains
possible, not proven. The user chose implementation from the existing evidence,
not more paired paid traffic as a prerequisite. No exhaustive-recall or savings
percentage is promised. Production release and enablement require separate
approval and live operational observation.

## Scope limits

No new database table, service, workflow type, task queue, frontend field or NATS
subject. Historical backfill, query terms, OCR reuse, Control integration and
clip-quality policy remain separate. The source protocol itself needs no SQL
migration; unrelated pending branch migrations still constrain any release image.
