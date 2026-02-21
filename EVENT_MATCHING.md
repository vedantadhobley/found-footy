# Event Matching — Re-Attribution Recovery

**Branch:** `feature/event-matching`  
**Parent:** `main` at `8386d96`

## Problem

When the API re-attributes a goal — player name changes, goal becomes own goal, scorer correction — the event disappears from the API and a new event appears in its place. Because our event ID encodes `player_id` and `team_id`:

```
{fixture_id}_{team_id}_{player_id}_{type}_{sequence}
```

...the new event gets a completely different ID. The current system treats this as two independent events:

1. **Old event (removed)**: Enters the drop workflow pipeline. After 3 monitor cycles (~90 seconds), it's deleted along with all its S3 videos.
2. **New event (detected)**: Starts from scratch — debounce from 0, wait 3 polls (~90s), resolve aliases, search Twitter 10 times (~10 min).

**By the time the new event finishes searching, 30+ minutes have passed since the actual goal.** Twitter's freshest video results are long gone. The videos we already had from the original event — which showed the same goal — are deleted.

### Real Example: Garcia Own Goal (2026-02-17)

1. `T+0:00` — Goal detected. Event ID: `123456_100_Garcia_Goal_1`. Videos downloaded, uploaded to S3.
2. `T+25:00` — API corrects: it was an own goal. Event `123456_100_Garcia_Goal_1` disappears. New event `123456_200_OpponentPlayer_Goal_1` appears (own goals get attributed to the scoring team, different `team_id`).
3. `T+25:00` — Old event enters drop pipeline. Videos scheduled for deletion.
4. `T+27:30` — Old event deleted (3 drop cycles). S3 videos gone.
5. `T+27:30` — New event starts fresh debounce.
6. `T+29:00` — New event stable (3 polls). TwitterWorkflow starts.
7. `T+39:00` — TwitterWorkflow finishes. But searching "Garcia own goal" 30 minutes late yields poor results.

**The videos we deleted at T+27:30 literally showed the same goal moment.** We just didn't know the attribution would change.

---

## Solution: Same-Cycle Event Matching

When an event is removed and a new event appears **in the same monitor cycle**, check if they represent the same goal moment. If they match, carry the old event's state (videos, workflows, tracking fields) over to the new event instead of starting fresh.

### Matching Criteria

Two events match if ALL of the following are true:

| Criterion | Why |
|-----------|-----|
| **Same monitor cycle** | Removed and added in the same `process_fixture_events` call |
| **Same `_score_after`** | The unique intermediate scoreline fingerprint — see below |
| **Same minute** | `time.elapsed` matches (both events refer to the same match moment) |
| **Event type = Goal** | Only goal events are matchable (the only trackable events we have) |

### Why `_score_after` Is the Primary Signal

Every goal in a match produces a unique intermediate scoreline. If the match is 0-0 and a goal goes in, `_score_after` becomes `{home: 1, away: 0}`. The next goal makes it `{home: 1, away: 1}`, and so on. **No two goals in the same match can produce the same `_score_after`** — it's a monotonically increasing fingerprint.

This is the strongest matching signal we have because:
1. It's **unique per goal** within a match — eliminates false positives entirely
2. It's **stable across all re-attribution types** — the actual scoreline doesn't change when the API corrects who scored
3. It's **already computed and stored** on every event via `calculate_score_context()`

The minute check is a sanity belt — it should always agree if `_score_after` matches, but confirms we're not matching across different goal moments due to a data anomaly.

### Re-Attribution Types Covered

This matching handles **any** re-attribution where the physical goal is the same:

