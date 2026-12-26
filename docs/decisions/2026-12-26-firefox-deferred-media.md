# Separate seeing a Firefox post from resolving its video

December 26, 2026 · FF-089 / FF-109

The [first natural sample](../testing.md#ff-109-natural-firefox-baseline)
found that every anonymous metadata fallback failed. Treating the failure as
terminal also excluded a later direct file for the same post.

For new, owned Firefox histories with `ff-089-browser-public-files-v1`:

- A rendered video post counts as seen immediately. An approved public MP4
  starts normal processing immediately. Otherwise store a pending permalink
  with the owning workflow ID in `outcome_detail.browser_wait`. Do not call
  metadata, wait for playback or change the search schedule.
- On a later scheduled scan, an exact repeat still counts toward the seen
  stop. Only an approved file can upgrade the waiting row. Preserve first
  sighting facts, commit file and duration before launch, and never count it
  twice. The [root attachment rules](./2026-12-23-firefox-root-attachments.md)
  still apply. A player unmount alone does not undo earlier root evidence
  in that scan; contradictory evidence does.
- Recovery restores waiting posts separately from runnable files.
  `EndBrowserSearch` rejects remaining waits as `no_public_mp4` in the same
  transaction as the end receipt. Removal, terminal outcomes and other
  producers retain ownership of their rows.

This deliberately forgoes files available only through anonymous metadata
if that endpoint recovers. It cannot recover posts that never reappear with
a usable file. Previous histories retain their commands. No schema change,
new activity, client cutover or additional search is required.

Deploy matching workers and event-browser image after discovery drains.
Do not mix worker versions or roll back over open waits. Validate the
[worker counters](../observability.md) and terminal outcomes on natural events.
