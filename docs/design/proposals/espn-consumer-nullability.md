# Native event consumer handoff

**State:** native producer contract and nullable live data are deployed. The
consumer changes from `f6bc61e` and compatibility correction `d7643c9` were
isolated as `0361595`; both scoped frontend and BFF are deployed and verified.
The later [source cutover](../../operations/football-source-cutover.md) records
Found Footy's schema/backfill, reviewed bindings, ESPN release and enabled native
schedules. These releases do not prove that every already-open old browser tab
loaded the compatible bundle; explicit old-client handling remains an acceptance
boundary, not a verified result here.
The [canonical storage ledger](../../football-canonical-storage.md) owns backend
behavior; the [confirmation-state decision](../../decisions/2026-11-17-confirmation-is-a-public-state-not-progress.md)
settles display policy. No new DTO field, endpoint or NATS subject is needed.

## DTO delta

Event identity, kind, phase, presentation and videos remain. Missing precision
can now be represented without losing a known name:

```json
{
  "presentation_state": "confirming",
  "minute": null,
  "extra": null,
  "period": "",
  "player": { "id": null, "name": "Named scorer" },
  "assist": { "id": null, "name": "Named assister" }
}
```

`minute` is `number | null`. Player/assist remain nullable objects, but an
object's ID can be `number | null`. Do not discard a name-only object or invent
an ID. Event UUID, fixture ID and team ID remain required; nullable player IDs
must not weaken team validation. Period is `""`, `first_half`, `second_half`,
`extra_first`, `extra_second` or `shootout`; empty means unknown, not first half.
Do not infer period from minute or display unknown minute as `0′`.

Backend labels, presentation state, team side and historical scores remain
authoritative. Null score context never falls back to final fixture score.
Render an unknown clock without dropping the event or its known name.

`presentation_state` remains `unidentified`, `confirming`, `searching`,
`complete`, or `removed`. A name-only player can be `confirming`, `searching`
or `complete`; a null player ID is not an unidentified actor. Render the state
directly. State and clip presence remain independent.

Show confirmation without a poll fraction, percentage or browser countdown.
`debounce_count` stays numeric on the producer wire as a deprecated legacy
diagnostic; it can be zero throughout native processing. The clean BFF/browser
type should ignore it, not require it for accepting an event. The underlying
sixty-second window can restart after source interruptions; state is not an ETA.

The same shape serves targeted events, fixture event arrays and search. Existing
legacy non-null values remain numbers. `fixture.status`, `fixture.update` and
`event.update` keep their subjects/responsibilities. Missing-parent recovery
still fetches the authoritative fixture.

## Reviewed consumer baseline

Read-only source review against Vedanta Systems `1014a09` found these concrete
gaps, subsequently addressed by the reported consumer commits above. This
preserves the review baseline, not a claim of current deployment:

- `src/types/found-footy.ts`: `Player.id` and `FootyEvent.minute` are numeric-only;
  events also lack `period`. `FootyEvent.team` currently reuses `Player`, so split
  the required team reference from the nullable-ID actor type.
- `src/server/routes/found-footy.ts`: `GoEvent` repeats the numeric-only types,
  and `reshapeEvent` drops `period`. Preserve nullable actor/clock values and
  explicit period through ordinary reads, search and retained targets. The old
  producer omits `period`; the ingress adapter may normalize that absence to
  the contract's unknown empty string without inferring a period.
- `src/lib/found-footy-live.ts`: `isFootyEvent` rejects null minutes and its
  shared `isPlayer` rejects null actor IDs. These guards protect snapshots,
  targeted updates and recovery; leaving them unchanged rejects valid native
  data. Separate team/actor validation and stop requiring `debounce_count`.
- `src/lib/found-footy-display.ts` and `src/server/og-card.ts`: subtitle
  interpolation currently prints `null'`. Omit the unknown clock token or use a
  neutral unknown-clock treatment. Never substitute zero or the current match
  clock. Keep a genuine numeric zero distinct from null.
- `resolveRetainedTarget` in the BFF sorts with `a.minute - b.minute`, which
  treats null as zero. Preserve the ordinary authoritative event order; replace
  an existing target in place. When merging an absent historical target, retain
  the siblings' relative order, keep unknown clocks distinct and do not claim
  an unknowable chronological position. Do not reconstruct scores or introduce
  a sort token to repair this.

The browser already derives confirmation/search indicators from
`presentation_state` and has **no three-step progress widget**. Keep that generic
state-driven behavior. Do not add provider detection, progress simulation or
new timing logic; visible confirmation wording may say "Confirming".

## Consumer acceptance

