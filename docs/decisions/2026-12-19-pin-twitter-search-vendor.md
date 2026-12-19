# Pin the X search vendor per live operation

**Implemented, not enabled in production.** On December 19 the TwitterAPI.io
search, lookup and account endpoints returned HTTP 410. The first 80 affected
natural operations each spent one request and returned no Twitter results.
ESPN still supplied ten clips. This is a search outage, not the preceding
[media resolution failure](./2026-12-19-twitter-native-renditions.md).

Keep the event pipeline and ESPN producer independent of the X search vendor.
Select a single vendor for each new natural live operation. The existing
policy pin precedes any request. Missing vendor in historical JSON always
means TwitterAPI.io, never the worker's current default. V1 and operator
searches retain their original meaning; no automatic substitution, fan-out,
browser fallback or historical replay.

- Keep request construction and page decoding vendor-specific. Share HTTP
  limits, error classification, page normalization, media validation, durable
  admission, receipts and downstream processing. A tweet is the same candidate
  regardless of who supplied it. Do not grant another support credit.
- Preserve the legacy account fingerprint and namespace new account scopes
  by vendor. Keep vendor credentials and pacing separate. Never resume a cursor
  with another provider or account. A missing pinned client is a configuration
  fault: preserve pending work for recovery, not an empty result. An actual
  HTTP 410 is terminal for the search; ESPN and owned candidates still drain.
- Only the measured TwitterAPI.io policy may narrow the final window. The
  initial SocialData policy keeps the same cadence but full catch-up. This can
  return more paid inventory. Compare actual recall and costs before tuning.
- Use the existing JSONB state and activity names. Old binaries may ignore a
  new provider field. Install compatible readers everywhere before selecting
  SocialData. Roll back selection only for fresh operations and retain clients
  while pinned work drains. Never revert to a pre-binding reader with pending
  SocialData policies, including policies with no paid request yet.

See [configuration and acceptance](../twitter-api.md#vendor-selection) and
[FF-109](../todo.md#ff-109--restore-broad-video-discovery-after-x-search-suspension).
