# ESPN CDN directives replace documents

**Date:** 2026-11-03. **Status:** deployed to the independent campaign
continuation on November 4. **Issue:** `AUD-PROVIDER-ESPN`.

## Evidence

The October 30 campaign recorded 5,174 patch errors through November 3,
06:00 UTC. They collapse to 124 distinct fixture/version/payload identities,
not 5,174 independent malformed updates. The decoder assumed every publish
(`P`) or replay (`R`) payload contained another `pl` field. An object without
that nested field returned successful nil bytes and failed during patch application.

A bounded November 3 public read of completed Lecce–Genoa reproduced message
711 as a CDN instruction. Its payload hash
`4532032d73ac64b727dbbaa2251540b9c68c86f3dc47a6433f62ff815a6f7407`
matches 1,878 retained failures. `useCDN` is true; `edgeUrl` identifies the same
topic's checkpoint **710**, not wire message 711. No raw frames or discovery
credentials were retained by the probe.

[ESPN's client](https://cdn1.espn.net/fitt/aec2bd5bbbe8-release-10-22-2026.2.0.5774/client/espnfitt/6447-5a6641b8.js),
module 42600, clears queued deltas, fetches the referenced JSON and replaces
the topic document. It does not apply this instruction as a patch. Reviewed
bundle SHA-256: `7b5b94e99df5cee8cd8971864faa38355d4a2bdb25e315bb81eff7d98285712a`.
Other historical payloads have not been individually reconstructed.

## Decision

- Extend only the isolated recorder's ordered source patch chain. Leave the
  pinned export, original recordings and production application unchanged.
- Recognize an explicit boolean `useCDN` on the wire or its payload object.
  Require an `edgeUrl` exactly matching the fixed HTTPS checkpoint constructor
  for the subscribed topic and a canonical positive version no later than the
  wire message. Reject other hosts, topics, paths, credentials, ports, queries,
  fragments, escapes and redirects. Fetch a reconstructed URL, never the supplied string.
- Check wire continuity before fetching. Keep the source checkpoint version
  separate from the wire ID; never substitute the latter into the target URL.
- Load a bounded JSON object as a full replacement, not a delta. Commit state
  and wire version only after success. Preserve HTTP metadata, cancellation,
  access-refusal stops, Retry-After and existing fresh-baseline recovery on failure.
- Retain replay/live classification: `R` remains a historical baseline; a
  continuous live `P` replacement remains live. Record the HTTP delivery as
  `cdn_checkpoint`; duplicate messages cause no additional fetch.
- Reject missing, null and empty wrapped patch payloads at decoding. Do not
  silently accept unknown objects or broaden unrelated control/direct-patch formats.

## Validation

The complete Fastcast suite passes with race detection and vet. A fresh copy of
the hash-verified export accepts the complete ordered patch chain and matches
the tested source. The capped immutable image build passes all recorder tests,
vet and compilation plus the unchanged campaign coordinator's race suite.

Validated image: `found-footy-provider-evaluation:be0c96b6cc1cb717`, image ID
`sha256:64e9bb165ee24544cf2186f26b9379606b9bfdb19159dd2585a2b7073b571a27`.
A bounded source probe successfully loaded the previously failing 711 directive.
A separate ten-second run of that built image completed with four successful
ESPN observations, including its CDN replacement and subsequent updates through
version 713, with no errors or replay reconnect. It used the existing read-only
Found Footy REST/NATS path and a fresh temporary output directory, not the
running campaign's evidence. This is completed-match acceptance, not proof of
natural in-play CDN timing or of every historical payload's format.

## Release boundary

The campaign pins its image in durable configuration; changing that pin must
not bypass its resume checks, rewrite old segments, extend the approved
November 10 05:00 UTC deadline, or imply continuous coverage across a restart.
No production provider cutover, canonical data mutation or application deployment
is part of this fix. Pairing aliases remain separate work.

The approved [November 4 rollout](../history/espn-cdn-continuation-2026-11-04.md)
closed the idle original coordinator and started a fresh linked continuation on
`be0c96b6cc1cb717`. All 72 prior captures remain intact; the continuation deducts
their attempts and storage from the original aggregate limits. Natural in-play
CDN delivery remains to validate.
