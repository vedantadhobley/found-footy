# Quality graph shadow keeps continuity fallbacks

**Status:** Implemented locally as a shadow proposal; not deployed or a public selection policy.

## Context

The first FF-081 shadow can propose only one full-section direct replacement
for each current clip. An event may instead have two technically better clips
whose direct dHash sections cover different parts of a 720p incumbent. The
incumbent can still be useful as one continuous viewing option. Treating
`covered` as an automatic deletion conflates overlap, quality, and product
presentation.

## Decision

Retain the anchored single-replacement result for comparison. Add a second
pure event-level proposal to the same immutable shadow receipt under
`quality-graph-additive-shadow-v1`:

- Treat every retained exact MD5 as a node. A direct edge exists only after one
  of the two production dHash matcher routes qualifies. Map every qualified
  offset's sustained sections onto each clip's own sampled timeline; union
  sections only for **direct** witnesses. A bridge never transfers coverage.
- Keep current selected clips in the proposed order as continuity fallbacks.
  A retained terminal clip may be proposed ahead of a directly related anchor
  when it has its own accepted share and source, measured pixels, the same
  timestamp-verification category, no reclamation marker, and strict technical
  dominance. The proposal does not
  infer that its Garage object still exists; it records that check as pending.
- Keep every current anchor in its existing relative order. Place directly
  related stronger terminal candidates ahead of the first anchor they qualify
  against; order those candidates by technical partial-order layers.
  Incomparable peers keep their input order. A bridge cannot reorder two
  current anchors. Unknown bitrate, pixels, or cadence cannot act as an
  equality assumption or justify promotion.
- Report direct witness intervals and uncovered spans on each anchor's own
  sampled timeline. Full sampled-hash coverage is diagnostic; it does not remove
  the anchor. An eventual public suppression rule requires a separate decision
  about useful context and continuity.
- Bound graph planning to 64 accepted nodes and 3,000 stored dHash samples
  across those nodes per event. Above either bound, record an explicit
  `node_limit` or `sample_limit` skip and retain the current anchor order.
  This avoids unbounded pairwise alignment work and oversized receipts while
  the shadow is still experimental.
- Project direct source support and FF-078 visibility when exact source
  attribution is complete. Otherwise mark visibility unknown rather than
  fabricating support. Popularity does not enter technical quality.

This can propose two better 1080p clips ahead of a related 720p clip while
retaining the 720p clip. It does **not** assert that any specific encoded 1080p
file looks better: active picture, motion cadence, density, presentation and
event relevance remain distinct evidence. No weighted graph table is added;
edges are derived from the event's retained hashes when the shadow runs.

## Consequences

The proposed order and per-anchor coverage live only inside the diagnostic
receipt. The public selector, shares, rank, support, visibility, API and NATS
remain unchanged. The previous one-for-one shadow result remains in the same
receipt for comparison. This release does not authorize public promotion or
suppression. Before public use, review natural proposed sets, object checks,
FF-078 outcomes, presentation defects and FF-003 wrong-event examples.
