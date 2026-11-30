# API discovery searches for native video

## Status

Accepted November 30, 2026. The user selected `filter:native_video` for new
TwitterAPI.io searches and a separate retained-data estimate of narrower name
queries. Production rollout requires separate approval; this decision does not
change production state or authorize additional paid probes.

## Decision

Use `filter:native_video` instead of `filter:videos` when a new API discovery
operation first selects its query. Reuse the existing player/team term generation;
do not change names, aliases, OR structure, time windows, cadence or budgets.

- A Temporal version marker preserves old command inputs during replay.
- A replacement execution with saved v1/v2 API state uses its exact retained
  query, including the old filter where recorded. Never rewrite a paid window,
  cursor chain or saved receipt to upgrade the filter.
- Browser histories and the independent browser maintenance canary retain
  `filter:videos`. The shared legacy builder remains available for those callers.
- After native queries enter durable histories, rollback must retain this version
  marker and saved-query handling. A pre-change worker is not a proven rollback.
- Keep current download, exact identity, OCR reuse, event-specific validation,
  selection and source-support rules. Native presence proves neither event
  relevance nor acceptable visual quality.

## Evidence and limitations

The provider's [video-search guide](https://twitterapi.io/blog/twitter-search-videos-api-guide)
describes native filtering as excluding GIFs and external video cards. That is
documented behavior, not a measured result for our workload. Our parser already
rejects non-native video candidates after retrieval; the intended additional
benefit is reducing unwanted billable results before they reach that parser.
Do not infer a savings ratio, exhaustive recall or actual GIF exclusion from
offline query-string tests. Natural or separately approved bounded provider
acceptance must measure the returned inventory.

The [retained-text estimate](../operations/twitter-query-precision-2026-11-30.md)
is a separate diagnostic. It can identify generic
name-token exposure and accepted-source/variant risks, but cannot reproduce X's
indexing, paid repeated returns, missing fields or full selection changes. No
surname assumption, player-AND-team rule or engagement threshold is selected.

The [Twitter discovery ledger](../twitter-api.md) owns implementation/deployment
status. The [live-media proposal](../design/proposals/live-media-discovery.md)
and [issue register](../todo.md#ff-114--redesign-live-media-acquisition-processing-reuse-and-visibility)
retain the broader acquisition and processing follow-up.
