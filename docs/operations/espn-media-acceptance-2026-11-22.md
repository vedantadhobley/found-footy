# ESPN media acceptance — November 22, 2026

Read-only production inspection and isolated public-media acceptance. No
production container, configuration, database, Garage object, workflow or
schedule changed. The optional media implementation was uncommitted and
undeployed during this inspection. The operator confirmed US acquisition context; no location was
inferred from timezone and no proxy/region change was used.

## Production since the prior session

The 01:02–01:04 UTC snapshot found four goals after 23:00 UTC:

| Canonical fixture / ESPN match | Incident | Candidates / public clips |
|---|---|---|
| Dallas–Portland `1649494` / `401933732` | Samuel Sarver 90+4′ | 0 / 0 |
| Miami–Columbus `1649495` / `401933739` | Gonzalo Tapia 9′ | 0 / 0 |
| Same | Taha Habroune 52′ | 0 / 0 |
| Same | Gonzalo Tapia 58′ | 0 / 0 |

Gonzalo Luján's 36′ dismissal also launched discovery. All five runs completed
`twitter_unavailable`: zero usable searches and fifteen unavailable probes.
The latest Tapia run ended at 00:49:21 UTC with timeline HTTP 404 and 48/50
allowance remaining. This is not quota exhaustion or an OCR backlog: there
were no candidates to download or validate.

All four application processes still report `c1794f5f` with zero restarts;
API/workers return healthy responses. Twitter reports search unavailable.
No EventWorkflow was running. Miami's live football reader was ready/current;
its stored score was 0–3 at minute 90. Football ingestion did not cause the
missing candidate inventory.

## Actual MP4 acceptance

`TestMediaLiveAcceptance` ran the current application adapters in a disposable,
read-only worker-runtime container, without production mounts, credentials or
inference. Its three pinned summary reads used US/desktop context. One exact
clip was resolved fresh, downloaded under the real policy/URL/size/time gates,
probed with ffprobe and decoded at two positions with ffmpeg.

| Evidence | Result |
|---|---|
| ESPN match / clip | `401882799` / `50550290` |
| Headline | José Copete scores goal for Valencia |
| Download | 47,452,900 bytes |
| ffprobe dimensions / reported frame rate | 1920×1080 / 59.940 fps |
| Measured duration / bitrate | 57.934 s / 6,552,684 bit/s |
| Download + probe + two frame checks | 1,642 ms |
| Existing hard filter | passed |

The probe exited successfully in 2.06 seconds. It uploaded nothing, ran no
OCR, assigned no popularity and created no candidate/share. Temporary media
was removed by the test; the compiled test binary remains a private `/tmp`
artifact, not a production image or committed media object.
Two successful frame extractions do not establish effective unique-frame rate,
absence of upscaling or full goal-content accuracy.

The contemporaneous Dallas summary listed an older Valiente goal (`50554785`)
and game highlights (`50555170`), not Sarver's late goal. Miami's summary had
an explicit empty video inventory. These are findings for the summary endpoint,
not proof that ESPN's entire catalog contains no other clips.

Dallas clip metadata omits geographic policy, including in the linked official
detail resource. Device/time restrictions are present. The first deliberately
conservative implementation classified this as `unknown_context` and would not
download it. This was a local policy, **not evidence of a US geographic ban**.
The Copete clip explicitly supplies a supported US/CA whitelist. Missing-policy
semantics required a separate decision; no rule was relaxed for that first test.
The later implementation and acceptance below record the explicit change.

## Native clip-to-incident binding found

Summary video projections omit native `gameId` and `plays`. Their linked
official resource, `https://content.core.api.espn.com/v1/video/clips/<clip-id>`,
returns a bounded `videos` collection with those fields. Two sampled detail
resources were independently checked against production source occurrences:

