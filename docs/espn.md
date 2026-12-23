# ESPN acquisition adapter

**Implementation state:** production workers run `44a17fde` after the
[November 24 stage-label release](./operations/espn-stage-label-rollout-2026-11-24.md);
API remains on `942f2a21`. The release retains the
[paid-pacing fix](./operations/twitterapi-paid-pacing-rollout-2026-11-24.md)
and adds explicit-stage acquisition. Initial production ingestion passed and
native source schedules are enabled.
The [fixture owner](./orchestration/football-feed.md) connects acquisition,
storage, timers and the existing pipeline. Reviewed legacy bindings are applied,
with reader eligibility enforced separately. Follow the
[current rollout](./operations/football-source-cutover.md) for operational gates,
the [migration plan](./design/proposals/espn-primary-provider.md)
and [native runtime design](./design/proposals/espn-native-runtime.md) for the
remaining integration and cutover gates.

## Boundaries

The deployed [media integration](./media-discovery.md) separately adds
`ScheduleClient.Media`, `MediaDetail` and `MediaClient`: pinned summary inventory,
exact game/play-bound resolution and policy-gated bounded MP4 delivery. It shares HTTP instrumentation but never writes football
state. Media is enabled in production with US/desktop context; its code default
remains off. Natural media acceptance is separate from football-reader health.

[`internal/infra/espn`](../internal/infra/espn/) contains separate entry points:

- `Decode`: pure materialized-document conversion under the
  [football-observation contract](./football-observations.md).
- `NewReader` / `Reader.Run`: explicit native Fastcast acquisition for one
  validated `ReaderTopic`. Construction makes no request. Run discovers the
  source host, subscribes, reconstructs bounded native state and sends normalized
  `ReaderUpdate` values to one serial sink.
- `NewScheduleClient` / `Membership` / `Discover`: bounded source membership,
  adjacent-date inventories and header-only corroboration for the isolated
  [native fixture import](./football-fixture-import.md). This does not read
  summary incidents or start readers; the deployed ingestion/controller layer
  owns import, notifications and reader admission.

The reader does not persist, bind canonical IDs, claim database ownership,
cast debounce votes, start searches or publish NATS. It is a library called by
the deployed fixture owner, not a separate service. The comparison campaign ended at
its recorded deadline; its retained evidence is unchanged.

## Competition metadata coverage

The November 20 matchweek investigation separates missing source coverage from
missing adapter mappings. Preserving migrated API-Football values is not an
ESPN-only acquisition strategy. A later partial live/schedule observation must
not erase a fact already acquired, but new fixtures still need a real source.

Bounded current-source findings:

- Summary headers, league scoreboards, core event/competition resources and
  linked season/group resources supplied no explicit matchweek for `ger.1`
  `401884736`, `fra.1` `401876395` or `esp.1` `401882805`.
- Each league's `/seasons/2026/types/1/weeks?limit=100` returned HTTP 200 with
  `count=0`. Scoreboard calendars are date lists (`calendarType=day`), not rounds.
  Troyes's `fixture=true` team schedule includes the exact French fixture but no
  week/round field. Its default schedule returns results, not upcoming fixtures.
- `seasonType.id=1` and opaque `type` values identify full-season stages, not
  matchweeks. Unscoped core `/groups/1` labels even name old seasons; they must
  not become current round facts. These checks do not prove every ESPN surface
  lacks matchweeks. Website inspection stopped at access refusal/challenge.
- ESPN's [French league resource](https://sports.core.api.espn.com/v2/sports/soccer/leagues/fra.1?lang=en&region=us)
  explicitly supplies `country.name=France`. All 22 native-origin fixtures had
  empty country/round in the read-only production snapshot; country is therefore
  an identified acquisition/mapping gap, not evidence ESPN lacks that metadata.
