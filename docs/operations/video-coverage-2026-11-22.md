# Video coverage review — November 22, 2026

Read-only production review after the ESPN media rollout, followed by an
isolated replacement-search trial. No replay, purchase, signup, production
configuration edit or production mutation was performed.

## Production evidence

At approximately 16:46 UTC, today's surviving timeline contained 42 goals and
eight goals with active shares. Nine ESPN candidates were promoted: eight goals
and Pau Navarro's 90+3′ red card. All nine shares remain active. This is not a
missing share or a failed projection calculation.

ESPN polls have current native event context and return available inventories.
Retained scans for Juventus–Venezia, the other Italian fixtures, Turkish
fixtures, Paris FC–Angers, Hull–Brighton and Augsburg–Mainz show zero clips,
not policy skips or failed HTTP reads. A bounded fresh Liverpool–Manchester
United summary GET also returns an explicit empty video array. The exact rights
or editorial reason is unproven; do not call an empty inventory a regional ban.

The two Spanish fixtures have clips. Racing's three accepted clips have complete
retained processing/publication evidence:

| Event | Native clip | Dense hashes | Matched minute | Active share |
|---|---|---|---|---|
| Zabiri 6′ | `50562207` | 567 frames | 5 | `s_5488069f6fc1` |
| Zabiri 8′ | `50562208` | 597 frames | 7 | `s_439cd5c46648` |
| Guedes 60′ | `50562737` | 340 frames | 59 | `s_7fb0df036df5` |

All three are 1920×1080. Download and hashing passed, vision verified them in
roughly twelve seconds each, atomic placement passed, and `event.update`
publication succeeded. This establishes the natural producer path, not receipt
by a particular browser tab. No download or OCR failures explain today's empty
fixtures. The suspended X search route remains the broad-coverage blocker.

## Confirmed late-publication miss

Yamal's 23′ incident is a **missed penalty**, not a goal:

- Event `27766de6-c50b-4e3c-b371-5b922f2bdedd`, fixture `1649961`.
- ESPN match `401882804`, play `55534087`.
- Discovery finished at 13:45:56 UTC after its bounded polls.
- Clip `50561972` was published at 14:51:08 UTC, 65 minutes after completion.
- Fresh detail explicitly binds the same match/play, is non-premium, permits
  US/desktop and exposes MP4 delivery metadata. No bytes were fetched here.

The existing operator's preview inputs are:

```bash
./scripts/prod-ops.sh replay-event \
  --event-id 27766de6-c50b-4e3c-b371-5b922f2bdedd \
  --operation espn-late-yamal-23-20261122 \
  --mode fresh-search
```

This command was not run. It requires separate approval before adding `--apply`;
fresh-search reopens both configured discovery sources, not ESPN alone. A late
fixture-shared sweep is a design follow-up, not a reason to extend every event
search to hours. Racing's current sampled inventory still lacks Oyarzabal's
45+1′ and Canales's 68′ clips; no recovery is claimed for them.

## Replacement X access

The smallest integration boundary is Discovery's existing `Search` interface:
latest results, stable tweet IDs, timestamps, cursor pagination and explicit
empty/error classification. Preserve query semantics, fixed age floor, candidate
idempotency, validation, graph selection and publication. A replacement client
must not accidentally provision Firefox for new API-backed searches.

Existing Syndication resolution is independent of the suspended login and can
be retained only if representative new API results still resolve and download.
Provider-native MP4 resolution is another option; expiring URLs must stay out of
durable candidate identity. Neither path is accepted by documentation alone.

Current primary-source checks:

