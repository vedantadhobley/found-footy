"""Guard crop proposals against logos, implausible geometry, and one-frame matches."""

import unittest

import numpy as np

from geometry import consensus, crop_from_matrix, crop_frames, distributed
from experiment import baseline_tail
from historical import availability


class GeometryTests(unittest.TestCase):
    """These tests constrain the experiment, not a production dedup policy."""

    def test_top_left_and_center_crops(self):
        """Modest crops retain normalized source coordinates."""
        np.testing.assert_allclose(crop_from_matrix(np.array([[1.1,0,0],[0,1.1,0]])), [0,0,1/1.1,1/1.1])
        np.testing.assert_allclose(crop_from_matrix(np.array([[1.25,0,-80],[0,1.25,-45]])), [.1,.1,.8,.8])

    def test_implausible_transforms(self):
        """Do not expand to arbitrary rotation, large crop, or missing pixels."""
        for matrix in [np.array([[2.,0,0],[0,2.,0]]), np.array([[1.1,-.1,0],[.1,1.1,0]]),
                       np.array([[1.1,0,50],[0,1.1,0]]), np.array([[float('nan'),0,0],[0,1.1,0]])]:
            self.assertIsNone(crop_from_matrix(matrix))

    def test_logo_and_line_do_not_count(self):
        """Many points in a tiny logo or a line are not distributed support."""
        rng = np.random.default_rng(3)
        self.assertFalse(distributed(rng.random((40,2)).astype(np.float32)*20))
        self.assertFalse(distributed(np.column_stack([np.linspace(0,640,40),np.linspace(0,360,40)])))
        self.assertTrue(distributed((rng.random((200,2))*[500,220]+[60,70]).astype(np.float32)))

    def test_consensus_needs_distinct_moments(self):
        """Repeated copies of one observation cannot satisfy temporal evidence."""
        p = {"side":"left","crop":[0,0,.9,.9],"inliers":30,"left_time":8.5,"right_time":.5}
        self.assertEqual(consensus([p,p,p]), [])
        ps = [dict(p,left_time=8.5+i,right_time=.5+i) for i in range(3)]
        self.assertEqual(consensus(ps)[0]["support_frames"],3)
        ps[-1]["right_time"] += 1
        self.assertEqual(consensus(ps),[])

    def test_crop_preserves_shape_without_source_mutation(self):
        """Derived arrays cannot overwrite retained source pixels."""
        frames = np.arange(2*80*100,dtype=np.uint8).reshape(2,80,100)
        saved = frames.copy()
        result = crop_frames(frames,[.1,.1,.8,.8])
        self.assertEqual(result.shape, frames.shape)
        np.testing.assert_array_equal(frames,saved)

    def test_baseline_tail_is_explicit_and_prefix_exact(self):
        """One extra decoded tail cannot hide changed/missing historical samples."""
        self.assertEqual(baseline_tail([1,2,3],[1,2,3]),0)
        self.assertEqual(baseline_tail([1,2,3,4],[1,2,3]),1)
        for actual,expected in [([1,8,3,4],[1,2,3]),([1,2],[1,2,3]),
                                ([1,2,3,4,5],[1,2,3]),([],[])]:
            with self.assertRaises(ValueError):
                baseline_tail(actual,expected)

    def test_missing_media_is_not_a_successful_negative(self):
        """Expired, absent and duplicate retrieval records cannot pass a safety gate."""
        a,b = {"asset_id":"a","status":"verified"},{"asset_id":"b","status":"verified"}
        self.assertEqual(availability([a,b],["a","b"]),"available")
        self.assertEqual(availability([a,dict(b,status="removed")],["a","b"]),"media_removed")
        self.assertEqual(availability([a],["a","b"]),"missing_retrieval_record")
        self.assertEqual(availability([a,dict(b,status="failed")],["a","b"]),"retrieval_failed")
        with self.assertRaises(ValueError):
            availability([a,a],["a","b"])


if __name__ == "__main__":
    unittest.main()
