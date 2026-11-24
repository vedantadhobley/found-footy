# ESPN as the primary football data provider

**Historical migration design:** the planning status below predates production
cutover. Use the [source-cutover ledger](../../operations/football-source-cutover.md)
for shipped behavior and the [November 24 acquisition review](./source-acquisition-refresh.md)
for current metadata, refresh and video-source policy proposals.

**Status:** [provider choice accepted](../../decisions/2026-11-05-espn-becomes-primary-football-provider.md),
November 5, 2026. The [pure observation contract](../../football-observations.md)
and pure native rich-document decoding were implemented locally November 6;
the [bounded native reader](../../espn.md) now has offline protocol coverage.
The [source-storage foundation](../../football-source-storage.md) and
[canonical extension](../../football-canonical-storage.md) add local migrations,
entity mappings, nullable event reads and fenced creation November 7. Runtime adaptation remains in progress;
no worker wiring, production migration or provider-authority change has shipped.
Track delivery under `AUD-PROVIDER-ESPN` in the [issue register](../../todo.md).
Implementation continues on `feat/espn-primary-provider`; `main` remains the
integration/production-fix branch until the migration passes its release gates.
The [native runtime and cutover follow-up](./espn-native-runtime.md) records the
November 6 delivery investigation, storage recommendation, reopened confirmation
timing policy and conditional November 9 target; it is not deployed behavior.

## Goal and boundaries

Make ESPN a first-class input to Found Footy and ultimately remove the
API-Football client, credentials and operational dependency. This is not a
permanent dual-provider voting, fallback or synchronization system.
ESPN's availability is not a reason to remove integrity protection: the public
surfaces have no established support/stability guarantee in this evaluation.

Preserve existing fixture numbers, event UUIDs, shares, retained history and
media paths. Keep the Twitter/download/OCR/video-selection pipeline and public
REST/NATS semantics. The operator accepts the known loss of Turkish assists and
Turkish Cup fixtures unavailable on tested routes. Provider selection is settled;
remaining tests validate the implementation and cutover, not whether ESPN should
be selected. Do not bundle new xG, lineup, momentum, search-query or video-ranking
features into the provider migration.

The [provider evaluation](../audits/espn-provider-evaluation-2026-10-23.md),
[weekend results](../audits/espn-weekend-results-2026-10-26.md) and
[continuing campaign](../audits/espn-multiday-campaign-2026-10-30.md) are source
evidence, not a production adapter or an accepted cutover plan.

## What inspection established

| Current dependency | Required change |
|---|---|
| [Ingest](../../../internal/activity/ingest/activities.go) and [Monitor](../../../internal/activity/monitor/activities.go) return API-Football wire structs. | Application-owned fixture/incident observations, with ESPN decoding outside reconciliation. |
| [Fixture](../../../internal/domain/fixture/fixture.go), [event](../../../internal/domain/event/event.go) and presentation import `infra/apifootball` enums. | Move football meaning into domain-owned types. Preserve legacy stored values through explicit conversion. |
| [Schema](../../../internal/infra/pg/schema.sql) uses API-Football integers for fixture/team/player/competition identity. | Retain canonical numbers; add explicit source references and allocate future numbers locally. |
| [Event matching](../../../internal/activity/monitor/event_identity.go) guesses occurrence identity from actor, type and clock. | Match ESPN occurrences by source match/play ID; retain application generations separately. |
| [Health storage](../../../internal/infra/pg/provider_health_repo.go) and [guarded writes](../../../internal/infra/pg/provider_mutation_repo.go) share a singleton provider cursor. | Separate source/authority epochs; old API-Football incidents must not become ESPN baselines. |
| [Competition priority](../../../internal/contract/fixturepresentation/competition.go) is currently the API-Football league number. | Keep an explicit product priority, independent of ESPN IDs/slugs. |
| [Poll workflows](../../../internal/workflow/active_poll.go) serialize vendor-shaped activity results. | A deliberate Temporal payload/version boundary, not field renaming during a rolling deploy. |
| [Worker construction](../../../internal/app/worker/worker.go), [config](../../../internal/config/apifootball.go) and operator ingest commands assume the paid provider. | Replace mandatory credentials, numeric tracking config, startup probes and source-ID command semantics. |

