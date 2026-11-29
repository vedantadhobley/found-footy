# Control handoff: effective inference revision for OCR reuse

## Status — deferred

On November 29 the user backlogged this cross-project contract and selected the
[fixed-12B/manual-epoch policy](../../decisions/2026-11-29-ocr-reuse-assumes-fixed-12b.md)
for initial reuse activation. The requirements below preserve the future design
for independent model transitions; they are no longer a release prerequisite
under that explicit assumption. No Control change is requested by the current
Found Footy slice.

## Request and authority

Control must own an effective inference-revision contract before Found Footy
enables persistent OCR observation reuse. Agree what identifies a revision,
how callers discover it, and how an actual inference result is bound to it.
Prefer one owner-managed version identifier over a new scheduling or model-registry
service. No field name, header, endpoint extension or rollout protocol is
accepted by this handoff.

**Settled operating requirement:** the user confirmed that Control can change
the deployed 12B model independently of Found Footy. The
[consumer decision](../../decisions/2026-11-25-model-revisions-follow-control.md)
therefore requires automatic revision discovery and actual-request identity;
manual FF revision bumps or coordinated application draining are not acceptable
as the operating contract. The wire representation remains Control-owned.

This is FF-114 design coordination. The [observation ledger](../../vision-observations.md)
owns the implemented, default-off behavior; the
[live-media proposal](../proposals/live-media-discovery.md) owns the remaining
delivery gates. Cross-project ownership is routed through Found Footy's
[agent context](../../../AGENTS.md#cross-cutting-context) and dhobley's topology.
The Control agent must follow its own repository and system-subtree instructions.

This document authorizes no Control edit, deployment, node command, production
mutation or inference call. Control's current unrelated dirty worktree must be
preserved. Identify the exact reviewed source and proposed diff before any later
implementation; a checkout location is not proof of the deployed image.

## November 25 evidence and current gap

The main session's scoped source inspection found `contract_version=5` in
Control's `shared/inference/gateway/readiness.go`. Its read-only public
`/v1/models` check found `gemma-4-12b` ready, without an immutable effective
model/runtime revision. Five identifies the public contract schema, not weights,
vision assets or inference behavior. This handoff did not repeat either request
or run a model call.

Found Footy currently has a manually asserted `VISION_REUSE_MODEL_REVISION`:

- [Policy construction](../../../internal/activity/vision/observation_policy.go)
  records the configured gateway namespace, constructed client model and that
  configured revision. It does not obtain the revision from Control.
- [Fresh inference](../../../internal/activity/vision/observation_activities.go)
  compares that local runtime tuple with the pending candidate's pinned policy
  before dispatch. It refuses a local configuration mismatch. Ready observations
  can still drain under their recorded policy without new inference.
- The [LLM client](../../../internal/infra/llm/client.go) probes the model catalog
  at construction, but does not read or verify an authoritative effective
  revision. Its chat request does not carry an expected revision.
- [Response metadata](../../../internal/infra/llm/response_info.go) retains
  request correlation and bounded status/retry information, not a served
  revision. The [observation result](../../../internal/domain/vision/observation_result.go)
  verifies the reported model ID when present; the same public ID does not prove
  unchanged weights, projector, tokenizer or runtime.

The guard therefore prevents a new FF worker configuration from impersonating
its old pinned policy. It does **not** independently prove that Control served
the locally declared revision. A backend change under the same model ID and
unchanged FF environment remains invisible. Merely adding catalog metadata in
Control will not close this gap without consumer integration and transition
semantics.

## November 29 resumption check

The user selected exact-media OCR reuse as the next processing priority after
activating the configurable Twitter cadence. This resumes the existing slice;
it does not call for another cache implementation or authorize Control changes.

At **19:47:48 UTC**, a read-only public `/v1/models` GET still returned
`gemma-4-12b` with model identity, workload, contract version and capabilities,
but no effective inference revision. Scoped inspection of the current Control
gateway and caller-facing contract found no expected/served revision binding.
The Control checkout also contains unrelated uncommitted work; it was not edited.

At that check, the producer contract remained the next dependency. The existing FF cache,
ownership and independent event-evaluation tests are not missing; automatic
revision discovery, actual-request binding and transition handling remain
unimplemented. Do not substitute a fabricated revision, a public schema version
or a cache TTL. No inference, migration, deployment or production change ran
during this check. The later fixed-12B decision above supersedes that activation
dependency, without claiming the missing automatic guarantees exist.

## Required semantic guarantees

Treat the revision as the effective inference contract behind one public model
and gateway namespace. Control owns the mapping to its private declared inputs.
It can expose an opaque bounded identifier without publishing artifact paths,
hostnames, credentials or its complete runtime manifest.

| Change | Required revision behavior |
|---|---|
| Weights, quantization or active adapters change | Invalidate reuse with a different revision. |
| Vision projector, image preprocessing, tokenizer or chat-template inputs change | Invalidate reuse with a different revision. |
| Inference runtime/build, effective precision, kernels or inference-affecting flags change | Invalidate reuse with a different revision. |
| Gateway request translation, injected instructions, constrained-output behavior or model-owned defaults change | Invalidate when effective inference changes; include defaults for controls FF omits. |
| Replica placement/scaling, capacity, admission fairness or readiness changes alone | Need not invalidate if every serving replica retains the same effective inference contract. If the change also changes inference behavior, invalidate. |
| FF changes its supplied prompt, schema, image bytes, sampling or explicit controls | FF's exact-input key changes independently; Control need not invent a new server revision for each request. |

FF currently supplies temperature zero, no reasoning and an exact strict schema;
output-token budget and stop controls remain omitted. Explicit versus omitted
controls matter. A public schema-version increment or a capacity counter is not
an effective-runtime revision.

The same advertised revision must mean the same qualified inference contract
across all replicas eligible to serve that request. An in-place artifact change
cannot silently retain its revision. Control must decide how mixed deployments
are represented or fenced; a catalog must not report one revision while routing
the request to an incompatible replica.

This guarantee is not a claim that repeated inference is mathematically
deterministic. Reuse selects one acknowledged valid observation for the same
exact-media, image and request contract. Event verdicts and source support remain
separate.

## Discovery and actual-request binding: decision required

Recommend an owner-declared revision derived from, or explicitly tied to,
Control's deployed inference inputs. Publish its availability through the
existing public model contract. Use existing request/response conventions where
possible; Control owns their exact representation and compatibility rules.

Catalog discovery alone is insufficient. A revision can change after startup
or while a request waits in admission. Decide how an expected revision is
enforced for the actual request and how its served identity is reported:

1. Prefer a request expectation that Control either honors against the selected
   runtime or rejects explicitly, plus response identity bound to the actual
   inference and request correlation. Preserve that identity across queueing,
   dispatch and forwarding. FF must verify it before committing reusable data.
2. An equivalent immutable public model/deployment identity can avoid another
   protocol field only if Control guarantees that identity never resolves to a
   different effective revision. Do not invent an unverified model ID in FF.

Manual owner-managed epoch coordination was considered and is not selected:
Control must remain able to change 12B independently. A locally chosen label,
startup-only check or four-hour TTL cannot replace automatic revision identity.

Response identity without a request fence can let FF reject a mismatched result
before cache commit, but does not prevent stale work from reaching a new runtime.
Document that tradeoff if chosen. A preflight metadata GET without an atomic or
immutable binding still has a discovery-to-dispatch race.

The decision must cover unchanged old clients, missing/unknown revisions,
partial rollouts, failover, cancellation, timeout and lost responses. Missing or
mismatched proof cannot produce a ready reusable observation. It must not be
reported as a clean content rejection or silently re-key an old pending job.

## FF integration and activation gate

Current FF code is sufficient for offline ownership/reuse tests and for a
bounded experiment with fixed inputs and an explicitly test-only revision. It is not
automatically sufficient for production when new Control metadata appears.

After Control chooses the contract, FF must:

- Verify authoritative discovery against the configured approved revision before
  admitting new enabled policies; do not merely copy an unchecked string.
- Implement the agreed actual-request binding and response verification. Retain
  original served-revision provenance, including on reused and rejected
  observations, without fabricating a new inference request for a hit.
- Keep old pending policies immutable. Specify whether their already-ready
  observations may drain and whether their old revision can still execute. A
  fresh call must not execute a changed runtime under an old cache key.
- Ensure new policies cannot keep selecting an old revision's cache after a
  Control transition merely because FF configuration was not updated. Explicit
  configuration disagreement must fail closed for new reuse.
- Reconcile independent model transitions with the existing workflow-pinned
  policy and candidate binding. Define how new unbound work acquires a current
  revision and how obsolete pending work finishes or fails; do not freeze the
  whole event to worker-startup metadata or silently change an existing receipt.
- Test missing/mismatched metadata, replica disagreement, queued-request
  transitions, response mismatch, old-policy recovery and default-off behavior.

No new database shape or API field is prescribed here. Review the actual wire
and provenance changes against existing policy, evidence and migration
compatibility before implementation. Do not add per-request catalog polling or
more model capacity as a substitute for a sound revision contract.

The separate [isolated real-model acceptance](../../vision-observations.md#november-25-isolated-public-gateway-acceptance)
passed with retained Gueye media, disposable PostgreSQL and the worker image's
FFmpeg: one real call served three evaluations, including an independent
wrong-clock rejection. Its revision label was explicitly test-only. This proves
that bounded path, not an authoritative Control revision or production
migration, deployment or enablement. No additional model calls are authorized
by this handoff.

## Requested Control-owner response

Return a small concrete decision and test plan:

1. Revision ownership, generation inputs, persistence and invalidation rules.
2. Per-model discovery and replica-consistency guarantees.
3. Actual-request expectation/served-identity semantics, including transition
   races and legacy-client compatibility.
4. Exact Control source changes, offline tests, rollout/rollback boundary and
   separately requested operational approvals. Use fake backends to prove
   fencing before requesting real-model acceptance.

Record Control's durable decision in its owning system/shared contract docs.
Link that outcome through the established cross-project route; FF owns only its
consumer contract and activation evidence. No public personal topology, model
artifact paths or new cross-project convention should be hidden in this repo.
