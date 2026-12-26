# Let an explicit ESPN withdrawal explain a goal before discovery

**December 26, 2026 — accepted.** Extends the
[native health rules](./2026-11-16-native-health-keeps-source-and-authority-scope.md).

The [two reviewed VAR reversals](../design/audits/espn-terminal-holds-2026-12-24.md#two-score-corrections-december-26)
affected goals already counted on the scoreboard but never confirmed for
search. Only triggered events previously supplied correction evidence. A
decrease could therefore block the removal that would explain it.

Include current, nonremoved, accepted match goals in the same health query
before discovery starts. Keep them separate from stable plays. Only an
explicit withdrawal of the same source play, with no conflicting team, can
explain a pending goal. Attribute a sparse withdrawal to the accepted team.
Keep that evidence while the goal is pending if the score arrives later.
A confirmed return revokes it. The existing exact score-delta check and
separate shootout checks still apply.

Pending goals do not count as missing stable plays or qualify for the
recent-goal omission allowance. A feed that only drops a pending play
can still require review. This does not fetch historical Core records,
resolve archive disagreements, change the minute timers or relax the
source-wide policy. No new stored field, migration or workflow command.
