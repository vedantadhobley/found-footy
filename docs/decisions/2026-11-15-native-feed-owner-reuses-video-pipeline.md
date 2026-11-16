# Native feed ownership reuses the video pipeline

**Date:** 2026-11-15. **Status:** accepted for the local opt-in implementation;
production migration and enablement remain separately approved.

## Decision

Use one Temporal owner per canonical fixture and source authority epoch. Admit
long-lived readers on a capped activity-only queue inside existing workers.
Persist source updates before compact advisory signals; recover missed hints
from a database-only safety timer. Keep exact confirmation deadlines independent
of asynchronous warming, discovery, cleanup and public invalidation.

Reuse existing event workflow identity, spawner, browser/media cleanup and NATS
subjects. Reload canonical discovery eligibility before each start. Recover
removed generations from their immutable historical authority even after the
reader or fixture stops. Do not add another cron, service, command hierarchy,
outbox or generation ledger.

Persist retry-not-before and access-refusal controls atomically with unavailable
source evidence. A worker crash must not forget a long source delay or restart
refused access. Worker heartbeats cannot renew source readiness. Fresh reader
claims obey the durable controls and reset unfinished incident credit.

## Consequences

The default-disabled runtime can execute the native positive path without
changing production ingestion or transferring fixture authority. Native name-only
actors work through the existing discovery contract, while incompatible native
clock targets remain unverified rather than being validated against a guessed
period. Browser warm-up no longer depends on a fabricated poll count.

Source fixture/result projection, semantic health, terminal completion and
onboarding are still release gates. Destructive permission remains false. The
[owner ledger](../orchestration/football-feed.md) records exact bounds, recovery
behavior, tests and the remaining cutover boundary.
