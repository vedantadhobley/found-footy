# Native fixture ingestion and tracking

**State:** deployed at `cc977031` on November 20. Production selects ESPN and
installs new native schedules paused. Production initial ingestion passed and the
three native source schedules are now explicitly enabled; old jobs remain paused. Follow the
[current rollout](../operations/football-source-cutover.md). This connects the
[fixture importer](../football-fixture-import.md) to the existing
[native owner](./football-feed.md), not a second video pipeline.

## Source acquisition and durable membership

`ESPN_MEMBERSHIP_SEEDS` contains explicit `slug:season` pairs. Membership tracks
teams, including their appearances in other competitions. Seasons are never
inferred from the date. `football_memberships` stores one complete bounded JSON
roster and successful refresh time per source/seed/season, separately from
`tracked_teams_cache` and canonical entities. Configured seeds alone form the
tracked union; removing a seed stops using its cache without deleting history.

Each stale seed refreshes independently, with a twenty-four-hour default TTL.
Failed/invalid/empty responses preserve the old roster and old timestamp. A seed
without usable cached or fresh coverage fails closed. Atomic replacement cannot
overwrite a newer success; divergent equal-time receipts fail. Source HTTP and
SQL writes do not share a transaction.

Daily discovery uses UTC kickoff windows: today and tomorrow, then the next day
when tomorrow has fixtures; otherwise scan for the next fixture day and include
its following day. Lookahead is bounded, default thirty days, split into bounded
HTTP acquisitions. All discovered matches validate before canonical writes.
Priorities use the actual competition slug and an explicit fallback, not the seed
league. Existing competition policy is not rewritten by retries.

These discovery/import horizons are application policy, not ESPN quota claims.
The paid provider's daily allowance does not constrain this native implementation,
but that does not establish unlimited ESPN capacity or complete season-schedule
semantics. Live readers attach to known match IDs; they do not replace discovery,
canonical upserts or schedule refresh. Broader prepopulation can change separately
from the source cutover without removing ingestion's responsibility.

## Workflows and recoverable effects

- `FootballIngestWorkflow` freezes config/observation times, refreshes seed
  membership, discovers fixtures, imports canonical data, ensures eligible feed
  owners and publishes dirty fixture IDs. Daily retention reuses existing
  completed-date planning and `DestroyEvent(reason=policy)`.
- `FootballFeedWatchdogWorkflow` lists due/active native-owned candidates and
  repairs activation/owner startup from durable state. It performs no ESPN HTTP
  request. The intended scheduled cadence is thirty seconds.
- `FootballScheduleRefreshWorkflow` refreshes known inactive fixtures through
  the fixed header endpoint, including obsolete kickoffs outside current boards,
  applies eligible schedule changes and assures owners. Its intended cadence is
  fifteen minutes.

**Local FF-113 follow-up, not deployed:** the refresh worklist no longer has a
twenty-four-hour kickoff cutoff. All eligible retained upcoming/deferred native
fixtures share the existing cadence and four concurrent branches. Storage and
activity validation share a 1,000-fixture complete-inventory bound; overflow
fails explicitly. Reader activation and the public discovery horizon do not
expand with refresh coverage. See the
[fixture-freshness decision](../decisions/2026-11-24-native-fixture-freshness-follows-published-inventory.md).

Zero ingest input reads today only. A daily caller must explicitly set
`FetchFuture=true` and `RunRetention=true`; a manual date read does not implicitly
reclaim media. These native workflows replace the intended responsibilities of
daily ingestion and the two global polling loops at cutover; native installation
does not add running jobs alongside them. The slow workflow starts and awaits
the existing orphan-Firefox reaper independently of config/list/source failures
or an empty fixture inventory, with its established bounded retries.

Acquisition, canonical import, owner assurance and NATS publication have separate
activity boundaries. Retries of a committed import return the same IDs even when
the write is now a no-op; effects use all returned IDs rather than losing a
notification/start after a lost commit response. Source errors retain bounded
Retry-After and transient/permanent classifications. No HTTP retry sleep or
admission service is added.

