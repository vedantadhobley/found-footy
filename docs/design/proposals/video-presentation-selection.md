# Quality-first video presentation selection — FF-081

## Status and scope

This active proposal defines how retained exact video variants, direct dHash
evidence, source recurrence, technical metadata and presentation defects can
produce a useful ordered clip set. It extends the
[reversible-selection proposal](./reversible-video-selection.md); it does not
replace that proposal's direct-selected-substitute invariant.

No production policy changes are accepted here. The first 12B evaluation is a
bounded behavior screen, not a measured error rate or deployment gate.
The [September 23 consolidation audit](../audits/video-quality-consolidation-2026-09-23.md)
holds the uncommitted runtime shadow and migration pending a natural
event-level benchmark. Synthetic additive ordering is not a public policy.

This work materially affects the user experience. The first clip supplies the
default account of an event. Later clips should add useful context or a distinct
presentation, not repeat worse copies. A wrong primary also changes which clips
appear redundant, so primary selection and coverage cannot be designed as
independent sorting tweaks.

## Separate evidence layers

Keep these facts independent. Do not combine them into one persisted quality
number.

1. **Exact occurrence.** One accepted source observation of a specific MD5.
2. **Direct support.** One accepted source whose observed MD5 directly matches
   a selected clip under the bounded production dHash relation. This is the
   current public `popularity` meaning. It is non-additive across an event and
   never follows a graph path.
3. **Direct overlap.** Directional, pairwise evidence describing which sampled
   sections of each clip align. It is not transitive equivalence.
4. **Technical quality.** Active-picture resolution, effective cadence,
   compression density and duration. These signals do not prove semantic or
   presentation quality.
5. **Presentation evidence.** Screen capture, structural framing, third-party
   watermarking and editorial overlays. These facts need pixels; container
   metadata cannot establish them.
6. **Validation reliability.** Own timestamp evidence and event attribution.
   Quality cannot transfer validation across an edge.

Every retained MD5 is a graph node. An edge records only measured direct
overlap between two nodes. An edge should eventually retain the matcher route,
aligned offsets, matched spans, coverage in each direction and bounded gaps.
Crop-normalized evidence can become another explicit edge route after its own
qualification; it must not silently broaden the existing thresholds.

Do not collapse a connected component. A bridge can overlap A and B even when
A and B do not overlap. Support, validation and quality never propagate through
that bridge.

## Node-feature extraction

The offline `-node-features-json` contract now materializes one factual record
per retained MD5 before any graph or selection policy runs. It includes terminal
nodes so later replay can reconsider an older clip rather than inspecting only
the current winner. Encoded metadata, arithmetic derivatives, recurrence,
validation and lifecycle state remain separate fields.

The contract explicitly refuses three shortcuts:

- reported frame rate is not effective cadence;
- encoded dimensions are not active-picture dimensions; and
- no model observation is not proof of a clean presentation.

Own timestamp verification is distinct from the effective category inherited
through an existing selected root. Object reclamation is a recorded fact;
absence of that marker is not an object-store existence check. Direct support
is the stored recurrence input and is not recomputed or treated as quality by
this extraction step.

The September 11 saved-history replay contains 3,015 nodes, including 1,300
superseded nodes. It has 904 current selected shares. Reported frame rate is
missing on 1,819 nodes and 348 current shares; those remain unknown. Own
verification is present for every selected root but unavailable for 349
superseded nodes. The planner must preserve those gaps rather than impute them.

The isolated local pixel probe now emits `video-pixel-features-v2`. Its exact
MD5 joins the correct node; SHA-256 binds the evidence bytes. It reuses the
native-timestamp cadence decoder and adds nine-frame persistent black-padding
measurement. Padding must survive every usable sample, while dark/fade samples
are rejected. The node report rejects duplicate, unknown or cadence-conflicting
evidence and leaves all unmeasured nodes explicit.