The stable [discovery input](../../../internal/contract/discovery/types.go)
already takes our event UUID, fixture/team references, names and normalized
minute/extra. Most downstream processing therefore need not know ESPN exists.
That is a boundary to preserve, not proof that upstream replacement is trivial.

### Latest bounded evidence

Inspection on November 5 around 06:02 UTC found five completed windows in the
November 4 continuation. Final scores agree in all five; both final incident
inventories contain 28 goals and one dismissal. Ten natural CDN replacements
succeeded, with no patch rejection. Transport read/idle errors still occurred;
some long quiet periods are postmatch, not demonstrated live outages.

Seven pairing gaps remain explicit. Crucially, discovery starts from Found
Footy's fixture list: this proves neither independent ESPN discovery coverage
nor absence of those fixtures at ESPN. National competitions are not mapped in
the campaign. The repaired campaign continues under its existing bounds; this
proposal does not extend it or change its recorder.

The subsequent [independent discovery audit](../audits/espn-independent-discovery-2026-11-05.md)
resolves all 192 tracked-team memberships and identifies 157 of 160 compared
fixtures, including two kickoff disagreements. The Turkish Cup tested-route
gaps are an accepted coverage limitation. A historical national-team orientation
conflict remains a migration-binding case to resolve. This is independent lookup
evidence, not incident parity.

## Target boundary

```text
ESPN discovery + verified current match state
    → decode, resolve references and validate completeness
    → resolve source IDs to our canonical identities
    → application-owned football observation
    → existing health assessment + atomic reconciliation
    → existing event debounce + EventWorkflow + media pipeline
    → existing REST and NATS presentation contracts
```

Do not translate ESPN into a fake `apifootball.APIFixture`. Do not add a
provider plug-in registry. A temporary API-Football normalizer can support the
boundary refactor and parity tests, then leave the runtime after cutover.

The observation must distinguish:

- Match identity, kickoff, teams, competition and normalized match phase/period.
- Nullable current clock, match score, separate shootout score and result facts.
- Complete, partial and unavailable incident inventories. An empty event list
  is authoritative only within a validated complete inventory.
- Source play identity, provisional/confirmed/withdrawn evidence, incident kind,
  actor/assist, beneficiary side, ordinal event minute and stoppage time.
- Logical sample time, actual receipt time, transport continuity epoch and
  source sequence when available. There is no proven per-play revision number;
  comparison-report revision counts are local content-diff counts.

Keep raw source labels/clock values as bounded diagnostic evidence, not domain
dispatch strings. Do not serialize entire Gamecast documents into every Temporal
poll result. Optional rich statistics must not gate required incident data.

## Identity and database migration

### Keep our IDs; bind ESPN's IDs

Existing fixture numbers become retained application identities, even though
their original values came from API-Football. Event/share/asset IDs and object
paths do not change. Never overwrite a canonical column with an ESPN integer
merely because both values fit the same SQL type.

The [storage foundation](../../football-source-storage.md) now implements the
fixture/play and reader-claim responsibilities. The canonical extension now adds
typed entity references/allocators; enabling them and fixture creation remain
gated as described below:

- Fixture references bind `(provider, external_fixture_id)` to `fixtures.id`,
  with one current reference per canonical fixture/provider. A reviewed upstream
  ID replacement may retain the previous reference as a historical alias.
- Event bindings relate source fixture/play identity and application generation
  to `(event_id, fixture_id)`. Correlated foreign keys must prove that both the
  source match and the canonical event belong to the same fixture.
- Typed team/player/competition references prevent collisions between ID
  namespaces. Avoid a polymorphic entity table that cannot enforce ownership.