| Scenario | What changes | `_score_after` | Match? |
|----------|-------------|----------------|--------|
| **Scorer correction** | `player_id` changes, same `team_id` | Identical | ✅ |
| **Goal → Own Goal** | `team_id` AND `player_id` change | Identical (see API Verification) | ✅ |
| **Assist change** | Only `assist` field changes | Identical | ✅ (but event ID unchanged, so no matching needed) |
| **Minute drift** | `time.elapsed` shifts ±1 | Identical | ❌ Minute mismatch — see Edge Cases §7 |
| **VAR disallowed goal** | Event removed, no replacement | N/A — no new event | ❌ No match, normal drop flow |

### API Verification: Own Goal Attribution

Verified against the real API-Football data (Atletico Madrid 4-0 Barcelona, 2026-02-12, fixture `1520391`):

```
6'  E. Garcia (Atletico Madrid, id=530) — Own Goal
14' A. Griezmann (Atletico Madrid, id=530) — Normal Goal
```

Garcia is a **Barcelona** player (id=529), but his own goal event has `team.id = 530` (Atletico Madrid — the team that **benefited**). The API convention is:

- **`team.id`** = the team whose score increased (benefiting team)
- **`player`** = the actual player involved (the one who committed the OG)

This means `calculate_score_context()` computes `_score_after` correctly for own goals without any special-casing — `team.id` always points to the benefiting side, so incrementing that team's score is correct.

**Implication for matching:** When a Normal Goal by Garcia (Barcelona, `team.id=529`) gets corrected to an Own Goal by Garcia (now `team.id=530`, Atletico), the `_score_after` dict is identical in both cases — the same team's score went up by 1. The matching works.

### What Gets Carried Over

When a match is found, the new event **inherits** the old event's accumulated state:

| Field | Carry Over? | Notes |
|-------|-------------|-------|
| `_monitor_workflows` | ✅ Yes | Already debounced — don't re-debounce |
| `_monitor_complete` | ✅ Yes | Twitter already started |
| `_download_workflows` | ✅ Yes | Downloads already registered |
| `_download_complete` | ✅ Yes | May already be done |
| `_first_seen` | ✅ Yes | Original detection time |
| `_discovered_videos` | ✅ Yes | URLs already found |
| `_s3_videos` | ✅ Yes | **Critical** — preserve uploaded videos |
| `_download_stats` | ✅ Yes | Pipeline statistics |
| `_twitter_aliases` | ❌ No | Recompute — player name changed |
| `_twitter_search` | ❌ No | Recompute — player name changed |
| `_score_after` | ❌ No | Recompute from live data (should be identical — used for matching) |
| `_scoring_team` | ❌ No | Recompute from live data |
| `_drop_workflows` | ❌ No | Reset (event is present now) |
| `_monitor_count` | ❌ No | Deprecated field, reset |

### What the New Event Gets

The new event is stored with:
- **New `_event_id`** — the new event ID (new player, possibly new team for OG)
- **New raw API fields** — `player`, `team`, `type`, `detail`, `time` from the live event
- **Carried-over tracking state** — all the fields in the "✅ Yes" column above
- **Recomputed context** — `_twitter_search`, `_twitter_aliases`, `_score_after`, `_scoring_team`
- **New field: `_matched_from`** — the old event ID, for audit trail

The event ID is the event's identity in MongoDB and S3. When it changes, the new event effectively **replaces** the old one in `fixtures_active`. The S3 videos are carried over by reference (`_s3_videos` array) — the actual S3 keys still contain the old event ID in their paths, but that's fine. S3 keys are opaque strings; we never derive event IDs from them.

### What Happens to the Old Event

The old event is **deleted without S3 cleanup** — because we're transferring its videos to the new event, not discarding them.

---

## Algorithm

Inside `process_fixture_events()`, between computing `new_ids` / `removed_ids` and processing them:

```
1. Compute new_ids = live_ids - active_ids
2. Compute removed_ids = active_ids - live_ids
3. NEW: Try to match removed events with new events
4. Process unmatched new events (normal flow)
5. Process unmatched removed events (normal drop flow)
6. Process matched pairs (carry over state)
7. Process matching_ids (normal flow, unchanged)
```

