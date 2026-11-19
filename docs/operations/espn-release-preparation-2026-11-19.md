# ESPN release preparation — November 19, 2026

**Disposition:** immutable images built and isolated checks passed; not deployed
or cleared for source enablement. Production remains on `4a45e2a`. Its three
legacy source schedules remain paused under the earlier approval; both old
workers still run. No production configuration, schema, binding or container
lifecycle changed in this preparation step.

## Candidate identity

All four Compose builds used frozen Git source
`7dcc4fcf2c558744dc8eb8e1665bf7a37a12b543`, tree
`e76c77d6fdcfe2d6638da29dadaff47311325fe2`, and one baked timestamp,
`2026-11-19T03:23:59Z`. The image tag is that full source SHA. A build-only
context overlay selected a clean Git archive, excluding private ignored files;
it was not used to start production. Images remain local, not registry-published.

| Image repository | Docker image ID |
|---|---|
| `found-footy-worker` | `sha256:56dec8ce0c23d733ca61ea1dfb13693ec4b1270d0f0b5039b147186adaa27b9b` |
| `found-footy-api` | `sha256:ec9b18bbcbb372182005e3652960388ac4e55a6f81f28aadf9efae4756c1fec1` |
| `found-footy-prod-twitter` | `sha256:d7c93806e3d612d94d9e3777a20e27f15e9b1e08197f38d6ef7b19827d252402` |
| `found-footy-prod-twitter-vnc` | `sha256:78e6b8a772002f6d0bfab6e753b16feb919e7dd1b9e9dd7cc0020301575fd99a` |

The images are source-capable, not source-selected: the provider and native
mutation permissions remain runtime settings. This record's later documentation
commit is not another built image revision.

## Validation

- Compose declarations validated without starting services. No non-document
  source changed since the full integration gate at `b895cdbc`; the current
  clean revision also passed its normal commit gates.
- Extracted build metadata confirms the exact source SHA and timestamp in all
  four application binaries. Worker/API operator version output agrees.
- The existing non-root permission smoke passed for Docker socket access and
  scratch writes. The existing isolated Compose storage smoke passed with
  synthetic cookies, no browser/source access, correct profile replacement and
  cleanup of its own resources. Headless metadata declares no implicit volume.
- A capped, offline worker container encoded and probed a synthetic H.264 clip
  under its actual non-root runtime user.
- A config-only helper used the frozen application's real worker parser. The
  inert eight-seed proposal validates without paid-source settings. Staged
  shadow/mutations-off and proposed enforce/mutations-on both validate; enabling
  mutations in shadow is correctly rejected. No adapter, listener, model call,
  source request or production connection was constructed by that helper.

The seeds are `fifa.world`, `eng.1`, `fra.1`, `ger.1`, `ita.1`, `esp.1`,
`tur.1` and `usa.1`, all explicitly using source season 2026. Retained membership
evidence supports the same 192 tracked teams. World Cup membership selects its
48 national teams, not every national team. The priority proposal preserves
existing canonical competition weights; fallback 100 is not an assurance that
unknown competitions sort last. These are inert proposals, not applied settings.

These checks do not prove native runtime startup, live incident enforcement,
real Twitter authentication, OCR throughput or browser delivery. No production
worker was started against the new source or schema.

## Pre-enable blocker: complete known parent bindings

The [retained-fixture rehearsal](../design/audits/espn-cutover-review-2026-11-18.md)
correctly validates its fixture window, but it is not a complete parent-catalog
crosswalk. Its 64 fixtures supply 128 team bindings. Combined available retained
evidence contains 216 unique team pairs; 88 are outside that manifest, including
84 of the 192 tracked teams. Of those 84, 61 have retained match-header evidence
and 23 have exact/reviewed membership-name candidates requiring explicit review.
Examples include Belgium, France, Spain and England. Six known competition
parents are also absent: World Cup, Champions League, Europa League, League Cup,
Copa del Rey and Conference League. This is a reviewed-evidence subset, not a
claim that all other historical competitions have been inventoried.

`createFootballFixture` calls `createFootballIdentity` for each participant and
competition. Resolution uses source references only. If the ESPN reference is
missing, the function allocates a new canonical parent even when that sporting
entity already has an API-Football parent. The fixture-window manifest therefore
cannot by itself preserve known identities for later imports. A priority map
does not repair the reference, and `ESPN_MUTATIONS_ENABLED=false` does not block
positive fixture/parent allocation.

Before any native ingest, review and bind the complete available known parent
crosswalk independently of fixture-window membership. The recommended next
slice is explicit parent entries in the guarded cutover operation, with the
same preview/conflict/token/atomic-receipt protections. Do not invent matching
rules or add unrelated historical fixtures solely to carry parent mappings.
Add a regression where a later, previously unseen native fixture reuses known
canonical teams and competition outside the initial cutover fixture window.
The extension is not implemented by this preparation step. No duplicate parent
was allocated in production; API-Football still owns it. A source change for this
fix requires a new candidate revision/build before deployment.

**Follow-up:** the [version-2 parent-catalog extension](../decisions/2026-11-19-cutover-binds-independent-parent-catalogs.md)
is now implemented locally with the outside-window import regression. The image
identities and version-1 rehearsal in this record remain historical evidence;
they do not contain that extension. The later
[parent-catalog preparation](./espn-parent-catalog-preparation-2026-11-19.md)
records the reviewed available crosswalk, rebuilt version-2 candidates and
isolated rehearsal. No production parent binding has been applied.

## Evidence

Private manifests, build output, image/binary identities, smokes, the inert
proposal, config-only helper, parent-gap inventories and hashes are retained in
`data/found-footy/provider-cutover-review-2026-11-18/` under
`release-preparation-7dcc4fcf-2026-11-19/`. No real dotenv, copied application
binaries or source checkout was archived there. The
[cutover ledger](./football-source-cutover.md) owns current production state and
the remaining per-action approval gates.
