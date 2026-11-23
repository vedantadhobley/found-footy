# Twitter query-time filter comparison — November 22, 2026

**Result:** both vendors accepted `since_time:`, but this capped sample does
not establish lossless recall. A known native-video tweet from the Milan query was absent inside the
filtered page's returned time span on both vendors. Continuations remained
available but failures consumed the follow-up allowance. Do not claim the
operator is either proved safe or proved to permanently suppress those IDs.

**Production:** unchanged. No provider selection or application query-policy
change was made. The local application still sends no query-time operators.

## Method and access bounds

The user approved another comparison using existing trial credits. A private
one-shot executable limited each provider to **eight search requests total**,
including failures/retries: two existing event queries × two arms × two request
slots. Each arm started from an empty cursor, advanced only on success and
retried unchanged on failure. No saved cursor crossed provider or query arms.

The controls used the unchanged application query builder:

```text
(rio OR ngumoha OR Liverpool) filter:videos
(ardon OR jashari OR "AC Milan" OR ACM) filter:videos
```

Each event first collected at most two unfiltered pages from each provider.
A deterministic shared lower bound was then selected one second before the
25th-newest distinct control tweet, or the oldest observed tweet when fewer
than 25 existed. Both vendors received the identical base query plus that
`since_time:<Unix seconds>` value. No `until`, date-string syntax, `since_id`,
relative-age operator or other query change was introduced.

