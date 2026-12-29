# Exact-media vision observations

## Status and boundary

FF-114's observation-reuse slice is deployed and enabled for new production
operations; code defaults remain off. Its production
migration was applied on November 29 at **22:39:30 UTC**; compatible API and both
workers were deployed as `d35e5bdb` at **23:01:16 UTC**. The separately approved
worker-only activation verified at **23:13:30 UTC**. The broader
[live-media proposal](./design/proposals/live-media-discovery.md) still owns
unimplemented acquisition, support and visibility work.

`VISION_REUSE_ENABLED=false` preserves ordinary `ValidateClip` processing.
Production now sets it to `true` with
`VISION_REUSE_MODEL_REVISION=qwen4-35b-a3b-q4-k-m-v1`. The epoch
identifies a particular inference configuration. The model ID alone
cannot distinguish quantizations.
The user selected the [fixed-12B policy](./decisions/2026-11-29-ocr-reuse-assumes-fixed-12b.md)
on November 29. The [Qwen OCR cutover](./decisions/2026-12-09-qwen-production-ocr.md)
replaced the model, prompt and epoch on December 9. The Q4_K_M switch
advanced the epoch again on December 29. Automatic Control revision
tracking remains deferred; previously recorded observations keep their provenance.

The [Control-owner handoff](./design/audits/control-ocr-observation-revision-handoff-2026-11-25.md)
retains the later independent-model-transition design. Same-name runtime changes
are not detected automatically. Before a planned inference-affecting change,
drain affected observation work and change the epoch on both workers. Disabling
new reuse alone does not invalidate already-pinned work. Reuse mechanics already
exist; migration, compatible application deployment and configuration activation
are complete under separate approvals. Natural cache-hit acceptance is pending.

This adds no service, scheduler, queue or inference model. Search queries,
cadence, request budgets, downloads, media fingerprinting, dHash matching,
selection, source credit, popularity and public projections are unchanged.

## What may be reused

An observation key requires all three:

1. Full exact-media identity: the existing versioned encoded-media fingerprint,
   or raw whole-file MD5 when that fingerprint is absent.
2. SHA-256 digests and MIME types of the three actual ordered JPEG inputs.
3. The effective gateway namespace, model, configured cache epoch, prompt, response
   schema, request controls, sampler and decoder contracts.

dHash matches, graph paths, partial overlap and coincident sample images from
different media never authorize reuse. Fingerprint versions and raw MD5 occupy
separate namespaces. Staged raw MD5 and size are checked during the existing
download-to-scratch copy before reuse or inference.

The pinned policy stores the schema as a string. PostgreSQL JSONB may reorder
object keys; a string preserves the exact schema bytes sent to the model.
The policy retains the existing prompt, not image bytes or credentials.
The manifest stores digests rather than duplicating the prompt or images.

Only complete, strictly decoded three-frame responses become ready. Missing,
extra, duplicate or incorrectly typed fields fail. Legacy `DecodeResponse`
behavior is unchanged. Model errors, timeouts, cancellations and malformed
responses are failures, never clean observations.

## Observation versus verdict

The shared result contains raw model observations, actual reported model,
observation time, original activity identity and original request ID when
supplied. Omitted upstream model/request IDs remain omitted.

Every caller runs `Evaluate` against its own expected event clock and pinned
tolerance. Two goals can share observations and receive different verdicts.
Complete observations rejected for one goal can be useful for another; that
rejection is not a cache failure.

Accepted evidence v2 embeds original observation provenance and this event's
separate evaluation identity, clock, sampling context and verdict. Rejected
candidate details also retain observation provenance. Cache hits never claim
a new model request. Version-one evidence and historical verdicts are unchanged.

## Durable ownership and recovery

`vision_observations` holds one generation per exact input key. PostgreSQL
reserves a model attempt and binds the pending candidate to that generation
atomically before dispatch. A fenced owner token and expiring lease prevent
stale workers from committing over a replacement owner.

The workflow checklist pins an enabled policy or explicit disabled state before
initializing new search progress. Old checklists with discovery progress remain
disabled. Replacement runs restore that policy, not current environment config.

The pending candidate's `vision_processing` receipt retains its own staged clip,
hashes, metadata, expected clock, frame positions, policy, key and generation.
Recovery reads that generation before further processing; it does not redownload
or rehash merely because the workflow run changed. A retry needing new inference
rechecks original staged bytes and inputs. Missing or incompatible bindings fail
explicitly instead of resetting attempts.

