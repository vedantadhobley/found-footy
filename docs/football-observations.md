# Normalized football observations

**Implementation state:** pure contract and native rich-document decoder added
November 6, 2026, under [`internal/domain/football`](../internal/domain/football/)
and [`internal/infra/espn`](../internal/infra/espn/). The native runtime is deployed
at `cc977031`; its schema, reviewed bindings and source schedules are enabled.
Follow the
[current rollout](./operations/football-source-cutover.md) and
[ESPN migration decision](./decisions/2026-11-05-espn-becomes-primary-football-provider.md)
and [delivery plan](./design/proposals/espn-primary-provider.md) for the remaining
delivery, identity-storage and cutover work.
The [native acquisition reader](./espn.md) is implemented and connected to the
default-off [fixture owner](./orchestration/football-feed.md). The
[native runtime follow-up](./design/proposals/espn-native-runtime.md) reviews
confirmation timers independently of transport packet count; no confirmation
policy is implemented by these packages.

## Boundary

Numeric wire fields preserve exact nonnegative integers regardless of valid JSON
spelling: `2`, `2.0` and `2e0` normalize to the same value. Fractions, overflow and
non-numeric values remain invalid; normalization never rounds through `float64`
or expands an untrusted exponent. Explicitly supported quoted score values retain
their stricter integer-string contract. This fixes the November 20 Seattle/RSL
header's numeric `shootoutScore: 2.0/4.0` through both rich decoding and schedule
refresh without inventing a missing clock or conflating shootout and match score.

The package contains football facts before source-to-canonical identity binding.
It imports only the Go standard library. It has no HTTP decoder/client, database,
Temporal, NATS, clock sampling, generation allocator or mutation API.

| Type | Meaning |
|---|---|
| `MatchRef` | Concrete source namespace plus opaque source match ID; not a public fixture number. |
| `OccurrenceRef` | Source match reference plus source play ID; not an application event UUID/generation. |
| `Match` | Participants, competition metadata, kickoff, football phase, current clock, scores and optional reported result. |
| `Incident` | Source lifecycle, kind, match/shootout scope, credited/affected team, actor, assist, event clock, explicit subtypes and optional source order/score context. |
| `IncidentInventory` | Complete, partial or unavailable decoded incident collection. |
| `Observation` | One normalized match and its incident inventory. |

Match, team, player, play and competition IDs have distinct Go string types.
Their source values are not cast into current numeric canonical columns.
The only source tags are ESPN and transitional API-Football; there is no provider
registry or fallback policy. API-Football may omit play IDs because it has none.
Two missing IDs can never establish same-occurrence identity.

Competition round text remains source metadata here. Public round presentation,
competition priority and consumer DTOs remain their existing separate boundary.

## Known, unknown and unavailable

- Nullable clock and score values distinguish unknown from known zero. A
  missing period stays unknown; minute arithmetic never supplies it here.
- Match clock minutes are current source-display minutes. Incident minutes are
  ordinal event minutes, with stoppage in `extra`. The contract does not subtract
  one minute; the current OCR evaluator still owns that behavior.
- Positive added time must agree with a known standard period-ending base:
  45/90/105/120. Validation does not turn a raw running stoppage clock into that
  representation; the ESPN adapter normalizes it from explicit period evidence.
- Actor identity and searchability are separate. A name-only actor can supply
  search text; an ID-only actor cannot. An absent name is not an invented player.
- Incident team is the beneficiary for a goal and affected side for a dismissal
  or missed penalty. Actor team association is optional and independent.
- Match score and shootout score are separate. A reported winner is evidence,
  not permission to finalize the fixture or a derived live leader.
- Optional `final_stage` records explicit regulation/extra-time/penalty final
  meaning independently of the clock period. It is omitted when unknown, which
  preserves old persisted delivery-hash retries. Named final status is evidence;
  elapsed time and `completed=true` are not.
- Optional incident `source_order` records the original key-event array index;
  it is not identity or proof of chronology. Outside-list lifecycle markers have
  no index. Optional `score_after` preserves source-reported context, not a
  replacement for the current public event-score policy. Both are metadata.

`Validate` rejects mismatched source/match ownership, foreign incident sides,
duplicate nonempty play IDs, negative values, invalid enums, conflicting known
scope/periods and misplaced subtypes. It accepts sparse explicit withdrawals
without requiring the old actor or clock to reappear in the current source row.

## Inventory semantics are not write authority

`complete` requires an explicit non-nil incident slice: `[]` is meaningful,
omission/null is not. Unresolved potentially tracked kind/scope cannot claim
completeness; a confirmed tracked incident also needs an affected team.
Unknown actor/assist/clock enrichment does not itself make the occurrence
inventory incomplete. Confidently untracked rows use `other`; unsupported decoder
values must not silently become `other`.

`partial` can retain incomplete observations. `unavailable` cannot carry cached
incidents. Retrieving a last-good cache is not a new authoritative empty result.

