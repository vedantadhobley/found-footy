# Stop headless browser work across environments, not across providers

**December 22, 2026 · implemented locally, not deployed · [FF-109](../todo.md#ff-109--restore-broad-video-discovery-after-x-search-suspension).**

The account is shared. Its sessions are [environment-specific](./2026-12-19-isolate-dev-browser-sessions.md).
Stopping one [discovery operation](./2026-12-22-browser-search-ownership.md)
cannot protect the account from other events or the maintenance schedule.

## Decision

Use one credential-free external Docker volume on the shared daemon for
headless admission. Every headless process requires the same existing,
writable, regular permit file. Missing, empty, unreadable or malformed means
stopped. Nothing in the application creates or restores permission. A new
login, restart, timer, successful page or environment change cannot clear it.

- Starting Firefox does not request account verification. Check permission
  before session use, again before navigation, and at pagination boundaries.
  Each browser serializes verification and search on its own context.
  Reject a snapshot containing a foreign cookie domain before installing
  it. A failed guarded reload removes healthy status.
- A login redirect or observed search timeline 401/403/429 revokes the
  permit by truncation. Check each response, even after another failure.
  Observe top-level login navigation throughout the search, including
  after the initial page renders. Embedded frames do not decide admission.
  Do not infer refusal from ordinary text, no results, a 5xx or a timeout.
  Keep the first network failure and any already extracted candidates.
- Return a local stop as HTTP 423 and retain `evidence.account_stopped`.
  Do not manufacture an upstream status. New owned searches end without
  another probe; verification cannot advance to the maintenance search.
  ESPN, paid APIs, downloads and processing are outside this control.
- Event instances mount only their own environment's session read-only.
  The static service can refresh its environment's snapshot. Operator
  capture remains authoritative. Serialize writers on the stable parent
  directory and compare the current full cookie fingerprint with the
  snapshot the static writer loaded before replacing it. Stale writers
  lose. Keep private mode 0600, numeric ownership and atomic replacement.

## Limits and release

This is not a distributed lock on requests. Already dispatched traffic can
finish. It does not prevent local container warm-up or coordinate quota.
It requires one Docker daemon and a working local filesystem. A failed
revocation must be investigated; a local stop cannot prove that peers
stopped if the volume failed. Do not count an older image as protected.

The [deployment ledger](../deployment.md#browser-account-stop) describes
the compatibility requirements. The production Compose file has not changed.
Keep headless access off pending independent authorization, operator review,
capacity checks, image verification and explicit rollout approval. No
permission, account switch or live trial is part of this decision.
