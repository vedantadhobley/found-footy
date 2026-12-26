# Share in-flight public MP4 downloads within an event

**Scope:** FF-089, new EventWorkflow histories only. No route change.

[Attributed Firefox files](./2026-12-26-firefox-shared-media.md) extend
sharing beyond transfer completion when a media ID also agrees.

The December 18–19 recovery had 76 confirmed transfers for 44 distinct
event, public URL and duration combinations. All 32 repeats came from one
event. Fourteen repeats shared a search attempt; 18 spanned attempts.
Attempts do not prove concurrent transfers. Four groups had multiple
stored raw MD5s to compare; none had conflicting values. This is not
evidence that a URL is a permanent content identity.

After registering each tweet, join an outstanding download only on the
same approved public URL (including its tag) and duration hint in the
same event execution. The hint affects prefiltering. The first candidate
owns the staging object. Release the key before processing the result.
Do not cache completed responses, merge across events, or group metadata
lookups, source references or recovered observation bindings.

Each tweet retains its evidence and outcome. A successful transfer supplies
one measured raw MD5 for the group. Existing exact-media and perceptual
matching still decide placement. Deterministic rejections apply to the
group. After a download error, malformed download response or hash activity
error, each waiting tweet gets its own original download budget without
joining again. This can save nothing during an outage but preserves fallback
copies. Never process or clean up the same staging key once per tweet.

The Temporal marker `ff-089-share-in-flight-rendition-v1` precedes recovery.
Prior histories keep separate commands. No schema or public DTO change.
Measure [joined downloads](../observability.md) separately from
[browser availability](./2026-12-19-browser-public-renditions.md).
