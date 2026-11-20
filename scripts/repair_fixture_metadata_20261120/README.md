# November 20 fixture metadata repair

One completed, explicitly approved production data repair. This is not a
migration, scheduled task or generic metadata editor. Its approval is consumed;
any further production apply or publication needs new approval.

The [operation record](../../docs/operations/espn-resume-preparation-2026-11-20.md#metadata-data-repair)
records the 34 restored rounds, 20 acquired countries and observed results.
Exact inputs, before/after rows, source evidence and checksums are private under
`data/found-footy/provider-cutover-review-2026-11-18/metadata-data-repair-2026-11-20/`.

## Database boundary

`repair.sql` accepts the pinned `repair_input` JSON and
`expected_input_sha256` psql parameters. It requires operation
`ff-metadata-20261120`, 54 unique fixtures, 34 round patches and 20 country
patches. It takes the application's sorted fixture advisory/row locks, validates
canonical parents/season/origin/current ESPN references and refuses any field
that is neither empty nor already equal to the reviewed value.

Only `league_round` and `league_country` change, plus the normal `updated_at`
trigger. Every other target-row field must match its before image. Protected
fingerprints cover other fixtures and the targets' events, media, candidates,
source state/references and audit count. Any mismatch rolls back. The normal
application audit vocabulary has no generic metadata-repair receipt; this
operation retains its exact private receipt instead of inventing a lifecycle
event or adding a table. No existing audit row is changed.

The exact transaction passed against an isolated current-schema PostgreSQL
instance seeded with the reviewed rows and protected test data. First apply
changed 34/20; retry changed zero; an incorrect input hash was rejected. The
disposable database used tmpfs and was removed after verification.

Require successful COMMIT and independent read-back, not merely printed
pre-COMMIT output. A lost acknowledgement does not justify a blind retry.

## Notification boundary

`notify.go` is an explicitly compiled, build-ignored operator helper using the
normal typed publisher. Both modes require a regular, bounded, strictly decoded
manifest with the operation and 54 unique positive `fixture_ids`, plus its exact
`--expected-sha256`.

`--check` only connects/flushes. `--publish-approved` emits one normal
`fixture.update` batch and requires the exact broker envelope/ID list within a
fixed bound. It skips unrelated messages and never automatically republishes
after an uncertain send. It cannot access PostgreSQL or Garage. Broker receipt
proves publication, not rendering in an already-open browser.
