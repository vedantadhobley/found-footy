# ESPN resume preparation — November 20, 2026

**Disposition:** parser fix committed, replacement images checked and a two-row
historical repair rehearsed. Nothing in this preparation changed production.
The [cutover ledger](./football-source-cutover.md#current-production-rollout)
owns the current runtime state and separate approval gates. Earlier candidates
and manifests remain historical evidence, not current apply instructions.

## Production and today's fixtures

Read-only checks found both legacy workers still stopped and all three legacy
source schedules still paused. The schema migration is already applied, but no
ESPN reference, authority, native schedule or runtime setting has been applied.
The old API and Twitter service remain online at `4a45e2a`; restarting these old
binaries against the migrated schema is not a safe resumption.

Production retains 38 staged fixtures, no active fixtures and 1,273 completed
fixtures. A finite ESPN scoreboard GET independently corroborates today's three
tracked-team kickoffs:

| Fixture | Canonical ID | November 20 kickoff, UTC | New York |
|---|---|---|---|
| Bayern–Köln | 1575221 | 19:30 | 14:30 |
| Troyes–Le Havre | 1552827 | 19:45 | 14:45 |
| Athletic–Espanyol | 1570454 | 20:00 | 15:00 |

These observations do not prove later fixture status. Recheck before enablement.
The queued shared Twitter-maintenance execution has no executed task; leave it
unchanged so compatible workers can drain it. It is not competing source work.

## Missed MLS matches need a different disposition

Two fixtures played while processing was stopped. Their production rows remain
staged, not started and event-free:

- `1649491` / ESPN `401933535`: Orlando City SC 1–3 FC Cincinnati.
- `1649492` / ESPN `401933555`: Seattle 1–1 Real Salt Lake; RSL won penalties
  4–2, with Seattle/RSL shootout values 2/4.

Both are finished in freshly retained source headers. Never transfer them using
the original manifest's `transfer_unplayed` actions. The proposed repair writes
only their verified results and completion history, preserving canonical IDs,
kickoffs, parents, names and API-Football origin. It grants no native authority
and creates no incident, event, share or video.

On a full restoration of the sealed pre-migration application dump, followed by
the existing migrations, that repair and lost-response retry passed at
15:55:47–15:55:49 UTC. Exactly the two fixture rows and four lifecycle audit
entries changed; the other fixtures' combined hash and event/media counts did
not change. No authority or occurrence was created. Retry made no change. The
disposable clone and its private volume/network were removed.

The proposed SQL fences the exact two fixtures, current staged/event-free state,
source identities, oriented results, actual kickoff, fresh evidence and a stable
operation UUID. It uses actual repair/observation timestamps, not an invented
historical final whistle. Production repair still requires explicit approval.

After approved repair, the revised manifest must have 28 `bind_completed` and
36 `transfer_unplayed` entries, retaining the reviewed 216-team/27-competition
parent catalog. Refresh transfer observations within their fifteen-minute TTL
and obtain a new production preview token; neither an old token nor this
rehearsal authorizes apply.

**Recovery boundary:** these matches contain six goals that were not ingested.
Completing/binding their fixture rows will not recover those events or videos.
Native import no-ops an already retained completed legacy fixture, and the
existing event replay requires an event UUID. Historical incident/video recovery
therefore remains a separate reviewed operation, not an automatic cutover effect.

## Parser fix and replacement images

The first header pass stopped on Seattle's valid JSON numeric shootout values
`2.0` and `4.0`. The shared integer parser incorrectly rejected integral decimal
tokens. Commit `cc9770313581f8e2dd3b04a348f62bc6a95a8cb5` now accepts exact,
bounded integral numeric representations without float rounding; fractional and
overflowing values remain invalid. Decoder and schedule-refresh regressions,
the real two-match headers and normal commit gates pass. No schema changed.

All four images use that full commit tag and baked time
`2026-11-20T15:54:05Z`. Build and offline checks passed at 15:55:43 UTC:

| Image | Local image ID |
|---|---|
| Worker | `sha256:4e344a7747bfe0bdff08fbab4dfc277c4d15f4df3b197be41f60d8d0d4d2c2a5` |
| API | `sha256:bb8e0d24655c8b89d8a4f2ec03359af9eb34c2437636b9439ddccd873662cad5` |
| Twitter | `sha256:5fa63b9e5f05554cd9df0369f0fb1a99911ced5d7862d92b823d5dd1e4e54977` |
| Twitter VNC | `sha256:819870d407ff5cfc0de74ff35810646ac8801926d05ab50f5e1912f13f4649fb` |

Four binary identities, both operator versions, non-root permissions, isolated
storage, synthetic H.264 and manifest-version rejection/acceptance checks pass.
Images are local, not registry-published or deployed. VNC is built but is not a
runtime release target. No production inference, browser search or reader ran.

## Remaining explicit actions

1. Approve and apply the exact two-fixture results-only historical repair.
2. Review refreshed evidence and approve the revised atomic binding batch.
3. Confirm existing browser/installed-app sessions load the deployed compatible
   consumer. Approve the native runtime block in the production dotenv, including
   health enforcement and native mutation permission; preserve all other values.
4. Approve coherent no-build recreation of only both workers, API and Twitter at
   the exact replacement image tag. Inspect startup and initially paused native
   schedule definitions; leave dependencies, VNC and old schedules unchanged.
5. Approve first native ingestion/acceptance and subsequent native schedule
   enablement. Verify today's fixture onboarding and source/public delivery.

Approval of one step is not approval of the adjacent steps. No paid credential
was removed. There is no automatic source flip-back after native allocation.

## Retained private evidence

Finite header bodies/receipts, the original parser failure, exact repair input
and SQL, full-restore rehearsal snapshots/results, image identities/checks and
the inert release plan are retained with verified hashes under
`data/found-footy/provider-cutover-review-2026-11-18/resume-preparation-2026-11-20/`.
No real dotenv, source checkout, copied application binary or duplicate database
dump was added. The earlier migration backup remains at its original location.
