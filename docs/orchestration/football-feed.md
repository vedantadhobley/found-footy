# Native fixture feed ownership

**State:** deployed at `cc977031` on November 20 with reviewed ESPN authorities
and enforce/on configuration. Initial ingestion passed and native source schedules
are enabled. The default source remains API-Football,
but production now selects ESPN and keeps the old source jobs paused. Follow the
[current rollout](../operations/football-source-cutover.md). This implements the
reader/owner part of the [runtime plan](../design/proposals/espn-native-runtime.md)
and local [fixture lifecycle](../football-fixture-lifecycle.md). It now also
evaluates [native semantic health](../native-football-health.md); runtime deployment
does not itself start source readers.

## Ownership and admission

`FootballFeedWorkflow` owns one canonical fixture and source authority epoch,
under `football-feed-<fixture_id>-<epoch>`. Its input also pins a reviewed ESPN
competition route. Changing a slug does not change canonical identity. The
workflow rejects an unexpected workflow ID; it never binds or transfers a
fixture itself.

The default-off [ingestion/controller path](./football-ingest.md) now assures
owners from durable eligibility and verified header routes. A route change
revokes the old claim; reader/reconcile checks stop and drain the pinned old
owner. Closed owners may restart under the same fixture/epoch ID, and a running
duplicate start is success. Restarting never clears refusal or changes authority.

Each enabled worker adds an activity-only `<base>-espn-reader` lane. Its
`ESPN_READER_CONCURRENCY` defaults to sixteen per process, with allowed bounds
one through sixty-four. Excess work waits in Temporal before execution starts;
there is no host service, separate container, fixed request-rate sleep or new
cron. Existing worker memory caps are unchanged. Peak coverage, queued-reader
age and heap use still require bounded live acceptance before enablement.

The reader activity has a six-hour execution ceiling, thirty-second heartbeat
timeout and no automatic activity retry. Each logical restart gets a new
recorded UUID. Worker shutdown/cancellation closes the socket and releases only
that claim. Reusing a token after it already delivered data is rejected, not
treated as permission to restart a local cursor.

## Source delivery and recovery

`ReaderActivities.ReadFootballFeed` claims only after execution admission. It
validates each new participant/competition identity against reviewed canonical
references, including home/away orientation, before persisting its snapshot.
Names never create a crosswalk. Invalid ownership, routing or parent identity
is terminal; transient storage errors stop the reader and allow owner recovery.

Every real source update is persisted serially under a three-minute DB lease
and ten-second storage-call bound. Source inactivity/catch-up limits remain
ninety/sixty seconds. Temporal keepalives prove process liveness only; they do
not renew source readiness. Claim/release and source gaps reset unfinished
[incident evidence](../football-reconciliation.md).

The bridge yields on a classified source failure before the adapter's internal
reconnect wait. Retry deadlines use the maximum of the source hint and bounded
exponential owner recovery, with a deterministic per-fixture stagger. A healthy
ready minute resets local fallback backoff. Long waits use a Temporal timer,
not a reader slot or extended source lease.

**Deployed December 17:** protocol and catch-up failures after both final
timestamps have passed grace use a minimum one-hour durable retry delay.
The owner drains and exits after persistence; watchdog assurance resumes
after the hold. This parks acquisition, never completes or edits the fixture.

**Deployed December 23 in `200cbadc`:** before parking on a Fastcast RC 404 or catch-up
timeout, the owner may attempt [fresh terminal revalidation](../decisions/2026-12-21-espn-terminal-revalidation.md).
The reader revokes the failed stream's readiness before the bounded HTTP
fetch. No transaction stays open during the request. Storage
rechecks both grace timestamps, identity, unchanged result, complete unchanged
incident history, absence of pending work, and trust under the current claim.
The HTTP baseline has a fresh continuity and zero stream IDs. A successful
write notifies the existing owner and waits up to 35 seconds for normal
completion. Otherwise the reader yields to the retry gate; provider refusal
remains sticky and a longer Retry-After wins. This does not start a second
poller, remove an event, or require a clip.

**Deployed December 23 in `7b3c8af5`:** [missed-whistle recovery](../decisions/2026-12-23-archive-final-recovery.md)
can also request a summary for a stale second-half boundary after a prior
protocol failure and a fresh RC 404. First projection releases the reader
slot and parks through grace. It does not retire the fixture.

`fixture_source_state` now retains:

- `retry_not_before`: database receipt time plus a source/recovery delay.
- `access_refused`: sticky acquisition refusal.
- `last_failure`: a bounded reason enum, not upstream prose or a raw response.