Generated controls recover a 480×270 active picture padded into 640×360 and
leave ordinary full-frame sources unchanged. A ten-clip retained corpus joined
all ten exact nodes: nine had no repeat evidence and one reported-60-fps clip
had factor-two repeats in three windows. None had persistent black padding.
The wider seventeen-clip screen found a small bottom band and extensive
factor-two repeats in the Cancelo `shown` copy. It did not detect the Elche
phone-filmed display, as expected; that defect is outside this deterministic
measurement contract.

A convenience screen over every locally retained research file covered 63
files and 59 exact MD5 variants. Thirty-three variants reported approximately
60 fps. Seven showed any factor-two repeat evidence: repeats dominated the
sampled windows for five, while two contained only one or two repeat windows.
No natural variant showed a supported factor above two. Four exact variants
had persistent black edge bands, all only two to four pixels at the 320×180
analysis scale; the screen found no substantial letterbox or pillarbox frame.
These are factual features, not penalties. Sparse repeats do not prove a false
frame-rate claim, and small edge bands do not establish bad presentation.

## Presentation vocabulary

The benchmark and future runtime contract use the following terms:

- **Persistent presentation element:** the same spatial element is visible in
  every sampled frame. Text or numbers inside that element may change. An
  element visible in only one or two frames is not persistent.
- **Structural presentation frame:** a substantial graphical region that
  permanently surrounds, reduces, masks or insets the playing picture. Plain
  black padding can be measured locally and is not an LLM-only fact.
- **Native broadcast graphic:** an ordinary scorebug, broadcaster logo, replay
  graphic or lower third supplied by the broadcast. A scorebug or logo alone
  is not a structural frame.
- **Third-party watermark:** persistent attribution or branding added outside
  the native broadcast, normally small and spatially stable.
- **Persistent editorial overlay:** a stable added graphic that is more than a
  watermark but does not structurally frame the entire playing picture.
- **Transient graphic:** a replay wipe, goal graphic, lower third or other
  element that is not present throughout the sampled frames.

Persistence is cross-frame evidence. A border in one frame and no border in
another is transient or part of the underlying scene; it is not the persistent
frame described here. Watermarks likewise must remain spatially present across
the frame set. Origin can be ambiguous, so the model must return `unknown`
rather than infer who added a graphic.

## Resolution and cadence policy

Do not require literal 1280×720 or 1920×1080 encodes. Historical retained
media includes useful verified clips at other dimensions, while screen
recordings and stadium footage can claim very large resolutions.

Use active-picture resolution classes with a tolerance for encoder and crop
variation. Cap the benefit at the 1080 class: more encoded pixels are not
automatically better than a clean 1080 presentation. Retain outliers and make
them compete on the complete evidence. Effective cadence should discount
repeated frames rather than trusting the container's nominal frame rate.

Resolution and cadence remain preference signals, not admission rules. A clean
720 broadcast can beat a 1080 screen recording. A materially better 1080
broadcast can lead a 720 cut when validation and presentation remain suitable.

The first bounded effective-cadence experiment preserves reported cadence by
default. It divides by a repeat factor only when one factor occurs in at least
three and two-thirds of the conclusive sampled windows. Sparse or mixed repeat
evidence cannot reduce a clip's cadence. This removes a clearly unsupported
bonus; it does not penalize the clip below the distinct motion evidenced by its
frames, and it does not certify every unadjusted 60-fps encode as native.

On the retained natural pairs, only El Khannouss changes from nominal 60 fps to
approximately 30-fps credit. Adams, Palacios and Mariano preserve the 60-fps
side matching the user's quality preference. The distinct Raphinha tactical
edit also preserves its 60-fps cadence advantage but remains a `keep_both`
pair. Effective cadence can inform node quality; it cannot establish overlap,
substitution or the selected public set.

The combined six-pair replay clarifies the stage boundary. A materially
stronger technical presentation becomes the primary even when another clip is
longer; duration then decides whether the longer clip adds context. Duration
can resolve near-equivalent technical presentations but cannot keep a weaker
clip first. Presentation evidence can veto an opposed technical winner, but
cannot convert a resolution/cadence/compression tradeoff into a false total
order. This remains a partial order, not a weighted score.

