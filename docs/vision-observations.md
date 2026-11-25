# Exact-media vision observations

## Status and boundary

FF-114's observation-reuse slice is implemented locally and default off. It is
not migrated, deployed or enabled in production. The broader
[live-media proposal](./design/proposals/live-media-discovery.md) still owns
unimplemented acquisition, support and visibility work.

`VISION_REUSE_ENABLED=false` preserves ordinary `ValidateClip` processing.
Activation also requires `VISION_REUSE_MODEL_REVISION`: an owner-approved
effective inference-contract revision, not Control's public API schema version.
Control must agree how that revision changes before enablement.

This adds no service, scheduler, queue or inference model. Search queries,
cadence, request budgets, downloads, media fingerprinting, dHash matching,
selection, source credit, popularity and public projections are unchanged.

## What may be reused

An observation key requires all three:

1. Full exact-media identity: the existing versioned encoded-media fingerprint,
   or raw whole-file MD5 when that fingerprint is absent.
2. SHA-256 digests and MIME types of the three actual ordered JPEG inputs.
3. The effective gateway namespace, model, approved revision, prompt, response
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

1. Review validation and agree Control's revision/invalidation contract.
2. Prepare API, worker and compatible rollback images. The verifier rejects
   unknown newer migrations; additive SQL does not make old binaries valid rollbacks.
3. Obtain separate approval for production migration and deployment.
4. Obtain approval for configuration/enablement and bounded acceptance. Compare
   real requests, hits/joins, goal verdicts and publication behavior.

Historical replay, rescoring, deletion and visibility changes are not included.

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

These checks made no production, provider or model-inference calls. Natural
cache-hit/latency savings and public-gateway acceptance remain rollout work.
