# ESPN storage schema migration — November 19, 2026

**Disposition:** the separately approved production schema migration committed
at 06:30:37–06:30:38 UTC. No reviewed ESPN binding, authority, reader, runtime
setting or schedule was enabled. Both old workers remain stopped; the old API
and Twitter service remain online. The [cutover ledger](./football-source-cutover.md)
owns the remaining separately approved operations.

## Exact migration unit

Used the existing candidate `483ed7fb676074be99c06ecb6b07a48cffa82536`, image ID
`sha256:abe138414ed3ff4c20705422d3f23d30ba29926dcfeebc161173b6b557da16b0`,
with `/usr/local/bin/migrate` as its only entrypoint. This avoided rebuilding a
different documentation-only HEAD or starting a worker. The one-shot container
used the existing production network/config, a 1 GiB cap, two CPUs, read-only
root, no additional capabilities, and bounded lock/statement waits. It exited zero
and was removed; its full log and terminal result were retained.

The existing seventeen ledger rows matched the immutable source. These ten
pending files then committed together in the runner's existing transaction:

- `20261107_01_add_football_source_storage`
- `20261107_02_add_canonical_football_identities`
- `20261109_01_import_native_fixtures`
- `20261115_01_add_native_incident_evidence`
- `20261116_01_preserve_source_recovery_controls`
- `20261116_02_preserve_source_terminal_episode`
- `20261116_03_native_source_health`
- `20261116_04_native_ingestion`
- `20261117_01_recover_source_access`
- `20261117_02_reviewed_football_cutover`

Final required-object verification passed, with ledger head
`20261117_02_reviewed_football_cutover` and schema hash
`475f247e0afd0a9a0aa7a8fd42766f709f658ee53fe49da2457a137ff2a1b11d`.
The migration creates native storage and constraints, registers existing legacy
identities and stamps legacy fixture origin; it is not the ESPN crosswalk apply
or a provider cutover.

## Recovery and preflight

Before mutation, an owner-only custom-format PostgreSQL dump completed at
06:23:08–06:23:11 UTC. It is 113,703,758 bytes, SHA-256
`1bac7c44a6a4f23e0d249de0a73609b71ebd71ed6356559a71fca9af14f8eea0`.
It preserves the application database, not cluster roles/config or Garage bytes.
Its contents include private application state and must never be printed or
committed.

The full dump restored into a private, capped disposable PostgreSQL database.
The real candidate applied the same pending chain there, and before/after
historical fingerprints and media counts matched. Restore/rehearsal completed
at 06:26:35–06:26:47 UTC, then only that disposable database, volume and network
were removed. Unlike the earlier projected cutover rehearsal, this tested the
actual old-schema application database through the complete pending suffix.

Read-only checks found no invalid legacy parent/actor IDs, clocks, natural keys,
colliding native objects or incompatible recorded checksums. Both production
workers were stopped and the three source schedules remained paused/unbuffered.

The unpaused Twitter-maintenance schedule had queued its 06:17 run. Authoritative
history contained only execution-start and workflow-task-scheduled events: no
workflow task or activity had executed. The first precheck stopped before any
DDL because it required an entirely empty running list. After inspecting that
exact run, the guard accepted only this known never-executed shared-maintenance
run; any source execution, unknown run or started task still blocked mutation.
Nothing canceled, reset, paused or advanced maintenance. It remains queued for
the replacement workers and does not represent executing source work.

## Verified production result

- Legacy registry backfill preserved numeric identity: 412 teams, 2,653 players
  and 30 competitions, with matching API-Football references and priorities.
- The fixture allocator was seeded at retained maximum ID 1,649,958.
- All 1,311 fixture and 4,633 event rows retained their original-column
  fingerprints. New origin/source/period metadata was excluded from those
  comparisons, not from storage verification.
- Media counts, audit count and downstream checklist count were unchanged.
- Every fixture retains API-Football origin; existing event UUIDs, natural keys,
  clocks and actor values remain unchanged.
- ESPN entity/fixture references, authorities, reader state, occurrences and
  membership caches are empty. The one pristine source-health row is a schema
  default, not a successful live observation.
- API health passes and its fixture snapshot is byte-identical before/after.
  No application process was recreated and source schedules remain paused.

The old API's explicit legacy column reads remain compatible while no native
rows are created. **Do not restart the old API or old workers against this new
schema:** their startup checks expect the old ledger/hash. The coherent candidate
release must precede native writes; rollback requires a reviewed recovery plan,
not bypassing verification or toggling the provider.

## Evidence and next boundary

The owner-only dump, checksum, restore/migration logs, scoped SQL, before/after
fingerprints and final ledger/backfill proof are retained under
`data/found-footy/provider-cutover-review-2026-11-18/schema-migration-2026-11-19/`,
with hashes and owner-only permissions. Real dotenv values were not copied.

The next guarded operation is a fresh production preview and separately approved
version-2 binding/never-played transfer batch. Its transfer headers and token
must be refreshed; the old rehearsal token and stale observations are not apply
authority. Native runtime selection, application release and schedule enablement
remain separate from this schema operation.
