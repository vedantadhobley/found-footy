# Retained overlap and catch-up value — November 27, 2026

**Result:** ordinary overlap recovered accepted sources and preferred public
variants that the saved final catch-up did not recover. The old-period part of
the final catch-up mostly repeated existing posts; its new three-minute tail
had separate useful coverage. This is evidence for reviewing late-revisit policy,
not authorization to change the deployed policy or a proof of lossless savings.

## Scope and reconstruction

The cohort is sixteen completed v2 discovery operations started between
**18:53:14 and 20:10:00 UTC on November 26**. Fourteen incidents survive; two
were removed. The worker release is the [incremental collector](./twitter-live-rollout-2026-11-26.md).
The SQL snapshot was taken at **09:41:42 UTC on November 27**; current public
event projections were read at **09:44:58 UTC**.

Read-only SQL froze source state, candidate ownership/outcomes, observed asset
identity and share metadata. Bounded Temporal history GETs reconstructed exact
creation-time witnesses and receipts from the recorded workflow runs. The run
made **zero paid provider calls, media downloads, model calls or production
mutations**. It used 140 Temporal GETs, about 122 MB of history, and one batched
public event GET. Private artifacts are under
`/tmp/found-footy-window-value.NooUjl/`; that directory is not a durable archive.

Receipt re-deliveries were deduplicated by operation/request number. Candidate
attribution follows receipt arrival order, not window ordinal: an older window
can resume after a newer head. Ordinary core is the final sixty seconds before
its frozen upper bound; the preceding sixty seconds is overlap. The initial
floor-to-activation range is initial coverage, not optional overlap. Catch-up
creation times at or after the final ordinary upper bound are new tail coverage.

Every owned Twitter candidate has a receipt witness and matching first-intake
ordinal. All returned-item and per-window successful-page totals reconcile with
the frozen state; no receipt has invalid bounds or unassigned raw identities.
All fourteen surviving operations have a receipt for every reserved request.
The canceled Vlahovic operation has one additional reservation without a success
receipt; it is not silently counted as a successful or free request.

Kökçü still ended at the 165-request cap with an unresolved final catch-up and
one capped ordinary window. Olaitan's final catch-up enumerated, but its initial
and first three ordinary windows remain capped. Final catch-up completion does
not erase those earlier gaps. Other twelve surviving operations enumerated all
seventeen scheduled windows. These are observed results, not complete recall.

## Observed contribution

The fourteen surviving operations returned **7,437 items**, representing
**4,030 event-scoped tweet IDs**. The remaining **3,407 returns (45.8%)** repeated
an ID already received for that event. There were 747 successful page receipts,
including 228 empty pages. The whole sixteen-operation cohort had 7,637 returns
and 758 successful receipts; removed incidents are excluded from product-value
comparisons below.

| Retrieval region | Returned items | First-seen candidate tweets | Ultimately accepted sightings |
|---|---:|---:|---:|
| Ordinary one-minute overlap | 2,655 | 426 | 38 |
| Final catch-up: previously covered period | 1,312 | 134 | 3 |
| Final catch-up: new three-minute tail | 477 | 477 | 12 |

Initial/core retrieval accounts for the other 2,993 returns. All candidate
counts are distinct within an event, not globally across fixtures or events.
Accepted sightings include promoted, duplicate and superseded candidate
outcomes. They are not counts of unique footage, public clips or independently
verified authenticity. Distinct variant identity uses `observed_asset_id`, not
the credited destination or a dHash winner.

For the overlap's 426 first discoveries, earlier eligible core ranges had
already enumerated for 321 candidates, including 35 accepted sightings. The
other 105 candidates, including three accepted sightings, followed unfinished
core coverage. All 134 older first discoveries in catch-up followed enumerated
eligible core ranges. This establishes later discovery after earlier provider
exhaustion, not its cause: indexing, result instability and changing availability
are not distinguished by retained receipts.

