# ESPN weekend comparison results — October 26, 2026

**Disposition:** completed read-only comparison, not a provider cutover.
Follow-up remains `AUD-PROVIDER-ESPN` in [the issue register](../../todo.md).
The [initial research](./espn-provider-evaluation-2026-10-23.md) explains source
identity and migration constraints; the [recorder runbook](../../../tools/provider-evaluation/README.md)
describes the isolated deployment.

## Evidence and completion

Reviewed the original thirteen `sat-*`/`sun-*` reports and JSONL recordings
under the operator data directory `data/found-footy/provider-evaluation-2026-10-24`.
Excluded the earlier smoke tests and historical `review-*` replays from these
weekend totals. Original evidence was not rewritten.

All thirteen containers exited zero at their fixed four-hour stop times,
without restart or OOM. This is 52 recorder-hours, 15,575 observations and
261.94 MiB of JSONL. Every window continued at least 94.9 minutes after ESPN
first reported final. Process completion does not imply uninterrupted delivery;
the transport failures below remain part of the result.

## Final incident coverage

Both paths agree on all thirteen final scores and on the final inventories:
**34 surviving goals and four surviving red cards**. Every surviving ESPN goal
has a scorer name and source player ID. The two own goals and three scored
penalties are included in the 34 goals, not additional incidents.

| Fixture | Final score | Goals on both paths | Surviving cards on both paths |
|---|---|---:|---:|
| Aston Villa–Manchester City | 2–1 | 3 | 0 |
| Lens–Paris FC | 2–1 | 3 | 0 |
| Dortmund–Frankfurt | 1–0 | 1 | 0 |
| Como–Sassuolo | 2–0 | 2 | 0 |
| New York Red Bulls–Inter Miami | 2–0 | 2 | 0 |
| Valencia–Villarreal | 1–2 | 3 | 2 |
| Eyüpspor–Kasımpaşa | 0–1 | 1 | 0 |
| Monaco–Lille | 1–1 | 2 | 1 |
| Hoffenheim–Leverkusen | 3–0 | 3 | 1 |
| Freiburg–Bayern | 1–3 | 4 | 0 |
| Inter–Fiorentina | 2–1 | 3 | 0 |
| LAFC–LA Galaxy | 2–2 | 4 | 0 |
| Barcelona–Real Madrid | 1–2 | 3 | 0 |

This is parity against Found Footy's delivered projection, not independent
on-field ground truth or a complete comparison of both providers' fixture
catalogs. The trial explicitly paired selected fixtures, not all weekend games.

## Arrival timing

Recovery baselines, withdrawn events, ambiguous histories, name conflicts and
clock corrections remain excluded from automatic timing.

| Cohort | Comparable incidents | Found Footy first | ESPN first | Median ESPN-minus-FF |
|---|---:|---:|---:|---:|
| Goals | 27 | 19 | 8 | +7.800 s |
| Red cards, incident only | 4 | 3 | 1 | +16.225 s |
| Combined incidents | 31 | 22 | 9 | +7.800 s |

Comparable goal deltas range from −108.616 to +57.904 seconds; their signed
nearest-rank p95 is +52.497 seconds. For example, ESPN delivered Mbappé's 41′
goal about 109 seconds earlier, but his 87′ goal about 58 seconds later.
There is no blanket ESPN speed advantage in this sample.

These compare arrival through Found Footy's existing polling/reconciliation/
REST/Core NATS path against ESPN Fastcast. They do not isolate upstream
provider response latency or measure lead over an actual broadcast.

## Normalizer findings, not missing upstream incidents

- **Red-card actors:** all five observed ESPN card incidents, including one
  later withdrawn, supplied an explicit `red-carded` participant with athlete
  name and ID. Our normalizer ignores that role. Consequently the reports show
  empty actors for all four surviving cards. This is a comparison-tool bug,
  not evidence that ESPN omitted their attribution.
- **Second yellows:** Harvey Elliott at 89′ in Valencia–Villarreal and Alexander
  Prass at 90+1 in Hoffenheim–Leverkusen have generic `red-card` type/slug,
  while the prose explicitly says second yellow. A future adapter must not
  label every generic red as a direct red. These are real coverage examples;
  they do not establish every competition's encoding.
- **Aliases:** Pepelu versus José Luis García Vayá and Raphinha versus Raphael
  Dias Belloli are two strict name conflicts, not missing goals. Casemiro
  versus Carlos Henrique Casimiro is another identity-mapping requirement in
  the Saturday MLS own-goal history. Do not equate provider player IDs or
  replace explicit mapping with broad fuzzy matching.
- **Withdrawn/replaced history:** the unmatched Como 7′ Da Cunha goal and MLS
  anonymous 6′ goal are removed Found Footy history. MLS 7′ Ruvalcaba→Casimiro
  and Monaco 74′ Brunner→Diop create ambiguous historical groups, but each
  final group has one surviving incident on each path. These are not extra
  final goals that ESPN missed.

