# Event identity v2

## Status

Implementation-ready proposal for
[`FF-076`](../../todo.md#ff-076--scorer-name-without-provider-id-is-treated-as-anonymous),
finalized from the 2026-09-02 code characterization and
[production clock audit](../audits/event-identity-clock-2026-09-02.md). This
document defines the target contract only. Production still uses the player-ID
natural key and five-minute clock matcher described by the
[current sequence decision](../../decisions/2026-08-17-event-sequences-match-stored-identity.md).

## Problem

The current event model conflates four different concerns:

- the immutable identifier used by PostgreSQL and downstream workflows;
- the provider evidence used to match successive fixture observations;
- the attribution needed to construct a useful discovery query; and
- the mutable clock and descriptive metadata shown to consumers.

`Player.Known()` requires both a provider player ID and a player name. The same
predicate gates debounce, discovery, public player projection, recency,
placeholder deletion, and fixture completion. API-Football can provide a usable
name with a null ID, so a searchable event can remain permanently at debounce
zero and never launch discovery.

The natural key also groups events by provider player ID and accepts a stored
match only within five clock minutes. A later ID enrichment therefore changes
identity even when the search attribution is unchanged. The clock boundary is
not the defect: the retained
[production clock audit](../audits/event-identity-clock-2026-09-02.md) found
that it covers every observed correction while protecting genuinely separate
later observations.

## Evidence and retained intent

The archived Python system deliberately excluded the clock from event identity.
A clock correction retained the event, while a changed player/team/type created
a new search generation that passed through debounce independently. Its
provider-array sequence was unstable for braces and VAR removal, which the Go
[stored-identity matcher](../../decisions/2026-08-17-event-sequences-match-stored-identity.md)
corrected with durable sequence allocation.

The target retains both useful properties:

1. Mutable clock data does not restart discovery.
2. Material search-attribution changes create a newly debounced discovery
   generation.

It does not introduce a second attribution-revision lifecycle within one event.
That design would require versioned Temporal workflows, candidate provenance,
recovery, Firefox ownership, and frontend semantics without a demonstrated need.

## Identity model

An event row represents one attributed discovery generation.

### Immutable database identity

`events.id UUID` remains the primary key and the identifier used by Temporal,
candidates, video assets, shares, the API, and frontend links. The application
mints it only after reconciliation classifies a provider observation as new.

Add an immutable, fixture-local allocation number:

```sql
PRIMARY KEY (id)
UNIQUE (fixture_id, event_number)
```

`event_number` is first-seen allocation order across the fixture's complete
active and removed history. It is not provider-array position and is not display
order. Removed generations reserve their numbers permanently.

When one observation introduces several unmatched events, allocate them in
effective-clock order, then team ID, player key, domain type, and provider
position as the final exact-tie breaker. Once committed, later provider reorder
cannot change those numbers.

### Search attribution

The fields that determine whether an observation can continue an event's
discovery generation are:

- fixture scope;
- `team_id`;
- a normalized, nonblank player name (`player_key`); and
- the domain event type.

The normalized value is stored explicitly with an `identity_version`; it is not
hidden inside a deterministic UUID or opaque hash. Version 1 applies Unicode
case folding, trims and collapses Unicode whitespace, and canonicalizes
typographic apostrophe and dash variants. It preserves diacritics, initials,
word order, and tokens. Blank names and the case-folded sentinels `unknown`,
`tbd`, and `n/a` are not searchable. Broader abbreviation, transliteration, or
fuzzy-name equivalence requires explicit alias evidence and is outside this
identity matcher.

`player_id` is nullable provider metadata and strong matching evidence. It is
not required search identity. Team and player display names, provider IDs,
detail, assist, minute, and extra remain first-class columns; this design does
not discard provider data.

The current `natural_key` remains temporarily for migration compatibility and
diagnostics. New code must not parse it or reconstruct row identity from mutable
provider fields. Legacy rows retain their current value; new v2 rows write the
opaque compatibility value `v2_<event_number>`, unique within the fixture.
Remove the column only in a later, separately reviewed schema change.

### Player state

Remove the overloaded `Known()` predicate rather than changing its meaning.
Callers must state which fact they require:

- **Searchable:** player name is present and is not an unknown placeholder.
- **Identified:** provider player ID is present.

A searchable, unidentified player participates in ordinary debounce, discovery,
public projection, pending-work completion, and recency. The public DTO exposes
the player name with a nullable ID instead of collapsing the player to null.
Assist projection independently checks whether an assist name is present; it
must not inherit the scorer's discovery predicate.

A truly unnamed observation has `player_key = NULL` and remains an unsearchable
debounce-zero placeholder. Reconciliation pairs unnamed placeholders by team,
domain type, ordered clock proximity, and the same five-minute boundary. When a
usable name appears, it creates a searchable generation and the disappeared
placeholder follows the existing guarded hard-delete path.

## Affected boundaries and non-goals

This proposal changes event identity and the fixture-to-event reconciliation
boundary. It does not replace identity elsewhere:

- fixture ID remains the API-Football fixture ID;
- team ID remains the API-Football team ID and the alias lookup key;
- league and competition data remain fixture metadata;
- Temporal and Firefox continue to use `event-{uuid}` ownership;
- candidates, assets, shares, API links, and frontend links retain the event
  UUID they already reference; and
- Twitter query syntax and attempt policy do not change.

The validated fixture is the canonical source for an event's team display name.
After the wire contract proves that `event.team.id` is one of the two fixture
participants, reconciliation resolves the corresponding fixture side and uses
that name. It must not persist a second, independently drifting spelling from
the nested event payload. Team aliases continue to resolve by team ID.

Fixture completion and read-model recency need only replace their generic
`Known()` checks with `Searchable()`. A named, null-ID event then blocks terminal
completion while debounce or discovery remains pending. No fixture lifecycle,
presentation, team-schema, or competition-schema redesign is required.

## Applying a matched observation

Replace the narrow `UpdateMutableFields` operation with one explicit matched-
observation policy. It persists every provider refinement that is allowed to
remain on the same generation:

- enrich or correct nullable `player_id` when the normalized name is unchanged;
- refresh player display spelling when it normalizes to the stored `player_key`;
- use the fixture's canonical name for the unchanged `team_id`;
- refresh assist, detail, minute, and extra; and
- leave UUID, fixture ID, event number, player key, team ID, and domain event
  type immutable.

A material normalized player-name, team-ID, or domain-type change does not pass
through this update. Reconciliation classifies it as a new generation and lets
the old generation follow ordinary absence debounce. Keeping this policy in one
operation prevents individual call sites from silently defining different
identity rules.

## Reconciliation

For each fixture observation:

1. Translate and validate the provider records.
2. Partition incoming and stored non-removed events by team, normalized player
   name, and domain event type.
3. Within each partition, compute an order-preserving, maximum-cardinality
   one-to-one match. Prefer the least total effective-clock distance, then
   matching detail and exact provider player ID.
4. A match retains its stored UUID and `event_number`; mutable provider fields
   are refreshed on that row.
5. Allocate a UUID and the next fixture-local `event_number` for each unmatched
   provider observation.
6. Cast absence votes for unmatched stored events, subject to provider-integrity
   and score-coherence gates.

Clock is matching evidence, not primary identity. When the provider inventory
is coherent, an incoming event may match a compatible stored generation within
five effective minutes. The matcher favors the maximum number of compatible
ordered pairs and then the least total distance. An observation beyond five
minutes starts a new discovery generation; the old generation follows protected
absence debounce. The
[retained production corpus](../audits/event-identity-clock-2026-09-02.md)
contained 84 corrected clocks among 816 comparable events, with a maximum
movement of three minutes and no correction beyond five. When aggregate score
proves that a team's goal array is incomplete, reconciliation remains more
conservative and requires exact clock matching so a nearby new goal cannot
consume an omitted stored identity.

Removed rows never match current evidence. A post-removal reappearance creates
a new UUID and `event_number` under the existing terminal-generation contract.

Allocation and reconciliation writes should run in one fixture-scoped database
transaction with serialized number allocation. Parallelism remains available
between fixtures. Temporal starts, Firefox operations, object reclamation, and
NATS publication remain post-commit commands.

### Provider-integrity integration

The provider-integrity evaluator must consume the typed reconciliation plan,
not natural keys synthesized independently from each response. Each planned
observation is classified as matched, new, missing, removed-history,
or ambiguous and carries the stored UUID/event number when one exists. The
evaluator can then suppress unsafe absence or replacement commands without
changing positive discovery evidence.

This removes duplicate identity logic from the matcher and integrity layer. It
also prevents a natural-key formatting change from appearing to be a provider
data incident. The match plan remains pure; only the trusted plan is persisted.

## Lifecycle cases

| Provider observation | Required result |
|---|---|
| Name present, player ID null | Normal searchable event; debounce and discover |
| Same normalized name later receives an ID | Same UUID; update metadata; no second discovery |
| Player ID changes but normalized name does not | Same UUID unless other evidence proves replacement |
| Scorer name changes materially | New generation; old absence-debounces and new presence-debounces |
| Team ID or domain event type changes | New generation |
| Minute or extra changes | Same generation; update mutable clock |
| Same player records another same-type event | Match existing observations and allocate one new generation |
| Provider reorders a brace | Preserve both stored UUIDs through ordered matching |
| Earlier brace event disappears | Match the survivor; absence-vote the unmatched stored event |
| Blank/placeholder player becomes named | Retire the placeholder and debounce a fresh searchable generation |
| Event reappears before terminal removal | Recover the existing generation |
| Event reappears after terminal removal | Allocate a new generation |
| Score proves provider event inventory is incomplete | Permit positive discovery; suppress destructive guesses |

A same-attribution event disappearing in exactly the same observation that a
different same-attribution event appears, with no aggregate score change, is
intrinsically ambiguous because API-Football supplies no event ID. Reconciliation
uses a deliberate asymmetric policy: match within five minutes, start positive
discovery for a new generation beyond five minutes, and let score and
provider-integrity evidence suppress any unsafe absence vote against the old
generation. This biases an unknowable case toward extra discovery instead of a
missed later event. No composite key can remove the underlying ambiguity.

## Debounce and discovery

The existing event-generation lifecycle remains:

1. A new searchable generation starts at presence count one.
2. Three distinct presence polls confirm it and atomically claim one
   `event-{uuid}` discovery workflow.
3. That workflow performs the configured 15 usable searches.
4. Missing evidence accumulates three distinct absence votes before terminal
   VAR removal.
5. Reappearance before terminal removal resets the absence path.
6. Provider-integrity quarantine and score-backed omission protection prevent
   untrusted snapshots from casting destructive votes.

A clock or provider-ID refinement does not reset presence votes or launch
another search. A material player/team/type attribution change does, because it
changes the search generation.

## Mutable validation context

`EventWorkflow` currently freezes `minute` and `extra` in its start input. A
matched clock correction updates PostgreSQL but later video candidates can still
be validated against the stale start value.

Discovery attribution remains immutable for one workflow, but each vision
validation must resolve the latest event minute and extra by UUID. Candidate
outcomes should retain the clock context used for audit. An ordinary correction
does not automatically revalidate terminal candidates; provider-integrity logic
owns any future material-regression policy.

## Migration and compatibility

The migration preserves all existing UUIDs and downstream foreign keys:

1. Add nullable `event_number`, `player_key`, and `identity_version` columns.
2. Backfill deterministic fixture-local numbers across active and removed rows,
   ordered by `first_seen_at`, `created_at`, then UUID.
3. Backfill normalized player keys from usable stored names and leave truly
   unnamed placeholders null.
4. Make `event_number` and `identity_version` `NOT NULL`, add unique
   `(fixture_id, event_number)`, and constrain `player_key` to null or nonblank
   after validation.
5. Change reconciliation to carry the matched stored UUID directly instead of
   rebuilding a natural key from each provider response.
6. Change provider-integrity observations to consume that same typed match plan.
7. Keep historical natural keys readable during the compatibility window.

No video, candidate, workflow, or share foreign key needs rewriting.

Use an expand/migrate/contract rollout: deploy nullable columns first, backfill
and verify them, deploy code that reads the structured identity while retaining
legacy natural keys, then enforce constraints. Dropping `natural_key` is a later
cleanup after production evidence proves no code, report, or operator query
still depends on it.

## Required regression coverage

- Name-only player confirms across three polls and launches discovery.
- Later player-ID enrichment retains UUID, debounce, and one workflow.
- Material scorer correction decays the old generation and confirms a new one.
- Clock corrections through five effective minutes retain UUID.
- A six-minute same-attribution move starts a new generation while destructive
  absence remains subject to score and provider-integrity gates.
- Brace reorder, clock drift, first-goal removal, and later new goal.
- Score-backed incomplete provider inventory.
- Blank placeholder becoming a named player.
- Pre-terminal recovery and post-terminal reappearance.
- Provider-integrity quarantine suppressing destructive votes.
- Provider-integrity facts using matched UUID/event number rather than a
  reconstructed key.
- Event team name resolving from the validated fixture participant.
- Searchable scorer and nullable-ID assist projection semantics.
- Later candidates using corrected validation time.

## Observability

Emit structured match disposition and effective-clock distance for each
reconciliation plan. Add bounded counters or histograms for matched, new,
missing, ambiguous, ID-enriched, and material-attribution-change outcomes. Do
not use event IDs, natural keys, player names, or fixture IDs as metric labels.
This preserves enough evidence to review the five-minute boundary without a
high-volume provider-observation history table.

## Rejected alternatives

### Change only `Player.Known()`

This would unblock the observed name-only goal, but a later player ID would
still move the observation into another natural-key group and could create a
second event and workflow.

### Put player name, player ID, team, type, or clock in the primary key

These fields can change. Making them primary identity converts provider
refinement into row replacement and propagates mutable external data into every
downstream foreign key.

### Stable occurrence plus versioned attribution revisions

This separates concepts most completely but adds another durable state machine
to Temporal, candidates, recovery, Firefox allocation, and consumers. The
event-generation model already provides the required restart boundary with less
machinery.
