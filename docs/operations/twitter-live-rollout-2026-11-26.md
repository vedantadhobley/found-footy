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

Continue observing minute-spaced heads, the final catch-up, raw returned-item
counts, unique candidates and unresolved ranges. No paired paid traffic is
required by this rollout. Disabling new initialization requires a separate
approved configuration change; retain a v2-capable image until existing v2
operations drain rather than rolling those operations back to a v1-only binary.
