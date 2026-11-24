# Media discovery

**State:** source references and ESPN discovery shipped at `39e94571`, enabled
in production with US/desktop context. Natural ESPN processing/publication has
passed; browser receipt was not inspected. TwitterAPI.io search is now deployed
and enabled for new events; its approved trial produced a public clock-verified
clip. Current workers are `eaa142bd` after the
[fixture-freshness release](./operations/fixture-freshness-rollout-2026-11-24.md);
the [Twitter API ledger](./twitter-api.md)
owns release identity, shared pacing and remaining sustained-load acceptance.
Both sources use the same candidate pipeline. Browser commands remain for
retained histories; Reddit has no accepted feed or implemented adapter.
The [first natural post-release goal](./operations/first-natural-api-goal-2026-11-24.md)
completed with all candidates from TwitterAPI.io and no ESPN clip. This confirms
that source's normal pipeline integration, not universal ESPN inventory coverage
or exact-event authenticity of every unverified public clip.
See [FF-106](./todo.md#ff-106--add-espn-video-candidates-with-durable-source-provenance)
and the [rollout record](./operations/espn-media-rollout-2026-11-22.md).

The later [SocialData trial](./operations/socialdata-acceptance-2026-11-22.md)
returned four successful pages and two upstream HTTP-500 errors; two clips
downloaded and one passed metadata filtering. It is not an implemented adapter
or a production provider change. Neither small, nonconcurrent vendor sample
establishes sustained reliability. [FF-110](./todo.md#ff-110--failed-api-continuations-can-starve-fresh-searches)
is fixed in the deployed code: bounded continuation failure yields to fresh Latest
without losing candidates or refunding request budgets. The user approved
TwitterAPI.io for the first controlled trial on November 23; the later
[production enablement](./operations/twitterapi-release-preparation-2026-11-23.md#production-api-enablement--november-24)
is complete, including the replay selector. The
[acquisition review](./design/proposals/source-acquisition-refresh.md)
proposes fixture-level late media and explicit source coverage policy; neither
is implemented or enabled by that review.

## One candidate lifecycle

`CandidateReference {source, id, match_id, play_id}` pins the resolver, native
item and expected incident. ESPN requires all four; historical Twitter payloads
still omit the reference. It contains no signed CDN URL. Resolution, download, probe, hard filtering,
encoded-media fingerprinting, dense hashing, vision, graph selection and Garage
placement use the existing pipeline. Sources do not bypass content/clock gates
or change quality, ranking or visibility rules.

An additive nullable `source_ref` column retains provenance through observation,
terminal outcome, placement and recovery. PostgreSQL checks its shape and ESPN's
canonical clip-ID URL. Writes also check the expected match/play against the
event's immutable source occurrence. The existing unique event/page key prevents repeated
polls from producing another candidate or popularity credit. Cross-event
candidates remain independent. Distinct sources containing the same accepted
media remain distinct sightings under the current support policy; ESPN receives
no special ranking bonus.

Observation, terminal outcomes and accepted placement share one candidate
insert function. Placement can arrive before the observation activity without
losing provenance, bypassing native binding checks or counting a retry twice.

`TweetURL`, `TweetText` and existing SQL field names remain compatibility
envelopes, not provider dispatch. Renaming them would disturb retained Temporal
commands, operators and audit readers without enforcing another invariant.
Nil reference retains historical Twitter behavior and old wire payloads omit
the new field. ESPN always carries an explicit reference. It cannot silently
attach to an old nil-reference row and later recover through X.

## ESPN acquisition and routing

`ScheduleClient.Media` fetches the fixed soccer summary route and checks its
header against the requested native match. It follows no references, redirects
or authentication endpoints. Explicit `videos: []` is empty; missing/malformed
inventory is unavailable. Media failures never mutate football observations,
health, authority, reconciliation or canonical identity.

`SearchESPN` reads the current event's native occurrence, generation and reviewed
fixture binding. It never treats the public fixture number as an ESPN ID.
Removed, wrong-parent, stale-generation or unbound events produce no source
request. Normal event locks fence removal after the discovery read.

The summary only nominates potential clips with the expected match/play context.
It does not prove that they depict that event. The ordinary `DownloadAndStage`
resolver then obtains fresh detail from the fixed official endpoint
`https://content.core.api.espn.com/v1/video/clips/<clip-id>` and requires:

- Exactly one requested clip and the expected native `gameId`.
- An explicit `plays` list containing the expected native play ID.
- Eligible current metadata policy and an allowed encoded MP4 locator.

Wrong-play and unbound clips receive durable metadata-rejection outcomes before
CDN bytes, ffmpeg, hashing, OCR or placement. Detail failures do not become a
headline fallback. Multi-play clips may proceed only for plays they explicitly
list; the normal duration/content/clock gates still apply separately per event.

The [verified Valiente pair](./operations/espn-media-acceptance-2026-11-22.md#native-clip-to-incident-binding-found)
shows why this matters: his 53′ clip cannot become his 55′ goal merely because
the scorer and clock are close. No scorer-name, headline-template or publication
lookback guessing remains in ESPN nomination. This also avoids losing correctly
bound clips published before a delayed provider observation. Twitter's fixed
window and all existing processing validators remain unchanged.

This source supports current native-bound events; it does not invent play IDs
for legacy historical events. Upstream event triggering/searchability policy is
unchanged by this media slice.

## Independent progress and bounded reads

New enabled histories use `source-neutral-espn-candidates` to add a second
producer to `EventWorkflow`. New candidates launch before observation writes
finish; source progress advances only after those writes succeed. The consumer
finishes after both producers end and all owned work settles.

ESPN uses `metadata.sources.espn.polls_completed`, independently of X's
usable/unavailable counters. Failed reads consume one ESPN poll, not an X
attempt. Initial policy reuses `DISCOVERY_MAX_ATTEMPTS` and
`DISCOVERY_ATTEMPT_SPACING`: fifteen polls with one-minute waits by default.
This is **not** a new strict fifteen-minute deadline; HTTP/persistence time still
extends elapsed discovery. Changing X's search-budget policy is separate work.

Each worker coalesces concurrent event scans by fixture in a one-minute cache,
capped at 128 entries. Failures cache briefly; a longer bounded `Retry-After`
extends the wait. Canceled owners do not poison later reads. Two workers can
each fetch a fixture copy. This avoids another service/workflow/database cache,
but does not guarantee one global request per minute. Download resolution makes
additional fresh clip-detail requests outside the scan cache. The detail
response is capped at 1 MiB; play lists are bounded. Keeping this gate inside
the existing per-candidate download activity avoids another activity, queue,
cache or sequential batch wait before the first candidate can advance.

Retry-only and allowlisted candidate replays suppress fresh discovery across
sources. Historical prepared rows recover scope from recorded kind/mode/selector,
not coincidentally exhausted X counters. Ordinary failed-run recovery restores
ESPN's own counter and pending source references without repeated-scan credit.

## Media access and failures

Worker-owned configuration defaults remain:

```dotenv
MEDIA_ESPN_ENABLED=false
MEDIA_COUNTRY=
MEDIA_DEVICE=desktop
```

Production explicitly sets `MEDIA_ESPN_ENABLED=true`, `MEDIA_COUNTRY=US` and
`MEDIA_DEVICE=desktop`; both deployed workers were checked after recreation.

Enablement requires reviewed ESPN football bindings and explicit acquisition
country/device context. Never infer country from timezone or change it to evade
a restriction. Missing geo/device fields remain unknown but permit an ordinary
request in the supplied context; they prove neither a ban nor worldwide rights.
Explicit unsupported policy types fail closed. Supported lists, premium flags,
embargo and expiry are enforced before bytes; explicit premium content is rejected
without authentication. Absent dates stay absent.
Metadata is not permission to rehost media.

Every download attempt re-resolves the clip inside the pinned native match/play and
checks policy again before bytes. Only the observed official encoded-delivery
MP4 host/path is allowed: no arbitrary URLs, raw mezzanine, HLS, credentials,
cookies or redirects. Signed locators stay worker-local and out of durable
payloads, errors and logs. Streaming is capped at 100 MiB and two minutes.

`HD`/`full` labels are retrieval hints, not quality facts. Common ffprobe output
determines dimensions, duration, frame rate and filtering. ESPN uses prefixed
staging keys and attempt-isolated scratch paths. Policy denials, unavailable
clips, forged references and oversized media have bounded terminal reasons;
unexplained 403/429/timeouts/transport failures retain normal retryable classes.
No failure initiates an authentication, proxy or geographic bypass.

The enable flag controls **new producers**, not durable in-flight dependencies.
Native activity registration remains present; a configured media context wires
the resolver even when the enable flag is false. Retain country/device context
until existing histories, pending candidates and planned replays drain.

## Validation and rollout

Existing replay-aware `event_search_measured` records add `source=espn`, attempt,
availability, candidate count and duration. Adapter HTTP stages are bounded
`media`/`media_detail`/`media_download`. Source progress also keeps bounded
`context_bound`, `clips_seen` and `policy_skipped` diagnostics. Public REST, NATS subjects, frontend behavior and model
calls do not change.

Offline tests cover pinned identity, HTTP/delivery restrictions, policy windows,
exact play identity, current generation mapping, coalescing/cancellation/Retry-After,
repeat-poll idempotency, source-local recovery, joined completion during an X
outage and replay scope. Real PostgreSQL tests cover the additive migration,
startup drift, removal and historical replay metadata.

November 21 local acceptance: `make check-short`, `make build` and `make test`
passed, including the full PostgreSQL/scenario suite. A final read-only check
of the retained Copete event exposed the display-name/headline difference;
after that narrow matcher correction, fast gates, builds and affected real-PG
activity/progress tests passed again. No source model call, production mutation,
MP4 playback acceptance or deployment was performed by these gates.

[November 22 live acceptance](./operations/espn-media-acceptance-2026-11-22.md)
subsequently downloaded/probed/decoded the Copete and Valiente MP4s in confirmed
US context, and rejected Valiente's 53′ clip for his 55′ play before bytes.
The native binding and missing-policy follow-up is now deployed. Pipeline
regressions require normal hashing, vision, atomic placement
and publication; a vision rejection still cannot reach placement.

The final native-binding pass also passed `make check-short`, the full
`make test` suite, affected-package race tests and application binary builds.
Real PostgreSQL coverage includes source-bound placement before observation,
removed generations and replay-only discovery suppression with ESPN disabled.
The live probes did not call the model; real-event end-to-end acceptance remains
part of the rollout gates below.

The approved [November 22 rollout](./operations/espn-media-rollout-2026-11-22.md)
applied the additive migration, verified application identity/health and enabled
the source. Candidate/event/asset/share counts were unchanged; no replay or
manual repair was started. Existing histories retain recorded configuration.

The [November 22 coverage review](./operations/video-coverage-2026-11-22.md)
records nine natural promotions and complete download/hash/vision/placement/
publication evidence for three Racing clips. This is producer acceptance, not
proof of a particular browser's receipt. No frontend cutover is required.
Empty league inventories, late publication and replacement X access remain
separate work. Successful samples do not establish universal coverage or
distribution rights.

## Remaining sources

Reddit needs accepted access and native/external-host video resolution. Use one
shared newest-post feed and checkpoints, not one subreddit poll per event.
The [November 22 access research](./design/audits/reddit-media-access-2026-11-22.md)
records the direct 403, approved-client requirements, third-party outage and
Streamable metadata acceptance. No working Reddit feed is enabled.

Replacement X access needs fresh/latest search, cursor, native video metadata,
real CDN delivery, duplicate-accounting and burst/cost acceptance. A library
plus the suspended account is not a solution. Do not buy access or select a
provider from a pricing page alone.