`ff-114-shared-vision-observations-v1` gates the new workflow path. Old histories
retain `ValidateClip` commands. New histories without an enabled pinned policy
also retain that processing path; policy resolution uses the existing recovery
activity rather than adding a model or preparation activity.

## Waiting, retries and expiry

- `ObserveClip` runs on the existing capped `<base>-vision` lane. Owners send
  one request; joiners return promptly without waiting in an execution slot.
- `ReadClipObservation` runs on the general queue and performs only a database
  read and, when ready, event evaluation. Reads alternate with durable workflow
  timers. No GPU polling or new capacity scheduler exists.
- A generation has at most three reserved model attempts across workers and
  failed-run replacement. Lost owners consume reservations; expired leases allow
  fenced takeover, not refunded attempts.
- Defaults: four-hour ready reuse, two-second polling and initial retry backoff,
  thirty-second failed-generation cooldown. Model timeout is unchanged; the lease
  exceeds it by fifteen seconds. Valid positive gateway retry guidance can extend
  durable backoff, bounded to one hour.
- A takeover uses the first owner's persisted execution limit and cannot run
  past the shared lease. Before fresh inference, the current gateway, model and
  owner-declared revision must still match the pinned contract. Ready reads can
  drain after configuration changes; old policy cannot impersonate a new runtime.
- Candidates and exact followers remain in flight until evaluation settles.
  Expiry never deletes or replaces referenced generations. If an expired
  generation remains protected, a new unbound caller receives a classified
  `observation/generation_protected` failure rather than waiting forever or
  resetting attempts. It is not reported as model-node capacity saturation.
  Existing bound readers can still finish that generation.
- A schema trigger clears references atomically on every terminal candidate
  path, including placement and event removal. Pending receipts are immutable.
  Cancellation releases only that workflow's references; it does not cancel
  another event's observation. Cancellation writes affect only database-pending
  candidates; a committed promotion cannot be overwritten after lost completion.
- Acquire performs best-effort bounded cleanup after ownership commits. Cleanup
  removes expired, unleased, unreferenced generations only. Accepted/rejected
  provenance remains independent of cache retention.

Existing LLM telemetry records actual requests. Candidate validation logs add
`observation_id` and `observation_reused` without fabricating a current
`ModelResponse` for reused work. Shared failures retain bounded stage/class and
attempt counts; earlier failed request correlations remain in LLM telemetry.

## Validation and release gates

Tests use existing unit/activity, Temporal workflow and disposable PostgreSQL
tiers: exact-key misses, strict decoding, rejected observations, independent
clocks, concurrent claim/join, finite retries, stale writes, lease takeover,
cancellation, protected expiry, migration verification, lost completion,
default-off behavior and old command compatibility. Normal gates make no live
provider, production database, paid request or inference calls.

The migration adds the observation table and candidate receipt/FK, and accepts
evidence v2 alongside v1. Fresh schema and verifier change together. This does
not authorize running the migration.

Before production activation:

1. Review validation, pin `gemma-4-12b` and an explicit cache epoch on both
   proposed workers, and accept the fixed-model/manual-invalidation limitation.
2. Prepare API, worker and compatible rollback images. The verifier rejects
   unknown newer migrations; additive SQL does not make old binaries valid rollbacks.
3. Production migration and compatible API/worker deployment were separately
   approved and completed November 29; retain those compatible images.
4. Configuration/enablement was separately approved and completed November 29.
   Observe natural requests, hits/joins, goal verdicts and publication behavior;
   do not infer cache acceptance from healthy startup or issue synthetic calls
   without their own approval.

Historical replay, rescoring, deletion and visibility changes are not included.

### November 29 release preparation

Fixed-model policy and its manual-epoch regression are committed as
`d35e5bdb75dc0ae03bed697b8b8b72a1d3bb5f10`. Mandatory staged/tree secret scans,
formatting, module metadata, vet, lint and short tests passed across the
repository's Go modules. The prepared worker and API images use that exact SHA
and build time **22:08:17 UTC**; preparation completed at **22:08:55 UTC**.

Focused real PostgreSQL tests passed for shared observations, retry/ownership
budgets, cancellation, migration reapplication/drift, transactional rollback
and v2 evidence surviving generic-observation purge. These were disposable
databases, not production. The existing non-root worker permission smoke passed.
The source remained clean and unchanged during preparation; no live model or
paid-provider request ran.

Read-only production preflight found the ledger ends at
`20261122_01_twitter_api_request_gate`, with no observation table or candidate
observation columns. The only pending migration is
`20261125_01_vision_observations.sql`; its hash matches the fresh schema snapshot.
API and both workers require compatible binaries after migration. Prior images
are not valid post-migration restart/rollback binaries; disable new reuse on
the compatible release if necessary while already-pinned work drains.