External IDs are text. New canonical numeric IDs come from database allocators,
seeded above existing values. Every newly created canonical ID, including during
the temporary API-Football transition, must use that allocation boundary rather
than importing new vendor integers directly.

Small typed team/player/competition parents now exist. They are identity records,
not a duplicate catalog of display names. Legacy references are backfilled from
all retained owners, not only the incomplete alias cache. Native allocation is
still unwired until raw-ID creation paths have resolved or retired. Do not
normalize unrelated sporting data.
Source occurrence and application generation are distinct. The schema must
enforce one current generation per occurrence; selecting it, allocating a
generation and committing its event state must share the fixture transaction.
Historical source bindings remain immutable.

Backfill legacy source references without rewriting natural keys or historical
events. Map existing scheduled fixtures using reviewed competition, participant,
orientation and kickoff evidence. Ambiguous pairs remain unresolved, not fuzzy
automatic matches. Completed history does not require speculative ESPN play IDs.
Every mutation must carry the fixture's source/authority epoch and verify it
under the existing write lock. An old API-Football response arriving after
authority changes must fail, even if its local request timestamp is newer.

### Separate occurrence, attribution and application generation

For ESPN, source match/play ID identifies the reported occurrence. Player name,
player ID, team name, clock and array position must not manufacture occurrence
identity. Retained examples show the same play ID acquiring scorer/assist data.
They do not prove that IDs survive every upstream replacement.

| Observation | Proposed handling |
|---|---|
| New provisional `temp-goal`, no confirmed scoring evidence | Retain source evidence; do not start discovery. |
| Same play becomes a confirmed trackable incident | Create/advance its application generation through normal debounce. |
| Unknown actor becomes named; provider ID arrives later | Enrich the same generation. A usable name is searchable without requiring an ID. |
| Same actor's spelling, assist, clock or dismissal subtype changes | Mutable refinement; no duplicate event or automatic new search. |
| Scorer, beneficiary team or trackable kind genuinely changes | A semantic correction retires the old application generation and selects a new generation/UUID for fresh confirmation and discovery. |
| Confirmed withdrawal survives absence debounce | Retain the terminal event UUID and ordinary teardown audit. |
| The source play genuinely returns after terminal removal | A new application generation/UUID earns normal debounce; old shares stay revoked. |
| A different source play ID appears at the same clock | Do not merge by clock/name alone. Treat replacement evidence or ambiguity explicitly. |

The recommended semantic-correction policy preserves the current product intent:
a genuinely different search identity receives fresh confirmation and discovery,
while old work is retired through an audited transition. Exact transition timing
and oscillation handling need characterization tests before acceptance. A stable
source ID is not permission to keep clips validated against a different scorer
or kind. It also is not a reason to invent a general search-revision subsystem.
Preserve the retired UUID, shares and history. Never reset its one-way trigger
or reuse its successful `event-{id}` workflow to represent the correction.

Keep legacy natural keys immutable. New source-bound generations need not encode
player IDs in their key. The old sequence parser must never process new key
formats. FF-076 remains open today: the register mentions an identity-v2 proposal,
but no such proposal document exists in current `main`; it is not implemented.

## ESPN semantics that require explicit adaptation

- **Own goals:** retain the credited/beneficiary team separately from the actor's
  team. Both the original and new rich samples show these differ.
- **Clocks:** preserve display, numeric clock and period independently. A retained
  `90'+4'` play has numeric value `5400`; integer division loses added time.
  Convert to the existing ordinal minute/extra OCR input without subtracting a
  minute twice. Cover stoppage in all four periods, not just 45/90.
- **Dismissals:** consume the `red-carded` actor role. Explicit actor-bound
  second-yellow evidence can establish that subtype; a generic red cannot prove
  a straight red. Do not infer subtype from an earlier yellow.
- **Penalties:** distinguish scored and missed in-play penalties from shootout
  attempts. Shootout totals remain separate from the football score.
- **Ordering:** source play ID is not a chronological rank. Retain verified
  source ordering/score context where available; keep equal-clock ambiguity
  unknown unless the source supplies enough evidence to resolve it.