## Corrections and enrichment

Lens defender Todibo's provisional 48′ card changed to `deleted-after-review`
and left ESPN key events at October 24, 19:59:40.803 UTC. Found Footy's card
was removed at 20:00:02.203 UTC. Both paths converge on the corrected inventory.

Inter's late Zieliński penalty retains ESPN play ID `54269443`, scorer
`177782`, beneficiary team `110` and score 2–1 while the clock changes from
90+8 to 90+7 at October 25, 13:29:32.991 UTC. Found Footy retains its UUID and
player while changing `extra: 8 → 7` at 13:30:00.954 UTC. The audit's identity
correction counters refer to this clock adjustment, not unstable player/play
IDs; timing exclusion is appropriate. No reappearance was recorded.

ESPN provides 22 final assists versus Found Footy's 23. The sole missing assist
is Turkey's Benedyczak 37′ goal: Found Footy has H. Hajradinovic; the retained
ESPN play has only its scorer and no assist prose. Thirteen of ESPN's final
assists arrived later than their goal incident, by up to approximately one
minute; enrichment cannot be required before starting scorer-based discovery.

Twelve matches retain team xG, shot detail and momentum. Turkey has no xG or
momentum and only a goal-derived shot entry, not a full shot map. Missing
optional enrichment is not zero and must not block basic goal processing.

## Transport findings

Recorded ESPN HTTP results are **393 responses, all 200**. No access refusal
or rate-limit response was recorded. These counts exclude preflight/discovery
and internal Found Footy REST resynchronization, so they are not a complete
request-budget measurement.

The ESPN collector records 380 errors:

- 342 identical `patch rejected: unexpected end of JSON input` errors.
- 38 WebSocket read/idle errors, all after final.

Every error is followed by a successful fresh baseline within 6.28 seconds.
The longest successful-observation interval while the previous phase was
actively playing is 50.37 seconds. The reported maximum near 30m41s is
final→final inactivity, not an in-play outage.

Failed raw patches were not retained. Therefore the 342 rejects prove a
collector continuity problem, **not** whether ESPN sent malformed input or our
decoder mishandled a valid frame. They occur across all thirteen fixtures and
require bounded, sanitized failed-input evidence and a reproducer before
assigning fault. Final inventory parity does not prove every transient
incident survived those gaps.

Found Footy's consumer records four brief non-live observations during the
Saturday MLS postmatch window, recovering in 71–88 ms. Its 628 audit gap
markers are 624 scheduled five-minute baseline refreshes plus those four
recoveries—not 628 production outages. ESPN gap markers also include replay
and baseline resets, not solely failures.

Both paths have zero unknown phases and zero invalid inventories. ESPN has
479 unavailable-inventory observations, which remain unknown rather than
empty inventories. Timing across new recovery baselines stays excluded.

## Decision and next work

ESPN is a credible replacement candidate on final incident coverage. This
trial does not justify an immediate cutover or establish future access rights,
an SLA, complete discovery coverage or international/cup parity.

Next, repair the isolated card-role/second-yellow normalization and retain
bounded failed-patch diagnostics so the stream failures can be reproduced.
Keep scorer/assist/clock changes explicit and source IDs stable. Then plan the
canonical identity/provider adapter boundary; do not write ESPN integers over
existing API-Football fixture, team or player identities.

No missed in-play penalty or shootout appeared in this cohort, and no required
incident type was found silently unmapped. Those cases and cross-competition
tracked-team discovery still need evidence. No application code, production
state, original recording or provider configuration changed during this review.

## Subsequent isolated collector fix — October 26

The [collector runbook](../../../tools/provider-evaluation/README.md#october-26-collector-fixes)
records the new card normalization and bounded failed-input diagnostics. The
image builds and passes offline tests/vet; all thirteen sessions were replayed
to new October 26 output directories without rewriting the original evidence.
All 15,575 observations, recorded errors and 34 goal identities/clocks survive.

All four surviving card actors now normalize, including the verified Elliott
and Prass second yellows. This exposes one additional strict alias conflict:
ESPN's Tanguy Nianzou versus Found Footy's Nianzou Tanguy Kouassi. The matcher
correctly excludes that case instead of retaining an unattributed tuple timing;
the corrected combined and attributed timing cohorts each contain thirty
incidents. The original tables above describe the original collector/report,
not silently revised results. Goal timing is unchanged.

A thirty-second read-only completed-match smoke test passed without errors or
a new rejected patch. The historical 342 patch failures are **not fixed or
explained** by these changes: future failures now retain bounded diagnostic
evidence so their cause can be reproduced. No new match campaign is armed;
production's provider and application remain unchanged.
