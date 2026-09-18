#!/usr/bin/env python3
"""Offline scheduling and feed experiments; this module never contacts Twitter."""

import argparse
import heapq
import json
import math
import statistics
from datetime import datetime
from pathlib import Path


def timestamp(value):
    """Normalize retained UTC timestamps to simulation seconds."""
    return datetime.fromisoformat(value.replace("Z", "+00:00")).timestamp()


def simulate(events, policy, cost, phase=0, limit=50, window=900):
    """Compare explicit policy hypotheses, not counterfactual Twitter recall.

    Every successful search costs a fixed scenario amount and lasts six seconds.
    Current-policy denials last eleven seconds; its next attempt waits sixty.
    Window policies use a hard first-observed+900s final-start deadline.
    The paced policy spaces whole-search grants, NOT individual pagination calls.
    It is a deliberately simple baseline, not a proposed production controller.
    """
    jobs = []
    heap = []
    for index, item in enumerate(events):
        seen = timestamp(item["seen_at"])
        ready = timestamp(item["started_at"])
        removed = timestamp(item["removed_at"]) if item.get("removed_at") else math.inf
        jobs.append(dict(seen=seen, ready=ready, deadline=seen+900, removed=removed,
                         scans=0, denials=0, starts=[], missed=False, finish=None))
        heapq.heappush(heap, (ready, index))
    origin = min(j["seen"] for j in jobs) - phase
    bucket, remaining, next_grant = None, limit, -math.inf
    requests = denied = 0
    while heap:
        now, index = heapq.heappop(heap)
        j = jobs[index]
        if now >= j["removed"]:
            j["finish"] = j["removed"]
            continue
        if policy != "current_15" and now > j["deadline"]:
            j["missed"], j["finish"] = True, j["deadline"]
            continue
        current_bucket = math.floor((now-origin)/window)
        if current_bucket != bucket:
            bucket, remaining = current_bucket, limit
        reset = origin+(bucket+1)*window
        if policy == "adaptive_window" and j["scans"] and now < j["deadline"]:
            # A research heuristic: protect one final search for currently
            # active events whose deadline precedes this reset, plus two calls
            # for unforeseen arrivals. This is not future knowledge.
            finals = sum(k["finish"] is None and k["ready"]<=now and
                         now<k["deadline"]<reset and now<k["removed"] for k in jobs)
            reserve = cost*(finals+2)
            if remaining-cost < reserve:
                heapq.heappush(heap, (min(reset,j["deadline"]),index))
                continue
        if policy == "paced_window" and now < next_grant:
            heapq.heappush(heap, (next_grant, index))
            continue
        if remaining < cost:
            if policy == "current_15":
                denied += 1
                j["denials"] += 1
                if j["denials"] >= 15:
                    j["finish"] = now+11
                    continue
                heapq.heappush(heap, (now+71, index))
            else:
                heapq.heappush(heap, (reset, index))
            continue
        remaining -= cost
        requests += cost
        j["scans"] += 1
        j["starts"].append(now)
        if policy == "current_15":
            if j["scans"] == 15:
                j["finish"] = now+6
            else:
                heapq.heappush(heap, (now+66, index))
        else:
            if policy == "paced_window":
                next_grant = now+window*cost/limit
            if now >= j["deadline"]:
                j["finish"] = now+6
            else:
                interval = 120 if policy == "fixed_2m_window" else 60
                if policy == "adaptive_window":
                    active = sum(k["finish"] is None and k["ready"]<=now<k["deadline"] and now<k["removed"] for k in jobs)
                    finals = sum(k["finish"] is None and k["ready"]<=now<k["deadline"]<reset and now<k["removed"] for k in jobs)
                    spendable = max(1,remaining-cost*(finals+2))
                    interval = min(180,max(60,(reset-now)*cost*active/spendable))
                next_scan = now+interval
                # Do not issue a near-final search and another overlapping one
                # milliseconds later because provider timestamps are fractional.
                if j["deadline"]-next_scan <= 6:
                    next_scan = j["deadline"]
                heapq.heappush(heap, (next_scan, index))
    survivors = [j for j in jobs if not math.isfinite(j["removed"])]
    delays = [j["starts"][0]-j["ready"] for j in survivors if j["starts"]]
    scans = [j["scans"] for j in survivors]
    return dict(policy=policy, request_cost=cost, bucket_phase_seconds=phase,
                events=len(jobs), surviving_events=len(survivors), timeline_requests=requests,
                denied_attempts=denied, final_deadlines_missed=None if policy=="current_15" else sum(j["missed"] for j in survivors),
                no_search_events=sum(not j["starts"] for j in survivors),
                search_count_min=min(scans), search_count_median=statistics.median(scans),
                search_count_max=max(scans), first_search_delay_max=round(max(delays, default=0), 2),
                first_search_delay_median=round(statistics.median(delays), 2) if delays else None)


def schedule_report(events):
    """Vary unknown request cost and quota-window phase instead of presenting one guessed answer."""
    return [simulate(events, p, c, phase) for c in (1, 2, 4) for phase in (0, 300, 600)
            for p in ("current_15", "fixed_2m_window", "paced_window", "adaptive_window")]


