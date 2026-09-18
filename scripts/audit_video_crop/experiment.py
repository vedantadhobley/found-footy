"""Offline crop-discovery experiment; never selects keepers or contacts services."""

import argparse
import csv
import hashlib
import itertools
import json
import math
import pathlib
import subprocess
import time

import cv2
import numpy as np

from geometry import crop_frames, feature, propose


def run(command, data=None):
    """Bound each local decoder/helper invocation and expose explicit failures."""
    return subprocess.run(command, input=data, stdout=subprocess.PIPE,
                          stderr=subprocess.PIPE, check=True, timeout=90).stdout


def hash_frames(helper, frames):
    """Use actual Go dHash, not a Python approximation of equalization."""
    return json.loads(run([helper,"-mode","hash","-width",str(frames.shape[2]),
                           "-height",str(frames.shape[1])], frames.tobytes()))


def compare(helper, a, b):
    """Use unchanged production thresholds and preserve per-route evidence."""
    return json.loads(run([helper,"-mode","compare"], json.dumps({"A":a,"B":b}).encode()))


def matched(routes):
    """Shared-footage detection is not whole-video duplicate classification."""
    return any(r["matched"] for r in routes)


def baseline_tail(hashes, expected):
    """Permit only one additional decoded end sample after an exact stored prefix."""
    if not expected:
        raise ValueError("empty stored baseline")
    if hashes == expected:
        return 0
    if len(hashes) == len(expected)+1 and hashes[:-1] == expected:
        return 1
    raise ValueError("stored samples differ from decoded baseline")


def prepare(helper, frames, name, provenance, expected=None):
    """Cache bounded sparse spatial features and verify baseline hash identity."""
    hashes = hash_frames(helper,frames)
    if expected is not None:
        extra = baseline_tail(hashes, expected)
        provenance = dict(provenance, decoded_samples=len(hashes),
                          stored_samples=len(expected), excluded_decoded_tail_samples=extra)
        if extra:
            print(json.dumps({"baseline_tail_excluded":name, **provenance}),flush=True)
            frames,hashes = frames[:-extra],hashes[:-extra]
    sample_indices = list(range(5,len(frames),10))
    if len(sample_indices)>24:
        sample_indices = [sample_indices[i] for i in np.linspace(0,len(sample_indices)-1,24,dtype=int)]
    features = [(i/10,feature(frames[i])) for i in sample_indices]
    return {"name":name,"frames":frames,"hashes":hashes,"features":features,"provenance":provenance}


def load_clip(helper, path, sha, asset):
    """Read only SHA-pinned local media and reproduce production preprocessing."""
    if not path.is_file() or path.stat().st_size>64*1024*1024:
        raise ValueError(f"unbounded or missing local media: {path}")
    with path.open("rb") as source:
        actual = hashlib.file_digest(source,"sha256").hexdigest()
    if actual != sha:
        raise ValueError(f"media SHA mismatch: {path}")
    height = int(math.floor(asset["height"]*640/asset["width"]/2+.5))*2
    if not 8<=height<=1280 or asset["duration_ms"]>90000:
        raise ValueError("media dimensions/duration outside experiment bounds")
    raw = run(["ffmpeg","-hide_banner","-loglevel","error","-threads","2","-i",str(path),
               "-vf","fps=10,format=gray,scale=640:-2:flags=area","-f","rawvideo",
               "-pix_fmt","gray","-threads","2","-"])
    frames = np.frombuffer(raw,dtype=np.uint8).reshape(-1,height,640)
    if not 1<=len(frames)<=900:
        raise ValueError("decoded sample count outside bounds")
    expected = [int(asset["frame_hashes_hex"][i:i+16],16) for i in range(0,len(asset["frame_hashes_hex"]),16)]
    return prepare(helper,frames,asset["asset_id"],{"path":str(path),"sha256":sha},expected)


def measure(helper, case, evidence):
    """Discover geometry without expected labels or manually supplied offsets."""
    start = time.monotonic()
    a,b = case["left"],case["right"]
    original = compare(helper,a["hashes"],b["hashes"])
    proposals,raw_count = propose(a["features"],b["features"])
    candidates = []
    for p in proposals:
        side = p["side"]
        source = a if side=="left" else b
        new_hashes = hash_frames(helper,crop_frames(source["frames"],p["crop"]))
        ah = new_hashes if side=="left" else a["hashes"]
        bh = new_hashes if side=="right" else b["hashes"]
        routes = compare(helper,ah,bh)
        candidates.append({**p,"routes":routes,"matches":matched(routes)})
        evidence.write(json.dumps({"case_id":case["id"],"proposal":p,"left_hashes":ah,"right_hashes":bh})+"\n")
    return {"case_id":case["id"],"kind":case["kind"],"expectation":case["expectation"],
            "human":case.get("human"),"left":a["name"],"right":b["name"],
            "left_samples":len(a["hashes"]),"right_samples":len(b["hashes"]),
            "baseline":original,"baseline_match":matched(original),"raw_geometry_pairs":raw_count,
            "proposals":candidates,"crop_match":any(p["matches"] for p in candidates),
            "combined_match":matched(original) or any(p["matches"] for p in candidates),
            "seconds":time.monotonic()-start}