Resolution credit is capped at the 1080 active-picture class. Compression
density still uses the measured active-picture area rather than the capped
area, so a 4K encode does not receive unlimited resolution credit or an
artificial 1080p compression budget. All twelve natural replay assets measured
full-frame; this boundary is regression-tested but has not yet changed a
natural pair outcome.

## Selection plan

Selection is a staged planner over one event snapshot:

1. Start from every current selected root before FF-078 visibility. Their
   current canonical order is the anchor order; disconnected presentation
   families retain their relative positions.
2. Admit a retained terminal MD5 as a challenger only when it has its own
   accepted share evidence, attributable observations, no reclamation marker,
   a compatible hash version and the same timestamp-verification category.
   Missing reclamation is not proof that Garage bytes still exist, so runtime
   preparation must verify the object before commit.
3. Process anchors in order. An already selected direct suitable witness may
   suppress an anchor. Otherwise one clear challenger may inherit that slot
   only when it directly covers the anchor's complete measured section span,
   retains every required quality dimension and is strictly preferred. An
   ambiguous challenge keeps the incumbent.
4. A bridge may replace several anchors only when the selected bridge directly
   satisfies each replacement independently. A challenger already covered by a
   selected clip cannot reappear as a hidden intermediary to suppress a later
   anchor.
5. Challenger eligibility is not restoration authority. The existing
   reversible topology planner decides which unsupported variants must be
   selected; this presentation planner must not republish every superseded MD5
   merely because a stricter coverage rule differs from historical placement.
6. Recompute direct support for a promoted terminal candidate, then apply the
   unchanged FF-078 singleton filter. Popularity decides corroboration and the
   established order between independent anchors; it is not picture quality.

This is not a weighted shortest path or a global scalar score. A weighted edge
can summarize measured overlap strength for diagnostics, but replacement needs
the directional spans and quality boundary. One number would lose the reason a
clip was kept.

### Event-wide order independence

The offline planner now implements the set-wide form of this design. It derives
a directed preference graph from pairwise technical, presentation and context
relations, condenses strongly connected components, and processes the resulting
partial-order layers. A primary is clear only when the first layer contains one
non-cyclic node from the strongest validation tier. Multiple source components
or a cycle remain explicit ambiguity.

Candidate layers are evaluated as batches. Members of one layer cannot hide
each other because none is selected until the whole layer has been evaluated.
Only an already-selected direct substitute can suppress a candidate. Therefore
if A suppresses B and B directly covers C, hidden B cannot suppress C; C is
restored unless selected A directly covers it too. This keeps selection
independent of arrival and iteration order without treating overlap as
transitive identity.

The broad saved-history mode deliberately begins after current FF-078 public
eligibility and considers playable selected roots only. It does not yet reopen
superseded variants or claim missing object availability. That narrower scope
validates ordering and suppression mechanics before the planner is combined
with reversible selection and persisted presentation evidence.

The first event-wide media review adds a stricter boundary: **quality is not
event relevance**. All fifteen proposed/current-primary pairs are disconnected
under the direct dHash routes. Technical metadata can order those independent
families, but it cannot establish that both depict the requested action. The
review includes an apparently wrong-fixture clip that passed timestamp
verification, a celebration-only cut ahead of a complete goal, and one exact
five-second MD5 admitted to two goals 33 minutes apart. These are FF-003
semantic-attribution evidence, not graph or quality evidence.

Do not let the quality planner cross that boundary until the candidate has an
independent exact-event semantic result. Timestamp verification retains its
literal meaning and is insufficient. Direct support also remains a visibility
and corroboration signal, not a picture-quality score. A safe incremental
policy may improve a directly related rendition while preserving the ordering
of independent families, but accepting that reduced scope is a product
decision. The original global replay exposes cross-family primary hypotheses
only as preserved evidence; the current anchored report does not apply them,
and production must not apply them.

### Anchored direct-substitution slice

The global-primary replay above remains evidence of why event-wide technical
ordering is unsafe. The accepted incremental planner no longer chooses an
event-wide primary. It treats every currently selected root as an anchor and
allows quality to act only inside a direct same-validation replacement
relationship. A replacement inherits the anchor's position; every unrelated
anchor keeps its relative position.

