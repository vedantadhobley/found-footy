# ESPN independent fixture-discovery audit — November 5, 2026

**Disposition:** bounded read-only audit for `AUD-PROVIDER-ESPN`, not a provider
cutover. Follow the [primary-provider proposal](../proposals/espn-primary-provider.md)
for the migration design and [issue register](../../todo.md) for current work.

## Result

ESPN's current league/tournament membership supports our tracked-team policy:
all **192** cached teams have one-to-one counterparts. Independent date-wide
discovery identifies **157 of 160** retained Found Footy fixtures in the audit
window: 155 agree on participants, competition and kickoff; two have differing
kickoffs. Three Turkish Cup fixtures remain unavailable through the tested ESPN
surfaces. After reviewing this audit, the operator
[accepted that coverage tradeoff and confirmed the ESPN migration](../../decisions/2026-11-05-espn-becomes-primary-football-provider.md).
The coverage finding remains; it is no longer an unresolved provider-choice gate.

This validates useful discovery behavior, not live incident completeness,
long-term source availability or every competition/season transition.

## Method and evidence

- Captured tracked teams and fixture metadata in a scoped PostgreSQL READ ONLY
  transaction at 09:38:09 UTC. No paid-provider calls or credentials were used.
- The main comparison window is October 29 inclusive through November 9
  exclusive, UTC. Found Footy's snapshot contains 160 fixtures, with its latest
  populated kickoff date November 7.
- Independently fetched ESPN's eight configured membership groups, then thirteen
  adjacent-date `all` scoreboards, October 28 through November 9. Filtered by
  **ESPN's member team IDs**, not by Found Footy's fixture list. Actual UTC
  kickoffs determine inclusion; adjacent query dates cover source date semantics.
- Compared participant IDs, home/away orientation, competition and kickoff.
  Native league IDs from event UIDs were corroborated with membership metadata,
  verified league links and Conference League metadata. No unresolved competition
  or ambiguous fixture pairing remained. Kickoff disagreements were reported
  separately, not hidden by widening the ordinary fifteen-minute pairing bound.
- Used 152 retained side-aligned header observations from 76 successful campaign
  reports to establish 132 conflict-free team-ID candidates. Of those, 130 belong
  to the tracked membership set. The other 62 membership mappings use exact or
  explicitly reviewed source names. These are audit crosswalk candidates, not
  production database bindings.
- Reviewed nine membership name differences and additional opponent aliases.
  Examples: Newcastle/Newcastle United, Deportivo La Coruna/Deportivo,
  USA/United States, Inter Miami/Inter Miami CF and Los Angeles FC/LAFC.
  Recorded these locally; no application or running-campaign alias map changed.
- Corroborated remaining differences with the competition catalog, three Turkish
  clubs' recent schedules and two French clubs' upcoming schedules. Added one
  historical national-team date spot-check from retained production metadata.

There were **32 successful public ESPN GETs**: 29 retained responses totaling
18,898,867 body bytes, plus three initial shape probes. The retained requests ran
09:42:42–09:51:56 UTC. The one-shot tool reused the current campaign's bounded
HTTP client and exact/reviewed name rules. It added native participant-ID
retention instead of reusing the campaign's name-only compact identity.
Requests had fifteen-second timeouts and 10 MiB body limits; redirects were
refused, and access refusals/rate limits would stop the run. No inference,
Twitter, Garage, NATS publication, canonical mutation or service restart ran.

Private operator evidence is retained under workspace data at
`data/found-footy/provider-inventory-2026-11-05/`: snapshots, source responses,
request hashes/times, initial/final reports, reviewed aliases, retained binding
evidence and the finite audit source/tests. The original campaign directories
and running recorder are unchanged. Raw vendor responses are not committed.

## Membership comparison

Every row uses ESPN season 2026 and resolves to the same team membership as the
captured Found Footy cache, after explicit source-name reconciliation.

| Seed | ESPN slug | Found Footy | ESPN |
|---|---|---:|---:|
| World Cup participants | `fifa.world` | 48 | 48 |
| Premier League | `eng.1` | 20 | 20 |
| Ligue 1 | `fra.1` | 18 | 18 |
| Bundesliga | `ger.1` | 18 | 18 |
| Serie A | `ita.1` | 20 | 20 |
| La Liga | `esp.1` | 20 | 20 |
| Süper Lig | `tur.1` | 18 | 18 |
| MLS | `usa.1` | 30 | 30 |

