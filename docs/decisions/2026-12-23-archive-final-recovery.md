# Recover a missed regulation whistle without rewriting match history

**December 23, 2026 · accepted in source, not deployed.** Extends
[expired-topic revalidation](./2026-12-21-espn-terminal-revalidation.md)
for [two observed failure modes](../todo.md#aud-provider-espn--migrate-the-primary-football-provider).

## Corroboration, not event editing

At the site/Core join only, a type 97 own goal may name a `scorer` from
the other participating side. A type 93 dismissal may name a `carded`
player from the credited side. Apply the existing identity checks first.
Do not change live role decoding, classify every card as a dismissal, or
infer a second yellow from the role.

The archive may spell an identified scorer or assist differently. Both
names must be present and the nonempty player and team IDs must agree.
Untracked rows may shift absolute positions in the play list only if
every tracked play has an ordered position in both lists and the relative
order stays identical. Keep the accepted names and positions in the
snapshot used for reconciliation. Hash the original receipt for retry
identity. All other incident facts still have to match.

## First final via HTTP

The existing reader can investigate a fresh Fastcast RC 404 after an earlier
protocol failure. The previous reason does not prove another 404. Require an
active second half at 90+ and no canonical poll for six hours. Storage
independently requires at least six hours without progress, a boundary
warning and unavailability of that age. Time alone cannot prove full time.
Only a matching regulation final can supply this missing transition. No
shootouts, score repairs, new incidents, permission overrides or extra jobs.

Start grace at database receipt. The ordinary owner projects the final,
then the reader parks. A crash before projection can resume a recorded
regulation-final episode with fresh evidence. Retirement still needs
post-grace validation under trusted health and the ordinary completion gates.
The first observation and grace timestamps are real, not backdated.

Use the previously unused nullable fixture `last_activity_at` as a lifecycle
override for this archive-only first final. Store activation; the existing
read-time maximum over surviving events still applies. Clear it on live
resumption. Neither the repair nor retirement should bump a historical match.
Deploy the API before the workers. No database migration, frontend change
or manual fixture update is required.