The planner accepts retained superseded nodes as challengers but not as an
implicit restoration list. This distinction is load-bearing. Treating all 584
unreclaimed superseded nodes as restoration candidates would republish 450
variants under the strict presentation relation. Keeping restoration under the
existing topology planner reduces the same replay to two direct replacement
hypotheses while retaining the selected-set cardinality.

On the preserved September 20 corpus, the anchored replay covers 518 events,
1,022 current selected roots and 584 retained challengers. It proposes two
slot-preserving replacements: Mbappé at 33′ in Elche–Real Madrid and Fofana at
19′ in Sevilla–Barcelona. Both challengers are same-category direct matches,
cover the incumbent's full measured section span and clearly improve the
available technical/context relation. A later read-only four-clip review
verified every expected MD5, measured full-frame active pictures with no
dominant repeated-frame cadence, completed all four frozen 12B calls, and
confirmed through nine-frame contact sheets that both challengers contain the
incumbent action while adding useful context. The joined replay remains exactly
two replacements with no cross-family reorder. Neither is applied in production
or approved as a historical repair; runtime adoption remains an explicit policy
decision.

### Cumulative direct coverage follow-up

The anchored rule cannot recognize a better set of clips whose direct coverage
intervals jointly contain an incumbent. This is a constrained set-cover
problem on each incumbent's own sampled timeline. It does not require a
weighted quality score or a global timeline shared by all videos. The existing
offline `measureCandidateCoverage` already unions sections from several
selected direct neighbors. Its September 20 sweep found zero cases in which
several current selected roots were needed to cover one root. The next replay
must extend that measurement to retained terminal MD5 variants and compare its
output with the anchored one-for-one comparison on identical snapshots.

For one incumbent A, an edge from proposed survivor B contributes only the
qualified sections measured directly on A's timeline. A may be suppressed
when the union of those sections covers A's complete measured timeline. Every
contributing survivor must retain A's technical quality within the reviewed
floor, have its own accepted validation in A's verification category, and be
playable and publicly visible in the proposed final set. A multi-clip
replacement needs at least one clear technical improvement; splitting A into
several equivalent clips is not a quality upgrade. A single equivalent-quality
superset may still win through the existing duration/context tie rule. Unknown
pixel or media evidence keeps the incumbent. No path through an unselected
bridge contributes coverage.

Selection and source support must be evaluated together. An accepted source
records the exact MD5 it observed. `exact_occurrences` counts sources for that
one MD5. Public `popularity` remains **direct support**: for each selected MD5,
count every distinct accepted source whose observed MD5 is that selected MD5
or directly matches it under the existing dHash routes. A source may support
more than one selected clip, once per clip; it is never assigned exclusively
through a lineage path. The amount of section coverage is not a vote. Thus a
superior B with one exact occurrence can receive support from recurrent,
lower-quality A when A directly matches B. After proposing a set, recompute
this support and apply the existing asymmetric FF-078 singleton rule. A clip
hidden by that rule cannot serve as a coverage witness for a visible clip.
The frozen September 21 anchored replay already contains this case: its
proposed Fofana replacement has one exact occurrence and projected direct
support of 24; the proposed Mbappé replacement has one exact occurrence and
projected direct support of four. These are read-only historical projections,
not public changes.

The final planner must verify each suppression against the final visible
survivors and restore an incumbent if a witness disappears. It should record
the exact covering intervals, witness IDs, uncovered prefix/suffix/interior
spans, projected exact occurrences and direct support, and whether several
survivors were required. Disconnected presentation families keep their current
relative order until exact-event semantic evidence can justify reordering.
Within a related family, report an ambiguous lead when the quality frontier
has no unique winner; do not promote a clip merely to break a tie. No public
selection or rank change follows from this proposal.

