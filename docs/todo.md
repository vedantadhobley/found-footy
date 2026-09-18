# Active work and issue register

This file is the canonical project backlog. It contains only current bugs,
accepted improvements, and deferred decisions or validation. Closed issue
evidence is routed through the [history index](./history/README.md); the
release-day register remains preserved as a frozen snapshot.
Point-in-time audits under [`design/audits/`](./design/audits/) are evidence,
not parallel task lists.

The latest independent code-first review is the
[2026-08-17 Codex audit](./design/audits/audit-2026-08-17-codex.md). It
revalidated the unresolved 2026-08-13 and 2026-08-15 findings and is the
evidence source for FF-034 through FF-049.

Code remains the authority for current behavior. Before promoting an audit
claim into the confirmed backlog, reproduce it or verify the cited path against
the current branch.

## Working rules

- Work one issue at a time from **Next** unless production evidence changes
  the priority.
- Give every accepted issue a stable ID. Do not reuse IDs.
- Keep evidence concrete: fixture/event/workflow IDs, timestamps, code paths,
  or a deterministic test.
- A fix is complete only when code, regression tests, and affected as-built
  documentation land together.
- Production deployment and production data repair are separate operations;
  each still requires explicit user approval.
- Preserve completed entries in a dated history snapshot instead of leaving
  them in this active register.

### Status and severity

| Value | Meaning |
|---|---|
| `next` | The single issue selected for implementation. |
| `confirmed` | Reproduced or verified against current code; ready to schedule. |
| `triage` | Preserved from an audit but not yet re-verified against current code. |
| `mitigated` | Still present in code, with an operational guard reducing current impact. |
| `implemented` | Code, regression tests, and docs are complete locally; commit or rollout remains. |
| `validating` | Code and production rollout are complete; a natural workload still owes the stated proof. |
| `closed` | Fix is committed and its production release completed successfully. |
| `blocked` | Requires a decision or external dependency before implementation. |
| `P0` | Active outage, corruption, or broad clip loss. |
| `P1` | User-visible correctness failure or material resource/lifecycle leak. |
| `P2` | Bounded failure-state bug, operability gap, or performance debt. |
| `P3` | Cleanup or improvement without a current correctness failure. |

## Confirmed issues

### FF-097 — running stoppage clocks inherit the next period

