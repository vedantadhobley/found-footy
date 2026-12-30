# Read API and live-feed contract

This is the as-built integration contract for Found Footy consumers. REST is
the state authority. NATS messages are low-latency hints that tell a consumer
what to update or refetch. Found Footy does not expose SSE or WebSockets; a BFF
owns browser transport and reconnect behavior.

Implementation authority is
[`internal/api`](../internal/api/) for HTTP and DTOs, and
[`internal/infra/event`](../internal/infra/event/) for NATS. The workspace
schemas in the separate NATS workspace own shared envelope and payload
validation. That checkout is not bundled with this public repository; the
local path is `~/workspace/nats/schemas/`. Cross-project ownership is recorded
in the workspace-only
[dhobley messaging topology](../../../vedanta-dhobley/docs/topology.md#messaging--events).

## HTTP surface

The API uses Chi and serves these routes. There are no single-fixture or
single-event path routes.

| Method and path | Contract |
|---|---|
| `GET /healthz` | `200 ok` for the API listener. |
| `GET /api/v1/fixtures` | Flat fixture array containing every staging/active row plus completed fixtures on the newest configured UTC kickoff dates. This is the initial and reconnect snapshot. |
| `GET /api/v1/fixtures?ids=1,2` | Flat fixture array for up to 200 IDs. Unknown IDs are omitted; older retained rows remain addressable. |
| `GET /api/v1/events?ids=<uuid>,<uuid>` | Flat event array for up to 200 IDs. `ids` is required; unknown IDs are omitted. |
| `GET /api/v1/search?q=<text>` | Up to 100 publicly-windowed complete fixtures, kickoff-newest first, matched case- and accent-insensitively by competition, team, scorer, or assist. Each result adds authoritative `search_match` provenance; stored display spelling is unchanged. |
| `GET /api/v1/videos/{share_id}` | Playback redirect or terminal share status. |

Malformed ID lists, more than 200 IDs, and an empty search query return `400`
with `{"error":"..."}`. An empty result is `200` with `[]`. Handler failures
return `500` without exposing the internal error.

`PUBLIC_HISTORY_COMPLETED_FIXTURE_DATES` controls the completed history and
defaults to 14 distinct UTC kickoff dates that contain completed fixtures.
Current-day emptiness does not consume a date. The cutoff is computed inside
the same SQL statement as snapshot/search selection, so it is a read-model
boundary rather than a fixture-deletion clock. SQL history remains durable and
targeted ID reads can reach rows outside the public window. The worker uses the
same configured count for media retention; see the
[retention decision](./decisions/2026-08-30-retention-separates-public-media-and-audit-lifecycles.md).

### Resource composition

The response model composes one shape per resource:

```text
fixtureDTO
└── events: []eventDTO
    └── videos: []videoDTO
```

Staging fixtures carry an empty `events` array. Active and completed fixtures
carry their non-removed events; each event carries active shares joined to
non-superseded, unreclaimed assets. The handler assembles any fixture set with
four bounded reads for the request: fixtures, events, discovery completion,
and visible clips. It does not issue per-fixture or per-event child queries.
Before ranking, the read model applies FF-078's reversible
singleton-visibility rule. A timestamp-verified clip with popularity at least
three suppresses every popularity-one clip. An unverified clip with popularity
at least three suppresses only unverified popularity-one clips; it cannot hide
a timestamp-verified clip. Popularity-two clips remain visible. Omitted shares
stay active and their direct playback URLs remain valid. The query then derives
contiguous `rank` values from timestamp verification, popularity, file size,
creation time, and share ID; the stored compatibility rank is never part of the
public result. A batch-event lookup can still return a directly requested
removed event with `phase: "removed"`.

Search preserves that complete fixture shape and adds one endpoint-specific
field:

```jsonc
{
  // ...the complete fixture, including every public event and live clip...
  "search_match": {
    "competition": false,
    "home_team": false,
    "away_team": false,
    "events": [
      {
        "event_id": "<uuid>",
        "player": true,
        "assist": false
      }
    ]
  }
}
```

The fixture and event flags come from the same PostgreSQL `unaccent` predicates
that select the row. `search_match.events` describes only matching non-removed
events; the fixture's ordinary `events` array remains complete. Consumers use
the provenance for highlights and must not repeat text normalization or
substring matching. The additive field lets an older consumer continue
rendering full fixtures while the BFF rolls forward.

**Deployed FF-081 direct-support selection:** selection-enabled histories populate
`popularity` with direct accepted-source support. Each source counts once for
each selected clip its observed MD5 directly matches. Scores may overlap across
clips and cannot be summed into a unique event total. The field shape, rank
order, singleton thresholds and `event.update` contract do not change. Older
histories and the explicit incomplete-attribution fallback retain assigned
scores; rollout did not rescore old rows. The
[September 13 rollout](./history/direct-support-rollout-2026-09-13.md)
shipped reversible direct-substitute selection and direct scoring as `8c836e0`;
it did not ship weighted whole-video coverage or a new picture-quality policy.
See the
[direct-support decision](./decisions/2026-09-13-popularity-counts-direct-support.md).

Pointers are emitted explicitly. Consumers must preserve the distinction
between `null` and zero.

```jsonc
{
  "id": 1530158,
  "state": "active",
  "kickoff": "2026-08-14T16:00:00Z",
  "league": {
    "id": 135,
    "name": "Serie A",
    "season": 2026,
    "country": "Italy",
    "priority": 135,
    "round": "Regular Season - 1",
    "round_label": "Matchweek 1",
    "round_kind": "regular_season"
  },
  "home": { "id": 505, "name": "Inter", "score": 2, "winner": true },
  "away": { "id": 489, "name": "Milan", "score": 1, "winner": false },
  "penalty": null,
  "presentation_state": "playing",
  "clock": { "minute": 62, "extra": null },
  "status": { "short": "2H", "long": "Second Half" },
  "display": "clock",
  "last_activity_at": "2026-08-14T16:47:30Z",
  "events": []
}
```

The fixture presentation is backend-derived. `presentation_state` is one of
`playing`, `finished`, `upcoming`, or `deferred`; it controls consumer grouping
and is not the Postgres `state` (`staging`, `active`, or `completed`). In
particular, an `FT` fixture presents as finished during its one-hour active
observation grace, and a monitored `PST` fixture presents as deferred.

`display` is `clock` only for `1H`, `2H`, `ET`, or `LIVE` with a reported
minute. Every pause, shootout, scheduled, terminal, deferred, and unknown
status uses `status`. The consumer formats `clock.minute` plus `clock.extra` or
renders `status.short`; it never maps provider codes. `status.long` is the
provider description for accessibility and expanded context. Clock values
remain nullable, and an unknown provider status fails closed to deferred/status.

`last_activity_at` is derived at read time from activation, first terminal
observation, and the latest first-seen time among surviving known-player
events. A completed row without a terminal observation (historical/direct
ingest) falls back to completion time. Polls, clock ticks, and unknown-player
placeholders do not advance it; removing an event can move it backward. The
later active-to-completed transition therefore does not reorder a fixture that
already rendered as finished during terminal grace.
For a [missed whistle recovered from archive](./decisions/2026-12-23-archive-final-recovery.md),
the terminal receipt is not new match activity. Activation and surviving
events still determine the public timestamp.

`league.priority` is the producer-owned competition order; lower values render
first. Shared reads use stored canonical competition priority; unregistered
legacy fixtures retain the former ascending league-ID order. Native imports
require explicit product priority rather than treating ESPN IDs as ordering.
Consumers do not infer competition order from source identity.
`round` retains the raw provider value for diagnostics. `round_label` is the
display value, and `round_kind` is `regular_season`, `final`, `other`, or
`unknown`. Consumers never parse provider round strings.

```jsonc
{
  "id": "<uuid>",
  "fixture_id": 1530158,
  "type": "goal",
  "detail": "normal goal",
  "kind": "goal",
  "presentation_state": "searching",
  "minute": 62,
  "extra": null,
  "period": "",
  "team": { "id": 505, "name": "Inter" },
  "player": { "id": 1234, "name": "Lautaro" },
  "assist": { "id": 5678, "name": "Barella" },
  "presentation": {
    "label": "Goal",
    "dismissal_type": null,
    "team_side": "home",
    "score_before": { "home": 1, "away": 1 },
    "score_after": { "home": 2, "away": 1 }
  },
  "phase": "searching",
  "debounce_count": 3,
  "videos": []
}
```

`player` and `assist` can be `null`; a known name can also have `id: null`.
Event `minute` is nullable. `period` is empty (unknown), `first_half`,
`second_half`, `extra_first`, `extra_second` or `shootout`. Do not infer it from
the minute or render an unknown minute as zero. These are the deployed native
wire types; legacy numeric values remain numbers. The
[consumer handoff](./design/proposals/espn-consumer-nullability.md) records the
required compatibility and old-client handling; the
[source-cutover ledger](./operations/football-source-cutover.md) records native
production rollout. Deployment does not prove that every older browser tab
loaded the compatible consumer bundle.

`presentation_state` is the complete
consumer lifecycle: `unidentified`, `confirming`, `searching`, `complete`, or
`removed`. An unidentified event lacks the searchable player identity required
to enter confirmation; a usable name is sufficient even without a player ID.
Confirming means that usable attribution is still being confirmed before
discovery starts; it does not expose the provider's evidence mechanism.
Clip presence is independent: clips may arrive while
searching, and a complete search may have no clips. The older `phase` field
remains additive-cutover compatibility; consumers do not combine it with
player nullability to reconstruct presentation state.

`debounce_count` is a deprecated numeric legacy diagnostic, retained unchanged
for wire compatibility. It is not public progress: a native confirming event
can have zero votes. Render `confirming` without an `N/3`, percentage or browser
countdown, and do not infer search/completion from the counter or clip count.
Source interruptions can restart the unfinished continuous minute. No new
confirmation field or stream message is required; see the
[confirmation-state decision](./decisions/2026-11-17-confirmation-is-a-public-state-not-progress.md).

`kind` is the provider-independent event class: `goal`, `red_card`, or
`missed_penalty` for the public tracked set. `presentation.label` supplies the
normalized English event label; `team_side` is `home`, `away`, or `null` when
stored identity is inconsistent with the parent fixture. Dismissals keep
`kind: "red_card"`: explicit provider detail `yellow-red card` renders as
`Second Yellow Card`, while generic `red card` remains `Red Card`, not an
assertion of a straight red.

`presentation.dismissal_type` is the normalized icon discriminator:
`second_yellow` for explicit combined-card dismissals, `unspecified` for other
cards, and explicit `null` for non-card events. It is identical in snapshots,
fixture/event refetches and search results. Consumers keep a single red icon
for generic cards and may render yellow-behind-red for `second_yellow`; they
must not parse provider details, comments, booking history or the label to
infer subtype. During additive cutover, missing/null/unrecognized values keep
the single red icon for `kind: red_card`. See the
[normalized-subtype decision and handoff](./decisions/2026-10-27-dismissal-icons-use-normalized-subtype.md).

Score context is present only for goals and derives provisionally from surviving
stored goals, independently of the fixture's current home/away score. Either observation may
arrive first; disagreement or missing aggregate scores never suppress otherwise
known event context. Late event changes recompute scorelines, which can be
temporarily inaccurate while the observed timeline is incomplete. A directly
requested removed goal can carry its tentative before/after score, but it never
advances the score of later surviving events. The
[timeline decision and consumer handoff](./decisions/2026-10-18-event-scores-follow-observed-timeline.md)
record the deployed backend policy and separate frontend rollout.

Fixture event arrays are in ascending match-clock order, then first-observed
and UUID order for deterministic ties. Unknown clocks sort last and do not
establish chronology; a surviving unclocked goal leaves score boundaries unknown.
The final tie-breakers make transport
deterministic; they do not claim a real order between goals with the same
minute and stoppage minute. Equal-clock surviving goals therefore receive null
score context. Their aggregate still advances the baseline for later unambiguous
goals. An unassignable surviving goal team makes its own and later boundaries
unknown; earlier rows retain their context. Removed targets do not introduce
ambiguity into the surviving timeline. Consumers keep the scoreline layout for
null goal context, with an unknown value instead of a team-only heading or the
fixture's final score. Consumers may reverse the array for recent-first display,
but must not fabricate observation timestamps or score chronology. The event-only endpoint
derives the same presentation from the authoritative parent and surviving
siblings, including for directly requested removed rows.

```jsonc
{
  "share_id": "s_abc123",
  "url": "/api/v1/videos/s_abc123",
  "rank": 1,
  "verified": true,
  "extracted_minute": 62,
  "popularity": 3,
  "width": 1280,
  "height": 720,
  "duration_ms": 7000
}
```

The video URL resolves an active or superseded share through its asset chain
and returns `302` to a presigned Garage URL. A removed share returns `410`; a
durable reclaimed-object marker also forces `410`, so the API never presigns
known-missing bytes across a concurrent cleanup boundary. A never-minted share
returns `404`. Redirect cache lifetime is the configured
presign lifetime minus a one-minute safety margin, capped at five minutes
(FF-028). The default five-minute presign therefore sends `Cache-Control:
public, max-age=240`; a lifetime too short to provide the margin sends
`no-store`.

## NATS live feed

The read API binary does not connect to NATS. Workers publish these live-feed
hints through `internal/activity/livefeed`; the `vedanta-systems` BFF subscribes
to the same broker and converts these messages to browser SSE. REST
remains the recovery and snapshot authority if NATS is unavailable.

Each deployment uses an independent broker. Subscribe to the three
[local subjects](./decisions/2026-12-30-local-nats-subjects.md) below.
`EVENT_ENV` selects the envelope source, `found-footy-dev` or
`found-footy-prod`. Reject an unexpected source, a subject that differs from
the NATS route, or an unsupported version.

| Wire subject | Payload | Consumer action |
|---|---|---|
| `found-footy.fixture.status` | `{"fixtures":[{"fixture_id":1530158,"presentation_state":"playing","clock":{"minute":62,"extra":null},"status":{"short":"2H","long":"Second Half"},"display":"clock"}]}` | Replace the fixture's complete status/time presentation projection in place. Do not fetch. |
| `found-footy.fixture.update` | `{"fixture_ids":[1530158,1530163]}` | Fetch `/api/v1/fixtures?ids=1530158,1530163`; replace by fixture ID and re-bucket by `presentation_state`. |
| `found-footy.event.update` | `{"event_id":"<uuid>","fixture_id":1530158}` | Fetch `/api/v1/events?ids=<uuid>` and upsert it inside its fixture. Emitted after an accepted placement changes video membership/ranking and after durable discovery completion changes `phase`. If the fixture is absent, recover it through `/api/v1/fixtures?ids=1530158`. |

Every payload is wrapped in the version-1 workspace envelope:

```json
{
  "id": "<uuid>",
  "ts": "<RFC3339 UTC>",
  "source": "found-footy-prod",
  "version": 1,
  "subject": "found-footy.fixture.update",
  "payload": { "fixture_ids": [1530158] }
}
```

Within one monitor cycle, `fixture.status` and `fixture.update` are
disjoint. A presentation-state boundary or any score, event membership,
winner, penalty, metadata, or fixture-completion change selects
`fixture.update`. A minute change or a
status change that remains in one presentation state selects
`fixture.status`; this includes `1H -> HT -> 2H` and `ET -> BT -> ET`.
An identical frozen projection emits nothing. `event.update` is asynchronous
and can arrive after the fixture completes. It is independent of the monitor
cycle because EventWorkflow owns both clip placement and discovery completion.

The publisher uses core NATS, not a durable JetStream consumer contract. A
consumer must take a full `GET /api/v1/fixtures` snapshot on initial connection,
browser reconnect, and BFF-to-NATS reconnect. Lost hints then self-heal from
REST. Applying the same refetch more than once must be harmless.

## Consumer invariants

- A `fixture.update` response replaces the fixture's event list. An event that
  disappears was removed; revoke it and its displayed clips.
- An `event.update` response upserts the requested event. A missing parent
  fixture requires one targeted fixture fetch; silently discarding the event
  is invalid because Core NATS does not replay an earlier fixture hint.
- `presentation_state` and `videos` render independently. Do not derive state
  from clip count or from `phase` plus player nullability.
- Preserve each video's explicit `share_id`; do not recover media identity
  from `url`. `phase` remains only as additive compatibility during cutover.
- Use `kind`, `presentation`, `round_label`, `round_kind`, and league
  `priority` directly. Do not parse provider event/round strings or sort
  competitions by provider identity.
- `player: null` is a valid unknown-player event. A name-only player object is
  also valid; consumers use backend presentation state rather than requiring ID.
- Search consumers trust `search_match` for competition, team, player, and
  assist highlights. They do not reconstruct matches from display strings.
- `score`, event `minute`, `clock.minute`, `clock.extra`, and `penalty` use `null` for
  not-reported. A
  normal or extra-time `winner` is derived from the current score; a terminal
  shootout uses `penalty`. A tie or incomplete relevant score returns
  `winner: null` for both sides. Exceptional terminal outcomes use the
  provider's explicit result. Do not render any `null` as zero.
- `video.url` is opaque. Follow the redirect; do not retain or parse the
  presigned target.

## Vedanta Systems handoff

This contract deliberately removes API-Football status interpretation from the
BFF and React. The consumer change must:

1. consume `presentation_state`, `clock`, `status`, and `display` from REST;
2. forward `fixture.status` as one inline SSE projection and replace
   those four fields by fixture ID;
3. preserve and union the IDs in bursty `fixture.update` messages, call
   `/api/v1/fixtures?ids=...`, then replace and re-order only those fixtures;
4. use `presentation_state` for grouping, live badges, and finished winner
   highlighting; use non-null `penalty` for shootout score formatting; and
5. consume `event.update`, refetch and upsert the event, and recover its parent
   fixture through a targeted fetch when absent; and
6. retain a full fixture snapshot on initial load and every browser or NATS
   reconnect because Core NATS and SSE do not replay missed hints.

The deployed BFF preserves targeted fixture and event identity instead of
turning either signal into a generic full-window refresh. Shared schema commit
`fb04fee` replaced the fixture-clock schema, example, and README entry with
`fixture.status`; Vedanta Systems commit `81db099` landed the matching consumer
in the coordinated 2026-08-30 rollout. Found Footy's committed golden is
`internal/infra/event/testdata/found-footy.fixture.status.json`.

FF-085 replaces `event.video` with `event.update` without changing its payload.
The broader name reflects the existing asynchronous event-level ownership and
adds a terminal dirty signal after `event_downstream_workflows.completed_at`
commits. The accepted rollout is a
[coordinated quiet-window hard cutover](./decisions/2026-09-08-event-update-uses-coordinated-cutover.md):
confirm no running discovery workflows or named events debouncing, deploy the
new consumer and producer within the same window, then verify both releases.
The consumer accepts only `event.update`. Reload already-open browser tabs onto
the new bundle and recover an authoritative REST snapshot; reconnect alone
does not replace old JavaScript. The legacy Temporal activity remains for
history compatibility and emits the new wire subject.

The [2026-09-08 rollout](./history/event-update-rollout-2026-09-08.md) deployed
Found Footy `3723ce2` and Vedanta Systems `ca1f8e5`. Public REST and SSE connection
checks passed; natural event delivery and completion still require browser
acceptance on the new bundle.
