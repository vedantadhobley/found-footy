# Search recovery requires a usable feed

**State:** implemented locally; not deployed. The upstream outage remains open
in [the issue register](../todo.md#aud-twitter-search-outage--unusable-search-exhausts-every-event-independently).

## Evidence

On November 21 authentication verification succeeded before failed maintenance
searches. A later read-only profile control returned a concrete user, while
search returned empty HTTP 404s or HTTP 200 with a GraphQL error. Treating login
or HTTP success as search recovery would create false operational evidence.

## Decision

Keep process-local search availability evidence separate from authentication.
Emit one `twitter.search_unavailable` audit for a known unavailable search and
one `twitter.search_recovered` only when a later final classified feed is usable.
Unknown/legacy states prove neither. Partial rendering followed by an upstream
failure remains unavailable. Auth verification cannot clear a search outage.

Record only bounded classifications, valid status and observation/outage times.
Do not log queries, request headers, credentials, cursors or response bodies.
Keep the emitter outside the existing service lock. A failed browser remains
terminal regardless of a late search completion.

Recognise both observed GraphQL operation families and the retained adaptive
search routes by exact reviewed HTTPS origin/path. Do not classify arbitrary
URLs by substring. Continue preserving quota evidence and interrupted candidates.

## Boundaries

This adds no protocol rewrite, forced feature switch, alternate account,
schema, public API/NATS contract, shared queue or changed discovery budget.
No tested request variant has restored upstream search. Shared outage admission
and replay policy remain separate work; a local audit is not their authority.

Tests cover endpoint matching, quota/failure retention, final handler outcomes,
concurrent deduplication, auth-only recovery, unknown states and browser failure.
