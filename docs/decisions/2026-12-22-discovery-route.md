# Pin the X discovery route per operation

**December 22, 2026 · accepted in source, not deployed · [FF-109](../todo.md#ff-109--restore-broad-video-discovery-after-x-search-suspension).**

An unavailable API must not silently move searches to another vendor or
account. A Docker cleanup capability is not a request for browser discovery.
Temporal records configuration within a run, but a replacement execution
has a new history. It needs the same source even before the first request.

## Contract

- `TWITTER_DISCOVERY_SOURCE` selects the default for new operations:
  `disabled`, `api` or `firefox`. Unset retains legacy behavior. This is
  neither permission to automate an account nor an emergency stop. Never
  use a source change to reroute an existing operation.
- New checklists start with `twitter_route: {"version":1}`. Explicit recovery
  locks the exact pending checklist and binds mode, API vendor if applicable,
  and the existing live-policy decision together. Reuse these values after
  replacement. No schema migration, new queue or public interface.
- Honor proven API state and the [prepared operator contract](./2026-11-23-replays-pin-search-source.md).
  Only a matching explicit paid replay can override the normal default.
  Candidate-only work starts neither source. Missing enrollment, a null live
  policy, a search floor or zero attempts alone cannot establish ownership
  of a legacy operation. Reject ambiguous replacements and conflicting evidence.
- Disabled X leaves ESPN and durable candidate recovery intact. Explicit
  Firefox requires a verified event browser; a transport failure cannot
  authorize a second POST through a shared session. Keep local time filtering
  and the existing seen-stop rule. API ranges and offsets stay API-only.

## Rollout

Upgrade all readers with the selector unset before activating any explicit
choice. The enrollment marker alone does not select a route. Drain or resolve
ambiguous pre-cutover work first. Keep dependencies for bound work; do not
remove the selector or roll back to workers that ignore outstanding pins.
Align worker and replay configuration. Browser ownership, account-wide stops
and authorization remain [separate release gates](../design/proposals/discovery-route-and-browser-ownership.md).
