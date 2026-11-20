# ESPN public metadata audit — November 20, 2026

## Scope and evidence

Read-only audit of every field in the public fixture, event, video and search
DTOs, from source acquisition through projection and notifications. This is not
an audit of every field ESPN offers, the video-selection algorithm, or browser
rendering. No application code, production data, schedules or services changed.

Reviewed source: `12e024f0`. Production API and both workers report immutable
release `cc9770313581f8e2dd3b04a348f62bc6a95a8cb5`, with zero restarts at inspection.
The intervening commits change documentation only, so these code traces apply
to that release. Relevant implementation and test references are linked below;
existing tests were inspected, not rerun as new sporting-coverage proof.

Evidence includes the preceding [competition metadata investigation](../../espn.md#competition-metadata-coverage),
ten additional bounded core league GETs, production SQL at 20:38–20:39 UTC,
and the public REST projection for today's three fixtures. Private raw responses,
headers, accepted incident records and checksums are retained under
`data/found-footy/provider-cutover-review-2026-11-18/public-metadata-audit-2026-11-20/`.
The raw source bodies are evidence, not build dependencies.

## Results

- Country is available for the six European domestic leagues checked, but the
  adapter never acquires it. It is absent from the same core resource for MLS,
  the World Cup, international friendlies and the Champions League.
- No explicit matchweek was found for today's three domestic fixtures in the
  bounded resources checked. This is unresolved coverage, not proof that every
  ESPN surface lacks it. Preserving migrated metadata cannot supply new fixtures.
- Two schedule-write paths reconstruct fixtures instead of merging partial
  metadata. This erases known rounds; additional nullable-result edges exist.
- The principal identity, actor, clock, lifecycle and media fields are mapped
  or intentionally derived. Four accepted live goals agree with their stored
  ESPN actor, assist, clock and side facts in the bounded production sample.
- ESPN supplies incident score context and collection position that we retain
  internally but do not use in public score/order derivation. Some richer event
  subtypes also collapse to the existing product vocabulary.

## Field-by-field inventory

**Mapped** means acquired and projected. **Derived** means application-owned,
not a field we should search ESPN for. **Gap** means unavailable acquisition or
known loss. **Nullable** is a supported absence, not automatically a bug.

### Fixture and competition

The source mapping is in [header decoding](../../../internal/infra/espn/header.go).
Canonical creation and live merge are separate operations:
[initial projection](../../../internal/domain/fixture/football.go) and
[active projection](../../../internal/domain/fixture/football_refresh.go).
The [public mapper](../../../internal/api/dto.go) owns the final wire shape.

| Public path | Source or owner | Current result |
|---|---|---|
| `id` | ESPN match ID → reviewed/current fixture reference or local allocator | Mapped canonical identity; retained public IDs do not become ESPN IDs. |
| `state` | Application tracking lifecycle | Derived staging/active/completed; not football status. |
| `kickoff` | Exact competition `date` | Mapped UTC timestamp; corrected dates can refresh. Source precision/TBD accuracy is not upgraded. |
| `home.id`, `away.id` | Explicit `homeAway` + source team references | Mapped canonical IDs; never participant array order or numeric ID coincidence. |
| `home.name`, `away.name` | Team `displayName` | Mapped; active merge preserves known names on omission. Creation requires usable names. |
| `home.score`, `away.score` | Competitor `score` | Mapped nullable integers; known zero differs from unavailable. Active merge preserves omissions and guards regressions. Staging edge: META-03. |
| `home.winner`, `away.winner` | Canonical score/result policy | Derived current leader for ordinary scores, null while tied/unknown; PEN uses shootout totals. Exceptional results use reported winner. Omission edge: META-03. |
| `penalty.home`, `penalty.away` | Competitor `shootoutScore` | Mapped separate totals. Entire `penalty` is null until both are known; no invented zero. |
| `league.id` | Source competition reference | Mapped canonical ID, separate from ESPN numeric ID. |
| `league.name` | `header.league.name` | Mapped; active merge preserves omission. |
| `league.season` | Explicit season `year` | Mapped positive year; discovery may corroborate from scoreboard season. Stage IDs are not years. |
| `league.country` | Core league `country.name`, when present | **Gap: META-01.** No native domain field/acquisition. Legacy values survive some paths only. |
| `league.priority` | Stored competition product policy | Derived; explicit native priorities/fallback, not ESPN ordering. |
| `league.round` | No acquired ESPN assignment today | **Gap: META-02/META-04.** Existing values can be erased; new fixtures lack a source. |
| `league.round_label`, `league.round_kind` | Backend round presentation | Derived correctly from the stored round. Empty → empty label/unknown; familiar legacy regular-season values → Matchweek N. |
| `clock.minute`, `clock.extra` | Status `displayClock` with explicit period | Mapped nullable minute/added time. Active partial merge preserves prior facts; base/period transitions can clear obsolete extra. Unsupported precision stays unknown. |
| `status.short`, `status.long` | ESPN phase, explicit period and final stage | Derived compatibility code and backend English label. Native `long` is not a verbatim ESPN description. Unknown phase holds prior projection. |
| `presentation_state`, `display` | Canonical status and available clock | Derived playing/finished/upcoming/deferred and clock/status. Processing activation does not imply playing. |
| `last_activity_at` | Activation, first terminal observation, surviving named-event first-seen times | Derived maximum at read time. Not polling, media popularity, retirement time or the legacy stored column. |
| `events` | Canonical surviving fixture events | Derived membership/order; removed events are omitted from ordinary fixture reads. Targeted event reads can retain removed history. |

Presentation policy lives in [fixture presentation](../../../internal/contract/fixturepresentation/).
Tracking starts five minutes before kickoff by default. `ActivatedAt` records
that processing transition, not actual kickoff. NS → 1H does not reset it.
This is a recorded recency policy, not proof of a metadata acquisition defect.
Fresh historical terminal imports use the existing direct-complete path;
ordinary grace retirement does not bump recency.

### Event

Source roles and semantics come from [play decoding](../../../internal/infra/espn/play.go)
and [actor decoding](../../../internal/infra/espn/actor.go).
[Canonical event construction](../../../internal/infra/pg/football_source_event.go)
and [event presentation](../../../internal/contract/eventpresentation/presentation.go)
have different responsibilities.

| Public path | Source or owner | Current result |
|---|---|---|
| `id` | Application occurrence generation | Derived UUID. ESPN match/play identity is retained separately; attribution replacement creates a new generation, refinement keeps identity. |
| `fixture_id` | Current canonical source binding | Mapped retained/local parent ID, not ESPN event ID. |
| `team.id` | Explicit play team → canonical source reference | Mapped fixture side; own-goal beneficiary is separate from actor affiliation. |
| `team.name` | Canonical fixture side at event construction | Derived fixture snapshot, not a fresh play-entity name. Later fixture renaming does not itself refresh old event names. |
| `player.id`, `assist.id` | Explicit source athlete ID → canonical reference/allocator | Mapped nullable IDs; no fabricated numeric identity for name-only actors. |
| `player.name`, `assist.name` | Explicit participant roles and athlete `displayName` | Mapped usable names. Absent/unresolved/name-unusable actor becomes a null public object, even if an internal ID is known. |
| `assist` nullability | Optional explicit assister evidence | Null does not distinguish no assist from unavailable assist. Turkish assist coverage loss is accepted. |
| `minute`, `extra` | Play `clock.displayValue` plus explicit period | Mapped ordinal minute/added time; not numeric `clock.value` or an invented zero. Retained 45+2/90+7 cases exist. |
| `period` | Play `period.number` | Mapped independent of minute; unknown is `""`, not inferred first/second half. |
| `type`, `detail` | Closed source ID/slug mapping → canonical labels | Normalized compatibility values, not raw ESPN text. Some richness is collapsed: META-06. |
| `kind` | Canonical type | Derived goal/red_card/missed_penalty vocabulary. |
| `presentation.label` | Canonical type/detail | Derived Goal/Penalty Goal/Own Goal/card/miss display meaning. |
| `presentation.dismissal_type` | Explicit actor-bound second-yellow evidence | Mapped second_yellow or unspecified; a generic red is not proof of straight red. Null for non-dismissals. |
| `presentation.team_side` | Canonical event team versus parent sides | Derived home/away; unresolved side stays null. |
| `presentation.score_before`, `presentation.score_after` | Surviving canonical goal timeline | Derived provisional score boundaries. No aggregate-parity gate. Same-clock ambiguity, unknown chronology/side remain nullable. Source scores are unused: META-05. |
| `presentation_state` | Actor searchability, removal and downstream completion | Derived unidentified/confirming/searching/complete/removed. Video presence is independent. |
| `phase` | Coarse local lifecycle | Derived compatibility field; detected does not distinguish unidentified from confirming. |
| `debounce_count` | Legacy compatibility diagnostic | Native value is zero. Native confirmation uses elapsed continuous evidence, not poll votes or a public countdown. |
| `videos` | Media pipeline public read model | Derived array; no provider-native media identity required. Empty arrays serialize as `[]`. |
| Event array order | Minute → extra → first_seen → UUID; unknown clocks last | Deterministic display order, not proof of same-clock chronology. Source collection position is retained but unused: META-05. |

Source match/play ID, occurrence ID and generation intentionally remain internal.
Nullable source facts are not schema failures. Retained real examples cover
own goals, header goals, late assists, second yellows, saved/missed in-play
penalties and regulation added time. Some other cases remain synthetic-only,
including extra-time 105/120 added time and independent unknown-to-named arrival
history; see [decoder evidence limits](../../football-observations.md).

### Video and search

These fields do not come from ESPN. Their existing owner is the media or search
read model; moving to ESPN does not require reacquiring them from football data.

| Public path | Owner | Current result |
|---|---|---|
| `videos[].share_id`, `url` | Stored share and media redirect route | Explicit share identity; URL remains `/api/v1/videos/<share>`. |
| `rank` | Shared public video SQL read model | Contiguous derived rank after selection/visibility; verification, popularity, file size, age and identity determine public order. |
| `verified`, `extracted_minute` | Vision result associated with share | Mapped pipeline evidence; extracted minute remains nullable. Not the ESPN event minute. |
| `popularity` | Stored accepted-source support evidence | Pipeline-derived, not ESPN popularity or an additional vote from football events. This audit does not revalidate selection/score policy. |
| `width`, `height`, `duration_ms` | Media probe | Mapped stored media properties, not a guarantee of perceptual quality. |
| `search_match.competition`, `home_team`, `away_team` | Same normalized SQL predicates that select fixtures | Derived authoritative highlight provenance; accent-insensitive. Country/round are not search targets. |
| `search_match.events[].event_id`, `player`, `assist` | Matching non-removed event names | Derived IDs/flags; numeric player identity is not required. Full fixture still returns, not just matching events. |

See the [video read query](../../../internal/infra/pg/video_repo.go) and
[fixture/search queries](../../../internal/infra/pg/fixture_repo.go).

## Findings and required follow-up

### META-01 — country acquisition is missing

All six checked European domestic league resources return inline `country.name`:
England, France, Germany, Italy, Spain and Türkiye. Examples:
[France](https://sports.core.api.espn.com/v2/sports/soccer/leagues/fra.1?lang=en&region=us),
[Türkiye](https://sports.core.api.espn.com/v2/sports/soccer/leagues/tur.1?lang=en&region=us).
The corresponding field is absent in the checked
[MLS](https://sports.core.api.espn.com/v2/sports/soccer/leagues/usa.1?lang=en&region=us),
World Cup, Champions League and international-friendly league responses.
This sample covers ten routes, not the full tracked competition catalog.

`football.Competition` has no country field; the native schedule adapter only
uses site membership/scoreboard/summary resources, and new fixture construction
never assigns country. At 20:38 UTC, all 22 native-origin staging fixtures have
blank country and round. Existing legacy-origin country values are not proof
of an ESPN-only mapping. Origin describes creation, not the currently selected
provider; today's three legacy-ID fixtures are also served by ESPN.

Acquire available competition metadata at an existing bounded ingestion/refresh
boundary, not inside public reads or OCR. Distinguish source country from any
product-defined regional label such as World. Missing MLS/international country
needs an explicit policy, not an invented source fact or a paid-source fallback.

### META-02 — partial schedule refresh erases known rounds

Both [bound native staging import](../../../internal/infra/pg/football_fixture_repo.go)
and [slow schedule refresh](../../../internal/infra/pg/football_feed_management_schedule.go)
rebuild through `FromFootballMatch`. Neither preserves prior round on omission;
slow refresh explicitly preserves country, but bound native import does not.
Active reconciliation instead keeps a known round when incoming round is blank.

Today's France/Spain fixtures previously retained matchweeks 11/13. After the
pre-kickoff schedule refresh, their stored/public rounds are empty. The already
active German fixture keeps Matchweek 10. The preceding investigation records
that transition; the 20:38 snapshot confirms its result. At that snapshot,
31 of 33 legacy-origin staging rows also have empty round; absence alone does
not establish that every row lost a previously known fact.

Use one explicit partial-metadata preservation rule across eligible existing-row
writers, without weakening identity, freshness, played-history or owner fences.
Preservation is a correctness fix, not a source for new matchweeks.

### META-03 — additional result-preservation edges

Two code-proven edges were found; neither is shown to have occurred in today's
three fixtures:

- Schedule reconstruction can turn known pre-start zero score/clock values into
  null when newer optional fields are missing. Positive score/clock, played
  history and live ownership normally protect the row; this is not evidence of
  a played result being erased.
- Active exceptional-result refresh builds nil winner inputs when
  `ReportedWinner` is absent, then `UpdateResult` clears the known winner for
  cancelled/abandoned/awarded outcomes. This bypasses the intended omission
  preservation even when `allowRegression=false`, including a held status
  regression. Ordinary score-derived winners are not affected.

Add targeted regressions and distinguish omitted data from explicit corrections.
Do not blindly retain all prior winners: a legitimate ordinary tie must clear
the previous leader. These edges share the partial-update contract, not a need
for another workflow or provider abstraction.

### META-04 — matchweek and stage acquisition remains unresolved

The bounded summary, scoreboard, core event/competition, season/week/group and
team-schedule checks found no explicit fixture matchweek for today's German,
French and Spanish fixtures. Three `/weeks` collections returned empty. Site
inspection stopped at access refusal/challenge; that branch is unverified.

Core league metadata does expose stage names in some competitions: for example,
MLS's current season type names a playoff round and the World Cup names Final.
This is not a domestic matchweek. A league's current stage is not authoritative
for an arbitrary past/future fixture; any use must follow that fixture's own
season/stage reference. Full-season names and old unscoped group labels cannot
become matchweeks. Do not derive a round from dates or matches played.

Finish targeted coverage research, then explicitly accept unknown matchweeks
where source coverage is genuinely unavailable. Any stage enrichment and public
normalization must preserve that distinction.

### META-05 — source score/order evidence is retained but unused

The four accepted goals inspected at 20:39 UTC have explicit ESPN score-after
and source-order facts. These survive in `source_occurrences.accepted_incident`,
but canonical events/public presentation use neither. The current scoreline
policy is deliberate: surviving events determine provisional scores, and
same-clock ambiguity returns null instead of inventing a sequence.

This is an improvement opportunity, not evidence that these four public
scorelines are wrong. Evaluate source score-after as corroborating context and
source collection position as ordering evidence before changing that policy.
Collection position is not durable event identity or a guaranteed chronological
contract. The comment in `eventpresentation.Build` claiming the provider array
is chronological overstates the current contract and should be corrected with
that work. Do not replace a safe null with an unverified source-order guess.

### META-06 — optional event richness is collapsed

Header/free-kick/volley source goal types map to normal goal. Saved and missed
in-play penalties both map to missed_penalty. Original raw type survives accepted
source facts, so this is a public-vocabulary choice, not lost source access.
Second-yellow evidence does survive into explicit public dismissal semantics.
Event team names also remain the fixture-name snapshot captured at event
construction, unlike refinable accepted player/assist names. None of these
findings establishes a new incorrect goal or lost clip in this audit.

Prioritize country and preservation first. Richer labels or event-name refresh
can follow a concrete product requirement; do not expand the public DTO merely
because ESPN exposes more data. Venue, logos, lineups, standings, attendance,
referee, detailed statistics and period score breakdowns are outside the
existing public contract, not silently missing required fields.

## Read, notification and test coverage

Snapshot, search and targeted fixture reads share `assembleFixtures`. Targeted
event reads load their parent and surviving siblings to derive the same score
context. Nullable actors/clocks have explicit cross-endpoint tests in
[native contract coverage](../../../internal/api/native_contract_test.go).
The round/country problem occurs before serialization.

[Native publication](../../../internal/activity/footballfeed/publication.go)
hashes the whole canonical league object. A stored country/round/name/season/
priority change therefore requires `fixture.update`, not just `fixture.status`.
Ingestion and slow refresh publish returned fixture identities, including noops.
Async media/phase completion uses `event.update`. No missing metadata notification
path was found; this does not prove an instrumented browser received every
live message. Cached search provenance needs a fresh search; an ordinary fixture
refetch is not a provenance recomputation.

Existing gates can pass because they prove different layers separately:

- SQL round-trip tests start with manually populated country/round.
- Native import tests supply synthetic Round of 32 → Quarterfinals values.
- Active merge tests preserve seeded country/round, but do not exercise the two
  reconstruction paths with missing optional metadata.
- DTO round tests use legacy Regular Season strings; cross-endpoint native
  tests focus on null clocks/actors and lifecycle, not competition acquisition.
- Publication tests prove a supplied round change invalidates the fixture;
  they do not prove ESPN acquisition supplies it.

Required implementation tests: real source-shape league metadata acquisition;
domestic and genuinely absent country cases; repeated import, slow refresh and
active merge with missing optional facts; explicit corrections versus omissions;
exceptional winner omission; identical public fields across REST surfaces;
and correct fixture invalidation after metadata changes. Continue using the
existing adapter/SQL/HTTP test tiers; no new test service is needed.

## Recommended sequence

1. Fix META-02 and the bounded META-03 partial-update edges with regression
   tests. Keep existing identity/freshness/ownership protections.
2. Implement META-01 acquisition for available competition metadata through the
   existing ingestion/refresh boundary. Decide missing-country display policy.
3. Resolve META-04 separately; preserving old values is not completion of it.
4. Evaluate META-05/META-06 as presentation improvements after required metadata
   is complete. Do not conflate them with current clip discovery or OCR work.

The live backlog remains [AUD-PROVIDER-ESPN](../../todo.md#aud-provider-espn--migrate-the-primary-football-provider).
This report approves no implementation, repair or deployment.