### Matching Algorithm (Step 3)

```python
def find_event_matches(
    new_ids: set[str],
    removed_ids: set[str],
    live_events: list[dict],
    active_events: dict[str, dict],  # active_map
    fixture_data: dict,              # for score_after computation
) -> list[tuple[str, str]]:          # [(removed_id, new_id), ...]
    """
    Find removed/new event pairs that represent the same goal moment.
    
    Uses _score_after as the primary fingerprint (unique per goal in a match)
    plus minute as a sanity check.
    
    Returns list of (removed_event_id, new_event_id) tuples.
    Each event ID can appear in at most ONE match (1:1 matching).
    """
    matches = []
    used_new = set()
    used_removed = set()
    
    for removed_id in removed_ids:
        if removed_id in used_removed:
            continue
        removed_event = active_events[removed_id]
        removed_minute = removed_event.get("time", {}).get("elapsed")
        removed_score_after = removed_event.get(EventFields.SCORE_AFTER)
        
        if removed_minute is None or not removed_score_after:
            continue
        
        for new_id in new_ids:
            if new_id in used_new:
                continue
            new_event = next(
                (e for e in live_events if e.get("_event_id") == new_id), None
            )
            if not new_event:
                continue
            
            new_minute = new_event.get("time", {}).get("elapsed")
            new_score_after = calculate_score_context(
                fixture_data, new_event
            ).get(EventFields.SCORE_AFTER)
            
            if (new_score_after == removed_score_after
                    and new_minute == removed_minute):
                matches.append((removed_id, new_id))
                used_new.add(new_id)
                used_removed.add(removed_id)
                break  # Move to next removed event
    
    return matches
```

### Processing Matched Pairs (Step 6)

```python
for removed_id, new_id in matched_pairs:
    removed_event = active_map[removed_id]
    new_live_event = next(e for e in live_events if e.get("_event_id") == new_id)
    
    # Build new event with carried-over state
    carried_state = {
        EventFields.MONITOR_WORKFLOWS: removed_event.get(EventFields.MONITOR_WORKFLOWS, []),
        EventFields.MONITOR_COMPLETE: removed_event.get(EventFields.MONITOR_COMPLETE, False),
        EventFields.DOWNLOAD_WORKFLOWS: removed_event.get(EventFields.DOWNLOAD_WORKFLOWS, []),
        EventFields.DOWNLOAD_COMPLETE: removed_event.get(EventFields.DOWNLOAD_COMPLETE, False),
        EventFields.FIRST_SEEN: removed_event.get(EventFields.FIRST_SEEN),
        EventFields.DISCOVERED_VIDEOS: removed_event.get(EventFields.DISCOVERED_VIDEOS, []),
        EventFields.S3_VIDEOS: removed_event.get(EventFields.S3_VIDEOS, []),
        EventFields.DOWNLOAD_STATS: removed_event.get(EventFields.DOWNLOAD_STATS, {}),
        "_matched_from": removed_id,  # Audit trail
    }
    
    # Delete old event (NO S3 cleanup — videos are being transferred)
    store.fixtures_active.update_one(
        {"_id": fixture_id},
        {"$pull": {"events": {EventFields.EVENT_ID: removed_id}}}
    )
    
    # Add new event with carried state + fresh API data
    enhanced = create_matched_event(
        live_event=new_live_event,
        event_id=new_id,
        carried_state=carried_state,
        fixture_data=fixture_data,
    )
    store.add_event_to_active(fixture_id, enhanced, carried_state[EventFields.FIRST_SEEN])
    
    log.warning(activity.logger, MODULE, "event_matched",
                "Re-attributed event matched — state carried over",
                old_event_id=removed_id, new_event_id=new_id,
                minute=new_live_event.get("time", {}).get("elapsed"),
                videos_carried=len(carried_state.get(EventFields.S3_VIDEOS, [])),
                monitor_complete=carried_state[EventFields.MONITOR_COMPLETE],
                download_complete=carried_state.get(EventFields.DOWNLOAD_COMPLETE, False))
```

