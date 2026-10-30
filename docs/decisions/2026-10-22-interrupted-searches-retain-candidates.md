# Interrupted searches retain their candidates

**Date:** 2026-10-22. **Status:** deployed October 30 as `4a45e2a8`.
**Issue:** FF-038. This is the first correctness slice of the
[shared-admission plan](../design/proposals/twitter-shared-admission.md), not
an admission controller or enforcement release.

## Context

The October passive accounting exposed a necessary boundary: finding a
candidate and completing a usable scan are independent outcomes. Previously,
the rendered-feed handler returned `rendered` even after a pagination error.
Simply correcting that classification would lose candidates because the
workflow skipped candidate dispatch on unavailable results. Browser navigation
also ignored context cancellation, so canceling an activity did not itself
close its page.

## Decision

- Keep the existing internal response shape and five `result_state` values.
  An HTTP-200 `upstream_error` response may carry candidates extracted before
  failure. It is not a successful usable observation.
- Retain timeline failure evidence across later successful responses. Stop
  further scrolling at loop boundaries after an observed failure; no routing
  hook, extra upstream request, new wait or page continuation is introduced.
- New EventWorkflow histories process partial candidates through the same
  durability path as complete scans, before checkpointing an unavailable probe
  or exhausting that budget. Failed observation persistence blocks progress;
  launched work still drains through terminal UPSERTs. The
  `ff-038-preserve-partial-search-candidates` version marker preserves the old
  unavailable branch for existing histories.
- Partial candidates remain subject to the applied fixed-window echo check.
  An empty unavailable response may omit that echo, but a candidate-bearing
  response cannot. Every unavailable scan revokes seen-stop eligibility.
- Cancellation closes only that navigation's page. Normal cleanup releases its
  cancellation watcher; concurrent pages and the browser context remain open.

Existing queries, fixed cutoff, healthy scrolling, search spacing, usable and
unavailable limits, retries, video processing, public REST/NATS, Compose and
schema remain unchanged. Failure evidence is bounded to the observed scan;
late events after its snapshot are not retrospectively inferred.

## Validation and release boundary

Offline handler tests cover candidates followed by failed pagination,
out-of-order responses and transport failures. Workflow tests cover partial
results and classified failure details, outage exhaustion, duplicate exclusion,
fixed-window eligibility, persistence failure and the legacy version branch.
Lifecycle tests cover canceled navigation/extraction and normal cleanup.
The opt-in real-Firefox fixture also passed in a capped, network-isolated
container using the existing immutable browser image: canceled navigation and
post-navigation evaluation both stop while a second page remains usable. No
cookies, production mounts or external requests are involved. The legacy
workflow test selects the old version branch; it is not a saved-history SDK
replay and should not be described as one.

The separate test-only admission model exercises finite reservations and
conservative recovery. It supplies no production limiter and does not settle
scarce-request fairness or prove live search coverage after deferral.

Release worker and browser changes together in an approved quiet window with
no active discovery histories. Old histories intentionally retain old partial
handling; replacing their browser mid-search is not a safe cutover. Production
rollout requires separate explicit approval. The approved
[October 30 rollout](../history/twitter-interruption-rollout-2026-10-30.md)
included no data repair, replay or quota enforcement. Natural-search validation
remains pending; startup acceptance is not proof of live interrupted-scan recovery.
