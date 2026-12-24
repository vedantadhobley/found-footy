# Decline playback bytes on guarded search pages

**December 23 Eastern · FF-109 · tested in dev, not deployed.**

The [browser profile](../testing.md#ff-109-offline-browser-memory-profile)
showed that paused players can hold hundreds of MiB of shared memory.
Keep the 2 GiB event limit. A search needs a rendered post and
[its own attachment](./2026-12-23-firefox-root-attachments.md), not decoded frames.

Install a page-local Playwright route before guarded search navigation.
Decline GETs to the exact HTTPS video CDN for playback files and segments.
Use path suffixes, not request type: segmented players also use fetch/XHR.
Leave manifests, images, timeline JSON and unrelated traffic alone. Setup
failure closes the page before navigation. Record only counts of acknowledged
blocks and abort errors. Neither a local block nor a player failure counts
as a failed timeline. Existing login, quota and refusal checks still apply.

Routing can affect browser caching. A site can retry fragments, drop a
player or expose less duration information. Do not weaken root identity
checks to compensate. Verify real-event coverage independently of the
[broadcast control](../testing.md#ff-109-playback-suppression-acceptance).
No context-wide route, raw login change, browser session in downloads,
worker policy change or production enablement.
