# Search extraction keeps incomplete observations eligible

## Context

The [September 15 quota research](../design/audits/twitter-budget-scheduling-2026-09-15.md)
captured two tweets before and after their video elements appeared. Marking the
first article observation as permanently processed skipped later video evidence.
The known-prefix shortcut could prevent recovery during following searches.

A separate constructed handler test showed that an infinite optional duration
could make JSON conversion fail, discarding every candidate from that scan.
These are extractor defects, independent of FF-038's shared quota design.

## Decision

For FF-095, retain one small observation per tweet ID within the existing scroll
loop. Distinguish video evidence from successful video handling. An incomplete
article can be reconsidered on later passes; an eligible video is handled once,
whether returned as a candidate or counted toward the known-video shortcut.
Unique article/video counters preserve their meaning across hydration. Existing
promoted, time, ID, exclusion, scroll-limit, and availability rules remain.

For FF-096, optional duration must be finite and positive. Browser extraction
tries media/attribute duration, then the existing duration-label fallback, then
uses zero for unknown. The Go boundary also normalizes non-finite numeric
duration before JSON conversion, preserving the raw input for evidence. Other
malformed fields and genuine browser/feed failures still fail normally.

## Consequences and limits

- No new search, wait, shared service, database field, wire field, or Temporal
  version marker. Future browser calls use the fix; recorded activity outputs
  and completed histories remain unchanged.
- Replays of retained DOM recover all fifteen candidates, versus thirteen
  with the old all-scans policy. These are tweet candidates, not fifteen
  independently validated goal videos.
- A tweet that never exposes its video before leaving the DOM or reaching a
  stop remains unresolved. Delayed indexing and reordered results still make
  three known IDs a heuristic, not complete-coverage proof. No new retry or
  cadence contract is implied.
- The historical research model preserves its pre-fix baseline. Current-handler
  regressions assert the repaired behavior; synthetic offline Firefox tests
  validate the JavaScript's JSON safety independently of Go normalization.
- Implementation is local. Production deployment requires separate approval.
  Existing per-event browsers retain their image until normal removal; this
  work does not restart or mutate them.