Membership equality does not prove all future fixtures or rollover behavior.
World Cup membership is a selection policy, not a claim to track every national
team in the world. Untracked opponents may still appear against tracked teams.

## Fixture comparison

The 155 ordinary pairs cover seven domestic leagues, the English League Cup,
Copa del Rey, Champions League, Europa League and Conference League. The
additional two French pairs agree on participants and competition but disagree
on kickoff. Thus 157 fixtures are identifiable; only 155 have full schedule
agreement. These include completed, active and future fixtures—not 155 played
matches or 155 validated live incident streams.

ESPN independently returned 192 in-window fixtures involving tracked teams.
The remaining **35** are all November 8, beyond the current Found Footy
snapshot's populated date horizon. They are not demonstrated production misses.
No unmatched ESPN fixture remains inside the populated dates after separating
the two kickoff disagreements.

### Turkish Cup: three tested-route coverage gaps

| Found Footy ID | Fixture | Kickoff UTC |
|---|---|---|
| `1645430` | Gençlerbirliği–Karaköprü Belediyespor | October 29, 12:30 |
| `1645437` | Kasımpaşa–Çorluspor 1947 | October 29, 15:00 |
| `1645429` | Fethiyespor–Eyüpspor | November 4, 10:00 |

None appears in the fetched date-wide inventories or the tested clubs' recent
all-competition schedules. The complete 220-entry competition catalog has
`tur.1` but no Turkish Cup reference. This is a replacement-coverage risk, not
proof that no undocumented ESPN endpoint could ever contain those matches.
Recent team schedules are corroboration, not a guarantee of exhaustive history.

### French kickoff disagreements

| Fixture | Found Footy UTC | ESPN UTC |
|---|---|---|
| Auxerre–Paris FC, November 7 | 16:15 | 18:00 |
| PSG–Troyes, November 7 | 19:45 | 20:05 |

Found Footy IDs are `1552811` and `1552815`; ESPN IDs are `401876411` and
`401876407`. ESPN's scoreboard and the respective team schedules agree with
one another. Found Footy retained the other values after its 09:45 UTC staging
poll. This audit does not establish which real-world kickoff is correct, and
made no schedule repair.

## Historical national-team spot-check

One October 6 scoreboard contains counterparts for all twelve selected retained
fixtures, including early October 7 UTC friendlies. Eleven agree on orientation
and kickoff after the explicit FYR Macedonia/North Macedonia alias. This gives
positive lookup examples outside World Cup competition: friendlies and Nations
League fixtures involving teams seeded from World Cup membership.

The remaining fixture is an **orientation conflict**, not a missing match:
Found Footy `1644165` lists Saudi Arabia home and UAE away; ESPN `401928263`
lists UAE home and Saudi Arabia away at the same October 6, 18:00 UTC kickoff.
Do not automatically bind or swap it. This audit did not establish which source
has the real home designation. No incident/video parity claim follows from
this historical lookup spot-check.

## Implementation consequences

1. Keep the league/tournament membership → team-ID set → cross-competition
   fixture filter. The independent lookup works on the tested scope; a permanent
   name-based fixture matcher is unnecessary after source onboarding.
2. Require reviewed identity bindings and explicit source authority at cutover.
   Kickoff and home/away disagreements must not silently force a fixture match.
3. Record Turkish Cup coverage as an accepted upstream limitation under the
   subsequent decision above. Do not paper over it with team aliases or reopen
   provider selection because full API-Football coverage is not reproduced.
4. Add these real name, date-boundary, kickoff and orientation cases to migration
   regressions. Season rollover, reschedules across dates and comprehensive
   international coverage still need targeted acceptance.
5. Continue the separate rich-feed/observation work. This audit does not prove
   a summary-only incident adapter or remove the need for completeness guards.

Five focused offline tests, race detection, vet, compilation and cached replay
passed. The reusable application and running campaign source are unchanged;
the small finite audit harness is retained with its evidence, not added as a
new production service or permanent application abstraction.
