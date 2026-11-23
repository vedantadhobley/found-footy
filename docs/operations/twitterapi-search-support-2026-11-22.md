# TwitterAPI.io Latest-search support request — November 22, 2026

Prepared, not sent. The latest approved probes proved that explicit Latest can
succeed after a 503; this is now an intermittent-failure report, not a request
to add Latest or proof that the parameter is consistently broken. The user
requested investigation before contact; keep this report on hold. No credential, signed media
locator or raw tweet payload is included. If contact is later approved, use the
existing account's support channel or the email on the
[official contact page](https://twitterapi.io/contact).

## Online verification before contact

The follow-up compared documentation with published client implementations,
not only marketing examples:

- The provider's [AI SDK integration](https://docs.twitterapi.io/integrations/vercel-ai-sdk)
  identifies `@twitterapi_io/ai-sdk`. Version `0.1.0` was read from its
  [published package archive](https://registry.npmjs.org/@twitterapi_io/ai-sdk/-/ai-sdk-0.1.0.tgz),
  without installing or executing it. Its `searchTweets` schema uses `Latest`
  and `Top`, defaults to `Latest`, and sends the same `query`, `queryType` and
  optional `cursor` through `URLSearchParams` to our tested endpoint. Its client
  sets the API-key and JSON Accept headers. It drops undefined and empty-string
  parameters, including the first-page cursor. No extra identity or paid-only
  read header was found in that implementation.
- The independent [Go SDK search implementation](https://raw.githubusercontent.com/bssth/go-twitterapi/master/tweets.go)
  also uses `queryType` unchanged and omits empty cursors. This is corroborating
  implementation evidence, not vendor authority or proof that our account works.
- The provider's [pagination guide](https://twitterapi.io/blog/twitter-api-pagination)
  explicitly treats an empty and omitted first-page cursor as equivalent. An
  explicit `cursor=` was subsequently tested below, not established as a fix.
- The [polling guide](https://twitterapi.io/blog/twitter-to-discord-bot)
  describes late/out-of-order arrivals and deduplication. Our unordered default
  sample alone does not prove Top mode. It still does not establish which mode
  omission used or justify silently substituting it for explicit Latest.

No verified alternate spelling, additional credential or working 503-specific
fix was found. One proposed authenticated empty-cursor probe was blocked before
execution because the two approved six-search batches had been exhausted and
the renewed request authorized online research, not more billable calls. No
additional paid search, vendor message or production change occurred in this
research pass.

The user approved and completed that three-call experiment. Each call preserved
`query=AI agents` and `queryType=Latest`; the first page supplied `cursor=` and
the retry was unchanged. Calls waited at least 6.1 seconds after the previous
call completed, with no automatic curl retries:

| Server UTC time | Operation | HTTP | Seconds |
|---|---|---|---|
| 19:44:51 | First page, explicit empty cursor | 503 | 16.847 |
| 19:45:00 | Exact first-page retry | 200; 20 tweets | 3.633 |
| 19:45:21 | Follow that response's cursor, still explicit Latest | 503 | 14.917 |

The successful page has twenty valid string IDs and creation times, no time
reversals, and a cursor. It spans 19:44:49–19:41:47 UTC. This establishes a
working explicit Latest request without an alternative credential or request
format. Because the first empty-cursor request failed, adding `cursor=` alone
is not a demonstrated fix. The identical retry's success also disproves the
earlier hypothesis that an explicit search mode consistently prevents success.

Both failures again report that no charge was made. The successful page costs
$0.003 at list price; billing was not independently measured. No additional
request, download, provider contact or production change occurred in this
three-call run. Next-page explicit Latest acceptance remains incomplete.

The subsequent approved [local adapter](../twitter-api.md) uses explicit Latest,
bounded retryable failures and preserved page progress. It is default off and
not deployed; it never switches to omitted/Top mode on error. The observed
failure frequency still warrants caution: one successful retry does not prove
production reliability or justify unbounded retries. Confirm cursor recovery
and one allowed real-media download before enabling production discovery.

The subsequent [implementation acceptance](./twitterapi-acceptance-2026-11-22.md)
closed those basic access checks: an unchanged cursor retry succeeded and three
ordinary MP4 downloads passed probing. All were portrait and failed the normal
shape filter. Three of six searches still returned 503; the intermittent-error
report remains relevant, but contact stays on hold and production is unchanged.

## Read-only failure investigation

The follow-up inspected retained responses, headers, cursor shapes, the actual
adapter and the published SDK without making another paid request. The offline
adapter tests passed again. No application or production state changed.

- Five retained failed bodies match the provider's temporary-search-failure
  message, with no tweet array. Earlier failures affect curl and Go, first pages
  and cursor pages, including the short ASCII control `AI agents` and a plain
  `Liverpool` query without the video filter. This is not confined to our OR
  expression, video filter, pagination, language or HTTP client.
- The recent batch used at least 6.1 seconds after each preceding completion.
  The [published trial limit](https://docs.twitterapi.io/rate-limits) is one
  request per five seconds; exceeding it is documented as 429. This does not
  identify any hidden upstream limit, but the recorded pacing does not violate
  the advertised key limit. There is no evidence that buying credits fixes 503.
- Retained failed responses are dynamic JSON from the same Cloudflare region
  as successful responses, not HTML challenge/empty-result pages. Known CF-Ray
  IDs and UTC times remain in the report below for provider-side tracing.
- The recent saved cursors are 428/431/719 characters, ASCII and URL-unreserved,
  with no embedded percent escapes, whitespace or truncation. The client sends
  the exact returned value with the documented parameter names; request/encoding
  tests include reserved characters as well. An identical cursor retry returned
  twenty older posts. No deterministic cursor-format defect was found.
- Requests contain only the unchanged query, explicit Latest and cursor; the
  event time boundary is applied locally. Recorded 503s arrived before the
  35-second deadline. Neither query time restriction nor local timeout explains
  those HTTP responses.

The [error contract](https://docs.twitterapi.io/errors) classifies 503 as a
temporary provider/upstream failure, not an empty search. The provider also
[reports a November 21 X search break](https://twitterapi.io/blog/x-searchtimeline-nov-2026-breaking-change-user-legacy-removed),
but that is context, not proof of this account's failure cause or a confirmed
incident in their service. No public explanation specific to these requests was
found. The supported next step is provider-side tracing with the retained
request IDs; credentials, paid top-ups, time operators and additional retries
have not been established as remedies. No provider message has been sent.

## Message to send

**Subject:** Intermittent 503s on explicit Latest search and cursor requests

We need newest-first search with cursor pagination for a live football-video
discovery application. Our API key authenticates: `/oapi/my/info` returns 200,
the account reports bonus credits, and some authenticated searches succeed.

On November 22, 2026, we tested the same short ASCII query, `AI agents`, using
native curl, HTTPS and the `X-API-Key` header. These three requests were separated
by more than twenty seconds, with no automatic retries:

| Server UTC time | Query parameters | HTTP | Seconds | CF-Ray |
|---|---|---|---|---|
| 19:07:46 | `query=AI+agents&queryType=Latest` | 503 | 17.942 | `a5ea379dbdc14b5f-EWR` |
| 19:08:33 | `query=AI+agents` | 200 | 3.930 | `a5ea391ebbb44b9f-EWR` |
| 19:09:14 | `query=AI+agents&queryType=Top` | 503 | 19.201 | `a5ea39bc8ad75597-EWR` |

All requests used:

```http
GET /twitter/tweet/advanced_search?<parameters above>
Host: api.twitterapi.io
X-API-Key: [redacted]
```

The two 503 responses contained:

```json
{"detail":"This search couldn't be completed right now. Please retry in a few seconds. You were not charged."}
```

The successful response contained twenty tweets and a pagination cursor. With
`queryType` omitted, a football query also returned two newest-first curl pages
containing forty distinct video tweets. A later Go request with the same query
and omitted mode returned an unordered page, so we cannot assume that omission
reliably gives Latest. That client comparison was not fully controlled and is a
secondary observation, not proof of a client-specific fault.

A later strictly paced, approved test did succeed with explicit Latest. At
19:44:51 UTC, `query=AI+agents&queryType=Latest&cursor=` returned 503; the identical
retry returned twenty newest-first tweets at 19:45:00 UTC; following its cursor
with the same query and explicit Latest returned 503 at 19:45:21 UTC. The
successful retry's CF-Ray is `a5ea6e864e0943ac-EWR`. We are therefore reporting
intermittent failures, not claiming Latest is unavailable or asking for a new
feature.

Your [search documentation](https://docs.twitterapi.io/api-reference/endpoint/tweet_advanced_search)
lists `Latest` and `Top`, marks `queryType` required and gives `Latest` as its
default. Could you confirm:

1. Why do the explicit documented modes repeatedly return 503 for this query? Are there any
   search-mode restrictions for bonus-credit accounts?
2. What mode is actually used when `queryType` is omitted? Is it guaranteed to
   select recent results rather than relevance-ranked results?
3. What chronological ordering does Latest guarantee within and across cursor
   pages, and how should a polling client detect or handle deviations?

We need a supported Latest contract, not a fallback to Top or client-side
sorting of an unknown subset. Please investigate the request times and trace
identifiers above and provide the correct supported request or fix.

## Operator boundary

The tests establish request-specific failures, not a confirmed global outage or
a proven cause. No purchase or production change is part of this request. The
separate geographic denial of one clip's CDN byte request is not evidence of a
search authentication failure and is not included as the mode bug.

The [coverage review](./video-coverage-2026-11-22.md#replacement-x-access) retains
the complete acceptance disposition. Raw responses remain private and ignored;
do not attach credential files or unsanitized evidence to a public ticket.
