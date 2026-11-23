# TwitterAPI.io release preparation — November 23, 2026

**State:** local integration reviewed; production not changed. The user approved
TwitterAPI.io for the first controlled trial, local review and commit. Production
migration, environment changes, deployment and trial execution remain separate
per-action approvals. No key, cursor, signed media URL or production environment
value belongs in this document.

## Reviewed behavior

The [API ledger](../twitter-api.md) defines explicit Latest, unchanged queries,
fixed client-side time boundary, account admission, durable page receipts,
bounded retries, owner fencing and normal candidate processing. FF-110 yields
from an exhausted unavailable-page burst to a fresh scan without refunding
budgets or discarding owned candidates. There is no automatic provider switch.

Read-only release review found no new blocker in the HTTP adapter, contracts,
activities, gate/schema, recovery, bootstrap or workflow compatibility. Earlier
offline race tests and disposable-PG tests cover these paths. The existing
query-time policy remains unchanged because the
[filter comparison](./twitter-time-filter-comparison-2026-11-22.md) did not prove
lossless recall. No additional live/provider or inference call was made during
this release preparation.

## Fresh local validation

The November 23 `make test build` job passed across the root module, operator UI
and provider-campaign module. PostgreSQL integration completed in **1101.651 s**;
the scenario package passed in **22.096 s**. This full run includes the corrected
historical migration fixture and the FF-110 state/activity regressions. It is
distinct from the earlier failed run recorded in the
[initial acceptance report](./twitterapi-acceptance-2026-11-22.md).

The normal pre-commit secret, format, tidy, vet, lint and short-test gates also
run for each commit. Earlier focused race results remain historical evidence;
this job did not rerun the full suite under the race detector. Only documentation
was updated after the full test/build result. The generated campaign build was
moved into ignored private scratch instead of being staged as source.

## Single-event control is still missing

The existing `TWITTERAPI_IO_ENABLED` switch applies to all new event workflows
served by enabled workers. `GetDiscoveryConfig` records worker configuration;
it does not accept an event-specific source choice. A targeted `replay-event`
selects event identity and replay mode, not the discovery provider.

Do not work around this by enabling only one replica on the shared queue:
source choice would depend on which worker served the config activity. A full
worker on an alternate queue also conflicts with native schedule validation
and boot-time schedule assurance. Neither is a true one-event canary.

The replay command independently provisions Firefox when its fleet setting is
enabled and does not load API mode. A browser-free API trial must address that
path too; do not claim the worker's API flag suppresses the operator's browser.

The smallest proposed next slice is an exact, explicit event selection control
shared by source selection and provisioning, with tests for selected and
unselected events, replay, recorded history and recovery after disabling new
admission. Keep broad enablement off. Reuse existing budgets, workflow, activity
and candidate machinery; do not add a canary service, queue or scheduler merely
to isolate a flag. This proposal is not implemented by the current commit.

The preferred concrete design is an explicit `replay-event --search-source`
override, pinned to the prepared operation rather than a global event allowlist.
It can reuse the worker's retained API client while global admission stays off:

- The CLI selects the source, passes it to durable preparation, and provisions
  no Firefox for a prepared API replay. It does not load the provider key.
- Replay storage pins `replay_search_source` alongside immutable operation/mode
  identity; an identical operation cannot silently change source on retry.
- An optional typed workflow input and recovery output carry that choice;
  workflow execution checks both against the exact prepared checklist before
  honoring it. Existing missing-source histories retain their old behavior.

An event allowlist would also select other executions for that event and still
need durable source pinning. It is not the preferred first-trial control.

The bounded replay design review also exposed
[FF-111](../todo.md#ff-111--replay-retries-mistake-search-progress-for-operation-identity):
the existing replay validator compares the mutable `attempts_completed` field
with its initial value. Both browser and API progress change it, so an identical
operator retry after a usable scan is rejected as an identity mismatch. The
next slice must separate immutable replay identity/source from progress and
add post-progress/post-completion retry regressions. This pre-existing defect
is not fixed by the API integration or its normal workflow recovery tests.

## Required production stages

1. Finish and review the narrow event control. Select an exact eligible event
   and approved finite trial budget, without silently changing the normal
   fifteen-scan production policy. A real trial may publish or reject clips;
   it is not a read-only diagnostic.
2. Rotate the chat-disclosed key before persistent use. Put it only in the
   private production configuration through an approved mutation; never in Git,
   workflow input, command arguments or logs. Verify remaining trial credits
   and respect the trial's pacing; do not purchase or recharge implicitly.
3. Approve the additive `20261122_01_twitter_api_request_gate` migration. It adds
   one credential-fingerprint admission table; receipts stay in existing
   downstream metadata. Review the schema ledger and old-image compatibility
   before applying it. A source build is not migration approval.
4. Approve the exact clean immutable release and scoped configuration changes.
   Keep global API admission off and preserve stateful services, source readers,
   old workflow dependencies and the existing VNC session unless explicitly
   approved otherwise. Verify the current deployment window, not an old count.
5. Approve starting the exact single-event trial. Observe the recorded source,
   request/error counters, fixed boundary, candidate ownership, normal download,
   filters, OCR, hashing/selection, placement and public event update. A terminal
   checklist must agree with Temporal completion and have no pending candidates.
6. Report latency, credit usage, rejected versus accepted candidates and public
   projection. Do not call publication proved if every candidate is rejected.
   Decide broad enablement only from that result and an explicit approval.

## Read-only live check during preparation

Production API, both workers and the static Twitter service still reported
image revision `39e945715a87e6c0c904bd33c0a54e090400974d`. A recent per-event
Firefox container was running, and SQL showed a discovery started on November
23 at 20:42:27 UTC still pending. A separate August 15 smoke checklist was also
pending; a pending row alone is not proof of an active Temporal execution.

These checks do not authorize interruption, replay or repair. In particular,
this preparation did not assume the system was idle or mutate the old smoke row.
Recheck actual workflows and fixture timing before any later deployment.
