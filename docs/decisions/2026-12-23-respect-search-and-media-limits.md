# Keep search quota and shared file retry budgets separate

**December 23, 2026 · local only · FF-109 / FF-089.**

Use Firefox's native automation identity. Retire the page initialization
script that altered browser properties and the randomized scroll delay.
Keep a fixed 500 ms render wait (the old upper bound) and cancellation.
This can make a full scan slightly slower. Neither browser identity nor
timing is a workaround for denied access.

The [shared browser stop](./2026-12-22-browser-account-stop.md) also applies
when a recognized search response succeeds (2xx) with an explicit
`x-rate-limit-remaining: 0`. Observe it before first-error aggregation.
Keep the first failure if present; otherwise keep the exhaustion evidence
over a later success. Preserve partial candidates and the real status. Do not
count the interrupted scan as usable. A missing or invalid allowance, a
timeout or a 5xx is not proof of exhaustion.

This stop requires operator review. It cannot recall in-flight requests,
reserve capacity or automatically reopen on a timer. It never stops ESPN.

For [joined public MP4 downloads](./2026-12-23-share-in-flight-public-mp4.md),
an exhausted `cdn_download/rate_limited` failure applies to every tweet
waiting on that transfer. Giving each the original four attempts would turn
three identical requests into twelve attempts. Instead record a separate
failed outcome per tweet, not a rejection or duplicate. No staging object
or measured byte identity is assumed. Other failures retain independent
fallback. This is not a CDN-wide cooldown or a cache for later sightings.

The Temporal change marker `ff-089-share-cdn-rate-limit-v1` is checked
at the affected failure branch. Previously recorded fallback commands
replay unchanged. No new storage, provider switch or permission grant.
