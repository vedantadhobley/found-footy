# Losing-bridge rollout — 2026-09-11

## Release and scope

The user explicitly approved pushing
`bad5ffc36cc75919f0d1028af3a85be8b4e2bdd7` to `origin/feat/event-update` and
deploying that exact commit, without historical data repair. The remote branch
was verified at that SHA before deployment. The normal pre-push `make check`
gate passed; no hook was skipped.

FF-092 prevents a losing candidate from retiring other existing keepers. It
credits only that candidate and its exact-byte followers to the chosen keeper,
preserving the other shares, popularity, and aliases. The
[decision](../decisions/2026-09-11-losing-candidates-preserve-existing-keepers.md)
defines the version boundary and unchanged winning-candidate behavior.

The release also includes the preceding read-only audit documentation and the
storage smoke's absent-image-volume-map handling. There is no schema migration,
matcher threshold, quality comparator, clock tolerance, query-string, API/NATS,
frontend, or production configuration change. No historical workflow reset,
replay, data repair, or production media export was performed.

## Execution

The main checkout contained unrelated crop and picture-quality research.
`make deploy-prod` therefore ran from the clean detached release checkout
`/tmp/found-footy-release-bad5ffc.zayGJg` at the approved SHA. Its `.env` symlink
uses the unchanged project input. The release checkout remains available for
the deployed Compose project; no unrelated research entered the images.

The unchanged release script used sequential legacy-builder Compose builds
with invocation-only 4 GiB build caps. An invocation wrapper ran the isolated
Twitter storage smoke after building and before production recreation. The
non-root permissions smoke used a 128 MiB cap. Both passed. The storage smoke
used synthetic cookies and removed only its own test containers and volumes.

Build identity: `2026-09-11T21:59:40Z`. Preflight found no running event discovery
workflow or scoped event browser. The script rechecked browsers after building,
then recreated API, both workers, and static Twitter at 22:03:17–18 UTC
(18:03 Eastern). It exited zero with `release verified` for the exact SHA.
VNC remained stopped.

Postgres, Temporal Postgres, Temporal, Temporal UI, and Garage retained their
container IDs and startup times. No production volume, profile, or old image
was removed.

## Verification

- All four processes exposed the expected SHA, image tag, and build timestamp,
  with zero restarts. API and both worker health checks passed.
- API and both workers verified the existing database migration ledger/schema.
  Both workers found their four existing schedules. Selected startup logs
  contained no WARN/ERROR records.
- Static Twitter reported healthy, verified, and idle. Authentication and
  cookie backup succeeded at 22:03:20 UTC. Its only mount is `/config`.
- The exact search image passed writable-layer profile, cookie-bind, and
  manual-profile lifecycle checks; the non-root worker image could access
  its Docker socket and scratch directory.
- The existing schedules remained unpaused. Active fixture poll timestamps
  advanced to 22:04 UTC after rollout; no discovery workflow was running.
- Targeted REST reads returned finished Venezia–Fiorentina and Sevilla–Valencia
  fixtures and complete phases for the inspected Mastantuono and Sevilla goals.

## Remaining acceptance and repair

FF-092 remains validating until a natural losing bridge preserves independent
keepers and credit. Exact-incident workflow regressions, real-Postgres tests,
and offline SDK replays passed before release; no synthetic production search
was started to manufacture acceptance evidence.

At the 22:13 UTC follow-up, Temporal listed no event discovery executions
started since rollout and no scoped event browsers existed. The earliest
stored upcoming fixture was Racing Santander–Alaves on September 12 at
08:00 Eastern. There is no natural FF-092 placement to validate yet; this
quiet-window check is not proof of the new branch executing.

At rollout, the historical Mastantuono 30′ event returned `s_a1029d0a2013`,
popularity 36, extracted minute 28. Deployment cannot restore the already-retired correct
clip or its transferred credit. A separate approved repair must restore the
root, share, candidate credit, aggregate popularity, and aliases consistently.
The [incident report](../design/audits/mastantuono-bridge-removal-2026-09-11.md)
retains the exact identities and evidence.

The subsequent [approved restoration](./mastantuono-restoration-2026-09-12.md)
recovered the correct existing share and fourteen votes, with API and public
SSE verification. It was a separate database operation, not another deployment.

FF-081's winning-bridge/content-quality policy and FF-003's adjacent-event
admission remain open. Current ownership stays in the [issue register](../todo.md).
