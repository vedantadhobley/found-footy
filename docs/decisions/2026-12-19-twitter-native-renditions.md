# Use public Twitter MP4s from search

**Deployed to both production workers as `69ea627e` on December 19.** The
worker-only rollout preserved the fleet image and all other loaded settings
except the release tag. Both workers passed health, build identity and queue
registration checks. No migration or other service replacement was required.

On December 18, successful search pages produced candidates but the
syndication metadata endpoint returned HTTP 403 even for control posts whose
public MP4s still downloaded. The old classification asserted geography
without evidence. This changes the resolver contract, not the search budget.

- Use the highest-bitrate allowed MP4 on a root video attachment, retaining
  that attachment's duration. First wins equal bitrates. Do not follow quoted
  posts, retweets, arbitrary hosts, redirects, or signed delivery URLs.
- Only the two observed HTTPS `video.twimg.com` AVC MP4 path forms, optionally
  with a numeric `tag`, qualify. Validate again at the download boundary.
  Use the rendition's dimensions for prefiltering, then probe the bytes.
- Keep the canonical tweet URL as the event-scoped candidate identity. The
  historical `video_page_url` evidence slot carries the approved public MP4
  or repeats the tweet URL. The same evidence survives page receipt takeover
  and recovery after the candidate was stored. No schema or public API change.
- Without a qualifying rendition, retain the previous metadata request.
  Metadata 403 means terminal `metadata_forbidden`, not a proven geographic
  denial. Direct downloads never request metadata on failure. Keep the
  [CDN denial policy](./2026-10-15-explicit-cdn-geographic-denials.md).
- Preserve the ordinary [candidate pipeline](../orchestration/event.md).
  No new search, paid per-tweet lookup, or model call is required for resolution.

The previous workers require the video URL to equal the tweet URL on paid
receipts. Replace both workers together with discovery drained; do not roll
back to an older receipt reader while new receipts are outstanding. Existing
terminal outcomes do not automatically reopen. See [FF-089](../todo.md#ff-089--video-cdn-denials-still-exhaust-download-retries).