- Retained legacy German/French/Spanish fixtures had matchweeks 10/11/13.
  `RefreshFixtureSchedule` reconstructs an unprotected staged projection with
  empty source round, clearing the latter two. The already-live German fixture's
  merge preserves its known round. This is a distinct local preservation defect.

The [field-by-field metadata audit](./design/audits/espn-public-metadata-2026-11-20.md)
is complete. It confirms available country data for six checked European
domestic leagues, absence on four checked MLS/international resources,
schedule reconstruction losses, bounded result-preservation edges, and retained
but unused incident score/order evidence. Country acquisition and merge fixes
are deployed in `c1794f5f`; natural acquisition acceptance and matchweek research remain
unresolved. Competition metadata belongs in ingestion or
bounded enrichment, not frontend inference or extra OCR. Do not infer matchweek
from date, games played, stage ID or a different season's group. A genuine
unavailable field needs an explicit product decision, not invented parity or a
silent permanent dependence on retired paid data. No production/code change
was made by this research. Raw evidence and headers are retained privately with
hashes under `data/found-footy/provider-cutover-review-2026-11-18/competition-metadata-research-2026-11-20/`.

### Deployed country and preservation fix

The [metadata release](./operations/espn-resume-preparation-2026-11-20.md#metadata-follow-up-release)
deployed `c1794f5f` after the final event browser drained. All processes and
resumed readers pass startup checks. Subsequent natural refreshes show available
country and genuine-absence outcomes without recorded enrichment failures.
The separately approved [existing-data repair](./operations/espn-resume-preparation-2026-11-20.md#metadata-data-repair)
restored retained rounds and filled verified countries; no ingestion was
manually triggered. New-fixture matchweek coverage remains unresolved.

### November 22 round-label follow-up

Read-only production SQL, producer REST and public BFF checks found no renewed
loss of repaired legacy metadata. Newcastle–Arsenal `1557475` and
Troyes–Le Havre `1552827` still expose `Matchweek 11`; new native
Liverpool–Manchester United `1649972` exposes an empty round label. The grouped
fixture row renders only that label on its left subtitle, so the line disappears
when the source round is unknown; season is delivered but not rendered there.

Native round acquisition remains missing, but absence is not universal:

- Liverpool's native summary/core event `401878755` and linked season type have
  no explicit matchweek in the checked resources. Its group label names a stale
  season and must not be substituted.
- Nashville–Cincinnati `1649979`, native match `401933731`, carries explicit
  `Eastern Conference Playoffs - Round One` stage text in the summary season
  name and its exact core season-type resource
  `usa.1/seasons/2026/types/8`. At that inspection the decoder read only season
  year; this was an acquisition gap, not missing upstream data. Its country
  remains genuinely absent in the checked league resource.

This investigation made no application change or production repair. The
following deployed slice acquires explicit stages; domestic matchweek sourcing
remains unresolved.

### Explicit-stage acquisition — November 24

The [stage-label decision](./decisions/2026-11-24-native-stage-labels-use-explicit-season-titles.md)
adds a pure shared-header parser, with no extra upstream request. A positive
header season and exact validated league name must prefix `season.name` as
`YYYY <league>, <stage>` or consecutive `YYYY-YY <league>, <stage>`.
The nonempty, unpadded stage retains source wording and is capped at 256 bytes;
controls and additional commas are rejected. Missing/malformed optional titles,
wrong years and league aliases leave round unknown without rejecting the match.

Fresh summary/core checks confirm UCL `401915300` carries `League Phase` and
MLS `401933731` carries `Eastern Conference Playoffs - Round One`. EPL
`401878755` still supplies no explicit matchweek. Retained AFCON year mismatch
and Ligue 1/LaLiga title aliases remain safe omissions, not inferred metadata.
Unscoped groups and opaque stage IDs remain excluded.

Rich observations, initial schedule decoding and exact refresh share this
parser. Existing canonical merges and REST round fields need no new schema or
consumer contract; offline tests cover the path through public reads and later
live omission preservation. Both workers run this code at `44a17fde` from
18:18:32 UTC. Galatasaray–Villa `1649987` naturally acquired `League Phase`;
reader readiness and the REST label pass. The normal 18:30 UTC refresh then
filled the six remaining UCL fixtures; targeted REST labels also pass. At that
inspection, tomorrow's later kickoffs remained outside slow refresh's old
24-hour horizon. The
[acquisition review](./design/proposals/source-acquisition-refresh.md) records
FF-113's interaction between early ownership and metadata refresh eligibility.
The subsequent [FF-113 rollout](./operations/fixture-freshness-rollout-2026-11-24.md)
removed that horizon and deployed authority/season-checked descriptive blank
fills independently of reader lifecycle, including completed fixtures visited
by normal acquisition. It does not rescan all history or supply unknown facts.
Manual historical repair remains separately approved. META-04's domestic
matchweek gap remains open. The [rollout receipt](./operations/espn-stage-label-rollout-2026-11-24.md)
separates observed live/scheduled acceptance from pending backfill coverage.

### Domestic byline diagnosis — November 27

At **20:05 UTC**, all seven November 27 domestic fixtures (`1650021`–`1650027`)
have empty stored rounds. Targeted REST returns empty `round_label` and
`round_kind=unknown` for the five currently live European domestic fixtures.
Their poll timestamps are fresh; this is not the removed 24-hour cutoff or a
frontend-only loss. The two scheduled MLS fixtures (`1650028`/`1650029`) retain
their explicit conference playoff labels through storage and REST.

Four fresh public summary GETs checked EPL `401879225`, Bundesliga `401884720`,
Ligue 1 `401876392` and MLS control `401933727`. The three domestic headers name
only their season; no explicit week/round/stage field was found in the scoped
header/season/game-info check. The MLS season title explicitly names Eastern
Conference Playoffs - Round One. This confirms the deployed parser's source
distinction, not the absence of matchweeks from every possible ESPN resource.

The consumer forwards and renders `league.round_label` directly. Existing
tests permit unknown domestic rounds; they do not establish the user's desired
nonblank-byline coverage. Preservation and explicit-stage acquisition are fixed,
but fixture-specific domestic matchweek sourcing remains unresolved. Do not
describe bylines as fully fixed or replace missing matchweeks with guessed
numbers or an unapproved generic season fallback. No runtime code, production
data, configuration or deployment changed during this diagnosis.

The subsequent [expanded matchweek research](./design/audits/espn-matchweek-research-2026-11-27.md)
checks six domestic scoreboards, alternate site-web summaries, a team schedule,
fixture-linked Core resources and localized website/bootstrap data. No reliable
fixture matchweek was found. Empty Core week collections, opaque season IDs,
ticket descriptions and previous cup-match labels do not supply the missing
fact. This is a source-coverage/product-boundary decision, not an identified
parser regression; a season fallback or supplementary round source remains
unselected and unimplemented.

The same report's [historical provenance pass](./design/audits/espn-matchweek-research-2026-11-27.md#historical-provenance-did-espn-supply-the-earlier-numbers)
traces four earlier numbered bylines to pre-cutover retained state and the
explicit November 20 restoration. October/November ESPN captures do not show
those numbers, so a sudden upstream removal is not demonstrated. Four older
MLS completed rows separately have verified stage text still available upstream
but never backfilled. The report also distinguishes currently used ESPN facts
from unused source score/order, abbreviations and richer conditional statistics.

The report's November 28 follow-up also checks explicit-season Core calendars
and US/Brazilian competition schedule pages: the observed grouping is by dates,
not matchweeks. This still establishes only that no reliable public source was
found in the inspected routes, not that ESPN cannot possess the data internally
or expose it elsewhere. Do not state universal absence as a confirmed fact.

The [fixture-mapping follow-up](./design/audits/espn-matchweek-research-2026-11-27.md#november-28-fixture-to-matchweek-mapping-pass)
also checked exact Core competitions, season event collections, plausible week
filters and actual schedule client assets without finding an ESPN-only mapping.
A separate official Premier League response explicitly supplies `matchWeek=12`
for Nottingham Forest–Chelsea, matching ESPN `401879225` by season, oriented
teams and kickoff. Its season response supplies explicit weeks on the first
100 fixtures. This is a verified supplementary-source lead, not an integrated
ESPN field or complete cross-league solution; production remains unchanged.

### Optional country enrichment

`Discover` and `Refresh` enrich verified summaries from the fixed core league
resource, requiring exact competition ID/slug. Optional enrichment uses a
two-second deadline and 64 KiB body limit, never source `$ref` URLs or redirects.
Failed enrichment leaves country unknown without discarding the fixture;
caller cancellation still propagates. No live reader, public API or OCR call
acquires competition metadata.

One client-local cache caps metadata/in-flight entries at 128, coalesces the
same competition's concurrent misses and never holds its mutex over HTTP.
Successful country and genuine absence cache for 24 hours; failures retry after
one minute or a longer bounded Retry-After. Different competitions remain
independent. This is a per-worker optimization, not another durable service.
MLS/international absence does not
invent a country label. The [import ledger](./football-fixture-import.md)
describes partial-field preservation and the deployed country-only protected-row
blank fill. The local, not-yet-deployed
[FF-113 extension](./decisions/2026-11-24-native-metadata-fills-ignore-reader-lifecycle.md)
retains country and season-bound round independently of reader lifecycle,
including completed rows under exact source authority. It adds no HTTP call,
schema, schedule or byline fallback and does not broaden acquisition horizons.

## Delivery and readiness

The [terminal-only exception](./decisions/2026-12-21-espn-terminal-revalidation.md)
is separate from stream delivery. A post-grace reader can revalidate an expired
topic using the site summary for its pinned match and league. When the only
decoder issues are missing participant roles, fetch at most 12 individual Core
plays sequentially within the same 45-second budget. Construct fixed-origin
HTTPS paths from validated IDs; never follow response references. Require a
valid play, identical type, period, displayed clock, team and set of athlete
IDs. Use explicit participant roles, affiliations and score-after values,
then run the ordinary decoder again. Never infer the scorer from the first
participant. Unresolved data is not an empty inventory.

The [archive-only role rules](./decisions/2026-12-23-archive-final-recovery.md)
also accept Core's `scorer` for an own goal on the opposite side and
`carded` for a same-side dismissal. Live actor decoding is unchanged.

The common numeric decoder accepts only exact nonnegative integer values,
including decimal/exponent JSON spellings. Fractional/overflow inputs fail;
quoted numeric strings remain strict integers. Offline retained-shape tests cover
the Seattle/RSL final header's `2.0/4.0` shootout totals, preserving its ordinary
1–1 score, unknown clock and explicit penalty result through `ScheduleClient.Refresh`
and the rich-document decoder. No domain tolerance or rounding policy is added.

`ReaderState` is `catching_up`, `ready` or `unavailable`. Delivery separately
identifies session start, checkpoint, replay, live data, no-op, heartbeat or
failure. Every new connection starts with no document and no ready state.

The protocol requires ordered connection/subscription acknowledgements, matching
topic and any supplied session identifier, a valid checkpoint and contiguous
updates. A successful replay-end marker or live publish establishes catch-up.
The final replay can be both `Baseline=true` and `State=ready`: provenance and
current acquisition eligibility are different facts. A loaded checkpoint or
heartbeat alone never establishes readiness.

`WireMID` orders accepted source messages. `CheckpointMID` identifies the most
recent source document anchor and can be lower than the wire MID. A CDN
instruction replaces the document; it is not a patch or permission to use the
wire MID as a checkpoint URL. The [CDN decision](./decisions/2026-11-03-espn-cdn-directives-replace-documents.md)
owns the verified source convention. Duplicate/older messages neither refetch
nor reapply their payload and cannot upgrade readiness through changed flags.

`Snapshot` contains a normalized decoder result, never the raw Gamecast document.
Application heartbeats, WebSocket ping/pong controls and native no-op messages
have no new snapshot. No-ops can advance the wire cursor without re-decoding
unchanged football data. Quiet caught-up state remains usable while liveness
and continuity hold; it need not wait forever for another football update.

`ReceivedAt` records delivery after required fetching/normalization;
`WireReceivedAt` preserves the preceding wire arrival separately. The callback
receives immutable snapshots: subsequent patches cannot change previously
emitted facts. Sinks must not mutate supplied results.

Partial inventory can be transport-ready. This does not make absent incidents
safe to remove. Decoder completeness, semantic health, source authority and
confirmation remain separate application checks.

## Recovery and ownership obligations

A gap, malformed/rejected patch, invalid normalized document, failed replacement,
disconnect, maintenance instruction or expired liveness invalidates readiness
before reconnect waiting. No partially reconstructed candidate escapes. A new
checkpoint or unexpected replay segment also removes prior ready state before
rebaseline processing. Unknown source status/kind remains the decoder's explicit
unknown/partial evidence rather than a fabricated empty feed.

`Continuity` is a counter local to one `Run`. It is not a durable reader-session
fence, fixture-authority epoch or health generation. The later persistence/owner
integration must supply those fences and invalidate acquisition on every Run
exit, including a sink error. Last-good snapshots are diagnostic data after
readiness expires; they are not fresh empty observations or elapsed-stability
proof.

Sinks run serially and must return promptly, using the owning cancellation
context for their work. A sink error stops the reader without retrying source
work or logging arbitrary sink error text. The library cannot guarantee durable
invalidation if that same sink fails: the owner must also enforce its persisted
lease/liveness deadline.

Cancellation closes active sockets and interrupts HTTP, handshake and reconnect
waits. `Close` releases idle HTTP connections after callers stop Run contexts;
the opt-in worker now registers this through the existing closer lifecycle.

## Bounds and access handling

| Work | Current bound |
|---|---|
| Discovery JSON | 16 KiB, fixed HTTPS endpoint |
| HTTP request / socket handshake | 15 seconds |
| Catch-up | Absolute 60 seconds per initial/rebaseline segment |
| Connection inactivity | 90 seconds; valid application and transport heartbeats renew it |
| WebSocket message | 2 MiB |
| Document / inflated patch | 8 MiB |
| Patch operations | 20,000 |
| Patch pointer | 4,096 bytes / 128 separators |
| Accumulated patch copy growth | 8 MiB, with final document limit also checked |
| Reconnect | Nominal 5 seconds doubling to 60 seconds, plus 0–20% positive jitter |

Initial checkpoint traffic or heartbeats cannot perpetually renew the absolute
catch-up bound. Backoff resets only after a continuously ready session lasts at
least one minute, not merely because another checkpoint loaded successfully.
The catch-up/backoff minute is a transport limit, **not** the proposed event
confirmation window and not a substitute for it.

Valid positive `Retry-After` overrides a shorter reconnect delay, even above
the nominal backoff cap. HTTP-date and integer-second forms are supported;
invalid/overflow hints remain unknown. HTTP or protocol 401/403 is reported once
as access refusal and ends Run without automatic retry. HTTP and native protocol
status fields are separate. The eventual activity wrapper must preserve this
terminal classification instead of restarting refusals through generic retries.

Public construction fixes the trusted discovery/checkpoint hosts and validates
the discovered socket suffix, port and path. Source tokens stay transient and
URL-escaped. Supplied checkpoint URLs must match the exact same-topic constructor;
the reader fetches its own reconstructed URL. Redirects, foreign URLs, credentials,
queries, fragments and escaped/ambiguous checkpoint versions do not become
fetch destinations. Cup and international topic slugs support reviewed
underscores/multiple dots without permitting URL syntax.

RFC6902 uses pinned `evanphx/json-patch/v5`, including copy/move/test, with local
strict options rather than global mutation or a custom patch engine. Gorilla
WebSocket preserves the handshake response status for access/rate-limit/server
classification; see its [client contract](https://github.com/gorilla/websocket/blob/v1.5.3/client.go)
and the [patch options](https://github.com/evanphx/json-patch/blob/v5.9.11/v5/patch.go).
Neither library supplies source readiness or application confirmation policy.

## Instrumentation

`Instruments` / `RegisterMetrics` follow the existing adapter pattern. New module
`infra_espn` emits typed `espn_reader_state` and `espn_reader_failure` actions only
for transitions/failures, not every packet. Logs can correlate source match,
competition and accepted versions, but never include session IDs, discovery
tokens, supplied URLs, raw bodies or arbitrary library error strings.

Metrics use bounded dimensions only:

- `found_footy_espn_readers{state}`: active Run gauges; all states drain on exit.
- `found_footy_espn_reader_updates_total{delivery,state}`: acquisition updates,
  not logical observations or confirmation votes.
- `found_footy_espn_reader_failures_total{reason}`: classified source failures or
  cancellation; cancellation is distinguishable from an upstream fault.
- `found_footy_espn_http_requests_total{stage,outcome}` and
  `found_footy_espn_http_request_duration_seconds{stage,outcome}`: reader discovery,
  ordinary/CDN checkpoint GETs, schedule membership/scoreboard/summary GETs,
  and terminal revalidation (`terminal_summary`, `terminal_roles`);
  not socket football-update latency. Schedule stages are fixed labels.
- Optional country GETs add fixed stage `competition` (deployed in `c1794f5f`).
  `found_footy_espn_competition_metadata_total{outcome}` counts fresh lookups,
  distinguishing available/absent from bounded acquisition/decoding failures.
  Cache hits do not create fetch counts; country/league/fixture are not labels.

No source match, event, URL, topic or token is a metric label. Metrics/logging
are wired through the deployed reader and schedule clients.

## Tests and remaining acceptance

Tests use localhost HTTP/WebSocket peers and hand-authored sporting documents.
They exercise acknowledgement ordering, SID/topic correlation, initial/repeated
checkpoints, replay-end, quiet control traffic, no-ops, duplicates, gaps,
rebaseline, atomic CDN replacement, rejected/oversized payloads, compression,
numeric precision, access refusal, Retry-After, cancellation and sink failure.
Instrumentation tests verify drained gauges, bounded label dimensions and
secret-free logs. The reader remains under root Go 1.25.11; it does not import
the diagnostic tool's separate Go module or depend on private evidence at build.

Protocol semantics were ported from the hash-verified export and reviewed repairs,
not from the original broken CDN path. Offline tests are not live-source
availability proof. The November 17
[bounded application-owned acceptance](./design/audits/espn-native-acceptance-2026-11-17.md)
now connects the real reader to disposable PostgreSQL/Temporal: all five eligible
Canada–Guatemala goals confirmed after the full minute, and graceful reader
replacement preserved UUIDs, generations and discovery runs. This finished-match
baseline does not measure new-goal latency, crash failover, reader capacity or
the real downstream video pipeline. Identity backfill, consumer handling and
reviewed enablement subsequently shipped; natural production evidence is in the
[November 20 rollout record](./operations/espn-resume-preparation-2026-11-20.md).
The separate [source storage foundation](./football-source-storage.md) now has
durable claim/delivery APIs and disposable database tests. The local opt-in owner
above now connects them. Its ordinary Temporal/Postgres tests use fake source
delivery; the explicit opt-in acceptance is the bounded public subscription.
Those tests do not themselves enable production ownership or destructive writes.
