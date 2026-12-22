# Retain eligible public MP4s in browser results

**Status:** Source only. The [paired media check](../todo.md#ff-089--video-cdn-denials-still-exhaust-download-retries)
proved metadata failure on three posts whose known public files still
downloaded. It did not establish how commonly browsers expose those files.

Keep the browser's original tweet permalink as the candidate key. Reuse
the [existing public rendition contract](./2026-12-19-twitter-native-renditions.md)
only for one unambiguous video attached to the post itself. Accept one
explicit source, never a poster, inferred path, signed URL, blob or playlist.
Later observations in the same scan can fill a missing link once for the
same permalink. Do not change pagination, start a second search, fetch
extra metadata for direct failures or add provider requests.

The browser and worker filter the media field before durable intake.
The workflow and downloader accept exact HTTPS X author or canonical
permalinks for direct files. Paid receipts still require canonical IDs.
Unsupported results keep the metadata path. The original download,
validation, retry, deduplication and placement policies remain in force.

Update workers before emitting new browser evidence. No schema or public
response changes. Before considering activation, compare `direct_mp4s` with
`videos_found` on authorized observations and confirm successful downloads
separately. A zero count is possible; do not treat this as restored discovery.
