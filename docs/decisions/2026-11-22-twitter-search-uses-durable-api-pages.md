# Twitter search uses durable API pages

Date: 2026-11-22. Status: accepted; enabled for new production events on 2026-11-24.
Issue: [FF-109](../todo.md#ff-109--restore-broad-video-discovery-after-x-search-suspension).

## Context

The suspended X account cannot search. TwitterAPI.io returned native video
metadata and an explicit Latest page after an identical retry; intermittent
503s also affected cursor reads. Repeating a complete browser-style scan would
discard paid progress and multiply calls. Authentication and metadata do not
prove that discovered media is downloadable.

## Decision

Replace only the search boundary with explicit-Latest API pages, default off.
Retain the existing query, fixed first-observation boundary and complete
candidate processing pipeline. Do not add a public contract, a replacement
workflow, service, scheduler or source-specific validation bypass.

Use a shared PostgreSQL credential-scoped admission gate. Put admission waits,
retry delays and cadence waits in Temporal timers. Each page activity reserves
one request before calling the vendor. Store its sanitized receipt in existing
downstream metadata; launch and persist candidates before acknowledging the
receipt and advancing the cursor. Fence owners/revisions and retain cumulative
budgets, cursor and deadline through recovery. The later
[FF-110 decision](./2026-11-22-failed-api-pages-yield-to-fresh-searches.md)
narrows cursor retention to the bounded retry burst: exhaustion abandons an
incomplete scan so persistent continuation errors cannot starve fresh results.

Keep fifteen usable scans and the independent unavailable allowance for this
slice. Cap pages, fast retry bursts, total requests and source lifetime. A
provider failure is never an empty result. Do not silently change to a strict
fifteen-minute policy while also changing access and admission.

New API histories use a Temporal version branch and separate activity names.
Old browser histories and cleanup remain compatible. API mode creates no new
event browsers and skips browser maintenance; ESPN discovery remains independent.

## Consequences

Paid pages survive activity completion loss once their receipt commits. A
crash before commit may lose the response; no exactly-once billing claim is
made. The gate spaces admissions but does not provide fair FIFO scheduling or
coordinate separate databases/manual callers.

One additive table stores account admission time. Page state stays in existing
checklist JSON instead of adding another candidate store. Credentials and
signed MP4 locators stay out of durable inputs and logs. Native tweet identity
prevents repeated API results from adding support.

The [as-built ledger](../twitter-api.md) defines configuration, bounds, recovery
and acceptance. A subsequent bounded run passed ordinary media downloads and
Latest cursor recovery; natural promotion and sustained reliability remain
unproven. No purchase, provider contact, production
migration or deployment is authorized by this decision.

On November 23 the user approved TwitterAPI.io for the first controlled trial
and local review/commit. This does not select it as a proven reliability winner
or authorize production writes. The
[release preparation](../operations/twitterapi-release-preparation-2026-11-23.md)
requires a narrow event selector before claiming one-event enablement; the
existing global switch is not that control.

On November 24 the separately approved source-pinned Bouanga trial completed
with public placement, fifteen usable scans, one recovered 503 and no pending
candidates. The user then explicitly approved new-event API enablement and a
worker-only reload. That configuration-only action completed at 16:29:11 UTC;
see the [enablement receipt](../operations/twitterapi-release-preparation-2026-11-23.md#production-api-enablement--november-24).
The code/template default remains off. No automatic provider fallback, purchase
or historical replay is authorized by enabling new-event discovery.
