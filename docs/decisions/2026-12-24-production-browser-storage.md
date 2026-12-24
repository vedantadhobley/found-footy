# Isolate production browser storage

**December 24, 2026 · Compose source only, not deployed · [FF-109](../todo.md#ff-109--restore-broad-video-discovery-after-x-search-suspension).**

The [dev isolation decision](./2026-12-19-isolate-dev-browser-sessions.md)
left production on a legacy host directory. Retire that exception. A new
deployment must not inherit a retired account from either a cookie snapshot
or the operator's Firefox profile.

Production uses its own named session directory and a separate new raw
login profile. Neither browser service inherits the application environment
file. Operator capture publishes the session; only the static headless service
can refresh it. Event browsers read it without write access. Only headless
processes mount the shared, credential-free [account stop](./2026-12-22-browser-account-stop.md).

Keep the existing production operator route. Use the reviewed local release
tag for login without pulling, building or starting dependencies. Do not copy
dev credentials, migrate old storage or restart an old browser to apply this
change. [Rollout](../deployment.md#browser-account-stop), fresh production
login and source activation require separate approvals.
