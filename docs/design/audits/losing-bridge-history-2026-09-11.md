# Historical losing-bridge impact and recovery triage — 2026-09-11

## Disposition

The read-only FF-092 retrospective found **15 incumbent retirements across
11 events**, corroborated by completed-placement logs and retained direct
supersession edges. Each recorded loser fails both current dHash routes
against the incumbent onto which it was retired. The new losing-candidate
policy would preserve those incumbents **at those placement steps**.

This is not a claim that 15 unique goals were lost, or that a full replay
would end with 15 additional public clips. Later winning placements, false
negative matches, category scoping, and popularity visibility still matter.
The deployed change leaves winning-candidate policy unchanged. See the
[decision](../../decisions/2026-09-11-losing-candidates-preserve-existing-keepers.md)
and [FF-092](../../todo.md#ff-092--losing-bridge-retires-a-kept-clip-that-the-winner-does-not-match).

Four additional nonmatching edges across two older events have only retained
lineage evidence. Do not count those as command-confirmed FF-092 occurrences.
No production data, workflow, share, object, or configuration was changed.
No video bytes were downloaded.

**Later recovery:** the [separately approved Mastantuono 30′ repair](../../history/mastantuono-restoration-2026-09-12.md)
restored its original share and fourteen credits, with API and public SSE
verification. The audit counts below describe the pre-repair snapshot; no
other historical case was changed.

## Scope and method

The September 11 export contains 3,015 retained assets across 876 events,
starting August 15. It includes 1,300 direct supersession edges. Separately,
510 shares across 265 events are currently `superseded`; most are legitimate
upgrades and must not be counted as this bug.

1. Export asset IDs, same-event lineage, exact big-endian uint64 fingerprints,
   metadata, share state, reclamation markers, and immutable observation counts
   in `BEGIN READ ONLY` with a statement timeout. No object credentials or
   signed URLs are included.
2. Re-run the actual Go `BestAlignment`/hash-version contract offline for every
   direct edge: primary Hamming 12 / 30 samples / 3 misses and sustained
   Hamming 16 / 50 samples / 5 misses. There are 19 nonmatches, with no mixed
   hash versions. All 19 have former public shares.
3. Inspect all 12 available Temporal event histories: 164 successful atomic
   placements, including 133 losing placements. Two losing commands supplied
   other incumbents in `LoserAssetIDs`: Mastantuono 29′ and 30′. Both completed
   without an event-removal result.
4. Query retained worker logs for passed placements with `winner_created=false`
   and `losers>0`. Fourteen records describe 15 retirements across 11 events.
   Join by event and winner to the nonmatching edges; retirement counts agree
   exactly. All winners predate the entire 22–40 ms placement call, ruling out
   a new-winner insertion whose retry merely returned `WinnerCreated=false`.
5. For newer retained variants, correlate a former promoted candidate's
   supersession timestamp with a duplicate candidate's outcome timestamp in
   the same transaction. Five retirement edges across four events have this
   additional proof. Their incoming variant directly matches both incumbents;
   the incumbents do not match each other.
6. Compare flagged originals with current same-category active roots. These
   are direct-match checks, not proof of full coverage or semantic correctness.

### Evidence retention and log format

The live Temporal namespace retains completed histories for **24 hours**;
history and visibility archival are disabled. Older complete command streams
cannot be recovered from Temporal. PostgreSQL lineage remains available.

Loki supplied the older corroboration. Temporal workflow messages use text
logging, so filtering on a JSON `action` label returned no evidence even for
the known incident. The successful read-only query was:

```logql
{container=~"found-footy-prod-worker.*"}
  |= "winner_created"
  |~ "winner_created[\"=: ]+false"
  |~ "losers[\"=: ]+[1-9]"
```

The query covered August 15 through September 11 at 22:03:17 UTC, returned
14 entries below its 1,000-entry limit, and scanned about 2.1 million lines.
Use the timestamp inside the log line for chronology: the Loki entry timestamp
can precede the actual placement completion. No conclusion of absence is made
for older compatibility-path executions that did not emit this measurement.

## Corroborated affected events

“Later match” means at least one current same-category active root directly
matches the retired original. It does not establish substitutability.
“Unreclaimed” is the SQL marker, **not a verified object-existence result**.
The approved [HEAD follow-up](#original-object-head-results--2247-utc) below
found seven missing originals despite that marker being null.

| Fixture / event | Retired shares | SQL media state | Later direct match |
|---|---|---|---|
| Bayern–Stuttgart, Olise 55′, Aug 28 | `s_47b2c278041b`, `s_9898dc4eac4b` | Both unreclaimed | None |
| Palace–City, Donnarumma 56′ own goal, Aug 28 | `s_a1e34431ede2` | Unreclaimed | None |
| Lille–PSG, Marquinhos 90+5′, Aug 28 | `s_0c7688aae8c0` | Unreclaimed | Present |
| Liverpool–Forest, Víctor Muñoz 82′, Aug 29 | `s_176e36377e24`, `s_81fd1fd6aad6` | Both unreclaimed | Present |
| Leeds–Brentford, Schade 41′, Aug 30 | `s_5951cc323d40` | Unreclaimed | None |
| Barcelona–Rayo, Raphinha 19′, Aug 31 | `s_2f1d2e72fd1e` | Reclaimed | Present |
| Barcelona–Rayo, Lejeune 51′, Aug 31 | `s_92b5d3d7e553`, `s_7d3ba30fb501` | Both reclaimed | Present |
| Betis–Madrid, Troy Parrott 81′, Sep 4 | `s_255e5cdc894c`, `s_382b67336670` | Both unreclaimed | Present |
| Everton–United, Maitland-Niles 90+6′, Sep 6 | `s_19a9f2fb7ea2` | Unreclaimed | None |
| Venezia–Fiorentina, Mastantuono 29′, Sep 11 | `s_1bd84021b5d5` | Unreclaimed | Present |
| Venezia–Fiorentina, Mastantuono 30′, Sep 11 | `s_1b640c847760` | Unreclaimed | None |

The earlier Donnarumma report is therefore not merely a search-query concern:
the August 28 20:36:00 UTC placement log records an existing winner retiring
one incumbent, and the corresponding original/replacement hashes do not match.
This establishes the invalid retirement mechanism; it does not independently
re-validate either clip's visual event identity.

The two Mastantuono commands use the same incoming MD5
`bf1f217e900aba00b75d0575b2235ad4` in separate event scopes. The 30′ removal
left no direct matching live keeper. The 29′ event later selected a keeper
that directly matches its retired cut. Do not treat their current impacts
as identical. See the [original incident](./mastantuono-bridge-removal-2026-09-11.md).

### Older lineage-only cases

- Atlético–Villarreal, Le Normand 76′, August 23:
  `s_9121fc7bd578`.
- Elche–Barcelona, Raphinha 14′, August 23:
  `s_9494bb05bf8a`, `s_a3700e2b4192`, `s_d6b7f3027e9b`.

All four fail both routes against their direct recorded replacements. All
four are marked reclaimed. The original incoming bridge and its commands are
not retained, so keep the causal classification narrower than the newer cases.

## Recovery priority and constraints

Twelve of the 19 flagged originals are not marked reclaimed. Six originals
across five events also lack any direct match among current same-category
active roots. This is a review queue, not authorization to restore all six:

| Priority | Event / original | Recovery consideration |
|---|---|---|
| First | Mastantuono 30′ — `s_1b640c847760` | User-confirmed correct second-goal cut; original object exists at the expected size. Exact commands and retained variant attribution support a bounded repair plan. |
| Missing original | Donnarumma 56′ — `s_a1e34431ede2` | Matches the earlier user report, but its original Garage key returns 404. A share-only repair cannot recover it. |
| Missing originals | Olise 55′ — two shares above | Both original keys return 404. No source or backup recovery was attempted. |
| Missing original | Schade 41′ — `s_5951cc323d40` | Original key returns 404; retained hashes and metadata are not recoverable media bytes. |
| Low immediate display benefit | Maitland-Niles 90+6′ — `s_19a9f2fb7ea2` | Object exists at the expected size, but this unverified singleton would still be hidden by FF-078 behind the strong unverified keeper. |

### Original-object HEAD results — 22:47 UTC

The user explicitly approved existence/size checks for the twelve originals
not marked reclaimed. A fresh read-only query resolved their exact stored
bucket/key and expected size; all remained `superseded`, with null reclamation
markers. At 22:47:31 UTC, twelve authenticated S3 HEAD requests returned:

| Original | Share | HTTP status | Object bytes / expected bytes |
|---|---|---|---:|
| Mastantuono 30′ | `s_1b640c847760` | 200 | 2,148,500 / 2,148,500 |
| Mastantuono 29′ | `s_1bd84021b5d5` | 200 | 2,148,500 / 2,148,500 |
| Maitland-Niles 90+6′ | `s_19a9f2fb7ea2` | 200 | 1,556,401 / 1,556,401 |
| Troy Parrott 81′ | `s_255e5cdc894c` | 200 | 989,438 / 989,438 |
| Troy Parrott 81′ | `s_382b67336670` | 200 | 1,182,153 / 1,182,153 |
| Donnarumma 56′ | `s_a1e34431ede2` | 404 | — / 6,119,051 |
| Olise 55′ | `s_47b2c278041b` | 404 | — / 1,085,161 |
| Olise 55′ | `s_9898dc4eac4b` | 404 | — / 1,072,701 |
| Schade 41′ | `s_5951cc323d40` | 404 | — / 1,451,014 |
| Víctor Muñoz 82′ | `s_176e36377e24` | 404 | — / 2,649,445 |
| Víctor Muñoz 82′ | `s_81fd1fd6aad6` | 404 | — / 2,922,517 |
| Marquinhos 90+5′ | `s_0c7688aae8c0` | 404 | — / 6,258,168 |

All twelve requests completed with 200 or 404; there were no ambiguous
authentication/transport outcomes or size mismatches. Five originals are
present and seven are missing. HEAD verifies existence and size, **not content
checksums or visual correctness**. The seven already-marked-reclaimed objects
were outside this approval and were not probed.

The script used the existing Twitter container's S3 credentials in memory,
with a 64 MiB Node heap limit, sequential requests and eight-second socket
timeouts. It accepted only the twelve allowlisted original asset IDs, sent
only HEAD, followed no redirects, and emitted no credentials or signed URLs.
No video bytes, service restarts, SQL writes, object mutations, or repairs
were involved. Its exit code 2 reports that not all targets were present;
the twelve per-object results and summary prove the inspection completed.

The seven missing files all belong to August 28–30 placements. The code before
`3548d0f` deleted superseded objects without a reclamation marker; migration
`20260830_01_separate_retention_lifecycles.sql` later added a nullable marker
without backfilling those historic deletions. `586ef80` subsequently removed
immediate loser-object deletion from atomic placement. The missing objects are
therefore consistent with the old cleanup policy, not evidence of deletion
during this audit or of a new FF-092 regression. Exact historical delete
acknowledgements were not inspected.

Mastantuono 30′ remains the first useful restoration candidate. The other
present Mastantuono/Parrott originals already have direct matching live roots;
Maitland-Niles has the visibility limit above. Do not equate five present files
with five necessary public restorations.

### Mastantuono attribution preview

The correct root `3da095d5-23eb-5c83-ac6f-90b9037e17ad` has nine immutable
exact observations. Its retained descendant
`b170b61c-38a9-545f-9a2d-29477869d886` contributes five more. Cutting only the
invalid B→A edge and resolving existing observations therefore gives the
correct B subtree **14 votes**, leaving A **22**, instead of A's current 36.
The stored retired popularity of six is stale historical state, not the
correct restored aggregate.

This is a static accounting preview, not a full counterfactual workflow replay.
Reactivating B also would not remove the wrong first-goal A, which would still
rank above B. Adjacent-event admission is FF-003; any removal of wrong footage
needs its own explicit policy/repair scope. Do not silently merge that action
into FF-092 lineage repair.

The [bounded restoration plan](../proposals/mastantuono-30-restoration.md)
now records the exact original promotion, candidate-credit corrections,
compatibility-rank collision, alias recovery, transaction guards and
post-commit notification. Its September 11 23:06 UTC SELECT-only preview
confirmed the 22/14 public ordering and conserved 37 total accepted votes.
That preview executed no production repair or notification. The later
approved execution is linked in the disposition above.

### Required checks before any repair

1. Check the **original asset key**, not its public share redirect. The media
   endpoint follows supersession to the current root; a 302 for the old share
   cannot prove that its original bytes still exist.
2. Verify object existence/size using metadata-only S3 HEAD, then obtain
   separate approval for any media export needed for human review. This step
   completed for the twelve approved originals in the follow-up above, after
   an initial automatic-review block. No original-media download was performed.
3. Reconstruct the affected descendant subtree and candidate credits. Earlier
   records lacking `observed_asset_id` do not have the same exact attribution
   proof as the newer Mastantuono case. Do not assign guessed votes.
4. Calculate current public visibility after repair. Retention, a remaining
   matching keeper, or FF-078 may make restoration invisible or unnecessary.
5. Seek explicit approval for a bounded, event-locked repair of root, share,
   credit, popularity and aliases, with post-commit event invalidation. Do not
   reset production discovery or merely flip `video_shares.state`.

Seven originals are already marked reclaimed. This audit did not inspect
backups or re-download source tweets; no recovery claim is made for them.

## Reproduction evidence

Ignored local evidence is under `scratch-audit-2026-09-11/ff092-history/`:

- `assets.sql` / `assets.ndjson`: read-only snapshot and metadata/hash export.
- `coincident.sql` / `coincident.ndjson`: five same-transaction edge proofs.
- Twelve run-ID JSON files: complete available Temporal event histories.
- `loki-losing-raw.json`: the 14 corroborating text log entries.
- `probe.go` / `report.ndjson`: network-disabled, 3 GiB / 2 CPU execution of
  the real Go matcher, category checks and command scanner; `AUDIT_COMPLETE`.
- `summarize.js` / `cases.json`: incumbent-age/retry guard, exact per-winner
  log/edge cardinality checks, and sorted case manifest from before HEAD checks.
- `head-targets.sql` / `head-targets.ndjson`: exact approved original keys
  resolved read-only from SQL for the follow-up.
- `head-originals.js` / `head-results.ndjson`: allowlisted metadata-only probe,
  all twelve results, and the five-present summary.

Snapshot SHA-256:

```text
assets.ndjson     d46ca1c49db95aa7a180eadf7aeb854c9f84fd48aa7d07fc94c3efe2d9371c7f
coincident.ndjson 8d13736cc8eda52edcfe76c9d664d583497c8ee30fbf9fda2b883812da943892
loki-losing-raw   796bfa06501ab289d961adf15b87a49bbecc7a76ade8cecf831bba3c366d6296
head-targets     8a30a4f5b902ab55f3775ebc716c8e4657653d346e6e1c5ad2125bce30e41490
head-results     9540960b988871cfdf9483e94a2b6d1983ecf2abc7d2929f0be420c0c072676a
```

The diagnostic source has no production write path. The audit changes only
local evidence and documentation; no runtime implementation was changed.

## Operational follow-up

Garage CLI help unexpectedly rendered configured token values in tool output.
They were not copied into this evidence or documentation, and no credentials
were changed. Treat credential rotation as a separate explicitly approved
operation; avoid unfiltered Garage help in a credential-bearing environment.
