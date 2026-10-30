# Interrupted Twitter search rollout — 2026-10-30

## Scope and release

The user approved deployment of the pending interruption-safety slice.
Release `4a45e2a88f198ec4b1abe202c496cac1852227cd` replaced both workers,
the API and static Twitter at approximately 09:59:39 UTC. All four exposed
the exact immutable release identity; the release command completed at 09:59:41.
The tracked validation-and-release job ran from 09:58:04 through 09:59:41.

The [decision](../decisions/2026-10-22-interrupted-searches-retain-candidates.md)
separates scan availability from candidate durability. Timeline failures stay
sticky across later successful responses, interrupted scans retain extracted
candidates, new workflows persist them before unavailable-budget progress,
and request cancellation closes only its own page.

There is no migration, data repair, replay, query change, search-budget change,
quota enforcement, frontend release or production configuration edit. The
test-only reservation model is not a deployed admission controller.

## Validation and quiet-window gates

- No running Temporal workflows or event Firefox containers were present.
  The workflow check ran again after validation, and the release script
  rechecked the browser fleet before rebuilding application containers.
- The five active-table rows were future-rescheduled not-started fixtures,
  not live matches. The old August 15 smoke checklist was not changed.
- Focused browser cancellation and interrupted-search race tests passed.
  Real Firefox navigation/evaluation cancellation and paused-route fixtures
  passed in a capped, network-isolated disposable container using the release's
  compiled wrapper and the prior immutable browser image. No cookies,
  production mounts or authenticated X requests were used.
- Normal pre-commit secret, format, module, vet, lint and short-test gates
  passed for all repository Go modules. No hook was bypassed. Legacy workflow
  branch tests are not captured-history SDK replay proof.
- Standard `make deploy-prod` built the immutable images, passed the non-root
  scratch/socket smoke and verified each application process's identity.

## Production acceptance

- Both workers and the API returned health HTTP 200. Twitter returned healthy,
  not busy, and health HTTP 200. All four had zero restarts and no OOMs.
- New worker identities poll both the workflow and vision activity queues.
  Active polls scheduled at 10:00:00 and 10:00:30 completed successfully.
- Targeted REST reads preserved generic-red dismissal uncertainty, goal
  presentation and historical score context. Current retained share
  `s_c379428f737e` returned HTTP 302; an older removed share returned HTTP 410.
  Redirects were not followed and no media bytes were downloaded.
- Bounded post-start application log summaries contained no error-level records.
- PostgreSQL, Garage, Temporal, Temporal PostgreSQL and Temporal UI retained
  their container identities, start times and restart counts. No stateful
  service or optional VNC container was started or recreated.
- The independent ESPN campaign retained its container identity and start time,
  with zero restarts/OOMs. Its 10:00:29 manifest remained running with six
  waiting pairs, no gaps and successful discovery after the application rollout.

## Natural validation still pending

No authenticated search was triggered for acceptance. The next natural
interrupted scans must demonstrate sticky failed-scan classification and
candidate persistence/processing before unavailable progress. Inspect the new
workflow version marker and correlate existing scan/candidate evidence; startup
health does not prove that path. Shared request admission and scarce-budget
fairness remain separate FF-038 work. This release does not prevent HTTP 429s.
