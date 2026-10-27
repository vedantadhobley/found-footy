# Dismissal labels require explicit provider detail

Date: 2026-10-26

## Decision

Track API-Football's documented `Yellow-Red Card` detail as the existing domain
`card` type and expose `kind: "red_card"` with `presentation.label: "Second
Yellow Card"`. Preserve normalized raw detail as `yellow-red card` in the
existing text column. Generic `Red Card` retains the label `Red Card`; it does
not establish either a second-yellow dismissal or a straight red.

Do not infer the subtype from yellow-card history, same-minute events, foul
reasons, or unsupported comments. Do not add synthetic-only straight-red wire
values. The initial text-only release used the existing backend label and red
icon, requiring no new frontend field, NATS subject or schema migration. The
[October 27 extension](./2026-10-27-dismissal-icons-use-normalized-subtype.md)
adds a normalized subtype for a distinct consumer icon without label matching.

When the same observation contains exactly one generic red and one explicit
combined card for the same known positive team/player IDs and exact clock,
project only the explicit record before identity assignment, durable provider
health and reconciliation. Do not merge different actors/clocks, unknown IDs
or ambiguous multi-record groups. Keep the supplied slice unchanged.
If the explicit record omits the player name, retain the name supplied by its
same-ID generic companion. Do not turn known attribution into a placeholder.

Subtype refinement is mutable detail, not a new dismissal: preserve UUID,
natural key, debounce and downstream trigger. Existing detail-change writes
publish `fixture.update`; frontend refetches authoritative presentation.
Restricted provider policies retain their existing limits on detail updates.

## Evidence and limits

The provider's [official beginner guide](https://www.api-football.com/news/post/how-to-get-started-with-api-football-the-complete-beginners-guide)
lists `Yellow-Red Card` as a second booking. This is documented-value support,
not a claim that every competition emits it consistently.

Two scoped authenticated read-only event requests on October 26 verified:

- Valencia–Villarreal `1570432`: Elliott 89′ has a generic red with null
  comments, alongside a same-minute yellow.
- Hoffenheim–Leverkusen `1575197`: Prass 90+1 has a generic red with null
  comments, and an earlier 45′ yellow but no accompanying second yellow.

These examples remain generic in production data. ESPN's explicit prose in the
isolated comparison cannot silently enrich API-Football's canonical history.
No historical backfill accompanies this change. Production rollout is an
application-only release under separate approval; no migration is needed.

## Release and rollback

Old API readers can read the existing column, but old workers do not track the
combined-card detail. After this release has stored such a dismissal, rolling
back workers can treat a still-reported combined card as absent. A rollback
must preserve this classification fix or explicitly guard those affected
fixtures; schema compatibility alone is not behavioral rollback safety.
