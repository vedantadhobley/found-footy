"""Bounded, diagnostic crop proposals from independent spatial features."""

import math

import cv2
import numpy as np


def feature(frame):
    """Ignore common scorebug edges and keep a bounded descriptor budget."""
    small = cv2.resize(frame, (640, 360), interpolation=cv2.INTER_AREA)
    mask = np.zeros_like(small)
    mask[54:306, 32:608] = 255
    points, descriptors = cv2.SIFT_create(nfeatures=800).detectAndCompute(small, mask)
    return np.float32([p.pt for p in points]).reshape(-1, 2), descriptors


def crop_from_matrix(matrix):
    """Accept only a modest, axis-aligned crop; reject rotation/perspective."""
    if matrix is None or not np.isfinite(matrix).all():
        return None
    scale = math.hypot(matrix[0, 0], matrix[1, 0])
    angle = abs(math.degrees(math.atan2(matrix[1, 0], matrix[0, 0])))
    if not 1.02 <= scale <= 1.35 or angle > 0.5:
        return None
    crop = np.array([-matrix[0, 2] / (640 * scale),
                     -matrix[1, 2] / (360 * scale), 1 / scale, 1 / scale])
    x, y, w, h = crop
    if x < -0.005 or y < -0.005 or x + w > 1.005 or y + h > 1.005:
        return None
    return np.array([max(0, x), max(0, y), min(w, 1-max(0, x)), min(h, 1-max(0, y))])


def distributed(points):
    """Reject a tiny shared logo or a line masquerading as whole-image geometry."""
    if len(points) < 20:
        return False
    span = np.ptp(points, axis=0)
    hull = cv2.convexHull(points.astype(np.float32))
    return bool(span[0] >= 640 * 0.35 and span[1] >= 360 * 0.25
                and cv2.contourArea(hull) >= 640 * 360 * 0.06)


def fit(left, right):
    """Estimate a crop from ratio-tested SIFT correspondences, not Hamming."""
    pa, da = left
    pb, db = right
    if da is None or db is None or len(da) < 20 or len(db) < 20:
        return None
    neighbors = cv2.BFMatcher().knnMatch(da, db, k=2)
    matches = [row[0] for row in neighbors if len(row) == 2 and row[0].distance < 0.7 * row[1].distance]
    if len(matches) < 20:
        return None
    a = np.float32([pa[m.queryIdx] for m in matches])
    b = np.float32([pb[m.trainIdx] for m in matches])
    cv2.setRNGSeed(0)
    matrix, mask = cv2.estimateAffinePartial2D(a, b, method=cv2.RANSAC,
                                             ransacReprojThreshold=2, maxIters=1000)
    if mask is None:
        return None
    inliers = mask.ravel().astype(bool)
    if inliers.sum() < 20 or inliers.mean() < 0.4 or not distributed(a[inliers]) or not distributed(b[inliers]):
        return None
    direction = "left"
    crop = crop_from_matrix(matrix)
    if crop is None:
        direction = "right"
        crop = crop_from_matrix(cv2.invertAffineTransform(matrix))
    if crop is None:
        return None
    return {"side": direction, "crop": crop.tolist(), "inliers": int(inliers.sum())}


def consensus(proposals):
    """Require three separated moments sharing geometry and approximate offset."""
    groups = []
    for proposal in sorted(proposals, key=lambda p: (-p["inliers"], p["left_time"], p["right_time"])):
        cluster = [p for p in proposals if p["side"] == proposal["side"]
                   and max(abs(np.array(p["crop"]) - proposal["crop"])) <= 0.015
                   and abs((p["left_time"]-p["right_time"])
                           - (proposal["left_time"]-proposal["right_time"])) <= 0.3]
        if len({p["left_time"] for p in cluster}) < 3 or len({p["right_time"] for p in cluster}) < 3:
            continue
        if max(p["left_time"] for p in cluster) - min(p["left_time"] for p in cluster) < 2:
            continue
        candidate = {"side": proposal["side"],
                     "crop": np.median([p["crop"] for p in cluster], axis=0).tolist(),
                     "support_frames": len(cluster),
                     "coarse_offset_s": float(np.median([p["left_time"]-p["right_time"] for p in cluster])),
                     "inliers": sum(p["inliers"] for p in cluster)}
        if any(g["side"] == candidate["side"] and
               max(abs(np.array(g["crop"])-candidate["crop"])) < 0.015 for g in groups):
            continue
        groups.append(candidate)
    return sorted(groups, key=lambda p: (-p["support_frames"], -p["inliers"]))[:3]


def propose(left, right):
    """Scan at most 24×24 sampled frame pairs and return at most three crops."""
    proposals = []
    for ta, fa in left:
        for tb, fb in right:
            proposal = fit(fa, fb)
            if proposal:
                proposal.update(left_time=ta, right_time=tb)
                proposals.append(proposal)
    return consensus(proposals), len(proposals)


def crop_frames(frames, crop):
    """Apply one inferred rectangle to the whole sequence, never frame-wise fitting."""
    height, width = frames.shape[1:]
    x, y, w, h = crop
    x0, y0 = round(x * width), round(y * height)
    x1, y1 = min(width, round((x+w)*width)), min(height, round((y+h)*height))
    if x1 <= x0 or y1 <= y0:
        raise ValueError("empty crop")
    return np.stack([cv2.resize(f[y0:y1, x0:x1], (width, height), interpolation=cv2.INTER_AREA) for f in frames])
