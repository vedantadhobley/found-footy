# Discovery source selection and Firefox ownership

**Proposed December 22, 2026.** [FF-109](../../todo.md#ff-109--restore-broad-video-discovery-after-x-search-suspension).
[Slice 1](../../decisions/2026-12-22-discovery-route.md) and
[slice 2](../../decisions/2026-12-22-browser-search-ownership.md) implemented
locally, along with the [account stop and session writer safeguards](../../decisions/2026-12-22-browser-account-stop.md).
No source switch, live account test or deployment. Firefox remains
off for new production work. Browser access requires separate authorization;
a successful manual login does not establish it.

Keep a disposable browser per event that needs one. Share the candidate
pipeline, **not the acquisition algorithm**. Make the search operation own
the browser instead of tying its lifetime to every video in the event.

## Preserve the two search contracts

| Concern | Retained Firefox event search | Paid API live search |
|---|---|---|
| Query | Existing player/team terms, `filter:videos`, Latest. No time operators. | Existing native-video query and bounded API ranges. |
| Time | One local lower bound: stored event first observation minus the lookback (default 3 minutes). No server-side upper bound. | Frozen per-window lower and upper bounds; preserve the pinned policy. |
| Completion | Default 15 usable scans; 60 seconds **after** a scan before the next one. Separate unavailable budget. | Scheduled offsets from operation start, currently 0, 1, 2, 4, 6, 9, 12, 16, 20 minutes. Preserve prior policies and page receipts. |
| Traversal | Rendered posts, local timestamps and conditional known-video stop. | Ordered request state, cursors, caps, receipts, deadline and final-window rules. |

For example, a 20:00 first observation fixes the Firefox cutoff at 19:57.
A scan at 20:08 still uses 19:57, not 20:05 or the last scan time. That
timestamp is never appended to the search string. A post exactly at the
cutoff is eligible. Promoted or undated posts cannot establish the cutoff.
An older organic post can stop the scan even without video. This is a
heuristic, not proof of exhaustive chronological coverage.

Keep [FF-091](../../decisions/2026-09-10-search-window-follows-first-observation.md):
exclude already owned IDs immediately, but stop on three consecutive, distinct
known video IDs only after a rendered scan reaches the floor. An eligible
seen-stop preserves permission; incomplete, capped, empty and unavailable
scans revoke it. Preserve partial candidates without crediting a usable scan.
A replacement run resets permission, not the cutoff or known IDs. Replaying
the same Temporal history reproduces its recorded decisions.

Do not port API time syntax, native-only filtering, cursor logic, paid request
limits, minute-2/6 cutoffs or scheduled catch-up to Firefox. Do not change
`internal/domain/discovery/query_builder.go`, `internal/contract/twittersearch/window.go`
or `internal/twitter/search{,_scroll}.go` to unify these paths. The
[API cadence](./twitter-live-cadence.md) remains an API concern.
Browser and ESPN currently share `MaxAttempts` and `AttemptSpacing` in
`internal/workflow/event{,_espn}.go`. Leave both values alone; changing them
to tune Firefox would also change ESPN. Keep anonymous downloads, exact
identity, OCR, dHash, support, placement and public updates unchanged.

## Slice 1 — select and pin a route

Use one typed worker setting, `TWITTER_DISCOVERY_SOURCE=disabled|api|firefox`.
This is an X source choice, not the ESPN switch, API vendor, account permission
or Docker cleanup capability. No automatic fallback. During compatibility
rollout, unset means legacy configuration; an explicit choice must never
silently fall back. Retire implicit browser selection after all installations
are explicit. Reject unknown or contradictory settings at startup.

| New work | X behavior | Other work |
|---|---|---|
| Disabled | No X calls, provisioning, static fallback or maintenance | Enabled ESPN continues; restore and drain existing candidates. |
| API | Existing API producer only; no browser side effects | ESPN independent. |
| Firefox | Dedicated event target only, subject to permission and account health | ESPN independent even if the browser is unavailable. |
| Candidate-only replay | Neither acquisition source; never create a browser | Process only prepared candidates. |

1. **Configuration.** In `internal/config/{config,discovery,validation}.go`
   and `.env.example`, separate the choice from `FIREFOXFLEET_ENABLED`
   (Docker capability). Require that capability for Firefox. Keep API-only
   settings scoped to the API. In explicit mode, treat the old API enable
   switch as a compatibility assertion if supplied, never as a second selector.
   For example, `disabled` plus an enabled API must fail validation, while
   `disabled` plus fleet capability is valid for draining old containers.
   Old histories may still need their clients.
2. **Composition.** In `internal/app/worker/{twitter_api,worker,football_feed,football_legacy}.go`
   use one resolved choice for new work, including pre-confirmation warm-up
   and maintenance schedule creation. Gate already-scheduled maintenance in
   `internal/activity/twittermaintenance/activities.go` too. Keep release and
   reaping registered during drain. A source change is not an emergency stop
   for already recorded work.
3. **Durability.** Use a versioned `metadata.twitter_route` on the existing
   discovery checklist, keyed by event, workflow type and workflow ID. No new
   table. Mark newly enrolled operations at insert, never on conflict:
   `internal/infra/pg/{football_source_reconcile_mutation,event_repo_tracking,event_replay,candidate_replay}.go`.
   Absence means legacy, not disabled. A new unbound record has a version
   but no mode. Bind once under the pending row lock at first recovery,
   before query selection, window initialization or candidate restoration.
   Store the mode and, for API, the selected provider. Bind the live-policy
   decision in the same transaction; do not let a replacement run choose
   a new provider or turn an API policy into a browser request. Reuse
   `twitter_live_state.go` and `twitter_api_state.go` locking and validation.
   Preserve unrelated metadata, especially ESPN progress and OCR reuse.
4. **Workflow.** Add the route type in `internal/contract/discovery`; thread
   it through `internal/activity/discovery/{activities,candidates}.go` and
   `internal/workflow/event.go`. Version the new commands before the first
   changed activity input. Preserve the old path for recorded histories.
   On the new path, resolve recovery before doing X-only alias/query work.
   Skip that work when disabled; an empty query must not skip recovery.
   Keep the independent ESPN producer, and finish intake exactly once even
   with no producers. Do not report an intentional skip as an X outage.
5. **Operator work.** Preserve [prepared replay authorization](../../decisions/2026-11-23-replays-pin-search-source.md)
   in `internal/infra/pg/event_replay_source.go`. A prepared and matching
   API override is not an implicit provider switch. Reject a conflicting
   pin, missing authorization or a blocked request; never substitute another
   source. Both retry-only paths suppress discovery, regardless of counters.
   In `cmd/found-footy-ops/main.go` stop deciding from the fleet flag alone.
   Immediately exclude candidate-only and non-browser work. Move the remaining
   provisioning out of the CLI when slice 2 owns acquisition; do not drop
   required legacy dependencies while old operations can still resume.

**Compatibility gate.** A stored v1 or v2 API state or a non-null live policy
proves API ownership. A null live policy only means “not v2”; zero attempts,
the fixed floor or a natural-live purpose do not establish the route. Do not
guess the source of an ambiguous legacy replacement. Drain or explicitly
resolve such operations before changing configuration. An invalid or
contradictory pin must not cause new acquisition. A permission stop overrides
dispatch even when a route was pinned; it never changes that pin.

## Slice 2 — shorten browser ownership safely

One natural event has one logical search owner. Its existing workflow ID is
stable across replacement executions; an operator replay has a different ID
even for the same event. A Docker container ID identifies one physical instance.
Neither a bare event ID nor a reusable name is sufficient for delayed teardown.

1. **Warm-up is optional.** In `internal/workflow/football_feed_effects.go`
   and `internal/infra/pg/football_source_reconcile_state.go`, preserve
   concurrent work during the confirmation minute. A warm-up is provisional
   for the expected natural operation, not a route decision or a search.
   Withdraw it on removal, loss of eligibility or a non-browser binding.
   Do not repeat a successful warm-up on every feed update. The legacy
   `active_poll.go` path must retain recorded command ordering.
2. **Search owns the handoff.** In `internal/workflow/event.go`, isolate the
   existing browser producer without rewriting its scan loop. Before a
   permitted browser operation with remaining work, verify its target; do
   not assume warm-up succeeded. An absent instance is a bounded local
   lifecycle failure, not a successful empty observation. Never replace a
   browser to work around an account or provider refusal. Skip acquisition
   for exhausted, processing-only, canceled or suppressed work.
3. **One target.** In `internal/activity/fleet/activities.go` and
   `internal/infra/firefoxfleet/{fleet,cleanup}.go`, carry the operation
   identity through provisioning, inspection, release and reaping. Check
   scope, event, operation, session mount and immutable container ID; refuse
   adoption across operations. In `internal/activity/discovery/activities.go`
   and `internal/infra/twitter/client.go`, keep pre-dispatch checks and
   remove the second POST to the static service on ambiguous transport
   failure for new fleet work. The first POST might have executed.
4. **End demand, then release.** Persist a monotonic browser-search-ended
   marker beside the route once the producer has durably settled its last
   candidates and progress. Only then request release, independently of
   `event_espn.go` and `event_pipeline_intake.go` draining. Do not close the
   discovery checklist or change the public phase early. A retriable run
   failure is not a finished search. Replacement runs reuse remaining work;
   after the end marker they only drain. Old histories retain the current
   finalizer; new ones must not release twice.
5. **Cleanup races.** Coordinate late provision with cancellation: check
   demand before and after creation, and dispose only of the matching
   instance if demand ended. On permanent cancellation/removal use bounded
   cleanup even if the parent is canceled. Do not let a stale run clear a
   successor's demand. In `internal/infra/pg/event_repo.go` project live
   ownership by operation for new records, keeping conservative legacy
   ownership for unmarked records. Recheck before removal. Pending OCR or
   upload alone must not protect an abandoned browser. Keep the existing
   age guard, fail-closed reads, immutable-ID removal and periodic sweep.

This narrows [FF-073 ownership](../../decisions/2026-09-09-firefox-cleanup-follows-discovery-ownership.md).
Record the changed contract at implementation. No new scheduler, warm pool,
shared tabs, schema migration or public endpoint is proposed.

## Acceptance and rollout

- **Baseline:** preserve `search_fixed_window_test.go`, `search_interrupted_test.go`,
  `event_search_window_test.go`, `event_twitter_native_video_test.go`,
  `event_twitter_live_test.go` and `discovery_window_test.go`. Assert no
  API date syntax in a browser request, fixed cutoff across retries,
  shortcut revocation, and unchanged API and ESPN schedules.
- **Slice 1:** test each mode with ESPN on/off; no side effects from disabled
  search, scheduled maintenance or either candidate-only path. Test concurrent
  first binding, config changes before any request and during recovery,
  conflicting metadata, prepared override mismatch and old histories. Run
  real Postgres tests and Temporal replay. The retained history prefixes do
  not cover completion; test complete command sequences separately.
- **Slice 2:** simulate cancellation during create, missed warm-up, late release
  after replay, lost response, multiple workers, source refusal, slow OCR,
  release failure followed by reaping, and recovery before/after search end.
  Verify zero cross-session retries, no early completion and no stale deletion.
  Use disposable resources and synthetic inputs, not live account traffic.
- **Release:** first ship compatible readers and cleanup to all workers
  with the selector unset. New rows carry an inert version marker; explicit
  binding starts only after enabling the selector. Keep the current provider
  during that transition. Test disabled mode independently. Do not roll back
  to a reader that ignores active pins. A browser rollout remains separate:
  require permission, an account-wide stop across both environments and
  maintenance, session-writer ownership, capacity and image compatibility
  checks, and explicit production approval. No account or source switch is
  part of these two slices.