def main():
    """Build a fixed local corpus and retain every outcome, including missing coverage."""
    parser = argparse.ArgumentParser()
    parser.add_argument("--repo",type=pathlib.Path,default=pathlib.Path("/src"))
    parser.add_argument("--output",type=pathlib.Path,default=pathlib.Path("/output"))
    parser.add_argument("--helper",default="/output/hashbridge")
    parser.add_argument("--reverse",action="store_true",help="swap inputs; human labels remain in original corpus orientation")
    args = parser.parse_args()
    cv2.setNumThreads(2)
    cv2.setRNGSeed(0)
    root,out,helper = args.repo,args.output,args.helper
    cases,clips,natural = [],{},[]
    corpus = json.loads((root/"scripts/audit_video_quality/testdata/cadence-pairs-2026-09-08.json").read_text())
    for pair in corpus["cases"]:
        sides = {}
        for side in ["left","right"]:
            asset = pair[side]
            item = load_clip(helper,root/"scratch-audit-2026-09-08/media"/(asset["asset_id"]+".mp4"),asset["sha256"],asset)
            clips[item["name"]]=item
            sides[side]=item
        natural.append(sides["left"])
        cases.append({"id":pair["id"],"kind":"natural_existing_match",
                      "expectation":"shared_footage; preserve existing human labels", "human":pair.get("human"),**sides})
    olise = root/"scratch-audit-2026-09-10/olise-83"
    with (olise/"assets.csv").open(newline="") as source:
        rows = {r["share_id"]:r for r in csv.DictReader(source)}
    sides = {}
    for rank,side,share,sha in [
        (1,"left","s_e65e71a6ac8d","99b55365665af9c906f253a0a795e841b8e2c22bd1642b0fe5bb4dc75dd4e8a8"),
        (2,"right","s_5b7945bc4dc6","c536363f1018ae7cab8fbbad47239df9b5385a92e22b10c1ed880f930822d056")]:
        row = dict(rows[share])
        for k in ["width","height","duration_ms"]: row[k]=int(row[k])
        item = load_clip(helper,olise/f"rank-{rank}.mp4",sha,row)
        clips[item["name"]]=item
        sides[side]=item
    cases.append({"id":"olise-83-natural-crop","kind":"natural_crop_false_negative",
                  "expectation":"recover shared footage; no keeper decision",**sides})
    long = sides["left"]
    natural.append(long)
    for name,crop in [("center-20pct",[.1,.1,.8,.8]),("top-right-15pct",[.15,0,.85,.85]),
                      ("bottom-left-10pct",[0,.1,.9,.9])]:
        frames = crop_frames(long["frames"][30:150],crop)
        item = prepare(helper,frames,name,{"derived_from":long["name"],"slice":[30,150],"crop":crop})
        clips[name]=item
        cases.append({"id":name,"kind":"synthetic_crop_positive","expectation":"recover shared footage",
                      "left":long,"right":item})
    # Identical edits are positives; shared excerpts are deliberately not labelled duplicates.
    other = natural[0]
    for count in [20,40]:
        frames = np.concatenate([long["frames"][80:80+count],other["frames"][:60]])
        frames = crop_frames(frames,[.05,.05,.9,.9])
        name = f"shared-{count/10:g}s-with-unrelated-tail"
        item = prepare(helper,frames,name,{"parts":[[long["name"],80,80+count],[other["name"],0,60]],"crop":[.05,.05,.9,.9]})
        clips[name]=item
        cases.append({"id":name,"kind":"synthetic_composition_boundary",
                      "expectation":"keep_both; shared excerpt is not whole-video equivalence", "left":long,"right":item})
    for i,j in itertools.combinations(range(len(natural)),2):
        cases.append({"id":f"unrelated-{i}-{j}","kind":"cross_event_negative",
                      "expectation":"no_shared_footage", "left":natural[i],"right":natural[j]})
    a = prepare(helper,long["frames"][:50],"olise-disjoint-early",{"slice":[0,50],"source":long["name"]})
    b = prepare(helper,long["frames"][110:160],"olise-disjoint-late",{"slice":[110,160],"source":long["name"]})
    clips[a["name"]],clips[b["name"]] = a,b
    cases.append({"id":"same-match-disjoint","kind":"same_match_negative","expectation":"no_shared_footage","left":a,"right":b})
    with (out/"sources.json").open("x") as output:
        json.dump({k:{"provenance":v["provenance"],"hashes":v["hashes"]} for k,v in clips.items()},output)
    with (out/"results.ndjson").open("x") as results, (out/"transformed-evidence.ndjson").open("x") as evidence:
        for case in cases:
            if args.reverse:
                case = dict(case,left=case["right"],right=case["left"])
            result = measure(helper,case,evidence)
            result["input_order"] = "reversed" if args.reverse else "original"
            result["human_orientation"] = "original_corpus_order"
            results.write(json.dumps(result)+"\n")
            results.flush()
            evidence.flush()
            print(json.dumps({k:result[k] for k in ["case_id","kind","baseline_match","crop_match","combined_match","seconds"]}),flush=True)
    verified = sum("sha256" in item["provenance"] for item in clips.values())
    print(f"EXPERIMENT_COMPLETE cases={len(cases)} baseline_sources_verified={verified}",flush=True)


if __name__ == "__main__":
    main()
