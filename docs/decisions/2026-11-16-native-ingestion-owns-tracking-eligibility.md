# Native ingestion owns tracking eligibility

## Decision

The default-off ESPN runtime uses explicit league/season membership seeds, a
durable complete-roster cache, native schedule ingestion and source-fenced
fixture onboarding. It does not reuse API-Football payloads or its roster cache.
The [native ingestion ledger](../orchestration/football-ingest.md) records the
implemented commands and workflows.

Membership selects teams across competitions. A verified match header supplies
the actual reader competition route; a seed league or canonical competition
number cannot substitute for that route. Store it with its observation time.
Reject stale route changes and drain the old reader before the same authority
starts on the corrected route.

Keep a genuinely never-started NS/postponed fixture at fast cadence until six
hours after its reported kickoff. A future reschedule or expired window returns
it to staging and revokes reader readiness. Existing slow schedule checks remain
the intended fifteen-minute recovery cadence, including when the obsolete
kickoff falls outside current date inventories. An explicit live observation
reactivates it even with an old kickoff. No fixture is deleted or force-completed;
no new lifecycle state or permanent polling service is needed.

Affirmative play evidence is monotonic. A later NS/PST or zero score cannot prove
that a previously playing fixture never started. Played/event/downstream history
is not reset or automatically transferred. Fresh terminal history keeps its
direct-complete path; an already tracked fixture keeps normal terminal grace.

Automatic initial authority applies only to native-origin fixtures. A legacy
binding alone grants no authority: an explicit per-fixture review must attest
never-played eligibility and verify identity, orientation and expected epoch.
Starting/restarting a workflow does not increment that epoch or clear recovery
holds/refusal.

## Release boundary

This decision implements local code and tests, not a production cutover. The
runtime remains disabled, creates no native Temporal schedules and keeps
destructive permission caps false. Before native allocation is enabled, retire
the raw-ID legacy creators, pause and drain their schedules/executions, review
retained mappings/carryovers, accept consumer nullability and perform bounded
live/restart acceptance. Paid-client removal and schedule/source selection are
the next separately reviewed slice.
