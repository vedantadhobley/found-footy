# Reddit media access — November 22, 2026

Research requested alongside native ESPN media work. No Reddit adapter, account,
purchase, production change or working feed was created. This is point-in-time
evidence, not a claim that Reddit production coverage is available.

## Observed access

At 01:21 UTC, one unauthenticated GET from the application node to
`https://www.reddit.com/r/soccer/new.json?limit=5&raw_json=1` returned HTTP 403
HTML. Body reading stopped at its configured 128 KiB bound. Probing stopped:
no alternate host, account, proxy or user-agent workaround was attempted.

At 01:22 UTC, [Weir's status page](https://weirapp.io/status) returned HTTP 200
and still reported a Reddit outage. No authenticated provider request was made.
Public documentation alone is not working-feed acceptance.

An independent metadata-only GET to Streamable's documented extractor-test
clip, `https://ajax.streamable.com/videos/dnd1`, returned HTTP 200 JSON with
ready status 2, a 1280×720/30fps MP4 and a 640×360/30fps MP4, both 61.516 s.
No media bytes were downloaded. This proves that one external-host resolver
contract is usable, not that fresh football posts can be discovered.

## Official access boundary

Reddit's [October 8 changelog](https://support.reddithelp.com/hc/en-us/articles/54353370049684-Changelog-October-8-2026)
announces the RSS retirement on November 13 and the end of ordinary new Data API
requests on October 31. Existing/exception approval needs clarification rather
than assuming a new unauthenticated integration is allowed or usable.

The [current developer FAQ](https://developers.reddit.com/docs/guides/faq)
distinguishes Reddit-hosted Devvit apps from external sites/scripts. Devvit does
not issue external API credentials; external integration requires the separate
Data API approval route. The legacy 100-QPM guidance applies to eligible approved
OAuth clients, not unauthenticated requests. Do not treat an RSS URL, Devvit app
or an old rate-limit page as a production access grant.

## Documented third-party shape

Weir documents a newest-post listing:

```text
GET /v1/reddit/subreddits/soccer/posts?sort=new&limit=25
```

Its [listing contract](https://docs.weirapp.io/reference/reddit/getSubredditPosts)
includes native post identity, title, creation time, permalink, destination URL,
domain, crosspost parent and removal category. Pagination uses
`meta.nextCursor`, up to 100 posts/page and approximately 1,000 posts total.
There is no `sinceId` parameter, and `time` does not constrain `sort=new`.
These are documented fields, not an accepted authenticated sample.

The [billing contract](https://docs.weirapp.io/billing) charges one credit per
request plus three per returned post, including repeated posts. The 5,000-credit
monthly allowance funds about 65 full 25-post pages, not a sustained free
minute-by-minute feed. Do not buy access or create a paid integration without
approval, particularly while the provider reports an outage.

## Intended ingestion and resolution

One shared subreddit feed should serve all active discovery windows. Persist
post identities before advancing its durable checkpoint. Paginate back to known
posts, route locally to eligible events, and do not count repeated feed returns
as additional popularity. Falling out of the newest listing is not deletion;
retain explicit refresh/deletion handling for stored source observations.

Resolve videos separately from feed access:

- External hosts need explicit adapters and bounded URL/redirect policy. The
  [maintained Streamable extractor](https://github.com/yt-dlp/yt-dlp/blob/master/yt_dlp/extractor/streamable.py)
  provides the metadata contract used by the successful probe.
- Native Reddit media can require parent-crosspost resolution and DASH/HLS
  audio/video assembly; an MP4 fallback may be silent. The
  [maintained Reddit extractor](https://github.com/yt-dlp/yt-dlp/blob/master/yt_dlp/extractor/reddit.py)
  records those cases. Weir's listing does not establish native video delivery.
- Deleted/removed posts, unsupported hosts, text-only posts and crosspost loops
  need explicit outcomes. Never forward arbitrary destination URLs to the
  existing X resolver.

Accepted media must enter the same download/probe/content/clock/hash/selection
pipeline. The feed must not become a parallel validation implementation.

## Next acceptance gate

Obtain a working approved feed route, then retain a bounded sample covering two
pages, a crosspost, a removed post and external/native media metadata. Validate
freshness, cursor/checkpoint behavior, repeated-post billing, host resolution and
deletion obligations before implementing or promising production coverage.

The [media ledger](../../media-discovery.md) and
[FF-107](../../todo.md#ff-107--reddit-media-requires-an-accepted-fresh-post-feed)
own the current plan and dependency status.
