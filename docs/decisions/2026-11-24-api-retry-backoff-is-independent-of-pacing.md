# API retry backoff is independent of account pacing

**Date:** November 24, 2026. **State:** deployed worker-only in `de256d0d` at
18:04:24 UTC; [rollout and reader acceptance](../operations/twitterapi-paid-pacing-rollout-2026-11-24.md)
passed. Natural paid-throughput acceptance remains pending.

## Decision

Healthy API request admission and failure backoff are different controls.
`TWITTERAPI_IO_MIN_REQUEST_INTERVAL` controls shared account admission only.
Unavailable-page retries start at one second and double within the existing
bounded burst, capped by the pinned normal scan spacing. A successful receipt
remains an exact no-op for failure yielding. Exhausting the burst still abandons
only incomplete pagination and waits the normal cadence before fresh Latest.

This narrows the [failed-page decision](./2026-11-22-failed-api-pages-yield-to-fresh-searches.md).
It adds no setting, schema, workflow type, queue or browser behaviour. The
account gate still applies to every physical request, so trial accounts cannot
send earlier merely because their failure-backoff timer expires. Provider
Retry-After holds remain shared and cannot be shortened by a retry.

The provider documents one request per five seconds for never-topped-up accounts
and twenty requests per second after a credit purchase in its
[rate limits](https://twitterapi.io/qps-limits). Its
[error contract](https://docs.twitterapi.io/errors) identifies 429 as rate
limiting and 5xx as provider/upstream failure. The user completed a credit
purchase, and read-only account verification confirmed purchased credits.

The approved production target is 100 ms between shared admissions, roughly ten
requests/second across both workers, leaving headroom below twenty. Code and
example defaults remain six seconds for an unverified trial account. This is
not a promise of atomic network-dispatch spacing, fair FIFO scheduling or
improved upstream reliability. It does not change queries, per-event scan
cadence, page/request/unavailable budgets, deadlines or media validation.

## Recovery and release boundary

Existing source state retains its pinned request interval and counters; this
release does not rewrite live checklist JSON. A resumed operation with an old
six-second policy can temporarily hold the shared gate for that interval.
New operations use the new worker configuration. All failure paths use the
same pure yielding transition; recorded activity outcomes remain replayable.

The release is based on the deployed `942f2a21` tree and excludes the pending
stage-label change. Only workers and their approved private pacing override
are in rollout scope. API, Twitter/VNC, stateful services and public contracts
remain unchanged. No historical replay or purchase is authorized by this record.
