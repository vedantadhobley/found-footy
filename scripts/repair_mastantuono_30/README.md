# Mastantuono 30′ bounded repair

One-off SQL for the [FF-092 restoration plan](../../docs/design/proposals/mastantuono-30-restoration.md).
It is **not a migration**, an application feature, or a general repair tool.
After disposable-database rehearsal, the user approved the
[production repair and notification](../../docs/history/mastantuono-restoration-2026-09-12.md),
completed September 12 at 00:09–00:11 UTC. Do not rerun it as routine
maintenance; any further production operation requires new explicit approval.

## Contract

[`repair.sql`](./repair.sql) accepts only the recorded fixture/event, eight
accepted variants, four shares, 124 candidate outcomes and fourteen specified
candidate identities. It checks immutable observation ownership, current
credit, the original promoter, lineage, media keys/reclamation markers,
popularity, verification, compatibility rank and downstream completion.
The event's recorded update timestamp is pinned: re-audit instead of weakening
the guard if that row changes.

The SQL is disabled unless the current transaction explicitly sets
`found_footy.repair_approval` to `ff092-mastantuono-30`. This is an accident
guard, not evidence of user authorization. The caller must use a transaction,
set a 20-second statement timeout, execute the exact reviewed SQL on that same
connection, and commit only on success (`psql` must use `ON_ERROR_STOP=1`).
The SQL sets a five-second lock timeout and acquires the event lock first.

The operation changes two asset rows, one existing share and fourteen candidate
rows. It restores popularity 22/14, assigns compatibility rank 4 to the restored
share, and leaves the public read model to derive ranks 1/2. It preserves source
observations, duplicate verdict timestamps, replay detail and fixture ordering.
Only the original promoter's terminal verdict receives the repair timestamp.

Before/after full-row comparisons cover the fixture, all its events, downstream
rows, accepted assets, shares and candidates. Any unspecified change aborts the
transaction. A repeat against the complete post-state changes nothing; a
partial repair or changed post-state is rejected.

`FF092_REPAIR_VALIDATED` contains a bounded mutable-field before-image and the
repair timestamp. Save it with the incident, but **do not treat a NOTICE as
commit acknowledgement**. Require successful COMMIT and an independent read
of the expected post-state. `FF092_REPAIR_ALREADY_APPLIED` likewise requires
read-back before resuming a previously interrupted notification step.

## External checks and notification

SQL cannot prove current media presence or that Temporal has no active replay.
Before an approved production execution, verify both, re-HEAD the original B
key with separate approval, and confirm no retention/destruction operation can
reclaim this event. Null reclamation markers alone do not prove presence.

The SQL has no S3, Temporal, deployment, or NATS action. After a successful
commit, independently verify the authoritative event and publish the normal
enveloped `event.update` through the existing publisher. If publication fails,
retry the notification, not the accounting. A reconnect/refetch remains the
consumer recovery path; a successful producer call is not browser-delivery proof.

This restores the correct clip but does not hide the wrong first-goal keeper,
which remains rank 1. Existing cached media redirects can retain the previous
target until their cache lifetime expires; verify the repaired share with a
fresh uncached request and never log its signed redirect URL.

## Rehearsal

[`TestMastantuonoRestoration`](../../internal/infra/pg/video_restoration_test.go)
loads this exact SQL against the current schema using the existing capped
testcontainers helper. Its fixture retains the eight production identities,
metadata/counts and fourteen candidate preconditions. Hash samples, other
candidate URLs and nonessential fixture fields are synthetic; no media or
production connection is required.

Coverage includes success, default-disabled execution, retry/no-op, changed
post-state, removal, changed event, pending/extra downstream work, stale votes,
swapped observations, expanded/cyclic lineage, wrong storage keys, reclaimed
media, wrong promoter, wrong clock, compatibility-rank collision, missing
credit, event-lock contention and injected partial/unexpected writes.
Every rejected attempt compares complete before/after rows after rollback.
The repaired database is read through actual `LoadEventAssets`, `ResolveShare`
and `ListLiveForEvent` implementations, including the hidden singleton.

Run `TestMastantuonoRestoration` in the pinned Go test container described by
the [testing ledger](../../docs/testing.md#tier-2--adapter-integration-testcontainers),
or use the repository's Docker-backed `make test`. No shared dev or production
database is used. A repeated SQL execution models resumption after lost commit
acknowledgement or an unsent notification; the test does not publish on NATS.
