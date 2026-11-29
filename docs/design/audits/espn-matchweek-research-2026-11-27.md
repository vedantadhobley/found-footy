# ESPN domestic matchweek research — November 27, 2026

**Result:** no authoritative fixture-specific domestic matchweek was found in
the checked site APIs, Core resource graph, or website/embedded JSON. This
extends META-04's earlier negative coverage; it does not establish absence from
every possible ESPN surface. No parser, frontend, fixture row or production
configuration changed. No paid provider, media or model call ran.

The subsequent provenance pass below verifies that concrete earlier numbered
bylines predated native ESPN storage and were preserved/restored legacy facts.
It finds no demonstrated sudden removal of those matchweeks from ESPN. It also
separates four older MLS blanks whose stage facts are available upstream.

## Question and controls

The user reports recurring blank fixture bylines and requests investigation.
The [preceding diagnosis](../../espn.md#domestic-byline-diagnosis--november-27)
verifies fresh stored/public domestic blanks, while MLS playoff labels work.

| Competition | ESPN fixture | Match |
|---|---|---|
| EPL | `401879225` | Nottingham Forest–Chelsea |
| Bundesliga | `401884720` | Werder Bremen–Borussia Mönchengladbach |
| Ligue 1 | `401876392` | Brest–Paris FC |
| LaLiga | `401882791` | Levante–Racing Santander |
| Serie A | `401875004` | Venezia–Bologna |
| Turkish Super Lig | `401888240` / `401888241` | Rizespor–Kasımpaşa / Alanyaspor–Konyaspor |

MLS `401933727` remains a positive stage-label control, not proof of domestic
matchweek coverage. No matchweek is inferred from dates, games played or IDs.

## Site and site-web APIs

Twelve public GETs covered daily scoreboards for all six domestic competitions,
EPL/Bundesliga on both hosts, EPL summaries on both hosts, Forest's fixture-mode
2026 schedule, and the bare site-API EPL league route. The last returned 404;
the other eleven returned HTTP 200. Representative primary responses:

- [EPL scoreboard](https://site.api.espn.com/apis/site/v2/sports/soccer/eng.1/scoreboard?dates=20261127&limit=100)
- [EPL site-web scoreboard](https://site.web.api.espn.com/apis/site/v2/sports/soccer/eng.1/scoreboard?dates=20261127&region=us&lang=en&limit=100)
- [EPL fixture summary](https://site.api.espn.com/apis/site/v2/sports/soccer/eng.1/summary?event=401879225)
- [Forest upcoming schedule](https://site.api.espn.com/apis/site/v2/sports/soccer/eng.1/teams/393/schedule?season=2026&fixture=true&limit=100)

Calendars use `calendarType=day` and contain dates, not numbered rounds.
Domestic season titles have no matchweek suffix. Recursive sporting field and
explicit-label checks found no assignment for the controls. Forest's season
also exposes `half=1`; that is not a matchweek.

Two future Forest fixtures carry Matchweek 25/28 in ticket descriptions. Those
are commercial listing text for different fixtures, not general coverage or a
validated sporting field. Do not promote them into an automatic round source.

Responses, URL/status metadata and SHA-256 hashes for this branch are private
under `/tmp/found-footy-matchweek-research.dDmEBC/`, not a durable archive.
Captures were reused locally rather than repeating earlier HTTP requests.

## Core fixture-linked resource graph

Twenty public GETs, all HTTP 200, checked the EPL/Bundesliga/Ligue 1/LaLiga
events and embedded competitions, their eight linked season/type resources,
four week collections and two scoped group chains. Each fixture's own references
establish `seasons/2026/types/1`; the type path was not assumed.

Numeric season-type values EPL `14308`, Bundesliga `14358`, Ligue 1 `14252`,
LaLiga `14357` identify full-season records, not matchweeks. No week/round
assignment was found in the checked event/season/type documents. All four
`weeks` collections returned `count=0`, `pageCount=0`, `items=[]`:

- [EPL weeks](https://sports.core.api.espn.com/v2/sports/soccer/leagues/eng.1/seasons/2026/types/1/weeks?lang=en&region=us&limit=100)
- [Bundesliga weeks](https://sports.core.api.espn.com/v2/sports/soccer/leagues/ger.1/seasons/2026/types/1/weeks?lang=en&region=us&limit=100)
- [Ligue 1 weeks](https://sports.core.api.espn.com/v2/sports/soccer/leagues/fra.1/seasons/2026/types/1/weeks?lang=en&region=us&limit=100)
- [LaLiga weeks](https://sports.core.api.espn.com/v2/sports/soccer/leagues/esp.1/seasons/2026/types/1/weeks?lang=en&region=us&limit=100)

These were bounded shape probes; documents did not advertise a weeks reference.
EPL/Bundesliga group collections each contain one full-season group, not rounds.
Response-body hashes for this independently inspected branch were not archived
by the main agent; URLs, statuses and findings are recorded here.

## Website and embedded application data

Ordinary public GETs now succeed without bypassing a challenge. Seven page GETs
returned HTTP 200 after four web-tool fetch failures. US/Brazilian EPL,
UK/Brazilian Bundesliga, US Ligue 1 and Argentine LaLiga pages were inspected,
including JSON parsed from `window['__espnfitt__']`:

- [US EPL match](https://www.espn.com/soccer/match/_/gameId/401879225/nottingham-forest-chelsea)
- [UK Bundesliga match](https://www.espn.co.uk/football/match/_/gameId/401884720/werder-bremen-borussia-monchengladbach)
- [US Ligue 1 match](https://www.espn.com/soccer/match/_/gameId/401876392/brest-paris-fc)
- [Argentine LaLiga match](https://www.espn.com.ar/futbol/partido/_/juegoId/401882791/levante-racing-santander)

No current-fixture matchweek/day/round label was found in the inspected text or
scoped gamepackage metadata. `gmStrp.seasonType` contains opaque season IDs.
`lstFvGms` embeds prior cup fixtures with Fourth Round / 4a Rodada and Copa del
Rey/DFB round labels. Those name different fixture IDs and competitions and
cannot label the current game. This closes the previously unverified website
branch for these controls only.

## Historical provenance: did ESPN supply the earlier numbers?

The user correctly recalls visible numbered bylines. A retained production
snapshot at **November 18, 21:42:13 UTC**, before the November 20 source cutover,
already contains:

| Canonical fixture | Stored before native cutover | Verified later provenance |
|---|---|---|
| Bayern–Köln `1575221` | `Regular Season - 10` | Preserved into November 20 REST. |
| Troyes–Le Havre `1552827` | `Regular Season - 11` | Cleared, then restored from the old snapshot. |
| Athletic–Espanyol `1570454` | `Regular Season - 13` | Cleared, then restored from the old snapshot. |
| Newcastle–Arsenal `1557475` | `Regular Season - 11` | Cleared, then restored from the old snapshot. |

The snapshot records `native_storage_present=false`. The repair input explicitly
identifies the restored fixtures as `origin_source=api-football` and names its
evidence as the retained November 18 snapshot. The approved November 20
**23:46:05 UTC** operation restored 34 old rounds; it did not acquire matchweeks
from ESPN. See the [repair receipt](../../operations/espn-resume-preparation-2026-11-20.md#metadata-data-repair).
This is the provenance of those concrete labels, not a claim that no other
ESPN surface ever exposed a matchweek.

Saved November 20 ESPN summaries for the same German, French and Spanish
fixtures have generic season titles and no header round/week/stage field.
Newcastle's independently retained November 18/19/20 summaries do too.

Earlier October 23 evidence supplies another comparison. Retained EPL
`401879263` and Bundesliga `401884761` summaries, including the alternate
site-web German response, already have generic season titles and no explicit
header round field. Two fresh GETs for those exact old fixture IDs returned
the same metadata shape on November 27. Bodies differ; this compares header
meaning, not byte-identical live responses or all conceivable metadata paths.
No examined capture demonstrates a numbered round being removed by ESPN.

A scoped production read for kickoffs November 15–29 corroborates the split:
all **33 API-Football-origin domestic fixtures** have numbered regular-season
rounds; none of **76 ESPN-origin domestic fixtures** do. All 33 checked native
UEFA club fixtures carry League Phase; nine of thirteen native MLS fixtures
carry explicit conference rounds. Origin alone is not field-level provenance;
the saved pre-cutover/repair evidence establishes the concrete examples above.

Historical evidence remains under the existing private
`data/found-footy/provider-cutover-review-2026-11-18/` tree. Verified SHA-256:

| Artifact | SHA-256 |
|---|---|
| `production-snapshot.json` | `5dc261d2de71c72eb18761c9bba8c9183383cc8343cadbd0c038ec6792a05bf0` |
| `metadata-data-repair-2026-11-20/repair-input.json` | `77af6bb9701335c23a3d485341e907ea21b4cfd7992e272f29586eb5c58c0573` |
| `metadata-data-repair-2026-11-20/production-receipt.json` | `0361d3c3c6f267ad264801829cafc400b39a6d8be0a861ca63251b9fbad9448c` |

The October source captures are in the exported Box Seat evaluation evidence,
not a runtime dependency. The two fresh comparisons and their source hashes
are private under `/tmp/found-footy-espn-provenance.F6dKUx/`. No original
API-Football HTTP response was inspected; attribution rests on preserved
production state, creation provenance and the explicit repair record.

## Available but unfilled: older MLS stages

Four completed native fixtures still have blank rounds: Nashville–Cincinnati
`1649979`, Chicago–Charlotte `1649980`, Vancouver–Salt Lake `1649981`, and
St. Louis–LAFC `1649986`. Four fresh exact summary GETs returned HTTP 200 and
explicit Eastern/Western Conference Playoffs - Round One season-title suffixes.
Their native IDs are `401933731`, `401933730`, `401933729`, `401933728`.

These are available source facts, not the domestic matchweek gap. They finished
before the stage-label rollout and remain unfilled in the retained completed
rows. The blank-fill helper can store verified facts when ordinary acquisition
visits an eligible exact authority; it is not an automatic rescan of all history.
A targeted historical fill/publication still requires explicit approval. The
fresh source bodies/hashes are in the private provenance directory above; no
repair was performed.

## Broader ESPN data: used, unused and uneven

Current code review and retained actual summary/rich-checkpoint evidence show:

| Data | Current use / opportunity | Limit |
|---|---|---|
| Match/team/player/play IDs; scores, phases, clocks | Native runtime already uses these; stable play IDs improve incident identity. | Actor/clock facts can remain unknown. |
| Provisional goals, explicit withdrawal/correction | Native confirmation/reconciliation already uses mapped source evidence. | Not every absent play is an explicit VAR withdrawal. |
| Role-bound scorer/assist and second-yellow evidence | Already mapped into canonical events and public presentation. | Assist coverage varies; generic red does not prove a straight red. |
| Per-incident score-after and collection order | Decoded/retained as `score_after` / `source_order`, not used by current public score/order derivation. | Requires source-aware correctness/correction work, not direct unchecked pass-through. |
| Team abbreviation/short name | Present in retained ESPN responses but dropped by normalized team ID/display-name projection. | Potential search/scorebug context, not a universal alias dictionary. |
| Header/free-kick/volley; saved versus missed penalty | Raw source subtype retained; public vocabulary intentionally coarser. | Presentation choice, not missing access. |
| Team/per-shot xG, shot geometry, momentum | Verified in richer Gamecast/Fastcast evidence; not exposed by current normalization/public API. | Not universal, not recovered by switching summary hosts, and momentum is not calibrated goal probability. |
| Rosters, formations, venue, attendance, statistics, broadcasts | Available in some retained documents, outside current public product contract. | Completeness varies by league and match phase. |
| Native videos | Enabled through the existing validated candidate pipeline. | Binding, availability, geography, device, premium and expiry constraints remain. |

This is a refreshed inventory, not a proposal to add every field. Current
adapter decoding, source-storage and public-presentation code were checked;
old audit findings already fixed are not reopened as new bugs. Stable IDs,
explicit roles and native incident correction are already deployed benefits.
Source score/order and optional team abbreviations are concrete future
opportunities; xG/momentum are separate product scope. Preserve unknown versus
zero and raw source identity before introducing derived semantics.

## November 28: competition calendar follow-up and claim boundary

The user challenged the stronger conversational claim that ESPN does not have
the data. That claim is not established: this research finds no usable public
source in the inspected surfaces, not the contents of ESPN's internal systems
or every route. Keep unknown acquisition separate from universal absence.

Fourteen additional public GETs checked ten API controls and four US/Brazilian
competition schedule pages. No paid requests or production mutations ran.

- EPL/Bundesliga Core `/calendar?dates=2026` returned four calendar references
  scoped to 2025. The date parameter did not establish the intended season;
  those generic references are not authoritative 2026 round evidence.
- Explicit EPL `/seasons/2026/types/1/calendar` returned the correct 2026
  `ondays`, `offdays`, `blacklist`, `whitelist` references. Its
  [ondays calendar](https://sports.core.api.espn.com/v2/sports/soccer/leagues/eng.1/seasons/2026/types/1/calendar/ondays?limit=100)
  and whitelist both declare `type=day`, list fixture dates, and contain one
  full-season section entry. No numbered domestic rounds were found.
- Adding `weeks=true` to the two generic calendar routes returned HTTP 404;
  an endpoint catalog's generic parameter list is not verified soccer support.
- EPL scoreboard `week=1` and `week=99` both returned empty inventories for
  November 27, while the no-week control returned fixture `401879225`. This
  demonstrates a query-behavior difference, not a discovered matchweek or
  proof that the parameter is ignored. Do not assign rounds from this probe.
- [US EPL](https://www.espn.com/soccer/schedule/_/league/eng.1/date/20261128)
  and Bundesliga schedule pages and their Brazilian equivalents returned HTTP
  200. Visible text and `__espnfitt__.page.content` show day calendars, dates
  and date-keyed event groups, including the target fixture IDs. No matchweek
  selector or explicit sporting round field was found. `seasonType` and
  `isDaily` are not labelled matchweek numbers. Localization does not turn date
  grouping into a football round.

API responses, URLs and hashes are private under
`/tmp/found-footy-espn-calendar.Mwj9dJ/`. The website branch was independently
inspected without access-control workarounds; raw page bodies were not archived
by the main agent. No round-mapping implementation changed.

## November 28: fixture-to-matchweek mapping pass

The next pass checked exact Core competition resources, season event
collections, plausible scoreboard week controls, and the JavaScript actually
loaded by ESPN's competition schedule page. It found no ESPN-only mapping.
It did find an explicit supplementary Premier League source, described below.

### Additional ESPN controls

- Exact [EPL competition](https://sports.core.api.espn.com/v2/sports/soccer/leagues/eng.1/events/401879225/competitions/401879225?lang=en&region=us)
  and Bundesliga `401884720` competition resources returned HTTP 200. Neither
  contained week, round, stage or matchday fields. The group reference was
  still the already-inspected unscoped `groups/1` resource.
- Core `/seasons/2026/events` returned 404 for both leagues. The scoped
  `/seasons/2026/types/1/events?limit=100` collections returned 200 and total
  counts of 380 EPL / 306 Bundesliga events. The fetched first pages contained
  event references, not round assignments. Adding `week=1`, `week=99`, or
  `dates=20261127` returned byte-identical bodies to the respective unfiltered
  Core collection. These query forms do not expose a mapping there; they do
  not establish the behavior of every ESPN endpoint.
- The daily EPL scoreboard control returned `401879225`. Adding each of
  `week=10`, `11`, `12`, `13` returned empty results. A season-wide
  `dates=2026&seasontype=1&week=12` scoreboard was empty too. The independently
  verified Premier League matchweek below is 12, so even that specific positive
  candidate did not retrieve the known fixture through ESPN's week selector.
- The current ESPN schedule page and seven of its actual linked script assets
  were inspected. In the [generic schedule parser](https://cdn1.espn.net/fitt/1a1f4db8bbf0-release-11-19-2026.2.0.6074/client/espnfitt/1224-b22ce120.js),
  module `347412` sets `weekNumber` from the requested route's `week` parameter;
  `weekLabel` uses a supplied season week list. The fetch path distinguishes
  day-based and week-based calendars. Soccer's inspected parser adds notes and
  odds behavior, not fixture-to-matchweek extraction. A forced `/week/N` URL is
  therefore not evidence that returned soccer fixtures belong to N.

Private raw responses and hash metadata:

| Branch | Temporary capture | Verification |
|---|---|---|
| Core resources and query controls | `/tmp/found-footy-espn-core-map.064QnQ/` | Twelve bodies; manifest SHA-256 `9d4a4d1c3100029c5363eedc6124d7af45e73d3b2390adf77d5157d2812b9d4d`. |
| Scoreboard week controls | `/tmp/found-footy-espn-mapping.Jsbdki/` | Six bodies; URL/status/body hashes in `week-filter-report.json`. |
| Schedule client assets | `/tmp/found-footy-espn-schedule-assets.t4Wkgq/` | Per-asset metadata; generic parser SHA-256 `fd95d0a289019be724a8e7728182c7783301300fe3699e8c76f5d43efb35352d`. |

These temporary captures are not a durable archive. No paid provider, media,
model or production mutation was used.

### Positive supplementary control: official Premier League data

The official Premier League's public fixture service exposes an explicit
`matchWeek`. This is a different provider, not a hidden ESPN field.

An ordinary unauthenticated [official fixture query](https://sdp-prem-prod.premier-league-prod.pulselive.com/api/v2/matches?competition=8&season=2026&kickoff%3E=2026-11-27&kickoff%3C=2026-11-28&_limit=20)
returned HTTP 200 and one exact control:

| Fact | ESPN scoreboard | Official Premier League |
|---|---|---|
| Fixture ID | `401879225` | `2645313` |
| Season | `2026`, 2026–27 | `2026` |
| Home / away | Nottingham Forest / Chelsea | Nottingham Forest / Chelsea |
| Kickoff | `2026-11-27T20:00Z` | `2026-11-27 20:00:00`, GMT / Europe-London |
| Result | 3–2 | 3–2 |
| Matchweek | Not found in checked fields | `matchWeek: 12` |

This establishes a verified supplementary match for this fixture. It is not a
general team-identity resolver. A second
[season query](https://sdp-prem-prod.premier-league-prod.pulselive.com/api/v2/matches?competition=8&season=2026&_limit=500)
returned HTTP 200 with 100 distinct Premier League 2026 fixtures, all with an
integer `matchWeek`, spanning weeks 1–10. The service capped the requested limit
at 100 and supplied a next-page cursor. No further pages were requested; this
does not establish complete season or other-league coverage.

The date-filtered raw response is private under
`/tmp/found-footy-pl-round-control.T2dra0/`, SHA-256
`f47889396a687710b747655098f6d33f67f3160985278fd40baf77685d7db21d`.
The season response is under `/tmp/found-footy-pl-round-season.b1US3r/`, SHA-256
`fbfa2a9ea001eeee8291441f5825edc4caf742ee72619477f0fb2f4e85204e17`.

If supplementary metadata is selected, match competition/season and explicitly
mapped oriented teams, use kickoff as validation rather than deriving a round,
and retain the source fixture ID and field provenance. Reject ambiguous joins;
do not assume name strings or kickoff alone are durable identity. Access and
stability, pagination, postponed/rescheduled fixtures and equivalent sources
for the remaining competitions still need review. No integration, database
fill, schema change or deployment was performed.

## November 28: dynamic knockout-round controls

The user asked whether ESPN's Champions League knockout and domestic cup rounds
can supply bylines dynamically. Six ordinary public GETs checked three dated
scoreboards and one exact summary from each. All returned HTTP 200:

| Competition / fixture | Explicit summary `header.season.name` | Other scoped evidence |
|---|---|---|
| [UCL, Club Brugge–Aston Villa `733145`](https://site.api.espn.com/apis/site/v2/sports/soccer/uefa.champions/summary?event=733145) | `2024-25 UEFA Champions League, Round of 16` | Competition `series[].title=Round of 16`, `leg.value=1`, `leg.displayValue=1st Leg`; scoreboard season slug `round-of-16`. |
| [FA Cup, Mansfield–Arsenal `401861587`](https://site.api.espn.com/apis/site/v2/sports/soccer/eng.fa/summary?event=401861587) | `2025-26 English FA Cup, Fifth Round` | Scoreboard season slug `fifth-round`. |
| [German Cup, Hamburg–Frankfurt `401916920`](https://site.api.espn.com/apis/site/v2/sports/soccer/ger.dfb_pokal/summary?event=401916920) | `2026-27 German Cup, Second Round` | Scoreboard season slug `second-round`. |

These are explicit fixture-bound sporting facts, not a manually maintained
round table or an inferred ordinal. The existing `decodeSeasonStage` accepts
each inspected summary's exact season year, league name and stage suffix;
`PresentRound` preserves that source label. Initial schedule, exact refresh and
live decoding already share this path. This code review establishes supported
parsing, not the current public state of these historical fixture rows.

The current round projection does not append the separately available leg.
Adding a leg to public bylines would be a distinct presentation-contract choice.
This finding also does not establish numbered league-phase matchdays or
domestic matchweeks: an explicit `Round of 16` knockout stage is different from
the missing ordinal inside a regular season. Counting a team's fixtures or
elapsed calendar weeks cannot recover that ordinal reliably after postponements
or make-up games. No such inference was implemented.

Raw bodies, URLs, statuses and SHA-256 metadata are private under
`/tmp/found-footy-espn-knockout-rounds.AcvOzu/`. No production mutation, paid
request, media download, model call or runtime code change ran.

### Competition identity versus fixture stage

Retained exact ESPN summary headers also expose `league.isTournament`: false
for the checked EPL `401879263`, Bundesliga `401884761` and MLS `401933731`;
true for UCL `733145` and FA Cup `401861587`. Competition identity is known
even when its fixture's numbered round is not. The current normalized
`football.Competition` and public league DTO do not carry this flag.

This supports researching an ESPN-backed generic `League match` byline instead
of a season fallback for appropriate unknown-round fixtures. It does not prove
`Regular Season`: the MLS playoff control still has `isTournament=false`, while
its explicit season title names a playoff round. Explicit fixture stages must
take precedence over broad competition classification. No fallback contract or
new field was selected or implemented by this read-only check.

## Consequences and next choice

**Disposition, November 28:** the user parked matchweek sourcing to resume
Twitter acquisition-cost work under FF-114. No generic byline fallback,
supplementary provider integration or production repair was selected. Preserve
these findings for a later metadata decision; they are not a dependency of the
live-search work.

Preservation, explicit-stage parsing and horizon-free metadata refresh remain
valid fixes. New ESPN fixtures still lack an acquired domestic matchweek.
Frontend refresh, redeployment or schema changes cannot create that fact.
Existing tests permit unknown rounds and do not establish nonblank bylines.

Two product paths remain, neither selected or implemented here:

1. Keep ESPN-only football data and choose a truthful backend display fallback,
   such as the known season, when no round exists. Do not store a season as an
   acquired matchweek or silently relabel unknowns.
2. Supplement only round metadata from another verified source. The official
   Premier League control above proves an explicit round and one exact ESPN
   fixture match; other leagues remain unverified. This needs provenance and
   season/competition/oriented-fixture matching, not replacement of ESPN live
   data or revival of API-Football. Access, stability and general mapping
   quality still require review before integration.

Do not derive Matchweek N from calendar dates, schedule array position or team
appearance counts. Postponements, make-up games and uneven schedules make those
different facts. Additional integration or a fallback contract needs an explicit
decision; current production behavior is unchanged.