The failure delivery and these controls commit atomically. Identical retry
receipts extend neither deadline nor lease; a later shorter hint cannot shorten
an existing hold. Release and a new token preserve controls. A claim cannot
bypass a current hold. Readiness can clear expired retry state, but never
refusal. An explicit reviewed same-authority
[operator recovery](../operations/football-source-cutover.md#reviewed-access-refusal-recovery)
can clear that ban without changing fixture authority or resetting health.
It preserves Retry-After and revokes the old reader. Existing owners finish
draining before watchdog assurance can start a replacement; no forced workflow
restart or upstream probe is added.

These controls close the crash after unavailable persistence but before activity
completion: a successor still honors the refusal or future deadline. They are
transport controls, not native semantic-health enforcement.

## Native health integration

Worker composition uses `NewFootballSourceRepoWithHealth`, with the existing
`PROVIDER_INTEGRITY_MODE` shadow/enforce setting. Source-level policy lives in
`football_source_health`; authority-scoped causes and ordered delivery time live
in `fixture_source_state.health_evidence`. API-Football's health singleton is not
an ESPN baseline. Claims preserve unresolved causes while revoking acquisition
continuity; explicit new authority starts a fresh fixture-health envelope.

Health folds before incident evidence on ordered deliveries and is rechecked
inside reconciliation. The owner's DB-only safety tick also calls
`RefreshSourceHealth` during acquisition outages. Assessment time can advance
without inventing a new accepted source delivery. Source rounds are at least
thirty seconds apart. The [December 17 release](../decisions/2026-12-17-espn-recovery-uses-live-evidence.md)
replaces whole-coverage recovery with three independent live-document
rounds, not three packets from one busy fixture. Source recovery does not clear
independent fixture causes. A source-policy generation change revokes old
destructive credit without restarting a positive candidate's confirmation or
tweet cutoff.

The applied policy composes source and fixture recommendations under the chosen
mode. Readiness/ownership checks remain unconditional. The default-off
`ESPN_MUTATIONS_ENABLED` supplies the same permission to ready reader delivery
and reconciliation. Enabling it with shadow mode fails startup: native mutations
require enforced health, while SQL still checks trusted applied policy, current
and stored permission, live fencing and qualified evidence. No new schedule or
public message is added, and no production setting changed.

## Wakes, deadlines and bounded history

After persisted revision/readiness changes, the reader sends
`football-feed.changed` with only session UUID and delivery ordinal to the exact
owner run. Heartbeats do not send a signal for every packet. Hints can coalesce
or fail: the owner also rereads the database every thirty seconds. This safety
timer performs no ESPN request.

The owner schedules the exact next incident deadline independently of browser,
discovery, media cleanup and publication work. A sixty-one-second deadline is
not rounded to a thirty-second tick. Old-session hints cannot replay facts or
wake stale work into a new session. Canonical reconciliation checks the expected
session again inside its locked transaction.

History normally rotates after a settled soft cycle limit. An unconditional
hard cycle/history ceiling also applies during prolonged pending state or
storage failures. Rotation cancels and drains the old reader before a fresh
claim. It deliberately resets unfinished qualification credit; committed events,
discovery checklists, removed generations and source recovery controls survive.

## Existing pipeline, independent effects

The owner reuses `ProvisionFirefox`, `DestroyEvent`, `ReleaseFirefox`, the
existing Temporal event spawner and `PublishFixtureBatch`. Independent work
does not await a slow unrelated warm-up or cleanup before starting discovery.
Only one operation of each kind for an event is in flight in one owner.

`EnsureFootballEventDiscovery` reloads the current native generation, exact
source/session, active fixture, trigger latch and pending primary checklist
before spawning `event-<uuid>`. It does not reuse a captured scorer/clock payload.
Name-only native actors are searchable; legacy actors retain their prior
eligibility rule. Missing or incompatible explicit native clock targets use the
existing zero/unverified boundary without changing canonical nullable clocks.

Pre-search browser ownership includes a named current native generation at
counter zero. The local [FF-109 handoff](../decisions/2026-12-22-browser-search-ownership.md)
uses `ff-109-feed-browser-owner-v1` to warm only the natural operation for
explicit Firefox. Loss of eligibility withdraws provisional demand without
removing the event. Once confirmed, the bound operation owns its browser
until search ends, independent of pending videos. Legacy browsers retain
the event-level checklist lease.

Removed UUIDs remain cleanup work during source outages, inactive fixture state
and authority transfer. Their historical authority binding remains sufficient
for safe idempotent teardown. Cancellation is followed by share/object teardown
and browser release; failed work cannot silently settle terminal shutdown.

Publication compares canonical structural inputs and status with the last
acknowledged projection, not the transaction-local `PublicChanged` edge. Initial
state and changed structure use `fixture.update` dirty IDs. Clock and same-group
pause changes use `fixture.status`; unchanged reads are quiet. No raw source
projection is published. Gap recovery rereads canonical event membership, so a
lost commit response cannot lose an update. In-flight publication captures its
own target and coalesces newer desired state; failures invalidate acknowledgement
certainty and retry through a full dirty-ID update. Final owner exit requires
the final publication acknowledgement. Async video/phase processing still uses
the existing `event.update` contract.

The local lifecycle transaction projects native status/results and assesses
terminal grace after incident transitions. Its precise future deadline joins
incident deadlines; expired-but-blocked grace does not hot loop. A successful
completion stops the reader and drains effects. Mutation permission defaults off;
production explicitly enables it with enforced native health. This is not
permission for an operator to change production data outside the normal owner.

## Remaining release gates

This runtime executes only when explicitly selected and started against a
reviewed active authority. Native workflows provide guarded onboarding,
ingestion and fast/slow tracking. The
[source-cutover ledger](../operations/football-source-cutover.md) records the
applied migration/bindings, runtime deployment and separately enabled native
schedules. Startup still installs missing jobs paused; changing the selector
alone does not review mappings, transfer ownership or enable routine schedules.

Legacy writer/health isolation, source semantic evidence, source-exclusive startup,
reviewed bindings and coordinated consumer nullability are deployed. The current
rollout records production enablement separately from natural acceptance. The November 17
[bounded real-reader acceptance](../design/audits/espn-native-acceptance-2026-11-17.md)
passed all five eligible goals from a terminal match through the full minute,
canonical dispatch, graceful reader replacement and claim drain. It does not
prove new-goal latency, abrupt-crash failover, peak reader admission or the real
video/publication effects. Native
status/results and guarded grace/completion are deployed; mutation permission
defaults off, with production enforce/on explicitly approved. Do not assume source
withdrawals/corrections are enforced merely because the source or health mode
is selected.

The additive source migrations were separately approved and applied. Disposable
Postgres/Temporal tests cover real claim/delivery/confirmation/spawn/cancellation;
virtual-clock tests cover precise deadlines, lost/stale hints, waits and owner
history. The explicit live test uses disposable stores and fake downstream
effects; that test does not mutate production.
