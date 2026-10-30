# ESPN provider and enrichment evaluation — October 23, 2026

**Disposition:** research and a completed isolated weekend trial, not an upstream
migration. See the [weekend results](./espn-weekend-results-2026-10-26.md) and
[recorder runbook](../../../tools/provider-evaluation/README.md).
Track remaining work as `AUD-PROVIDER-ESPN` in [the issue register](../../todo.md).
The existing local FF-038 Twitter changes remain separate and undeployed.

## Scope and evidence

Reviewed the operator-supplied Box Seat export `provider-evaluation-2026-10-23`:
`HANDOFF.md`, historical replacement/chance-data notes, original recordings,
JSON reports and the archived Go comparison/normalization/Fastcast source.
These are private operator artifacts, not redistributed vendor exports.
Cross-project ownership routes through the [operator context](../../../AGENTS.md#cross-cutting-context).

Performed fourteen bounded, unauthenticated public HTTP GETs at approximately
2026-10-24 00:14–00:16 UTC, October 23 in the operator's timezone. Thirteen
returned 200; the historical Fastcast message-140 checkpoint returned 404.
Downloads used connection/total/size bounds, no automatic retries or redirects,
and no cookies. No paid-provider requests, continuous collector, inference,
Twitter requests, canonical database writes or production changes occurred.
Raw probe payloads are temporary local evidence, not committed files.

This establishes current endpoint responses and retained schema examples. It
does not establish comprehensive coverage, source latency, an upstream support
contract, unlimited request allowance or approved replacement.

## Verified public surfaces

Site paths below use `https://site.api.espn.com` unless stated otherwise.

| Surface | Verified request | Result and Found Footy relevance |
|---|---|---|
| Date-wide fixtures | `/apis/site/v2/sports/soccer/all/scoreboard?dates=20261023&limit=1000` | 106 events. Identity, kickoff, teams, status, score and selected incident details. Candidate input to tracked-team discovery, not proof every covered competition was returned. |
| Competition fixtures | `/apis/site/v2/sports/soccer/uefa.champions/scoreboard?dates=20261020&limit=1000` | Nine events, including Liverpool with team ID 364. Competition-specific discovery can be checked against the date-wide inventory. |
| League membership | `/apis/site/v2/sports/soccer/eng.1/teams?limit=1000` | Twenty teams. Provides names, short names, abbreviation, source IDs and logos. Replaces one part of current-season tracked-team seeding, subject to season/rollover validation. |
| Club identity | `/apis/site/v2/sports/soccer/all/teams/364` | Liverpool, `defaultLeague.slug=eng.1`, abbreviation `LIV`, nickname `Reds`, source UID. Useful presentation/search inputs, not a complete multilingual alias dictionary. |
| Cross-competition upcoming fixtures | `/apis/site/v2/sports/soccer/all/teams/364/schedule?fixture=true` | 37 scheduled fixtures across `eng.1`, `eng.league_cup` and `uefa.champions`. Directly supports the current club-across-competitions product requirement in this sample. |
| League-only schedule | `/apis/site/v2/sports/soccer/eng.1/teams/364/schedule?fixture=true` | 31 upcoming EPL fixtures. Omitting `fixture=true` returned seven completed EPL results in the probe; do not confuse that default response with the full upcoming schedule. |
| Squad roster | `/apis/site/v2/sports/soccer/eng.1/teams/364/roster` | 34 athletes, identity/name/short name, position, jersey/profile/status data, coach and season. Squad membership is distinct from the match's starting lineup. |
| Match summary | `/apis/site/v2/sports/soccer/all/summary?event=401884761` | Header, key events, commentary, match rosters, box score, standings, form, news and optional video/odds sections. Rich xG/momentum/entity sections were absent. |
| Standings | `/apis/v2/sports/soccer/eng.1/standings` | Twenty entries. Note the different path: this probe used `/apis/v2/`, not `/apis/site/v2/`. |
| Competition catalog | `https://sports.core.api.espn.com/v2/sports/soccer/leagues?limit=1000` | 220 references with explicit pagination metadata. Includes current tracked domestic leagues, MLS, Turkey, cups, friendlies and international competitions; catalog presence does not prove equal incident quality. |
| International metadata | `https://sports.core.api.espn.com/v2/sports/soccer/leagues/fifa.friendly?lang=en&region=us` | Current season/type references and competition identity. This verifies a discovery surface, not national-team fixture completeness. |
| Rich Gamecast page | `https://www.espn.com/soccer/match/_/gameId/401884761` | Public HTML contains a structured `window['__espnfitt__']` state. Current completed-game state still has 31 shot-map entries, 101 momentum samples and team xG 1.547/2.598. Parse data, never execute downloaded JavaScript. |

Primary examples: [all-competition Liverpool schedule](https://site.api.espn.com/apis/site/v2/sports/soccer/all/teams/364/schedule?fixture=true),
[match summary](https://site.api.espn.com/apis/site/v2/sports/soccer/all/summary?event=401884761),
[Gamecast](https://www.espn.com/soccer/match/_/gameId/401884761), and
[competition catalog](https://sports.core.api.espn.com/v2/sports/soccer/leagues?limit=1000).

The all-soccer scoreboard has sparse top-level league metadata in this sample.
Do not assume each event includes a full named competition object. The date
response also spans UTC kickoff dates; retain kickoff instants and verify date
semantics rather than treating the request date as the fixture's UTC date.
These discovery alternatives are not a decision to fetch every club schedule
at live cadence.

## Rich data and live transport

The plain summary and richer Gamecast/Fastcast document are different schemas.
Switching summary hosts alone did not expose the rich sections in the retained
campaign. Rich checkpoints resolve `$key` references through `entities`;
participants and competition metadata must be resolved, not guessed from array
order or display names.

The archived collector discovers the public Fastcast WebSocket service and
subscribes to `gp-soccer-<league>-<event>` on profile 12000. Checkpoints establish
state; replay/live messages carry versioned compressed JSON patches. It handles
application heartbeat separately from WebSocket ping/pong and reconstructs a
bounded document with patch `copy` support. This is observed ESPN web-client
behavior, not a stability guarantee.

The retained message-140 checkpoint was readable earlier in the campaign but
returned 404 in this review. A versioned checkpoint URL is not a permanent
latest-state endpoint or reliable historical archive. Discover current state,
verify continuity, and obtain a fresh baseline after a gap. Completed rich
data remained available in the current Gamecast page, but that does not prove
the same live/history delivery contract for every match.

## Required incident semantics: concrete findings

### Own-goal ambiguity was a comparison-parser limitation

In the Italian rich report, play `54104823` is an explicit own goal at 90+4:

- `team.$key=4007` resolves to Monza, the beneficiary.
- Participant type `own-goal` points to Nathan Patterson, athlete `271191`.
- His athlete team is `239`, Torino.
- The play supplies `homeScore=3`, `awayScore=2` and `scoringPlay=true`.

The archived normalizer deliberately clears own-goal side and does not accept
the `own-goal` actor role. The source supplied the event; those audit rows are
not evidence of an omitted ESPN goal. This is one verified convention, not a
universal assumption for every competition.

The final raw-payload replay corrects the initial baseline interpretation too:
both first-arrival records have `baseline=false`, with preceding live updates.
The old normalizer's transient unknown phase created a false live-entry
exclusion. After phase correction, the own goal is eligible at +25.349 seconds
ESPN-minus-Found-Footy. Original timestamps, recorded errors and transport
baseline flags remain unchanged; this does not recover missing packets.

### A generic live status was also lost during normalization

England's `STATUS_IN_PROGRESS` included `state=in`, period 1, display period
`1st` and a 31-minute clock. The archived phase switch did not map this value,
creating 58 unknown-phase observations. Preserve explicit raw phase context
and test composite mappings; unknown mapping is not absent upstream data.

### Stable IDs do not eliminate provisional state or later revisions

German play `54102429` was observed as `temp-goal`, with no participants,
`scoringPlay=false` and no key-event membership. About 30 seconds later the
same ID became `goal---header`, with a scorer and `scoringPlay=true`; an assist
arrived about another 30 seconds later. Another goal gained its assist about
40 seconds after initial observation, with a one-second numeric clock change.

These examples are useful for explicit source-ID mapping and mutable metadata.
They do not prove identity stability through withdrawals, reappearance or all
postmatch corrections. A provisional play must not become a confirmed clip job
merely because its slug contains `goal`.

### Clock fields require normalization, not integer division

The own goal has `clock.displayValue="90'+4'"`, period 2 and numeric
`clock.value=5400`. Dividing that number by sixty loses the four added minutes.
Another goal displays `51'` with numeric 3015 seconds. Preserve raw clock,
period and ordinal event minute separately and translate into Found Footy's
elapsed/extra contract with regression cases. Do not change the OCR evaluator
or infer a period from the expected goal to cover an adapter error.

### Cards and penalties still need real coverage evidence

A historical plain-summary sample contains Kevin Danso's direct red at 17',
ID `53891697`. Rich yellow-card participants use `yellow-carded`; ordinary
goals use `scorer`/`assister`. Role mapping is event-specific. The retained
four-match rich cohort contains no second-yellow dismissal or missed in-play
penalty. Synthetic parser branches are not provider coverage proof. Shootout
attempts must remain distinct from the missed in-play penalties we search.

## Optional enrichment

Values below come from final retained rich snapshots, not competition-wide
coverage claims. Home/away orientation resolves through competitor identities.

| Sample | Team xG home/away | Plays with xG and xGOT | Momentum samples | Match roster |
|---|---|---:|---:|---|
| England `401879253` | 0.456 / 2.313 | 24 | 102 | 11 starters + 9 bench per side |
| Germany `401884761` | 1.547 / 2.598 | 31 | 101 | 11 starters + 9 bench per side |
| Italy `401874957` | 1.222 / 0.579 | 24 | 98 | 11 starters; 13/15 bench |
| Turkey `401888268` | Absent | 0 | Absent | 11 starters + 10 bench per side |

Useful fields and possible product features:

- **Lineups, bench and formation:** `rosters[].formation`,
  `.roster[].starter`, `.jersey`, `.formationPlace`, `.position`, `.athlete`,
  `.subbedIn`, `.subbedOut`, `.stats`. A fixture details view could show these
  without starting additional clip searches.
- **Team statistics:** all four rich samples include 28 box-score metrics per
  side, including shots, saves, possession, corners, passes, cards and fouls.
  Grouped attack/pass tables offer box touches, big chances, recoveries and
  related counters where present. Keep metric units and scope explicit.
- **Team xG:** `teamStatistics.categories[].statistics[]`, keyed by
  `statistic.$key`, includes `expectedGoals`, open-play/set-play splits and
  on-target xG. Values live in `left.value`/`right.value`; resolve competitor
  references before assigning a side. Selected-player leader xG is not a team
  total. xGOT is a distinct provider metric.
- **Shot maps and shot quality:** `entities.plays[id].fieldStart`, `.fieldEnd`,
  `.goalPosition`, type/outcome and `attributes[label=xG/xGOT].displayValue`.
  Geometry units/orientation need validation before drawing or deriving
  distances. Per-shot xG values are rounded strings in these examples.
- **Momentum:** `momentum[].netMomentum`, `.clock`, `.team.$key` could support
  a match-interest timeline. Its formula/calibration is unknown; do not label
  it goal probability or assume it predicts a future chance.
- **Richer highlights:** unique saves, shots, woodwork or other explicit plays
  could later become searchable clip events. A cumulative xG increase is not
  an incident ID or proof of one chance; keep this out of initial migration.
- **Match context:** standings, form, head-to-head, venue/attendance, broadcasts,
  squad/player profiles, news and optional media/odds sections are additional
  surfaces. Inclusion of a `videos` field does not establish usable goal clips
  or replace the existing Twitter source.
- **Names and abbreviations:** team names/short names/nicknames/abbreviations
  and athlete full/short names could improve search inputs and future scorebug
  team checks. They do not solve every language, nickname or ambiguous acronym.

Turkey's rich sample genuinely lacks optional shot/xG/momentum detail while
still supplying goals, cards, substitutions, rosters and aggregate shots.
Missing is not zero. Optional enrichment must not gate basic clip coverage.

## Why an immediate cutover is not yet safe

The current narrow fetcher interfaces still expose API-Football fixture,
status, event-detail and failure types. The domain also imports those enums.
Fixture/team/player IDs are persisted provider integers; team/player IDs feed
event natural keys and tracked-team/alias records. ESPN's integers are a
different namespace. Preserve existing canonical fixture/event/share links
through reviewed mappings rather than directly replacing IDs.

The provider-health store is current-provider/singleton state. Existing health
causes and baselines cannot silently become ESPN history. Rich patch arrival is
not a debounce poll or an absence vote; reconstruct complete validated state
and preserve the intended voting cadence. An omitted inventory, failed patch
or new baseline is not an empty fixture.

Public REST/NATS presentation, canonical event UUIDs, Twitter discovery, OCR,
deduplication, media storage and playback need not change if the provider
normalization and identity boundary preserves their contracts. This is not a
reason to rewrite the entire application or create a shared sports platform.

## Recommended parallel trial

1. Reuse the exported comparison tool and recordings. Fix normalization in a
   separately owned working copy: diacritics with unique pairing, own-goal
   beneficiary versus actor, generic live phases, provisional plays, clock
   conventions and delayed attribution. Never rewrite original observations
   or reports. Retain source IDs/versions and unknown fields.
2. Add a bounded read-only collector for selected, explicitly paired fixtures.
   Consume Found Footy's existing HTTP/NATS surface directly; independently
   observe ESPN Fastcast plus infrequent discovery/summary snapshots. Use a
   capped declared container, bounded duration/output and fresh output location.
   No canonical DB writes, NATS publication, Temporal worker, Twitter, model or
   Garage access. Do not run the saved October campaign's old schedule as-is.
3. Start before kickoff and retain the one-hour postmatch observation window.
   Compare whole inventories, first incident/scorer/assist arrival, IDs,
   corrections, phase/clock, gaps/reconnects, throttling, request counts and
   bytes. Include current tracked leagues, cups, nationals and lower-coverage
   fixtures. Historical rare-event examples prove schema, not live latency.
4. Keep recovery baselines/historical events out of new-event timing. Compare
   actual delivered paths honestly. Found Footy's public `last_polled_at` is
   cycle ordering, not provider response time; use evidence from the existing
   paid collection if finer timing is required, not extra paid API calls.
5. Replay normalized recorded timelines through existing reconciliation tests
   against disposable state and side-effect sinks. Check three-poll event
   debounce, corrections/removals/reappearance, own-goal scoring, completion
   grace and hypothetical search inputs without issuing searches.
6. Decide required-scope parity and acceptable delay explicitly, then propose
   the smallest identity/adapter migration and reversible rollout. Scorer,
   correction and discovery parity matter more than a latency median alone.

Found Footy's existing `PROVIDER_INTEGRITY_MODE=shadow` is **not** this isolated
trial: it still applies ordinary production writes and downstream effects.
Do not feed ESPN into production reconciliation as a comparison shortcut.
The user subsequently approved a bounded weekend collection after the access
and terms caveat was explained. The isolated recorder and exact fixed cohort
are declared in the linked runbook; this does not approve a provider cutover.

## Weekend trial launch — October 24, 00:51 UTC

Thirteen recorders are armed with `identities_verified=true`, using image
`found-footy-provider-evaluation:b5083c2d4bf9ba1f`, image ID
`sha256:1cf12be83c49dd53d7a81e5e32fda29ec4ea8b12c7533c47fa75dd7f53aa560c`.
Each runtime's image, 256 MiB/no-swap cap, read-only root, single evidence
mount, no published ports and no-restart policy were inspected after launch.
Initial idle memory was approximately 7–8 MiB per recorder. Production's four
application containers remain on `02f071a46fc55c0d77c5a429ec4f0b98f7fd3796`,
with their existing five-day uptime; none was recreated or reconfigured.

The fixed cohort starts ten minutes before kickoff and records four hours per
fixture. First start: October 24, 10:20 UTC; final stop: October 26, 04:50 UTC.
This covers seven domestic leagues, not every weekend fixture or every event
kind. The last MLS fixture starts Sunday evening in the operator's timezone.
Do not call the windows complete until terminal logs, reports and gaps are
reviewed after collection.

Private evidence lives under the newly created operator data directory
`data/found-footy/provider-evaluation-2026-10-24`; `launch.json` records exact
source hashes, arguments and runtime inspection. Original Box Seat exports
and recordings remain unchanged. No source response is written to canonical
PostgreSQL, NATS, Garage or Temporal, and no extra paid polls, Twitter searches
or inference calls are issued.

Validation passed in the capped builder: source-file inventory and checksums,
patch application, focused offline tests, vet and compilation. Four original
sessions replay to fresh `review-final-*` directories. Their previously unknown
phases normalize without errors while original recorded errors remain errors.
A fifteen-second live component smoke test returned matching three-goal final
inventories through direct Found Footy REST/NATS and ESPN Fastcast, with no
errors; the final image adds only the offline-replay correction and source
inventory guard to that tested live implementation. Every final-image recorder
also passed live REST/NATS and ESPN summary identity preflight before arming.

Replay itself needed a fix: it previously reused stored normalized state,
so it could not validate phase normalization changes. The patched replay
re-normalizes reconstructed successful payloads and preserves original
timestamps, baseline flags and errors. Failed/absent states are not silently
made successful. Historical baseline incidents remain timing-ineligible.

## Endpoint history and support boundary

The current public soccer scoreboard route family was documented in a
[first-hand December 2017 gist](https://gist.github.com/akeaswaran/b48b02f1c94f873c6655e7129910fc3b/revisions).
An independent developer recorded the exact `eng.1/scoreboard` URL through
[browser network inspection in April 2018](https://stackoverflow.com/a/49707899).
These routes are not new within the last year. Their exact initial deployment
date is unknown; long-lived anonymous access is not a service commitment.

ESPN's [official 2012 Developer Center announcement](https://espnpressroom.com/press-release/espn-launches-developer-center-and-api-program/)
describes a separate key-based program with public headlines and partner-beta
scores/schedules. Its later retirement must not be confused with the current
website's anonymously readable feed routes. No published third-party SLA,
rate allowance, schema guarantee or deprecation policy was found for these
routes. A [first-hand June 2026 403 report](https://github.com/ashwin-desikan/metro-power-rankings/issues/9)
also shows that endpoint age does not guarantee access for every client; it
does not prove a platform-wide outage.

[ESPN support](https://support.espn.com/hc/en-us/articles/360035445091-Terms-of-Use)
links to the [Disney terms](https://disneytermsofuse.com/english/). The reviewed
US terms restrict automated access/extraction without permission. The user
accepted this access/terms risk for the bounded comparison; that is not a claim
of permission from ESPN or a legal determination. The recorder stops on HTTP
401/403, honors Retry-After, and does not bypass restrictions. Unclassified
rejected WebSocket handshakes also stop, including indistinguishable 5xx.

## Reliability limits from the retained campaign

Italy records fourteen JSON-patch rejection errors and two WebSocket/idle
timeouts. The failed raw patches are not retained, so these prove collector
failures but not whether ESPN emitted malformed data or the decoder mishandled
it. Preserve bounded sanitized failed-input evidence in a future trial before
assigning the fault. Known Box Seat deployment delivery gaps are not paid-
provider outages.

The original campaign reported six strict automatic pairs, eight including two
reviewed diacritic aliases, split first arrival four each with ESPN later by
median 7.423 seconds. The corrected raw-payload replay adds the own goal:
seven strict pairs, nine with unique diacritic-compatible pairs; Found Footy
arrives first in five, ESPN in four, median ESPN delay 22.415 seconds. Keep
this normalization revision explicit rather than silently changing the old
report. Do not pool separate summary/Fastcast transports, reconstruct historical
first arrivals or turn one matchday into an availability guarantee. ESPN is a
credible replacement candidate; full product parity is not yet established.
