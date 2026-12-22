# Revalidate expired ESPN finals

**Accepted in source, December 21.** The [one-hour parking rule](./2026-12-17-espn-recovery-uses-live-evidence.md)
limits retries but cannot retire a fixture once its Fastcast topic has expired.
Health recovery for the source does not restore a missing match document.
The presence of a video is not a completion requirement.

After both final timestamps pass grace, a Fastcast protocol RC 404 or catch-up
timeout may trigger one fresh ESPN summary under the existing reader claim.
Do not do this for live matches, arbitrary protocol failures, access refusals
or rate limits. Only explicit terminal evidence for the pinned match and
competition qualifies. Resolve missing player roles by [play and athlete
identity](../espn.md#delivery-and-readiness), never by array order.

HTTP has no stream cursor. Before fetching, commit a catching-up state
with a fresh continuity and both message IDs zero. The owner cannot keep
using the failed stream's ready state while HTTP is pending. A dedicated
transaction checks the current fence and database time,
reviewed parents, final result, complete inventory, matching settled
occurrences, downstream completion and enforced trust. No ordinary Fastcast
ordering rule changes. A disagreement requires separate investigation, not
an automated historical correction. Never invent a missing goal or a winner.

Only the [ordinary fixture owner](../orchestration/football-feed.md) may
complete the fixture. An accepted summary is a short opportunity to reconcile,
not a new schedule or permission to run media discovery. Unresolved cases park
again. The tradeoff is bounded additional traffic for expired finals, and
continued holds when the available archive cannot corroborate the live record.
No migration or change to public data shapes is needed.