The subsequently approved migration, API/worker rollout and configuration
activation are recorded below.
Proposed activation uses `VISION_REUSE_ENABLED=true` and local epoch
`gemma-4-12b-fixed-v1`, preserving all other loaded values, including Twitter
cadence. Twitter/VNC, frontend, operator UI, Garage and Temporal are outside
the rollout. Private preparation logs and terminal result remain under
`/tmp/found-footy-ocr-release.XOjIUq/`; this temporary directory is not an archive.

### November 29 production migration

The user approved only the cache migration after reviewing its exact scope.
Repository-owned `make migrate-prod` completed at **22:39:31 UTC**, from clean
commit `d6ed002b4cf069815434f77a2a9d36d606bb7436`. Its runtime and migration
sources are identical to the prepared `d35e5bdb` images; the intervening commit
only records preparation. The command applied exactly
`20261125_01_vision_observations.sql`, committed at **22:39:30 UTC**.

Postflight verified schema hash
`b1d34398bea420784053807296570a6f869106aa2165aaf8cc16eb3d127fb64c`, the
observation table, both nullable candidate columns, validated constraints and
enabled terminal-reference trigger. The observation table remains empty.
All 13,243 existing version-one validation records remain present; no fixture,
clip, hash or event identity rewrite was part of this migration.

The migration dotenv DSN matched both workers before execution. No long-running
database transaction was present at preflight. All protected container IDs,
images, start times and restart counts remained unchanged, as did the private
dotenv. Both workers and API returned HTTP 200 from `/healthz` after the change.

At migration completion, workers still ran `e2ff7779` and API `942f2a21`, with
reuse off. Those pre-migration images cannot pass the new ledger on restart;
the separately approved compatible rollout below resolves that boundary. The
migration approval did not authorize application recreation or activation.
Private command/preflight/postflight evidence is beside the preparation logs.

### November 29 compatible API/worker deployment

The user separately approved deploying the prepared images while leaving reuse
off. The scoped Compose recreation started at **23:01:13 UTC** and verified at
**23:01:16 UTC**. API and both workers report
`d35e5bdb75dc0ae03bed697b8b8b72a1d3bb5f10`, the prepared immutable image IDs
and **22:08:17 UTC** build time, with zero restarts. No rebuild, pull or further
migration ran. Health checks and targeted fixture REST control `1650080` passed.
Both workers started their base, vision and ESPN-reader polling lanes.

Preflight caught older Twitter settings in the API's loaded environment. Before
any recreation, a private Compose override preserved its exact existing values
instead of importing worker-only changes from the current dotenv. The complete
rendered and loaded environment comparisons allow only `IMAGE_TAG` to change
on each target. The worker fleet image, 12B model, current Twitter cadence and
dotenv remain unchanged. Protected Twitter/VNC, Garage, database, Temporal and
operator-UI identities, images, start times and restart counts are unchanged.

Postflight at **23:02:30 UTC** found no recent active discovery, no enabled reuse
policy and zero shared observations. The old August smoke checklist remains
untouched. This proves compatible startup/read access, not natural clip recovery
or cache hits. This rollout left reuse off; the subsequent separately approved
configuration activation below enables it for new operations.

Private deployment results and overrides remain beside the preparation logs.
The API environment-preservation files contain credentials; never print or
commit them. The directory is temporary, not a durable archive.

### November 29 production enablement

The user explicitly approved enabling exact-media reuse and reloading only the
workers. The production dotenv changed by exactly two inserted assignments:
`VISION_REUSE_ENABLED=true` and
`VISION_REUSE_MODEL_REVISION=gemma-4-12b-fixed-v1`. Byte comparison against a
private before/expected snapshot verified that every other byte is unchanged.
Rendered and loaded worker-environment comparisons verified those two variables
are the only changed values.

Worker-only recreation started at **23:13:28 UTC** and verified at
**23:13:30 UTC**, retaining the exact `d35e5bdb` images and build identity.
Both workers use `gemma-4-12b`, have zero restarts, pass health checks and poll
their base, vision and ESPN-reader queues. No rebuild, pull, migration, model
change, replay or synthetic inference/provider request ran. The API and all
other protected containers retained identities, configuration and restart
counts; API health and targeted fixture REST remained successful. Twitter
cadence, admission, media identity, dHash, selection and public contracts did
not change.

