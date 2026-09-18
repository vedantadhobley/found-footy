"""Evaluate approved historical downloads without treating expired media as negatives."""

import argparse
import json
from pathlib import Path

import cv2

from experiment import load_clip, measure


def availability(records, asset_ids):
    """A case is testable only if both exact files were verified, never on 410 alone."""
    indexed = {row["asset_id"]:row for row in records}
    if len(indexed)!=len(records):
        raise ValueError("duplicate retrieval identity")
    selected = [indexed.get(asset_id) for asset_id in asset_ids]
    if any(row is None for row in selected):
        return "missing_retrieval_record"
    if all(row["status"]=="verified" for row in selected):
        return "available"
    if any(row["status"]=="removed" for row in selected):
        return "media_removed"
    return "retrieval_failed"


def main():
    """Reuse the unchanged spatial experiment and retain unavailable cases explicitly."""
    parser = argparse.ArgumentParser()
    parser.add_argument("--repo",type=Path,default=Path("/src"))
    parser.add_argument("--media",type=Path,default=Path("/src/scratch-audit-2026-09-10/crop-regression-media"))
    parser.add_argument("--output",type=Path,default=Path("/output/historical"))
    parser.add_argument("--helper",default="/output/hashbridge")
    args = parser.parse_args()
    cv2.setNumThreads(2)
    cv2.setRNGSeed(0)
    records = json.loads((args.media/"fetch-results.json").read_text())
    indexed = {row["asset_id"]:row for row in records}
    reviewed = json.loads((args.repo/"scripts/audit_video_quality/testdata/reviewed-pairs.json").read_text())
    required = {"raphinha-14-distinct-broadcasts","raphinha-37-tactical-analysis"}
    cases = [c for c in reviewed["cases"] if c["id"] in required]
    if len(cases)!=len(required) or {c["id"] for c in cases}!=required:
        raise ValueError("historical review corpus changed")
    cases.append({"id":"pierre-58-distinct-fan-shots",
                  "left":{"asset_id":"2f2d9279-da29-5c2c-9e4a-46d2f14db7ac"},
                  "right":{"asset_id":"8dafc77f-0f82-5d1a-91a3-ea5c121cfaf6"}})
    completed,unavailable = 0,0
    sources = {}
    with (args.output/"results.ndjson").open("x") as output, (args.output/"transformed-evidence.ndjson").open("x") as evidence:
        for case in cases:
            ids = [case[side]["asset_id"] for side in ["left","right"]]
            state = availability(records,ids)
            if state!="available":
                record = {"case_id":case["id"],"status":"not_tested","reason":state,"asset_ids":ids}
                output.write(json.dumps(record)+"\n")
                print(json.dumps(record),flush=True)
                unavailable += 1
                continue
            loaded = {}
            for side in ["left","right"]:
                asset = case[side]
                identity = indexed[asset["asset_id"]]
                loaded[side] = load_clip(args.helper,args.media/(asset["asset_id"]+".mp4"),identity["sha256"],asset)
                sources[asset["asset_id"]] = {"provenance":loaded[side]["provenance"],
                                              "hashes":loaded[side]["hashes"]}
            for reverse in [False,True]:
                pair = {"id":case["id"],"kind":"historical_keep_both",
                        "expectation":"keep_both; preserve original reviewed label",
                        "human":case.get("human"),
                        "left":loaded["right" if reverse else "left"],
                        "right":loaded["left" if reverse else "right"]}
                result = measure(args.helper,pair,evidence)
                result.update(status="tested",input_order="reversed" if reverse else "original",
                              human_orientation="original_corpus_order")
                output.write(json.dumps(result)+"\n")
                output.flush()
                print(json.dumps(result),flush=True)
            completed += 1
    with (args.output/"sources.json").open("x") as output:
        json.dump(sources,output)
    print(f"HISTORICAL_COMPLETE tested_pairs={completed} unavailable_pairs={unavailable}",flush=True)


if __name__ == "__main__":
    main()
