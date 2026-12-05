# ESPN placeholders cannot qualify fixtures

On December 3, two Women's International Friendly fixtures entered the tracked
inventory: ESPN `401937674` (TBD Home–Bangladesh) and `401937676` (TBD Home–TBD Away).
ESPN uses the same placeholder IDs in multiple competitions. The admitting seed
cannot be proven from the retained roster. No women's seed was enabled.

An ESPN slot is not a team for membership or fixture selection. Recognize the
observed slot IDs `131556` and `131554`, and the whole display names `TBD`,
`TBD Home`, and `TBD Away` regardless of case and surrounding/repeated spaces.
Do not match arbitrary substrings or exclude an entire competition.

- Validate the complete source membership inventory before treating its
  non-slot teams as eligible. A response with no eligible teams is a failed
  refresh; it must not overwrite the last good roster.
- A fixture needs at least one tracked side that is not a slot on the scoreboard
  or in the hydrated summary. A stale tracked ID alone is insufficient. The
  other side may be unresolved. Existing fixture refresh and identity guards
  are unchanged.

This does not add women's coverage or repair imported rows. Resolving a
previously bound placeholder to a new real team (such as Singapore in
`401937674`) is a separate identity decision; do not relax the generic binding
check or rewrite historical fixtures to implement eligibility.