- **Names:** preserve mapped canonical team/search names initially. Review ESPN
  display/short/full player names against known nicknames and current query
  inputs; legal-name substitution must not silently weaken searches.
- **Presentation:** keep provider decoding behind canonical kinds/phases,
  dismissal subtype, round metadata and product competition priority. Preserve
  `fixture.status`, `fixture.update` and `event.update` responsibilities.

## Feed delivery is a design gate, not a settled endpoint swap

**November 6 finding:** the bounded
[HTTP investigation and native-reader recommendation](./espn-native-runtime.md#delivery-finding)
did not find an equivalent native document in the inspected HTTP page/summary
routes. Prefer a supervised native Fastcast reader with explicit catch-up and
session fencing, not a presentation-JSON decoder or fake API-Football payload.
The sections below retain the original investigation criteria; the follow-up
narrows the recommended implementation.

Rich Gamecast/Fastcast is the demonstrated incident source. The plain live
summary for play `54094708` lists Demirovic and Pejcinovic without participant
roles; the same rich checkpoint identifies scorer and assister. Do not choose
the first summary participant by array position or claim summary-only parity.

Investigate the smallest reliable delivery path before implementing it:

1. Test whether a freshly discoverable rich HTTP snapshot can supply required
   incident semantics at the existing cadence, within measured request/byte
   budgets. An old versioned checkpoint URL is not a latest-state endpoint.
2. Otherwise use a persistent rich reader with materialized validated state.
   Reuse the repaired protocol behavior, not the original unpatched export or
   comparison extractor. The latter omits confirmation, period and score facts
   that production reconciliation needs.

Production has two stateless workers. Per-process caches behind random activity
dispatch are not a safe reader design. A persistent path needs single effective
ownership per fixture, fenced failover, bounded state and explicit readiness.
Compare a Temporal-owned heartbeating reader against a dedicated Compose reader
only if the HTTP investigation rules out the simpler pull path. Do not add a
new service or long-running workflow without this decision.

For either path:

- Apply patches/replacement documents atomically; a gap or failed reference
  leaves no partially usable inventory. Rebaseline after continuity loss.
- Preserve the [CDN protocol decision](../../decisions/2026-11-03-espn-cdn-directives-replace-documents.md):
  checkpoint target and wire sequence differ; a CDN instruction replaces state.
- Preserve deliberate confirmation rather than making packets, retry delivery
  or replay into extra votes. The operator reopened the three-by-thirty-second
  mechanics on November 6; the [timing proposal](./espn-native-runtime.md#confirmation-policy-preserve-intent-review-mechanics)
  recommends a local roughly sixty-second window, with reset/removal rules to
  settle before implementation. Recovery cannot manufacture stability or
  arrival times. The existing counter remains current until that decision lands.
- Incomplete, unavailable or stale inventories must block destructive absence
  unconditionally. A shadow health recommendation is not that protection.
- Separate connection liveness, usable state, actual football-clock progress
  and incident completeness. Heartbeats do not prove football progress.
- Keep bounded HTTP bodies, timeouts, concurrency, Retry-After handling and
  access-denial classification. No assumed unlimited upstream allowance.

The existing atomic mutation receipts, score-backed goal absence holds,
post-commit effects and terminal grace remain. Health evidence needs ESPN-owned
baselines/authority epochs, not reset timestamps on the old singleton history.
Do not bundle an enforcement-mode policy change into provider replacement.

## ESPN-native discovery must stand alone

Keep the product rule: seed tracked teams from configured leagues/tournaments,
then include their fixtures across competitions. ESPN competition slugs and
source team IDs replace API-Football configuration, not that product rule.

Build and compare an independent inventory using ESPN membership plus verified
date/competition/team-schedule surfaces. Check pagination/limits, adjacent UTC
dates, season rollover, cups, reschedules, national teams and unsupported cases.
An inventory error must not clear the tracked-team cache. Use source IDs after
onboarding; reviewed name aliases are crosswalk evidence, not a permanent
per-fixture name matcher.

The November 5 audit above completes the first bounded inventory pass. Do not
repeat it as an open-ended provider-selection campaign. Carry its kickoff and
orientation cases into identity migration tests; cover rollover and international
discovery as adapter acceptance cases rather than demanding identical provider
inventories. The three Turkish Cup gaps are accepted scope, not lookup bugs.

Unknown competition coverage remains visible. Optional assists/statistics stay
nullable; unavailable never means zero. Accepted upstream coverage loss does not
permit the adapter to silently drop supported fixtures or incidents, mistake a
failed inventory for an empty one, or corrupt existing identities.

## Delivery slices and acceptance

The first contract and extraction increments are complete locally: typed source
observations, validation, independent search/clock inputs, change classification
and pure native rich-document decoding. The [decoder ledger](../../football-observations.md#native-espn-decoder)
records limits, explicit lifecycle/role/clock rules and synthetic-only paths.
Optional source order and play score are retained as metadata, not identity or
public-score policy. The native reader now implements bounded socket/checkpoint
acquisition, explicit catch-up and fresh-baseline recovery with offline tests,
without worker/session storage integration. The [native-runtime recommendation](./espn-native-runtime.md)
now narrows delivery/storage and records the timing and cutover gates. The
[local storage foundation](../../football-source-storage.md) now covers match/play
bindings and durable claims. The canonical extension adds entity allocation and
native creation/read support; source-aware fixture import, runtime fence/health
integration and confirmation/correction policy remain.
Do not call this an ESPN application integration yet.

1. **Settle the contracts with fixtures, not runtime edits.** Extract bounded
   retained examples for provisional/confirmed/withdrawn plays, attribution,
   period/added-time clocks, own goals, dismissals, missed penalties and shootouts.
   Specify expected normalized observations and the semantic-correction table.
   Implement the recommended owned-reader design and pin confirmation/correction
   timing; encode the audited discovery limitations and disagreement cases.
2. **Separate the existing boundary.** Move status/detail meaning out of
   `infra/apifootball`; normalize the current provider into application-owned
   inputs. Characterize unchanged reconciliation, public projections and query
   inputs before enabling ESPN writes.
3. **Add identity storage and offline migration proof.** Define typed mappings,
   allocation, source authority and current-generation uniqueness. Test repeated
   backfills, ambiguous pairs, correlated FKs and concurrent inserts against
   disposable Postgres. Preserve all existing UUIDs/shares/media references.
4. **Implement ESPN and replay without side effects.** Replay retained timelines
   through real reconciliation/health with disposable storage and sinks for
   Temporal/NATS/media effects. Test retries, gaps, stale writers, restarts,
   source corrections, omissions, terminal grace and generation reappearance.
5. **Review and approve a bounded production cutover.** Backfill reviewed source
   mappings, then assign not-yet-active fixtures to ESPN. Let API-Football-owned
   fixtures finish through terminal grace. Do not switch an active event history
   merely by changing a global environment variable. Exceptional carryovers need
   reviewed bindings or an explicit disposition.
6. **Remove the old runtime dependency.** After old producers/owned fixtures drain,
   remove the API client/key/config/probes/metrics and superseded matcher path.
   Retain historical source provenance and any necessary replay-only decoding.
   Prove no operational request/startup path still requires API-Football.

Changing serialized poll/ingest inputs requires versioned activity/workflow
compatibility or a proven drain boundary. Do not mix incompatible worker builds
on the same queue. Already-running downstream EventWorkflows should keep their
existing inputs. Recorded-history replay and reexecuting an old external fetch
are different guarantees; define the supported reset/repair behavior explicitly.

Every schema slice needs ordered immutable migrations, the fresh schema snapshot
and the full database suite. Every producer slice needs current ledgers and
regressions. Public semantic contracts should remain stable; inspect retained
legacy fields and nullable player identity before promising zero consumer impact.
No credential removal, migration, fixture authority change or production deploy
is authorized by this proposal.
