# TwitterAPI paid pacing rollout — November 24, 2026

**State:** worker-only rollout completed at 18:04:24 UTC. Both workers run
`de256d0d0bb35ec29e8cf4813dd1b3e663a70e1a`, with 100 ms shared request admission.
API remains on `942f2a21`; Twitter/VNC and all stateful containers are unchanged.
Natural paid-throughput acceptance remains pending, not inferred from health.

## Approved scope

After the user completed a credit purchase, the read-only account endpoint
confirmed purchased credits. The provider's
[rate limits](https://twitterapi.io/qps-limits) permit twenty requests/second
after a top-up. The user approved the small retry fix and immediate worker-only
rollout with a conservative ten requests/second shared across both workers.
No purchase was made by the agent.

The [decision](../decisions/2026-11-24-api-retry-backoff-is-independent-of-pacing.md)
separates healthy admission from failure recovery. Retries start at one second,
double within the existing burst and remain capped by normal scan spacing.
Account admission and shared provider Retry-After still apply. This does not
promise fewer upstream 503s. Query text, search cadence, page/request/error
budgets, deadlines, validation and public contracts are unchanged.

## Scoped source and validation

The release worktree starts from the exact deployed `942f2a21` source and adds
only the retry fix, regressions and documentation. It excludes the pending
`5e3c35ea` stage-label acquisition. Release branch:
`release/twitterapi-paid-pacing-20261124`; private worktree:
`/tmp/found-footy-paid-pacing.50q4rQ/source`.
The same fix is integrated into the ongoing development branch as `4c7770df`;
that broader branch is not the source of the deployed worker image.

Validation passed:

- Contract/config/activity/workflow short race suites, including 100 ms pacing
  with unchanged seconds-scale retries and receipt/counter preservation.
- Focused disposable-PG gate/activity/uncertain-recovery race suite in 23.684 s.
  Old six-/twelve-second test expectations were updated to one/two seconds;
  no runtime failure was hidden by those assertion corrections.
- Normal pre-commit secret/format/tidy/vet/lint/short-test gates on both the
  scoped release and its development integration. The temporary worktree's
  metadata was mounted read-only for the existing Git/tooling regression;
  no hook was bypassed.
- Worker-only immutable build and the existing non-root scratch/Docker-socket
  permission smoke. No unrelated image was built or rebuilt for this release.

No schema or migration changed; the full PG suite was not rerun. No synthetic
billable search or inference call was used for acceptance.

## Configuration and recreation

The only private `.env` addition is
`TWITTERAPI_IO_MIN_REQUEST_INTERVAL=100ms` plus its own-line explanatory comment.
Removing those added lines reproduces the exact saved pre-change file. Mode
remains `0600`. The pre-change file and secret-bearing comparison artifacts are
owner-private under `/tmp/found-footy-paid-pacing.50q4rQ/rollout/`; do not print them.

The scoped Compose override in that directory sets only worker image/runtime
release identity and preserves the existing fleet image
`found-footy-prod-twitter:942f2a212361689ad7d20ef7aea992302f821349`. Base Compose
interpolation remains on the previous tag. This avoids making a worker-only
release refer to an unbuilt Twitter image. Keep the override until a reviewed
later release replaces the configuration; it is not a new general convention.

Before recreation, both workers exactly matched the resolved existing Compose
environment plus image defaults. The proposed configuration differed only in
worker image/runtime identity and request interval. The source worktree was
clean and the immutable image/permission smoke had passed.

At 18:04:23 UTC, no EventWorkflow was running. Compose recreated only `worker`
with `--no-deps --no-build --pull never --force-recreate --timeout 75`, using the
canonical project directory/private `.env` and the scoped override. The job
returned explicit exit zero at 18:04:24 UTC. No broad `make deploy-prod` ran.

## Acceptance

Both workers expose the exact new image/SHA/runtime tag and build timestamp
`2026-11-24T18:02:04Z`, pass health and load 100 ms pacing with API discovery
enabled. Full loaded-environment comparisons allow only runtime image identity
and the request-interval addition; existing credentials and fleet image are
unchanged. Each worker started three poller lanes and connected PostgreSQL,
schema verification, NATS, Garage, Control and Temporal without startup ERRORs.

Protected container IDs, start times and restart counts match before/after for
API, static Twitter, VNC, both Postgres services, Garage, Temporal and its UI.
There was no source transfer, schedule change, historical replay, media repair,
manual checklist mutation, query change or Git push.

Galatasaray–Villa `1649987` recovered on reader session generation two, `ready`
with a valid lease, no recorded failure, live first-half clock and 0–0 score.
Its normalized delivery was fresh at 18:04:51 UTC. No candidate was pending.
This verifies acquisition after worker reload, not a natural goal/video result.

New searches use 100 ms pacing; existing source state retains its recorded
interval. An old six-second operation may temporarily extend the shared gate.
No state was rewritten to accelerate it. Existing cooldowns remain intact.
Next acceptance is ordinary live page/candidate progress and rate/upstream-error
measurements under concurrent goals; health alone does not prove provider
reliability, exact-event relevance or browser delivery.
