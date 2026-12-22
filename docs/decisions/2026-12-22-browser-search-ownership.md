# Release the operation's Firefox when browser search ends

**December 22, 2026 · accepted in source, not deployed · [FF-109](../todo.md#ff-109--restore-broad-video-discovery-after-x-search-suspension).**

The [source pin](./2026-12-22-discovery-route.md) tells us which producer owns
the work. It does not say whether that producer still needs a browser. An
event can have pending OCR or uploads after its last scan. A later replay of
the same event must not inherit a browser or a delayed release.

## Decision

- For explicit Firefox, use event UUID and discovery workflow ID as the
  logical owner. A replacement execution keeps that identity. A replay has a
  different one. Scope the Docker name and label to that operation, and check
  the immutable Docker ID, labels, network and session bind before dispatch
  and removal. No new owner uses the event-only network alias.
- The native feed can warm the predicted natural owner during qualification.
  Warm-up is optional. Check demand before and after provisioning; a late
  result after withdrawal can release only its matching instance. A canceled
  warm-up is not proof the confirmed search stopped needing the browser.
- The search producer acquires once if scans remain. It never changes browser
  in response to a provider refusal. Login redirects and recorded timeline
  401/403/429 responses stop this operation, including recovery after a saved
  refusal. This is not a shared account stop.
- Persist `metadata.browser_search_ended=true` only for the exact pending
  Firefox checklist and its last durable usable/unavailable counters. No
  later scan checkpoint can overwrite it. A failed run before that receipt
  remains recoverable; after it, skip acquisition and finish other work.
  Restore refusal or exhaustion from the last recorded outcome, not the
  replacement worker's budget. A later usable result clears an earlier
  transient outage. This receipt never closes the checklist or publishes
  completion.
- Request bounded release after the receipt. On cancellation use a bounded
  disconnected cleanup attempt; live demand still protects a successor.
  The [existing reaper](./2026-09-09-firefox-cleanup-follows-discovery-ownership.md)
  rechecks owned demand before deleting a sufficiently old instance. A lost
  response, release failure or late creation needs no new scheduler. Keep the
  conservative event-level lease for unmarked containers.

The database and Docker are not one atomic transaction. Keep reconciliation
and identity checks even though common-case release is immediate. Legacy
histories retain the old finalizer. No schema, public DTO or subject change.
The [rollout gates](../design/proposals/discovery-route-and-browser-ownership.md#acceptance-and-rollout)
still apply. No permission, source switch or live account test is implied.