---

## Edge Cases

### 1. Multiple goals at the same minute by the same team

Two Team A goals at minute 45 both get removed and re-added. With `_score_after` as the primary signal, this **cannot mis-pair** — each goal produces a different intermediate scoreline (e.g., first goal makes it 1-0, second makes it 2-0). The `_score_after` values are different, so each removed event matches only its correct replacement.

This is a strict improvement over the original `_scoring_team + minute` approach, which could have swapped them.

### 2. Genuine VAR removal + coincidental new goal at same minute

Team A scores at minute 30, VAR removes it. Meanwhile, Team A scores a legitimate new goal also at minute 30. With `_score_after`, these produce **different scorelines** — the VAR'd goal had `_score_after = {home: 1, away: 0}` when it was stored, but after VAR removes it and a new goal goes in, the API recalculates all events and the new goal also has `_score_after = {home: 1, away: 0}`.

**Wait — these could still match.** The stored `_score_after` from the VAR'd goal and the freshly computed `_score_after` for the new goal are the same (both represent the first goal of the match). This is the one scenario where a false positive is theoretically possible.

**Mitigation:** This is extremely unlikely — VAR reviews take time, and the removal + new goal would need to appear in the exact same 30-second monitor cycle. If it does happen, the new goal inherits the old goal's videos (which show a goal at the same match moment). The pipeline will still search for fresh videos. No permanent data loss — just some stale videos in the mix temporarily.

### 3. Event flickers across multiple cycles

Event disappears in cycle N, reappears in cycle N+1, disappears in N+2 with a new player. Since matching only happens within a single cycle (same call to `process_fixture_events`), this won't trigger matching. The event reappearance in N+1 clears `_drop_workflows` (existing behavior), and the N+2 disappearance starts a fresh drop count.

**Result:** No matching occurs. The event follows the normal remove → drop → delete path. This is correct — if the event reappeared in between, the API wasn't doing a simple re-attribution.

### 4. Own goal: team_id changes

Event ID includes `team_id`. A goal by Player X (Team A) becoming an own goal means the API now attributes it to the benefiting team. So both `team_id` AND `player_id` change in the event ID.

**Why matching still works:** We compare `_score_after`, which reflects the actual scoreline. The same net received the ball — the scoreline is identical regardless of attribution. Verified against real API data (see API Verification section above).

### 5. In-flight TwitterWorkflow or DownloadWorkflow

If the old event had `_monitor_complete=true` and a TwitterWorkflow is currently running, event matching creates a problem: the in-flight workflow has the **old** event ID and **old** player name baked into its `TwitterWorkflowInput`. It can't find the old event in MongoDB anymore (it's been replaced), and its search terms may be stale.

**The ideal:** The in-flight TwitterWorkflow inherits the new event identity and continues — it's already found videos, has team aliases resolved, and is mid-search loop. Restarting from scratch wastes 10+ minutes.

**The difficulty:** Temporal workflows receive input once at start. `input.event_id` and `input.player_name` are used throughout — for MongoDB lookups, DownloadWorkflow child starts, deduplication checks, and logging. There's no built-in way to mutate these mid-execution. Options:

1. **Signal the workflow** with updated event data (new event ID, new player name). This would require redesigning TwitterWorkflow to listen for an update signal and swap its internal state. Doable but non-trivial — every activity call that uses `event_id` would need to reference a mutable field.
2. **MongoDB redirect layer** — store an `old_event_id → new_event_id` mapping so activities transparently resolve the current ID. Doesn't help with search terms (player name is in-memory, not from MongoDB).
3. **Accept stale search terms** — the old player name often still finds the same goal clips. "Garcia goal Atletico" finds the same videos whether it's officially a Garcia goal or a Garcia own goal. The videos show the same moment regardless. But the DownloadWorkflows would still reference the old event ID for MongoDB writes — those would fail.
4. **Accept the gap** — if `_download_complete=true`, everything is done and carried over cleanly. If `_download_complete=false`, some in-flight downloads may fail (old event ID gone), but carried-over `_s3_videos` and `_discovered_videos` preserve what was already captured.

