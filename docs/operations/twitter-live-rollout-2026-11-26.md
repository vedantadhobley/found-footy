# Incremental Twitter collector rollout — November 26, 2026

**State:** the approved worker-only rollout completed at **18:53:14 UTC**.
Both production workers run `18ff63a39eba38b02384ac9829739be335c1c352`, built
at `18:51:07 UTC`, with zero restarts and the live collector enabled.
API remains on `942f2a21`. No other service was recreated.

## Scope and release source

The implementation is committed on the development branch as `4ee64a32`.
The scoped release branch, `release/twitter-live-windows-20261126`, starts from
the deployed runtime plus documentation-only ancestors. It omits the unrelated
default-off OCR implementation and its pending migration. The schema snapshot,
migration ledger, vision runtime and worker bootstrap are unchanged relative to
the previous production worker `eaa142bd`. No migration was run.

The [selected policy](../decisions/2026-11-26-live-search-uses-incremental-ranges.md)
uses immediate intake, one-minute cadence and overlap, heads through fifteen
minutes, one full-period catch-up at eighteen and a twenty-minute request
deadline. Running v1 operations and operator replays keep their recorded policy.
Only new natural operations may initialize v2.

## Preparation and approved mutation

Fresh preparation ran the full fast gate, scoped disposable-PostgreSQL
regressions and immutable worker-image build in parallel. All completed with
explicit exit zero; the existing non-root permission smoke passed. The clean
release source and unchanged schema were rechecked before recreation.

Only these production inputs changed:

- Worker image/runtime identity became `18ff63a3`.
- The private dotenv gained `TWITTERAPI_IO_LIVE_WINDOWS_ENABLED=true`.

The scoped Compose override preserves the actual loaded Firefox image and every
other worker setting, including 100 ms shared admission, ESPN enablement and
the existing inference contract. Recreation used only `worker`, with no build,
pull or dependency recreation in that step. Every protected container retained
its ID, start time and restart count. API, frontend, Twitter/VNC, databases,
Garage, Temporal and its UI were not redeployed. No push, schedule mutation,
manual replay, historical repair, synthetic search or model probe ran.

Private configuration/build/startup evidence is under
`/tmp/found-footy-live-rollout.Ma9iGd/`. It includes credentials; never print or
commit it. Source preparation remains in
`/tmp/found-footy-twitter-live-20261126.z4Syaq/`.

## Reader and discovery verification

Three v1 searches were running at the initial 18:41 read. They had finished by
the 18:52 pre-roll capture; no recent discovery was in flight at recreation.
The historical August smoke checklist was not changed.

Both workers pass health and exact SHA/image-tag/build-time checks with zero
restarts and no startup ERROR/FATAL emissions in the bounded inspection.
All eight current match readers recovered to `ready`, advanced their session
generation once, held live leases and received new deliveries. The pre-existing
unavailable reader for yesterday's finished fixture `1649996` was already
unavailable before rollout and was not manually repaired.

The first natural v2 operation is Álvaro Rodríguez's 47′ goal in Celta Vigo–
Bournemouth, fixture `1650007`, event
`340b3fcb-0de4-4b7d-be73-afd769cdb3e6`. It activated at **18:54:28 UTC** with
purpose `natural_live`, a pinned sixty-second cadence/overlap and deadline
**19:14:28 UTC**. Its first frozen range was
`[18:49:28, 18:54:28) UTC`; one request returned twelve items and reached
provider exhaustion with zero unavailable outcomes.

The twelve owned candidates produced one promoted, seven duplicate and four
rejected outcomes at the bounded read. Existing REST returned the event in
`searching` phase with one clock-verified clip, share `s_4f574efa9769`, rank one
and popularity eight. This proves natural intake through normal processing and
public projection; it does not independently prove clip authenticity, React
delivery, full-operation completion or a savings percentage.

