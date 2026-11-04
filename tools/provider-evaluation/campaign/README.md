# Finite multi-day provider campaign

This independent module coordinates the existing repaired per-fixture recorder.
It does not import Found Footy application packages, query its database, publish
NATS messages, use Twitter or inference, or alter canonical data.

The approved campaign ends **2026-11-10T05:00:00Z**: midnight after Monday,
November 9 in America/New_York. The UTC boundary includes the November 1 DST
change. No request or new recording is allowed beyond it; children receive
cancellation and at most ten seconds to flush reports before forced termination.

## Discovery and coverage

The coordinator refreshes the existing Found Footy REST snapshot once a minute
and considers kickoffs from five hours ago through the next day. It caches
adjacent-day ESPN `all` scoreboards for ten minutes and corroborated event
summaries for a day, invalidating summaries when board identity changes.
Competition mappings and source-name aliases are explicit and testable;
participants, orientation and kickoff proximity must agree. Each child repeats
the existing exact-ID/name/kickoff preflight before recording.

Unmapped competitions, unavailable inventories, identity disagreements,
ambiguity and capacity waits stay visible in `campaign.json`; they are not
silently counted as coverage. Turkish and Canadian cup mappings are unsupported
until independently verified. No fuzzy club matching or canonical-ID migration
is performed. A large reschedule or participant refinement creates a new
generation and timing baseline, preserving the old segment.

Discovery allows at most sixteen date inventories and sixty-four new summaries
per cycle. The current lookahead needs fewer dates. Response bodies are capped
at 10 MiB, requests time out after fifteen seconds, redirects are refused and
HTTP 429 pauses discovery/new admission for Retry-After (fifteen minutes when
absent). Any recorder/discovery HTTP 401/403 stops the entire campaign rather
than switching identity or bypassing access restrictions.

## Resource and recording bounds

- One Docker service: 8 GiB RAM/no swap, four CPUs and 512 PIDs. The coordinator
  has a 128 MiB Go soft limit; at most thirty-two children each have a 192 MiB soft
  limit and one Go processor. Limits are ceilings, not reserved memory.
  The October 30 fixture snapshot has a twenty-two-window concurrency peak on
  October 31; the larger bound covers that measured overlap with headroom.
- A child records from kickoff minus ten minutes through five hours after that
  start. Late admission shortens the window; the campaign deadline can shorten
  it further. Partial windows are never reported as full match captures.
- At most 512 child attempts, 64 MiB of observations per child and a 16 GiB
  campaign stop threshold. The threshold is checked once per discovery tick;
  active child writes/flushes can overshoot it, bounded by their existing caps.
- Source logs are private and capped at 64 KiB per segment. Recorder startup
  and finished markers, report identity/status and positive observations are
  required; exit zero alone is not successful coverage.
- Atomic bounded state and an exclusive filesystem lock prevent overlapping
  coordinators. A crash retry preserves interrupted segments and starts a new
  baseline without overwriting recordings. Changed configuration is refused.

The Compose restart policy permits at most three failure retries. Successful
deadline/access/resource stops exit and do not restart. This is not a guarantee
of automatic host-reboot recovery; any observed gap remains a gap. A manually
restarted terminal campaign makes no requests. A fresh campaign needs fresh
approved scope and evidence; never repurpose the October 24 cohort directory.

## Run and inspect

The active November 4 continuation uses the
[CDN continuation override](../campaign-cdn-continuation.compose.yaml) in addition
to the base Compose below. Its [rollout record](../../../docs/history/espn-cdn-continuation-2026-11-04.md)
pins the image, fresh evidence directory and remaining aggregate budgets.
Do not resume the original directory with a different image or omit the override.

Use the [parent runbook](../README.md) to build the image. Set
`ESPN_TRIAL_IMAGE` to its validated immutable tag and `ESPN_TRIAL_DATA` to a
fresh directory owned by UID/GID 1000, mode 0700, under
`~/workspace/data/found-footy/`. Do not load production `.env`:

```bash
docker compose --env-file /dev/null -f tools/provider-evaluation/campaign.compose.yaml -f tools/provider-evaluation/campaign-cdn-continuation.compose.yaml config --quiet
docker compose --env-file /dev/null -f tools/provider-evaluation/campaign.compose.yaml -f tools/provider-evaluation/campaign-cdn-continuation.compose.yaml up -d
docker compose --env-file /dev/null -f tools/provider-evaluation/campaign.compose.yaml -f tools/provider-evaluation/campaign-cdn-continuation.compose.yaml logs --tail 30
```

`campaign started` plus a fresh successful discovery timestamp in
`campaign.json` proves the coordinator is armed. `recording verified` proves a
particular recorder started; a waiting pair or PID does not. Each terminal
segment retains its original pair, completion class, reason and report path.
The final `campaign terminal` record and state explain deadline, interruption,
access or storage termination. Campaign completion is not a claim that every
fixture matched or that every recorded match had a complete window.
