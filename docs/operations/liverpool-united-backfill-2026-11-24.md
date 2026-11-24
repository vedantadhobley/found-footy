# Liverpool–Manchester United backfill — November 24, 2026

**State:** replay cancelled under separate user approval at 17:20:20 UTC;
separately approved four-share revocation and checklist closure completed at
17:27:17 UTC. The historical-recall failure remains unresolved. The exact
Szoboszlai 10′ event was empty before this operation. Do not treat a stored
clock-unverified clip as confirmed visual evidence of the goal.

## Approved scope

- Fixture: `1649972`, Liverpool–Manchester United, November 22 at 16:30 UTC.
- Event: `8535ddcb-e49c-4376-8bd8-ce1ad2d5afbe`, Dominik Szoboszlai, 10′.
- Operation: `twitterapi-liv-mun-20261124`, mode `fresh-search`, source `twitterapi`.
- Workflow: `event-replay-8535ddcb-e49c-4376-8bd8-ce1ad2d5afbe-twitterapi-liv-mun-20261124`.
- Run: `01667f2b-543b-4edd-b1ca-e855b9e6ab7a`.
- Start: November 24 at 17:05:10 UTC, workers on `942f2a21`.

The user approved this event only, not the other four eligible incidents. The
normal pipeline may publish validated clips. Existing candidates remain excluded;
terminal outcomes are not reopened. No purchases, query changes, provider
switch, migration, restart or production metadata repair are approved here.