The coordinated cutover requires BFF and browser nullability acceptance before
real native rows. The checklist covers the complete path, not only TypeScript
declarations; deployment alone does not establish every natural delivery case:

- Window snapshots, fixture refetches, search/highlights, event updates and parent
  recovery all accept unknown clocks and name-only scorers/assists.
- Reload/reconnect and retained shared links preserve that same projection.
  An unclocked removed target remains explicit historical context, not restored
  public fixture membership.
- Generic confirmation works with the diagnostic counter absent from the clean
  model; searching/complete work with no clips, and clips do not imply completion.
- A null actor remains distinct from a named actor with null ID. Team/fixture
  IDs remain numeric and malformed scalar types are still rejected.
- Later clock/actor-ID enrichment replaces the same event UUID; neither a
  missing player ID nor a missing minute becomes a client-side row identity.
- Numeric legacy events remain unchanged. Old producers without `period` remain
  readable while new explicit periods pass through without inference.
- Browser subtitles, video-modal text, download naming and crawler/OG metadata
  never expose `null`, `undefined`, a fabricated `0'` or a final-score fallback.
  Goal rows retain their existing unknown-score layout when context is null.
- A missing event/parent during `event.update` still recovers the authoritative
  parent; no partial append, guessed removal or frontend chronology rebuilding.

Producer regressions reuse the existing in-memory read ports across window,
targeted fixture, search and targeted event routes. They assert explicit JSON
nulls, preserved names/period, legacy numeric values, counter/clip-independent
state, unknown score context and removed-target access. They do not replace
consumer tests or a coordinated release.

## Deployment order

An isolated November 17 release candidate applies the complete `f6bc61e`
patch to the deployed frontend baseline `c0a3cc3`, followed by only the BFF
router and router-test changes from `d7643c9`. Both code patches apply cleanly.
The latter commit's documentation depends on unrelated development documentation;
port the relevant contract text separately. Do not deploy the exploration HEAD
or include viewport, rotation or shell changes merely to obtain this contract.

The extracted candidate passed the Found Footy unit/route suite, type-check and
production build using the deployed BFF image's dependencies. Its package and
lockfile hashes match the candidate's baseline; development dependencies differ
and are not the release validation authority. This is source/build acceptance,
not a production image, deployment or live NATS/browser-delivery claim. The
consumer release is recorded as source `0361595`, BFF deployment record
`1c2e0da` and frontend deployment record `34dbd56` on
`release/2026-11-17-nullable-events`; the active development checkout was not
changed. Both consumer services are now deployed from that scoped source.
The same candidate's built assets passed the existing nullability regression
in Chromium and mobile WebKit with mocked football REST/SSE. Coverage includes
snapshots, search, enrichment, reconnects, removed retained targets and modals;
it does not substitute for public post-release verification.

Consumer-reported Chromium/WebKit regressions, type-check and production build
passed. Its compatibility correction temporarily forwards the producer's raw
counter for older browser bundles while removing it from the clean model's
requirements. Scope the release to these changes: unrelated video-rotation or
shell work is not a prerequisite.

The scoped BFF was deployed first and passed public health, REST/search,
SSE heartbeat/reconnection, btop recovery, retained-context/OG/media and
Chromium/mobile-WebKit old-bundle acceptance. Environment hashes match the old
BFF and unchanged-service identity checks passed. Its source is `0361595`;
at that consumer-only checkpoint Found Footy remained on `4a45e2a`. The matching
frontend subsequently deployed at `0361595`; its public bundle bytes match both
the image and the previously
accepted candidate. Chromium/mobile-WebKit nullability regressions passed
against the exact public bundle, followed by real-data and retained-link smoke
checks. Only the frontend changed during that second rollout. One natural
fixture-status receipt was observed, not natural `event.update` application or
a native nullable production row. The consumer repository owns detailed evidence.

Consumer deployment is complete. Already-open old tabs or installed-app sessions
must load that bundle to accept nullable producer responses; deploying new assets
alone does not update them. The later native enablement is recorded in the
source-cutover ledger, not established by the consumer-only checks above.
Those checks do not prove every old session reloaded. There is no version
negotiation or forced reload.
Do not roll the BFF alone back to `9fec751`, which omits the required period;
changing frontend assets alone also does not downgrade already-open new tabs.

The consumer change must remain backward-compatible with the old numeric
producer. Verify both shapes, then deploy the consumer before nullable producer
responses can reach users; do not assume only native rows can contain a
name-only actor. Use the separately approved
[cutover process](../../operations/football-source-cutover.md) for producer and
migration deployment, then enable native writers only after both sides pass
acceptance. Do not use
this handoff as permission to deploy, bind identities or change source ownership.
