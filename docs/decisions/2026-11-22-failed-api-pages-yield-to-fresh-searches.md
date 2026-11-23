# Failed API pages yield to fresh searches

**Date:** 2026-11-22
**Status:** accepted; implemented and tested locally, not deployed.

## Problem

The default-off API producer retained a failed continuation across every retry
burst. A permanently bad continuation could therefore prevent fresh Latest
requests until the event exhausted its lifetime or request allowance. Earlier
owned candidates still processed. This was not a current-production defect.
Both evaluated vendors have returned upstream failures, so changing vendors
would not remove the producer's starvation risk.

## Decision

Keep pagination within the configured retry burst. At exhaustion, abandon the
incomplete scan: clear cursor, visited cursors, page count and burst count;
disable already-seen early stopping; wait the existing normal scan cadence.
The next permitted request starts at fresh Latest.

Never count the interrupted scan as a completed usable scan. Preserve the
fixed time floor, source deadline, cumulative request/unavailable counters,
owner/revision fences and already-owned candidates. No spent request is
refunded. A committed page receipt must replay and be acknowledged, not be
discarded by an unavailable-page transition.

One pure state transition supplies the same policy to normal activity failure,
same-owner uncertain-send recovery and replacement-run recovery. Temporal
still owns all waiting. No schema, configuration, frontend or workflow-type
change is needed for this fix.

This narrows the original
[durable API-page decision](./2026-11-22-twitter-search-uses-durable-api-pages.md)
without replacing its admission, candidate durability or finite-budget rules.

## Tradeoff and validation

A fresh scan may reread and bill earlier results. We accept this bounded cost
instead of adding a second durable continuation queue. The hard request and
unavailable allowances and deadline still stop the source.

Pure, activity, real disposable-PostgreSQL and workflow regressions cover fresh
posts after a failed continuation, retained ownership, committed receipts,
uncertain recovery, cancellation and finite exhaustion. Tests do not claim
provider reliability or natural media promotion. Live evaluation remains an
isolated, explicitly capped operation; no production enablement is implied.
