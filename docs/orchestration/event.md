# Event workflow

Current behavior for per-event discovery and video processing. See the
[orchestration index](./README.md) for the complete workflow map.

The [explicit X route](../decisions/2026-12-22-discovery-route.md) is local,
not deployed. A non-null config route records `ff-109-twitter-route-v1`;
`LoadEventRecoveryState` binds or restores the checklist route and policy
before X query construction, window initialization and candidate intake.
An absent or contradictory recovery result fails closed. Older config
responses retain alias lookup before recovery and the original command order.
Disabled X requires no aliases or time window. It still restores candidates,
runs enabled ESPN and joins intake once. Candidate-only replays skip both
producers. Neither skip consumes an unavailable-search attempt.

The [incremental API collector](../twitter-api.md#incremental-collector--enabled-for-new-natural-events)
adds a versioned natural-event producer with frozen recent queries and one
final catch-up. Existing histories/operator work stay v1. Both producers share
the same launch-before-observation candidate intake; acquisition completeness
is returned separately as optional `twitter_acquisition` in the Temporal output,
not a public REST/NATS change. It is deployed and enabled for new natural events
as `18ff63a3`; code defaults remain off.

The deployed [guarded final-window policy](../decisions/2026-12-03-guard-final-twitter-window.md)
changes only the paid collector's final lower bound on newly pinned nine-search
operations. Event confirmation, workflow timing and per-event intake are unchanged.
The [local ESPN refinement](../decisions/2026-12-18-espn-verified-final-twitter-window.md)
resolves that lower bound in the existing reservation transaction, without
an extra Temporal command or a wait for ESPN. Deployment is pending.

The [FF-114 observation path](../vision-observations.md), enabled for new
production operations with code defaults off,
adds `ObserveClip` on the capped vision lane and `ReadClipObservation` on the
general lane, with workflow timers for pending shared work. Candidates and exact
followers remain in flight until independent event evaluation finishes.
Policy/generation/context survive failed-run replacement. Old histories and
disabled policies keep `ValidateClip`; natural cache-hit acceptance remains pending.

The deployed [native-video query slice](../twitter-api.md#native-video-query-selection)
uses `filter:native_video` only for fresh API operations. The
`ff-114-twitter-native-video-query-v1` marker preserves old command inputs;
replacement executions keep the exact query from saved v1/v2 acquisition state.
Browser queries, player/team terms, cadence, windows and processing stay unchanged.
No new workflow, activity, queue or schema is added.

The deployed [ESPN media producer](../media-discovery.md) adds independent
intake/progress and joined completion. It is enabled for new production event
histories without changing the X budget or public contract. Historical
nil-reference commands retain X resolution; completed events are not replayed
by deployment.

The [vendor selection change](../twitter-api.md#vendor-selection) pins the
vendor on the existing natural v2 policy. Start uses the pinned input and
fetch uses the stored state. V1 and operator searches remain TwitterAPI.io.
The deployed Twitter API branch uses
`ff-109-twitterapi-page-search` and three separately registered activities:
`StartTwitterAPISearch`, `FetchTwitterAPIPage` and `AckTwitterAPIPage`. It keeps
the existing query and fixed search window, restores owner-fenced page state
from downstream metadata, and defers account/cadence/retry waits to workflow
timers. A saved page launches all new candidates before concurrent observation
writes; acknowledgement advances the cursor only after those writes succeed.
Later-page failures retain their cursor within a bounded retry burst. Exhaustion
abandons the incomplete scan, then returns to fresh Latest at normal cadence
without counting a usable scan or refunding spent budgets. Owned candidates and
saved receipts remain intact; saved receipts need no repeat request. API mode
provisions no new browsers. Historical browser
commands, independent ESPN production and joined candidate completion remain.
The controlled production trial passed through public promotion; natural
multi-event reliability remains validating. Source-policy changes remain proposed
in the [acquisition review](../design/proposals/source-acquisition-refresh.md).

The deployed replay-source extension adds optional `replay_search_source` to
prepared operator inputs. `ff-109-replay-search-source-v1` gates the recovery
read and input/source agreement; old history inputs and results keep that field
absent. Only a matching exact pending operator search row can authorize an API
override while global enablement is off. This uses the same producers and
consumer, not another workflow or queue. See the
[decision](../decisions/2026-11-23-replays-pin-search-source.md).

## EventWorkflow

The per-goal orchestrator (renamed from DiscoveryWorkflow, decisions.md
2026-08-03 — the workflow became the event orchestrator, so "Discovery"
undersold it; the discovery *phase* keeps its name). Spawned
Temporal-direct by Monitor's `ReconcileFixture` via `DownstreamSpawner`
when an event's `downstream_triggered` flips (workflow ID `event-{id}`,
failed-only reuse; NOT scheduled — 2026-07-16, revised by FF-007). Location:
`internal/workflow/event.go` (orchestration) + the `event_pipeline*.go`
(consumer) + `internal/activity/discovery/`. The shared spawn and candidate
records live in `internal/contract/discovery/`, outside either caller.

Runs a **producer + consumer concurrently** (`workflow.Go` + a
`workflow.Selector` queue), with Temporal owning completion — the
consumer returns when search is done AND nothing is in flight (no idle
timeout):

**Firefox producer.**
`GetDiscoveryConfig` →
`FetchTeamAliases` (canonical name only; resolved aliases are disconnected) →
`querybuilder.Build(player, canonical, nil)` → N usable observations × M
spacing (`config.DiscoveryConfig`, default 15 × 60s) of
`SearchTweets` with per-event `exclude_urls` accumulating across attempts
(with early stopping gated by scan evidence for new FF-091 histories). Each new
candidate becomes workflow-owned as `CandidateEvidence`. The producer submits
new direct files to `DownloadAndStage` before awaiting their concurrent
`StoreCandidate` observation inserts.

With [deferred browser media](../decisions/2026-12-26-firefox-deferred-media.md),
a permalink without a file is seen but not runnable. Recovery restores
`browser_wait` rows in the recovery query's stable order. A later scheduled
scan can return an approved direct file for that exact permalink. Persist
the upgrade before launch, keeping the original search attempt, text and
identity. No second candidate or extra search is created. When the browser
already ended, recovery still counts closed sightings as candidates, not
an empty search.

`DownloadAndStage` returns the raw-file MD5, staging key, and media metadata. New
versioned media-identity histories also request an encoded-media fingerprint of
encoded audio/video packets, playback timing, and stream configuration.
Descriptive MP4 tags and audio/video packet interleaving do not affect it;
incomplete probe evidence falls back to raw MD5. The local v2 follow-up accepts
unknown packet duration only with complete timestamps and stream end evidence;
v1 stays stable for existing assets until that follow-up is deployed. The probe
runs before staging but does not avoid the initial download or staging upload.
New FF-082 histories
carry the already-probed frame rate through atomic placement; older histories
omit it through their Temporal version marker. The consumer claims the media
fingerprint when available, otherwise raw MD5, before dense `HashVideo`;
simultaneous equivalent candidates within the same event
wait behind one claimant instead of repeating ffmpeg work. After a successful
hash, new histories retain those follower URLs until the shared validation path
has a real terminal result (FF-065). Histories started before FF-022 retain the
versioned `VideoWorkflow` child command sequence.
Old histories retain the wall-clock `max_age_minutes` filter; new FF-091
histories use the fixed search-window contract below.

`DownloadAndStage` uses the [approved public MP4](../decisions/2026-12-19-twitter-native-renditions.md)
from API search evidence or a [validated browser result](../decisions/2026-12-19-browser-public-renditions.md)
when present. Legacy inputs without a file can still resolve the tweet
inside the same retryable activity. A 403 from the metadata endpoint is terminal
`metadata_forbidden` (historically `geo_restricted`). A complete, bounded plain-text `Geo Forbidden` CDN response
is terminal `cdn_geo_restricted`: the existing rejected-outcome path persists
the reason after one download attempt, with no hashing, vision or staging.
Only this explicit evidence bypasses retries; unknown CDN 403s remain transient
`ErrCDNForbidden`. They consume the normal four activity attempts,
retrying the same public rendition or refreshing metadata for legacy inputs
(FF-029). Exhaustion still follows FF-002's correlated
`download_error` path. New histories retain FF-060's bounded stage/class in
`outcome_detail.failure` without persisting the raw error or signed variant.
The [explicit-denial decision](../decisions/2026-10-15-explicit-cdn-geographic-denials.md)
defines the byte/time bounds and explains why historical 403s remain unchanged.

New histories [share in-flight downloads](../decisions/2026-12-23-share-in-flight-public-mp4.md)
for the same event, approved public MP4 URL and duration hint. Each tweet
retains independent evidence and credit. One staging owner carries the
group through hashing and placement. After a download or hash activity
error, joined tweets get independent attempts, except when the shared
transfer exhausts its [CDN rate-limit budget](../decisions/2026-12-23-respect-search-and-media-limits.md).
Then each waiting tweet gets its own failed outcome with the same bounded
detail. A later sighting normally starts a fresh transfer.

For [attributed Firefox media](../decisions/2026-12-26-firefox-shared-media.md),
new histories retain the measured identity for the same media ID, URL and
duration in this execution. Queue later posts on the selector, not the search
producer. Join a hash or vision claim, reuse its content rejection, or commit
new votes against the current exact owner without staging or copying media.
The placement activity verifies the retained asset and permits only duplicate
outcomes for this path. With no live owner or content verdict, retry normal
intake. Rechecks may add but cannot replace known source or media IDs.

**Search availability contract (FF-061).** The browser result is one of
`rendered`, `explicit_empty`, `login`, `upstream_error`, or
`unknown_timeout`. Only the first two advance `attempts_completed`. New
histories give `SearchTweets` one activity attempt, then retry unavailable
probes at the normal one-minute workflow cadence so one logical probe cannot
multiply browser traffic. `DISCOVERY_MAX_UNAVAILABLE_ATTEMPTS` is a separate
budget, default 15. With the default 15 usable searches, one new history can
issue at most 30 SearchTweets activity executions. A failed per-event transport
can add one static-service HTTP request inside an execution.

Every probe checkpoints the monotonic usable/unavailable counters plus the
latest secret-free page/timeline evidence in downstream metadata. A replacement
execution restores both budgets. Exhausting the unavailable budget drains
already-owned candidates and completes with `twitter_unavailable` when none
were processed; fixture completion cannot wait forever. The
`ff-061-search-availability` marker leaves pre-FF-061 histories on FF-017's
three/four-attempt activity policy and historical checkpoint behavior. The
[decision](../decisions/2026-08-20-twitter-search-attempts-require-usable-observations.md)
and [incident](../incidents/2026-08-20-twitter-feed-suppression.md) hold the
rationale and production evidence.

FF-038 passive accounting deployed October 16 as `62af131`. Optional
`SearchEvidence.timeline` passes through existing activity results/error
details and progress JSON, and is attached to the replay-aware search
measurement. It introduces no new workflow commands, version branch, wait,
search counters, or schema. Legacy histories lack the object. That telemetry
release retained the rendered-then-429/503 classification defect.

**Interrupted scans (FF-038; deployed October 30 as `4a45e2a8`).** Browser
timeline failures stay sticky and rendered partial results become unavailable
without losing their candidates. New histories use
`ff-038-preserve-partial-search-candidates` to process those candidates before
recording or exhausting the unavailable budget. Candidate launch stays parallel
with observation persistence, and an insert failure still prevents checkpoint
advancement while launched work drains. The same tweet returned by a later
usable scan is excluded rather than processed twice. Old histories retain their
original unavailable branch. There is no controller, new activity, wait,
search-count policy, schema or public event-contract change. The
[decision](../decisions/2026-10-22-interrupted-searches-retain-candidates.md)
defines the coordinated release boundary.

Classified non-2xx browser responses cross the activity boundary as retryable
Temporal application errors with typed output details. Pre-FF-061 histories
therefore execute their original retry chain. New histories make one activity
call, decode those details in EventWorkflow, and advance only the unavailable
counter.

**Fixed search-window contract (FF-091; deployed 2026-09-10 as `e344cf6`).**
`LoadEventRecoveryState` initializes absent `metadata.search_window` from the
stored event's `first_seen_at` minus the configured lookback, default three
minutes. It never overwrites an existing boundary. The legacy config name
`DISCOVERY_MAX_AGE_MINUTES` remains, but new histories use it once as a buffer
before observation. Missing old workflow-input timestamps therefore do not
require a current-time fallback. Existing malformed window state fails.

SearchTweets passes the typed absolute window through the shared HTTP contract,
without adding a relative limit. Usable browser responses and unavailable
responses carrying partial candidates must echo the applied window; an old
browser cannot silently substitute its rolling limit. Exclusions
still skip owned URLs except for file upgrades requested in `recheck_urls`.
Those posts still count as known. The three-known-video shortcut starts disabled.
Reaching the time boundary enables it; a permitted seen-stop preserves it.
Capped, empty, unavailable, or unrecognized results disable it. Progress stores
next-probe eligibility monotonically beside the existing counters and rejects
a changed cutoff. A failed-run restart keeps the cutoff but disables the
shortcut until reaching it again, since later partial-scan URLs may already be
durable. Ordinary Temporal replay reconstructs the same run from its history.

The `ff-091-fixed-search-window` marker preserves old activity payloads and
relative semantics. No new activity registration or schema migration is needed;
explicit maintenance searches retain a 24-hour relative window. Search counts, spacing, caps,
deadlines, query strings, and downstream video work are unchanged. See the
[decision](../decisions/2026-09-10-search-window-follows-first-observation.md)
for remaining chronology/indexing and live request-cost limits.

**Candidate failure contract (FF-002 + FF-022 + FF-060).** `download_error`
stamps the persisted candidate `failed`; no staging object exists. New
histories also persist bounded `outcome_detail.failure.stage/class` evidence
from the final retryable activity error. The stages cover resolve, scratch,
CDN download, probe, staging upload, and a workflow fallback; raw errors and
signed media URLs remain outside Postgres. `hash_error` stamps only the
claimant `failed` and calls `DeleteStaging` with its key. A waiting exact-byte
candidate then receives ownership and its own full hash retry budget, so one
unreadable staging object cannot discard the cluster. Invalid download output
uses `video_workflow_invalid_outcome` and reclaims any returned staging key.
The compatibility child retains FF-002's correlated unexpected-child and typed
terminal-output paths. Cancellation bypasses every forensic and cleanup
command under FF-015.

**Vision failure contract (FF-087).** `ValidateClip` failures now carry typed
stage/class evidence through Temporal. New histories persist it under
`outcome_detail.failure`, keeping `failed/vision_error`. The stage distinguishes
scratch, staging fetch, probe, frame extraction, local model admission, model
request, and response parsing. Temporal-owned failures use `activity/timeout`
plus a bounded `timeout_type`; that final timeout takes precedence over a
previous retry's application-error detail. Invalid or legacy untyped details
become `activity/unknown`, never a raw error string. Exact followers inherit
the representative's detail. `ff-087-vision-failure-detail` leaves old histories
on their original null terminal payload. The existing permanent-model
non-retryable rule, three-attempt policy, cancellation, and cleanup remain
unchanged; no schema migration is required. See the
[decision](../decisions/2026-09-08-vision-failures-retain-stage-and-timeout-kind.md).

**Vision admission contract (FF-037).** New histories use
`ff-037-vision-task-queue` to dispatch `ValidateClip` to the derived
`<workflow-task-queue>-vision` queue, with eager execution disabled. Each
existing worker process polls it with activity-only execution slots capped at
the existing local chat cap. Excess validation stays durably queued before its
three-minute execution deadline starts; general polling, download, hashing,
and persistence retain their own worker capacity. The one-minute heartbeat,
three attempts, request timeout, exact-follower lifecycle and cancellation
remain unchanged. Old histories retain the general-queue registration and
their original command attributes. Control queueing is still inside execution;
this is not reserved GPU capacity. See the
[queue and shutdown decision](../decisions/2026-10-15-vision-capacity-waits-in-temporal.md).

**Exact-follower outcome contract (FF-065).** Exact-byte collapse avoids
duplicate work; it does not by itself prove a durable winner. A candidate that
matches an existing promoted asset becomes `duplicate` immediately with
`winner_asset_id`. A hash waiter or a candidate that matches a vision-pending
representative contributes popularity and releases its own staging object, but
its URL stays workflow-owned until that representative terminates. Promotion
makes followers `duplicate`; deterministic content rejection makes every member
`rejected` with the shared evidence; exhausted vision or promotion makes every
member `failed` with the shared reason. These branches share one hash, vision,
and promotion retry unit. The `ff-065-exact-follower-outcome` marker preserves
the former immediate-duplicate command sequence for histories already in
flight.

**Canonical exact-variant contract (FF-080).** Superseding an asset changes its
public representative without erasing the retired MD5's accepted-content
evidence. New histories map every persisted exact variant through its
`superseded_by` chain to a live asset in the same event. A recurrence credits
that root through atomic placement and skips repeated hash/vision. Every
successful supersession redirects the in-memory aliases. Recovery fails closed
on a cycle, cross-event edge, or missing asset; a chain without a live public
root stays outside the active dedup set. The
`ff-080-canonical-exact-alias` marker preserves older command histories.

**Candidate durability contract (FF-034).** The workflow retains each
candidate's immutable event, query/attempt, tweet, author, age, and video-page
evidence until processing reaches a terminal outcome. Terminal persistence is
one idempotent UPSERT: it finishes an observed row or creates the complete row
if the earlier observation insert never landed. Only that successful activity
advances workflow ownership from in-flight to terminal. A terminal write that
exhausts retries fails EventWorkflow, leaves its downstream checklist open, and
prevents a false successful parent. A failed observation insert does not block
the already-dispatched clip; it keeps the search attempt uncheckpointed so a
replacement execution cannot skip evidence that never became durable.

FF-084 extends that ownership contract through event removal. Candidate
observation, terminal persistence, replay preparation, accepted placement, and
VAR removal all lock the event row before changing candidate state. Removal
terminalizes every pending candidate as `rejected/event_removed` before it
closes the downstream checklist. A writer already dispatched by Temporal then
waits for that transaction, retains any new immutable observation evidence,
and commits terminal rather than recreating `pending`. Removal does not rewrite
a candidate whose terminal verdict committed first. Historical replay refuses
to reopen a removed event.

**Critical-path measurement contract (FF-050).** EventWorkflow records the
vendor-first-seen to workflow-start interval, every search attempt, and the
workflow-observed latency of observation persistence, download, dense hash,
vision, promotion, terminal persistence, and frontend dirty-signal
publication. Each candidate line is correlated by event, fixture, tweet, and
search attempt; recovered candidates are explicit. The measurements use
Temporal's deterministic clock and structured replay-aware logs only. They do
not add activities, alter retry policies, gate decisions, or change the
Selector's serialized ownership rules. Activity-stage duration therefore
includes task-queue admission and retry backoff by design.

**Twitter feed-classification contract (FF-051 + FF-061 + FF-091).** Every attempt
sends the same broad Latest query and applies its time bound locally. FF-091
fixes the lower timestamp across attempts; legacy histories retain a moving age
limit. No server-side time operator is added. Search measurement lines record
the applied `search_window` (or null for legacy), calculated
`next_allow_seen_stop`, legacy `max_age_minutes` (zero with a fixed window), `result_state`,
`stop_reason`, `scrolls`, `initial_articles`, `tweets_parsed`, and
`video_tweets`. An explicit X empty state is usable. A `feed_timeout` is
`unknown_timeout` and does not advance the logical attempt. The HTTP client
records the bounded final route/title, selector bits, SearchTimeline
status/failure, and rate headers; no bodies or credentials are retained.

**Cancellation contract (FF-015).** Producer cancellation from an activity or
the between-attempt `workflow.Sleep` terminates the producer and records its
error while a deferred close always marks the search side done. The consumer
returns any `workflow.Await` error instead of awaiting the canceled context
again. Cancellation therefore closes the workflow without another search,
another child spawn, or `finalizeEvent`. The monitor's event-removal
transaction owns downstream-checklist closure, and its destroy/release path
owns cleanup for this case.

**Failed-execution recovery contract (FF-007 + FF-080).** The monitor may start a new
run under the same deterministic Workflow ID only when the prior run closed
unsuccessfully. EventWorkflow has no outer execution timeout: its attempt loop
is finite, while each activity and Video child retains its own timeout. Before
new work starts, the replacement run loads active persisted assets plus exact
aliases from every persisted variant to its live canonical root, the
monotonic `attempts_completed` and `unavailable_attempts` checkpoints plus the
latest classified search evidence from downstream metadata, and every
persisted candidate with its full evidence. Terminal candidates seed
exclusions; candidates still observed/pending are re-driven and become
in-flight in workflow memory. Search resumes at the first uncompleted usable
attempt. Unavailable probes advance only their own budget. The checklist remains
open until the replacement run reaches normal finalization.
A Temporal change marker keeps executions started before FF-007 on their old
command sequence; every new or replacement execution records version 1 and
uses recovery. FF-034 independently versions the evidence-carrying terminal
UPSERT so retained histories keep their original activity commands.

**Historical candidate-repair contract.** A completed EventWorkflow is not
reset and its Temporal history is not asked to repeat business work. The
guarded `scripts/replay_clock_rejects` operation registers a new deterministic
workflow/checklist identity, checkpoints discovery at the configured maximum,
and moves only its exact terminal selector back to pending. A narrow repair can
intersect the outcome/reason selector with one event and an exact candidate-ID
allowlist; that list becomes part of the durable replay identity. EventWorkflow then
restores the full candidate and asset state, re-drives those pending rows, and
performs no fresh search. Candidate terminal UPSERT keeps the previous verdict
under `outcome_detail.replay`. The runner processes events sequentially and
requires a closed checklist, the original selected count, and zero selected
pending rows after each workflow. See the
[historical repair decision](../decisions/2026-08-19-historical-candidate-repair-reuses-event-workflow.md).

**Stale-running recovery contract (FF-025).** Each duplicate start describes
the current Temporal execution. The process records the exact run ID plus its
history-length and state-transition counters. Termination is permitted only
after the same run remains `RUNNING`, both counters remain unchanged for the
entire quiet bound, total run age also exceeds that bound, and no newer
activity heartbeat exists. The default 30-minute bound grows to twice the
configured attempt spacing or four configured query timeouts plus five
minutes, whichever is larger. A changed run/status/counter, recent heartbeat,
malformed response, RPC failure, or exact-run termination race fails closed.
After a successful termination, the same failed-only ID starts a replacement
that restores FF-007's Postgres checkpoint. This path never marks the
checklist or fixture complete; only normal EventWorkflow finalization can do
that. Inspection and termination errors are included in ReconcileFixture's
error output while the next poll retains ownership and retries. See the
[stale-run recovery decision](../decisions/2026-08-17-stale-event-recovery-requires-progress-proof.md).

**Consumer** (`event_pipeline*.go`, serialized). Exact-media ownership precedes
dense hashing, then two dedup stages straddle vision (#171 shipped 2026-08-09):

- **Exact claim + gate** (`onDownloadDone`, `onHashDone`; `onVideoDone` for old
  histories): the first staged candidate for one raw MD5 or complete versioned
  media identity owns dense hashing. Later
  arrivals wait; success drops their staging objects and credits every vote to
  the representative without hashing them. Their terminal outcomes wait for
  that representative under FF-065. Claimant failure transfers ownership to
  the next independent staging object. A raw MD5 or media identity already
  present in a kept asset, or restored as a retired variant under FF-080,
  collapses
  immediately. A match against a vision-pending clip accumulates its
  vote and follower URL in memory (#180). FF-005 bounds dense
  extraction to 640-pixel-wide grayscale PNGs before Go equalizes and reduces
  to the final 9×8 dHash. FF-041 carries the algorithm, preprocessing, and
  sample interval through Temporal and Postgres; sequences with different
  versions never compare. Fewer than the primary `MinRunFrames` (30) readable
  hashes returns the deterministic `insufficient_hash_frames` content rejection
  for every byte-identical waiter without an activity retry. A hash-successful
  unique clip fires **vision** (`ValidateClip` on
  joi — screen-gate + period-aware clock).
  Validation retries transient rate-limit, capacity, unavailable, and
  infrastructure failures up to three attempts. Invalid request/auth/model and
  malformed-response classes are non-retryable; after one attempt the existing
  failure callback records `vision_error` and deletes staging (FF-012). When
  API-Football supplied no event minute, soccer footage that passes the content
  gates remains unverified rather than becoming a false wrong-clock reject
  (FF-031). Each model frame carries a nullable visible-period enum. Structured
  clock normalization supports both continuous and reset-per-period scorebugs;
  exact displays with two structurally valid conventions retain both readings
  (`45:xx 2H` as 45/90 and `15:xx ET2` as 120/105);
  explicit period conflicts reject. The deployed v3 evaluator removes FF-057's
  unlabelled relative soft-keep: the API target cannot supply a missing half
  or extra-time offset to rescue a mismatching clock. Continuous clocks do
  not require an explicit label. See the
  [visible-period decision](../decisions/2026-09-17-relative-clocks-require-visible-period.md).
  Clock rejection persists all raw frame observations plus their normalized
  readings for post-hoc diagnosis.
  FF-094 normalization, retained in v3, preserves running clocks beside allowances and
  composes secondary timers only at compatible period-end boundaries. Unpinned
  frozen clocks cannot verify on period alone or erase decisive contradictions.
  New rejected outcomes also retain the activity's evaluator identifier; old
  completed outputs omit it, preserving their historical payload. Sampling,
  ±1 tolerance and the any-usable-match rule remain unchanged. Deployed as
  a2a6830 on September 17; see the
  [rollout](../history/clock-validation-rollout-2026-09-17.md).
  FF-097 advances new activity provenance to v4 and recognizes running
  stoppage from a positive allowance within bounded post-boundary windows.
  Raw model fields, old activity results and saved acceptance stay immutable;
  this adds no model call or workflow command. See the
  [running-stoppage decision](../decisions/2026-09-18-running-stoppage-retains-ending-period.md).
  Deployed as 06524ff on September 18; the
  [release record](../history/running-stoppage-rollout-2026-09-18.md) separates
  application health from the outstanding retired-model pin and recovery.
  Perceptual dedup is deliberately NOT here: a clip's verified/unverified
  category is unknown until vision, and md5-identical bytes are trivially the
  same category.
- **Post-vision** (`onVisionDone`, `dedupAndPromote`): a rejected clip is
  dropped; a verified/unverified clip runs **category-scoped perceptual dedup**
  (`matchAssets` — same pool only, ALL matches, dHash isn't transitive). The
  replay-safe tiered policy accepts either 27 of 30 aligned frames at Hamming
  ≤12 or 45 of 50 at Hamming ≤16. The 30-frame route remains hash admission and
  fallback for shorter sequences; a historical config result with no sustained
  fields disables only the 50-frame route. Dedup then runs
  which-to-keep. Under FF-092, a losing candidate credits only itself and its
  exact followers to the selected keeper; other existing keepers and their
  shares, popularity and aliases remain unchanged. Matches belong to the
  incoming candidate, not to the eventual existing winner. A winning candidate
  still supersedes its direct matches under the current quality policy; this
  is not a whole-graph coverage guarantee. See the
  [losing-candidate decision](../decisions/2026-09-11-losing-candidates-preserve-existing-keepers.md).
  New histories send the entire accepted exact-media cluster to
  `CommitClipPlacement`: candidate outcome and asset attribution, newly
  credited popularity, conflict-safe asset/share creation, and selected-loser
  supersession commit under one event-locked Postgres transaction. A unique or
  better cluster winner uses a deterministic asset UUID and S3 key; the
  activity copies staging before the transaction. An existing winner receives
  only previously uncredited source votes. FF-083 histories also retain the
  accepted candidate's representative raw MD5 as a deterministic asset when it
  loses that comparison. A metadata-only follower reuses that accepted media
  asset rather than creating a second node; its own raw MD5 remains on its
  candidate record. The observed node points directly to the selected root;
  `observed_asset_id` remains stable while `credited_asset_id` follows later
  supersession. Supersession moves all loser candidate credits to the winner,
  merges loser popularity exactly once, and retires loser shares. It does not
  reclaim accepted asset bytes during placement. FF-079 reclaims every event
  asset after the fixture leaves the public media window, preserving the SQL
  lineage and candidate attribution. Staging deletion remains the required
  idempotent activity tail. A durable
  deterministic asset row proves the destination copy preceded it, so a retry
  skips an impossible second source copy. FF-067 also reads the event's removed
  state under this same row lock before any public mutation. A placement that
  loses to VAR records uncredited cluster members as
  `rejected/event_removed`, creates no asset/share/popularity change, deletes
  both its deterministic destination and staging key, and returns a typed
  non-public result. It changes only new or pending observations; an earlier
  terminal verdict remains durable even when it has no asset credit. A
  placement that commits first remains owned by the monitor's subsequent
  `DestroyEvent` teardown.
- **Accepted validation (FF-093, deployed September 13):** new histories request
  capture of the accepted evaluation's own observations, expected clock,
  tolerance, sampling positions, actual model identity, explicit inference
  controls and provenance.
  `ValidateClip` returns one bounded record with a new evaluation UUID;
  `CommitClipPlacement` retains it with the observed asset in the same
  transaction as its exact followers. A placement retry reuses that identity.
  Later exact recurrence does not run vision or invent another record. Missing
  required evidence fails new-history placement; older histories retain their
  absent evidence. A losing variant keeps its own matched minute, never the
  winner's. Reclamation preserves this SQL history, and migration backfills
  nothing. No admission, selection or notification policy changes. See the
  [decision](../decisions/2026-09-12-accepted-validation-follows-exact-assets.md).
- **Compatibility:** `ff-066-atomic-clip-placement` version 1 selects that path.
  Older histories retain independent `PromoteAndPersist`,
  `BumpAssetPopularity`, `SupersedeAssets`, terminal-outcome, and
  `RebalanceRanks` commands. The old activities stay registered until those
  histories age out. `ff-080-canonical-exact-alias` separately controls
  retired-variant restoration and redirect commands.
  `ff-082-cadence-metadata` separately controls the added frame-rate activity
  field, so it does not change older command payloads during replay.
  `ff-083-accepted-variant-evidence` separately enables the observed-variant
  payload and persistence; pre-FF-083 histories retain the former first-loss
  behavior.
  `ff-092-preserve-incumbents-on-loss` controls the losing-candidate rule at
  pipeline initialization. DefaultVersion retains former consolidation,
  command payloads and alias redirects in both placement paths; new executions
  preserve independent keepers. It does not repair pre-existing bad edges.
  `ff-093-accepted-validation-evidence` enables the new capture and placement
  fields only with atomic placement and accepted-variant retention. DefaultVersion
  omits those fields; recorded histories do not need synthetic validation.
- **Visibility and rank:** The API derives both from current evidence on every
  read. A verified clip at popularity three suppresses all popularity-one
  clips; an unverified clip at three suppresses only unverified
  popularity-one clips. The durable shares remain active and resolvable. The
  query filters first, then assigns contiguous `ROW_NUMBER()` values from
  timestamp verification, popularity, file size, creation time, and lexical
  share ID. New-history writes never rebalance stored rank. The compatibility
  column remains only because older Temporal histories still write it.
- **Emit** (FF-085): after every successful placement, including a
  popularity-only duplicate, the pipeline fires the `event.update` dirty
  signal through `livefeed.PublishEventUpdate`. Publication waits for the activity's
  persistence and cleanup tail. A retry that observes an already committed
  placement still returns `Announce=true`, because the workflow never observed
  the failed activity completion and still owes invalidation. Consumers refetch
  current state, so an extra signal from an external re-drive is harmless. A
  placement rejected by the FF-067 removal gate does not emit for that
  placement. After `MarkDownstreamComplete` durably closes the checklist, new
  histories emit one more `event.update` so `phase` moves from `searching` to
  `complete` without waiting for a snapshot. VAR
  `DestroyEvent` also does not emit; the event disappears through the parent's
  `fixture.update` refetch.
- **Temporal compatibility:** `ff-085-event-update` preserves the historical
  `PublishEventVideo` activity command and omits the new completion command for
  old histories. The registered compatibility activity forwards those calls to
  the current `event.update` wire subject. New histories use
  `PublishEventUpdate` for placement and completion.

### Dedup keeper selection, public visibility, and ranking

These are separate policies over different sets. Do not merge their criteria:

| Policy | Set being ordered | Comparator | Effect |
|---|---|---|---|
| Dedup keeper selection | Perceptually matching clips in the same verified or unverified pool | [`IsUpgrade`](../../internal/domain/video/quality.go): meaningfully longer capped duration, then spatial bitrate density (`bitrate / (width × height)`) with an anti-churn margin, then resolution; incumbent wins ties. Frame rate is retained separately for new FF-082 histories but does not yet alter this policy. FF-081 records that the thresholded pairwise relation is not a total cluster order. | Chooses the public root and direct supersession edges. FF-083 retains losing evidence; the policy never uses popularity. |
| Public visibility | Distinct active shares for one event after dedup | Verified popularity ≥3 suppresses every popularity-one share; unverified popularity ≥3 suppresses only unverified popularity-one shares | Omits low-evidence alternatives from the event projection without changing durable state or direct URLs. |
| Public ranking | Shares that survive public visibility | [`CompareShares`](../../internal/domain/video/rank.go): verified, popularity, file size, older creation time, then share ID | Assigns contiguous frontend order. It does not supersede assets or decide whether two clips are duplicates. |

On the legacy assigned-score path, when a better duplicate supersedes an incumbent, placement merges the loser's
popularity into the keeper, moves candidate attribution, and retires the
loser's shares. Read-derived rank immediately reflects the surviving active
set. This preserves accumulated source votes without allowing popularity to
keep inferior duplicate bytes. Candidate attribution makes the vote transfer
and direct duplicate credit retry-idempotent (FF-011/FF-066). FF-078 visibility
is recalculated rather than latched, so a singleton becomes public again if
the threshold clip leaves the active set.

FF-083 separates evidence identity from public credit. Older histories retain
one node per accepted MD5. New media-identity histories retain one node per
accepted encoded-media fingerprint within an event; an unsupported probe keeps
the raw-MD5 fallback. Each candidate retains its raw MD5 when known. Each
committed supersession is a directed edge, and only graph roots are eligible
for public shares. Exact-media source frequency counts candidate observations
for a node; legacy root popularity remains aggregate public credit.
Neither recovery nor the audit treats a connected dHash graph as one identity.

FF-081's planner now runs within new-history `CommitClipPlacement`, not through
a second `CommitSelection` activity. It restores unsupported eligible variants,
retains share IDs/own timestamps and records prior
topology in one transaction with incoming placement. The activity checks real
objects with at most four concurrent HEADs, then supplies a consistent current
root/alias snapshot after staging cleanup. It never returns a receipt's old set
as current state. New retained variants require their own proof and present bytes;
missing hidden historical media stays ineligible, and HEAD errors retry.

The September 13 [direct-support decision](../decisions/2026-09-13-popularity-counts-direct-support.md)
changes scoring inside that transaction. Each accepted source counts once per
directly matching selected clip, including exact self-support. Alias/credit
routing remains exclusive but does not allocate scores. A hidden bridge's exact
recurrence can update several keepers. A replacement recomputes from source
records instead of summing overlapping old scores. Unknown/removed own acceptance
does not contribute; retained acceptance/hashes can contribute after source bytes
disappear. No transitive matching, quality change or extra vision/hash call is added.

The workflow replaces roots and exact aliases before publication/another
placement. Surviving incumbents keep their tournament order; incoming/restored
roots append deliberately. Exact recurrence takes the returned popularity
without another increment. `ff-081-reversible-selection` gates these payloads and
consistent `LoadEventAssets` recovery, requiring FF-066/080/083/092/093 support.
DefaultVersion retains old commands. Only incomplete historical source attribution
skips reselection/direct scoring, with an immutable `incomplete_credits` receipt and warning;
ordinary placement still completes with legacy assigned scoring. Invalid topology/media/state remains an error.

Share revocation now holds the event lock, so it cannot miss concurrently minted
or restored shares. A revoked root set cannot be republished. New histories that
observe event removal skip copying and can finish orphan/staging cleanup even
after a previous attempt deleted staging. Existing notification and FF-078
visibility contracts stay unchanged. Implemented locally, not deployed; see the
[integration decision](../decisions/2026-09-12-selection-commits-with-incoming-placement.md).

On completion—and only after every workflow-owned candidate is durably
terminal—`finalizeEvent` marks the `event_downstream_workflows` row
complete with an `outcome_class` (the pg `workflow_type` stays `'discovery'` —
the internal downstream label). FF-069 makes this an exact-identity contract:
the repository locks the checklist row and classifies it as newly completed or
already completed, preserving the stored outcome on retry; a missing or
mismatched row fails instead of masquerading as success. `AssetsKept` is the LIVE count (`len(p.assets)`
— supersede removes losers), not cumulative promotes. Methodology + rationale:
[decisions.md 2026-08-09](../decisions.md) + [historical video-dedup proposal](../design/proposals/video-dedup/);
promotion retry and cleanup contract in
[`2026-08-16-promotion-retries-complete-durable-tail.md`](../decisions/2026-08-16-promotion-retries-complete-durable-tail.md);
history in [audit-2026-08-05](../design/audits/audit-2026-08-05.md) Tier-1 #1.

VAR removal is the only alternate checklist owner. Its Postgres transaction
first terminalizes pending candidates, then closes the checklist as
`event_removed`; asynchronous Temporal cancellation is resource cleanup, not
the database correctness boundary.

**Operation-owned Firefox (FF-109, enabled December 24).** The
[browser ownership decision](../decisions/2026-12-22-browser-search-ownership.md)
applies to explicit Firefox histories with `ff-109-browser-ownership-v1`.
After recovery the producer acquires its event/workflow target only if
there is more search work. Every dispatch checks the pinned Docker ID.
The producer retains Firefox's local time filter and seen-post stop;
it does not send API time ranges. Login, a recorded timeline 401, 403
or 429, or a shared stop (including successful search exhaustion) ends
that operation's search, not the independent ESPN producer.

`EndBrowserSearch` checks the last persisted scan counters and records
`browser_search_ended` in the pending checklist metadata. That transaction
also closes just this owner's unresolved sightings as rejected with
`no_public_mp4`. Upgraded files continue through normal processing. Release follows
that write without waiting for downloads, vision or uploads. Recovery can
still drain those candidates without acquiring Firefox again. Cancellation
requests bounded cleanup; the reaper retries cleanup when demand ends.
Only normal checklist finalization publishes completion.

**Legacy per-event Firefox fleet binding (#160, browser histories only).**
When `GetDiscoveryConfig` returns `FleetEnabled=true`, the producer derives
`instanceAddr := fleetactivity.InstanceAddr(EventID)` — a pure function of the
event ID, no registry lookup — and threads it through every
`SearchTweetsInput.InstanceAddr`. On each attempt, the activity verifies the
recorded address, running container, event/scope labels, network attachment
and configured session mount before calling the full scoped container name.
Verification failure cannot fall back to static Twitter. Only legacy requests
allow an empty address or transport retry against the shared service. An
explicit Firefox pin requires a verified event target. `finalizeEvent` calls
`ReleaseFirefox(EventID)` on normal completion when `FleetEnabled`, the
happy-path teardown; the monitor's Step 4.5 release covers an event that never
reaches finalize (decay/VAR cancellation). Both are idempotent.
Checklist completion precedes happy-path release. If release exhausts retries,
FF-073 therefore makes that browser eligible for the existing orphan sweep even
while its fixture remains active; another pending checklist still protects it.