def feed_experiment(posts, cadence, capacity=20, horizon=900, transient_until=None):
    """Read a controlled chronological feed; each policy owns its observed set.

    Posts are (id, published, indexed) tuples. A late-indexed post can appear
    below three already-known posts even after an earlier scan reached its floor.
    Capacity models extraction limits, not a number of Twitter HTTP requests.
    """
    times = list(range(60, horizon, cadence)) + [horizon]
    seen, detected, allow_seen = set(), {}, False
    capped = 0
    for now in times:
        visible = sorted((p for p in posts if p[1] <= now and p[2] <= now and
                          (transient_until is None or p[0] not in transient_until or
                           now < transient_until[p[0]])), key=lambda p: (p[1], p[0]), reverse=True)
        consecutive, consumed, joined = 0, 0, False
        for identity, _published, _indexed in visible[:capacity]:
            consumed += 1
            if identity in seen:
                consecutive += 1
                if allow_seen and consecutive >= 3:
                    joined = True
                    break
            else:
                consecutive = 0
                seen.add(identity)
                detected[identity] = now
        if joined:
            allow_seen = True
        elif len(visible) <= capacity:
            # Controlled oracle: the end of this constructed feed is known.
            allow_seen = True
        else:
            allow_seen = False
            capped += 1
    eligible = {p[0] for p in posts if p[1] <= horizon and p[2] <= horizon}
    waits = [detected[p[0]]-p[1] for p in posts if p[0] in detected]
    return dict(searches=len(times), discovered=len(seen), eligible=len(eligible),
                missed=sorted(eligible-seen), capped_scans=capped,
                max_discovery_delay=max(waits, default=0))


def synthetic_report():
    """Include failures that distinguish cadence, pagination depth, and delayed indexing."""
    quiet = [(f"q{i}", i*30, i*30) for i in range(1, 31)]
    busy = [(f"b{i}", i*2, i*2) for i in range(1, 451)]
    late = [("old", 1, 1), ("a", 50, 50), ("b", 49, 49), ("c", 48, 48), ("late", 45, 110)]
    ephemeral = [("brief", 70, 70), ("later", 200, 200)]
    cases = [("quiet", quiet, 20, None), ("busy_same_cap", busy, 40, None),
             ("busy_deeper_cap", busy, 80, None), ("late_index_below_known", late, 20, None),
             ("briefly_visible", ephemeral, 20, {"brief":150})]
    return {name:{str(c):feed_experiment(posts,c,cap,transient_until=until) for c in (60,120)}
            for name,posts,cap,until in cases}


def captured_feed_report(records):
    """Preserve the pre-FF-095 prefix baseline; this is not the repaired runtime loop.

    Skipped scans are not invented future responses. Current-handler tests
    separately require hydration recovery against these same saved batches.
    """
    meta = records[0]
    scans = [r for r in records if r.get("kind")=="scan" and r["label"].startswith("gallagher_reference_")]
    results = {}
    alternate = sorted(set(range(0, len(scans), 2)) | {len(scans)-1})
    for name, indices, use_seen_stop in (
            ("all_observed_scans", range(len(scans)), True),
            ("alternate_plus_final", alternate, True),
            ("all_without_seen_stop", range(len(scans)), False),
            ("alternate_without_seen_stop", alternate, False)):
        seen, allow, trace = set(), False, []
        for i in indices:
            if i < 0: continue
            scan = scans[i]
            if scan["state"] != "rendered":
                allow = False
                continue
            floor = timestamp(meta["scans"][scan["index"]]["earliest_tweet_at"])
            before = set(seen)
            processed, consecutive, stop = set(), 0, None
            stop_at = None
            for batch_index, batch in enumerate(scan["batches"] or []):
                for tweet in batch["tweets"]:
                    identity = tweet["id"]
                    if identity in processed: continue
                    processed.add(identity)
                    if tweet["promoted"]: continue
                    try: published = timestamp(tweet["datetime"])
                    except (ValueError, TypeError): published = None
                    if published is not None and published < floor:
                        stop = "age"
                        stop_at = dict(batch=batch_index, tweet_id=identity)
                        break
                    if not tweet["has_video"] or len(identity)<18: continue
                    if identity in seen:
                        consecutive += 1
                        if use_seen_stop and allow and consecutive >= 3:
                            stop = "consecutive_seen"
                            stop_at = dict(batch=batch_index, tweet_id=identity)
                            break
                    else:
                        seen.add(identity)
                        consecutive = 0
                if stop: break
                if not batch["tweets"] and batch_index >= 1:
                    stop = "feed_exhausted"
                    break
            trace.append(dict(index=scan["index"], allow_seen=use_seen_stop and allow,
                              stop=stop or "captured_prefix_end", stop_at=stop_at,
                              added=sorted(seen-before)))
            allow = stop in ("age", "consecutive_seen")
        results[name] = dict(scans=len(indices), ids=sorted(seen), candidates=len(seen), trace=trace)
    return results


def main():
    """Consume sanitized local evidence and write a reproducible research report."""
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--events", required=True)
    parser.add_argument("--capture")
    parser.add_argument("--output", required=True)
    args = parser.parse_args()
    events = json.loads(Path(args.events).read_text())
    report = dict(version=1, assumptions=dict(limit=50, window_seconds=900,
                  search_seconds=6, denied_search_seconds=11,
                  fixed_cost_scenarios=[1,2,4], final_deadline_seconds=900,
                  exclusions="no maintenance/manual traffic, no request retries, no rendering or real recall model"),
                  schedules=schedule_report(events), synthetic=synthetic_report())
    if args.capture:
        rows = [json.loads(line) for line in Path(args.capture).read_text().splitlines()]
        report["captured_prefix_comparison"] = captured_feed_report(rows)
    with Path(args.output).open("x") as target:
        json.dump(report,target,indent=2)
        target.write("\n")


if __name__ == "__main__":
    main()
