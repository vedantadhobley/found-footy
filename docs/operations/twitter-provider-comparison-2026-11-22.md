# Paired Twitter search comparison — November 22, 2026

**Scope:** isolated, explicitly capped comparison after the local FF-110 fix.
Production, credentials loaded by production, football acquisition, inference,
candidate tables, Garage and public projections were unchanged.

## Method and bounds

Two existing event queries used the application's unchanged query builder:
Rio Ngumoha / Liverpool and Ardon Jashari / AC Milan. Both providers received
explicit Latest with no timestamp operators. Each paired round started both
requests together. Each event had three request slots per provider; successful
pages advanced only that provider's cursor, and errors retained it for retry.
There were six search calls per provider, including failures, and no automatic
HTTP retries. Continuations were never shared across providers.

The executable created a no-rerun marker before network access and enforced
the six-call caps. Calls had 35-second deadlines, redirects were refused, and
each round waited 6.1 seconds after both requests finished. Authentication,
credit, rate or longer Retry-After refusals would stop that provider. There
were no downloads, OCR calls, purchases, signups or provider messages.

Search requests ran from **2026-11-23 00:38:43 to 00:39:48 UTC**; the terminal
result and final balance read completed at **00:39:54 UTC**. This is November
22 in the operator's New York timezone. Private evidence is retained in the
Git/image-excluded `tmp/provider-paired-acceptance.oUkAsm/` directory. Keys,
raw account information, cursors and signed media locators are not in this doc.

## Results

| Provider | Call | Query | Page requested | HTTP | Duration |
|---|---:|---|---|---:|---:|
| TwitterAPI.io | 1 | Ngumoha / Liverpool | First | 200 | 3.802 s |
| SocialData | 1 | Ngumoha / Liverpool | First | 200 | 1.872 s |
| TwitterAPI.io | 2 | Ngumoha / Liverpool | Continuation | 200 | 3.453 s |
| SocialData | 2 | Ngumoha / Liverpool | Continuation | 500 | 5.756 s |
| TwitterAPI.io | 3 | Ngumoha / Liverpool | Next continuation | 200 | 1.444 s |
| SocialData | 3 | Ngumoha / Liverpool | Same continuation retry | 200 | 1.666 s |
| TwitterAPI.io | 4 | Jashari / AC Milan | First | 200 | 8.069 s |
| SocialData | 4 | Jashari / AC Milan | First | 500 | 6.081 s |
| TwitterAPI.io | 5 | Jashari / AC Milan | Continuation | 200 | 2.820 s |
| SocialData | 5 | Jashari / AC Milan | Same first-page retry | 200 | 12.185 s |
| TwitterAPI.io | 6 | Jashari / AC Milan | Next continuation | 200 | 2.426 s |
| SocialData | 6 | Jashari / AC Milan | Continuation | 200 | 2.281 s |

TwitterAPI.io returned 120 distinct native-video tweet IDs across six successful
pages. SocialData returned 80 across four successful pages; two calls failed
with HTTP 500. Neither provider returned an authentication, credit or rate
error. Failures were search-request failures, not individual tweet refusals or
empty inventories. The two SocialData failures recovered on identical retries.

The first successful page for each query contained the same IDs in the same
order across both providers. Ngumoha's TwitterAPI.io second page was not
chronological: it mixed older posts with one newer than the first page. The
existing producer marks unordered pages and disallows their floor/seen stop
shortcut; it must not assume Latest guarantees ordered pagination. All other
successful pages in this sample were internally chronological.

Across the bounded Ngumoha inventory, 35 IDs were shared, 25 appeared only in
TwitterAPI.io's sample and five only in SocialData's. Jashari had 40 shared and
20 additional TwitterAPI.io IDs. These are not recall scores: failures meant
the providers reached different depths, and the unordered page changes which
posts fit in a fixed page budget.

Successful-call median latency was 3.137 seconds for TwitterAPI.io and 2.077
seconds for SocialData. This excludes failed requests; the table retains their
delay. Six calls each cannot establish an SLA or a durable reliability winner.

## Trial credits and cost

[TwitterAPI.io pricing](https://twitterapi.io/pricing) advertises up to 100,000
signup credits ($1), with bot-check/network eligibility and a 31-day expiry.
It charges 15 credits per returned tweet and a 15-credit minimum even for a
successful empty request. Trial pacing is one request per five seconds before
the first top-up; this run used a slower interval.

The [documented account endpoint](https://docs.twitterapi.io/api-reference/endpoint/get_my_info)
reported zero purchased/recharge credits before and after. Its returned bonus
credit field changed from **97,300 to 96,100**. That is the observed immediate
balance delta, not a reconciled invoice: 120 returned tweets have a published
list price of **$0.018**, whereas that immediate delta is **$0.012**. No extra
calls were made to investigate settlement or billing timing.

[SocialData's site](https://socialdata.tools/) advertises trying the API without
a card but its FAQ says no standard free plan is offered. No fixed trial grant
or public balance endpoint was verified. Do not assume a particular free amount
or equate a working key with an entirely free account. Its
[pricing reference](https://docs.socialdata.tools/getting-started/pricing/)
lists $0.0002 per returned tweet and no charge for failed requests. This run's
80 results have a **$0.016** list price; the account's actual balance delta and
whether those credits were trial or purchased are unverified.

At normal 20-result page sizes, the predeclared six-call caps implied $0.018
and $0.024 respectively if every call succeeded. They were request caps, not
a vendor-enforced dollar cap: SocialData describes its page size as typical,
not guaranteed. No top-up was authorized or performed. These bounded allowances
are now spent; do not rerun the executable or start an unattended campaign.

## Consequence

Both APIs expose usable Latest and continuation results; both have produced
upstream failures across this and the earlier
[TwitterAPI.io](./twitterapi-acceptance-2026-11-22.md) and
[SocialData](./socialdata-acceptance-2026-11-22.md) trials. This run does not
justify replacing the already implemented adapter with a second adapter.
TwitterAPI.io's six successes also do not erase its earlier intermittent 503s.

The [FF-110 fix](../decisions/2026-11-22-failed-api-pages-yield-to-fresh-searches.md)
prevents one bad continuation from monopolizing later fresh scans. Offline
regressions prove that policy; these live probes test provider availability,
not the production workflow. Any API enablement still requires the separately
approved migration/release and natural candidate-to-publication acceptance.