- [Official X pricing](https://docs.x.com/x-api/getting-started/pricing):
  $0.005 per returned post, generally daily soft billing dedup; developer access
  and prepaid credit required. No recurring free search plan was established.
- [TwitterAPI.io search](https://docs.twitterapi.io/api-reference/endpoint/tweet_advanced_search)
  documents Latest results and cursors; its
  [video guide](https://twitterapi.io/blog/twitter-search-videos-api-guide)
  documents `extendedEntities.media[].video_info.variants`.
- [Vendor pricing](https://twitterapi.io/pricing): $0.00015 per returned tweet,
  minimum one tweet's charge per request, including empty pages. Signup credits
  up to $1 are one-time, no-card credits, not a sustainable free tier.
- [Vendor limits](https://docs.twitterapi.io/rate-limits): one request per five
  seconds until a top-up, then 20 requests/second shared by the key. Trial
  acceptance must be serial; a trial key alone does not meet concurrent
  production demand.
- [Vendor privacy](https://twitterapi.io/privacy) confirms Google-sign-in
  account creation without passwords. No independent email/GitHub signup was
  established. Do not silently couple the project to Google for this trial.

The prior fourteen days contain 481 distinct discovery runs, not an established
API bill. As one illustration, fifteen one-page scans returning twenty tweets
each cost $0.045 per event on that vendor. More pages and repeated results add
cost. Measure returned items during an accepted trial before setting a budget;
the current query's broad OR terms can return unrelated videos too.

The user selected TwitterAPI.io and supplied a credential for bounded acceptance.
The credential is stored only in an owner-readable, gitignored private trial
file, excluded from Docker build inputs. Production configuration was not edited.
Because it was supplied through chat, rotate it before persistent production use.

The isolated trial made three Latest-search requests using the current query
builder, without added time operators: Rio Ngumoha/Liverpool, Ardon Jashari/AC
Milan and Justin Njinmah/Werder Bremen. All returned HTTP 503 with an explicit
temporary-search-failure message stating that the request was not charged.
Requests were serial and separated by more than the trial's five-second limit;
the trial stopped after three of its six permitted search calls. These are
unavailable searches, not successful empty results. No tweet, pagination cursor
or media bytes were obtained. The initial account-info GET failed at the
transport boundary; that attempt did not confirm authentication or balance.
No account purchase, inference call or production write occurred. The vendor's
non-charge statement is retained evidence, not an independently measured bill.

An explicitly requested retry confirmed authentication: the account-info GET
returned HTTP 200 with `recharge_credits: 0` and `total_bonus_credits: 100000`.
The response reports bonus credits; do not infer that zero purchased credits
means no trial allowance, or treat the bonus field as measured consumption.
Two single-page Latest controls still returned HTTP 503: `Liverpool
filter:videos` in 17.749 seconds and plain `Liverpool` in 15.871 seconds. Both
retained responses again state that the request was not charged. Thus the
failure is not limited to the application's OR expression or video filter.
Five searches across both authorized test sessions have failed; no clip was
downloaded and no adapter was enabled. The
[authentication contract](https://docs.twitterapi.io/authentication) requires
only the API-key header for these reads, not email, username or an X login.

The sixth search succeeded at 18:39:46 UTC: native curl reproduced the vendor's
[homepage example](https://twitterapi.io/) with `query=AI agents` and no explicit
`queryType`. It returned HTTP 200 in 1.075 seconds, twenty tweets with valid
string IDs and creation-time fields, and a nonempty pagination cursor. None of
those general-purpose results exposed a native MP4 variant. This establishes
basic authenticated search access, not goal coverage, pagination correctness or
a working media path. It also disproves a blanket inability to search with this
account. The earlier failures were real; transient recovery, query differences
and the Go/container-versus-curl path have not yet been isolated.

The initial six-search allowance was exhausted and a seventh request was blocked
before execution. The user then approved another bounded batch and one clip
download. The second batch completed with these results:

| Request | Client | `queryType` | Result | Seconds |
|---|---|---|---|---|
| `AI agents` | curl | `Latest` | 503 | 17.942 |
| `AI agents` | curl | omitted | 200; 20 tweets | 3.930 |
| `AI agents` | curl | `Top` | 503 | 19.201 |
| Existing Ngumoha/Liverpool video query | curl | omitted | 200; 20 videos | 1.057 |
| Same video query | Go | omitted | 200; 20 videos | 4.231 |
| Cursor from curl's video page | curl | omitted | 200; 20 videos | 27.794 |

Both explicit-mode failures again state that the request was not charged. The
four successful pages returned eighty items, or $0.012 at list price; this is a
calculation, not independently measured billing. All calls are isolated from
production. No source purchase, top-up, inference or replay was performed.

The two curl video pages contain forty distinct string IDs and valid creation
times, with no within-page time reversals. Page two continues backward from
page one's tail. The same-query Go response contains nine time reversals among
twenty valid items. This demonstrates that Go can obtain media metadata too,
but does not establish a reliable newest-first default across clients/requests.
Do not silently treat omission as a verified Latest replacement. Sorting one
received page locally cannot establish that recent tweets were not omitted by
an upstream relevance-ranked response. The different clients also have different
default headers and request times; the experiment does not isolate the server's
cause or prove that the documented parameter is universally broken.
The Go comparison and second curl page also started about 3.4 seconds apart,
below the trial's five-second spacing. Both returned 200, not 429, but that
comparison must be repeated under strict pacing before attributing its ordering
to the client. The fixed-query explicit/omitted curl controls were separated by
more than twenty seconds and do not have this limitation.

One 1080p, 14.04-second candidate whose text mentions Ngumoha was selected:
tweet `2124580610182389773`. The shipped Syndication resolver returned a media
variant, but its byte request received the explicit plain-text geographic
denial classified as `ErrCDNGeoRestricted`. Zero media bytes were downloaded;
ffprobe, hashing, vision and placement did not run. No alternate quality, host,
egress or credential was tried for that denied asset. This is one inaccessible
candidate, not evidence that every returned clip is inaccessible; see
[FF-089](../todo.md#ff-089--video-cdn-denials-still-exhaust-download-retries).

The user then requested online investigation before contact. The
[support record](./twitterapi-search-support-2026-11-22.md#online-verification-before-contact)
now records the published SDK comparison: our parameter format matches, and the
vendor client also omits empty first-page cursors. No alternate working format
was established. The unordered sample does not by itself prove Top mode.

The user approved the three-call follow-up. Explicit Latest plus `cursor=`
returned 503 in 16.847 seconds; an identical retry after post-completion pacing
returned twenty newest-first tweets in 3.633 seconds; following its cursor with
explicit Latest returned 503 in 14.917 seconds. Every call waited at least 6.1
seconds after its predecessor completed. The successful page has valid IDs and
times and spans 19:44:49–19:41:47 UTC. Explicit Latest is therefore available,
and the earlier parameter-failure pattern is not a proven deterministic bug.
Neither adding an empty cursor alone nor the exact source of the intermittency
has been established as a fix/cause. The single success costs $0.003 at list
price; both errors explicitly report non-charge, not independently measured
billing.

Next: use explicit Latest with bounded transient-error handling and preserved
page progress, verify cursor recovery and a real allowed clip download, then
consider production enablement. Do not substitute omitted or Top mode or claim
that one success establishes reliability. The support record now describes
intermittent errors; contact remains on hold. No application change has shipped.

At that point acceptance remained incomplete: obtain representative pages, verify
stable IDs/timestamps, pagination and repeat accounting, then perform a real
resolve/download before enabling the integration. The test did
establish accepted authentication, video metadata, a functioning default-mode
cursor sample and one correctly ordered explicit Latest page. Explicit Latest
cursor recovery and a successful retained media path remain unaccepted.
Any source purchase or production activation is separate.

The subsequent approved [local implementation](../twitter-api.md) now retains
explicit Latest, bounded retries, shared account admission and durable page
receipts into the existing candidate pipeline. It is default off and not
deployed. A separately approved
[six-search/three-download acceptance](./twitterapi-acceptance-2026-11-22.md)
then recovered a Latest cursor and downloaded three MP4s, all correctly rejected
as portrait. Three searches still returned 503. These basic access checks passed,
not sustained reliability or natural promotion; production and contact remain
unchanged.

One bounded non-Google alternative was also checked:

- [SocialData signup](https://socialdata.tools/signup) exposes email/password
  signup; Google is optional. No account was created.
- [Search](https://docs.socialdata.tools/reference/get-search-results/) uses
  `GET https://api.socialdata.tools/twitter/search`, Bearer authentication,
  `type=Latest` and `next_cursor`/`cursor`. It supplies stable tweet identities,
  creation times and text. A documented comments response has video variants,
  but media fields on actual search results remain unaccepted.
- [Pricing](https://docs.socialdata.tools/getting-started/pricing/) is $0.0002
  per returned tweet. Three empty requests/minute are free; additional empties
  cost one tweet's price. A positive balance is required. Its shared
  [rate limit](https://docs.socialdata.tools/getting-started/rate-limits/)
  is 120 requests/minute.
- The [fulfillment policy](https://socialdata.tools/legal/fulfillment-policy)
  promises unspecified trial balance, while its homepage says no free plan and
  suggests a demo. Do not promise automatic free access. A working keyed balance
  or separately approved credit purchase remains the acceptance dependency.

At this stage SocialData remained an unauthenticated alternative. The later
[bounded SocialData trial](./socialdata-acceptance-2026-11-22.md) established
working Latest/cursors and media access; paired and time-filter comparisons
followed. No account was created by an agent for either vendor and no
subscription or top-up was enabled. The November 23
[release preparation](./twitterapi-release-preparation-2026-11-23.md) records
TwitterAPI.io's provisional selection for a controlled trial, not a production
enablement or reliability claim.

The [media ledger](../media-discovery.md), [FF-108](../todo.md#ff-108--espn-clips-can-arrive-after-event-discovery-completes),
and [FF-109](../todo.md#ff-109--restore-broad-video-discovery-after-x-search-suspension)
own the resulting status and next actions. Reddit's
[accepted-access blocker](../design/audits/reddit-media-access-2026-11-22.md)
is unchanged; it is not today's verified replacement feed.