Owner starts use `football-feed-<fixture_id>-<authority_epoch>`, detached from the
short ingestion workflow. Already running is success. A closed owner can restart
with the same identity, without changing authority or bypassing refusal. Repeated
assurance heals a start that encounters an old owner still draining.

## Tracking eligibility and routes

`fixture_source_refs` stores nullable `reader_league`, `route_observed_at` and
`play_observed_at`. Routes come only from validated native match headers. SQL
guards reject route time regression/equal-time retargeting and changes to an
existing first-play proof. Migration adds no invented historical route or play
time. Old reviewed bindings without a route remain non-onboardable until a
verified header supplies it.

`PrepareFixtureFeed` assigns initial ownership only to native-origin rows, or
uses an existing matching ESPN authority. `ReviewFixtureTransfer` is a separate
explicit command for reviewed, never-played legacy rows; it verifies expected
epoch, oriented canonical source parents and absent event/occurrence history.
Normal ingestion never invokes that transfer command automatically.

Never-started NS/PST rows activate only within the configured pre-kickoff window
through six hours after kickoff. Future reschedules and expired delays return
to staging, revoke the lease/readiness/snapshot and reset unfinished evidence,
but retain canonical identity, health causes and refusal/retry controls. Both
staging and active rows remain public; this internal demotion creates no public
recency bump. Slow refresh remains responsible for rediscovery, including an
explicit live start with an obsolete kickoff.

Positive phase/clock/score/incident evidence and existing history protect a
fixture from being treated as never played after an NS/PST regression. Schedule
refresh does not overwrite active played state or drain history. Fresh historical
terminal imports still directly complete; tracked terminal observations use the
owner's normal one-hour grace and pending-work checks.

Route changes revoke the old claim atomically. Reader/reconcile activities check
the pinned route and current active authority before work; stale owners stop and
drain. Claim/delivery SQL also fences inactive routed fixtures. These checks do
not clear acquisition holds, override health or enable destructive operations.

## Configuration and remaining cutover

**Local FF-113 extension, not deployed:** existing import/slow-refresh
transactions can now retain acquired country and season-matching round on
owned staging, leased active and completed fixtures under exact current source,
parent and authority checks. Missing/conflicting known values are not overwritten
by this blank-fill exception. Existing fixture-update/noop recovery is unchanged;
no new activity, schedule, HTTP call or event replay is added. The
[metadata decision](../decisions/2026-11-24-native-metadata-fills-ignore-reader-lifecycle.md)
separates the helper from existing independent route/play maintenance. The
follow-up also reuses already-acquired import headers through the slow writer's
shared guarded schedule projection. Early authority alone no longer blocks an
unplayed schedule correction. Live leases, played/completed history, wrong
authority and older acquired/applied observations still protect football state.
Incoming route/play evidence is persisted only after assessing existing play;
normal recoverable fixture updates and policy-aware owner assurance remain.

Native composition uses `FOOTBALL_PROVIDER=espn`; the default is `api-football`.
The old local runtime flag is removed. ESPN workers require explicit seeds and
never parse/construct the paid adapter. `ESPN_READER_CONCURRENCY` controls the separate
socket activity lane. Native membership TTL, lookahead, unstarted grace and new
competition priority are independently bounded settings; examples live in the
[environment template](../../.env.example).

The [source-cutover path](../operations/football-source-cutover.md) now checks
database and opposite-source Temporal prerequisites before any poller starts,
then installs distinct native schedules paused. It never pauses/deletes the old
jobs or unpauses new ones automatically. Old replicas must stop/drain, and retained
production mappings, consumer nullability and bounded live/restart acceptance
remain required. Native mutation permission defaults off and can only be
enabled with enforced health; it does not enable schedules or transfer authority.

Tests use injected HTTP, virtual Temporal workflows and disposable PostgreSQL.
They are local acceptance, not proof of live coverage or production readiness.