**Current decision:** Defer. For v1, carry over `_monitor_complete=true` as-is. The orphaned TwitterWorkflow will error on MongoDB lookups and terminate. If `_download_complete=false`, the new event has whatever videos were already uploaded (carried over in `_s3_videos`). This means we may end up with fewer than 10 downloads for re-attributed events, which is acceptable — we already have videos of the goal moment.

**Future consideration:** Option 1 (signal-based update) is the cleanest long-term solution. It would let the workflow seamlessly adopt the new identity mid-loop. Worth implementing if re-attributions happen frequently enough that the video quality gap matters.

### 6. No match found (genuinely different events)

If a removed event has no matching new event (different minute, different `_score_after`, etc.), it follows the existing normal path: drop workflow tracking, deletion after 3 cycles.

### 7. Minute drift during re-attribution

The API occasionally shifts `time.elapsed` by ±1 minute during a re-attribution (e.g., 44' → 45'). Our event IDs are sequence-based so they don't encode minute, but our matching requires exact minute match.

**If this turns out to be a real problem:** Relax the minute check to `abs(new_minute - removed_minute) <= 1`. Since `_score_after` is already unique per goal, the ±1 tolerance doesn't introduce false positives — it just prevents missed matches. But start with exact match and only relax if we see missed matches in production logs.

---

## What Doesn't Change

- **Event ID format** — stays `{fixture_id}_{team_id}_{player_id}_{type}_{sequence}`
- **Normal debounce flow** — events without matching still go through 3-poll debounce
- **Normal drop flow** — events without matching still go through 3-drop deletion
- **S3 video structure** — videos carry over as-is, no re-upload needed
- **UploadWorkflow** — unchanged, uses event ID from MongoDB
- **DownloadWorkflow** — unchanged
- **TwitterWorkflow** — unchanged (but may get a fresh trigger with new player name)

---

## Observability

### New Log Actions

| Action | Level | When |
|--------|-------|------|
| `event_matched` | WARNING | Removed event matched to new event — state carried over |
| `event_match_attempted` | INFO | Matching attempted (logs candidate counts) |
| `event_match_none` | DEBUG | No matches found in this cycle |

### New Event Field

| Field | Type | Set By | When |
|-------|------|--------|------|
| `_matched_from` | string | MonitorWorkflow | When event is matched from a removed event |

This creates an audit trail: `_matched_from: "123456_100_Garcia_Goal_1"` on the new event shows it inherited state from the Garcia attribution.

---

## Files to Modify

| File | Change |
|------|--------|
| `src/activities/monitor.py` | Add matching logic in `process_fixture_events()` between new/removed computation and processing |
| `src/data/models.py` | Add `MATCHED_FROM = "_matched_from"` to `EventFields` |
| `src/utils/event_enhancement.py` | `calculate_score_context()` already exposed — used for matching |
| `src/data/mongo_store.py` | Possibly add a `delete_event_without_s3()` helper (or reuse existing `$pull`) |

---

## Implementation Order

| # | Task | Notes |
|---|------|-------|
| 1 | Add `MATCHED_FROM` to `EventFields` | Trivial |
| 2 | Write `find_event_matches()` helper | Pure function, easy to unit test |
| 3 | Write `create_matched_event()` helper | Builds new event with carried state |
| 4 | Integrate into `process_fixture_events()` | Insert between new/removed computation |
| 5 | Unit tests for matching logic | Test all edge cases above |
| 6 | Integration test with mock fixture data | Simulate re-attribution scenario |