**Successful validation never authorizes an absence vote.** A structurally
complete snapshot can still be stale, out of order or a reconnect baseline.
The later integration must prove logical-sample ordering, source readiness,
continuity and fixture authority, under the existing atomic mutation boundary.
Authority epoch and transport continuity epoch are separate concepts. Packet
versions and repeated delivery do not become extra debounce votes or proof of
elapsed stability. The native-runtime proposal reviews timing policy; this pure
contract does not choose a vote counter or timer.

## Search inputs and clock targets

`Actor.Searchable` checks a nonblank, bounded usable name independently of ID.
`Incident.HasSearchInputs` requires a confirmed supported incident, usable actor
name and affected source team. It does **not** require a clock or known period.
This preserves the existing missing-minute/unverified path rather than silently
tightening discovery during the migration.

Shootout goal and missed-penalty attempts are excluded. Dismissals remain
searchable, including during a shootout, matching the current card policy.
`HasClockTarget` separately describes an explicit coherent ordinary-play
minute/period target. Missing that target does not prevent search and does not
change the existing OCR evaluator's acceptance rules.

These predicates describe data, not freshness, completed debounce, canonical
binding or permission to start work. No new search is started by this package.

## Same-occurrence comparison

`CompareIncident` requires matching nonempty source match/play references.
It never matches by clock, name or array position. Compare validated observations;
this helper does not replace aggregate validation.

The result retains independent lifecycle, actor-evidence, semantic and metadata
changes. Metadata changes cover every non-lifecycle fact delta, including both
unknown-to-known enrichment and known-to-unknown evidence loss.

| Source change | Classification |
|---|---|
| Same actor ID with corrected spelling; missing identity becomes known | Actor refinement, not semantic replacement. |
| Different known actor IDs | Actor replacement and semantic change. |
| Name-only actor changes, or an ID arrives with a conflicting name | Ambiguous actor evidence; no guessed identity correction. |
| Actor evidence disappears | Unavailable actor evidence; not proof of replacement. |
| Known affected team, kind or match/shootout scope changes | Semantic change; can coexist with a lifecycle change. |
| Clock, assist or dismissal subtype changes | Metadata change, not a new source occurrence. |
| Provisional becomes confirmed, withdrawal or return | Explicit lifecycle change; never hidden by another simultaneous change. |

The result does not retire/revive an event, clear old fields, reset the one-way
downstream latch or allocate an application generation. Those policies must be
implemented and tested in the later reconciliation slice. FF-076 and the legacy
matcher remain unchanged in the current application.

## Offline regression evidence

Tests use hand-authored normalized sporting facts, not redistributed raw vendor
exports. Surrounding test-match metadata is synthetic unless explicitly asserted.
The [provider evaluation](./design/audits/espn-provider-evaluation-2026-10-23.md),
[weekend results](./design/audits/espn-weekend-results-2026-10-26.md) and retained
campaign evidence supply the following real source references:

| ESPN match / play | Verified fact represented by target tests |
|---|---|
| `401884761 / 54102429` | Same ID: provisional temp-goal → confirmed Demirovic goal; Leweling assist arrives later. |
| `401876427 / 54205828` | Todibo's source play becomes deleted-after-review and leaves key-event membership. |
| `401882827 / 54196979` | Elliott's generic red source type has explicit actor-bound second-yellow evidence. |
| `401915306 / 54809249` | Own goal credits Manchester City; Lukeba's actor association is Leipzig. |
| `401879250 / 54591776` | McGinn missed in-play penalty, 16′; false scoring flag must not erase a missed penalty. |
| `761928 / 54599261` | Musa saved penalty, 90+7′; numeric source clock alone omits added time. |
| `761928 / 54589059` | Miller goal, 45+2′, still first half. |

Shootout attempts, confirmed-unknown→named refinement and extra-time added-time
105/120 cases are explicitly synthetic: no corresponding native examples were
verified in the reviewed corpus. The real unknown→named example coincides with
provisional→confirmed; it does not prove a separate confirmed-unknown delay.

