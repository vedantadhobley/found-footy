# Native ESPN fixture import

**State:** implemented locally on `feat/espn-primary-provider`, November 9,
2026. No worker registration, production migration, provider transfer or campaign
change. This completes the isolated discovery-to-fixture storage path, not the
[native runtime](./design/proposals/espn-native-runtime.md).

## Discovery

`espn.ScheduleClient` reads the fixed ESPN site-v2 soccer endpoints. It does not
depend on API-Football's fixture list or canonical IDs:

1. Explicit league/tournament slug and season select membership via `/teams`.
2. Adjacent-date `all/scoreboard` inventories supply native match/team IDs.
3. Actual UTC kickoff in `[from, until)` and tracked team identity select matches.
4. Selected matches receive a header-only `all/summary` corroboration for
   competition metadata, orientation, kickoff and current football facts.

The membership seeds choose **teams**, not a fixture-competition whitelist.
Untracked cup opponents and national-team friendlies remain eligible. Season is
explicit because European and calendar-year seasons differ. Team schedules are
not a primary dependency: their exhaustive/pagination semantics remain unproven.
The [independent audit](./design/audits/espn-independent-discovery-2026-11-05.md)
records the source evidence and accepted Turkish Cup coverage gap.

Missing/null inventories, duplicate/conflicting identity, advertised truncation,
ambiguous orientation and metadata disagreement fail explicitly. A successful
empty date inventory is different from unavailable data. No failed request is
converted into fixture deletion or an empty durable roster. Summary incidents
are ignored; this path does not infer participant roles from their array order.

Requests have 15-second deadlines and 10 MiB body limits. Redirects and
source-supplied fetch URLs are refused. Discovery permits at most a 14-day window,
adjacent date requests and 128 selected-match summaries; exceeding a bound is an
error, not silent omission. Ordinary production-size windows are expected to be
smaller; callers can split larger windows rather than raising this budget.
No retry loop, background cache or additional service ships here.
Typed failures preserve HTTP status, cancellation and bounded Retry-After without
raw bodies, credentials or arbitrary transport error text.

`STATUS_FINAL_AET` and `STATUS_FINAL_PEN` now decode as finished. Unknown statuses
remain unknown; `completed=true` and elapsed time do not establish a phase.
Schedule hydration rejects those two finals without consistent explicit period
evidence. The normalized match currently has no separate result-stage field;
native runtime must resolve that representation gap before generic finished
facts can safely finalize shootout results. It must not infer a period from
display time or silently fall back to an ordinary score winner.
Reported kickoffs are retained, including provisional source times. This does
not add a new guarantee about TBD-time precision or resolve stale postponements.

## Application command

`ingest.ESPNImport.Run` composes native membership, discovery and storage. It
unions native team IDs and validates the complete discovered batch before the
first canonical write. Explicit priorities select new competition ordering;
an explicit fallback priority covers unseeded competitions. Existing competition
priority is never rewritten by an import retry.

Each fixture commits independently. If storage fails after a prefix, the caller
receives that committed prefix and the error; retry resolves the same source
references. No all-batch transaction encloses HTTP. This command is not installed
on the current Temporal worker and publishes no NATS messages or workflow starts.
Roster durability, alias placeholders, smart lookahead, notifications and
retention remain integration work in the replacement ingest workflow.
Discovery returns the source competition slug, but this storage slice does not
persist reader routing metadata. Owner onboarding must either durably pin that
verified route or reacquire it from the fixed header endpoint; it cannot derive
a slug from a canonical competition number or assume a worker-local cache.

## Canonical import transaction

`FootballSourceRepo.ImportFixture` uses source identity as its sole lookup key.
It does not match names, swap sides or guess that two nearby kickoffs are one
fixture. Reviewed `BindFixture` mappings preserve old fixture numbers. An
unmapped match allocates a local number and atomically creates the fixture,
typed entity parents/references and current match reference.

Known team/competition references resolve to existing canonical numbers. New
references allocate separately in each namespace. Nonblank names, known phase
and a known positive season are required; unknown season is not stored as zero.
Nullable score/clock facts remain null. Country/round are not fabricated to
look like API-Football metadata.

For an already bound fixture, oriented canonical teams and competition must
agree. A mismatch fails even when the row is otherwise protected. After that:

- Legacy-origin rows are unchanged. Binding is not ownership transfer.
- Active/completed rows are unchanged. Schedule imports are not reconciliation.
- Native staging rows with source authority or events are unchanged.
- Unowned native staging rows accept only newer observations, including date/
  kickoff corrections; the canonical fixture number remains stable.

Fresh fixtures keep the existing lifecycle intent: future scheduled rows stage,
imminent/live rows activate, and fresh terminal history directly completes.
Future postponed rows also stage until due; unlike the old shared API polling
batch, a postponement alone must not allocate an immediate per-fixture reader.
This does not bypass terminal grace for a previously tracked live match. Existing
stored display-status codes remain the compatibility vocabulary; no ESPN payload
is disguised as `apifootball.APIFixture`.

## Schema and cutover constraints

The immutable ordered migration adds `fixtures.origin_source` and a noncycling
BIGINT fixture-number sequence. Origin means creation provenance, not current
authority. Existing rows default to `api-football`; native creates use `espn`.
SQL rejects later origin rewrites. Legacy identity backfill excludes native-origin
fixtures so local numbers cannot become fabricated API-Football references.

Shared fixture readers load stored competition priority, with the previous
numeric ordering retained for unregistered legacy fixtures. REST field names,
NATS subjects, event/share identities and media paths do not change here.

**Allocation stays unwired while raw-ID creation runs.** Sequences cannot predict
future vendor integers. The legacy creation paths must retire or resolve source
IDs before this importer enters a durable environment. Legacy alias/roster
backfill inputs also remain legacy-only; native membership is not written into
that cache. Every retained match selected for migration needs its reviewed
binding before import, or it would deliberately allocate a new fixture.

Tests use minimized HTTP documents, injected transports and disposable
PostgreSQL. They cover international UTC boundaries, source identity/orientation,
truncation/failure, atomic rollback, concurrent/idempotent allocation, reschedules,
protected fixtures, creation provenance and migration preservation. Offline
coverage does not prove live availability or authorize production changes.

The read-only retained-inventory replay passed for eight membership groups and
14 boards. Its knockout-final check preserves actual status/period/score facts
under a synthetic competition-display wrapper because scoreboards lack that
metadata. It does **not** validate real summary acquisition or live incident
delivery. Private source bodies remain outside the public repository; run the
opt-in test with `ESPN_SCHEDULE_RETAINED_ROOT` pointing to a read-only evidence
mount.