At **23:14:27 UTC**, there were no recent active discoveries, shared observations,
enabled operation policies or v2 validation rows. Activation therefore proves
loaded configuration and startup, not an actual avoided model call. New
operations can pin the enabled policy; existing operations keep their original
policy, including explicit disabled/null policies. Monitor natural observations,
reused provenance, actual model requests and independent event outcomes before
claiming processing savings. Historical observations are not pre-seeded.

Private activation snapshots, environment files and terminal results are beside
the preparation evidence under `reuse-*`; the environment files contain secrets
and must not be printed or committed.

### November 25 implementation verification

`make check-short` passed across all Go modules. The initial `make test` passed
the new feature cases and all non-PostgreSQL packages, but exposed two stale
Twitter test assumptions: a migration fixture left a later ledger gap, and an
uncertain-request assertion still expected account pacing instead of retry
backoff. Both tests were corrected without changing runtime Twitter behavior.

After those corrections, every test in the PostgreSQL package passed across
four disjoint runs of the complete discovered test inventory. Full tests also
passed in the operator UI and provider-campaign modules. Targeted race tests
passed for observation storage and the six affected activity/domain/workflow/
configuration/worker packages; migration reapply and self-contained v2 evidence
after cache purge passed against disposable PostgreSQL. Documentation links,
staged whitespace, secret checks and the schema/migration hash also passed.

These implementation checks made no production, provider or model-inference
calls. Natural workload savings and revision-qualified acceptance remain
rollout work; the separate bounded gateway test below does not close that gate.

### November 25 isolated public-gateway acceptance

The explicit `live`-tagged `TestLiveVisionObservationReuse` passed using the
retained Gueye 45+2 clip, real ffmpeg/dHash preparation, the normal vision
activities and a disposable PostgreSQL database. Only the object-read boundary
was replaced with a read-only local file; its write method refuses publication.
Temporal's existing test environment supplied activity execution, not a live
production workflow. No production configuration was loaded.

| Evaluation | Event expectation | Outcome | Reused | Activity time |
|---|---|---|---|---|
| Initial clip | 45+2 | verified | no | 9,955 ms |
| Exact copy, same event | 45+2 | verified | yes | 328 ms |
| Same media, different event | 70 | rejected | yes | 328 ms |

The probe made exactly one real `gemma-4-12b` request. All evaluations retained
one observation and its original request ID; PostgreSQL recorded one reserved
attempt and three candidate references, with no published assets. The three
clock observations were `46:35`, `46:37`, `46:39`, each with announced `+4` and
no printed period label. Activity time includes preparation/storage and, for
the first pass, the model request; it is not pure inference or a production
latency forecast.
The actual gateway request ID was `req_04036464152fdd985437f967`; the disposable
observation ID was `2d596e13-d5c8-4ddc-ad00-51816fe82869`, not a production row.

Reproduction inputs:

- Source: implementation `1614b4c1` plus the opt-in live-test file added in this
  acceptance change; no runtime source or schema edits.
- Read-only media: local
  `scratch-audit-2026-09-18/gueye-45plus2/goalszone.mp4`, raw MD5
  `7f38316e5a1f78b1dcea57e9bd08329d`, duration 8,554 ms and 84 dense hashes.
- Encoded-media identity:
  `media-v1:f4c7f5538cc81a8dc5cba504dcb9b696baf910d5b0c0a1fded9fd4d074429d0e`.
- Runtime image: the deployed worker's ffmpeg image, pinned locally as
  `sha256:2b3392f4e1f6f2f295528d479ec598fca2347b3bfbcfd22e24d4b3c19c9dafa0`;
  its app entrypoint was never run. The new tagged test binary was built with
  pinned Go 1.25.11, `CGO_ENABLED=0` and executed as a disposable command.
- The command had a 3 GiB memory cap, 2 CPU quota and 2 GiB Go memory limit;
  database containers used the existing 512 MiB harness cap/internal settings.
- Explicit opt-in: `FF_VISION_REUSE_LIVE=1`, local `FF_VISION_REUSE_CLIP`, and
  `FF_VISION_REUSE_ENDPOINT=http://control-joi.luv`. Without the live flag the
  test skips. Its counting client refuses any second inference attempt.

The revision `isolated-acceptance-20261125` names only this experiment. It is
not a production value or an authoritative Control revision. The live catalog
still supplied only schema version five; no Control code, release or serving
contract changed. The test used the existing prompt, strict schema, temperature
zero, no reasoning and 60-second request deadline. Production reuse remains off;
no migration, deployment, replay, paid search or production media write ran.
