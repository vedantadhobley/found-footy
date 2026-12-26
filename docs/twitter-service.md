# twitter-service.md — Go rebuild ledger

**Purpose.** As-shipped state of the Playwright-Go Twitter scraping service,
raw-Firefox login terminal, and worker-side Go client. This is the **as-built
ledger**; the design intent
+ the sub-commit history live in
[`design/proposals/twitter-port.md`](./design/proposals/twitter-port.md) (T/a–T/c
shipped) and the signed-off scaling model in
[`design/proposals/twitter-scaling.md`](./design/proposals/twitter-scaling.md)
(#160).

**Update rule.** Any change to the HTTP contract, state machine, cookie model,
or error taxonomy updates this doc in the same commit.

## What it is

A standalone HTTP service wrapping a **Playwright-Go + Firefox** browser. It
does **search only** — given a query, it navigates X's live-search results,
scrolls, and returns the video-bearing tweets within an age window. It never
downloads video bytes; the worker handles cookieless transfers.
In FF-109, headless event browsers are session readers.
The opt-in VNC image runs raw Firefox ESR and a separate cookie-capture service;
it contains no Playwright or search endpoint.

Production selects Firefox for new X discovery alongside ESPN.
Manual search success does not prove automated search or media delivery.
In source, the browser can retain [explicit public MP4s](./decisions/2026-12-19-browser-public-renditions.md)
on a single root video. Guarded searches can also [match the rendered post
to a public file in the same search response](./decisions/2026-12-23-firefox-root-attachments.md).
This adds local driver reads, not new upstream queries. New owned workflows
[defer unresolved posts](./decisions/2026-12-26-firefox-deferred-media.md)
instead of attempting the separate anonymous metadata lookup.

## Browser readiness review

Neither [initial December 23 dev scan](./testing.md#ff-109-dev-search-acceptance)
returned an approved direct file. The first sampled anonymous metadata
lookup failed before media transfer. The second scan's [browser audit](./observability.md)
showed only browser-local handles, including on unambiguous root videos.
The counters do not alter search responses, fallback or download rules.

A [separate disposable Firefox check](./testing.md#ff-109-firefox-attachment-check)
found five eligible MP4 URL shapes in post attachments already delivered
with the search, despite ten browser-local players. The local implementation
keeps DOM membership authoritative. No response parsing was added to passive timeline
accounting. A [fresh worker handoff](./testing.md#ff-109-cookieless-worker-handoff)
reached the aspect filter, but neither portrait candidate qualified for
transfer. A subsequent [broadcast transfer control](./testing.md#ff-109-broadcast-transfer-control)
confirmed one cookieless 1080p transfer and worker hard-filter pass. This
does not establish live-event coverage or change the production selector.

After the [dev OOM](./testing.md#ff-109-integrated-dev-acceptance),
guarded search now [declines player downloads](./decisions/2026-12-23-firefox-search-playback.md)
before navigation. The page route aborts GETs to `https://video.twimg.com`
with MP4, M4S, TS, WebM, M4A or AAC path suffixes. It leaves playlists,
images, session verification and the separate worker transfer alone.
Setup failure returns a navigation error. The [dev control](./testing.md#ff-109-playback-suppression-acceptance)
passed at the original 2 GiB cap. Natural production acceptance is pending.

December 21, source review only. Manual noVNC login showed fresh posts.
The disposable login image did not decode a synthetic H.264 MP4. The separate
Playwright event image decoded that same file and a WebM control offline.
All 11 synthetic extraction cases passed without media loads. Browser playback,
thumbnails and duration are not required to identify a post. None of these
checks establishes how often a real post exposes a usable MP4 or whether the
anonymous worker can download it. Keep the account session out of downloads.

The [explicit source selector](./decisions/2026-12-22-discovery-route.md)
is set to `firefox` on both production workers. This requires the fleet
and preserves the broad video query, local first-seen cutoff and conditional
seen-stop. No paid API ranges, cursor or scheduled offsets enter the browser.

In legacy configuration, the fleet flag alone does not choose
the source. Disabling only the API while live windows remain enabled fails
validation; disabling both routes new work to the legacy browser, not ESPN
alone. It also changes maintenance behavior. Do not use this as an off switch.
Existing histories retain their recorded route.

The browser path has separate per-event budgets for usable and
unavailable searches (15 each by default). Independently, the deployed
[account stop](./decisions/2026-12-22-browser-account-stop.md)
checks a credential-free shared permit at admission and pagination. Startup
does not request verification. A login redirect or search timeline 401,
403 or 429 removes permission across browsers sharing the volume. A
[successful timeline response with zero remaining](./decisions/2026-12-23-respect-search-and-media-limits.md)
also stops the account. It keeps its HTTP status and any candidates already
extracted. An in-flight success cannot restore the allowance. Neither
a timeout nor a 5xx alone revokes it. No automatic reset.
[X's automation rules](https://help.x.com/en/rules-and-policies/x-automation)
prohibit scripting its website. Keep automated access off absent authorization.
Track the remaining isolation and stop controls in
[FF-109](./todo.md#ff-109--restore-broad-video-discovery-after-x-search-suspension).

## Deployment shape

- **`found-footy-{env}-twitter`** — static fallback + fleet image builder:
  Playwright launches Firefox
  headless; the Go service exposes the HTTP surface on `:8888`. The headless
  image declares no volumes; `/data/firefox-profile` lives in its writable
  layer. Restart preserves that profile; removing the container discards it.
- **`found-footy-{env}-twitter-vnc`** — opt-in (`--profile vnc`): raw Debian
  Firefox ESR + Xvfb/noVNC and `cmd/twitter-auth`. Firefox owns the persistent
  environment-specific profile; the Go companion reads `cookies.sqlite` and
  publishes a browser-neutral snapshot. It never searches X.
- The intended account is shared, not the browser sessions. Compose mounts
  `found-footy-dev-twitter-session` or `found-footy-prod-twitter-session`
  at `/config`, with an independent raw login profile per project. Neither
  browser service loads the application environment file. The
  [production rollout](./deployment.md#browser-account-stop) and separate
  login used matching images. Static verification passed without a search.

**FF-090 (deployed 2026-09-09 as `a7c9f53`):** Fleet release requests anonymous
volume removal for containers created from older images. This does not remove
cookie bind mounts or named VNC profiles. At that release the headless image
declared no volumes, and static Twitter had only the `/config` bind. Verify
mounts again on the next natural event browser. Previously detached volumes
require separate, ownership-verified cleanup. See the
[storage decision](./decisions/2026-09-09-search-profiles-follow-container-removal.md).

FF-073 (deployed 2026-09-10 as `e344cf6`) narrows reaper ownership to warmup
and unfinished downstream work. Cleanup pins the inspected container ID and
surfaces joined failures for bounded Temporal retry. Completed discovery no longer
retains a failed-release browser just because the fixture is active. See the
[ownership decision](./decisions/2026-09-09-firefox-cleanup-follows-discovery-ownership.md).

The [FF-109 ownership change](./decisions/2026-12-22-browser-search-ownership.md)
scopes explicit Firefox instances to the event and discovery workflow.
The feed can warm a natural search, but the producer verifies or acquires
the instance itself. Dispatch and removal check the operation, network,
session mount and Docker identity. An ended search no longer retains a
browser for pending videos. This is not a production source switch.

The legacy fleet search path uses the per-event instance model
([twitter-scaling.md](./design/proposals/twitter-scaling.md), #160): one
short-lived Firefox per searchable event, zero warm. The worker creates each
instance through the Docker API. Compose selects the instance image and network;
the network becomes the opaque ownership scope for names, labels, capacity, and
cleanup (FF-001). Workflows still record the deterministic short alias.
Before each fleet search, the activity [checks live ownership](./decisions/2026-12-19-verify-browser-dispatch.md)
and uses the full container name. A missing, stopped or mismounted instance
cannot receive a search through the old alias or trigger a static fallback.
Only legacy requests can retry a transport error once on the shared service.
Explicit Firefox requests never cross sessions: an interrupted response
does not prove the first request never executed. HTTP errors never trigger fallback.

The worker always constructs and injects the HTTP client from static
configuration; construction does not probe the shared browser. Twitter and the
workers can therefore start in either order. Each `/search` call observes live
readiness, and Temporal retries transient startup or connectivity failures
(FF-016).

Fleet provisioning returns after Docker create+start, without waiting for
browser health; Firefox warms behind the event debounce. Legacy retries are
idempotent by scoped event name. A missing or different session mount blocks
reuse but not owner cleanup. A matching running container is reused, while
a stopped container must restart successfully—Docker start failure is returned
to Temporal rather than exposing a dead event address (FF-033).

Firefox is a critical child of the Go service (FF-017). Playwright context
closure, browser disconnection or terminal cookie replacement failure changes state to
`failed`, emits `twitter.browser_failed`, and makes Go PID 1 exit non-zero.
Compose-managed headless Twitter already uses `restart: unless-stopped`.
Dynamically provisioned event containers use Docker `on-failure`, so the
container layer rebuilds the complete Firefox/Playwright/Go unit and reloads
the shared cookie backup. Application code does not branch on environment or
attempt an in-process browser swap. The opt-in VNC container remains
operator-controlled with `restart: no`.

The search and auth processes have separate typed configuration profiles.
Malformed booleans, relative profile/cookie paths, invalid listen addresses,
and invalid intervals fail before browser work. Re-auth handlers receive
immutable validated values; they do not reread process environment per request.

## HTTP contract

Registered in `service.go RegisterHandlers`:

| Endpoint | Method | Behavior |
|---|---|---|
| `/health` | GET | Browser/auth readiness: 200 only in `healthy` with admission open; otherwise 503. |
| `/status` | GET | State, reason, busy flag, fingerprint and load time, nested cookie backup/reload attempt-success-error evidence, startup time, and build identity. Read-only; the release command verifies `build`. |
| `/search` | POST | `SearchRequest{query, exclude_urls, recheck_urls?, window?, allow_shared_media?}` or legacy `max_age_minutes` → `SearchResponse` (below); absolute and relative bounds are mutually exclusive. |
| `/authenticate` | GET | Read-only auth status plus the raw-Firefox VNC URL and environment-explicit Compose command. Does **not** force re-auth. |
| `/auth/verify` | POST | Force a live session check, bypassing the 60-second warm path, and require the verified cookie snapshot to persist. Used by maintenance and eventual operator recovery. |

In FF-109, `/status` reports `account_stopped` separately from the last
browser state, plus `session_read_only`. An account stop returns HTTP 423
on search, authentication status and forced verification. Interrupted
scans can retain partial candidates with `evidence.account_stopped=true`
and the first actual network failure. Do not interpret 423 as a provider
HTTP status, a usable empty result or a request for an automatic re-login.

**`SearchResponse`:** `{status, result_state, evidence,
videos:[VideoRef], count, query, stop_reason, scrolls, initial_articles,
tweets_parsed, video_tweets, elapsed, window?, media?}`, where
`VideoRef = {tweet_url, tweet_text, video_page_url, duration_seconds, username,
age_minutes, media?}`. The three feed counters distinguish no rendered feed from a
rendered feed with no hydrated video evidence. The original `tweet_url`
is the identity. The `video_page_url` holds the canonical tweet page or
an allowlisted direct MP4. A later viewport in the same scan may supply a
missing rendition and its duration without yielding a duplicate. At scan
completion, matching root attachments can only fill unresolved eligible
players. A later empty player placeholder does not invalidate a proven root.
Guarded fixed-window scans may inspect excluded posts listed by exact URL in
`recheck_urls`. They still count toward the seen stop, including the last post.
Only a usable scan can return a resolved repeat. An interrupted scan keeps
the original rendered prefix of new posts. The Go client
(`internal/infra/twitter/client.go`) exposes `Search` and the static-service
`Verify` operation.

Owned, guarded fixed-window searches can opt into [attributed video](./decisions/2026-12-26-firefox-shared-media.md)
with `allow_shared_media`. Each returned post can carry `media.decision`,
`media.source_status_id`, `media.media_id` and up to 16 numeric
`media.variants` (width, height, bitrate). IDs are decimal strings. A
`shared` result is a single root video crediting another post, not a
nested video. Missing or conflicting proof leaves it unresolved. An
older browser can omit the entire object. The top-level `media` summary
still counts inspections, including repeats; the per-post object is not a log.

The wire types live once in `internal/contract/twittersearch`; the browser
service and HTTP client use aliases instead of maintaining JSON-compatible
duplicates. `result_state` is a bounded enum:

| State | Usable search? | Meaning |
|---|---:|---|
| `rendered` | yes | At least one tweet article rendered, with no observed timeline failure. Zero video candidates remains valid. |
| `explicit_empty` | yes | X rendered a recognized empty-state selector. |
| `login` | no | Navigation reached X's login/flow route. |
| `upstream_error` | no | SearchTimeline failed or returned 4xx/5xx at any point, or a recognized error/interstitial rendered. Partial video candidates may still be returned. |
| `unknown_timeout` | no | No usable feed or explicit state appeared before the bound, or the activity failed without classified page evidence. |

`evidence` retains only the final route with its query removed, a bounded page
title, app-shell/empty/error selector bits, SearchTimeline status or transport
failure, and `x-rate-limit-*` values when X supplies them. It never retains
response bodies, page bodies, request headers, cookies, authorization headers,
or tokens.

**Passive timeline accounting (FF-038; deployed October 16 as `62af131`).** Optional
`evidence.timeline` adds a `scan_id`, scan/snapshot timestamps, observed
request/response/body-finish/transport-failure totals, 429/5xx totals, and up to
64 request records. SDK request identity joins events even when URLs match.
Records contain an ordinal, local monotonic event-processing offsets, status,
failure flag, and parsed quota integers. Missing or malformed headers remain
null/absent; a real zero is retained. No raw URL, cursor, body or credential
enters these records. Older producers omit the object rather than claiming
zero requests.

Totals continue after the detail cap; `dropped_records` and `unmatched_events`
expose the resulting gaps. A response may later fail during its body. Unfinished
requests remain unfinished at snapshot; accounting never waits for them or
infers completion. Browser events do not prove that X received/charged a request.
One `twitter_timeline_measured` browser summary survives caller disconnection
and snapshots before normal cleanup. Client/history/workflow evidence shares
its scan identity; do not add those copies together. Navigation failure can
already have closed the failed page before the handler sees its evidence.

This observes existing events only. There is no routing hook, extra X request,
per-request driver RPC, admission call, new sleep, or change to concurrency or
scrolling. Listener registration uses normal driver subscription messages.
That deployed slice retained the old rendered-then-failed classification;
the records exposed it without changing attempt accounting. The October 30
interruption release below supersedes that behavior.
The [decision](./decisions/2026-10-16-twitter-admission-starts-with-passive-accounting.md)
and [proposal](./design/proposals/twitter-shared-admission.md) separate this
instrumentation from future enforcement.

**Interrupted scans (FF-038; deployed October 30 as `4a45e2a8`).** Timeline
failures remain sticky within one scan even if a later response succeeds.
The rendered branch returns `upstream_error` with already-extracted candidates
and stops further scrolling at existing loop boundaries. New versioned
EventWorkflow histories process and persist those candidates before handling
the unavailable observation; the usable counter does not advance. Partial
candidate responses must echo the applied fixed window too. Navigation and
extraction share a per-page cancellation lifetime; cancellation closes that
page, not the shared browser or another search. This adds no admission calls,
routing, cooldown or healthy-search delay. See the
[interruption decision](./decisions/2026-10-22-interrupted-searches-retain-candidates.md).

The service installs response listeners before navigation, so fast timeline
responses cannot race past the collector. It waits for the first article,
explicit-empty selector, or known error selector. Explicit states therefore
return immediately; only an unexplained absence consumes the full ten-second
bound. The historical `stop_reason=feed_timeout` shape remains for
`unknown_timeout` and rolling compatibility, but it is no longer HTTP success
for attempt-accounting purposes.

## State machine

`State` (`service.go`): `starting` → `loading` (reloading cookies from the shared
backup) → `healthy` / `degraded` / `unauthenticated` / `failed`.
`/status.reason` carries the human-readable why (e.g. `verified`,
`verify failed: …`). A login redirect proves `unauthenticated`; a network or
selector failure is `degraded`, because it does not prove cookie expiry.
Browser/context exit drives `failed` without waiting for a search request;
`failed` is terminal for that process, which then exits so Docker can replace
the unit. Search now marks `healthy` only after a rendered or explicit-empty
observation. A navigation failure, upstream error, or unknown timeout marks the
service `degraded`; a login redirect remains `unauthenticated`. A later usable
search restores `healthy`. FF-039 still owns convergence of this service-specific
state machine with the other binaries' lifecycle contract.

## Auth + cookie fleet model

Cookies are **shared within one environment via a directory mount**; the filesystem
is the coordination channel (no NATS / pg NOTIFY — decisions.md 2026-07-21):

- **Local FF-109:** on an admitted request compare the snapshot's complete
  fingerprint even if mtime did not advance. Missing or malformed files
  do not authorize a cached profile. A changed snapshot triggers reload.
  Forced verification bypasses the warm path. The deployed implementation
  still relies on mtime.
- **Atomic writes** via temp + rename, so concurrent readers never see a torn
  file. Snapshots remain private mode `0600`.
- **Fingerprint dedupe** (`cookies_backup.go`): `Fingerprint` is a sha256 over
  the complete sorted persisted cookie shape, including expiry, domain, path,
  and flags. An instance keeps the fingerprint it last wrote in memory and
  **skips the write when nothing changed**. Expiry-only refreshes therefore
  reach disk instead of being mistaken for no-ops.
- **Strict domains.** Only exact `x.com` / `twitter.com` domains and their
  subdomains can enter the shared snapshot; lookalike substring domains cannot.
- **Observable persistence.** Backup and reload attempt, success, and last
  error fields live in `/status`; failure and recovery transitions emit audit
  events. A verified local session with failed persistence stays `healthy` but
  the verify request fails, because a new fleet instance would still load stale
  state.

Event browsers mount the session directory read-only. Only the static
headless writer can refresh; it locks the parent directory and compares the
on-disk fingerprint to its loaded snapshot before publishing. Operator
capture uses the same lock and takes precedence. A stale refresh fails
instead of rolling back the login. Search still verifies inline.

**November 21 ownership fix:** raw login and headless search share numeric
UID/GID `1001`. The December 24 headless release enforces this at build
time. The previous raw-login
UID `1000` could not read a private
snapshot written by Playwright. Existing UID-1000 raw profiles need a separately
approved migration or replacement; no mounted data is changed automatically.
Fresh capture and cross-image private-file access passed; the isolated
fresh-session search still failed. Capture success is not search recovery.
See the scoped rollout and acceptance evidence in the
[credential-owner decision](./decisions/2026-11-21-twitter-cookie-writers-share-numeric-owner.md).

### Raw-Firefox recovery

The opt-in VNC container uses the persistent `/data/firefox-profile` volume and
opens X's login flow in raw Firefox ESR. Firefox holds an exclusive lock on
`cookies.sqlite`, so the operator closes Firefox after login. `cmd/twitter-auth`
in the release image polls every two seconds, treats the open-browser lock as an expected
`waiting_for_login` state, and captures through SQLite's read-only path as soon
as the graceful close releases it. It requires a non-expired `auth_token`,
drops expired rows, preserves cookie flags, and calls the same strict-domain
atomic writer used by search instances. An unauthenticated, missing, busy, or
malformed profile never overwrites the last known backup.

The capture process exposes read-only `/health` and `/status` on `:8888`.
Status contains state, reason, attempt/capture timestamps, auth expiry, cookie
count, fingerprint, last error, and build identity; it never contains values.
After capture, an operator posts to the static search service's `/auth/verify`
to prove that Playwright loaded and can use the snapshot. The login terminal is
profile-gated and uses `restart: no`. Configuration validation precedes profile
creation and display startup. A browser crash or capture process exit ends the
unit; recoverable capture errors report degraded status and keep polling.
The release image binds raw VNC to loopback but not the web proxy.

The [private dev image](./deployment.md#private-dev-login) also binds the web
proxy to container loopback. It stops the display and starts capture only after
a clean Firefox close. A premature bridge exit fails the login. The tunnel
checks the dev container name, entrypoint and session mount and pins the
container ID. No password, session file or application env file travels through
the tunnel setup.

### Fixture-independent maintenance

The local default-off [Twitter API mode](./twitter-api.md) does not create this
browser-maintenance schedule. An existing scheduled activity returns an explicit
skipped result before authentication/search when that mode is enabled. Browser
activities and cleanup remain for recorded legacy work. Selecting the API
does not itself stop any existing container.

`TwitterMaintenanceWorkflow` runs on the independent
`twitter-maintenance-scheduled` Temporal schedule at minute 17 every six hours
by default (`WORKFLOWS_TWITTER_MAINTENANCE_CRON`). It uses the always-running
static fallback; it does not provision an event browser.

New scheduled runs force `/auth/verify`, which writes changed cookie state.
Only an explicit query or a pre-change workflow also tests the search feed.
That check defaults to a local 24-hour age window and requires
a rendered feed, at least three parsed tweets, at least three video-bearing
results, and structurally valid status URLs. The activity has one attempt, so a
real failure stays visible in Temporal instead of generating an immediate X
traffic burst. See the [maintenance contract](./orchestration/twitter-maintenance.md).
Maintenance preserves and diagnoses a session; raw-Firefox VNC owns new login.

## Search result and age classification

The browser sends the broad query exactly as built by Discovery, plus
`src=typed_query&f=live`. It never adds `since:` or `until:`. The service parses
each tweet's timestamp locally. New FF-091 event histories supply
`window: {earliest_tweet_at, allow_seen_stop}`: a fixed timestamp, defaulting to
three minutes before the stored event's first observation, and permission for
the known-video shortcut. The browser echoes that window on HTTP-200 responses;
the client rejects usable results without a matching echo. Legacy callers use
`max_age_minutes` (default three); maintenance retains 1440 minutes. Supplying
both modes or a window with no timestamp returns 400 before browser work. This preserves the
recall-tested [query decision](./design/proposals/twitter-search-query.md#d4).

Rendered searches return these terminal `stop_reason` values
(`search_scroll.go`):

- **`age`** — a non-promoted tweet before the selected time boundary is reached
  before the video filter. This assumes reverse chronological organic results;
  it does not prove everything below is older. Promoted posts do not terminate
  the scan because their placement is not chronological.
- **`consecutive_seen`** — N distinct already-seen video tweets (default three,
  from `exclude_urls` accumulated across prior attempts), reset on a new eligible
  video. Ignored text/promoted entries and repeated DOM IDs do not reset it.
  This saves work but does not prove coverage: earlier partial scans may have
  returned those three without reaching an older unseen candidate. New fixed-
  window requests require `allow_seen_stop`; legacy requests retain their rule.
- **`max_scrolls`** — the hard scroll cap.
- **`feed_exhausted`** — a feed rendered, then produced no articles after a
  scroll.

An explicit empty page returns `stop_reason=explicit_empty` and
`result_state=explicit_empty`. An unexplained miss retains
`stop_reason=feed_timeout` for operational continuity but returns
`result_state=unknown_timeout` and is unavailable. Known error selectors or
SearchTimeline request failures/4xx/5xx return `upstream_error`. Locator contract failures,
closed pages, and browser loss remain activity errors; EventWorkflow maps an
exhausted activity call to an unavailable probe.

The [Firefox release](./decisions/2026-12-23-respect-search-and-media-limits.md)
leaves the browser's automation identity intact. Each viewport gets a
fixed, cancellable 500 ms render wait. This delay is not quota admission.

FF-091 is deployed as `e344cf6` (2026-09-10). Discovery begins with the shortcut
disabled and enables it after a rendered scan reaches the fixed cutoff. An
eligible seen-stop preserves permission; every other stop or unavailable probe
revokes it. Failed-run recovery keeps the timestamp but disables the shortcut
because candidate URLs can outlive an uncheckpointed partial scan. See the
[decision](./decisions/2026-09-10-search-window-follows-first-observation.md)
and [experiment](./design/audits/twitter-search-window-2026-09-10.md).
This does not solve shared rate limits or prove lossless search coverage.

## Error taxonomy

Six typed transport/service `error_class` values (`internal/twitter/`):
`auth_expired`, `bad_request`,
`empty_query`, `method_not_allowed`, `navigation_failed`, `internal`. Twitter's
own rate-limit error class (`rate_limited`, T/d) remains unused. Natural
production traffic measured SearchTimeline HTTP 429 with limit 50, remaining
0, and a roughly 15-minute reset window. The bounded browser result remains
`upstream_error`; split it only if a concrete workflow policy needs a distinct
semantic state.

## Known gaps

- **Deployed, pending natural acceptance:** Reviewed HTTPS search routes now include
  `SearchTimeline`, `SearchByRawQuery` and legacy adaptive search. Unrelated
  URLs containing those strings do not affect quota/failure accounting.
  Classified search results emit deduplicated `twitter.search_unavailable`
  and `twitter.search_recovered` audits. The search outage survives an auth
  success in memory; recovery requires the final usable feed, not partial
  rendering, login verification or an HTTP status alone. This changes neither
  requests nor discovery budgets and implements no shared admission policy.
- **November 21 search outage:** Auth verification and a positive allowance
  did not imply usable search. Current account frontend GET searches returned
  empty HTTP 404s across Firefox and a Chromium control; a POST control returned
  a GraphQL error despite HTTP 200. The matcher at the time missed
  `SearchByRawQuery`. The account stop does not cover every kind of outage. See
  [the incident and research record](./todo.md#aud-twitter-search-outage--unusable-search-exhausts-every-event-independently)
  for tested exclusions, acceptance criteria and separate replay scope. No
  protocol workaround is deployed.
- **FF-059 rollout proof.** Raw Firefox and cookie capture are implemented, but
  the deliberately logged-out dev login → capture → static verify → fresh
  headless reload exercise remains the acceptance gate. See
  [`todo.md`](./todo.md#ff-059--vnc-recovery-uses-the-login-path-x-already-rejected).
- **Session writer rollout.** The local writer contract requires compatible
  static, event and capture images. Legacy writers do not honor the lock.
- **Shared admission is not coordinated.** FF-061 preserves page/network
  evidence and prevents unavailable results from consuming logical attempts.
  Natural traffic has now established a 50-request, roughly 15-minute timeline
  bucket on the shared account/IP path. FF-038 owns any coordinated admission
  policy inside the eventual atomic fleet controller.

## Cross-refs

- Design proposal + sub-commit history — [twitter-port.md](./design/proposals/twitter-port.md)
- Search query construction — [twitter-search-query.md](./design/proposals/twitter-search-query.md)
- Per-event scaling — [twitter-scaling.md](./design/proposals/twitter-scaling.md) (#160)
- Cookie-model + login-block decisions — [decisions.md](./decisions.md) 2026-07-21, 2026-07-22
- Raw login boundary — [Raw Firefox owns operator login](./decisions/2026-08-19-raw-firefox-owns-operator-login.md)
- Go client + adapter — `internal/infra/twitter/client.go`
