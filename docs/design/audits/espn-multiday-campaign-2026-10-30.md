# ESPN multi-day comparison — October 30 through November 9

## Scope and boundary

The user approved a new comparison campaign after the October 24–25 fixed
cohort. The stop is November 10 at 05:00 UTC: midnight after Monday, November 9
in America/New_York, including the intervening daylight-saving transition.
This is not a production provider cutover or an enforcement-mode change.

The independent [campaign coordinator](../../../tools/provider-evaluation/campaign/README.md)
discovers newly ingested fixtures and starts the repaired existing recorder
only for corroborated source pairs. It reads Found Footy REST/Core NATS and
public ESPN inventories/Fastcast, with no paid-provider requests, canonical
writes, media work, Twitter calls or inference. Original recordings and the
pinned source export remain unchanged.

The [original weekend results](./espn-weekend-results-2026-10-26.md) establish
final inventory parity on thirteen selected matches, not migration readiness.
Those recordings cannot diagnose their 342 unretained patch failures. This
campaign uses the repaired card attribution, bounded failure diagnostics,
catalog-verified cup/UEFA slug handling and typed preflight-refusal propagation.

## Resource and collection design

October 30's existing fixture snapshot contains twenty-two overlapping
five-hour recording windows at October 31, 18:50 UTC. The independent container
therefore permits thirty-two children, with an 8 GiB/no-swap cap, four CPUs and
512 PIDs. Children retain their 192 MiB Go soft limits; the coordinator has a
128 MiB target. The shared memory-budget ledger records this allocation.

The hard bounds are the absolute deadline, 512 recorder attempts, each child's
64 MiB observation limit and a 16 GiB campaign stop threshold checked each
minute. Active writers can overshoot the aggregate threshold within their
declared per-session bounds. Exact configuration is pinned on resume; interrupted
segments remain independent baselines rather than invented continuity.

Discovery uses reviewed competition/name mappings, fresh canonical snapshots,
cached adjacent-day ESPN inventories and corroborated summaries. Ambiguities,
unavailable data, unmapped competitions, rate limits, capacity waits and failed
recorders remain explicit. Turkish/Canadian cups currently lack verified
competition mappings. HTTP 401/403 stops the campaign; 429 delays new admission.

## Acceptance

Source and declarations pass offline race tests, vet, static analysis, ordered
patch application and Compose validation. The isolated image build also passes
all original/repaired collector tests, vet and compilation plus the complete
coordinator race suite. A bounded live check pairs today's six matches with no
gaps; the existing recorder independently establishes its direct NATS/REST
baseline and ESPN discovery path without starting match capture.

`found-footy-provider-campaign` started at 09:20:29 UTC on October 30 and recorded
a successful discovery at 09:20:30. The inspected image is
`found-footy-provider-evaluation:98ebe9bc0b40076f`, local image ID
`sha256:ef650470c357074a348bfef9080e7b790ee44a9308e5792e86ce120de65441c2`.
Its user, read-only root, private evidence mount, memory/no-swap cap and zero
restarts/OOMs match Compose. Initial resident memory was approximately 10.6 MiB;
that idle sample is not peak-match memory acceptance.

At launch, the first six pairs were waiting; Konyaspor–Galatasaray was due
at 16:50 UTC. Private evidence at workspace data
`data/found-footy/provider-campaign-2026-10-30/` retains the immutable launch
manifest and live campaign state. At campaign launch, production application
containers remained on `0c6a8837`. The later
[Twitter safety rollout](../../history/twitter-interruption-rollout-2026-10-30.md)
replaced only the application processes; campaign identity, start time and
successful discovery remained intact. Per-fixture `recording verified`,
complete postmatch windows, future ingestion/pairing, patch-failure diagnostics,
and terminal campaign results remain natural-workload validation.

## November 3 recorder diagnosis

The campaign continued without a restart and completed 65 match windows through
November 3, 06:00 UTC. All recorded final scores agree; both paths retain 211
goals, eleven red cards and seven missed penalties. Seven completed fixtures
were not paired; at least three are confirmed collector alias omissions. These
coverage gaps are not missing ESPN incidents and remain separate from decoding.

The 5,174 patch rejections represent 124 distinct fixture/version/payload
identities. A bounded completed-match probe reproduced a valid CDN replacement
instruction with the exact hash of 1,878 retained failures. Our decoder was
treating that instruction as an empty patch. The
[CDN decision](../../decisions/2026-11-03-espn-cdn-directives-replace-documents.md)
records the evidence, target-validation and replay invariants. Isolated image
`be0c96b6cc1cb717` passes the source/image gates and a built-image completed-match
smoke: the CDN replacement and following updates succeed without errors. The
approved [November 4 continuation](../../history/espn-cdn-continuation-2026-11-04.md)
now runs that image with a fresh linked directory and the remaining aggregate
budgets. All 72 captures completed before that rollout remain unchanged in the
original directory; Found Footy's application is untouched. Historical replay cannot reconstruct
the updates or timing lost during those repeated reconnects.
