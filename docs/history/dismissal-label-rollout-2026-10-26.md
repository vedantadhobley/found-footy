# Explicit dismissal-label rollout — October 26 UTC

## Release

User-approved application release
`af7934f820a6e15f91218ca4338a2d01439659a0` completed at 08:29:12 UTC.
The two workers, API and static Twitter service all reported that immutable
release identity. The normal `make deploy-prod` path recreated only these
application services; schema, durable infrastructure and frontend were unchanged.

The [dismissal-label decision](../decisions/2026-10-26-dismissal-labels-require-explicit-provider-detail.md)
defines explicit combined-card support, unchanged generic-red labels, companion
coalescing, attribution preservation and worker rollback limits.

## Validation and acceptance

- No active fixtures, running discovery workflows or event browsers before
  rollout; the next staged kickoff was 16:00 UTC.
- Only the dismissal slice entered the clean release checkout. Pending Twitter
  and ESPN work remained outside the built source.
- Secret, formatting, module, vet, lint and short-test gates passed. The worktree
  tooling test needed the shared Git directory mounted read-only inside its
  disposable container; this did not change source or production.
- The focused real-PostgreSQL identity/lifecycle regression passed in 3.134 s.
- Non-root image permissions and all four runtime release identities passed.
- API/worker health, zero application restarts, healthy idle Twitter and new
  workflow/vision pollers passed after rollout.
- Direct production event reads for Gueye, Elliott and Prass retained
  `kind: red_card`, generic `detail: red card` and label `Red Card`.

No historical backfill or synthetic production event was created. A naturally
reported `Yellow-Red Card` still needs live presentation validation; documented
wire parsing, persistence, presentation and reconciliation have regression
coverage. No new frontend contract or deployment is required.
