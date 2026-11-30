# Retained query-precision estimate — November 30

## Scope and result

The user approved an offline narrower-name estimate alongside the
[native-video filter change](../decisions/2026-11-30-api-searches-native-video.md).
This estimate does not change runtime queries, recommend positional surname
extraction, or authorize production rollout. No paid search or model calls ran.

Dropping the first significant player token removes mostly rejects/failures,
but it also removes accepted sources. Requiring player AND team has much larger
retained-source losses. Leave name matching unchanged pending a more selective
policy and recall evidence.

## Cohort and method

A consistent read-only production snapshot was captured at
2026-11-30 09:46:01 UTC. It covers 265 surviving completed natural v2 operations
started November 26–29 UTC, excluding removed events and operator replays:

- 32,789 Twitter candidates and 121 ESPN candidates.
- 6,005 pipeline-accepted source sightings across both sources, representing
  1,304 observed exact-asset variants in 220 events.
- All saved queries parsed. Player terms were checked against the real
  `discovery.QueryTerms`; remaining saved terms supplied the team branch.

The analyzer uses case/accent-normalized whole-word/phrase matching of retained
tweet text. It does not emulate X indexing. It conservatively retains 4,400
unexplained original matches and 301 texts at least 1,020 bytes long that may
have been truncated. No empty texts occurred. ESPN evidence is never pruned.

## Diagnostic comparisons

Percentages use Twitter candidate records, not paid returned posts. Accepted
means `promoted`, `duplicate` or `superseded`, not human-verified correct footage.

| Hypothetical literal-text rule | Candidates removed | Accepted sightings removed | Exact variants losing all accepted sources | Events losing all accepted sources |
| --- | ---: | ---: | ---: | ---: |
| Drop first player token when at least two; remaining player tokens OR team | 2,798 (8.53%) | 208 | 47 | 2 |
| Last player token OR team | 2,840 (8.66%) | 211 | 48 | 2 |
| All player tokens OR team | 6,381 (19.46%) | 1,000 | 139 | 4 |
| Any player token AND team | 23,493 (71.65%) | 3,301 | 620 | 45 |

Among current unreclaimed root assets with active shares, respectively 28, 28,
75 and 326 lose their own exact-variant accepted-source evidence. These are
investigation sets, **not predicted public disappearances**: direct dHash support
from other variants and graph reselection were not simulated.

Dropping the first token removes 2,491 rejected records and 99 failed records,
but also 208 accepted sightings. Luka Juricic 22′ and Ibrahima Baldé 85′ lose all
retained accepted evidence under that rule. First/last token position is not
culturally valid surname extraction.

### Focused examples

- **Kevin Schade 90′:** first-token removal drops 28 candidates, including two
  accepted sightings, without eliminating an exact variant's source evidence.
  Requiring all player tokens OR team loses evidence for one active-root exact
  variant. Player AND team removes 610 candidates, 30 accepted sightings and
  eight exact variants' source evidence.
- **Junior Olaitan 75′:** first-token removal drops 53 candidates and no accepted
  sightings. All player tokens OR team removes 227 candidates and one accepted
  sighting without losing an exact variant. Player AND team removes 1,222
  candidates, 33 accepted sightings and 17 exact variants' source evidence.

## Interpretation limits and retained evidence

Candidate records are not billed returns. Repeated returns, changed pagination,
hidden indexed text/cards, fuzzy matching, deleted tweets and unreturned tweets
are not reconstructed. Pruning percentages cannot become invoice savings,
unchanged recall claims or a GPU-time forecast.

An exact variant losing its sources is not loss of unique footage. Other variants
may contain that footage; support, root selection, rank and public visibility
can change independently. No public reselection was simulated.

The native-video filter's GIF/external-card exclusion is provider-documented,
not established by this estimate. Natural or separately approved bounded
provider acceptance must measure its inventory and recall.

Private artifacts remain under `/tmp/found-footy-query-precision.ueAWWP/`:
`capture.sql`, `cohort.json`, `analyze.go`, `analyze_test.go`, `report.json` and
`summary.md`. Raw tweet text stays private and is not committed. Three focused
analyzer tests passed in pinned Go 1.25.11 Docker with a 3 GiB memory cap and
`GOMEMLIMIT=2GiB`. The relevant runtime contracts remain in the
[Twitter ledger](../twitter-api.md) and
[FF-114 register](../todo.md#ff-114--redesign-live-media-acquisition-processing-reuse-and-visibility).
