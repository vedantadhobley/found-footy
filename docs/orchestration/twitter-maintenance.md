# Twitter maintenance workflow

`TwitterMaintenanceWorkflow` is retained browser-mode maintenance. When
TwitterAPI.io discovery is enabled, it performs no authentication, cookie or
DOM work. In browser mode, the static service verifies the session every
six hours without keeping event browsers warm. The
[session-only default](../decisions/2026-12-23-session-only-maintenance.md)
shipped on both workers in `200cbadc`. API mode still skips verification.

## Trigger and ownership

- Temporal Schedule: `twitter-maintenance-scheduled`
- Default cron: `17 */6 * * *`
- Configuration: `WORKFLOWS_TWITTER_MAINTENANCE_CRON`
- Overlap: skip
- Browser-mode target: static `TWITTER_SERVICE_URL`; no fleet provision or release
- Activity attempts: one; the next schedule tick is the next automatic attempt

Worker startup creates the schedule idempotently only for browser discovery.
The [new selector](../decisions/2026-12-22-discovery-route.md) leaves existing
schedules intact. In explicit disabled or API mode, the activity returns
`Skipped=true` with `twitter_discovery_disabled` or `twitter_discovery_api`
before contacting the browser. With the selector omitted, legacy API mode
retains `twitterapi_enabled`. A skip is not authentication or DOM-health evidence.

An existing definition is not reconciled when configuration changes; FF-009
owns that shared schedule-control defect.

## Execution contract

The local [shared stop](../decisions/2026-12-22-browser-account-stop.md)
applies to both calls. A locked verification produces a non-retrying
canary failure before search. A refusal between calls blocks search at
the static service. Neither the next schedule tick nor login resets the stop.

In browser mode, the workflow calls `RunTwitterMaintenance`:

1. `twitter.Client.Verify` posts to `/auth/verify`. The service bypasses its
   60-second warm path, verifies the live session, and requires the current
   cookie snapshot to persist.
2. With the schedule's empty input, return `StopReason=session_verified`
   with no search result state. This is neither a skipped check nor
   evidence of a working search. Only a nonblank `Query` requests
   `twitter.Client.Search`, with a default local 24-hour maximum age.
3. For a search, the default thresholds require a rendered feed, at least
   three parsed tweets, three video results and valid X/Twitter status URLs.

Search results and classified search failures retain the bounded FF-061
state, network/DOM evidence, stop reason and article, tweet and video counts
in Temporal history. An empty or unavailable feed fails this diagnostic.
Verification, persistence and search failures do not retry immediately.

## Compatibility

The `ff-109-session-only-maintenance-v1` marker preserves the original
`football goal filter:videos` query for old histories. Existing scheduled
arguments stay empty. Upgrade all workers before relying on session-only
behavior: older activities do not recognize an empty query as a request
to stop after verification. No new activity, cron or storage is required.

This workflow preserves and diagnoses an existing session. It cannot mint new
credentials after full expiry. [FF-059](../todo.md#ff-059--vnc-recovery-uses-the-login-path-x-already-rejected)
owns the separate raw-Firefox operator recovery path.
