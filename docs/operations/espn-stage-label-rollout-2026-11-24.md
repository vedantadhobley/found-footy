# ESPN stage-label rollout — November 24, 2026

**State:** the approved worker-only rollout completed at 18:18:32 UTC with
explicit exit zero. Both workers run
`44a17fde33831501b8d627d4b36bfc6bf732c7dd`. Natural live stage acquisition passes;
upcoming-row refresh and historical repair are separate acceptance surfaces.

## Scope and validation

The user explicitly approved recreating only the two production workers. This
release adds the [explicit season-title parser](../decisions/2026-11-24-native-stage-labels-use-explicit-season-titles.md)
and retains the earlier [paid-pacing fix](./twitterapi-paid-pacing-rollout-2026-11-24.md).
The parser is shared by schedules, exact refresh and rich live observations.
There is no new HTTP request, migration, public field or frontend change.

On the clean release source, focused short race suites passed for ESPN, fixture
domain, API and fixture presentation. The immutable worker image build and
existing non-root scratch/Docker-socket permission smoke passed. The image build
timestamp is `2026-11-24T18:15:46Z`. No inference or billable search was run for
acceptance.

Compose used the canonical project directory and private configuration, with a
scoped worker-only override and `--no-deps --no-build --pull never
--force-recreate --timeout 75`. The fleet image remains
`found-footy-prod-twitter:942f2a212361689ad7d20ef7aea992302f821349`;
no new Twitter image is required by this worker-only release.

Both workers pass health and exact release/build-metric checks, with zero
restarts. Complete loaded-environment comparisons allow only runtime
`IMAGE_TAG` to change. Production `.env` is byte-identical to its pre-release
copy; 100 ms API admission remains configured. API, Twitter/VNC, both database
services, Garage, Temporal and its UI retain their container IDs, start times
and restart counts. API remains on `942f2a21`.

Owner-private recovery/configuration artifacts are under
`/tmp/found-footy-stage-rollout.VWAItC`; these contain secrets and must not be
printed or committed. No schedule was changed or manually triggered. No
historical row, candidate, share or object was repaired or deleted. Nothing was
pushed.

## Natural live acceptance

At 18:21:30 UTC, Galatasaray–Aston Villa `1649987`, native `401915300`, exposes
`league_round='League Phase'` in PostgreSQL and `round_label='League Phase'`
through REST. Its reader recovered on session generation three, `ready` with a
valid lease, fresh delivery at 18:21:25 UTC, first-half minute 36 and no recorded
failure. The user also confirmed the visible byline. This is natural production
decoding, not a SQL fill or a synthetic test.

## Existing-row limits and next acceptance

At that inspection, the six 20:00 UTC UCL fixtures remained in staging with blank
rounds: `1649988`–`1649993` (Arsenal–Dortmund, Como–AEK, Slovan–Betis,
Real Madrid–PSV, Leipzig–Lens and Manchester City–Napoli). They have no live
reader yet. Their exact fixture summaries supply `League Phase`; a fresh
`all/summary?event=401915295` check also verifies the actual schedule-refresh
route for Arsenal–Dortmund.

Temporal's last slow refresh started at 18:15 UTC, before deployment. Its next
normal execution is 18:30 UTC (13:30 Eastern). These rows are eligible for that
refresh. Recheck stored and REST labels afterward rather than claiming that
deploying code instantly backfilled all fixtures. Normal refresh publishes the
existing fixture invalidation; no consumer change is required.

Completed Nashville–Cincinnati `1649979`, native `401933731`, has verified
`Eastern Conference Playoffs - Round One` source text, but completed-row
protection deliberately excludes automatic repair. Any such write needs its own
exact approval. Liverpool–Manchester United `1649972`, native `401878755`, still
has no explicit matchweek in checked source resources. Do not invent one.
META-04 remains open for domestic matchweek sourcing.
