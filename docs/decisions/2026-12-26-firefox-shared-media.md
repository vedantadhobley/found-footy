# Attribute Firefox video shares and reuse the same file within an event

**December 26, 2026 · FF-089 / FF-109 · implementation, pending rollout.**

The [post-release sample](../testing.md#ff-109-attributed-media) counted
hundreds of owner mismatches. It cannot say how many were distinct videos
or how many had usable files. A post can credit another post for its video.
That is different from extracting a video from inside a quote or repost.

## Decision

Keep the [root attachment](./2026-12-23-firefox-root-attachments.md)
rules, except for the owner equality requirement. A single video attached
to a rendered root post may credit a different source post **only** if
both the source status ID and media ID are explicit, valid and consistent.
Use decimal IDs without floating-point conversion. No recursive lookup,
URL inference, extra page or alternate metadata request. Exclude promoted,
quoted, nested, reposted, duplicate or ambiguous attachments as before.
This proves attachment identity, not the goal, quality or CDN access.

Keep one candidate per event and post. Store the optional source post,
media ID, decision and up to 16 public MP4 dimension/bitrate summaries in
`event_search_candidates.browser_media`. Keep the selected URL and
duration in the existing columns. A [pending permalink](./2026-12-26-firefox-deferred-media.md)
may acquire a file once. Preserve its original text and attempt; do not
overwrite known IDs. Retain neither the raw response nor unrelated posts,
headers, signed URLs or cookies. This is candidate evidence, not a log of
every recheck. Historical NULLs stay unknown.

Preserve [in-flight joining](./2026-12-23-share-in-flight-public-mp4.md).
After transfer, require the same explicit media ID, entire approved URL
and duration hint to reuse work. Hold the observed byte identity only
within one event workflow execution. A different URL, even for the same
media ID, gets a chance to improve quality. A replacement execution may
download again. Temporal replay reconstructs the same decisions.

The serialized consumer joins an active hash or vision claim, shares a
deterministic rejection, or credits the current exact representative through
atomic placement. Never carry an old winner or staging key forward. Do not
cache access errors, corrupt transfers or infrastructure failures as verdicts.
No exact owner after failure means normal intake. No reuse by dHash alone.
Keep one vote per accepted post; measure distinct media separately. This
does not change ranking, visibility or the public API.

The `ff-089-attributed-browser-media-v1` marker opts new owned Firefox
searches into both contracts. Earlier histories retain their commands.
Apply the [additive migration before rollout](../deployment.md#compose-files).
