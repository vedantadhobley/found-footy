# Native ESPN acceptance and retained mappings — November 17, 2026

**Disposition:** bounded acceptance for `AUD-PROVIDER-ESPN`, not a production
cutover. Production still uses API-Football. The
[source-cutover checklist](../../operations/football-source-cutover.md) owns
rollout prerequisites; the [issue register](../../todo.md) owns remaining work.
Times below are UTC.

## Application-owned acceptance

The opt-in `TestFootballLiveAcceptance` passed in 129.51 seconds, from
03:07:13 to 03:09:22, using the source adapter at `b5d46d99` and acceptance-test
SHA-256 `fbf1c2be8265e8f0c4318b2f6691e6855cd6abf0ea72c4792d0c8ea83dbe30b3`.
It subscribed to Canada–Guatemala, ESPN `401929770`, through the verified
`concacaf.nations.league` route. The match had finished 4–1 before this attempt.

The actual header refresh, reader, feed owner, source repository, canonical
reconciliation and Temporal event spawner ran against disposable PostgreSQL
and Temporal. The test used the existing capped helpers and a capped Go runner.
Only the browser activities, event-workflow body and publication activity were
fakes; no Twitter, inference, Garage or production NATS was contacted.

The complete decoded inventory contained twenty-three incidents. All five
searchable supported incidents were goals; the other eighteen were untracked
kinds/scopes. Every eligible play dispatched after an uninterrupted
**60.010742 seconds**, retaining the default minute rather than a shortened
test window. Each obtained one canonical event, its own full-minute audit and
one captured discovery run. The preliminary run also passed; review then added
per-event audit assertions and deferred SQL-row closure so a failed assertion
cannot block pool teardown and final report writing.

The reader lane then stopped gracefully and restarted. Its claim generation
advanced from one to two with a new application session, under the same
authority epoch. Every old source occurrence still pointed to its original
event UUID and generation; every discovery run ID was unchanged and its capture
count stayed one after another thirty-five-second owner safety interval.
Cancellation drained the owner, removed acquisition readiness and released the
lease. Destructive permission stayed false throughout. Three publication calls
reached the fake boundary; they do not prove NATS or browser delivery.

Because the source match was terminal, the test explicitly enrolled it as
active **only in its disposable database**. This represents recovery of an
already-tracked fixture. It is not acceptance of fresh historical ingestion,
new-goal latency, abrupt-crash failover, simultaneous reader capacity, source
withdrawal/correction enforcement, final retirement or the real video pipeline.
The fake event workflow deliberately leaves the real discovery checklist
pending. Production's direct-complete historical import policy is unchanged.

The reusable [test contract](../../testing.md) requires one explicit match ID
and a fresh private report path. Ordinary tests skip it. A source refusal ends
the attempt, changed/missing eligible baseline plays fail as inconclusive, and
reports survive failures without overwriting prior evidence.

## Retained-fixture review

A read-only production snapshot at 02:43 contains thirty fixtures in the
immediate import window: twenty-five staged fixtures, the active Canada–Guatemala
match, and four fixtures completed on November 16. Every fixture has one
oriented ESPN candidate with the same kickoff and corroborated competition.
There are no unmatched or ambiguous pairs in this bounded window. This does
not establish coverage outside the reviewed dates.

The review reused the November 5
[independent discovery evidence](./espn-independent-discovery-2026-11-05.md),
then fetched November 16/17 date-wide scoreboards. Forty of the sixty
participating teams already had retained crosswalk evidence. For the remaining
twenty opponents, the review checked sporting names, the known opposing side,
orientation, competition and kickoff against fresh headers. Expected label
differences include Cape Verde Islands/Cape Verde and
Bosnia & Herzegovina/Bosnia-Herzegovina. These are proposed assignments for
explicit review, not name-based application bindings.

Thirty bounded header requests then passed the application's actual
`ScheduleClient.Refresh` validation. All returned HTTP 200 and retained
participant orientation, competition ID and kickoff. A network-disabled replay
of those bodies passed all thirty validations with zero GETs. The summary batch
retained 4,662,355 body bytes. Requests used fifteen-second deadlines, a 10 MiB
body limit, no redirects, and a finite allowlist; refusal or rate limiting would
stop the batch. No incident comparison or live availability guarantee follows
from header validation.

Two competition references were absent from the earlier inventory:

| Canonical competition | ESPN competition | Verified route |
|---|---|---|
| `36` — Africa Cup of Nations qualification | `8315` | `caf.nations_qual` |
| `536` — CONCACAF Nations League | `19267` | `concacaf.nations.league` |

Provider season labels are not identity equality: the African fixtures report
2027 in API-Football and 2026 in ESPN; CONCACAF reports 2025 and 2026,
respectively. Bind the verified sporting competition and retain ESPN's season
for ESPN acquisition. Do not reject a valid match or retarget a competition
solely because those labels differ.

## Active-fixture disposition

The snapshot contains no stale active not-started/postponed fixture. The five
previously flagged carryovers completed on November 10–13, including
Navalcarnero–Tarancón after extra time. No manual repair is indicated by this
snapshot. Canada–Guatemala was genuinely live; it must finish and drain under
its existing owner rather than be transferred by a global provider toggle.

## Evidence boundary

Raw responses, scoped database exports, candidate crosswalks, request receipts,
hashes and the finite audit source are retained under workspace data at
`data/found-footy/provider-native-acceptance-2026-11-17/`. `mapping/` contains the
thirty-two retained HTTP responses and replay evidence;
`acceptance/report-final.json` contains final normalized application outcomes,
and `acceptance/runner-final.log` retains its terminal test result. The first
passed report is preserved separately. Raw source socket traffic is not retained.

| Artifact | SHA-256 |
|---|---|
| `mapping/manifest.json` | `e9c33cd80d19a4e660060b8442ef6157504ef183d95fb0907339088e4b309b5c` |
| `mapping/crosswalk-proposals.json` | `b677864026a97a9c320cf6892d09ec286c122f8a664f8f34f197fdb99e674d8a` |
| `acceptance/report.json` | `01be2ed1c6e751fd071ba498c1a24169f45db453f513cc46d732ca3468e620e5` |
| `acceptance/report-final.json` | `cea443e3fdd2e6de5d6bbca461b65e2731c910cd7bc77b33f65406361fa559e3` |

Nothing was bound, migrated, transferred, repaired, restarted or deployed in
production. The earlier campaign evidence was not modified. Consumer nullability
and confirmation presentation, reviewed binding application, destructive-cap
enablement and resolved-refusal operator control still gate the cutover.
