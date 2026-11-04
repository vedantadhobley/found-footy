# ESPN provider comparison campaigns

Independent, disposable diagnostic tooling. It does not link into Found Footy's
application, use its database, publish NATS messages, or run discovery workflows.
The [research report](../../docs/design/audits/espn-provider-evaluation-2026-10-23.md)
defines the evaluation scope and remaining provider questions.

The October 24–25 cohort **completed all thirteen four-hour windows**. Read the
[weekend results](../../docs/design/audits/espn-weekend-results-2026-10-26.md)
before interpreting timing or coverage. Recorder
image: `found-footy-provider-evaluation:b5083c2d4bf9ba1f`. The private evidence
directory's `launch.json` records image ID, source hashes and verified runtime
settings. No production release changed. The fixed schedule has expired; the
commands below document the setup, not a new campaign to launch now. Do not
rerun against existing outputs as a substitute for recovery.

## Provenance and isolation

The Docker build reads the operator-supplied Box Seat `replay-source` export as
a named, read-only build context. `archive.sha256` pins every exported source
file. Versioned patches fix confirmed normalization and replay errors, extend
bounded weekend scheduling, and stop on public HTTP access denial. The original export
and recordings remain unchanged. This avoids importing a second application's
Go module into Found Footy's module or modifying production code.

Builds use Go 1.26.5 in a disposable 2 GiB/no-swap/two-CPU builder. They run
focused tests, vet, and compilation with networking disabled after dependency
download. The Found Footy application remains on its existing Go toolchain.

Each recorder has a 256 MiB/no-swap cap, 192 MiB Go memory target, 0.5 CPU,
64 PIDs, read-only root, no capabilities, no host ports and no Docker socket.
Only the fresh evidence directory is writable. The runtime joins `luv-prod`
solely to read Found Footy's existing REST/Core NATS feeds. No credentials,
paid-provider calls, Twitter, inference, Garage or canonical writes are used.
The host budget is recorded in dhobley's operator-owned memory ledger.

The fixed cohort in `compose.yaml` spans Turkey, England, Italy, Spain,
Germany, France and MLS. IDs, kickoff and exact names were independently
reviewed in both inventories. Runtime preflight verifies each explicit pair;
no name-only cross-provider matching occurs. This is not all weekend fixtures,
and it does not establish cup, international or missed-penalty parity. The
weekend supplies two real second-yellow examples, not universal subtype coverage.

## October 26 collector fixes

October 26 validated build: `found-footy-provider-evaluation:32aef90734addedf`,
image ID `sha256:78c2741d7173a2d28c3019bf0ba4840d81b7f77bc2e266fb15f467cea38ef88e`.
The frozen weekend campaign remains on its original image above; no application
or production deployment changed. The independent
[multi-day coordinator](./campaign/README.md) and `campaign.compose.yaml` extend
observation through November 9 without reusing the expired cohort or its data.
Launch evidence must establish whether that separate campaign is actually armed.

`cards.patch` accepts ESPN's explicit `red-carded` participant role only for
cards, retains the card prose and recognizes the two verified actor-bound
second-yellow notice forms. Generic red remains an unspecified subtype, not a
guessed direct red. Conflicting roles, actors or subtype evidence stay explicit.
No global/fuzzy player aliases are introduced.

`diagnostics.patch` adds optional `patch_failure` evidence to failed observations:

- Decode versus apply stage, operation, failed/previous versions, byte lengths,
  input/state/error hashes, envelope and decoded JSON kinds, and compression kind.
  Missing, null and empty inputs stay distinct.
- At most sixteen distinct structural samples per recording, at most 1 MiB per
  sample and 4 MiB combined. Metadata continues after those ceilings, subject to
  the existing 64 MiB recording limit; omitted samples have explicit reasons.
- Object keys and string values are hashed, including object-pointer components.
  Only verified bounded prior-state array indices remain literal. Sporting
  numeric literals keep their values without floating-point ID rounding.
- No raw WebSocket frames, session IDs, discovery tokens, plain URL/string
  values or arbitrary library-error text are persisted by this new evidence.
  Invalid/undecoded JSON gets shape/length/hash metadata, never an unsafe prefix.

