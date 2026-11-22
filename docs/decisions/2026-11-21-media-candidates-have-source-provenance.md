# Media candidates have source provenance

## Decision

Add stable source references to the existing candidate lifecycle, starting with
optional ESPN discovery. Keep one validation, fingerprint, selection and
publication pipeline. Do not pass ESPN pages to X Syndication or persist signed
download URLs as identity.

Retain historical Temporal/SQL names as a compatibility envelope. Nil reference
means historical Twitter; explicit references pin an adapter/native identity.
An additive nullable `source_ref` column enforces shape, required native play
context and canonical ESPN URL. Application writes check that context against
the immutable event occurrence, including late outcomes for removed generations.
The existing event/page uniqueness also makes repeat ESPN polling idempotent.

Track progress independently, join producers before completion, and apply
retry-only replay scope to every source. Do not change popularity, public
contracts, football authority or X budgets incidentally.

## Tradeoffs

Fixture read coalescing is worker-local, not a fleet quota guarantee. Download
retries still resolve fresh metadata. This avoids another service or workflow.
Fresh clip detail must identify the expected native game/play before media bytes.
No headline or publication-time heuristic substitutes for missing/contradictory
binding. This gate runs at the existing download boundary, not a new workflow
or pre-processing batch. All normal content/clock/hash/selection gates remain.

Missing geo/device fields are retained as unknown, not fabricated bans or
worldwide permissions. An ordinary request in the confirmed context may proceed;
explicit policy types/lists, premium, embargo, expiry and CDN denials still govern
access. Never change context or authentication to bypass a denial.

Media is default-off. Explicit acquisition context and source restrictions are
independent of football-data availability. Metadata does not prove playable
bytes or rehosting permission. Reddit/replacement-X access remains separate,
not unimplemented adapters presented as enabled capabilities.

The [media-discovery ledger](../media-discovery.md) records implementation,
validation and separate production migration/rollout gates.
