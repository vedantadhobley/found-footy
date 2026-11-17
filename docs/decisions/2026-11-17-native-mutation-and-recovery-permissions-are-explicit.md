# Native mutation and access-recovery permissions are explicit

**Date:** November 17, 2026. **State:** local implementation; not production
enablement, authority transfer or permission to change deployed settings.

## Runtime mutations

Replace the two hardcoded false caps with one default-off
`ESPN_MUTATIONS_ENABLED`. Resolve it once when composing the native worker and
use that permission for both reader delivery credit and canonical reconciliation.
Enabled permission requires `PROVIDER_INTEGRITY_MODE=enforce`; shadow remains
valid with the cap off, but cannot silently authorize destructive work.

This setting permits the existing policy; it does not prove source trust.
Only ready delivery can earn credit. SQL still intersects stored/current
permission with current trusted applied health, live authority/session/lease,
qualified continuous evidence and completion obligations. Default confirmation,
removal/correction windows, terminal grace and public recency do not change.

The cap governs native semantic replacement/removal, fixture regressions and
terminal retirement. It does not disable recovery of already-committed cleanup
or turn positive additions into source-wide blocking work. No extra scheduler,
reader service or provider request is introduced.

## Reviewed access recovery

Keep acquisition refusal sticky across automatic retries, reader replacement
and ordinary owner assurance. Add an explicit database-only, dry-run-first
operator command for a refusal whose cause the operator has reviewed.

Apply requires an exact observed-state token and stable operation UUID. Under
the existing health/fixture locks, revoke the old reader generation and
eligibility, clear the refusal, reset unfinished qualification and commit a
typed audit together. Preserve authority, route, normalized revision, accepted
events, tweet cutoffs, health causes, terminal evidence and any Retry-After.
An old command must not clear a newer refusal; retrying a committed operation
returns its receipt rather than another reset.

`last_failure` remains historical source evidence, while `access_refused` owns
the current admission ban. Relax the constraint tying a historical access error
to an active ban, retaining the requirement for reader history and the other
recovery checks. A partial unique operation index on the existing `event_log`
enforces idempotency without a new table or column. Do not relabel the old error
to HTTP/canceled or erase a still-active source delay merely to satisfy a check.

The command makes no upstream probe and clears no semantic-health restriction.
It does not force-cancel or restart a Temporal owner. Normal drain and existing
watchdog assurance recover acquisition when the remaining hold permits it.
Production apply, schema migration and source enablement each retain their
explicit approval gates.