These are structural samples, **not byte-exact upstream captures or proof of
provider fault**. Multi-operation patches that change container types may not
replay identically after transformation; large or invalid samples can be omitted.
Failures still preserve the last complete version/state and force fresh-baseline
recovery. Healthy updates, reconnect delay, access-denial stops and Retry-After
behavior are unchanged. Empty payloads are not silently accepted as no-ops.

The capped image build passes focused offline tests, vet and compilation.
All thirteen original sessions replay to fresh `replay-*` reports under the
October 26 evidence directory: observation counts, original failures and all
34 goal identities/clocks are unchanged. All four surviving cards now have
actors; Elliott and Prass normalize as second yellows. Nianzou's newly visible
name differs from Found Footy's legal-name form and remains a strict conflict;
comparable combined/attributed timings are now thirty, not thirty-one. Original
reports are unchanged. A thirty-second live completed-match smoke test passed
without errors or a new rejected patch, so the original rejection cause remains
unresolved and needs a future bounded live capture.

## October 30–November 9 campaign

The independent multi-day coordinator first armed on October 30 at 09:20 UTC,
using `found-footy-provider-evaluation:98ebe9bc0b40076f`, image ID
`sha256:ef650470c357074a348bfef9080e7b790ee44a9308e5792e86ce120de65441c2`.
It ends at November 10, 05:00 UTC: midnight after Monday, November 9 in
America/New_York. The [campaign evidence](../../docs/design/audits/espn-multiday-campaign-2026-10-30.md)
records source validation, runtime checks and remaining natural-match proof.

Private evidence lives under workspace data at
`data/found-footy/provider-campaign-2026-10-30/`. `launch.json` pins the image
and limits; `campaign.json` contains fresh discovery, current pairs, gaps and
segment outcomes. The first six matches paired with no gaps at launch; the
first due recorder is Konyaspor–Galatasaray at 16:50 UTC. A successful discovery
is arming proof, not proof that a future recorder has already captured a match.

This image adds a bounded [coordinator](./campaign/README.md), accepts verified
cup/UEFA slugs and propagates preflight access refusals with a dedicated child
exit code. It preserves the repaired card/diagnostic behavior and leaves all
production application containers on their existing release. Use
`campaign.compose.yaml`, not the expired fixed-cohort Compose below. Do not
overwrite or repurpose either campaign's evidence.

## November 3 CDN checkpoint fix

The [CDN decision](../../docs/decisions/2026-11-03-espn-cdn-directives-replace-documents.md)
records a confirmed recorder bug: a valid `useCDN` replacement instruction was
decoded as an empty patch. A bounded completed-match probe reproduced the exact
payload hash responsible for 1,878 retained failures. The 5,174 campaign patch
errors collapse to 124 distinct messages; other payloads have not been individually
reconstructed. They are not evidence of 5,174 bad upstream updates.

`cdn-checkpoint.patch` extends only this isolated tool. It validates a same-topic
checkpoint target, loads the full JSON document through the existing bounded HTTP
client and preserves wire continuity, replay classification and access-refusal
handling. The referenced checkpoint can precede the wire message ID. Missing,
null and empty ordinary patch payloads now fail at decoding rather than producing
successful nil bytes. Unsupported unrelated formats remain explicit failures.

Validated image: `found-footy-provider-evaluation:be0c96b6cc1cb717`, image ID
`sha256:64e9bb165ee24544cf2186f26b9379606b9bfdb19159dd2585a2b7073b571a27`.
Fastcast race tests/vet, the full isolated image build and a ten-second built-image
completed-match smoke passed. The smoke handled the CDN instruction and
subsequent updates without errors. Natural in-play acceptance remains pending.

The approved [November 4 continuation](../../docs/history/espn-cdn-continuation-2026-11-04.md)
now runs this image. Its fresh evidence directory is
`data/found-footy/provider-campaign-2026-11-04/`; the original October 30 directory
retains all 72 completed captures and its closed coordinator snapshot. Review both
directories together. Their image pins were not edited to bypass resume checks.

Use `campaign.compose.yaml` **with** `campaign-cdn-continuation.compose.yaml`
for this continuation. The override preserves the deadline and resource caps,
limits new attempts to 440 and new evidence to 15,484,626,258 bytes, accounting
for the predecessor within the original 512-attempt/16-GiB aggregate threshold.
Set `ESPN_TRIAL_IMAGE` to the validated image above and `ESPN_TRIAL_DATA` to the
November 4 directory; never point it at the original directory or drop the override.
The first discovery found five upcoming pairs and three unresolved pairing gaps.
Found Footy's application remains unchanged.