The offline acceptance cases are: one better superset; two better clips whose
union covers A; an incomplete union retaining A; overlapping sections counted
once; an A–B–C bridge without A–C authority; a suppressed witness later
removed by FF-078; a one-occurrence superior MD5 inheriting direct support
from recurrent A; opposite verification categories; missing media or pixel
facts; ambiguous quality; and shuffled input yielding the same proposed set.
Run these beside the saved historical corpus and the anchored shadow policy.
The replay must report set differences and terminal candidate counts before a
second runtime shadow policy is considered.

The offline `-event-planner-json -cumulative` replay now implements this
bounded experiment without a production writer. It searches minimum sets of
at most eight eligible direct challengers per anchor, keeps multiple minimum
sets unresolved unless the existing one-clip direct preference yields a unique
winner, and records each witness's measured sections. Its final pass removes
terminal witnesses hidden by FF-078 and restores any anchor without a visible
direct cover. The initial [saved-corpus review](../audits/video-cumulative-coverage-2026-09-23.md)
found no new multi-clip replacement with the sparse measured evidence. This
does not settle the runtime policy or prove that a larger measured corpus will
also have no such cases.

The next local shadow separates **quality-first display** from **redundancy
suppression**. It can insert measured, directly related technically stronger
clips ahead of a current 720p anchor even when each contributes only part of
the anchor's sampled footage. It keeps the anchor as a continuous fallback and
reports direct-union coverage, uncovered spans, projected support, and
visibility separately. It preserves every current anchor's relative order and
skips graph planning explicitly above 64 accepted nodes or 3,000 stored dHash
samples across those nodes.
Two 1080p clips followed by a 720p clip is therefore a valid hypothesis, not
a failure to deduplicate. Full sampled-hash coverage alone does not authorize
removing the 720p clip; useful context, presentation and event attribution
remain open. This additive proposal is specified in the
[shadow decision](../../decisions/2026-09-23-quality-graph-shadow-keeps-fallbacks.md),
and no public rule has changed.

## Gemma 4 12B presentation benchmark

The isolated `scripts/benchmark_video_presentation` tool tests whether
`gemma-4-12b` can supply bounded presentation facts. It sends three
chronological stills from one clip in one request and compares the model's
`none` and `high` reasoning modes sequentially. It uses temperature zero,
strict JSON Schema, a 60-second request deadline and no retries. It rejects any
other model ID.

The model reports visible evidence only:

- capture type, including direct broadcast versus a camera filming a display;
- persistent structural frame and its likely origin;
- persistent native graphics, third-party watermarks and editorial overlays;
- transient graphics that fail the all-three-frame persistence rule; and
- literal evidence such as visible text and screen-capture cues.

The model does not choose the best clip, assign a quality score, infer event
correctness or alter the dHash graph. Local code should continue to own black
padding, active-picture dimensions, cadence, compression and overlap.

Natural cases test retained broadcast and watermark examples. Synthetic
persistent-versus-transient controls test the cross-frame rule, but do not
count as natural-video accuracy evidence. The first corpus does not contain a
sufficient human-labeled set of screen recordings, player chrome, every
broadcast layout or every watermark style. Promotion requires a larger frozen
human-labeled corpus and repeated evidence that failures are safe.

The September 20 behavior screen qualified `none` reasoning for further
research: 8/8 revised calls completed in 10.3–23.1 seconds, all five initial
natural watermark expectations were found, and the persistent/transient
controls were separated. `high` reasoning timed out on seven of eight
exploratory calls. The model retained the persistent synthetic bar as an
editorial overlay rather than a structural frame.

