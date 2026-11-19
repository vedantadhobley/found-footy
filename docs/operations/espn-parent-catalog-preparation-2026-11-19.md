# ESPN parent-catalog preparation — November 19, 2026

**Disposition:** reviewed inputs, candidate images and isolated rehearsal passed;
not deployed or applied to production. This extends the earlier
[image preparation](./espn-release-preparation-2026-11-19.md) and implements the
[independent-parent decision](../decisions/2026-11-19-cutover-binds-independent-parent-catalogs.md).
The [cutover runbook](./football-source-cutover.md) owns production actions and
their separate approval gates.

## Reviewed identities

The proposed version-2 manifest contains 216 one-to-one team pairs, 27 competition
pairs and the same 64 retained fixtures. All current 192 tracked teams are
covered; their canonical IDs, seed leagues and source season agree with the
current cache. Each declared canonical parent exists in the read-only legacy
inventory that the additive migration will register. No source ID was inferred
from a canonical number or competition priority.

Team evidence combines retained oriented match headers, eight raw membership
rosters, and two bounded fresh team-metadata GETs for Porto and Bodø/Glimt.
Raw content hashes were verified. The 23 remaining membership-name cases were
reviewed explicitly, including Houston Dynamo / Houston Dynamo FC and Los Angeles
FC / LAFC. Seed context distinguishes national membership from club rosters;
placeholder legacy `is_national` values were not treated as authoritative proof.
This is identity review, not user approval to write production mappings.

Beyond the fixture window's eleven competitions, retained evidence verifies the
six previously identified omissions. A check of the other retained competitions
also verifies ten distinct source identities: Gulf Cup, German Cup, Coppa Italia,
US Open Cup, French/English/German super cups, club friendlies, Leagues Cup and
Campeones Cup. Ten bounded metadata GETs corroborated those additions against
canonical country and fixture context. The inert priority proposal now includes
these routes; existing stored priorities are not changed by binding.

Three retained competitions remain unmapped: Turkish Cup, Canadian Championship
and Kirin Cup. No distinct supported route was verified for them. Kirin Cup must
not be bound to generic international friendlies, which already map to a different
canonical competition. These are explicit coverage/semantic gaps, not guessed
crosswalks.

**Completeness boundary:** this covers all available reviewed pairs, not all
historical entities. The legacy inventory contains 412 team IDs; 196 have no
reviewed ESPN crosswalk here. All selected membership teams and current fixture
participants are covered. A later source-unknown historical opponent can still
take normal native allocation unless its identity is reviewed and bound first.
The operator cannot prove sporting equivalence from names or make that risk
disappear. Do not call this an exhaustive historical crosswalk.

## Fresh fixture and database evidence

Read-only production snapshots at 04:49–04:52 UTC retain 38 staged fixtures and
no active fixture or current downstream debt. The next staged kickoff is November
20 at 00:30 UTC. The fixture projection differs from the November 18 review only
in 38 `updated_at`/`last_polled_at` pairs, not football facts.

The existing finite helper, compiled against the candidate source, refreshed all
64 source headers at 04:53:37–04:53:42 UTC. All source participant/competition
identities and kickoffs agree with the reviewed candidates. Twenty-six are
finished and 38 remain never-played scheduled fixtures. These are finite header
checks, not a recording campaign or a live runtime acceptance.

The real candidate operator then passed preview, atomic apply and lost-response
retry at 04:57:10–04:57:15 UTC on a private disposable PostgreSQL projection:

- Preview made no changes and included every declared parent and fixture.
- Apply bound 216 teams, 27 competitions and 64 fixtures, with 38 reviewed
  never-played authorities and one global receipt.
- Registry counts, every allocator value and fixture rows were unchanged.
- Retry returned the original receipt and made no additional change.
- No reader, workflow, source request, media operation or public update started.

The projection includes real fixture metadata and the complete legacy parent-ID
inventory, not production event/media/workflow history. It is not a backup or a
complete old-schema production upgrade rehearsal. The first disposable attempt
correctly refused an uninitialized baseline; supplying the required fresh-install
schema fixed the harness without an application change. Both terminal results
were retained. Only the disposable stack and its private network were removed.

The proposed transfer observations and rehearsal token are not production apply
authority. Refresh transfer evidence, drain writers and obtain a new token after
the separately approved production migration. The fifteen-minute transfer TTL
still applies; parent identity evidence does not acquire that short TTL.

## Candidate images

Frozen source is `483ed7fb676074be99c06ecb6b07a48cffa82536`, tree
`443111b09c8d00290e1a15953ca5ae5df2b1ce05`, baked at
`2026-11-19T04:48:32Z`. All tags use that full source SHA; later documentation
commits do not change their identity. Nothing was registry-published.

| Image repository | Local image ID |
|---|---|
| `found-footy-worker` | `sha256:abe138414ed3ff4c20705422d3f23d30ba29926dcfeebc161173b6b557da16b0` |
| `found-footy-api` | `sha256:74ed500f877524a5f12b5a325c01c5511e55ddc179a4a954af7949a4997095db` |
| `found-footy-prod-twitter` | `sha256:0a4b6f646efdfe4961e426ecdf5c7ea1e9445b139776ac4aec23785312893948` |
| `found-footy-prod-twitter-vnc` | `sha256:acba8f1ff840d003438bce862bba78fcd150838c700aeedbb508122f488b5bc5` |

Four binary build identities and both operator versions agree. Capped offline
checks passed for non-root permissions, synthetic storage replacement/cleanup
and H.264 encoding. Both built operators reject version 1 before configuration
and accept version 2 before deliberately invalid database configuration. No
production credentials or dependencies were supplied to those image checks.
The frozen application's config-only parser also accepts the expanded inert
27-route/eight-seed proposal: shadow/mutations-off and enforce/mutations-on pass;
shadow/mutations-on is rejected. Synthetic dependency values and network isolation
ensure this constructs no adapters or runtime connections.

Production remains on `4a45e2a`; both old workers are still running. Final
read-only inspection confirms the three legacy source schedules remain paused
with no buffered/running actions and Twitter maintenance remains unpaused. No
production schema, binding, runtime setting, container or credential changed.
Worker drain, migration, actual binding apply, coherent release and native
schedule enablement remain separate approved operations. Existing browser tabs
must still load the already-deployed nullable consumer before source cutover.

**Subsequent operation:** the [current rollout ledger](./football-source-cutover.md#current-production-rollout)
records the approved clean stop of both old workers at 06:09:30 UTC. This later
drain is not a deployment of these images or an application of the manifest.

## Private evidence

Manifests, source receipts/bodies, review helpers, canonical snapshots, image
metadata/check results and both rehearsal results are retained under
`data/found-footy/provider-cutover-review-2026-11-18/parent-catalog-v2-2026-11-19/`,
with hashes. Source checkouts, compiled helpers, real dotenv values and copied
application binaries are excluded. The earlier manifests, images and rehearsal
remain unchanged historical evidence; do not use their version-1 inputs for apply.