At the 18:57 read, its ordinary bounds had advanced by one minute per head,
retaining the selected one-minute overlap. Three ranges were enumerated and
the fourth was in progress, with seven reservations, twenty-eight acknowledged
returned items and zero unavailable outcomes. It kept collecting after its
public clip appeared. New Amine Gouiri and Jota Silva operations also initialized
v2 naturally. Final catch-up and complete-operation acceptance had not yet occurred.

The subsequent [completed-cohort review](./twitter-window-value-2026-11-27.md)
reconciles saved receipts and measures overlap/late-revisit value. It separates
older recovery from new tail coverage and records busy-event caps; it does not
establish exhaustive recall or change the deployed collection policy.

Continue observing minute-spaced heads, the final catch-up, raw returned-item
counts, unique candidates and unresolved ranges. No paired paid traffic is
required by this rollout. Disabling new initialization requires a separate
approved configuration change; retain a v2-capable image until existing v2
operations drain rather than rolling those operations back to a v1-only binary.

## Retained query-precision review

At **22:07 UTC**, a scoped read-only review froze the completed Orkun Kökçü
and Junior Olaitan operations for Beşiktaş, fixture `1650004`. It made no paid
search, lookup, download or model call and changed no production state.

The provider documents **up to twenty tweets per search page**, with only
`query`, `queryType` and `cursor` as search parameters. There is no documented
page-size control. Its [search contract](https://docs.twitterapi.io/api-reference/endpoint/tweet_advanced_search)
and [pricing](https://docs.twitterapi.io/pricing) distinguish pagination from
cost: smaller nonempty pages would not reduce the per-tweet charge when the
same inventory is enumerated. The successful-request minimum is a floor, not
an additional charge on every nonempty page. Fewer returned irrelevant or
repeated items, not merely fewer items per page, is the cost objective.

| Completed operation | Request reservations | Returned items | Owned Twitter candidates | Accepted sightings | Accepted variants |
|---|---:|---:|---:|---:|---:|
| Orkun Kökçü | 165 | 2,851 | 1,512 | 60 | 25 |
| Junior Olaitan | 143 | 2,463 | 1,679 | 56 | 31 |

Orkun ended at the request cap, not proven exhaustion. Junior ended with the
catch-up enumerated. Returned items include repeats; owned candidates are
unique within each event. Accepted sightings include promoted, duplicate and
superseded outcomes; variants count their distinct `observed_asset_id` values.
These are pipeline decisions, not independently verified clip authenticity.

An offline caption-clue test folded case and diacritics and compared the exact
recorded player tokens against `besiktas`. It excluded non-Twitter source
references. Across both events, **1,911 of 3,191 captions** mentioned the team
but neither player token. Requiring a player token and the team retained
caption clues for only **18 of 116 accepted sightings**, covering **nine of
56 accepted variants**. Player-only matching retained 33 sightings across
seventeen variants. Neither alternative is established as a safe replacement.

Removing only standalone `junior` clues excluded 55 owned captions and no
additional accepted sightings under this model. The corresponding `orkun`
change excluded 194 captions, including three accepted sightings and the last
matching captions for two accepted variants. Dropping first-name positions
universally is therefore not supported by this sample. Club-only traffic is
the larger observed contribution here; generic `junior` alone is not its cause.

These are **caption counterfactuals, not provider-search replay or measured
savings**. Author identity, quoted/indexed content and search normalization can
explain matches absent from retained text. Twelve captions hit the retained
1,024-byte boundary. Even the existing OR terms were absent from 450 captions,
including 23 accepted sightings; a text-only simulator cannot establish recall.
Support changes can alter selection and singleton visibility even if a clip
remains available through another sighting. No query policy changed.

Future grouped-query experiments must also fix one extraction seam:
`QueryTerms` deduplicates across player and team groups, which is safe for their
current OR union but can empty a required team group when its term also occurs
in the player name. Preserve current behavior until an explicitly tested grouped
policy separates within-group deduplication. Compare accepted media/support
coverage as well as returned-item cost before enabling any narrower query.

Private retained rows and the aggregate report are under
`/tmp/found-footy-query-precision.DRDL3m/`; they are not a durable data store.