Tests also cover nil/zero/empty JSON round-trips, incomplete inventory, identity
conflicts, same-play metadata refinement, ambiguous attribution and simultaneous
lifecycle/semantic changes. These are **contract targets and pure behavior
regressions**. Separate adapter tests now exercise native JSON decoding against
minimized hand-authored documents, plus optional read-only retained-corpus tests.
Transport reconstruction now has separate [reader tests](./espn.md#tests-and-remaining-acceptance);
live-source acceptance and application integration remain unshipped.

## Native ESPN decoder

**Metadata follow-up deployed in `c1794f5f`:** `Competition.Country` is optional
bounded display text populated by schedule acquisition's verified core league
enrichment. Empty values are omitted from JSON so existing delivery hashes do
not change. The pure live-document decoder performs no enrichment HTTP or
cache injection; canonical refresh preserves separately acquired country.

`espn.Decode` accepts one materialized rich Gamecast document. It performs no
HTTP, patch application, caching, filesystem reads or application writes. Its
result contains a validated observation and bounded typed issues. It rejects
invalid JSON, duplicate object fields, excessive nesting, oversized documents and
incoherent match headers. Errors never echo source payloads, prose or URLs.

The match decoder selects the competition whose ID matches `header.id`. It
requires two different, explicitly identified home/away teams; array order does
not supply orientation. It reads the league ID/slug/name and season year. It does
not misread `season.type` as a year or `groups` as a round: the retained documents
include stale group labels. The locally implemented, not-yet-deployed
[stage-title parser](./decisions/2026-11-24-native-stage-labels-use-explicit-season-titles.md)
accepts only an explicit bounded suffix after the exact header season and league
name. Generic, malformed or ambiguous titles leave round unknown; this adds no
HTTP dependency to live decoding. Scores retain null versus
zero. Only a unique explicit `winner=true` supplies reported-winner evidence;
live `false` flags do not identify the opposite side as winner.

The incident decoder resolves `keyEvents` through typed local `entities` maps.
References must match their target IDs; recursive references, URL references and
reference-field overrides do not resolve. It never traverses remote URLs or
guesses an actor from participant position. Exact roles identify scorer,
own-goal actor, penalty shooter, dismissed player and optional assister. Explicit
inline name-only actors remain usable without an invented ID. Missing or
contradictory optional club affiliation becomes unknown with a diagnostic, not
an erased actor or incomplete occurrence inventory. Own-goal credited side comes
from the play, not the actor's team affiliation.

Known source IDs and slugs form a closed mapping for goals, scored/missed/saved
penalties, red cards, explicit provisional/review-deleted plays and observed
untracked markers. Conflicting or unsupported types yield partial inventory;
they never become `other` by default. Generic red does not prove straight red.
Actor-bound second-yellow prose can refine a dismissal; unrelated or negated
mentions cannot.

Only explicit `temp-goal` and `deleted-after-review` markers are inspected outside
key-event membership. Other unreferenced plays, including generic entity stubs,
are ignored. This preserves review lifecycle evidence without resurrecting every
unpublished scoring row. Missing/null inventory is unavailable, malformed or
unresolved inventory is partial, and explicit `[]` is complete empty. Explicit
outside-list lifecycle evidence turns unavailable inventory into partial, not
complete. Duplicate play references cannot create duplicate occurrences.

Confirmed goals require explicit `scoringPlay=true`. Native missed/saved
penalties and dismissals remain confirmed when that flag is false; a conflicting
true flag makes them provisional and the inventory partial. An absent shootout
flag does not mean false. Explicit period or shootout evidence establishes scope;
conflicting evidence stays unknown/partial. Shootout attempts remain excluded
from discovery, while dismissals remain eligible.

Clock decoding uses literal display minutes and explicit period, not numeric
`clock.value` (which loses stoppage detail in retained cases). It preserves
45+2/90+7 and normalizes running ordinal stoppage minutes at known period ends.
It does not guess a period, add a half-relative offset, invent seconds or apply
the OCR subtraction. Unsupported nonempty clocks produce an issue and an
unknown minute, not a discarded searchable actor. Missing clock is not a search
failure. Unknown status names remain an unknown phase with an issue.

Bounds are 8 MiB/document, 64 JSON nesting levels, 4,096 incident entries and
64 diagnostics; diagnostic overflow is explicit. These are decoder resource
limits, not provider quota or sampling policy. Explicit shootout totals and
periods 3–5 have synthetic coverage only; the reviewed native corpus does not
prove their production shapes. Before enabling those paths, capture native
extra-time/shootout documents and verify their mappings.

No decoded inventory, even complete and issue-free, proves transport freshness
or grants an absence vote. The reader supplies acquisition readiness, not durable
source ownership. The [storage foundation](./football-source-storage.md) adds
durable claim/identity APIs without a runtime caller. Canonical adaptation,
fence integration and confirmation policy still precede production reconciliation.

### Offline validation receipt — November 6, 2026

Read-only, network-disabled tests decoded the retained campaign's final rich
snapshots. One unrelated/plain report was skipped, not treated as a rich empty
inventory. These are per-document counts, not distinct incident counts or a
live-coverage measurement.

| Retained evidence set | Rich documents | Confirmed tracked rows | Searchable rows | Decoder issues |
|---|---:|---:|---:|---:|
| October 24 evaluation | 22 | 71 | 71 | 0 |
| October 30 campaign | 71 | 248 | 248 | 0 |
| November 4 campaign | 15 | 54 | 54 | 0 |

All decoded inventories in this sample were complete. Unit/race regressions
separately exercise unavailable/partial input, provisional/deleted lifecycle,
ambiguity, unknown clocks and malformed references. Final-snapshot extraction
does not test delivery continuity, live freshness, logical debounce, source
identity backfills or production reconciliation. Those remain cutover gates.
