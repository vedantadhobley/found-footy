# Native fixture status, results and retirement

Never-started tracking eligibility is separate from terminal retirement. The
default-off [ingestion/controller path](./orchestration/football-ingest.md) now
returns future-rescheduled or six-hour-overdue NS/PST fixtures to staging while
preserving identity, health and affirmative play history. Known-match slow
refresh can reactivate actual play even with an obsolete kickoff; the final
whistle/grace policy below is unchanged.

**State:** implemented locally on `feat/espn-primary-provider`, November 16,
2026, and deployed at `cc977031` on November 20. The
[feed owner](./orchestration/football-feed.md) uses this path. Production selects
ESPN with enforced health/native permission and enabled native source schedules;
see acceptance in the [current rollout](./operations/football-source-cutover.md).
Mutation permission,
including retirement, defaults off in worker composition; enabling it requires
explicit configuration with enforced native health and reviewed cutover. The
[permission decision](./decisions/2026-11-17-native-mutation-and-recovery-permissions-are-explicit.md)
does not change terminal grace or completion obligations. Native semantic health is integrated
through the separate [health boundary](./native-football-health.md).

## Status and result projection

`fixture.RefreshFootballMatch` projects an already-active canonical fixture.
The repository first verifies the source home/away/competition references against
its canonical parents. Names cannot change orientation or identity. Known source
metadata, score and shootout totals use the existing canonical fixture fields;
missing values preserve known facts. Ordinary leaders derive from the score,
shootout winners from explicit shootout totals, and exceptional results from
explicit winner evidence. A live source winner flag is not a final result.

**Metadata fix deployed in `c1794f5f`:** same-outcome exceptional winner omission
preserves the known winner pair. A held status regression cannot clear it or
apply a contradictory reported winner; an accepted new outcome without winner
evidence starts unknown. Explicit accepted corrections still apply, and ordinary
ties still clear the previous leader. Missing country preserves separately
acquired enrichment. See the
[optional-metadata decision](./decisions/2026-11-20-native-optional-metadata-preserves-known-facts.md).

Normalized `Match.FinalStage` records explicit regulation, extra-time or penalty
final meaning independently of the optional clock period. ESPN's named final
status supplies it. Neither a minute nor `completed=true` invents it. A missing
period stays unknown; a conflicting period is cleared with a decoder diagnostic.
Unknown final meaning holds the existing fixture projection but does not suppress
valid incident reconciliation. Identity and invalid-input errors still fail.

Without trusted destructive permission, score decreases and known progress/clock
regressions are held. This pure projection consumes the applied native health
policy; it is not itself the health classifier. Unknown breaks do not establish
extra-time progress.
Fresh historical terminal imports retain their direct-complete path.

## Ordered terminal evidence and grace

`fixture_source_state.terminal_since` records the first **database receipt** of
the current ready terminal episode. Every ordered delivery folds this evidence
before workflow hints can coalesce:

- Ready terminal observations preserve the existing episode or start one.
- Ready known nonterminal observations clear it.
- Unknown phases, acquisition gaps, release and replacement claims preserve it.
- A new authority resets it. Retries neither advance it nor renew eligibility.

Thus terminal → playing → terminal cannot disappear between owner reads. Gaps
do not extend the grace artificially, but completion still requires a current
ready, live, fenced reader. Migration adds a nullable column without inventing
old episode times. This marker is not part of delivery hashes or public DTOs.

`Fixture.TerminalObservedAt` remains the accepted final-whistle display timestamp.
If the canonical fixture remains terminal while an untrusted raw regression is
held, a new raw terminal episode must not replace that display timestamp. Later
retirement therefore cannot bump an already-finished fixture in the frontend.

Native retirement uses the existing one-hour default grace configuration. It
requires known current terminal meaning, elapsed source-episode grace, current
and stored destructive permission, trusted applied health policy, no pending
downstream workflows and no unresolved event obligations. A named untriggered
event blocks even after a gap
cleared its qualifying timer. Pending provisional plays, semantic corrections,
withdrawals and complete omissions remain obligations independently of
`NativeReconcileResult.Pending`. Initial unidentified placeholders do not block.
Partial omission alone is not disappearance evidence.

There is no fixture completion vote counter. Score/event parity and shootout
decisiveness remain completion audit diagnostics, not permanent retirement gates.
Fixture projection, final incident transitions, completion and audit commit in
one transaction with a final database-time authority/session/ordinal/revision
fence. Expired grace with blocked work does not create a hot deadline loop.

The [December 17 reader release](./decisions/2026-12-17-espn-recovery-uses-live-evidence.md)
parks failed post-grace topics without moving them to completed. A reader
stopping does not prove retirement or authorize correction of historical data.

[Archive recovery](./decisions/2026-12-23-archive-final-recovery.md) can
establish a first regulation final for a corroborated, stalled 90+ match.
It starts the same grace clock without adding a display-recency bump.

## Existing public notifications

The owner compares current canonical structural inputs and status with its last
acknowledged publication:

- Initial state, group/score/event/metadata/recency changes: `fixture.update`.
- Clock or status changes within the same group: `fixture.status`.
- No canonical change: no publication.

The structural digest is a private equality check, not a public ordering token.
No new NATS subject or frontend contract is introduced. Async media/phase updates
still use `event.update`. The owner recovers canonical membership during source
gaps, acknowledges only the exact in-flight projection, repairs newer desired
state after that acknowledgement and retries uncertain publication as a full
dirty-ID update. Terminal shutdown drains the final notification.

## Remaining gates

This is not permission to enable production readers or destructive writes.
Source/authority-scoped health, legacy writer isolation, reviewed onboarding and
never-started exit/re-entry are deployed. The
[source-cutover ledger](./operations/football-source-cutover.md) records the
approved migrations, bindings, producer/consumer prerequisites, source selection
and enabled native schedules. Deployment is not natural acceptance of every
terminal/recovery case; the [issue register](./todo.md#aud-provider-espn--migrate-the-primary-football-provider)
retains those validations. An active clock projection does not authorize an
unrelated lifecycle or source transfer, and no credential removal is implied.
