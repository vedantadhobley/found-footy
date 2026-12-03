# Narrow the last Twitter window only after complete earlier paging

Accepted December 3. This changes the last search of a **new natural operation**
using the measured `0,1,2,4,6,9,12,16,20` schedule. It does not change the first
eight windows, their overlap, the final search time, or any processing deadline.

At the first paid reservation for the last window, test whether every preceding
window finished paging (provider exhaustion, not merely a successful page). If
yes, set the inclusive lower bound to activation plus two minutes, rounded down
to the Unix second. Otherwise keep the original floor. The upper bound remains
activation plus twenty minutes, exclusive. Persist the choice with the reservation
before sending; retry, pagination and replacement never recalculate the query.
Earlier enumeration is not proof that the provider has indexed all tweets.

Pin the behavior with the operation, not as a mutable worker-wide setting.
Already pinned operations, other schedules, legacy sources and operator backfill
do not opt in. No schema change. Drain incompatible workers before admitting
new guarded operations; do not downgrade to a reader that ignores the new
policy while such operations may resume. Production deployment is separate.

## Evidence for this boundary

The November 30–December 2 review froze 118 completed, surviving natural
operations at December 2 22:06 UTC. Of these, 65 had full Temporal receipts;
the other 53 histories were unavailable. The 65 accounted for 21,615 of the
29,420 recorded returns. Their 1,989 successful pages included 571 empty
pages ($3.32790 at [provider list price](https://docs.twitterapi.io/pricing)).
Three needed the full-window fallback. Removing the oldest slice for the other
62 excludes 2,165 observed appearances. Holding page boundaries fixed, 100
pages become empty but still incur the minimum charge: modeled saving
$0.30975 (9.31%). Changing a real query can change pagination; this is not an
invoice or a measured production saving.

Across all 118 events, the offline baseline reproduced 224 selected assets'
support and 137 public clips' ranks. The guarded rule removed 19 accepted
sightings of ten exact assets, each already accepted before the omitted tweet
was discovered. Seven public popularity scores fell, but no public clip, first
pick or rank changed. A final ordinary window (minutes 15–20) instead misses
the sole exact source for the published rank-one Harvey Barnes clip.

The [collector ledger](../twitter-api.md) tracks delivery. Shared retrieval
across events remains a separate research question in
[FF-114](../todo.md#ff-114--redesign-live-media-acquisition-processing-reuse-and-visibility).
