# ESPN becomes the primary football data provider

**Date:** November 5, 2026. **Status:** provider choice accepted; the pure
observation contract, rich-document decoder and native reader were implemented
locally November 6. The reader has offline protocol coverage, not live acceptance,
application wiring or a production cutover.
The [source-storage foundation](../football-source-storage.md) adds local
match/play bindings and reader fences November 7, without runtime integration.
**Work:** `AUD-PROVIDER-ESPN` in the
[issue register](../todo.md#aud-provider-espn--migrate-the-primary-football-provider).

## Decision

Migrate Found Footy to ESPN as its first-class primary football source and
remove the API-Football runtime client, credentials and subscription dependency
after cutover. The remaining work determines **how to migrate**, not whether to
select ESPN. Do not require another open-ended comparison campaign or identical
API-Football coverage to reopen this decision.

The operator accepts some coverage loss in exchange for the cost and available
data tradeoff. Known accepted differences include unavailable Turkish assists
and Turkish Cup fixtures absent from the tested ESPN routes. Preserve these as
documented limitations, not unresolved product-approval gates. Report material
new gaps without treating every difference as a new provider-selection decision.

This does not accept parser defects, silent loss of supported incidents,
fabricated completeness or unsafe reconciliation. Implementation tests must
prove correct handling of the data ESPN supplies, unknown/unavailable data,
corrections, discontinuities and existing application state.

## Rationale and methodology

The [independent discovery audit](../design/audits/espn-independent-discovery-2026-11-05.md)
supports the existing membership → tracked-team IDs → cross-competition fixture
policy. The [provider evaluation](../design/audits/espn-provider-evaluation-2026-10-23.md)
and [campaign evidence](../design/audits/espn-multiday-campaign-2026-10-30.md)
show source play IDs, attribution refinements and explicit dismissal evidence
that can improve event matching and normalization. They do not establish
universal completeness or an upstream availability guarantee.

Design for ESPN's native semantics rather than reproducing API-Football's wire
format and missing-event-ID workarounds:

- Use source match/play identity to recognize an occurrence. Keep the existing
  application UUID and explicit application-generation lifecycle separate.
- Treat unknown-to-known actor identification, assist and clock refinement as
  metadata where appropriate; do not require player ID to manufacture identity.
- Preserve provisional/confirmed/withdrawn evidence, actor versus beneficiary,
  period/added-time context and explicit dismissal distinctions.
- Match tracked teams by source IDs after onboarding, not ongoing team-name joins.

The exact typed schema, semantic-correction transition and rich-feed delivery
ownership still require implementation design and regression tests. These are
engineering decisions, not a reason to keep API-Football as a permanent fallback
or build a generic multi-provider platform.

## Delivery and safety boundaries

The first [observation/extraction increments](../football-observations.md) are a
pure domain model, validation, same-occurrence comparison and native rich-document
decoder. The separate [acquisition adapter](../espn.md) adds a network reader
with offline recovery tests, not application persistence or a mutation path.
Source collection order and reported
play score remain optional metadata, not identity or a new public score policy.
Search-input completeness remains independent of clock-target availability.
Structural validity and inventory completeness do not establish source freshness
or write authority.

Follow the [migration plan](../design/proposals/espn-primary-provider.md): define
the normalized observation contract and tests, implement reliable rich-data
delivery, separate source/canonical identity, replay against disposable state,
then perform a separately approved cutover. The
[November 6 native-runtime follow-up](../design/proposals/espn-native-runtime.md)
recommends an owned reader after bounded HTTP investigation. That reader is now
implemented; durable fence integration, canonical entity allocation/adaptation,
live acceptance and application integration remain.

Keep public fixture/event/share identities, historical media paths, guarded
atomic mutations and established REST/NATS semantics. Preserve deliberate event
confirmation and terminal-grace safety. On November 6 the operator explicitly
reopened the old poll/counter mechanics while retaining the intent of roughly a
one-minute confirmation delay; the follow-up proposes local timers, not an
already-accepted policy replacement. Characterize contradiction/recovery rules
and coordinate affected DTO nullability/confirmation display before cutover.
Optional enrichment and video-quality work remain separate features.

The already approved finite comparison campaign retains its deadline and limits;
its remaining observations can inform implementation. This decision does not
authorize a production migration, provider-authority change, credential removal,
service restart, new campaign or historical data repair.