- **Status:** `validating` — deployed September 18 as 06524ff
- **Severity:** P1
- **Evidence:** [Gueye's 45+2′ rejection and historical screen](./design/audits/running-stoppage-period-2026-09-17.md)
  establish accurate `46:35` plus `+4` observations rejected as second half.
  Four posts for fixture `1570390`, event `5956a72d-75cc-4f7e-bf54-bdf1afc83cd7`,
  have in-window clocks. Fifteen searches completed normally; no clip surfaced.
  The historical signature appears on 82 rejected posts across nine events,
  earliest August 20 UTC; these are not 82 independently verified unique clips.
- **Cause:** `periodOf` classifies API period bases and already-running broadcast
  minutes identically. Unlabelled 46:xx becomes 2H, 92:xx becomes ET1, and
  106:xx becomes ET2. Running clocks bypass allowance interpretation. This
  dates to July 28's initial Go evaluator, in production since August 15.
  FF-094's arithmetic correction did not resolve period inference.
- **Boundary:** H1/H2 conflicts hard-reject; ET conflicts can instead downgrade
  to unverified. Explicit correct labels avoid the issue. 120+ running clocks
  retain ET2 but still need coverage. Historical verdict stability is not proof
  of correct admission; the missing test combined running stoppage, allowance,
  and no explicit label.
- **Implementation:** V4 recognizes positive-allowance running clocks
  within bounded post-boundary windows, preserving measured minute, explicit
  labels, frozen/compact behavior and allowance overruns. Four-boundary tests,
  Gueye activity evidence and old-proof durability pass. See the
  [decision and recognition limits](./decisions/2026-09-18-running-stoppage-retains-ending-period.md).
- **Replay:** On 721 accepted and 7,128 eligible rejected records, v3-to-v4
  changes 63 rejected outcomes to verified and twelve unverified outcomes to
  verified; no included accepted outcome is lost. Four are Gueye posts.
  Nineteen of the original 82 signatures have changed event expectations and
  remain excluded, not silently repaired. These are evidence rows, not unique
  footage or semantic correctness labels.
- **Next:** Roll out and match-day validate the locally implemented v5 literal
  period-label contract, then separately approve scoped historical candidate
  recovery. Do not add OCR infrastructure or loosen timing gates to compensate
  for model errors.
  No FF-097 recovery has run.
- **Release/model checkpoint (September 18 UTC):** The
  [application rollout](./history/running-stoppage-rollout-2026-09-18.md)
  passed exact-release gates. Recovery is not yet approved or applied. The
  [E4B trial](./design/audits/gemma-e4b-vision-trial-2026-09-18.md) completes ten
  calls but invents timing evidence. At that rollout, production pinned 12B
  while Control did not serve it; the later restoration below resolves model
  availability, not historical recovery or all extraction errors.
- **Earlier model direction:** The bounded 31B natural-footage comparison completed,
  but the user then reaffirmed E4B as the intended application model. No 31B rollout
  or further controls/concurrency trial ran. The linked trial records the
  comparison. E4B extraction work did not weaken clock validation or qualify
  the model; the user subsequently chose the restored 12B service below.
- **Reasoning/prompt follow-up:** Twenty fixed-image attempts finished. Shared
  capacity disrupted seven no-reasoning calls. All ten reasoning-enabled calls
  returned valid JSON, but eight had timing errors; Gueye still loses +4 and
  Maitland's main timer is misread. Neither setting qualifies. The linked trial
  separates accuracy from admission delays and proposes a clock-readability
  experiment before further model selection or recovery.
- **Readability follow-up:** The [eight-slot E4B pass](./design/audits/gemma-e4b-scorebug-readability-2026-09-18.md)
  completed 55 calls without transport errors. Oracle scorebug crops improve
  some readings, but raw-label and higher-resolution variants still omit
  allowances or misread frames. No variant qualifies; the temporary adapter
  change was reverted. The user then restored 12B through Control. No detector,
  OCR dependency or extra inference stage was added.
- **Restored 12B checkpoint:** [Application-side validation](./design/audits/gemma-12b-restored-validation-2026-09-18.md)
  confirms the real ID is available again, with four advertised slots. Thirty
  sequential calls succeed, but current wording can omit Gueye's +4 and invent
  a period. Existing experimental wording improves the selected cases without
  being promoted. One of eight four-client calls hits the 60-second deadline;
  all eight share one cold-long permit, with substantial measured gateway wait.
  FF-037 owns that admission follow-up. No application setting, prompt or
  recovery changed in this validation pass.
- **Historical prompt-only follow-up:** The [37-call repeat](./design/audits/gemma-12b-period-prompt-2026-09-18.md)
  tests a period-line-only default change, with unchanged schema, v4 evaluator,
  tolerances and deadlines. All requests complete; Gueye is correct on all three
  repeats, but Fernández invents 1H once and an ambiguous-number control invents
  2H. That prompt-only candidate was not deployed and is superseded by the
  qualified literal-label implementation below. The
  [Control handoff](./design/audits/control-ocr-admission-handoff-2026-09-18.md)
  is ready; no shared admission code/settings were changed here.
- **Literal-label implementation:** Stronger normalized-period wording still
  drops an allowance; literal labels with model-owned sampling miss Gueye's +4
  once. Exact zero passes the complete 39-call screen through the final runtime
  prompt/schema/adapter. The SDK's smallest-positive workaround fails all
  repeated Gueye and Fernández allowance checks, so the LLM port now preserves
  exact zero with a scoped, tested request repair. New evidence retains literal
  labels plus sampling/reasoning controls; old `period` observations remain
  readable, and v5 normalization never maps bare digits or unknown labels.
  Code and docs are local, not deployed. See the
  [qualification](./design/audits/gemma-12b-period-prompt-2026-09-18.md#follow-up-experiments)
  and [decision](./decisions/2026-09-18-vision-retains-literal-period-labels.md).

### FF-096 — non-finite optional media duration aborts a search

- **Status:** `implemented` — local, not deployed
- **Severity:** P2
- **Evidence:** The [quota research](./design/audits/twitter-budget-scheduling-2026-09-15.md#ff-096-non-finite-duration-can-fail-the-whole-scan)
  verifies that `duration_seconds=Infinity` causes the production decoder to
  return HTTP 500 and discard earlier candidates from the same scan. Infinity
  can be a legitimate browser duration for media with unknown duration.
- **Cause:** `extractTweetsJS` checks `!isNaN` but not finiteness;
  `decodeExtractResult` JSON-marshals the entire result before typed decoding.
- **Boundary:** The first live deep capture also failed, but its cause was not
  retained and the repeat succeeded. Do not attribute that failure to this
  defect. Production frequency and lost-footage impact remain unmeasured.
- **Implementation:** Browser extraction accepts only finite positive duration
  evidence and falls back to the duration label or the existing unknown zero.
  Go normalizes non-finite numeric duration before JSON conversion and rejects
  other malformed fields normally. Saved/raw observations are not mutated.
  Handler tests preserve earlier candidates; synthetic Firefox tests check the
  actual JS output before the Go safeguard. See the
  [decision](./decisions/2026-09-15-search-extraction-keeps-incomplete-observations.md).
- **Next:** Review and authorize rollout separately. No scheduling, query,
  schema, frontend, or workflow-history migration is required. The original
  live deep-scan error remains unclassified.

### FF-095 — partially rendered tweets are skipped before their video appears

- **Status:** `implemented` — local, not deployed
- **Severity:** P1
- **Evidence:** In the [September 15 captures](./design/audits/twitter-budget-scheduling-2026-09-15.md#ff-095-partial-rendering-plus-early-stopping-loses-candidates),
  two tweet IDs change from `has_video=false` to `true` on the next extraction.
  They remain skipped. Replaying six reference scans through the real handler
  finds 13 candidates, while four selected scans recover 15 because their known
  prefixes differ. These are candidate tweets, not validated goal clips.
- **Cause:** `scrollAndExtract` marks IDs processed before media eligibility.
  Repeated observations cannot correct an initially incomplete DOM. An age stop
  still enables the three-known-video shortcut, which can prevent recovery on
  later searches. Independently, that shortcut cannot prove complete coverage
  under delayed indexing or reordered/partial results.
- **Required invariant:** A tweet's early incomplete rendering must not become
  an immutable non-video decision. Re-evaluate changed eligibility without
  returning duplicate candidates; do not describe a known-ID stop as full
  interval coverage.
- **Implementation:** A per-ID observation records whether video evidence has
  appeared and whether an eligible video was handled. Repeated incomplete IDs
  are rechecked during existing scrolls; counters, returned candidates, and
  known-video streaks remain unique per ID. All captured-feed replay policies
  now collect fifteen IDs, including both recovered videos in the first scan.
  Fixed and legacy window tests preserve filters, early-stop permission,
  count uniqueness, and bounded work. No new sleep, query, or search attempt.
- **Next:** Review and authorize rollout separately, then observe natural
  discovery. No production loss rate or historical repair follows from this
  sample. Delayed indexing, disappearing DOM, and known-prefix completeness
  remain distinct FF-038 coverage limits, not solved by this local fix.

### FF-094 — added-time announcement incorrectly unpins a running clock

- **Status:** `validating` — deployed September 17 as a2a6830
- **Severity:** P1
- **Evidence:** The [broader timestamp review](./design/audits/clock-tolerance-broader-review-2026-09-12.md#ff-094-added-time-label-discards-a-running-clock)
  observes `45:17, 45:25, 45:33` with a visible `+1` announcement on the
  Fernández 45′ original, fixture `1570361`, share `s_63b1332db2fb`.
  The offline characterization reproduces the current parser defect; the
  historical model's `added` fields are unavailable, so incident frequency
  and this clip's original path are not established.
- **Cause:** `parseFrameClock` sets `ExactMinute=false` whenever `Added` parses
  and no stoppage clock was parsed. It never establishes that the main timer
  is frozen. Against API 45′/no-extra, the complete observations reject at ±1
  while main-timer-only observations verify. Against a constructed API 45+4′
  target, they wrongly verify on period alone at both ±1 and zero tolerance.
- **Required invariant:** An announced added-time allowance must not erase
  usable running-clock evidence. Distinguish running clocks from genuinely
  frozen/ambiguous displays; preserve true frozen-clock, reset-period and
  no-clock behavior without inventing elapsed time from announced duration.
- **Related extraction boundary (September 13):** The
  [Maitland-Niles fresh revalidation](./design/audits/maitland-niles-selection-preview-2026-09-13.md#fresh-clock-failure--not-a-historical-rejection-claim)
  produced a false rejection when the model reported a visible `+5` allowance
  as `stoppage_clock: "05:00"` beside `95:xx`. The parser added five minutes
  to the already running clock. Clearing only the invented secondary field
  changes that saved response to unverified. This differs from the `Added`
  branch above; cover both in clock-contract regressions. No frequency claim,
  runtime fix or historical outcome rewrite follows from this one fresh run.
- **Production frequency screen (September 14):** The
  [read-only follow-up](./design/audits/clock-field-frequency-2026-09-14.md)
  finds the exact Maitland-Niles pattern on four September 6 rejects. Across
  retained evidence since August 31, 50 rejected rows have positive secondary
  minutes beside a non-frozen main timer. Removing the suspect secondary fields
  changes 20 rows across nine events to accepted in offline controls; these are
  not twenty established lost clips. Three of 74 newly retained natural accepted
  evaluations, all Adžić 90+4′, change to rejected when faulty secondary/allowance
  fields stop overriding their running `90:xx` clocks. Candidate repeats, missing
  older accepted evidence and unreviewed footage preclude an overall error rate.
- **Research proposal (September 14):** [Clock-field normalization](./design/proposals/clock-field-normalization.md)
  keeps the existing independent observations and inference cost, retains
  seconds until composition, and permits secondary addition only at a compatible
  period-ending boundary. Constructed probes also expose wrong reset-clock
  alternatives and invalid seconds/compact-base acceptance. Accepted evidence
  needs a new evaluator identifier; rejected evidence should retain it too.
- **Agreed transcription rule (September 14):** Do not invent `:00` for a
  minute-only allowance. Preserve absent secondary timers as null. This does
  not authorize runtime changes or settle the frozen-clock acceptance policy.
- **Isolated policy replay (September 15):** The
  [frozen-clock screen](./design/audits/frozen-clock-policy-2026-09-15.md)
  leaves all included outcomes unchanged with a period-end lower-bound guard.
  Blanket soft acceptance would admit the saved `90:00 +2` reading for Nico's
  46′ target as unverified. Preserve that contradiction. None of 159 natural
  accepted evaluations exercises the proposed downgrade; missing older raw
  evidence limits the no-public-impact finding. Parser and prompt remain unchanged.
- **Implementation (September 15):** User approved the bounded unverified
  frozen-clock policy. `vision-evaluate-v2` retains seconds, validates full
  timer syntax, preserves running main clocks and permits secondary addition
  only at a compatible period-ending boundary. Prompt wording forbids invented
  seconds; field identification may use the existing three images without a
  progression gate. New rejections carry evaluator provenance; old evidence
  and completed activity outputs remain unchanged. No migration or extra call.
  See the [decision](./decisions/2026-09-15-clock-fields-preserve-visible-evidence.md)
  and [implementation replay](./design/audits/clock-normalization-implementation-2026-09-15.md).
- **September 17 follow-up:** Local `vision-evaluate-v3` retains this
  normalization and removes the unlabelled relative-offset fallback under
  FF-003. See the [visible-period decision](./decisions/2026-09-17-relative-clocks-require-visible-period.md).
- **Rollout:** The [September 17 clock release](./history/clock-validation-rollout-2026-09-17.md)
  deployed v3 after full gates, with healthy processes and resumed polling.
- **Next:** Observe a natural v3 evaluation. Existing exact-byte v1 acceptances
  are not revalidated by deployment. Any historical repair needs its own
  media/selection review and approval.

### FF-093 — accepted vision evidence expires with workflow history

- **Status:** `validating`
- **Severity:** P2
- **Evidence:** The September 12 fourteen-date review found no raw frame
  arrays on 909 promoted, 471 superseded or 7,486 duplicate
  candidate rows. Rejected rows do retain them. Live Temporal retention is
  24 hours with archival disabled; an ordinary September 10 Cristante workflow
  no longer returns its history. Counts are candidate outcomes, not separate
  evaluations or confirmed bad clips.
- **Cause:** `onVisionDone` persists full validation observations for rejects;
  accepted placement retains compact identity/verification results. A share's
  first matching minute cannot recover the other samples, original API time,
  or model response after workflow-history expiry.
- **Required invariant:** Preserve bounded validation evidence once per actual
  evaluation, associated with the event/MD5 and exact followers, including the
  original expected time, observations, verdict and evaluation provenance.
  Do not replicate JPEGs/full histories on every tweet or invent past readings.
- **Implementation (2026-09-12):** A bounded record now follows each acknowledged
  accepted evaluation into `video_asset_validations` in the existing placement
  transaction. It carries the exact event/MD5, original model observations,
  expected time, verdict, actual returned model identity and sampling/provenance.
  Exact followers share the asset association; later exact sightings do not
  invent evaluations. Retry conflicts roll back; reclamation preserves SQL
  evidence; old histories and old assets acquire no fabricated proof. See the
  [decision](./decisions/2026-09-12-accepted-validation-follows-exact-assets.md).
- **Validation:** Full Go/Postgres suite, affected race tests, saved clock/quality
  regressions and both saved incident SDK replays pass. No fresh production
  query or model call was used.
- **Rollout (2026-09-13):** Deployed with FF-081 as `8c836e0`; all four approved
  migrations and application health checks passed. No natural accepted evaluation
  had reached the new evidence table at the post-release checkpoint. See the
  [release evidence](./history/direct-support-rollout-2026-09-13.md).
- **Natural validation (2026-09-13):** Eight completed post-release goals retain
  41 own accepted evaluations, including nine never-public variants. All 153
  accepted sources have exact attribution and associated own evidence; all records
  contain three frames and actual model identity. One successful vision evaluation
  records attempt 3. See the release evidence above for scope and upstream failures.
- **Next:** Observe placement-receipt replay before closing. This fixes an auditability gap,
  not failed Temporal execution durability or keeper selection.
  The [reversible-selection proposal](./design/proposals/reversible-video-selection.md)
  shares this foundation: never-public variants need their own acceptance
  evidence before promotion, not a timestamp inherited from their old keeper.

### FF-092 — losing bridge retires a kept clip that the winner does not match

- **Status:** `validating`
- **Severity:** P1
- **Observed:** Venezia–Fiorentina fixture `1550126`, Mastantuono 30′ event
  `d7db1660-1055-4651-b3ef-75d4e6dc3ad3`, September 11 at 19:23:16 UTC.
  The correct second-goal cut B was already public. A later two-goal bridge C
  matched both B and an admitted first-goal cut A. C lost the duration-led
  comparison to A, and placement nevertheless retired B onto A.
- **Reproduction:** Stored hashes show A/B fails both routes; C/A passes only
  45/50 at Hamming 16; C/B passes both current routes. The result is unchanged
  with inputs reversed. Temporal records A as the selected existing winner
  and B in `LoserAssetIDs`. Five later B observations credited A, so the
  mistake persisted beyond the original placement. See the
  [exact incident](./design/audits/mastantuono-bridge-removal-2026-09-11.md).
- **Cause:** `dedupAndCommit` and the compatibility path build the loser list
  from assets matched by the incoming candidate, not by the eventual winner.
  A shared intermediary is incorrectly sufficient to retire an unmatched
  incumbent. Clock tolerance admitted adjacent first-goal footage, but a
  better validator would only mask this independent graph correctness bug.
- **Required invariant:** A losing bridge cannot retire other kept clips
  solely because it matches them. Never infer a winner-to-loser replacement
  edge through another candidate. Direct evidence is necessary but does not
  settle FF-081's broader content/quality policy.
- **Implementation:** New executions collapse only the losing candidate and
  its exact followers onto their chosen keeper. Other kept assets retain
  shares, popularity and aliases. `ff-092-preserve-incumbents-on-loss` preserves
  the previous atomic and compatibility commands for old histories. No schema,
  hash-threshold, quality, clock, visibility or frontend change. See the
  [decision](./decisions/2026-09-11-losing-candidates-preserve-existing-keepers.md).
- **Verification:** The checked-in A/B/C hashes reproduce the original failure;
  the corrected workflow tests pass, including all arrival permutations,
  recovery, exact followers, retries and public updates. The saved Mastantuono
  and Lens histories pass offline SDK replay. Full `make check`, including
  real-Postgres credit/recovery coverage, passed; targeted workflow/video race
  checks and 20 repeated bridge-regression runs also passed. Changed-document
  local links and whitespace checks passed.
- **Release:** `bad5ffc` was pushed to `origin/feat/event-update` and deployed
  with explicit approval on September 11 at 22:03 UTC. All four application
  processes verified the exact release; health, authentication, cookie backup,
  and resumed polling passed. See the
  [rollout evidence](./history/losing-bridge-rollout-2026-09-11.md).
  No historical data repair was performed during deployment; the separately
  approved Mastantuono restoration is recorded below.
  Old executions already past the version marker retain the old policy.
- **Next:** Observe a natural losing bridge preserving independent keepers
  and credit. Regression/replay coverage proves the bounded policy, not a
  natural production placement or an arrival-independent selection algorithm.
- **Historical audit (September 11):** The
  [retrospective](./design/audits/losing-bridge-history-2026-09-11.md) corroborates
  15 incumbent retirements across 11 events, including the earlier Donnarumma
  own-goal report. Four older edges have only lineage evidence. Approved HEAD
  checks of twelve originals with null reclamation markers found five present
  at the expected size and seven missing. The missing August originals are
  consistent with pre-marker supersession cleanup; null never proved presence.
  Prioritize Mastantuono 30′: its correct original exists, and its restorable
  attribution subtree has 14 votes, not merely its stored retired popularity.
  No media downloads or repairs were performed during that audit; its first
  separately approved restoration is recorded below.
- **Recovery plan:** The [Mastantuono 30′ plan](./design/proposals/mastantuono-30-restoration.md)
  passed a read-only projection/credit preview: restore the existing share,
  move fourteen attributable votes, and expose popularity 22/14 without a new
  search or deployment. The wrong first-goal keeper would remain rank 1;
  removing it is a separate semantic correction. The exact write transaction
  passed isolated real-Postgres rehearsal for rollback, retries, guarded
  drift, lock ownership and actual public/alias readers. The
  [approved production repair](./history/mastantuono-restoration-2026-09-12.md)
  committed September 12 at 00:09 UTC; original-link resolution, 22/14 API
  ordering and the public SSE event update all verified. This does not replace
  natural FF-092 policy validation or authorize other historical repairs.
- **Source relation:** This isolates a concrete public-content loss from
  FF-081's known non-transitive bridge risk. Keep FF-081 open for selection
  policy and FF-003 open for adjacent-event semantic admission. Winning-bridge
  arrival orders remain an explicit FF-081 boundary, not solved by this
  losing-branch fix.

### FF-091 — Moving search age window can skip outage-period posts

- **Status:** `validating`
- **Severity:** P1
- **Evidence:** `TestSearchWindowPolicies/five_minute_outage` reproduces unseen
  posts falling below the moving cutoff before a successful retry. The real
  scroll-loop conformance test pins the deployed baseline. September 9 Eastern
  traffic also recorded a multi-event HTTP 429 window; later searches recovered,
  but those summaries do not prove that a specific unique goal clip was lost.
- **Cause:** Every extraction recalculates tweet age against wall time.
  FF-061 preserves 15 usable observations but does not preserve their time
  coverage. Three known-video IDs already stop a scan; an earlier partial scan
  can therefore hide an older unseen post even with a fixed timestamp.
- **Research (2026-09-10 UTC):** Offline cases compare rolling three minutes,
  fixed `first_seen_at - 3m`, exact `first_seen_at`, and a bounded no-seen-stop
  reference. Removing all pre-observation allowance excludes posts that precede
  our poll observation. Tests and limits are in the
  [experiment](./design/audits/twitter-search-window-2026-09-10.md).
- **Implementation (2026-09-10 UTC; deployed as `e344cf6`):** New histories initialize
  a fixed cutoff from stored event `first_seen_at` minus the configured buffer,
  default three minutes, in existing downstream metadata. The known-video
  shortcut starts disabled; reaching the floor grants it, an eligible seen-stop
  preserves it, and capped/empty/unavailable results revoke it. Failed-run
  recovery restores the cutoff but disables the shortcut because uncheckpointed
  URLs may already be durable. Usable browser responses must acknowledge the
  applied window. Old histories and maintenance retain their relative windows.
  See the [decision](./decisions/2026-09-10-search-window-follows-first-observation.md).
- **Verification:** Full `make check`, targeted race checks, synthetic HTTP and
  real scroll-loop cases, and real-Postgres initialization/progress/recovery
  regressions passed. Changed-document link targets and whitespace checks passed.
- **Rollout:** All four application processes verified `e344cf6`; health, REST,
  authentication, cookie backup, and resumed polling passed. See the
  [release evidence](./history/search-window-and-cleanup-rollout-2026-09-10.md).
- **Next:** Observe a natural fixed-window search, shortcut transition, and recovery;
  measure actual timeline requests before claiming a rate/cost benefit.
- **Completed baseline:** The [MLS audit](./design/audits/mls-search-recovery-2026-09-10.md)
  reconciles 821 pre-fix probes; age stopped 636 of 712 later usable probes.
  All 50 surviving events still completed 15 usable observations. This is not
  post-fix recall validation.
- **Boundary:** No migration, query-string change, frontend change, or production
  data repair. Three minutes is an initial buffer, not a guarantee against very late
  vendor reporting. X ordering/indexing/hydration still limit recall. Wider live
  captures need separate approval; shared rate admission remains FF-038.

### FF-090 — Firefox container removal leaves anonymous profile volumes

- **Status:** `validating`
- **Severity:** P1
- **Evidence:** The September 9 storage inspection verified that the deployed
  Twitter image declares `/data` as a volume and the static production
  container has an anonymous volume mounted there. The pre-fix
  `docker/twitter/Dockerfile` declared `VOLUME ["/config", "/data"]`;
  the fleet binds only `/config`.
  `internal/twitter/browser.go` opens a persistent profile under `/data`.
- **Pre-fix cause:** `Fleet.Release` removed containers with `Force: true` but omitted
  `RemoveVolumes`. Docker retains the anonymous volume after container removal.
  Comments claiming profiles lived in the disposable writable layer were wrong.
- **Implementation (2026-09-09, deployed as `a7c9f53`):** Remove the headless image's
  implicit volumes and request anonymous-volume deletion on owned fleet release.
  Cookie binds and explicit VNC profiles remain persistent. Unit, real-Docker,
  Compose-contract, and built-image smoke tests cover storage ownership and
  lifecycle. Correct comments that confused container restart with replacement.
  Exclude local audit scratch directories from image build contexts. See the
  [decision](./decisions/2026-09-09-search-profiles-follow-container-removal.md).
- **Verification:** `make check-short`, `make test`, isolated real-Docker
  release checks, and the built-image storage smoke passed. The smoke verified
  legacy-mount cutover, restart versus recreation, and persistent synthetic
  cookie/named-profile sentinels. It did not perform authenticated X searches.
- **Rollout:** All four application processes verified `a7c9f53`; static
  Twitter authenticated and refreshed its cookie backup with only the `/config`
  bind mounted. The exact release image passed the isolated storage smoke.
  See the [release evidence](./history/storage-and-diagnostics-rollout-2026-09-09.md).
- **Acceptance:** Confirm the next natural event browser has no `/data` mount
  and its workflow removes the container normally. Audit
  existing anonymous volumes without assuming an unreferenced volume belongs
  to this project; deletion requires separate approval for proven targets.
- **Tooling fix (2026-09-10):** The storage smoke now uses `index`/`with` to treat
  omitted/null/empty volume maps as zero. Declared volumes still fail the guard;
  missing image configuration and inspection errors do not become successful
  checks. Regression cases reproduced the omitted/null failures before the fix.
  This makes the rollout's invocation-only workaround durable without changing
  runtime storage or requiring a deployment. The fast gate and unmodified-script
  real-Docker smoke passed; declared-volume and missing images failed before
  resource creation. Original evidence is in the
  [September 10 release evidence](./history/search-window-and-cleanup-rollout-2026-09-10.md).
- **Boundary:** The separately approved legacy named-volume cleanup reclaimed
  roughly 102 GB but does not fix this current path. Current anonymous-volume
  disk usage has not been attributed. See the
  [cleanup evidence](./history/storage-cleanup-2026-09-09.md).

### FF-087 — vision failure exhaustion discards the actionable cause

- **Status:** `validating`
- **Severity:** P2
- **Evidence:** September 4 produced 80 failed vision representatives and
  167 failed candidate outcomes after exact-copy propagation. All 167 durable
  details are JSON null. Worker logs show 319 60-second LLM request timeouts;
  229 activity completions arrived after timeout. The shared gateway also
  logged 97 Gemma admission waits exceeding its 60-second limit. See the
  [pre-rollout audit](./design/audits/pre-rollout-evidence-2026-09-08.md#ff-087-vision-failure-burst-and-missing-durable-cause).
- **Cause:** `onVisionDone` replaces every exhausted activity error with
  `vision_error` and nil detail. Fetch/probe/extraction, local admission,
  model failures, and Temporal timeout types cannot be distinguished from SQL.
- **Implementation (2026-09-08; deployed 2026-09-09 as `a7c9f53`):** Typed activity details now
  retain stage/class; Temporal-owned timeouts take precedence over earlier
  retry causes and retain a bounded subtype. New histories persist identical
  detail for representatives and exact followers; the version marker preserves
  old null payloads. LLM telemetry separates local waiting from HTTP time and
  queued from admitted calls. No schema, retry, prompt, or acceptance change.
- **Verification:** `make check` passed, including real-Postgres integration
  tests. Targeted race checks passed for vision activities, the LLM adapter,
  and workflows; documentation links and anchors also passed.
- **Acceptance:** Verify a natural terminal vision
  failure retains bounded detail and correlate admission/request measurements.
  Historical rows are not rewritten. Unit, workflow, serialization, and
  Postgres regressions cover the contract. See the
  [decision](./decisions/2026-09-08-vision-failures-retain-stage-and-timeout-kind.md).
- **Natural evidence (2026-09-10):** Bruno Damiani 49′ retained a terminal
  `model_request/timeout` cause; its event still surfaced other assets. The
  [MLS audit](./design/audits/mls-search-recovery-2026-09-10.md) records the event
  and timestamp. Admission/request correlation and other subtypes remain open.
- **Natural evidence (checked September 15):** The
  [post-release follow-up](./history/direct-support-rollout-2026-09-13.md#follow-up--september-15)
  found 32 exhausted validation activities across six September 14 events,
  propagated to 92 candidate rows. Both model-request and activity-owned
  StartToClose causes survive durably. Local admission waits reached 179.281 s
  against a 180 s activity budget. Diagnostics work; FF-037 still owns the
  admission/deadline repair. Gateway queue-versus-inference timing remains
  unverified by this pass.
- **Operator context (September 15):** The user confirmed other workloads
  occupied the shared LLM node's slots during that burst and accepts this
  capacity constraint for now, pending better hardware. Do not treat it as a
  rollout regression or promote FF-037 into the current implementation slice.
  Keep failure diagnostics; exhausted validation remains possible under load.
- **Boundary:** Diagnosis alone does not fix saturation. FF-037 owns the
  work-lane/admission follow-up; shared gateway changes need a Control handoff.
  Do not bypass vision, globally extend deadlines, or replay old events as
  part of this diagnostic slice.

### FF-088 — long-postponed fixtures never leave active polling

- **Status:** `confirmed`
- **Severity:** P2
- **Evidence:** Cincinnati–DC United `1490439`, scheduled September 5 at
  23:30 UTC, still polls every 30 seconds on September 8 with PST status,
  no events, and no terminal observation. Terminal grace does not apply.
- **Cause:** PST is considered `Live()` for short delays, with no bounded
  deferred policy. `Reschedule` has no runtime caller; moving the row to
  staging alone fails because past-kickoff activation and PST emergency
  activation would return it to active polling.
- **Required design:** Define deferred polling and reactivation across active
  polling, staging, and ingestion. Preserve the same fixture and resumption
  path; do not force-complete/delete it or introduce a new lifecycle state
  without an explicit need. Pin short delay, stale kickoff, future reschedule,
  resumed play, and existing-event cases before implementation.
- **Related, not identical:** The pre-fix FF-075 evaluator compared retained
  0–0 against repeated provider null scores and emitted the same anomaly every
  poll. The September 8 repair, deployed September 9 as `a7c9f53`, excludes
  only an empty unchanged PST scoreboard, preventing it from amplifying another fixture's warning. That
  classification fix does not change this polling/reactivation gap. See the
  [recorded observation and code trace](./design/audits/pre-rollout-evidence-2026-09-08.md#ff-088-and-ff-075-postponed-polling-pollutes-circuit-evidence).

### FF-089 — video-CDN denials still exhaust download retries

- **Status:** `confirmed`
- **Severity:** P2
- **Evidence:** All 1,149 pre-rollout September `download_error` outcomes
  across 148 events are durably classified `cdn_download/forbidden`.
- **Disposition:** This is the previously deferred CDN recovery work, not a
  new failure introduced by the event-update rollout. FF-060's diagnostic
  fix is [validated and closed](./history/issue-closures-2026-09-08.md).
- **Next investigation:** Preserve representative denial evidence, determine
  which failures are recoverable, and test a bounded recovery path before
  changing the four-attempt download policy. Do not assume more retries,
  cookies, or variant fallback will work. X search HTTP 429 belongs to FF-038,
  not this media-CDN issue.

### FF-075 — successful provider responses can destructively regress live state

- **Status:** `implemented` — guarded protection local; rollout and follow-ups remain
- **Severity:** P1
- **Observed:** On 2026-08-29, API-Football continued returning nominally
  successful active-fixture responses while event, score, and status state
  regressed across several unrelated fixtures. Ten confirmed events reached
  debounce zero, 26 public shares were revoked, and their Garage objects were
  reclaimed. The omitted state returned roughly 75 minutes later.
- **Original cause:** At the incident, the adapter did not validate envelope
  `errors`, `results`, paging, or exact requested-ID coverage; those wire checks
  have since shipped. Production still passes each freshly decoded fixture
  through the pre-guard path until the pending rollout. `last_polled_at` rejects
  response reordering but accepts a newer semantically corrupt snapshot. The
  three-poll absence debounce measures persistence, so persistent bad data was
  incorrectly treated as correction evidence.
- **Invariant:** Provider observations must receive a trust policy before any
  write. A systemic or isolated anomaly may not cast absence votes, regress
  canonical fixture state, remove events, destroy public assets, or complete a
  fixture. Polling and positive event discovery must continue so recovery and
  new real events remain observable.
- **Design direction:** Durable fixture/provider evidence must govern writes
  without stopping polls. The September 16 proposal revision replaces the
  original combined circuit-state table with independent availability,
  freshness, and consistency causes. Mutation policies remain `trusted`,
  `positive_only`, and `rejected`; they are not health labels. Cause-specific
  recovery must preserve unresolved fixture conflicts after broader recovery.
  Durable collection and the cross-writer atomic enforcement boundary are now
  implemented locally.
- **Implementation order:** Wire validation and the shadow evaluator have
  shipped, and the shadow corpus has been reviewed. The local collector and
  guarded writer now precede an approved migration/rollout. Dedicated telemetry,
  audited operator controls, raw correction evidence, and search recovery remain
  follow-up work. Do not wrap the fetch in an in-memory breaker that suppresses
  calls.
- **Implemented locally (2026-08-29):** The typed fixture wire contract now
  rejects invalid envelopes, paging, identity, scores, event presence, and
  exact by-ID coverage before reconciliation. A pure provider-independent
  evaluator compares the stored pre-write snapshot with each validated
  observation; ActivePoll aggregates and logs typed shadow verdicts. The
  evaluator does not alter mutations, and no circuit/quarantine state exists
  yet. Review live shadow evidence before the migration and enforcement slice.
- **Production checkpoint (2026-08-30):** Commit `fe7db30` passed the immutable
  rollout and release-identity verification. The shadow evaluator is now
  collecting natural provider observations; enforcement remains intentionally
  absent until that evidence is reviewed.
- **Shadow audit (2026-08-31):** The first live corpus contained four genuine
  regression episodes and exposed normal halftime resets, correction
  continuation, scorer replacement, typed fetch provenance, and isolated
  rejection gaps. The branch now repairs those non-enforcing classifications
  and pins the exact observations as tests; the complete engineering gate
  passes. Deploy the repair and run one more live shadow window before the
  durable enforcement migration. See the
  [focused audit](./design/audits/provider-integrity-shadow-2026-08-31.md).
- **Shadow-repair rollout (2026-08-31):** Release `424ce66` deployed after its
  full engineering gate passed. Both workers, API, and Twitter exposed the
  exact release identity; API and workers verified schema hash `d4691198111b`.
  Enforcement remains absent while the repaired evaluator collects one more
  natural match window.
- **Second shadow window (2026-09-08):** Reviewed. Stable postponed null-score
  observations repeatedly compare against retained zero scores and can combine
  with unrelated anomalies to recommend a global restriction. The exact
  Cincinnati input and a two-fixture aggregate are in the
  [pre-rollout audit](./design/audits/pre-rollout-evidence-2026-09-08.md#ff-088-and-ff-075-postponed-polling-pollutes-circuit-evidence).
- **Second shadow repair (2026-09-08; deployed 2026-09-09 as `a7c9f53`):** An unchanged
  non-terminal PST observation with zero/null scores, absent clocks, and no
  event evidence no longer reports score clearing. Monitor includes pending,
  anonymous, and removed history plus untracked provider events in that
  evidence. Nonzero scores, played clocks, missing confirmed events, cleared
  names, and identity/phase changes keep their existing rules. Regression tests
  pin the exact input, repeated refresh, and isolated/global aggregate boundary.
  Thresholds, score storage, polling, and enforcement mode remain unchanged.
  See the [decision](./decisions/2026-09-08-postponed-score-absence-is-not-play-regression.md).
- **Repair verification:** `make check`, targeted domain/Monitor/workflow race
  checks, and changed-document link/anchor checks passed. The new reproduction
  tests failed against the old classifier before the repair.
- **Rollout:** The 22:00 UTC active poll completed with two tracked fixtures,
  including postponed Cincinnati–DC, and a trusted aggregate with no regression
  or fetch errors. Enforcement remains off. See the
  [release evidence](./history/storage-and-diagnostics-rollout-2026-09-09.md).
- **Stalled-feed incident (2026-09-16):** Barcelona fixture `1570385` still
  reported `2H`, 65′, 4–2 at 21:23 UTC, about twenty minutes after its 65′ goal
  first reached us. Direct by-ID and live endpoints returned HTTP 200 with no
  errors; three other fixture feeds demonstrably progressed. The user reported
  a later goal that the API had not supplied. The evaluator has no freshness
  history and did not flag Barcelona; `trusted` only means no implemented
  regression rule fired. Recovery time and actual clip loss remain unknown.
  See the [incident evidence and resume checklist](./incidents/2026-09-16-api-football-stalled-fixture.md).
- **Design pass (2026-09-16):** Proposed 3-minute interior-clock staleness,
  10-minute boundary warnings, distinct-fixture correlation, and cause-specific
  recovery. These are initial policy choices, not calibrated guarantees. The
  code trace found pre-check active writes, post-write aggregation, all-failed
  fetch exits, ingest/staging bypasses, and missing raw correction evidence.
  Enforcement must cover all provider writers and commit each fixture's plan
  atomically. Preserve bounded terminal grace for never-reported events rather
  than restoring permanent score-parity gates. A separate proposed incident
  recovery window has a 90-minute cap; ordinary Twitter searches stay unchanged.
- **Policy/test slice (2026-09-16, local):** Added pure freshness, distinct-onset
  correlation, cause-specific recovery, and policy-composition helpers. Tests
  pin exact thresholds, observation gaps, phase changes, repeated/frozen
  successes, duplicate receipts, rolling recovery, and direct recovery into FT.
  Monitor and real-Postgres characterization reproduce unsafe current writes;
  these are not enforcement tests. The later collector slice below wires these
  helpers into new poll histories. See the [test ledger](./testing.md).
- **Verification:** Provider-integrity, Monitor, and workflow short suites pass
  with the race detector; targeted real-Postgres boundary, ownership, and
  completion tests pass. Targeted vet and pinned lint pass. No production
  operation, schema migration, or deployment was performed for this slice.
- **Durable collector (2026-09-16, local):** Three internal tables persist typed
  clock/phase/observation cursors, independent causal baselines, provider scope
  and recovery, and fourteen-day compact poll receipts. Failed fetch attempts
  remain visible after successful retries. A versioned pre-reconciliation
  activity handles all-failed fetches; old histories retain their path. Receipt
  retries do not count as new probes, and late results cannot overwrite current
  state. Canonical rows, event votes, public recency, and cleanup are unchanged.
  See the [ledger](./provider-health.md) and
  [decision](./decisions/2026-09-16-provider-health-evidence-survives-polls.md).
  The production migration, commit, and rollout remain pending. Already-removed
  event generations need explicit recovery handling; do not invent a second
  identity matcher to clear their retained missing-key causes.
- **Atomic enforcement boundary (2026-09-16, local):** A shared guarded
  repository now covers active reconciliation, passive staging, and daily
  ingest. It composes provider, fixture, and local policy under provider and
  fixture locks; verifies exact active-poll health and canonical baselines; and
  commits fixture fields, event operations, debounce votes, audits, downstream
  checklist rows, and completion in one transaction. A fourth table stores
  retry-safe mutation results. External Temporal/NATS/Garage work remains after
  commit. New Temporal histories use `provider-mutation-guard-v1`; old histories
  replay their recorded path. See the
  [decision](./decisions/2026-09-16-provider-policy-and-mutations-share-one-transaction.md).
- **Enforcement verification:** Disposable-Postgres tests replay the August
  score/status/event regression, require positive event insertion while
  destructive changes are suppressed, roll back a late invalid audit, prevent
  ingest bypass, commit staging activation with its audit once, and reject a
  health assessment whose canonical baseline changed before commit. Focused
  domain/Monitor/ingest/workflow suites pass. The full scenario corpus also
  passes through the guarded path: pending and stable events both support a
  score-coherent goal cancellation, while only stable disappearance contributes
  outage evidence. Completion grace starts after coherent terminal evidence
  resumes, and the harness closes only pre-registered downstream checklist
  rows. Final review also pins receipt-preserved frontend notifications,
  retained missing clock data, winner derivation after restricted score gains,
  and incident recovery against the original event inventory. See the
  [verification checkpoint](./provider-health.md#verification-checkpoint--september-16).
- **Collector verification:** All repository package suites, full disposable
  Postgres/scenario suites, focused race checks, vet, and scoped lint pass.
  The exact staged snapshot also passed unchanged `make check` from a clean
  temporary export. The original workspace's gitignored scratch programs with
  duplicate `main` functions were left untouched. See the
  [verification checkpoint](./provider-health.md#verification-checkpoint--september-16).
- **Schema prepared (September 17 UTC):** Approved `make migrate-prod` from
  `89d1d7c` applied exactly the two provider-health/receipt migrations. Ledger,
  schema hash, and four tables were independently verified; old application
  processes stayed running and polling until the application rollout below. See the
  [migration checkpoint](./provider-health.md#production-schema-checkpoint--september-17-utc).
- **Shadow rollout (September 17 UTC, deployed `abfea7a` at 02:35):** Worker-only
  `PROVIDER_INTEGRITY_MODE` defaults to `shadow`; all three writers record
  recommendations/limited operations separately from actual committed effects.
  Atomicity, baseline guards, and retry receipts remain active. No new migration
  is required. Cross-mode retries preserve the original decision. See the
  [rollout decision](./decisions/2026-09-17-provider-policy-starts-in-shadow.md).
  Full `make check`, storage/permission smokes, health/identity, and natural
  active-poll receipt checks passed; see the
  [release evidence](./history/provider-shadow-rollout-2026-09-17.md).
  First review item: rescheduled Cincinnati–DC `1490439`, active `NS`, repeats
  `populated_field_cleared` for retained zero scores versus provider null scores
  with no clock/events. The current exception is `PST`-only. Review this possible
  false restriction without coupling it to FF-088's polling-policy repair.
- **First complete match window (September 17 Eastern):** The
  [shadow review](./design/audits/provider-shadow-matchday-2026-09-17.md) covers
  eight completed fixtures and all three writers. Betis and Manchester City
  expose score-only correction traps; Málaga exposes a score drop followed one
  poll later by explicit VAR cancellation. City and Málaga retain restrictions
  through completion; their receipts would withhold completion checks, and
  Málaga's cancellation votes, under enforcement. Shadow applied normal writes.
  No provider-wide incident or new match-window clock stall occurred.
- **Next:** Keep shadow enabled. Design and replay correction-aware,
  cause-specific recovery against those exact poll sequences, including the
  NS/null-score false restriction. Provider-wide recovery still needs evidence;
  enforcement requires a separate decision and approval. Search-window recovery,
  raw correction evidence, operator controls, and dedicated health metrics can
  follow separately; FF-038 quota scheduling, FF-088 deferred polling, and
  FF-081 ranking remain separate.
- **Design:** [Provider health and reconciliation protection](./design/proposals/provider-integrity-circuit-breaker.md).

### FF-076 — scorer name without provider ID is treated as anonymous

- **Status:** `confirmed`
- **Severity:** P1
- **Observed:** Fiorentina–Frosinone fixture `1550100`, Frosinone 38′ goal,
  event `d93cbb8a-33e0-47b2-a0e1-973731550828`, first observed
  2026-08-29 17:12 UTC. API-Football supplied
  `player.name="Gabriele Bracaglia"` but `player.id=null`. Production stores
  that name, yet the event remains `512_unknown_goal_1`, debounce 0, with no
  downstream workflow. The read API emits `player:null`, so the portal also
  hides the available name. Frosinone's Antonio Raimondo searches belong to
  separate 26′ and 68′ goals.
- **Cause:** `event.Player.Known()` requires both ID and name. That one predicate
  currently controls identity completeness, debounce eligibility, discovery,
  public DTO population, recency, placeholder deletion, and completion. A
  usable name with a missing provider ID is therefore treated exactly like no
  scorer evidence.
- **Impact:** Unless the provider later adds an ID before fixture retirement,
  this real named goal never runs the required 15-search discovery workflow.
  It can retire after terminal grace because a debounce-0 placeholder is
  intentionally non-blocking.
- **Required design:** Separate at least `Searchable` (nonblank player name)
  from provider `Identified` (ID plus name). A name-only event should be able to
  debounce, search, emit its name publicly, and block completion while work is
  pending. The implementation must also define stable identity when a later
  provider ID arrives, so refinement cannot create a duplicate event/workflow
  or reuse a natural key incorrectly. The API DTO must represent a present
  player name with nullable ID instead of collapsing the whole player to null.
- **September evidence:** Four additional named goals with missing IDs never
  searched: Wrede 34′ (HEBC–Dortmund), Bayo 34′ and 53′ (Udinese–Venezia), and
  Mamadou Kone 54′ (Lens–Lorient). Exact IDs are in the
  [pre-rollout audit](./design/audits/pre-rollout-evidence-2026-09-08.md#existing-failure-classes-and-coverage-gaps).
  This reinforces the separate identity-v2 proposal; the event-update rollout
  does not change matcher or identity behavior.
- **Prior-decision boundary:** The 2026-08-05 placeholder decision rejected a
  noisy team-only fallback for events with no scorer. This event does have a
  player search term, so that rationale does not apply. Do not weaken searches
  to team-only queries as the fix.

### FF-077 — frontend interprets provider status and clock taxonomy

- **Status:** `validating`
- **Severity:** P2
- **Observed:** `ReconcileFixture` treated every status-code change as a
  structural invalidation. `1H -> HT`, `HT -> 2H`, and extra-time breaks
  therefore triggered `fixture.update` and a complete frontend refetch instead
  of updating the right-hand indicator inline. Vedanta Systems separately maps
  API-Football codes for playing/finished/upcoming/deferred grouping, clock vs
  status display, penalty formatting, winner highlighting, and deferred labels.
- **Cause:** Found Footy exposed provider facts but not its product
  presentation. The monitor returned independent `ClockChanged` and
  `Structural` booleans, while the `fixture.clock` subject was too narrow to
  carry a frozen-clock status transition. The BFF also discards the IDs already
  present in `fixture.update` and converts the signal to a full-window refresh.
- **Invariant:** Found Footy is the sole API-Football status interpreter. REST
  and inline NATS use one derived projection:
  `presentation_state`, `clock`, `status`, and `display`. Consumers render the
  selected generic value and group by presentation state; they do not maintain
  provider-code sets. Found Footy's processing state remains separate.
- **Implemented locally (2026-08-30):** `internal/contract/fixturepresentation`
  derives the shared REST/NATS projection. Monitor emits one typed action:
  `status`, `update`, or no-op. `fixture.status` replaces
  `fixture.clock`; `fixture.update` remains an ID-only targeted invalidation.
  `1H -> HT -> 2H` and `ET -> BT -> ET` stay inline, while `NS -> 1H`,
  `2H -> FT`, `P -> PEN`, and `PST -> NS` require a snapshot.
- **Production checkpoint (2026-08-30):** Found Footy release `e26966a`, shared
  schema `fb04fee`, and Vedanta Systems `81db099` deployed together. The public
  snapshot exposed one fixture collection with the four-field projection, no
  legacy buckets or nested elapsed value; portal health and the BFF production
  NATS subscription passed. No legacy producer path remains. Natural match-day
  validation still owes an inline period transition, a targeted fixture
  refetch, and a targeted video replacement.

### FF-078 — repeated-source evidence prunes public singleton clips

- **Status:** `validating`
- **Severity:** P3
- **Product rule:** A timestamp-verified active clip with popularity at least
  three suppresses all popularity-one clips for its event. An unverified clip
  at the same threshold suppresses only unverified popularity-one clips; it
  cannot hide a verified singleton. Popularity-two clips remain visible.
- **Implementation:** `ListLiveForEvents` derives the rule from each event's current live
  set before assigning contiguous public ranks. Suppressed assets and shares
  remain durable, active, and directly resolvable. The behavior is reversible
  if a threshold clip leaves the live set. No schema, workflow, or frontend
  implementation changes are required.
- **Production checkpoint (2026-08-30):** Release `1da93e1` deployed with both
  workers, API, and Twitter exposing its exact identity. A read-only scan found
  304 suppressed singletons across 166 events while all 942 live durable shares
  remained stored. Targeted REST reads returned one contiguous rank-1 verified
  clip for both currently affected 2026-08-30 events: T. Muller at 40′
  (`popularity: 7`) and A. Pellegrino at 70′ (`popularity: 3`). Each event's
  unverified popularity-one alternative remained durable but absent from the
  projection.
- **Completion condition:** Verify that the next natural threshold-crossing
  popularity bump emits `event.update` and causes an already-open consumer to
  replace the event with the newly pruned, contiguous list.

### FF-079 — shareless fixture retention destroys failure evidence

- **Status:** `validating`
- **Severity:** P1
- **Observed before FF-079:** The daily IngestWorkflow ran retention at 00:05 UTC with a
  hardcoded 14-day cutoff. `PruneCompleted` hard-deletes every completed
  fixture older than that cutoff when no `video_shares` row exists below it.
  The fixture delete cascades through events, candidate observations,
  downstream-workflow records, and assets. "No share" therefore means only
  that no candidate entered the public clip set; it does not mean that the
  fixture contains no operational or product evidence.
- **Production evidence:** A read-only 2026-08-30 audit of the next eligible
  set found two shareless fixtures. Liverpool–Como (`1550631`) contains no
  events or candidates. Tottenham–Hoffenheim (`1598622`) contains five events
  and 36 rejected candidate records. The current policy treats both fixture
  hierarchies identically and would permanently erase the latter failure
  corpus on the next eligible retention pass.
- **Cause:** Retention uses public URL existence as the root-row durability
  test. That is sufficient to decide whether deleting a share would produce a
  `404`, but it is not sufficient to decide whether fixture, event, search, or
  validation history has durable value. The policy systematically retains
  successful discovery histories while deleting failures, biasing the corpus
  used to improve search and validation.
- **Accepted contract:** Separate four independent concerns:
  1. The unfiltered public snapshot includes active and staging fixtures plus
     at least the most recent 14 distinct fixture-bearing completed dates. The
     cutoff is a read-model rule, not a delete boundary. Its canonical date
     basis must match the presentation consumer; do not silently replace it
     with elapsed `14 * 24h` time.
  2. Media remains available while its fixture is inside that public window.
     After the fixture exits, shares become durable `410` tombstones and
     Garage bytes are reclaimed.
  3. Fixture, event, candidate, validation-outcome, and workflow rows remain
     durable. Do not cascade-delete the fixture root during routine retention.
     Any later audit-data expiration requires measured growth, its own explicit
     policy, and a narrower deletion/archive boundary.
  4. Every minted share row remains indefinitely so a known public URL never
     changes from `410` to `404`.
- **Former reclaim durability gap:** `ListReclaimableEventIDs` selected an
  event through a non-removed share. `DestroyEvent` removes shares before it
  deletes Garage objects. If object deletion exhausts its Temporal retries,
  the removed share can keep the event off the next daily worklist even though
  bytes remain. An asset created before public share placement is also not a
  share-derived work item. Share state is therefore not durable proof of byte
  reclamation.
- **Implementation:** Routine retention no longer exposes or calls a fixture
  delete. `PUBLIC_HISTORY_COMPLETED_FIXTURE_DATES` defaults to 14 and is shared
  by API and worker profiles. Snapshot and search select all staging/active
  fixtures plus the newest N distinct completed UTC kickoff dates in one SQL
  statement. Request assembly batches fixtures, events, discovery state, and
  clips. The media planner selects events through unreclaimed assets below the
  same cutoff. `DestroyEvent` stamps `video_assets.object_reclaimed_at` only
  after each successful Garage delete; later attempts select only unstamped
  objects regardless of share state. The old Temporal activity name remains
  replay-compatible. FF-024 still owns abandoned `staging/` objects, while
  FF-072 owns final objects that never acquired a database owner.
- **Regressions:** Prove that an old shareless fixture with rejected
  candidates and an old empty fixture both retain their rows; an unshared
  asset is reclaimed without deleting its audit hierarchy; a shared asset
  produces a removed share plus a reclaimed object marker; a partial Garage
  failure leaves only failed assets eligible for retry; and the unfiltered API
  window is bounded without affecting targeted retained-row lookup or direct
  share resolution.
- **Production checkpoint (2026-08-31):** Migration
  `20260830_01_separate_retention_lifecycles.sql` and release `424ce66`
  deployed successfully. The migration added only the nullable reclamation
  marker, its temporal check, and three partial lookup indexes; it deleted or
  rewrote no application rows. The migration runner and every database-backed
  application process verified schema hash `d4691198111b` before serving.
- **Completion condition:** Verify that a natural expiry preserves SQL history
  while reclaiming only media outside the public window, including a durable
  retry after any partial Garage failure.

### FF-080 — recurring superseded MD5 can fail accepted-candidate placement

- **Status:** `implemented`
- **Severity:** P1
- **Observed:** On 2026-08-31, Raphinha's 19′ event in Barcelona–Rayo
  (`75288d5d-5af7-474d-b5e5-cb511ccb9405`) rediscovered bytes whose
  deterministic asset already existed but had been superseded. Recovery had
  restored only live assets, so the workflow classified the MD5 as new and
  `CommitClipPlacement` correctly refused to make the retired asset live
  again. The activity exhausted retries and restarted the workflow. A later
  live winner happened to arrive, after which the same candidate could receive
  duplicate credit; without that arrival the checklist could have remained
  open.
- **Cause:** Asset identity is deterministic on `(event_id, md5)`, but the
  in-memory exact set forgot every MD5 when its asset left the active share
  set. Supersession changed the public representative without preserving the
  retired exact variant as an alias of that representative.
- **Invariant:** Every accepted persisted MD5 represented in an event's active
  dedup set has one live canonical root. Rediscovering any variant in that
  root's supersession history must credit the live root through the normal
  atomic placement transaction. It may not recreate, reactivate, or place
  against the retired asset.
- **Implementation:** `LoadEventAssets` now follows each event asset's
  `superseded_by` chain, fails closed on a cycle or cross-event edge, and
  returns aliases only when the terminal root is an active public asset. New
  EventWorkflow histories restore that map and redirect all aliases whenever
  placement supersedes a loser. A known variant skips repeated hash/vision but
  still commits candidate attribution, popularity, derived rank, cleanup, and
  `event.update` invalidation against the live root. The Postgres live-winner
  guard remains defense in depth. The command change is gated by
  `ff-080-canonical-exact-alias`.
- **Regressions:** Activity tests cover live-root restoration through a retired
  variant and explicit three-node cycle rejection. Workflow coverage
  rediscovers a retired MD5, requires placement against the restored live root,
  and permits no hash or vision call.
- **Completion condition:** Release the worker change, verify one natural
  recurring retired variant credits its live root without workflow restart,
  and separately repair the one known legacy supersession cycle after an
  explicit production-data approval. See the
  [decision](./decisions/2026-08-31-exact-variants-follow-live-canonical-asset.md).

### FF-081 — pairwise quality policy is not a stable cluster order

- **Status:** `confirmed`
- **Severity:** P2
- **Cancelo comparison (2026-09-16):** The first Barcelona–Racing goal's
  [retained-original review](./design/audits/cancelo-first-goal-selection-2026-09-16.md)
  shows a 58.885-second 1280×736 keeper replacing a 58.474-second 1280×720
  keeper through the final pixel-count tiebreak. The previous cut has more
  buildup; the selected cut has later replays. Similar duration and a direct
  match do not establish complete substitution. Popularity 63 is matching-source
  support; the selected MD5 appeared once. Public rank does not drive graph
  restoration. No new selection policy or user quality label is accepted.
  The full follow-up verified all 25 originals and recomputed every variant's
  direct score using the production matcher. The buildup/goal plus longer-replay
  alternative scores 48/17 and supports the same 63 distinct sources as the
  current 63-point bridge; its members do not directly match each other.
  Review that content/quality tradeoff before changing replacement policy.
- **Observed:** Production contains one three-asset supersession cycle on K.
  Danso's 67′ Tottenham–Charlton event
  (`fa9af5bb-f842-47df-9ecf-cd44c16d0e75`). Under the current comparator,
  the 8.4 s clip beats the 8.9 s clip on density, the 10.1 s clip beats the
  8.4 s clip on duration, and the 8.9 s clip beats the 10.1 s clip on density.
  The cycle predates FF-066. Direct resolution fails closed at its bounded
  traversal guard; a separate active share keeps the event visible.
- **Cause:** `IsUpgrade` is a thresholded pairwise relation, not a total order.
  Selecting the best member by folding it over `matchAssets` can therefore
  depend on current evidence order. A dHash bridge may consolidate several
  incumbents onto a winner that another arrival order would not select.
- **Current boundary:** FF-066's event-locked transaction requires the selected
  winner to be live and prevents the old compatibility sequence from creating
  another persisted cycle. It does not make keeper quality order-independent.
  FF-080 prevents recurring exact variants from exercising a retired winner;
  it deliberately does not change public keeper policy.
- **Urgent correctness slice:** [FF-092](#ff-092--losing-bridge-retires-a-kept-clip-that-the-winner-does-not-match)
  now has a concrete Mastantuono second-goal loss: an incoming bridge lost,
  but two nonmatching incumbents still consolidated. The bounded placement
  correction is deployed and validating, independently of this issue's
  unresolved quality and public-set policy; no further crop or model benchmark
  is needed for it.
- **Research checkpoint (2026-08-31):** The read-only retained corpus contains
  1,815 assets and 376 reconstructed match/supersession components. Only the
  legacy Danso component has a quality cycle. Fifty-four components contain a
  dHash bridge and twelve remain arrival-sensitive under exhaustive or 100,000
  deterministic replay orders. Component-anchored bands do not remove that
  topology sensitivity. Strict ordering misses 38 current terminal sets;
  fixed logarithmic bands disagree with 17 anchored winners. Even the best
  bounded log-linear fit reverses 11 acyclic historical supersessions and
  chooses five non-terminal component winners.
- **Rejected direction:** Do not persist a transitive perceptual cluster or
  collapse full dHash connected components. Visual review found both true
  subset duplicates and distinct broadcasts/edits in the same connected
  graphs, plus FF-003 false-semantic clips connected through shared broadcast
  segments. Transitive closure would trade extra videos for false data loss.
- **Pair-review checkpoint:** Keep the current production comparator. The read-only
  audit command now emits one stable row per direct dHash match with separate
  `dedup_decision` and `quality_winner` labels plus cadence, compression,
  completeness, resolution, source, and topology evidence. FF-082 retains
  frame rate for new assets; old corpus rows remain unknown. The prioritized
  review classified every arrival-sensitive component that still had visible
  bytes and five retained threshold cases. Comparable duplicate bridge leaks
  favored the current keeper, while J. King proved that duration-first
  metadata can prefer a longer screen/player-chrome copy over a cleaner short
  copy. Cadence did not reverse a reviewed keeper. Ten accepted judgments now
  form an executable non-media corpus with full derived dHash sequences,
  retained metadata, human labels, and snapshots of current behavior. Tests
  replay current behavior without redefining it as the desired result.
- **Picture-quality pilot (2026-09-09):** The isolated OpenCV BRISQUE baseline
  completed two identical-score runs on ten saved clips and twenty generated
  control scenarios. Shared-action scoring agrees with the Adams judgment and
  tentative Palacios-A/Mariano-B presentation preferences, but added noise
  improves its scores substantially; whole-clip/crop aggregation can reverse
  preferences. Do not adopt it as a standalone keeper score. The same
  [report](./design/audits/video-picture-quality-2026-09-09.md) records today's
  Demirović hat-trick compilation replacing a dedicated third-goal cut: real
  overlap plus unrelated extra duration must not imply a better substitute.
  Palacios/Mariano replacement choices and all production policies remain open.
- **Lens winner recurrence (2026-09-11):** Slavia Praha–Lens fixture `1635729`,
  Aguilar 90+3′ event `431df453-6087-4c43-9283-37c0faa4a951`, replaced its
  32.981-second keeper with an 83.925-second CBS source describing both Lens
  stoppage-time goals. The user reports the preceding goal in the displayed
  clip. Retained history shows a sampled 92:44 clock; exact stored hashes
  reproduce a 148-sample sustained match with five misses, and the current
  comparator chooses CBS on capped duration. Earlier shares are superseded,
  not reclaimed. The [incident evidence](./design/audits/lens-winner-selection-2026-09-11.md)
  separates this placement decision from search failures and records that
  independent media inspection awaits explicit export approval. No repair,
  new keeper label, or policy change has been made.
- **Learned-model checkpoint (2026-09-10):** The original Apache-licensed NIMA
  technical weights completed two identical-probability runs on the same
  saved inputs. NIMA agrees with Adams/Mariano, disagrees with tentative
  Palacios-A, rewards noise on Adams, and reverses Adams's shared-section
  preference under center cropping. The shared runner preserves all previous
  BRISQUE scores. Neither score is approved for production selection; do not
  fit a combined policy to these examples. MANIQA's source license is verified
  but checkpoint-specific permission remains unconfirmed. The
  [comparison report](./design/audits/video-nima-quality-2026-09-10.md) records
  measurements, provenance, controls, and the held-out evaluation boundary.
- **Native-resolution model checkpoint (2026-09-10):** Google's official
  MUSIQ KonIQ-10k v1 export has an explicit Apache-2.0 model-instance license.
  On the same frozen corpus, it penalizes noise on both controls but disagrees
  with the accepted Adams keeper and tentative Palacios picture preference;
  it agrees with Mariano. Cropping reverses other pair preferences and
  sharpening earns a substantial unlabelled bonus. The isolated CPU run
  reaches its 4-GiB RAM cap and uses swap. Native-resolution scoring is not
  sufficient to recover the desired keeper behavior. Do not promote this
  score or fit an ensemble to these examples; retain content, cadence, and
  presentation as separate questions. See the
  [MUSIQ evidence](./design/audits/video-musiq-quality-2026-09-10.md).
- **Coverage-policy checkpoint (2026-08-31):** `Match` now delegates to a
  behavior-preserving `BestAlignment` primitive that also returns left/right
  offsets, aligned frames, and tolerated gaps. The offline audit reports each
  side's contiguous aligned coverage and replays an explicitly experimental
  rule: 90% coverage is required to treat a presentation as covered, and a
  replacement may lose at most 10% in every available technical dimension.
  On the retained corpus, 538 of 1,051 direct edges are partial overlaps and
  the experiment keeps both sides on 674 edges. It rejects 454 of 661 prior
  supersessions that still match. The reviewed Mbappé 80′ collapse also
  appears partial under this measurement. This falsifies longest contiguous
  match coverage as a sufficient production substitution rule; no runtime
  behavior changed.
- **Stable-offset checkpoint (2026-08-31):** Aggregating every similar frame
  along the primary or sustained route's qualified offset recovers 237 former
  partial edges. With an experimental 80% bilateral coverage boundary and 75%
  full-overlap similarity floor, the corpus has 73 equivalent, 75
  left-containing, 602 right-containing, and 301 partial edges. The rule keeps
  both sides on 490 edges and rejects 329 of 661 still-matching historical
  supersessions. It also increases arrival-sensitive components from twelve
  to twenty, so directional pairwise substitution remains unsuitable as the
  public-set reducer. The reviewed Mbappé pair now classifies correctly as
  right-containing (84.2% of the short cut at 85.9% similarity). With its
  retained 30/50 fps evidence, the independent 90% per-frame compression floor
  still keeps both even though human review prefers the 1080p50 clip. Coverage
  and technical preference are now separate measured failures.
- **Cadence/direct-cover checkpoint (2026-08-31):** A second technical relation
  treats pixel area, reported cadence, and spatial bitrate density as
  independent evidence. It does not divide density by cadence. This changes
  the reviewed Mbappé outcome from `keep_both` to the accepted longer 1080p50
  winner. The historical production export cannot measure the wider effect
  because its frame-rate column is uniformly unknown; its pair counts remain
  identical to the stable-offset baseline. An exact direct-cover experiment
  then selected the smallest set for which every hidden asset has a selected
  direct substitute. It follows no transitive paths and solved every retained
  component exactly (largest size nine). The result selected 672 assets versus
  400 historical terminal assets, changed 223 of 376 components, and had 17
  equally small covers before the experimental exact-observation/asset-ID
  tiebreak. The solver removes arrival order, but the current evidence relation
  would expose far too many historical variants and its tiebreak is not an
  accepted product rule.
- **September checkpoint:** The
  [new audit](./design/audits/pre-rollout-evidence-2026-09-08.md#ff-081082083-quality-evidence-now-supports-the-next-review)
  exports the expanded corpus and preserves five natural cadence-comparison
  pairs, including never-public variants, outside ordinary media cleanup in a
  local research copy. The cadence-aware experiment changes 128 direct-pair
  decisions, but these are unreviewed predictions, not accepted winners.
- **Bounded review (2026-09-08):** The
  [five-pair review](./design/audits/video-cadence-review-2026-09-08.md)
  verified all ten saved files and replayed current/experimental outcomes.
  Every keeper has the same conspicuous watermark/framing family and more
  exact-MD5 observations than its losing copy; frequency alone preserves all
  five choices. Four win on duration; Palacios survives a tie despite cuts
  with different footage. El Khannouss's 60-fps encoding contains alternating
  near-repeated motion. The cadence experiment prefers Adams's cleaner copy
  but keeps both on the other four. Derived hashes and metadata now form a
  separate executable corpus; only Adams has a subsequent explicit user label.
- **Adams acceptance and cadence experiment (2026-09-08):** The user chose
  the shorter Adams copy as the sole keeper because it retains essentially all
  useful content and looks better. Its label is pinned independently of current
  behavior. The offline native-frame experiment detects factor-two repetition
  in three El Khannouss windows but none in the four Adams 60-fps windows.
  Controlled repeated, re-encoded, static, and interpolated motion demonstrates
  the distinction between repeat evidence and proof of native FPS. No runtime
  behavior changes. See the [results and limitations](./design/audits/video-cadence-review-2026-09-08.md#adams-acceptance-and-cadence-experiment).
- **Aligned-section checkpoint (2026-09-08):** The offline report now exposes
  each route's shared sections, unsupported edges/interior gaps, and supported
  versus span coverage beside unchanged quality predictions and human labels.
  Replaying both review corpora and 2,030 saved direct pairs confirms the
  Palacios partial-overlap and Mariano containment distinction. Adams and the
  accepted Mbappé keeper also show that stricter measured support must not
  become a new automatic replacement threshold. No runtime changes. See the
  [experiment and remaining boundaries](./design/audits/video-overlap-review-2026-09-08.md).
- **Quality-policy follow-up:** Agree replacement and presentation judgments for
  Palacios and Mariano before changing the technical-quality relation.
  The [content-tradeoff review](./design/audits/video-cadence-review-2026-09-08.md#palacios-and-mariano-content-tradeoffs)
  also identifies the keep-both interaction with FF-078 singleton pruning,
  public ordering, and single-credit popularity attribution. Retaining two
  roots alone does not guarantee two public clips. These are policy questions,
  not new accepted labels or runtime changes.
  Account for misleading encoded cadence, presentation defects, and the
  current format-level (not video-only) bitrate proxy. Do not change
  `IsUpgrade` or adopt direct-cover visibility until reliable presentation evidence
  resolves the FF-052 screen-detection gap. Any replacement must be a
  documented product policy, not fitted metadata weights. Separately repair
  the three legacy Danso edges onto the clear 62.159 s active winner after
  explicit production-data approval. See the [focused
  audit](./design/audits/video-quality-2026-08-31.md).
  Correct the offline report's unconditional legacy limitation labels: cadence
  and first-loss evidence are absent in old rows, not in every exported row.
- **2026-09-10 discussion checkpoint:** Return to graph selection and the
  existing aligned-section evidence; park crop integration and further
  picture-model benchmarking. Separate measured shared footage, an accepted
  directional replacement rule, and selection of the visible set. The graph
  storage/evidence exists, but the direct-cover selector remains offline.
  Cropping and a learned quality score are not prerequisites for this design
  discussion. Unmatched hash regions remain unknown, and tentative Palacios/
  Mariano picture preferences must not be promoted to discard decisions.
  Preserve the accepted Adams/Mbappé judgments and the FF-078 visibility and
  single-credit popularity questions; do not adopt a new coverage percentage
  or quality tiebreak from this checkpoint.
- **Restoration checkpoint (2026-09-12):** The user agreed to start reversible
  selection: A must be reconsidered when A → C → B leaves selected B without
  direct replacement evidence for A. The new offline mode preserves both
  endpoints in all six saved Mastantuono arrival orders; FF-092 alone does so
  in four. Across 479 saved multi-node components, five first-observation-order
  final sets change; these are simulations, not confirmed production losses.
  General arrival dependence remains. The
  [audit](./design/audits/video-restoration-2026-09-12.md) records the full scope
  and the [proposal](./design/proposals/reversible-video-selection.md) separates
  overlap, replacement suitability and selected-set enforcement.
- **Implementation checkpoint (2026-09-12):** FF-093's accepted evidence and
  FF-081's pure planner plus atomic reselection repository are implemented
  locally, not deployed. The new operation handles already accepted data,
  preserves share/clock identity, splits complete observed-source credit and
  records immutable previous topology with retry-safe receipts. Incomplete
  historical attribution returns a typed error instead of a fabricated split.
  See the [decision](./decisions/2026-09-12-restored-clips-keep-one-source-owner.md).
  Saved-data topology matches the experiment across 479 components and 1,490
  prefixes using explicitly synthetic acceptance/votes; PostgreSQL tests cover
  actual credit, visibility, retries, stale plans, rollback and removal.
- **Workflow integration (2026-09-12):** Incoming placement and reselection now
  share one transaction, with bounded real object checks, retry receipts and
  current-state recovery. The workflow replaces roots/aliases before publication,
  and exact recurrence does not double-increment the returned source count.
  Revocation shares the event lock; removed-event retries do not require staged
  bytes. Incomplete old attribution explicitly skips only graph repair, keeping
  ordinary accepted placement durable. See the
  [integration decision](./decisions/2026-09-12-selection-commits-with-incoming-placement.md).
  No never-public variant inherits its winner's clock. The user confirmed on September
  12 that FF-078 stays unchanged: restoration and independent content do not
  exempt a popularity-one keeper from the existing threshold/asymmetry rule.
  Test visibility from the recomputed credits, including a restored clip moving
  from one to two. This visibility question is settled, not an implementation
  blocker; credit assignment is now specified, while whole-video replacement
  suitability remains separate from the direct-support topology correction.
  A learned quality model is not a prerequisite for the topology correction.
  The selector is now wired behind a Temporal marker; review also adds the
  event-leading accepted-validation index to prevent unrelated-history scans
  during placement. Its index-only migration leaves evidence and votes unchanged.
  Targeted index/migration and saved-corpus checks pass. The complete PostgreSQL
  package rerun also passed with an explicit 30-minute budget and retained output,
  clearing the earlier ten-minute timeout without a source correction; see the
  [review verification](./design/audits/video-restoration-2026-09-12.md#review-correction-event-local-validation-lookup).
- **Support-scoring review (2026-09-12):** The user requested correct exact and
  assigned support semantics, independently of keeper quality and compatibility.
  The [offline historical audit](./design/audits/video-popularity-2026-09-12.md)
  reconciles 278 September 11 events and projects the actual local planner.
  Two restoration cases expose ambiguous support; conditional reassignment in
  Maitland-Niles changes singleton visibility without changing quality. The
  missing own validation remains unknown; this is not an approved repair.
  The initial review preserved one source owner and the current FF-078 threshold.
  Representative ownership remained separate from popularity feedback or an
  accidental old aggregate. No owner/quality policy was adopted in that review.
  The offline tool and regression tests are local only.
- **Direct-support comparison (2026-09-13):** At the user's request, compared
  exclusive assigned popularity with non-exclusive direct source support on
  fixed recorded and restoration-projected sets. In the 278 attributable
  events, conditional scores agree for 276. After restoration, Maitland-Niles
  changes from 31/1 to 31/6 and exposes one more clip; Mastantuono changes from
  27/9 to 22/19 without changing order. Missing own validation remains explicit;
  these are not safe historical repairs or proven display improvements. The
  [audit](./design/audits/video-direct-support-2026-09-13.md) records the counting
  semantics, evidence gaps and tests. This reopens discussion of the public
  score's meaning, not the graph foundation or keeper quality. The one-owner
  runtime policy was the baseline for this experiment; the subsequent decision
  below changes scoring, while FF-078 thresholds remain unchanged.
  At that comparison checkpoint the migration chain remained unapplied and
  production was unchanged; the approved rollout is recorded below.
- **Direct support adopted (2026-09-13):** The user chose direct rather than
  assigned support. The local planner now counts accepted observations once per
  directly matching selected clip, independently of canonical alias routing.
  Scores overlap across clips and cannot be summed into unique event sources.
  Exact repeats, multi-keeper replacement, recovery and notifications use the
  existing combined transaction; quality and FF-078 are unchanged. Own acceptance
  is required, while missing/reclaimed source bytes do not erase retained evidence.
  Unknown attribution retains the explicit legacy fallback; deployment does not
  automatically rescore old events. See the
  [decision](./decisions/2026-09-13-popularity-counts-direct-support.md).
  No new fields are needed; a migration extends the receipt-version CHECK and
  updates column descriptions without rewriting scores or receipts.
  The complete race-enabled Go/integration suite, saved-corpus checks, build,
  vet and scoped lint pass. The saved comparison report remains byte-identical;
  the implementation was subsequently committed and deployed as `8c836e0`.
- **Rollout (2026-09-13):** The four migrations and exact application release
  passed their gates after Ferrán's discovery completed. Existing events were
  not rescored. At that checkpoint the new path awaited natural accepted candidates;
  see the [release evidence](./history/direct-support-rollout-2026-09-13.md).
- **Natural validation (2026-09-13):** Eight goals completed all fifteen usable
  searches. All 122 new selection receipts applied without skips; 81 were exact
  recurrences. Independently recomputed direct scores match all fifteen selected
  clips, and all 130 backend update activities completed. No natural restoration
  or source supporting several current keepers occurred. The release evidence
  separates these results from partial latency measurements, unobserved frontend
  rendering and the existing download/search/model failures.
- **Historical preview (2026-09-13):** The approved
  [Maitland-Niles review](./design/audits/maitland-niles-selection-preview-2026-09-13.md)
  verifies all ten originals and supplies fresh acceptance for the four
  never-public variants. Preserving existing share acceptance, the deployed
  planner proposes public scores 31/6 and restoration of the focused original.
  The current keeper contains the same goal; direct hashes still fail both
  windows, so this is invariant repair, not proof of independent footage or
  better quality. A separate all-fresh overwrite was blocked by a model-induced
  false clock rejection, now linked to FF-094. No production repair was applied.
- **Historical repair (2026-09-13):** Subsequent explicit approval applied the
  [bounded Maitland-Niles restoration](./history/maitland-niles-restoration-2026-09-13.md).
  Four fresh never-public evaluations, restored original share and direct scores
  committed together; independent REST and public SSE confirmed 31/6. Existing
  share validation and all observed-source identities were preserved. This
  operator repair does not replace natural-restoration acceptance or fix FF-094.
- **Next:** Validate natural restoration, multi-keeper direct support and exact
  recurrence, and frontend updates; measure larger-event placement/HEAD latency
  and Temporal payload/history growth.
  Do not apply simulated corpus changes as automatic historical repairs.

### FF-082 — retain cadence as independent keeper-quality evidence

- **Status:** `validating`
- **Severity:** P3
- **Observed:** Before FF-082, `DownloadAndStage` probed and returned frame
  rate, but `clip`, `video.Asset`, and `video_assets` did not retain it. The
  retained FF-081 corpus therefore cannot
  distinguish a 30 fps encode from a 60 fps encode except indirectly through
  bitrate. The former `bitsPerPixel` helper name described bitrate divided by
  spatial pixels—bits per pixel per second—not per-frame density.
- **Boundary:** Presentation defects such as screen capture, editorial chrome,
  crop, and wrong-event footage remain FF-003/FF-004. Cadence is a narrower
  missing input and must not be treated as a proxy for those semantics.
- **Implementation:** Migration `20260831_01_add_video_frame_rate.sql` adds a
  nullable positive `DOUBLE PRECISION` column without rewriting old rows. New
  histories carry the existing ffprobe value through the
  `ff-082-cadence-metadata` marker, atomic placement, recovery projection, and
  asset domain. The old density helper is now named spatial bitrate density;
  its calculation and keeper threshold are unchanged.
- **Review contract:** The FF-081 direct-pair manifest exposes frame rate,
  spatial bitrate density, and derived bits per pixel per frame independently.
  Human labels decide both collapse and quality. No single field is treated as
  the answer.
- **Regressions:** Domain, activity, workflow-version, migration, Postgres
  asset/placement, and manifest tests cover nullable old rows and positive new
  cadence.
- **Production validation (2026-09-08):** Deployed before this audit. All 590
  accepted assets first seen in the September pre-rollout window retain
  cadence, including natural 30/50/60 fps values. Five approximately-60-fps
  variants and their 30-fps keepers are preserved locally for FF-081 review.
- **Remaining acceptance:** Natural cadence cases now have executable
  snapshots and a bounded source-frame review; user quality judgments remain
  open before changing `IsUpgrade`. Persistence itself has natural production
  evidence. See the
  [quality checkpoint](./design/audits/pre-rollout-evidence-2026-09-08.md#ff-081082083-quality-evidence-now-supports-the-next-review).
- **Decision:** [Video cadence is independent quality evidence](./decisions/2026-08-31-video-cadence-is-independent-quality-evidence.md).

### FF-083 — accepted losing variants disappear before quality review

- **Status:** `validating`
- **Severity:** P2
- **Observed:** Before FF-083, a distinct MD5 that passed vision but lost its
  first dHash/quality comparison never entered `video_assets`. Atomic placement
  credited its candidates directly to the selected winner and deleted staging.
  The retained FF-081 corpus therefore contained only former public winners,
  not every presentation the comparator rejected.
- **Impact:** Direct source-to-variant attribution, hashes, cadence, metadata,
  and reviewable bytes were lost. The remaining graph could explain later
  supersession between public roots but could not measure ordinary first-loss
  decisions, which biases keeper-policy research toward clips that once won.
- **Invariant:** Every vision-accepted distinct MD5 is one event-scoped asset
  node. Its `superseded_by` edge records only the direct committed placement
  decision. Candidate `observed_asset_id` stays on those exact bytes while
  `credited_asset_id` follows the live root. Graph connectivity is never
  transitive content identity.
- **Implementation:** New histories use
  `ff-083-accepted-variant-evidence`. The placement activity copies a missing
  observed variant to its deterministic asset key even when an incumbent wins;
  the event-locked transaction inserts the node and edge, records stable
  observation plus retry-idempotent root credit, and leaves exact-MD5 frequency
  derivable from candidate observations without overloading aggregate root
  popularity. Hidden variants receive no public share.
  Recovery reads every event asset for exact aliases. Immediate loser deletion
  is gone; FF-079 reclaims all event bytes after the fixture leaves the public
  window while SQL evidence remains.
- **Regressions:** Activity coverage proves a losing variant copy survives
  placement and retry without recopy. Postgres coverage proves node/edge,
  observed-versus-credited attribution, aggregate root popularity,
  public-root-only reads, and exact recurrence idempotency. Recovery includes shareless accepted
  variants. Migration and schema gates require the nullable correlated FK and
  partial lookup index.
- **Production validation (2026-09-08):** Deployed before this audit. The
  September window contains 184 accepted variants that never had a public
  share, with stable observed-versus-credited attribution. Five such variants
  and their keepers were downloaded from exact Garage keys; all ten sizes and
  MD5s matched. The full metadata/hash export and review manifest are saved.
- **Remaining acceptance:** Visually review the preserved natural pairs under
  FF-081; Adams now has a user label, but the other four pairs and a new keeper
  policy remain unaccepted. See the
  [preserved evidence](./design/audits/pre-rollout-evidence-2026-09-08.md#preserved-local-review-material).
  Historical first-loss variants cannot be backfilled.
- **Decision:** [Accepted variants form direct lineage, not perceptual clusters](./decisions/2026-08-31-accepted-variants-form-direct-lineage.md).

### FF-085 — asynchronous event completion has no live invalidation

- **Status:** `validating`
- **Severity:** P1
- **Observed:** Mbappe's 90+4′ missed-penalty workflow for Real Betis–Real
  Madrid on 2026-09-04 committed its final video update about 12 seconds before
  `MarkDownstreamComplete`. The API subsequently derived `phase=complete`, but
  no NATS message represented that last public projection change. More
  generally, a no-candidate event can remain `searching` until a full REST
  snapshot.
- **Cause:** `event.video` was named and invoked as a clip-set dirty signal even
  though it was the only asynchronous event-level invalidation lane. Workflow
  completion writes `event_downstream_workflows.completed_at` outside fixture
  reconciliation, so no later `fixture.update` is guaranteed.
- **Accepted contract:** Replace `event.video` with `event.update`, retain its
  `{event_id, fixture_id}` payload, and emit after both accepted placements and
  durable workflow completion. The consumer refetches and upserts the event;
  it recovers the parent fixture through a targeted fetch when absent.
  Provider-owned event additions, removals, and corrections remain
  `fixture.update`.
- **Implementation:** New histories use the `ff-085-event-update` Temporal
  marker and `PublishEventUpdate` for placement and completion. Existing
  histories preserve their command graph through the registered
  `PublishEventVideo` compatibility activity, which forwards to the current
  wire subject. Shared schemas and producer goldens use `event.update`.
- **Pre-rollout gates (2026-09-08):** Producer `dbc2a76` and shared schemas
  `fcfb28f` were committed. Consumer `ca1f8e5` passed its 38 tests, type-check,
  and both production image builds before the coordinated deployment below.
- **Production rollout (2026-09-08):** Found Footy `3723ce2` and Vedanta Systems
  `ca1f8e5` deployed together with zero active discovery workflows. Release
  identities, public REST, the production NATS subscription, and public SSE
  connection passed; natural completion delivery remains unverified. See the
  [rollout evidence](./history/event-update-rollout-2026-09-08.md).
- **Remaining acceptance:** The
  [coordinated hard cutover](./decisions/2026-09-08-event-update-uses-coordinated-cutover.md)
  is deployed, with no dual-subject consumer. Refresh already-open browser
  bundles and verify authoritative snapshot recovery. Prove a natural
  no-candidate event changes from `searching` to `complete` without a refresh.
- **Decision:** [Event updates own the asynchronous event projection](./decisions/2026-09-04-event-updates-own-async-projection.md).

### FF-086 — live event delivery cannot identify or recover a silent no-op

- **Status:** `validating`
- **Severity:** P1
- **Observed:** The same Mbappe event received many successful Found Footy
  `event.video` publications while the production BFF retained its wildcard
  NATS subscription, but the browser exposed the videos only after a date
  toggle forced a REST snapshot. Durable data and the API were correct.
- **Unknown boundary:** Neither the BFF nor browser records the successful
  NATS-receive, targeted-fetch, SSE-write, browser-receive, and React-apply
  sequence. The incident therefore cannot be assigned to one exact hop.
- **Known consumer defect:** The pre-cutover React handler replaced only an event
  already present in its fixture. If an earlier fixture hint was missed, every
  later event notification is silently discarded. Core NATS and SSE do not
  replay that missing hint.
- **Required work:** Vedanta Systems must upsert an event update, recover an
  absent parent fixture, and expose bounded counters or logs for each live-feed
  hop plus rejected/no-op client patches. Preserve full REST recovery on
  initial connection and reconnect. Do not infer that FF-085's completion
  signal alone explains or fixes this incident.
- **Frontend checkpoint (2026-09-08, agent-reported):** Consumer `ca1f8e5`
  implements event upserts, missing-parent recovery, stale-response protection,
  and bounded delivery diagnostics. Its 38 passing tests include real NATS/SSE
  and reconnect coverage. Natural end-to-end validation remains after the
  deployment below; the historical Mbappe incident's exact failed hop is still
  unproven.
- **Production rollout (2026-09-08):** Consumer `ca1f8e5` is now live with the
  matching producer. Public snapshot and SSE handshake passed, and the new
  BFF holds the production subscription. Event receipt through actual browser
  application remains the natural-match acceptance gate; deployment alone
  does not close the historical delivery investigation.

### FF-084 — event removal can leave or recreate pending candidates

- **Status:** `implemented`
- **Severity:** P2
- **Observed:** A read-only production audit on 2026-08-31 found 53 candidate
  rows still `pending` after their discovery parent had completed. Fifteen
  belonged to removed events and the newest was created that day. The other 38
  are older pre-FF-034 residue under `no_candidates`,
  `candidates_no_assets`, or `assets_surfaced`; none of the 53 carried an
  asset credit. This issue owns only the 15 removal-derived rows.
- **Cause:** `RegisterEventAbsence` marked the event removed and closed its
  downstream checklist in one transaction, then the monitor requested
  Temporal cancellation. It did not terminalize candidate rows. Cancellation
  is cooperative, so an observation or terminal activity already running
  could also commit after removal and create or restore a pending row.
  Historical replay preparation had the same reopen window.
- **Invariant:** Once `events.removed` is true, that event has no pending
  candidates. Removal, observation, ordinary terminal persistence, replay
  preparation, and accepted placement serialize on the event row. Terminal
  outcomes that committed before removal remain immutable; only pending or
  newly observed rows become `rejected/event_removed`.
- **Implementation:** Candidate observation and outcome writes now use one
  Postgres repository that locks the event before mutation. The removal
  transaction terminalizes all pending candidates before closing the parent
  checklist. A late writer retains its immutable evidence but commits directly
  as `event_removed`. Replay preparation rejects removed events, and placement
  uses the same helper without overwriting an earlier uncredited terminal
  verdict. Migration
  `20260831_03_terminalize_removed_event_candidates.sql` repairs only pending
  rows joined to removed events; it deliberately leaves the 38 unrelated
  historical rows for their owning recovery policy.
- **Regressions:** Postgres integration coverage proves removal closes pending
  candidates while preserving terminal rows, every late activity path remains
  terminal, removed events cannot enter replay, and the bounded migration does
  not touch a live event's pending candidate.
- **Completion condition:** Apply the data migration, release the worker, then
  verify removed events have zero pending candidates and that a natural late
  cancellation records `rejected/event_removed` without reopening its parent.

### FF-003 — candidate can pass without exact-event semantic evidence

- **Status:** `confirmed`
- **Severity:** P1
- **Observed:** Lens–PSG fixture `1546791` on 2026-08-16,
  Barcelona–Al Ahly fixture `1604797` on 2026-08-19, and Atletico
  Madrid–Malaga fixture `1570334` on 2026-08-19.
- **Invariant:** A candidate should not surface as footage of an exact event
  solely because a broad team/player term, generic football imagery, or a
  matching scorebug clock passed independently. Stronger evidence that the
  media depicts another event, an edited substitution, or a non-match meme
  must prevent exact-event attribution. The same genuine clip may legitimately
  represent multiple events; cross-event reuse is not itself a defect.
- **Cross-event evidence:** Tweet
  `https://x.com/FH4A/status/2089071008082784644`
  (`md5=059e019aafd963d208782d35e8d1eb12`, 11.9 seconds) was promoted as
  unverified for both Thauvin's 32′ goal and Antonio's 39′ red card. Its Arabic
  text explicitly describes Antonio's red card. It appeared immediately after
  that event and Antonio's `(antonio OR Lens)` search found it on attempt 1.
  Thauvin's older `(thauvin OR Lens)` workflow found it on attempt 8 through
  the generic `#lens` match. With no readable broadcast clock, both workflows
  accepted it as unverified.
- **Edited-event evidence:** Gordon's missed-penalty event
  `51fcd0ba-fe31-4164-bd7d-676149341652` promoted tweet
  `https://x.com/ThomX77/status/2090170818001018909` as share
  `s_531b03a142e9`. It is rank 1, clock-verified at 90′, and has popularity 20.
  User visual review found that the clip is a meme which edits Gabriel's
  Champions League penalty miss over Gordon's miss. The clock gate and generic
  football gate therefore behaved as specified, but the sampled evidence did
  not establish that the depicted kick was Gordon's event.
- **Non-event meme evidence:** Lee Kang-in's 70′ goal event
  `8f04ffe7-9207-4727-b093-98cf3013c6f4` promoted tweet
  `https://x.com/neferlipa/status/2090176941257044133` as share
  `s_1a6954f47c3e`. It is rank 2, unverified, and has popularity 7. Its text
  strongly names Kang-in, but user visual review found a K-pop artist dancing
  in an Atletico shirt rather than goal footage. Rank 1 remains the legitimate
  clock-verified goal, so this is a secondary-result precision failure rather
  than total event coverage loss.
- **Multi-goal presentation evidence:** The
  [Lens 90+3′ winner investigation](./design/audits/lens-winner-selection-2026-09-11.md)
  records a two-goal source replacing a focused cut after one sampled 92:44
  clock and a strong dHash overlap. A clip-level timestamp verdict does not
  establish which action opens the video. FF-081 owns the replacement-policy
  failure; exact visual scene boundaries remain unconfirmed pending media
  inspection approval. Do not infer a cross-event ownership or parser defect.
- **Adjacent-goal admission:** Mastantuono's 29′ and 30′ goals have overlapping
  allowed clock windows under the intended API-minus-one ±1 rule. First-goal
  footage with 28:xx readings was accepted into the second event, alongside
  the genuine 29:xx second-goal cut. The
  [September 11 incident](./design/audits/mastantuono-bridge-removal-2026-09-11.md)
  distinguishes that semantic ambiguity from FF-092, which then removed the
  genuine second-goal clip through a losing bridge. Clock arithmetic did not
  fail; do not globally remove buildup tolerance as an untested shortcut.
- **Cause:** Search intentionally permits team-only matches for recall. The
  video validator receives frames plus the expected minute, but not the stored
  tweet text, and it classifies football/screen/clock rather than semantic
  relevance or authenticity for the event's player and action. Independent
  per-event workflows therefore have no evidence-resolution step when the
  clock is absent. A matching clock is also only timestamp evidence: the fixed
  three-frame sample can validate a genuine wrapper while missing an inserted
  scene, and the pipeline has no edit/scene-consistency check.
- **Offline tolerance comparison (September 12 UTC):** The
  [saved-observation experiment](./design/audits/clock-tolerance-2026-09-12.md)
  reproduces all 108 recorded vision verdicts across thirteen event workflows.
  Zero tolerance rejects four Mastantuono cross-admissions between the 29′ and
  30′ goals; the other 104 outcomes stay unchanged. This incident-selected
  sample does not establish a production false-positive/negative rate. The
  existing legitimate Abdelkarim `28:56`/API-30′ regression would reject,
  multi-goal compilations with an exact-minute sample still pass, and special
  clock fallbacks remain active. No production acceptance change. Preserve
  FF-081 replacement suitability as a separate problem. The broader review
  below adds original-media evidence without enlarging this exact replay.
- **Agreed timestamp direction:** Prefer narrowing the minute window over
  requiring clocks in all three frames. The follow-up on the same sample keeps
  31/39 verified candidates under mandatory three-frame agreement, versus
  35/39 at zero tolerance, while removing only one of the four known
  cross-admissions. Agreement among usable readings remains a separate design
  question; missing clocks and ambiguous frozen timers must not automatically
  count as contradictions. The [comparison](./design/audits/clock-tolerance-2026-09-12.md#follow-up-require-agreement-across-frames)
  records the cases and experimental semantics. Production remains unchanged;
  this direction did not authorize a global zero-tolerance rollout.
- **Broader review (September 12 UTC):** A
  [fourteen-date screen and eight preselected original clips](./design/audits/clock-tolerance-broader-review-2026-09-12.md)
  show why strict timing is a tradeoff. Three goal-footage main-timer controls
  reject at zero; two non-goal sequences and a sideline-reaction cut also
  reject. Sancet retains an exact later sample despite its earlier stored
  minute. Farrington's visible `29:53` conflicts with its stored minute 25 and
  source attribution; cause remains unresolved. These are agent-read controls,
  not recovered OCR or population correctness rates. FF-093 prevents a faithful
  older accepted-candidate replay; FF-094 independently bypasses minute checks
  for some running-clock/added-label inputs. Fix that parser defect and retain
  evidence before deciding a global allowance change. No production change.
- **FF-094 prompt benchmark (September 15):** The
  [fixed-image comparison](./design/audits/clock-normalization-implementation-2026-09-15.md#fixed-image-prompt-test)
  avoids invented secondary timers on the two original allowance examples but
  both prompts invent a bare `35` on a Farrington frame with no visible clock.
  Both also classify a graphics-only vendor scorebug diagram as soccer.
  Neither is a new production incident; they show remaining transcription and
  content-gate limits. Farrington remains rejected; no additional policy change.
- **Barcelona recovery and period-label benchmark (September 17):** The
  [52-call comparison](./design/audits/period-label-recognition-2026-09-17.md)
  confirms that Jesus's wrong-fixture clip passed on accurate 77:xx timing,
  while Yamal's earlier 44:xx penalty miss was soft-kept for his 89′ goal
  through an unlabelled half-relative fallback. Neither was a dedup replacement
  or OCR-time error. Experimental role wording distinguishes several ordinal,
  superscript and P/p labels from allowances, but still reads `1re` as `ET1`.
  Require positive evidence for half-relative offsets; validate label recognition
  independently of added-time composition. The benchmark itself changed no
  runtime policy; the implementation below is a separate approved step.
- **Unsupported-offset fix (September 17):** Deployed as a2a6830; natural
  candidate validation remains open.
  `vision-evaluate-v3` removes hypothetical H2/ET1/ET2 offsets for unlabelled
  clocks. Yamal's correct 44:xx reading now rejects for his 89′ goal. Explicit
  reset clocks, continuous clocks and added-time handling remain supported;
  no experimental period prompt or schema change. The
  [decision](./decisions/2026-09-17-relative-clocks-require-visible-period.md)
  and [replay](./design/audits/period-label-recognition-2026-09-17.md#implementation-follow-up)
  record tests, evidence limits and the tradeoff for unreadable half labels.
  Jesus's wrong-fixture admission remains unresolved. Old acceptances and
  exact-byte reuse are unchanged in general. The two confirmed Barcelona
  shares were [separately revoked](./history/barcelona-clip-removal-2026-09-17.md)
  without deleting media or historical evidence. Their finished events now
  expose only the correct clips. Any future replay must respect those policy
  exclusions; the current graph refuses reselection of revoked roots.
- **Constraints:** Keep event-scoped perceptual dedup; fixture-scoped exact or
  fuzzy uniqueness would incorrectly reject a goal-plus-card sequence,
  compilation, or another genuine multi-event clip. Do not implement
  first-claim-wins ownership. Do not hard-reject on meme keywords or tweet text
  alone; ordinary football posts use jokes, edits, and unrelated references.
- **Design directions:** Evaluate search-query precision separately from
  downstream validation. Pass tweet text and event context alongside video
  frames to multimodal validation; combine explicit player/event-type mentions,
  clock evidence, tweet-time proximity, scorebug/team evidence, and visual
  action semantics. Investigate scene-change-aware time coverage so one
  verified wrapper frame cannot authenticate an unsampled edit. Keep
  `timestamp_verified` scoped to its literal meaning; a matched clock must not
  imply exact-event authenticity or dominate ranking without a separate
  semantic result. Multiple event assignments must remain valid when evidence
  supports them; ambiguous candidates need an explicit confidence/fallback
  policy rather than forced exclusive ownership. Preserve the Lens, Gordon,
  and Lee Kang-in assets as three distinct regression classes.
- **Rollout:** Broader semantic validation remains design work. The September
  17 offset fix is deployed; it performed no historical media removal or
  revalidation. This issue did not block the August 17 release.
- **Source relation:** Cross-event dedup was discussed and rejected on
  2026-07-25. The 2026-08-17 audit preserves FF-003's architectural evidence;
  the two 2026-08-19 meme samples expand its scope from no-clock attribution
  to exact-event authenticity, including a candidate with a matched clock.

### FF-004 — Lens clips evade perceptual dedup

- **Status:** `confirmed`
- **Severity:** P1
- **Observed:** 2026-08-16, Thauvin 32′ event
  `1be4d2a5-961f-4cfb-91c9-ce7558017ec0`.
- **Invariant:** Re-encodes of the same broadcast clip should consolidate
  without raising thresholds enough to merge different footage.
- **Corrected sample:** Only ranks 1 and 2 are the Thauvin goal pair. Rank 3 is
  the Antonio red-card candidate described in FF-003; it should not deduplicate
  with goal footage, and its distances must not tune this matcher. The initial
  three-way comparison conflated attribution and dedup defects.
- **Evidence:** Rank 1 is a verified 59.9-second Sport TV clip; rank 2 is an
  unverified 15.3-second Just Football clip. Both source texts identify
  Thauvin's goal and both stored assets are 1280×720. Production requires a
  30-frame window with at least 27 frames at Hamming ≤10. This pair's longest
  qualifying window is only 4 frames and the minimum per-frame threshold needed
  for 27 of 30 frames is 27. Across every possible frame pairing, only 1 of
  rank 2's 152 frames has any rank-1 frame at Hamming ≤10, so integer-offset
  timing drift is not the primary failure.
- **Category detail:** Rank 1 is verified and rank 2 unverified, so production
  intentionally did not compare them across the category boundary. The stored
  hashes show that a comparison would not have collapsed them anyway.
- **Transform checks:** Hash-only probes for contrast inversion, horizontal or
  vertical mirroring, and 180° rotation did not recover a match. The remaining
  likely class is a layout-changing crop/zoom/overlay or a color transform that
  the current grayscale-equalized full-frame dHash does not normalize. Stored
  hashes cannot distinguish those causes without representative frames.
- **Required work:** With approval to retrieve the two public source clips,
  preserve their frame-hash sequences and minimal representative frames as a
  regression corpus. Measure crop/layout and color-normalization variants before
  choosing a matcher change. Do not raise the global threshold toward 27: prior
  calibration places different footage around 23. Preserve category safety and
  treat cross-category consolidation as a separate evidence-policy decision.
- **2026-08-28 calibration:** A read-only production-v2 scan plus whole-video
  review rejected a single global-threshold increase. Two distinct-composition
  boundaries now constrain the matcher: N. Pierre's different fan-shot videos
  first pass 27/30 at Hamming 15 and 45/50 at 19; Raphinha's direct goal clip
  and tactical-analysis edit first pass at 14 and 18. The accepted policy is
  therefore **27/30 at 12 OR 45/50 at 16**, retaining two bits of separation
  from the nearer Raphinha boundary. The Raphinha aligned hashes are preserved
  as a regression fixture. This improves conservative within-category recall;
  it does not solve the original Lens crop/layout transform or the intentional
  verified/unverified boundary.
- **Remaining semantic/quality work:** Shared-footage containment is not the
  same as whole-video equivalence, and the keeper comparator cannot penalize a
  screen recording, player chrome, editorial overlay, or content crop. The
  selected thresholds avoid the reviewed Raphinha/King boundaries, but a
  future solution needs explicit coverage/presentation evidence rather than a
  broader Hamming increase. J. King's rank-2/rank-3 pair proves that current
  `IsUpgrade` would keep the longer overlay-bearing clip after a correct match.
- **2026-09-10 crop confirmation:** Olise's first Bayern–Bodo/Glimt goal has
  two verified clips whose original hashes fail both current routes. A media
  inspection measured about 10.6% top-left-anchored zoom in the short clip.
  Reproducing all 366 stored hashes exactly, then applying only that measured
  crop to the long clip, recovered 105/106 short-clip samples at Hamming 16.
  The [controlled diagnosis](./design/audits/video-olise-crop-2026-09-10.md)
  confirms spatial-normalization work is separate from overlap measurement
  and picture-quality scoring. No production matcher or threshold changed.
- **2026-09-10 automatic crop experiment:** A bounded multi-frame feature
  proposal recovered Olise and three synthetic crops without manual alignment;
  five existing pairs remained matched and sixteen non-overlapping controls
  remained unmatched in both input orders. A four-second shared excerpt plus
  six unrelated seconds also matched, proving this cannot safely feed current
  automatic replacement without the FF-081 coverage/substitution boundary.
  The [experiment](./design/audits/video-crop-experiment-2026-09-10.md) records
  the derived regression fixture, measured cost, fine alignment asymmetry,
  exact stored-prefix reproduction with explicit decoded-tail handling, and
  the approved read-only historical follow-up: Raphinha 37′ remains separate
  in both input orders; Raphinha 14′ and Pierre originals return 410 after
  reclamation and remain untested for crop-aware matching. Matching ran
  offline; no production selection or retention behavior changed.
- **Current direction:** Park crop implementation while FF-081 graph and
  overlap-policy discussion resumes. The experiment's
  [production-integration sketch](./design/audits/video-crop-experiment-2026-09-10.md#parked-production-integration-sketch)
  retains the proposed activity placement, resource and evidence boundaries,
  observation-only rollout option, and local-media reproducibility limits.
- **Rollout:** Calibration work only; the safe current failure mode is an extra
  clip, so this did not block the 2026-08-17 release.
- **Source relation:** New live calibration finding; no prior audit contained
  this sample or failure measurement.

### FF-005 — high-resolution dense hash extraction times out

- **Status:** `validating`
- **Severity:** P2
- **Observed:** Same Huijsen candidates as FF-002.
- **Invariant:** A clip that passes download and metadata gates should either
  hash within its bounded budget or receive a deterministic terminal reason
  without repeating an operation that cannot succeed.
- **Evidence:** The same 3808×2146, 44.6-second file timed out in dense frame
  extraction three times for each of two candidate children. The final attempt
  logged `extract_dense elapsed_ms=100045` and `signal: killed`, exactly the
  adapter's 100-second dense deadline. The adapter starts that elapsed timer
  after acquiring its semaphore, so this sample did not spend the measured
  interval waiting for admission.
- **Cause:** Dense extraction emits roughly 446 full-resolution lossless PNGs.
  For every 8.2-megapixel frame, Go then decodes PNG and performs full-frame
  grayscale conversion, histogram equalization, and area reduction before
  retaining only a 64-bit dHash. That work is resolution-dependent even though
  the dedup signal is 9×8. FF-021 host oversubscription aggravates it, and
  FF-022 repeats it for byte-identical candidates.
- **Implemented:** ffmpeg now samples, converts to grayscale, and area-reduces
  each hashing frame to 640 pixels wide before lossless PNG serialization. Go
  still performs histogram equalization and the final 9×8 area reduction, so
  the dHash definition remains grayscale → equalize → 9×8 → adjacent
  differences. `hash_version` persists the algorithm, preprocessing, and sample
  interval; only identical versions compare. Existing and rolling-old-binary
  rows become `dhash-v1-unversioned`. New 0.1-second sequences use
  `dhash-v2-gray640-equalized-area9x8@0.1s`. A sequence shorter than the
  configured 30-frame match window returns terminal
  `insufficient_hash_frames`; byte-identical waiters share that verdict instead
  of repeating deterministic work.
- **Bounded benchmark:** On a synthetic five-second 3808×2146 source at 10 fps
  under four CPUs and 2 GiB, the old ffmpeg stage emitted 40,075 KiB in 1.549
  seconds with 1,259,812 KiB max RSS. The bounded stage emitted 779 KiB in
  0.457 seconds with 139,128 KiB max RSS: 51× less pipe data, 3.4× lower wall
  time, and 9× lower ffmpeg RSS. This isolates preprocessing; the Huijsen source
  remains the required production proof.
- **Rollout:** Migration and release `201cdf1` completed successfully at
  03:11 UTC on 2026-08-18. The new worker/API processes accepted the schema;
  both workers, the API, and Twitter exposed the exact release identity. A 4K
  source or equivalent natural candidate still owes the production latency
  proof. Thresholds and category scoping are unchanged. Re-hash the FF-004
  pair under v2 before considering any matcher change.
- **Source relation:** The 2026-08-13 audit identified heartbeat coverage and
  shared-semaphore contention. It did not demonstrate this post-heartbeat 4K
  failure or invalidate the full-resolution hashing cost assumption.

## Confirmed and mitigated backlog

| ID | Severity | Status | Summary | Completion condition |
|---|---|---|---|---|
| FF-008 | P2 | `confirmed` | Worker `/scratch` has no orphan sweep after process/OOM failure. | Bounded startup or scheduled sweep with active-path exclusions and tests. |
| FF-009 | P2 | `confirmed` | Temporal schedules are create-only, so changed cron, overlap, or workflow arguments do not reconcile on redeploy. FF-079 removed history policy from serialized ingest args. | Describe→Update reconciliation tested and documented without overwriting intentional operator state. |
| FF-010 | P2 | `confirmed` | Completed fixtures are not revisited for late assist backfill. | Bounded completed-fixture refresh policy with vendor-call budget and tests. |
| FF-011 | P2 | `implemented` | New placement histories use `(event_id, tweet_url)` candidate attribution as the vote key, so an activity retry observes the prior credit instead of incrementing popularity again. | Apply the FF-066 migration, release worker/API together, and verify a natural duplicate increments once through an induced or observed retry. |
| FF-013 | P2 | `implemented` | An explicit migration binary now owns one advisory-locked transaction, immutable checksums, target hashes, a required-object manifest, and durable ledger. Worker/API perform read-only verification; dev Compose gates on migration and production retains a separately approved `make migrate-prod` action. | Release by running the migration action before the application deploy; verify the ledger and clean worker/API startup. |
| FF-024 | P2 | `confirmed` | The Garage `staging/` prefix has no bounded orphan sweep after abnormal termination. | Protect active keys and delete only proven age-bounded orphans. |
| FF-035 | P2 | `implemented` | Each binary now parses only its owned typed sections and rejects semantic or cross-field violations before external work. A derived contract test keeps Go tags, `.env.example`, Compose overrides, environment scope, and cookie mounts aligned; dead config keys were removed. | Roll out the committed release and verify clean startup for worker, API, Twitter, and one VNC config parse. |
| FF-036 | P2 | `implemented` | FF-079 bounds snapshots/search to configured completed UTC kickoff dates while keeping targeted SQL history. Fixture assembly uses request-wide event, discovery, and clip batches instead of N+1 reads. | Release worker/API with the FF-079 migration, then verify the public cutoff and query latency against retained production history. |
| FF-037 | P2 | `mitigated` | LLM, Temporal, and ffmpeg admission are process-local and share work lanes. FF-087 retains durable failure causes. The [September 18 trial](./design/audits/gemma-12b-restored-validation-2026-09-18.md#four-client-repeat-and-public-gateway-latency) records one deadline in eight four-client calls. The [Control handoff](./design/audits/control-ocr-admission-handoff-2026-09-18.md) confirms a full-request cold permit and non-FIFO wake/retry admission in source. | Control owns fair/bounded admission and separate permit-policy measurements; no shared code/settings were changed here, and application deadlines remain unchanged. |
| FF-038 | P2 | `mitigated` | Firefox capacity, leases, Docker access, and the shared X account/IP search budget are not one atomic controller boundary. Natural FF-061 validation measured an internal timeline bucket with limit 50 and a roughly 15-minute reset window. | HTTP fleet controller with atomic browser and measured search admission, scoped labels, reaping, and no worker socket. |
| FF-039 | P2 | `confirmed` | API/worker/Twitter lifecycle, readiness, metrics identity, and error classification diverge. | Shared lifecycle contract, real readiness, correct error classes, standard identity labels. |
| FF-040 | P2 | `implemented` | Generic fixture upserts let delayed ingestion or poll responses overwrite newer provider state, active/staging polling omitted mutable display metadata, and competing activators lacked one explicit write contract. Fixture storage now separates ingest, active refresh, staging refresh, and audited lifecycle transitions; every provider write is state-guarded and monotonic on a pre-request `last_polled_at` observation version. | Release the worker, then verify a natural team/league/kickoff correction emits `fixture.update` while a delayed response leaves the newer snapshot and lifecycle untouched. No schema migration is required. |
| FF-042 | P2 | `implemented` | Lint/tool versions, formatting, and module state were not reproducible. | Go 1.25.11, golangci-lint 2.12.2, and Air 1.65.3 are pinned; format, tidy, vet, lint, short, full, and race gates pass. |
| FF-043 | P2 | `implemented` | The public API now starts from Postgres and S3 only; NATS remains worker-owned and the BFF subscribes directly. The API profile ignores shared NATS env and Compose drops its API-specific override, while `luv-*` remains for real BFF HTTP calls. | Roll out the committed release and verify API startup plus REST health while the NATS broker is unavailable. |
| FF-044 | P3 | `confirmed` | Recovery repeats start/describe work every 30 seconds for healthy discovery workflows. | Durable next-check lease or scheduled supervisor with bounded checks. |
| FF-045 | P3 | `implemented` | Zero-caller packages, Temporal signaling, telemetry vocabulary, and stale comments are removed. `cmd/worker` is thin; worker composition lives in `internal/app/worker`; shared discovery payloads live in `internal/contract/discovery`; event, activity, Twitter-search, Postgres, and large test files are split by responsibility without changing package or Temporal identities. | Fast and full Docker gates passed; deployed and release-identity verified in `e2e181a`. |
| FF-046 | P2 | `confirmed` | Ancillary persistence blocks the serialized EventWorkflow selector consumer. | Serialize only dedup state; model durable effects with explicit futures/idempotency. |
| FF-047 | P3 | `confirmed` | Empty tracked-team state still burns fixture lookahead calls whose results are discarded. | Short-circuit before vendor fixture calls and emit degraded-state telemetry. |
| FF-048 | P2 | `implemented` | The FF-066 migration adds `(event_id, asset_id)` uniqueness and atomic placement uses conflict-safe share insertion inside the event transaction. The old check-then-insert path remains only for replay. | Apply the migration, release the compatible worker/API, and verify the unique index plus one-share retry invariant in production. |
| FF-049 | P3 | `implemented` | The orchestration ledger, Python functional reference, and historical video-dedup proposal are split into routed topic sets whose leaves stay within the shared size standard. The EventWorkflow ledger now also makes the dedup-keeper versus public-ranking boundary explicit, resolving `AUD-0813-P3-4`. | Link checks passed and the normalization shipped in `e2e181a`; no separate runtime rollout applies. |
| FF-050 | P2 | `investigate` | Live Elche timing shows 23.6 seconds from valid-candidate observation to publication, dominated by 12.6-second hashing and 9.7-second vision; durable effects add milliseconds. | Measure the deployed bounded-hash latency before considering pipeline concurrency. |
| FF-052 | P1 | `confirmed` | Vision accepted a phone filming a display as a clean Elche broadcast with `screen=false` on all three sampled frames. | Preserve the clip as a regression sample, calibrate the prompt/model against varied display recordings, and prove rejection without increasing clean-broadcast false positives. |
| FF-053 | P1 | `validating` | The 1.75 minimum aspect gate discarded four 1.739 Elche candidates before download even though at least three contained legitimate goal footage; the minimum is now 1.73 and deployed in `201cdf1`. | Prove a natural 1.73–1.749 candidate reaches download while the known ≤1.72 letterbox band remains rejected. |
| FF-054 | P3 | `confirmed` | Zero-caller webhook tables and the outbox cursor remain in the flat schema and durable databases. Removing them during FF-045 would create a second schema-hash migration boundary while FF-041 is still converging. | After durable environments converge on FF-041, drop the three tables through one explicit in-place migration, refresh stale schema comments, update `schema.sql` and its contract test, then flatten the migration file. |
| FF-055 | P1 | `validating` | API-Football winner flags describe the live leader; nil-guarded updates retained an earlier leader when a match returned to a tie, so completed draws could expose the wrong winner. Score-derived state is deployed and the ten stale draws are repaired. | Verify a natural lead-to-tie update clears both winners through the production API and frontend. |
| FF-056 | P1 | `validating` | The Go vision port computed `elapsed + extra - 1` but then clamped normal-time results back to `elapsed`, shifting the intended ±1 clock window one minute late. Abdelkarim's API-30' goal therefore rejected genuine clips whose sampled clock read 28'. The unclamped normalization is deployed in `136e2d2`. | Verify a natural API-minus-two sampled buildup frame enters the verified pool without admitting an outside-tolerance API-minus-three frame. |
| FF-057 | P1 | `validating` | Period-aware reset clocks and exact `45:xx 2H` / `15:xx ET2` boundary alternatives are deployed. The corrected historical replay completed all 104 Barcelona–Al Ahly clock rejects across four events, normalized the 31 malformed audit envelopes from the interrupted first run, closed all four checklists, and left zero pending rows. | Verify the next natural reset-clock goal; the deterministic repair and its production exercise are complete. |
| FF-059 | P1 | `implemented` | VNC now uses a separate raw Firefox ESR image and read-only profile-capture service; Playwright remains headless and search-only. Invalid or expired profiles cannot overwrite the shared backup. The immutable production VNC image built successfully in release `e2143ac`, but the optional service was not running and was not recreated. | Prove raw login → atomic capture → static `/auth/verify` → fresh fleet-instance reload in dev, then repeat production recovery only on a real authorized expiry. |
| FF-062 | P1 | `validating` | A real goal that returned after reaching a removed tombstone was mapped back to that terminal row and skipped while its identity stayed exact. Leipzig fixture `1550681` initially retained five active goals against API-Football's coherent 0–6 result. Before release `e2143ac`, a provider clock correction from 45+2 to 45+1 made the return non-exact, so old code allocated generation 2 and completed the fixture. | Prove one natural exact-identity post-removal reappearance receives a new UUID and completes its own debounce/downstream lifecycle under `e2143ac`. |
| FF-063 | P1 | `validating` | A played terminal fixture whose provider event inventory remains permanently inconsistent had no bounded exit from active polling. The additive terminal observation field, one-hour grace, settled event/downstream gates, completion audit evidence, and stable recency shipped in release `5c105af`. | Verify one coherent and one incomplete natural terminal fixture. Do not remove the rollback-compatible `completion_counter` column until FF-013. |
| FF-064 | P3 | `implemented` | Production uses Control's canonical `control-joi.luv` identity with `gemma-4-12b` pinned. Found Footy release `e4ae2d7` passed its exact three-image request against Control contract-v3 digest `0fc304bc…`; the typed catalog, constrained response, and strict rejection checks all matched the application contract. | Control retains `joi.luv` as a rollback route until observed legacy use reaches zero; no Found Footy work remains. |
| FF-065 | P2 | `implemented` | Exact-byte followers became terminal `duplicate` while their representative still awaited vision, so a later content rejection left duplicate rows without an asset winner. New histories retain followers until the representative terminates and share its rejection/failure unless an asset actually wins. | Release the worker change and verify a natural rejected exact-byte cluster contains no duplicate outcome, while a promoted cluster retains one validation path and its full popularity. |
| FF-066 | P2 | `implemented` | Popularity-only duplicate placements changed a public ranking input without rank repair or an event invalidation; ten shares across five production events were stale. Accepted clusters now commit attribution, retry-safe popularity, share identity, supersession, and candidate outcome in one transaction; the API derives rank on every read and every successful placement invalidates consumers. | Apply `20260828_01_add_atomic_clip_placement.sql`, release worker/API together, verify schema identity, then prove a natural duplicate changes popularity/order once and emits `event.update`. Remove stored rank only after old Temporal histories age out. |
| FF-067 | P1 | `implemented` | VAR removal and accepted-clip placement raced through independent operations. The shared event-row lock now makes removal authoritative: a late placement terminalizes uncredited candidates as `rejected/event_removed`, creates no public rows, reclaims destination plus staging bytes, and emits no invalidation. | Release the worker change, then verify a natural VAR cancellation leaves no post-removal active share or Garage object. |
| FF-068 | P2 | `implemented` | `DestroyEvent` revokes shares, attempts every unreclaimed key, stamps each successful delete, and aggregates failures. Temporal retries only unstamped assets, and later FF-079 ingests retain the same durable worklist after exhaustion. | Release worker/schema together and induce or observe one partial delete failure followed by a successful retry. |
| FF-069 | P2 | `implemented` | Downstream completion previously treated zero updated rows as success. The event repository now locks and classifies the exact checklist identity as `completed_now`, `already_completed`, or typed not-found; only the first two succeed. | Release the worker change and verify a natural completion reports its stored outcome; no schema, API, or frontend change is required. |
| FF-070 | P2 | `implemented` | Typed activation, completion, detection, stability, and removal records now commit inside the owning Postgres state transaction. The standalone Composer and ignored-error call sites are gone; audit failure rolls state back for activity retry. | Release the worker and verify one natural event produces detected/stable rows while an idempotent monitor retry does not duplicate either transition. |
| FF-071 | P2 | `implemented` | Composite foreign keys now enforce event/fixture identity across assets, shares, candidates, credits, and supersession. Named checks enforce complete removal state, media/hash shape, non-negative candidate measurements, and positive popularity; domain validation mirrors local value/state rules. The ordered migration preflights historical rows and refuses ambiguous repair. | Run the FF-071 migration before the application rollout; verify its ledger/stamp and one natural placement under the positive-popularity contract. |
| FF-072 | P2 | `confirmed` | A new accepted candidate is copied from Garage `staging/` to its deterministic final `assets/` key before the placement transaction. An exhausted or ambiguous database failure can therefore leave final bytes without a `video_assets` owner row; FF-024 covers only `staging/`. | Make final-object reconciliation explicit: either prove retry ownership before copy or sweep only age-bounded final keys that have no matching durable asset, without deleting an in-flight placement. |
| FF-073 | P2 | `validating` | Browser ownership now follows debounce/checklists; sweeps pin inspected Docker IDs, preserve concurrent-not-found success, and join removal failures. Versioned staging cleanup has bounded retries and survives vendor-poll failure. | Deployed as `e344cf6` on September 10. Full and targeted race gates passed; verify normal browser release and a natural eligible-orphan sweep. No schema change or old-volume deletion. |
| FF-074 | P3 | `confirmed` | The post-release audit must include durable-data minimization, not only code paths: unused tables/columns/indexes, duplicated or derivable fields, compatibility residue, retention gaps, and aggregates that should be combined may still remain after the rebuild. | Run a code-first schema ownership audit plus read-only production cardinality/null/age/index evidence. Turn each accepted removal or combination into a bounded migration issue; do not mutate production during the audit. |

### FF-062 — removed event reappearance was swallowed by its tombstone

- **Observed:** In production fixture `1550681`, Baku's goal appeared, was
  absent long enough for its first generation to reach
  `removed_reason='var'`, and then returned in API-Football's score-coherent
  six-goal inventory. The fixture showed 0–6 and three coherent terminal
  provider votes, but Postgres held only five surviving goals. The independent
  durable completion gate therefore kept the fixture active.
- **Cause:** FF-027 correctly retained removed sequences to prevent key reuse,
  but it also matched exact returned evidence to the terminal tombstone.
  Reconcile skipped that key. Temporal durability was not the failure: no new
  event UUID or EventWorkflow was created for Temporal to run.
- **Implemented:** Provider evidence now matches only active rows. Removed rows
  still contribute to the historical maximum, so a reappearance allocates the
  next sequence and a new UUID. It enters the ordinary count-1→3 debounce and
  launches a fresh downstream workflow. The old row, removal audit, revoked
  shares, deleted objects, and Temporal history remain immutable.
- **Regression:** A focused monitor test reproduces the Baku lifecycle and
  proves the new generation triggers after three observations. The scenario
  corpus runs the same appeared→removed→reappeared trace through real activity
  code and Postgres, retaining both generations with distinct natural keys.
- **Decision:** [Removed event reappearance starts a new generation](./decisions/2026-08-24-removed-event-reappearance-starts-new-generation.md).
- **Rollout:** Release `e2143ac` deployed successfully on 2026-08-24 at
  08:30 UTC. Both workers, the API, and static Twitter verified the exact
  immutable release identity. No schema or object-storage mutation was needed.
- **Pre-release recovery:** Production validation found that fixture `1550681`
  had already completed at 04:20 UTC. API-Football changed Baku's returned clock
  from the removed generation's 45+2 to 45+1; FF-027's old matcher therefore
  treated it as non-exact, allocated `_goal_2`, ran its complete discovery
  workflow, and completed the fixture. This proves a removed event can return,
  but it does not naturally exercise FF-062's corrected exact-match branch.
- **Remaining proof:** A natural exact-identity reappearance under `e2143ac`.
  Existing completed or provider-pruned fixtures need an explicit repair path;
  this change does not synthesize missing provider evidence.

### FF-063 — terminal fixture can remain active on a permanently incomplete inventory

- **Observed:** The 2026-08-24 post-release report found Zaragoza–Athletic
  fixture `1607295` still `active` with API status `FT`, score 3–1,
  `completion_counter=0`, zero stored events, and a current `last_polled_at`.
  Kickoff was 2026-08-21, so ordinary polling had not repaired it after three
  days.
- **Correct behavior retained:** FF-014's score-backed absence guard must not
  classify a stored goal as VAR while the score still requires it. The system
  must never fabricate four unknown goals to force score parity.
- **Recovery gap:** The fail-closed state has no age-bounded exit. A provider
  that never returns a coherent event array leaves the fixture active
  indefinitely even though continued 30-second polling cannot create missing
  upstream evidence.
- **Provider boundary:** On 2026-08-24, the exact production
  `/fixtures?ids=1607295` request returned one valid `FT` fixture, score 3–1,
  and `events=[]`. The dedicated `/fixtures/events?fixture=1607295` endpoint
  independently returned zero events. The adapter and parser did not discard
  the inventory; API-Football does not provide it for this match.
- **Implemented contract:** `terminal_observed_at` starts on the first
  successful terminal active poll, survives later terminal responses, and
  clears on a successful non-terminal response. The typed one-hour grace plus
  named-event debounce and downstream checklist gates own completion. Provider
  parity, durable parity, and `PEN` decision state are audit evidence; score
  still protects goal removal and incomplete-array identity. Historical
  terminal ingests keep direct completion, public recency stays anchored to the
  first terminal observation, and Vedanta Systems retains finished
  classification/order across process rebucketing. See the
  [decision](./decisions/2026-08-25-terminal-observation-grace-bounds-completion.md)
  and [rollout proposal](./design/proposals/terminal-observation-grace.md).
- **Rollout:** The additive migration committed successfully on 2026-08-25,
  then release `5c105af` recreated and verified both workers, the API, and
  Twitter at 13:03 UTC. Vedanta Systems requires no runtime release for this
  producer change; its documentation and ordering regression remain a
  consumer-repository handoff. Natural coherent and incomplete terminal
  fixtures are the remaining validation evidence.
  The first post-release terminal poll for fixture `1607295` set
  `terminal_observed_at=2026-08-25 13:04:00 UTC`; subsequent successful polls
  retained it. Zero events and zero downstream workflows mean neither
  settlement gate blocks completion. Its first eligible completion poll is at
  or after 14:04 UTC. This naturally exercises the incomplete-inventory grace
  path but still owes the resulting completion observation.

### FF-065 — exact-byte followers could name a nonexistent winner

- **Observed:** The 2026-08-25 production audit found eight byte-identical
  Awoniyi candidates stored as `duplicate` even though their representative
  failed the wrong-clock vision gate and no clip promoted for the event. Across
  production since the Go cutover, duplicate outcomes appeared on 303 events;
  that broad count is normal dedup activity. Only six events had duplicate rows
  without any surviving asset, totaling 22 ambiguous rows.
- **Impact boundary:** None of those six events had a post-download hash,
  vision, or promotion infrastructure failure. Their representatives received
  deterministic content rejections. No unique clip loss is demonstrated, and
  the exact-byte collapse itself was correct. The defect was durable audit
  semantics: `duplicate` promises a winner that did not exist.
- **Cause:** FF-022 retained one representative per MD5 for hashing and vision,
  but hash-successful waiters and later matches against a vision-pending clip
  became terminal `duplicate` immediately. Their popularity moved to the
  representative before its terminal result was known.
- **Implemented:** New histories still delete redundant staging objects and
  perform one hash, one vision call, and one promotion attempt unit per exact
  cluster. The representative now retains follower URLs in workflow memory.
  A successful promotion records the representative as `promoted` and followers
  as `duplicate` with `winner_asset_id`. Collapse onto an existing asset records
  the same winner evidence immediately. Content rejection records every member
  `rejected` with the shared reason/evidence; exhausted vision or promotion
  records every member `failed` with the shared bounded reason. Popularity still
  includes every sighting.
- **Compatibility and proof:** Change ID `ff-065-exact-follower-outcome`,
  version 1, keeps in-flight histories on their former command sequence.
  Workflow tests cover promotion after a late pending match, shared content
  rejection, one bounded vision retry unit, one bounded promotion retry unit,
  and the pre-version path. No schema, API, frontend, or historical repair is
  required; old rows do not retain enough linkage for a deterministic rewrite.
  See the [decision](./decisions/2026-08-26-exact-followers-inherit-representative-outcome.md).

### FF-066 — ranking inputs changed outside the public placement contract

- **Observed:** A production read audit found ten misplaced shares across five
  events. Their stored ranks no longer matched the current verified,
  popularity, size, age, and share-ID order. Thauvin retained popularity order
  22, 2, 5 instead of 22, 5, 2.
- **Cause:** Promotion and supersession rewrote stored ranks and emitted
  `event.video`, but an exact or perceptual duplicate used the independent
  `BumpAssetPopularity` activity. That path changed popularity without rank
  rebalance or publication. Its raw increment was also unsafe under Temporal
  activity retry (FF-011), while share minting remained check-then-insert
  without a database event/asset identity (FF-048).
- **Implemented:** New histories submit one `CommitClipPlacement` activity per
  accepted candidate cluster. A Postgres event lock and transaction own
  candidate terminal state plus `credited_asset_id`, newly credited popularity,
  conflict-safe asset/share creation, and optional loser supersession. Candidate
  identity makes retry a no-op for vote count. Every success emits
  `event.update` after the S3 cleanup tail.
- **Derived view:** `ListLiveForEvent` assigns `ROW_NUMBER()` from current
  ranking evidence. The old `rank` column remains only for histories selected
  by Temporal's default version, so existing stale values stop affecting the
  API immediately without a destructive data rewrite.
- **Compatibility and proof:** Change ID `ff-066-atomic-clip-placement`, version
  1, preserves old command histories. Integration tests retry popularity and
  promotion/supersession placements, require one candidate credit per source,
  one share per event/asset, a single popularity merge, and fresh read-derived
  order. Workflow coverage proves an exact duplicate uses only the atomic
  activity and publishes once. See the [decision](./decisions/2026-08-28-accepted-candidates-commit-as-one-placement.md).

### FF-067 — removed event can accept a late clip placement

- **Race:** `RegisterEventAbsence` can commit `events.removed=true` while an
  already-started `CommitClipPlacement` activity continues. The monitor asks
  Temporal to cancel the EventWorkflow before `DestroyEvent`, but cancellation
  is asynchronous and cannot revoke an activity that has already crossed a
  durable side-effect boundary.
- **Missing gate:** Atomic placement locks the event row to serialize candidate
  votes and ranking mutations, but it currently checks only `(id, fixture_id)`.
  It can therefore create an asset/share after removal. If `DestroyEvent`
  already listed the event's objects, the late share and object survive the
  teardown entirely.
- **Required invariant:** Removal and placement must serialize on the same
  event row. If placement commits first, removal waits and its teardown removes
  the committed share. If removal commits first, placement must terminalize
  the uncommitted candidates as `event_removed`, publish nothing, and reclaim
  staging plus any final object copied before the transactional gate.
- **Boundary:** Temporal cancellation remains useful load shedding. It is not a
  correctness lock. The database owns whether public placement is still legal.
- **Implemented:** `CommitClipPlacement` now reads `events.removed` under its
  existing `FOR UPDATE` lock before any asset, share, popularity, or
  supersession write. A removed event preserves attribution from a placement
  that already committed, but terminalizes every uncredited cluster member as
  `rejected/event_removed`. The activity deletes both the deterministic final
  key and staging key before returning `EventRemoved`; the workflow treats that
  result as terminal but neither mutates its keeper set nor emits a
  placement-caused `event.update`.
  No schema, API, or frontend change is required.
- **Proof:** A real-Postgres concurrency test holds the removal update open and
  proves placement blocks until its commit, then observes removal with zero
  assets/shares and one rejected candidate. The inverse-order test commits a
  placement first, removes the event, preserves its audit attribution, and
  leaves no live share after teardown. Activity and workflow tests prove both
  object keys are reclaimed and publication is suppressed.

### FF-068 — event teardown can abandon known Garage objects

- **Verified path:** `DestroyEvent` revokes all shares, lists the event's asset
  keys, logs each delete error, and still returns success. Retention selects
  reclaimable events through their live shares; after revocation, the failed
  keys are no longer selected for another teardown attempt.
- **Required invariant:** A known delete failure must keep the activity
  retryable without restoring public serving. FF-024 remains the broader
  age-bounded reconciliation problem for keys whose owning activity died
  before a durable asset/share record existed.
- **Implemented:** Share revocation still commits first. The activity then
  attempts every event object, aggregates all failures with their bounded keys,
  and returns an error after the loop. Temporal retries the idempotent activity;
  already-removed shares and already-deleted objects are harmless. A unit test
  proves one attempt reaches every key, returns failure, retains removed shares,
  and succeeds when the full key set is retried. FF-024 still owns exhausted
  retries and process-death orphans; FF-068 no longer falsely acknowledges a
  known failed delete.

### FF-069 — missing downstream checklist row is accepted as complete

- **Verified path:** The completion store uses an `UPDATE` through `Exec` but
  does not inspect `RowsAffected`. `Exec` does not return `pgx.ErrNoRows`, so a
  nonexistent `(event_id, workflow_type, workflow_id)` row returns nil and the
  EventWorkflow reports completion.
- **Required invariant:** Retry of the same completed checklist identity is a
  success. Absence or identity mismatch is a durable orchestration error, not
  an idempotent completion.
- **Implemented:** A narrow domain completion port now owns the transition.
  `pg.EventRepo` locks the exact `(event_id, workflow_type, workflow_id)` row,
  returns its stored result when already terminal, updates it when pending, and
  returns typed `ErrDownstreamWorkflowNotFound` when absent. The activity
  exposes `completed_now` versus `already_completed` plus stored outcome/time;
  it no longer performs raw SQL or interprets `Exec` behavior. Real-Postgres
  coverage proves first completion, retry with a conflicting requested outcome
  preserving the authoritative stored value, and missing-identity failure.

### FF-070 — durable transition audit is best-effort

- **Verified path:** Monitor emission mutates fixture/event state and inserts
  `event_log` in separate repository calls. Insert errors are ignored. This
  allows the state transition to survive while its promised durable audit row
  is lost permanently.
- **Implemented:** `internal/contract/auditlog` owns the five current kinds and
  typed payloads. Monitor builds a record before mutation; `FixtureRepo` and
  `EventRepo` commit it in the same transaction as activation, completion,
  detection, the first stable crossing, or debounce-zero removal. A failed
  insert rolls back the state mutation for Temporal retry. Duplicate workflow
  votes do not create another row.
- **Simplification:** The standalone Composer, its nil-safe ignored-error
  surface, the unused `event.rank_recalculated` audit kind, and composer-only
  metrics/vocabulary were removed. Live NATS invalidation remains the separate
  `infra/event.NatsPublisher` path.
- **Proof:** Real-Postgres coverage forces an `event_log` constraint failure
  and observes the fixture transition roll back. A second test drives
  detected→stable→removed, retries the transition votes, and requires exactly
  one row of each kind.

### FF-071 — relational identity is only partly schema-enforced

- **Verified path:** Independent foreign keys allow an asset's event and
  fixture to disagree, a share's event to disagree with its asset, and a
  candidate's event/fixture/credited asset to cross identities while every
  referenced row still exists. Some removed-state, media-shape, and popularity
  bounds also rely only on application code.
- **Ordering:** Land this after FF-013. These constraints require an ordered,
  repairable migration and preflight checks over existing rows; they should not
  be another manual schema-hash boundary.
- **Implemented:** Correlated foreign keys now prove asset→event/fixture,
  share→asset/event, candidate→event/fixture, candidate→credited
  asset/event/fixture, and supersession→successor/event/fixture identity.
  Named checks require complete removal reason/timestamp pairs, structurally
  valid stored media/hash data, non-negative candidate measurements, positive
  popularity, and no self-supersession. New placements seed the first vote at
  asset insertion and add only the remaining credited delta, so no statement
  creates a temporarily invalid zero-popularity row.
- **Migration behavior:** Existing inconsistent rows abort the whole ordered
  migration with a bounded preflight class/count. The migration does not guess
  a fixture, successor, credited asset, or removal timestamp. Real-Postgres
  tests prove repair of a partial prior shape, fail-closed preflight rollback,
  and every correlated/value boundary.

### FF-072 — final Garage bytes can outlive a failed placement transaction

- **Verified path:** `CommitClipPlacement` checks for the deterministic asset,
  copies `staging/` to the final `assets/` key when absent, and only then calls
  the Postgres placement transaction. A database error returns without deleting
  that final key because the activity cannot know whether the transaction
  committed. A retry can adopt a durable asset, but exhausted retries or an
  ambiguous failure before the row exists leave an unowned final object.
- **Boundary:** FF-024 is necessary but not sufficient: it names only the
  `staging/` namespace. VAR/removal cleanup handles a known removed-event
  result, not an unknown placement result.
- **Required invariant:** Every final object must have a durable asset owner or
  remain inside a bounded in-flight grace window. Reconciliation must derive
  the deterministic asset identity and exclude active/retryable placement work;
  an eager delete on database error would risk deleting bytes for a transaction
  that actually committed.

### FF-073 — Firefox reaper acknowledges failed releases

- **Pre-fix path:** `ReapOrphans` continued after each `Release` failure and
  returned only the successful names with a nil error. The Temporal activity
  therefore recorded success and did not retry the failed set. A later
  15-minute sweep was the only recovery path.
- **Pre-fix lease ambiguity:** `ListLiveFleetEventIDs` kept every non-removed event
  whose fixture remained active, even after its EventWorkflow should have
  released the browser. A failed happy-path release could therefore stay outside
  the orphan set until fixture completion. The pending-downstream branch is
  still load-bearing for late-match discovery and must remain.
- **Required invariant:** The keep set must describe browser lease ownership,
  not merely event liveness. Reaping must attempt all eligible containers and
  return aggregated failures. Concurrent/double release must treat Docker
  remove-not-found as success after ownership has already been established.
- **Implementation (2026-09-09; deployed 2026-09-10 as `e344cf6`):** The existing rows now project
  warmup ownership across the debounce/spawn handoff and keep every pending
  downstream. Completed discovery no longer inherits fixture-wide ownership.
  The reaper targets the listed immutable Docker ID, rechecks its scope, and
  joins failures after independent attempts. Container-not-found is success;
  missing ownership evidence fails closed. No new lease table or schema.
- **Additional reproductions:** A same-name replacement was deleted using the
  old container's age; staging skipped cleanup after vendor failure and allowed
  only one attempt. New histories use up to three attempts inside a 3min total
  deadline, independent of vendor-poll success. The version marker preserves
  old command paths. See the [decision](./decisions/2026-09-09-firefox-cleanup-follows-discovery-ownership.md).
- **Verification:** New adapter, real-Postgres, and workflow reproductions failed
  before the fix and passed after it. Race checks passed for the fleet adapter,
  fleet activities, workflows, and targeted PG ownership cases. `make check`
  passed, including full integration/scenario tests; changed-document file links
  and whitespace checks also passed.
- **Rollout:** Both production workers verified `e344cf6` with their existing
  schedules and successful post-release polls. Natural eligible-orphan removal
  and failure retry remain unobserved. See the
  [release evidence](./history/search-window-and-cleanup-rollout-2026-09-10.md).
- **Boundary:** Pending checklists are still conservative ownership, not proof
  of Temporal liveness. No data repair or detached-volume cleanup was performed.

### FF-074 — post-release durable-data minimization audit

- **Scope:** Trace every table, column, constraint, and index from schema to
  current readers/writers. Classify durable values as authoritative,
  compatibility-only, derived cache, audit evidence, or unowned. Measure
  production cardinality, null rate, age, and index use through read-only
  queries where that evidence changes the decision.
- **Known candidates, not pre-decided deletions:** FF-054's webhook/outbox
  residue, `fixtures.completion_counter`, deprecated
  `fixtures.last_activity_at`, stored compatibility rank, legacy event state,
  redundant identity indexes accepted by FF-071, and candidate evidence whose
  retention may exceed its operational value.
- **Output:** Keep the audit as evidence. Give each accepted cleanup a stable
  issue, migration order, rollback/compatibility boundary, and retention rule.
  Do not combine unrelated destructive changes into one opaque migration and
  do not mutate production during discovery.

### FF-059 — VNC recovery uses the login path X already rejected

- **Evidence:** The locked
  [2026-07-22 decision](./decisions/archive-through-2026-08-16.md#2026-07-22--playwright-login-validation-twitter-blocks-playwright-login-raw-firefox-subprocess-fallback-confirmed-required)
  records X rejecting the username step in Playwright-instrumented Firefox and
  requires raw Firefox for login. Compose, the Twitter Dockerfile, entrypoint,
  and `cmd/twitter` instead ran the same Playwright browser with
  `headless=false` in VNC mode.
- **Prior impact:** Existing cookies could scrape and be maintained, but a full
  expiry could still require an out-of-band cookie import. The documented VNC
  procedure was not an evidence-backed recovery contract.
- **Implemented:** The search image is now headless Playwright only. VNC builds
  from `docker/twitter-auth/Dockerfile`, runs raw Debian Firefox ESR, and uses a
  two-second read-only SQLite capture loop. Firefox holds an exclusive database
  lock while open, so the operator closes it after login; the lock is an
  expected waiting state and capture follows the graceful close. The loop
  requires a non-expired `auth_token`, filters expired cookies, preserves the
  full cookie shape, and publishes through the existing strict-domain atomic
  writer. `/health` and `/status` expose capture evidence and build identity
  without cookie values. Invalid or unreadable profiles leave the prior backup
  untouched.
- **Local proof:** The raw image builds at 358 MB versus 1.03 GB for the
  existing Playwright search image. A disposable network-isolated container
  with no mounts proved the open-Firefox lock state, the post-close empty-
  profile state, and end-to-end conversion of synthetic Firefox rows into a
  mode-0600 backup plus `state=ready`. The container and fake profile were
  removed after the test. This does not claim a live X login.
- **Lifecycle:** The container-local supervisor owns only its raw Firefox and
  capture service. Raw login and automated search remain different containers;
  environment/network ownership continues to authorize search-fleet lifecycle.
- **Rollout boundary:** The immutable raw-Firefox VNC image built successfully
  as part of release `e2143ac`. The optional production VNC service was not
  running, so the release correctly did not create or recreate it.
- **Proof gate:** From a deliberately logged-out dev profile, authenticate in
  raw Firefox, require atomic capture, force static `/auth/verify`, then prove a
  fresh headless instance reloads and searches without copying the profile.
  Production proof requires separate authorization and a real expiry.

### FF-056 — normal-time clock normalization was cancelled by a clamp

- **Observed:** Abdelkarim's Barcelona–Al Ahly goal arrived from API-Football
  as 30'. Thirty rejected candidates retained a last-readable clock of 28',
  while Barcelona's official timeline labelled the goal 29'. Production
  checked 28 against a center of 30 and rejected it as two minutes away.
- **Cause:** The Python baseline and Go design normalize the provider's ordinal
  minute to the broadcast's completed-minute clock with
  `elapsed + extra - 1`. The Go implementation then clamped that result to at
  least `elapsed`; with no stoppage extra, the clamp always undid `-1`.
- **Implemented:** Remove the clamp without widening the configured ±1
  tolerance. Tests assert both `ExpectedMinute` and outcome for 1', 30',
  45+2', 47', and 90+4', including the accepted lower edge and a rejection one
  minute beyond it.
- **Validation evidence:** Among the already verified non-stoppage production
  shares, 143 of 165 sampled clocks were exactly `API elapsed - 1`, 20 equalled
  the API minute, and two were one minute ahead. This sample is
  validator-selected but confirms that minus one is the dominant live shape.
- **Rollout:** Release `136e2d2` deployed successfully on 2026-08-19 at
  19:10 UTC. Both workers, the API, and Twitter verified the exact immutable
  release identity. No database or object-store repair was required; existing
  completed discovery workflows remain historical, and new validations use the
  corrected clock center.

### FF-057 — scorebug period evidence was discarded before clock validation

- **Live evidence:** The Barcelona–Al Ahly broadcast used a reset clock with an
  explicit period label. Abdelkarim's API-30′ first-half goal showed
  `28:56 1st`; Zizo's API-51′ second-half goal showed `05:25 2nd`. The VLM wire
  contract requested only `MM:SS`, so the latter reached the evaluator as bare
  minute 5, was classified as first half, and rejected genuine-looking clips.
- **Earlier boundary evidence:** The integer parser also discarded the
  distinction between a bare running boundary, explicit `2H`/`ET`, and compact
  stoppage. `2H 00:30` became integer 45 and was classified H1; compact `45+2`
  became integer 47 and was classified H2. A normal API-46′ event normalizes to
  clock minute 45 and exposes the same collision.
- **Cause:** `FrameObservation` had no period field even though the parser
  understood period text embedded in `clock`. The constrained prompt required
  the model to emit only clock digits, guaranteeing that adjacent `1st`/`2nd`
  evidence disappeared before `Evaluate`.
- **Implementation:** The model now returns a nullable visible-period enum
  (`1H`/`2H`/`ET1`/`ET2`) per frame. A structured `ClockReading` retains the
  normalized absolute minute, pinned period, stoppage precision, frame index,
  and ambiguity. Visible `05:25 + 2H` normalizes to minute 50; continuous
  `50:25 + 2H` remains 50. Explicit wrong halves still reject. A plausible
  relative interpretation without visible period evidence can only enter the
  lower unverified pool—the API expectation never manufactures verification.
  Clock rejects persist all raw observations and normalized readings in the
  existing JSONB outcome detail; no schema migration is required.
- **Exact reset boundary:** An explicit `45:xx 2H` is structurally ambiguous:
  it can mean continuous time at the start of H2 or a clock that reset to
  `00:00` and reached the end of H2. The parser now retains both visual
  interpretations, 45 and 90, and lets the expected period/minute select a
  match within the unchanged ±1 tolerance. `15:xx ET2` similarly retains 120
  and 105. No ordinary minute gains a second interpretation.
- **Compatibility:** The model call count and 25/50/75 frame strategy are
  unchanged. The activity output is additive and nullable, so old Temporal
  payloads decode with `period=nil`; workflow command structure is unchanged.
- **Verification:** Focused domain, activity, and workflow suites cover both
  live scorebugs, continuous clocks, explicit conflicts, absent-period
  ambiguity, compact stoppage provenance, old payload decoding, and diagnostic
  persistence. On 2026-08-19, the deployed `gemma-4-12b` model accepted the
  strict nullable-period schema and correctly labelled all nine frames across
  three production-candidate replays. Abdelkarim's `28:51`–`28:57` frames were
  labelled `1H` and verified against API 30′; two Zizo clips with
  `05:24`–`05:29` clocks were labelled `2H`, normalized to minute 50, and
  verified against API 51′. Natural production validation remains before
  closure.
- **Boundary probe:** A real Gordon API-90′ reject was resolved and processed
  through the current three-frame/model/evaluator path. Gemma read
  `45:00`, `2H`, and a `00:10` stoppage sub-clock. The follow-up retained
  `[45, 90]` and verified minute 90; the previous evaluator had retained only
  45 and rejected the same shape.
- **Historical repair:** `scripts/replay_clock_rejects` plans the exact
  `clock present but does not match expected` selection, then—only in explicit
  apply mode—registers a separate deterministic checklist, preserves every
  prior verdict in `outcome_detail.replay`, checkpoints all search attempts,
  and runs the normal EventWorkflow sequentially. The Barcelona fixture plan
  is four events and 104 candidates.
- **First replay result:** Release `72f4f81` deployed at 21:12 UTC. The first
  replay workflow processed all 39 Abdelkarim candidates: 31 duplicates, one
  promotion, one intermediate promotion subsequently superseded, and six
  remaining clock rejects. The surviving verified clip is rank 1 at extracted
  minute 28 with popularity 30; the two prior unverified shares remain active.
  The runner then failed its audit-count assertion and did not prepare
  Raphinha, Zizo, or Gordon.
- **Replay audit boundary:** A nil terminal detail reached Postgres as JSON
  `null`, not SQL `NULL`. Concatenating the replay object therefore produced
  `[null, {"replay": ...}]` for 31 duplicate outcomes. No evidence was lost,
  but the promised object path was malformed. The terminal UPSERT now treats
  either null representation as an empty object. Rerunning the same identity
  normalizes only the exact two-element arrays owned by that workflow before
  verification; focused and full integration gates pass.
- **Completed repair:** Release `70fca8f` deployed at 21:27 UTC with its exact
  identity verified in both workers, the API, and Twitter. The resumed run
  normalized exactly 31 Abdelkarim envelopes, verified the completed 39-row
  identity, and processed the remaining 15 Raphinha, 18 Zizo, and 32 Gordon
  candidates sequentially. All four checklists closed as `assets_surfaced`;
  the persisted replay counts are `39/15/18/32`, with zero pending candidates
  and zero malformed arrays. Active shares now number `3/4/3/6` respectively;
  verified rank-one clips exist for Abdelkarim, Zizo, and Gordon, while
  Raphinha retains two verified clips at ranks one and two. The workflows
  emitted every promotion through the normal publication activity, logged no
  warnings or errors, and created no Firefox fleet container. Natural
  production validation remains required before closure.
- **Rollout:** Release `e9c3c54` deployed successfully on 2026-08-19 at 20:21
  UTC. Both workers, the API, and Twitter verified the exact immutable release
  identity. Both workers registered, all three Temporal schedules remained
  active, and the first post-release active-poll cycle completed with zero
  errors. The release changed no database schema or object-store state and
  stranded no Firefox fleet instance.

### FF-055 — live leader flags survive a drawn result

- **Observed:** A 2026-08-19 production audit found 12 completed draws among 60
  played completed fixtures. Ten retained a non-null winner inconsistent with
  their tied score. No sampled non-draw completed fixture had a winner that
  contradicted its score.
- **Cause:** API-Football reports `teams.*.winner` for the current leader during
  live play and returns `null` / `null` while tied. `Fixture.UpdateWinners`
  ignored null inputs, so an equalizer could not clear the stored leader. The
  archived Python implementation carried the same incorrect final-only
  assumption.
- **Implemented:** Ordinary and `AET` winner state now derives from aggregate
  score; `PEN` derives from the shootout; ties and incomplete scores produce
  `null` / `null`. Exceptional terminal results use the provider's exact
  nullable flags because their scores are not authoritative. Ingest and active
  reconcile share this domain operation. FF-063 later retained `PEN` decision
  state as completion audit evidence but removed it as a permanent retirement
  gate.
- **Tests:** Domain tables cover home/away/tied/missing, shootout, and
  exceptional outcomes. Monitor regression covers a stored 1–0 leader followed
  by a 1–1 response. FF-063's completion tests cover absent, tied, and decided
  shootouts under terminal grace.
- **Rollout:** Release `5962dd2` deployed successfully on 2026-08-19 at
  17:52 UTC. Both workers, the API, and Twitter verified the exact immutable
  release identity. A guarded transaction then cleared winner state on the ten
  verified stale `FT` draws and aborted unless all ten still matched the tied
  score and stale-winner predicates. A single production `fixture.update`
  invalidation reached the connected subscriber; direct API verification
  returned `winner: null` for both teams on all ten fixtures. A natural future
  lead-to-tie transition remains the production behavioral proof. See the
  [decision record](./decisions/2026-08-19-winner-state-is-derived-from-canonical-scores.md).

### FF-054 — remove dormant webhook and outbox schema surfaces

- **Proof:** Production code has no query, repository, handler, or worker for
  `webhook_subscriptions`, `webhook_deliveries`, or `outbox_cursor`; only
  `schema.sql` and its schema-shape test reference them.
- **Boundary:** Deleting them from `schema.sql` changes the embedded hash and
  blocks worker/API startup against every durable database until an explicit
  migration drops the live objects and stamps the new hash.
- **Sequence:** Finish the current FF-041 hash-version migration convergence,
  then use the existing one-migration-at-a-time flat-schema contract. Do not
  conceal this operational change inside a code-layout rollout.
- **Schema-comment debt:** `schema.sql` still describes provider winner flags
  as final-only and mentions the removed completion fast-path. The schema hash
  fingerprints comments, so correcting those bytes by itself would block every
  durable environment. Refresh them inside this same planned migration and
  stamp change rather than manufacture a comment-only production migration.

### FF-053 — legitimate 1.739 landscape clips failed the metadata gate

- **Observed:** Elche's 76′ goal in Deportivo La Coruna–Elche, fixture
  `1570337`, event `a80e663d-178a-4b65-99f5-734f724ccf67`, on 2026-08-17.
- **Evidence:** Four candidates from `imov_31`, `FoudeLiga`, `ci3xii`, and
  `tikitakafut_` were rejected as `aspect_too_narrow_1.739`. Manual review
  confirmed legitimate goal footage in at least three. Because `PreFilter`
  rejects from syndication metadata, none reached download, dHash, or vision.
- **Decision:** Admit 1.73–1.82. The lower boundary sits below the observed
  legitimate 1.739 cluster but above the prior 1.60–1.72 letterbox/social
  band. This changes admission only; dHash Hamming and run thresholds remain
  unchanged. See the [decision record](./decisions/2026-08-17-live-evidence-sets-landscape-aspect-admission.md).
- **Verification:** Domain tests pin 1.739 and exactly 1.730 as accepted,
  1.729 as rejected, and 16:10 as rejected in both pre- and post-download
  gates. Release `201cdf1` deployed successfully at 03:11 UTC on 2026-08-18;
  the next natural candidate in the changed band still owes live proof.

### FF-052 — phone-of-display clip passed vision validation

- **Observed:** The sole surfaced asset for the same Elche event came from
  the [XimoSantanaaa source tweet](https://x.com/XimoSantanaaa/status/2089451963997933625)
  and is a phone recording of a display.
- **Evidence:** The durable Temporal result classified all three frames as
  `soccer=true, screen=false` (`ScreenVotes=0`) and read clocks `42:28`,
  `75:39`, and `75:42`; two clocks supported the 76′ event, so the candidate
  was promoted as verified. The intended majority screen gate exists and
  works when the model supplies positive votes; this is a classifier false
  negative, not a missing workflow branch.
- **Constraint:** Do not remove or bypass vision, and do not reject all
  fan-shot footage. Calibrate with positive phone/TV examples plus clean
  broadcasts so a tighter rubric does not trade this false accept for broad
  clip loss.

### FF-050 — measure and shorten event-to-surface latency

- **Outcome:** Surface the first valid clip as soon as the required evidence is
  available. Preserve search coverage, Temporal durability, exact-byte
  ownership, serialized perceptual-dedup decisions, and the LLM/ffmpeg
  admission limits.
- **Live evidence:** Elche event
  `a80e663d-178a-4b65-99f5-734f724ccf67` began 60.0 seconds after first
  provider observation, consistent with the three-poll debounce. The first
  candidates arrived on search attempt 2; the eventual survivor arrived on
  attempt 3 at event elapsed 126.635 seconds. From that observation to frontend
  publication took 23.638 seconds: download 1.392 seconds, dense hash 12.575
  seconds, vision 9.652 seconds, and promotion plus publication 45 milliseconds.
  Observation and terminal persistence added only tens of milliseconds.
- **Interpretation:** The post-discovery path does not contain an unexplained
  queue or persistence pause in this sample. Hashing and vision are the
  critical path. Running them concurrently could save at most the shorter
  stage. Category-scoped perceptual dedup already runs after vision, so every
  hash-successful MD5-unique clip receives the model call today; overlap would
  add vision work only for clips whose hash later fails or returns an
  insufficient sequence. It would still couple the two shared ffmpeg lanes and
  require a durable per-candidate join/cancellation policy. FF-041/FF-005 now
  bound and version hashing locally; measure the deployed result before
  reconsidering overlap.
- **Rollout:** Commit `0e1bbdf` deployed successfully on 2026-08-17 at
  14:10 UTC. Both workers, the API, and Twitter reported the exact release
  identity; all schedules were active, Twitter was authenticated and healthy,
  and no scoped fleet instance was running or stranded. The Elche workflow is
  the first representative production measurement after that rollout.
  Bounded hashing then deployed in release `201cdf1` at 03:11 UTC on
  2026-08-18. Immediate health and schema checks passed; no active fixture was
  available for the before/after candidate-path measurement.
- **Completion boundary:** Record before/after critical-path and saturation
  evidence for each accepted change. Prefer the smallest change that removes
  the measured bottleneck; do not add a streaming protocol, queue, service, or
  concurrency layer without a demonstrated benefit. FF-034 owns candidate
  durability, FF-037 owns work-lane isolation, and FF-046 owns selector-blocking
  durable effects.

## Deferred decisions and validation

These are not accepted correctness bugs. They stay visible until measurement or
product direction justifies promotion. The complete prior-audit mapping is in
the [2026-08-17 Codex audit](./design/audits/audit-2026-08-17-codex.md#prior-audit-disposition).

| Source | Decision or evidence still required |
|---|---|
| `AUD-0813-CF-153` | Promoted to FF-059: current VNC contradicts the locked raw-Firefox recovery decision; implement and prove the corrected path before waiting for another expiry. |
| `AUD-TWITTER-COOKIE-WRITER` | Atomic rename prevents corruption, but concurrent fleet writers remain semantic last-writer-wins. Capture real rotation evidence before adding a cross-container lock or single-writer controller. |
| `AUD-0813-CF-175` | Decide whether national-team coverage needs an explicit seed beyond league-derived rosters. |
| `AUD-0813-CF-179` | Measure public playback before restoring unused `ffmpeg.Faststart`. |
| `AUD-0813-CF-SLO` | Define a match-coverage SLO before adding summary storage or alerts. |
| `AUD-0813-CF-SCORE` | Decide whether clients need score-at-detection history. |
| `AUD-0813-P3-14` | Measure rank-rebalance cost at real event sizes before replacing the simpler full rebalance. |
| `AUD-DESIGN-TRACING` | Add distributed tracing only when a concrete cross-service diagnostic requires it. |

Do not schedule global coverage floors or a generated log catalog. FF-061 now
classifies page/network evidence and preserves usable-search accounting. Its
natural validation measured HTTP 429, limit 50, remaining 0, and a roughly
15-minute reset window on the shared account/IP path. Any admission or backoff
policy belongs inside FF-038's atomic fleet controller, not in an independent
limiter.

The [completed September 9 MLS audit](./design/audits/mls-search-recovery-2026-09-10.md)
extends FF-038's evidence: 35 HTTP 429s across six reported reset values, with
all surviving discoveries recovering their usable budget. Some observations
arrive after their reset header. Model shared cooldown/recovery offline before
choosing a policy; do not equate search attempts or scrolls with HTTP requests.

The [September 15 quota/cadence research](./design/audits/twitter-budget-scheduling-2026-09-15.md)
measured fourteen timeline requests in an isolated quiet-window capture and
modeled 79 historical event arrivals. Deadline-aware reservations look better
than naive global pacing under the stated assumptions, but request cost,
late final-scan policy, and coverage recovery remain unresolved. FF-095/096 are
separate extraction fixes now implemented locally, not deployed. No fifteen-minute horizon, quota
controller, two-minute cadence, or query change is implemented or accepted.

As of September 16, shared Twitter quota/timeout design is parked at the user's
request while FF-081 clip selection is reviewed. Preserve the research and
local FF-095/096 extraction fixes; neither is discarded or implicitly deployed.

## Behavior that is intentional

- Goals, red cards, and missed penalties are intended to run the full discovery
  workflow, including 15 usable Twitter search observations. FF-061 enforces
  that contract; unavailable feeds and activity errors consume only the
  separate bounded outage budget.
- Perceptual dedup is event-scoped and category-scoped. Do not classify the
  lack of general cross-event fuzzy dedup as a bug without new evidence.
- The archived Python implementation is a behavioral reference, not the Go
  architecture template.
