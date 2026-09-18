# Twitter budget research

Research tools, **not** a production scheduler. Findings and interpretation:
[September 15 audit](../../docs/design/audits/twitter-budget-scheduling-2026-09-15.md).

## Contents

- `main.go`, `capture.go`: opt-in isolated browser capture through the existing
  search HTTP handler. No deployed application code changes.
- `capture_test.go`, `replay_test.go`: safety tests and offline replays through
  the actual handler. No X, credentials, browser process, or database required.
- `model.py`, `test_model.py`: quota/cadence hypotheses and bounded feed replays.
  Simulations are not claims about unobserved Twitter results.
- `testdata/arrivals.json`: 79 retained event first-seen/downstream-start/removal
  records since the September 13 rollout, including five removed events.
- `testdata/reference.ndjson`: six one-minute scans, quiet and deeper controls;
  public IDs, timestamps, video/promoted flags, and response quota headers only.
- `testdata/depth.ndjson`: successful 40-scroll capture against the original
  Gallagher floor. Three timeline requests; depth cap reached.
- `testdata/depth-failed.ndjson`: prior deep capture; handler error, cause not
  retained. Do not infer its cause from the synthetic non-finite-duration test.

Raw outputs are generated artifacts. They intentionally have no code header.
The corpus retains public IDs but excludes tweet text, usernames, media URLs,
auth values, other request/response headers, and raw response bodies.

## Offline reproduction

Run from the repository root. Use the existing Go module/cache mounts if the
dependencies are already cached; no Docker socket or network is needed:

```sh
docker run --rm --network none --memory 2g --cpus 2 \
  -e GOMEMLIMIT=1400MiB -e GOCACHE=/gocache -e GOMODCACHE=/gomodcache \
  -v "$PWD:/src" -w /src \
  -v "$HOME/.cache/found-footy/gocache:/gocache" \
  -v "$HOME/.cache/found-footy/gomodcache:/gomodcache" \
  golang:1.25.11-bookworm \
  go test -race -short -count=1 ./scripts/audit_twitter_budget
```

The image used for the capture also contains Python. Set
`RESEARCH_BROWSER_IMAGE` to the locally verified immutable image ID; do not
assume that a mutable tag still identifies the same browser build. In that
container, with this directory mounted as the working directory and no network:

```sh
python3 -B -m unittest -v test_model
python3 -B model.py --events testdata/arrivals.json \
  --capture testdata/reference.ndjson --output /out/report.json
```

The output must not already exist. Simulations vary request cost (1/2/4) and
quota-window offset (0/300/600 seconds). The Python prefix model deliberately
retains the pre-FF-095 13-versus-15 baseline. Current Go handler regressions
require all policies to recover fifteen candidates and both affected videos
in their first scan. Non-finite duration tests now require successful extraction
without losing earlier candidates, while malformed-feed errors still fail.
These tests do not identify the cause of the unclassified live deep-scan error.

## Live capture — separate approval required

Check the quiet window and absence of discovery/maintenance first. Captures
share the real account allowance even though the browser is isolated. Never
schedule them as routine tests or reuse this evidence as permanent live state.

1. Use a fresh `mktemp -d` artifact directory. Build this command there as
   `audit-twitter-budget` using the pinned Go container.
2. Supply `manifest.json`: an array of 1–8 objects with `label`, absolute
   `offset_seconds` from capture start, `query`, RFC3339 `earliest_tweet_at`, and
   `max_scrolls`. Offsets are sorted within 0–600 seconds; scrolls within 1–40.
   The tool does not alter query semantics or send a date bound to X.
3. Set `RESEARCH_ARTIFACT_DIR`, `RESEARCH_COOKIE_DIR`, and
   `RESEARCH_BROWSER_IMAGE`. The cookie directory is mounted read-only. The
   private profile and private writable cookie copy live only in tmpfs.
4. Invoke `docker compose -f scripts/audit_twitter_budget/compose.yml run
   --rm --no-deps capture`. For subsequent calls, supply a fresh `--output`
   and reduce `--max-requests` to the **remaining approved total**. The guard
   resets per process; it is not cross-process quota coordination.
5. Check the explicit `complete` NDJSON marker and each scan's result. Capture
   completion does not mean every search succeeded. Remove the isolated
   research network after confirming no container remains attached.

Maximum 20 timeline-family requests per process; stop on a 429 or remaining ≤10.
This bounds timeline requests, not total browser resource requests. Browser
routing disables HTTP caching. No retry after the stop, no quota reset wait,
no persistent shared-cookie write, no production network or Docker socket.

The process uses container UID 0 solely to read the existing restrictive cookie
file. It is not privileged. Memory is capped at 2 GiB, CPU at two, shared memory
at 512 MiB, and the disposable profile tmpfs at 512 MiB. No long-lived service
or memory-budget change is introduced.

## Interpretation limits

Reference captures disable the known-ID shortcut to expose a common bounded
prefix. Offline policies own separate seen-ID sets, but their DOM inputs still
come from one actual session. They are not exact counterfactual X responses.
No download/vision validates those candidates as footage for the requested goal.

The scheduling model assumes a known 50-request/900-second bucket, fixed
per-search costs, and no external traffic, response lag, controller restart,
transport retry, or per-page admission. The naive paced policy is a negative
control. The adaptive reserve is a hypothesis, not an approved contract.
