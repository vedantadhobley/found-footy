# Video coverage review — November 22, 2026

Read-only production review after the ESPN media rollout. No replay, source
purchase, signup, configuration edit or production mutation was performed.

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

No provider key or authenticated acceptance exists in this project yet. Required
acceptance is three representative searches, two pages each, repeated-ID and
error checks, and a real resolve/download before implementing or enabling the
chosen integration. Any source purchase or production activation is separate.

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

This is an access shortlist, not a chosen or implemented provider. Prefer the
non-Google signup path under the existing identity preference; do not silently
create an exception or enable charging. No application credential was present
or used for either vendor.

The [media ledger](../media-discovery.md), [FF-108](../todo.md#ff-108--espn-clips-can-arrive-after-event-discovery-completes),
and [FF-109](../todo.md#ff-109--restore-broad-video-discovery-after-x-search-suspension)
own the resulting status and next actions. Reddit's
[accepted-access blocker](../design/audits/reddit-media-access-2026-11-22.md)
is unchanged; it is not today's verified replacement feed.