| Clip | Detail gameId / play ID | Actual canonical event |
|---|---|---|
| Valiente `50554785` | `401933732` / `55509650` | Valiente 53′, `96abfa4d-5fe3-445d-8404-4c011debdc86` |
| Copete `50550290` | `401882799` / `55461856` | Copete 41′, `04b12662-f43a-4121-971a-cd7b4379b80a` |

Dallas's second Valiente goal at 55′ is a different play, `55509729`;
Sarver's goal is `55511417`. The first clip must not be routed to those events
merely because names or nearby clocks match. Valiente's source athlete ID also
matches the detail category (`359922`). Both detail samples have
`premium=false` and `syndicatable=true`; this report does not infer a license
from those undocumented flags.

The existing identity relationship is sufficient to find a current incident:
`events.source_occurrence_id → source_occurrences.id`, checked against source,
native match, `play_id`, `current_event_id` and `current_generation`. No new
football identity or public event key is needed.

**Proposal at first inspection:** acquire fixed-origin clip detail with
bounded caching, require exact match/clip identity, and prefer explicit native
play bindings. A nonempty binding to another play must reject routing; it must
not fall back to headline inference. Unavailable detail must not masquerade as
absent binding. Define the limited fallback for genuinely unbound/legacy clips,
retain normal clock/content validation, and persist enough typed evidence for
download retries and recovery. This needs one bounded detail acquisition per
new clip, not another service, schedule or frontend contract.

The initial headline-only implementation also missed the observed
`Valiente slots in the goal` wording. Native binding addresses both that recall
gap and the more important two-goals-by-one-player ambiguity. Do not claim this
improvement was already implemented at that first inspection.

## Native implementation and second live acceptance

The follow-up now removes headline/name/publication-time guessing from ESPN
nomination. The current native event supplies the expected match/play context.
The existing download activity resolves fresh fixed-origin clip detail and
rejects unbound or other-play clips before CDN bytes. It does not add a workflow,
queue or batch wait. All ordinary hash, vision, selection and publication gates
remain; workflow tests require those calls and prevent vision rejects reaching
placement. All candidate inserts, including placement before observation, share
one source/occurrence validation path.

Missing geo/device fields remain unknown rather than fabricated restrictions.
The now-explicit rule permits an ordinary request in the confirmed context;
provided lists/types, premium flags, embargo/expiry and CDN denials still govern
access. No proxy, authentication or region change is used.

The current adapter's isolated US/desktop probe passed both real cases:

- Clip `50554785` rejected for Valiente's 55′ play `55509729` in 0.18 seconds,
  before any CDN download. Its actual binding is 53′ play `55509650`.
- The exact 53′ binding downloaded 80,914,656 bytes, reported 1920×1080 at
  59.940 fps, 59.072 seconds and 10,958,106 bit/s. Download, ffprobe and two
  decoded-frame checks took 4,857 ms; existing hard filtering passed.

The positive test exited successfully in 5.17 seconds. Neither case ran OCR,
persisted candidate/share data, uploaded to Garage or changed production.
Reported frame rate is not a measurement of effective unique frames or upscale
absence. Deployment, source enablement and natural-event acceptance are still
separate gates.

Local validation also passed fast engineering gates, the full PostgreSQL and
scenario suite, race tests for affected packages and application binary builds.
Mocked workflow tests prove the unchanged vision rejection/placement boundary;
they do not substitute for natural-event production acceptance.

## Separate lifecycle finding

Three finished fixtures remain active with unavailable/catching-up readers and
`catch_up_timeout`: Parma–Roma `1550205`, Alavés–Deportivo `1570453`, and
Amed–Rizespor `1584466`. Their retained terminal times are November 21 at
18:50, 14:55 and 14:53 UTC respectively. They account for three of the four
running FootballFeed workflows, not running video searches.

This is a verified retirement/recovery symptom. Diagnose its readiness/health
gates separately; this acceptance did not force completion, reset source state,
cancel readers or alter grace policy.