Limits remain fifteen usable scans, fifteen unavailable requests and ten pages
per scan, at most 165 request reservations. Requests are not a credit/dollar cap;
repeated returned tweets can be billed again. Fixed client-side lower time
boundary and ordinary stopping/spacing rules remain unchanged. See the
[API acquisition contract](../twitter-api.md#bounds-and-stopping-rules).

## Acceptance

Initial production checks verified matching immutable worker images, API
enablement, credential presence without printing it and unchanged limits.
Read-only durable state proved the new operation did not already exist before
apply. The operator emitted explicit prepared and started results; a launcher
PID alone was not used as acceptance.

At the five-minute check, three scans used thirty requests with no unavailable
responses. Five clips had been promoted, all clock-unverified. This is pipeline
progress, not a final result or a claim that all five depict this goal. The
normal content/shape/duration/clock gates remain unchanged.

At the ten-minute check, six scans used sixty requests with zero unavailable
responses. Candidate totals were 214 Twitter rejects, one Twitter download
failure, five promotions and one ESPN unbound-play reject, with zero pending.
REST returned those five shares. Every promoted tweet was only about 95–247
minutes old when discovered on November 24, not posted near Sunday's event.

Read-only local media samples confirmed unrelated content in four shares:

| Share | Sample evidence |
|---|---|
| `s_e2eccecc4a3a` | Uruguay league talk show and Racing/Liverpool footage, not the English fixture. |
| `s_0bed48261959` | Old Newcastle footage, corroborating the source post's 1993 context. |
| `s_e5c6513b7543` | Saudi club celebration footage, not Liverpool–United. |
| `s_dbb6350b1947` | Tennis crowd reaction, not the goal. |

`s_291119d08cf3` shows Liverpool play, but the sampled frame does not prove the
specific goal; its source post refers to Trey Nyoni. It needs fuller review,
not rejection based on tweet text alone. At this review no clip had been removed. Media was
read through existing endpoints into local temporary files; no model calls or
production writes were used for this review.

The existing broad query and client-side lower boundary restart at current
Latest. All six scans consumed their ten-page maximum without reaching the old
event window; no trustworthy coverage enabled the already-seen shortcut.
Repeated pages therefore cost calls without proving historical recall. This
is [FF-112](../todo.md#ff-112--historical-replay-can-exhaust-pages-before-reaching-the-event-window),
combined with the existing FF-003 clock-unverified semantic-admission weakness,
not search HTTP failure or a stage-label defect. No policy changed silently.

## Approved cancellation

The user explicitly approved stopping this replay only, without removing clips
or affecting natural events. `tctl workflow cancel` targeted the exact workflow
and run above. Temporal confirms `Canceled` at 17:20:20.251936 UTC; the waiting
operator exited 1 with an explicit cancelled-workflow result. This is the
requested stop, not an unexplained application crash.

Final durable counters: 81 requests, eight completed scans, one unavailable
request, no in-flight request or saved page receipt. Final outcomes: 222 Twitter
rejects, one Twitter download failure, five promotions and one ESPN unbound-play
reject. There were no pending candidates. At cancellation all five public shares
remained active, clock-unverified and support one; nothing was removed or purchased.

At cancellation the replay checklist had no `completed_at`/outcome; this was
not a clean successful replay closure. Closing that exact cancelled checklist
and removing confirmed wrong shares required the separate approval recorded
below. Do not rerun its command or start another historical event under the
original approval. Source query/semantic policy remains unchanged.

## Approved targeted cleanup

The user then separately approved revoking only the four visually confirmed
wrong shares listed above and closing this cancelled replay's exact checklist.
At 17:27:17 UTC one guarded transaction applied `state=removed`, reason `policy`
and `removed_at` to those four shares, and set the checklist's `completed_at`
and outcome `canceled`. It did not remove the football event or report successful
goal recovery.

The operation rechecked the exact cancelled Temporal run before writing and
used the placement path's event row lock. Transaction guards pinned fixture,
event, share-to-asset identities, the fifth active share, replay operation/source/
owner and drained counters. It refused another pending owner or candidate.
Before/after fingerprints verified unchanged fixture/event, all asset rows,
candidate evidence and other checklist rows; the fifth share's complete row was
also unchanged. Replay metadata and its 81-request/eight-scan history remain
intact. Explicit COMMIT and independent read-back passed.

The bounded SQL and fixed-event helper are retained privately under
`tmp/szoboszlai-cleanup-20261124/`. Applied SQL SHA-256:
`bfe6a48d24cbdc0950bc0b90781a482ba51e77d7b1431a78d54d2d6bcc2b05cb`.
The helper reuses the normal typed publisher and has no PostgreSQL or Garage
access. Its offline build and existing producer contract tests passed; its
check-only connection published nothing before the repair. After commit it
published one `found-footy.prod.event.update` for this event/fixture, with broker
receipt `2d0ab5c4-5e27-452b-a1cf-9cc7592536d4`. This proves broker publication,
not receipt or rendering in a particular browser.

Acceptance passed:

- REST returns only `s_291119d08cf3`, rank one, with event phase `complete`.
  That preserved clip is still not confirmed as the goal.
- All four revoked media endpoints return **410**; the preserved endpoint
  still returns **302**.
- Zero open checklists and zero pending candidates remain for this event.
- All five retained media assets, candidate outcomes and support values remain
  unchanged. Media was not deleted; share rows retain the policy revocation.
- No application restart/deploy, query change, model call, purchase or other
  event repair was performed. This approval is consumed, not standing authority.

## Pre-kickoff readiness

Read-only checks after cleanup found API and both workers running `942f2a21`,
healthy with zero restarts. Both workers have ESPN selection/native enforcement
and Twitter API discovery enabled, with the credential present. Control reports
ready and exposes `gemma-4-12b`; no inference was sent. The account endpoint
reports 62,815 bonus credits and zero purchased credits.

All seven upcoming November 24 fixtures retain native UCL routes. The first,
Galatasaray–Aston Villa `1649987`, is staged for 17:45 UTC/12:45 New York; no
reader lease before its activation window is expected. The three native source
schedules are enabled and the three API-Football schedules remain paused.
These checks are readiness evidence, not a guarantee of source coverage, clip
relevance, model capacity at kickoff or natural goal-to-browser acceptance.

## Separate byline work

Local commit `5e3c35ea` implements
[explicit ESPN stage acquisition](../decisions/2026-11-24-native-stage-labels-use-explicit-season-titles.md).
Focused short/race tests, normal pre-commit gates and `make build` passed.
That code is not deployed. Existing protected/completed metadata is not repaired
by this replay, and the checked Liverpool source still supplies no explicit
matchweek. No frontend or schema change is needed for the acquired stage labels.
