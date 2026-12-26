# Match rendered Firefox posts to their own public video attachments

The [December 26 decision](./2026-12-26-firefox-deferred-media.md) supersedes
the first-scan-only restriction and permalink fallback for new owned searches.
The [attribution decision](./2026-12-26-firefox-shared-media.md) narrows
the owner equality rule for explicitly credited root videos.

**December 23, 2026 · local source only · FF-109 / FF-089.** The
[broadcast control](../testing.md#ff-109-broadcast-transfer-control) proved
one cookieless transfer. The rendered player used a browser-local handle;
the search response already carried a public MP4 for the post.

## Decision

Extend [explicit browser renditions](./2026-12-19-browser-public-renditions.md)
inside guarded search only. DOM extraction still decides membership, order,
time boundaries, previously seen posts and ownership. An approved explicit
DOM file wins. A single root player with a blob, media object or missing
source may gain a file **before that scan returns**. Never create a candidate
from a network response alone. A later scan cannot upgrade a seen post.

Use only completed main-frame JSON responses from recognized search
timelines on that page. Join the top-level entry and result IDs to the
original post ID. Require matching optional legacy and media owner IDs,
one video, no promoted, quoted or repost context and no duplicate entry
for that post. Pair the highest-bitrate allowed public MP4 with its own
duration (zero when unknown). Reject signed URLs, playlists, nested media,
inferred paths and ambiguous ownership. Neither playback order nor the CDN
asset ID proves post identity.

Read the browser's local response buffer outside callbacks, never issue
another network request. Limit inspection to eight responses, 4 MiB per
decoded page and 8 MiB per scan. Check declared length when available.
Playwright materializes a whole body before a decoded-size check; these
are parser limits, not a bound on the driver's peak memory. Do not wait
for unfinished responses. Unreadable, malformed or oversized evidence
discards optional matches. Cancellation, account stops and interrupted
scans cannot apply upgrades. Preserve existing partial results.

[Passive accounting](./2026-10-16-twitter-admission-starts-with-passive-accounting.md)
stays body-free. No raw response, unvalidated URL or parser error enters a
log, audit, workflow or database. The existing video fields carry only the
validated URL and duration. Unmatched posts keep the existing permalink
path. Neither path shares browser credentials with the downloader.

No new public or internal response fields, Temporal command, migration,
source switch, account admission or deployment. The
[worker and browser rollout gates](../design/proposals/discovery-route-and-browser-ownership.md#acceptance-and-rollout)
still apply.