The expanded twelve-clip natural pass found all six held-out attribution
strings and all three transient cases, but missed the human-reviewed FF-052
phone-filming-display case and handled persistent blank masks inconsistently.
Its first pass also recorded seven 60-second deadlines; an idle-gateway
follow-up completed those exact cases in 12.7–17.6 seconds. Runtime design must
therefore treat positive literal presentation observations as bounded evidence,
not treat a missing claim as proof of cleanliness, and keep this inference off
the critical path until admission and fallback behavior is accepted. The model
does not own capture admission, fine presentation subtypes or keeper choice.
See the [frozen report](../audits/video-presentation-planning-2026-09-19.md#gemma-4-12b-presentation-screen--september-20).

The September 21 primary-candidate pass strengthens that boundary. An idle
gateway completed all 37 fixed calls, but the model reported no structural
frame for two visually obvious complex layouts. It did extract useful literal
marks, including an `RMA 2 0 INT` scorebug on a clip attached to Lille–Betis.
That text belongs to future semantic attribution, not to the presentation
quality relation. The presentation projection changed only two of fifteen
primary hypotheses to ambiguity and left known event/content failures intact.

The September 21 combined-contract experiment tested whether the existing
three-frame production clock call could also return compact presentation facts
without a second inference request. The candidate retained the production
clock prompt and frame schema verbatim, then added clip-wide capture type,
structural framing and persistent mark kind/location. It used model-owned
sampling, `none` reasoning, sequential calls and no retries.

The candidate is **not qualified**. The final six-pair screen preserved exact
clock transcription on five successful combined calls and retained a real
`1P` label, but one `2P` response violated the semantic structural-frame
invariant. It also invented `1T` on natural footage whose scorebug contained no
period label. Earlier revisions misread pitch-side `LA LIGA` advertising as a
period label and missed or misclassified persistent hashtags. Prompt
clarification improved the hashtag results but did not make the clock field
stable enough for promotion. The combined median call took 15.0 seconds versus
11.2 seconds for clock-only in the final screen, and mean total tokens rose
from 1,833 to 2,436. No runtime prompt, schema, persistence or selection rule
changed.

## Runtime shadow checkpoint

The accepted first runtime slice is evidence collection, not public keeper
selection. New exact assets run an isolated native-frame pass only after their
placement and required `event.update`. `video-pixel-features-v2` persists
deterministic active-picture and cadence facts;
`quality-graph-additive-shadow-v1` persists both the reviewed slot-preserving
recommendation and the additive graph proposal in one immutable receipt.

The runtime planner deliberately omits the unqualified presentation model. It
uses current anchors, own accepted evidence, exact source support,
same-category validation, compatible direct full-section dHash coverage and
the reviewed technical partial order. It cannot call the public selection
writer. Public clips, rank, visibility, popularity, topology, API/NATS output,
and the production vision request remain unchanged. The implementation is
local and not deployed; the
[decision](../../decisions/2026-09-21-video-quality-starts-with-local-shadow-evidence.md)
owns the operational contract.

This rejects the assumption that adding presentation fields to the critical
clock request is free. A later candidate needs a broader repeated clock corpus,
raw invalid-response retention and an explicit failure policy. Until then,
presentation remains offline evidence rather than a production vision field.

## Delivery sequence

1. Freeze terminology, prompt, schema, input hashes and human expectations.
2. Run the bounded 12B behavior screen without production access.
3. Keep the failed combined clock/presentation candidate out of runtime. If it
   is revisited, require repeated natural and positive-period controls rather
   than prompt-fitting the four anchor clips.
4. Add more natural camera-filming-display cases plus player-chrome and true
   structural-frame positives through the operator review workflow.
5. Extend the landed policy-free node extractor with qualified local
   active-picture and effective-cadence measurements. Keep unknown historical
   values unknown and keep both measurements independent of the model.
6. Replay the staged planner. The frozen six-pair replay combines every
   qualified layer and reports primary plus retained context. The event-wide
   history now includes an anchored replay over current roots and safe retained
   challengers. It preserves disconnected order and proposes only two direct
   replacements. The exact four-clip pixel, 12B and contact-sheet review is now
   complete and leaves both replacements intact.
7. Establish an exact-event semantic eligibility contract for reordering
   disconnected presentation families. Do not overload timestamp verification,
   dHash overlap, direct support, or picture quality with that meaning.
8. Collect the reviewed anchored direct-substitution contract in runtime shadow
   mode. Persist facts and policy versions, not an unexplained composite score,
   and keep restoration authority separate. Shadow evidence does not authorize
   public selection.

Open policy questions remain: the minimum natural corpus, whether a third-party
watermark is a penalty or only a tiebreak, and how much extra context offsets a
small technical loss. Historical evidence already rejects two shortcuts:
literal resolution admission and duration-first replacement.