The Unix-seconds operator is documented by
[TwitterAPI.io](https://docs.twitterapi.io/api-reference/endpoint/tweet_advanced_search)
and [SocialData](https://docs.socialdata.tools/reference/get-search-results/).
Documented support is not evidence of complete recall.

For each event, an exclusive comparison ceiling was frozen before the first
control call. Offline comparison used only tweet IDs whose reported creation
times were inside **[lower bound, ceiling)**, so newly arriving posts could
not count as added recall or an omission. The server received only the lower
bound: late posts could still occupy page capacity and were counted separately.
This is a bounded known-ID comparison, not an exhaustive truth inventory or
a replay of the original event's first-seen window.

| Query context | Shared lower bound UTC | Exclusive comparison ceiling UTC |
|---|---|---|
| Ngumoha / Liverpool | 2026-11-22 18:59:32 | 2026-11-23 01:36:45 |
| Jashari / AC Milan | 2026-11-22 20:25:13 | 2026-11-23 01:37:48 |

Both providers started each paired round together. The next round waited at
least 6.1 seconds after both completed, respecting the trial pacing used in
prior tests. Requests had 35-second deadlines, no automatic retries, refused
redirects and fixed provider-specific credential destinations. Authentication,
credit, rate or longer Retry-After refusals would stop that provider.

The helper passed offline vet/build and an independent bounded-scope review
before results were interpreted. It ran in a non-root, read-only-root disposable
container capped at 512 MiB/one CPU, without production networks, Docker socket,
database/Garage mounts or model access. Only the private evidence directory was
writable. A durable no-rerun marker prevents repeating the spend accidentally.

## Request results

The executable started **2026-11-23 01:36:39 UTC** and completed **01:38:38 UTC**
(November 22 in New York). Every one of the eight slots per provider was used.

| Provider | Query / arm | Call outcomes |
|---|---|---|
| TwitterAPI.io | Ngumoha, unfiltered | 503; identical retry 200 / 21 tweets |
| SocialData | Ngumoha, unfiltered | 500; identical retry 200 / 21 tweets |
| TwitterAPI.io | Ngumoha, since_time | 503; identical retry 200 / 20 tweets |
| SocialData | Ngumoha, since_time | 500; identical retry 200 / 20 tweets |
| TwitterAPI.io | Jashari, unfiltered | 200 / 20 tweets; cursor 200 / 20 tweets |
| SocialData | Jashari, unfiltered | 500; identical retry 200 / 20 tweets |
| TwitterAPI.io | Jashari, since_time | 503; identical retry 200 / 18 tweets |
| SocialData | Jashari, since_time | 500; identical retry 200 / 18 tweets |

TwitterAPI.io succeeded **5/8**, returning 99 tweets; SocialData succeeded
**4/8**, returning 79. Every failed call recovered on its identical permitted
retry. These were upstream search failures, not successful empty inventories,
authentication failures, credit refusals or individual-tweet download errors.

Both vendors returned the same ordered ID lists for each corresponding
successful first-page query/arm. The Ngumoha unfiltered pages were unordered,
including an older native-video post. The filtered pages were internally
ordered and none returned a tweet older than the requested lower bound.

## Known-ID comparison

| Provider | Query | Own control IDs in frozen window | Recovered in filtered sample | Not recovered in capped sample |
|---|---|---:|---:|---:|
| TwitterAPI.io | Ngumoha | 20 | 17 | 3 |
| SocialData | Ngumoha | 20 | 17 | 3 |
| TwitterAPI.io | Jashari | 25 | 18 | 7 |
| SocialData | Jashari | 20 | 18 | 2 |

All these known IDs had native-video evidence. No filtered sample added an
in-window ID absent from its own control. These fractions are **not recall
rates**: filtered paging was incomplete, and one provider obtained an extra
unfiltered page. All successful filtered responses advertised a continuation.

For Ngumoha, three newer-than-ceiling tweets occupied filtered page slots.
All three unrecovered control posts were older than the filtered page's oldest
returned tweet. This does not show filter suppression; continuation depth and
arrivals can explain their absence from the first fetched page.

For Jashari, one absence is more concerning:

- Tweet `2124619165491212699` was returned unfiltered by both vendors at
  **21:40:57 UTC**. The shared lower bound was **20:25:13 UTC**.
- Both filtered pages omitted it, despite including posts as old as
  **20:43:03 UTC**. It was not merely older than the returned page range.
- Retained SocialData metadata identifies a native-video post, not a pinned,
  quoted, retweeted or reply envelope.
- Other unrecovered control IDs were older than the filtered page's oldest
  post and could naturally fall onto later pages.

The interior absence is evidence of a changed fetched inventory. It does not
prove permanent loss: the unvisited continuation might still return it,
especially given observed pagination disorder, and indexing/removal can change
between calls. A future focused continuation check can reuse the retained IDs;
this run did not exceed its allowance to force a definitive answer.

## Credits and retained evidence

TwitterAPI.io reported zero purchased/recharge credits before and after.
The returned bonus field changed **95,500 → 94,585**. That immediate delta
($0.00915 at the documented credit conversion) is not a reconciled invoice.
The 99 returned tweets have a **$0.01485 list price**; do not infer discounts,
free caching or settlement rules from the discrepancy.

SocialData's 79 returned tweets have a **$0.0158 list price**. The user confirmed
free credits were available for this run; no public balance endpoint or exact
remaining balance was verified. Failed requests are uncharged according to
the vendors; actual billing was not independently reconciled. No top-up,
subscription, signup or provider contact occurred. See
[TwitterAPI.io pricing](https://twitterapi.io/pricing) and
[SocialData pricing](https://docs.socialdata.tools/getting-started/pricing/).

Private source, one-shot marker, allowlisted credit snapshots, sanitized tweet
inventories, raw SocialData responses and offline comparison are retained in
Git/image-excluded `tmp/provider-time-filter.0w8IyN/`. No keys, signed media URLs
or tweet text are copied into this public report. No clips were downloaded,
validated, replayed, promoted or published.

## Conclusion

The native-browser failure does not automatically apply to the APIs, and both
APIs support the tested operator. This experiment nevertheless does not clear
query-time filtering for the first application release. Keep the fixed
client-side boundary while deciding the provider; filter use remains a separate
evidence-backed decision, not a requirement of API pagination.

The latest 5/8 versus 4/8 result also does not establish a durable reliability
winner. It follows the prior
[paired provider run](./twitter-provider-comparison-2026-11-22.md), where
TwitterAPI.io succeeded 6/6 and SocialData 4/6. Both require bounded retries and
the locally fixed [FF-110 freshness rule](../decisions/2026-11-22-failed-api-pages-yield-to-fresh-searches.md).
Provider selection and production migration/enablement remain unapproved.