## Build and start

The source export and durable data locations below are local operator inputs,
not a new workspace convention. Never run the archived campaign Compose.

```bash
export ESPN_ARCHIVE=/home/vedanta/workspace/data/box-seat/provider-evaluation-2026-10-23/replay-source
# Build the current isolated tool; it prints the current validated_image.
bash tools/provider-evaluation/build.sh
# The following expired campaign commands retain its original image/data pair.
export ESPN_TRIAL_IMAGE=found-footy-provider-evaluation:b5083c2d4bf9ba1f
export ESPN_TRIAL_DATA=/home/vedanta/workspace/data/found-footy/provider-evaluation-2026-10-24
# Create this exact fresh directory with UID/GID 1000 and mode 0700 first.
docker compose --env-file /dev/null -f tools/provider-evaluation/compose.yaml config --quiet
docker compose --env-file /dev/null -f tools/provider-evaluation/compose.yaml up -d
docker compose --env-file /dev/null -f tools/provider-evaluation/compose.yaml logs --no-color
```

A valid launch requires `armed: ... identities_verified=true` from **each**
service, not merely a container ID or `Up`. The first fixed start is October
24 at 10:20 UTC; the last is October 26 at 00:50 UTC (Sunday evening locally).
Each four-hour window starts ten minutes before kickoff. A normal match leaves
more than one hour for postmatch observations. Delays, abandonment, missing
coverage and early output-cap exits must be reported, not called full windows.

No automatic restart is configured. A reboot, cancellation or failed preflight
must remain visible as a collection gap; starting against an existing output
directory fails instead of inventing continuity or overwriting evidence.
Starting late preserves the original stop time. Do not restart a recorder with
an old name/output and assume it resumed seamlessly.

## Completion and review

```bash
docker compose --env-file /dev/null -f tools/provider-evaluation/compose.yaml ps -a
docker compose --env-file /dev/null -f tools/provider-evaluation/compose.yaml logs --no-color
```

Each recording creates `observations.jsonl`, `report.json`, and a local
`report.html` under its service-named subdirectory. `started:` proves capture
began; `finished:` plus the report status proves how it ended. Verify exit
status, fixed stop, errors, gaps, baseline eligibility, inventory and attribution
before quoting latency. A successful process exit alone is not parity.
Capture is capped at 64 MiB of observations per session; reports are separate
bounded projections. Failed sessions retain their evidence and never become
successful/clean samples. Data and reports are private operator artifacts.

For historical replays, mount original recordings read-only, use `--network
none`, and pass `-replay /original/<session> -out /evidence/<fresh-review>`.
Do not overwrite original reports. Replays improve normalization but cannot
restore missing packets or establish new-event timing from historical baselines.

ESPN uses one Fastcast subscription per active recording. Reconnects back off
and honor HTTP `Retry-After`; HTTP 401/403 terminate rather than evading access
restrictions. An unclassified rejected WebSocket handshake also stops
conservatively. No identity rotation or alternate access path is attempted.
The direct Found Footy reader refreshes its existing REST snapshot on reconnect
and every five minutes; those are not additional API-Football polls.

The report retains sporting state and sanitized revisions, not playback URLs,
cookies or Fastcast discovery tokens. The original weekend decoder did not
retain failed-input evidence; the October 26 build adds the bounded diagnostics
above but cannot recover the missing original bytes. A patch rejection remains
a collector failure of unresolved origin, not proof of malformed upstream data.
For this deployment the Found
Footy path is direct REST/Core NATS, not the older Box Seat SSE campaign.
Reports label the selected path. Do not compare their latency as equal paths
or pooled cohorts.

## Access and support caveat

The user approved this bounded live trial after reviewing the terms concern.
Anonymous public access does not imply a supported third-party contract.
[ESPN's linked terms](https://support.espn.com/hc/en-us/articles/360035445091-Terms-of-Use)
restrict automated extraction without permission; no published third-party SLA,
schema guarantee or rate allowance was found. The soccer scoreboard family is
documented since [December 2017](https://gist.github.com/akeaswaran/b48b02f1c94f873c6655e7129910fc3b/revisions),
with an [exact EPL route recorded in April 2018](https://stackoverflow.com/a/49707899).
That history supports technical longevity, not future access or permission.