At the [published price](https://docs.twitterapi.io/pricing), surviving-event
receipt charges have a **$1.14975 list-price estimate**, including empty-request
minimums. Repeats account for $0.51105 of its returned-item component. The
old-period catch-up's 1,312 returned items account for $0.1968; ordinary overlap
accounts for $0.39825. These are not reconciled account debits, complete costs
across all match-day operations, or measured savings from different queries.

## Filtering counterfactuals

The following models filter the actual retained inventory, keeping initial
coverage and other stages unchanged. A source counts as lost only when no
remaining receipt contains it. A variant counts as lost only when none of its
accepted sources remain, including unchanged non-Twitter sources. The model
separates delayed discoveries from permanent omissions in the saved inventory.

| Ordinary overlap retained | Observed returns excluded | Accepted sightings lost | Accepted variants without a source | Currently public variants among those |
|---|---:|---:|---:|---:|
| 60 seconds, current | 0 | 0 | 0 | 0 |
| 45 seconds | 658 | 4 | 2 | 1 |
| 30 seconds | 1,306 | 8 | 3 | 2 |
| 15 seconds | 1,983 | 11 | 6 | 3 |
| None | 2,655 | 15 | 7 | 3 |

Removing overlap while retaining the saved full catch-up also delays another
23 accepted sightings; delay reaches about seventeen minutes. Removing both
overlap and catch-up omits 53 accepted sightings and eighteen retained variants.
These variant counts do not prove eighteen distinct visual sequences.

The strongest overlap example is **Junior Olaitan's current rank-one verified
clip**, share `s_34f5b6a822ab`, with public support nineteen. Its sole exact
source, tweet `2126043427292766233`, was created at **20:00:27 UTC**. The earlier
eligible core query exhausted at **20:01:45.719 UTC** without it. The tweet first
appeared at **20:02:39.902 UTC** in the next ordinary query, just one second above
that query's lower bound—59 seconds into its overlap. No later retained receipt
recovered it. Shorter overlap loses this preferred exact variant in the model;
its popularity also reflects other directly matching variants, not nineteen
exact uploads of that file.

Removing the entire final catch-up omits fifteen accepted sightings and eight
variants; one of those variants is currently public. Most accepted catch-up
contribution comes from posts created during its new tail, not older recovery.

Keeping only the new tail excludes 1,312 old-period returns, omits three accepted
sightings and leaves one variant without a source. Two of the sightings only
add exact support to variants already found. The exclusive variant is an
unverified Olaitan root, share `s_25531734f993`, with popularity one; it is hidden
by the current public projection. None of the 31 currently returned public clips
loses its own exact source in this model. That is **not proof of unchanged public
output**: support, direct dHash matches, selection, ranking and singleton
eligibility were not replayed.

## Interpretation and next decision

Keep the deployed sixty-second overlap while reviewing its cost. Even the
45-second filter excludes a preferred currently public exact variant. The
observed overlap is not merely paid duplication without acquisition value.

The focused next policy comparison is a recent final tail plus targeted repair
of unfinished ranges, versus the current unconditional whole-period revisit.
The old-period catch-up had lower observed useful yield, but explicit coverage
loss, source support and busy-event caps must remain visible. No new late-revisit
policy, query terms, budget, cadence or production setting was selected here.

Changed bounds can change provider inventory and cursor pagination, empty-page
counts, request scheduling and budget allocation. Consequently, filtering these
pages cannot certify smaller-query recall, calculate exact future request
savings or simulate the complete resulting video projection. Eight local
characterization checks cover time boundaries, shorter overlap, initial/tail
semantics, delayed older-window completion, accepted-source accounting and
receipt reconciliation. Independent attribution review found no correctness
blocker within these limits. No application code changed.

## November 28: newer cohort and cadence comparison

The user parked matchweek sourcing and resumed paid acquisition work. A scoped
read-only snapshot at **22:14:20 UTC** verified both workers still on
`18ff63a39eba38b02384ac9829739be335c1c352`. No paid provider/balance request,
media download, inference or production mutation ran. Raw state is private
under `/tmp/found-footy-window-update.gPoIeZ/cohort.json`.

| Completed surviving v2 operations, UTC start date | November 27 | November 28 |
|---|---:|---:|
| Operations | 24 | 100 |
| Request reservations | 934 | 3,930 |
| Acknowledged returns | 5,721 | 23,111 |
| Unavailable attempts | 4 | 3 |
| Final catch-up returns | 1,685 | 8,280 |
| Owned Twitter candidates | 2,830 | 9,440 |
| Accepted Twitter sightings | 571 | 1,785 |
| Accepted first discoveries in final catch-up | 45 | 69 |
| Accepted variants with no source outside catch-up | 5 | 21 |

Three additional removed operations are excluded. Final catch-up supplied
9,965 of 28,832 returned items, or 34.6%. All 124 surviving operations ended
`catchup_enumerated`, but only 120 enumerated every window: three retain an
invalid ordinary window and Bellingham's 88′ operation retains a capped initial
window. Final catch-up completion is not complete-source coverage.

Exact candidate `search_attempt` identifies first ownership in final catch-up;
accepted outcomes include promoted, duplicate and superseded. Exclusive variant
accounting checks all retained accepted source types, not just other Twitter
posts. It does not reconstruct current public eligibility or rerun support and
selection. These variants are not necessarily distinct visual sequences.

A quick age-based classification also suggests useful old-period recovery,
not only new-tail intake. It estimates creation time from candidate storage time
minus recorded discovery age. Those timestamps have different anchors: age is
computed at receipt creation, while storage follows durable intake. A two-second
boundary exclusion does not bound that lag. Do not treat this approximation as
the earlier cohort's exact receipt-witness attribution or use it alone to
approve removal of the old-period revisit. The larger cohort requires a renewed
source/variant review before concluding that old recovery is negligible.

### Offline cadence geometry

A local comparison reused the earlier fourteen-operation cohort and its exact
receipts. Each known event-scoped tweet counts once for every proposed query
range containing its creation time. Initial coverage keeps the original floor;
ordinary ranges start one minute before the previous scheduled upper bound.
A recent final range is `[activation+14m, activation+18m)`; a full final range
starts at the original floor.

| Candidate, not selected policy | Scheduled opportunities/event | Known-post range appearances | Maximum extra scheduled opportunity delay |
|---|---:|---:|---:|
| Deployed: every minute, full final revisit | 17 | 10,600 | — |
| Every minute, recent final range | 17 | 7,300 | 0 seconds |
| First 0/1/2/3 minutes, then every 2 minutes, full final revisit | 11 | 9,501 | 60 seconds |
| First 0/1/2/3 minutes, then every 2 minutes, recent final range | 11 | 6,201 | 60 seconds |
| First 0/1/2/3 minutes, then every 3 minutes, recent final range | 9 | 5,921 | 120 seconds |

Batched candidates retain a head at fifteen minutes and a final opportunity
at eighteen. Opportunities are not paid calls: each can paginate. Delay is
relative to the first geometrically eligible baseline query, assuming immediate
indexing, successful acquisition and no queueing, not bounded frontend latency.
Even the baseline's modeled appearances differ from 7,437 actual returns.
Reduced exposure is not a measured bill reduction or proof of unchanged recall.
Extra repair requests, unseen posts, indexing delay, changed cursors, retries,
support and resulting public selection are not simulated.

Larger ranges increase cap pressure: twelve proposed ordinary ranges exceed
200 known posts under either batched cadence, versus six under baseline
geometry. These are static inventory counts, not observed capped outcomes.
Keeping the old ten-page cap without a repair policy would be unsafe.

Code review found two intentional current-policy boundaries. Capped-window ACK
does not advance its continuation cursor because that window is terminal. An
enumerated final catch-up stops the source even if earlier windows are
unresolved. A targeted-repair replacement must preserve the next cursor,
budget/ownership, and define when final-tail completion may end acquisition;
changing only the final lower bound does not implement it. Recorded old-policy
queries and recovery must remain compatible.

The next design candidate is early minute-spaced collection followed by
two-minute heads. Compare cadence independently of removing the full revisit:
the newer cohort makes that second change a separate coverage decision.
Three-minute batching offers relatively little extra exposure reduction in
this model while adding another minute of scheduling delay. No replacement
policy, query terms, overlap, runtime code or production setting changed.

The pure comparison and generated report are private under
`/tmp/found-footy-twitter-cadence.nZG5go/`; boundary, overlap, changing-cadence and
continuous publication-range assertions pass. This is temporary research,
not a provider recall test or a new application scheduler.
