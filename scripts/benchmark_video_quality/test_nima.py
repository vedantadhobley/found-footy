"""Guard technical-checkpoint identity, RGB preprocessing, ratings, and inference repeatability."""

import importlib.util
import os
from pathlib import Path
import tempfile
import unittest

import numpy as np

from nima import MODEL_HASHES, NimaTechnical, mean_rating, preprocess


class RatingTests(unittest.TestCase):
    """Reject malformed learned-model evidence instead of inventing a quality score."""

    def test_rating_direction_and_normalization(self):
        """Technical NIMA means run from 1 to 10, higher being better."""
        self.assertEqual(mean_rating([1] + [0] * 9), 1)
        self.assertEqual(mean_rating([0] * 9 + [1]), 10)
        self.assertAlmostEqual(mean_rating([.1] * 10), 5.5)
        self.assertAlmostEqual(mean_rating([.10000001] * 10), 5.5)

    def test_invalid_distributions(self):
        """Shape, mass, bounds, and finiteness all matter before reporting a mean."""
        for values in ([], [0] * 10, [.1] * 9, [.2] * 10, [[.1] * 10],
                       [np.nan] + [.1] * 9, [np.inf] + [.1] * 9,
                       [-.1, 1.1] + [0] * 8):
            with self.assertRaises(ValueError):
                mean_rating(values)

    def test_missing_checkpoint_rejected_before_runtime_load(self):
        """No fallback to random or downloaded ImageNet weights is permitted."""
        with tempfile.TemporaryDirectory() as directory:
            with self.assertRaises(ValueError):
                NimaTechnical(directory)


@unittest.skipUnless(os.environ.get("QUALITY_BENCHMARK_MODEL") == "nima"
                     and importlib.util.find_spec("tensorflow"), "requires the isolated NIMA service")
class NimaInferenceTests(unittest.TestCase):
    """Run genuine checkpoint inference and independently reproduce author's file loader."""

    @classmethod
    def setUpClass(cls):
        """Build one strict network; all tests run with inference dropout disabled."""
        cls.scorer = NimaTechnical("/models")

    def test_preprocessing_matches_original_png_loader(self):
        """BGR→RGB, nearest resizing, and scaling equal Keras load_img/preprocess_input."""
        from PIL import Image
        import tensorflow as tf

        rng = np.random.default_rng(19)
        frame = rng.integers(0, 256, size=(37, 91, 3), dtype=np.uint8)
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "decoded.png"
            Image.fromarray(frame[:, :, ::-1]).save(path)
            loaded = np.asarray(tf.keras.preprocessing.image.load_img(path, target_size=(224, 224)), dtype=np.float32)
            expected = tf.keras.applications.mobilenet.preprocess_input(loaded)
        np.testing.assert_array_equal(preprocess(frame), expected)
        solid_blue = np.zeros((1, 1, 3), dtype=np.uint8)
        solid_blue[:, :, 0] = 255
        np.testing.assert_array_equal(preprocess(solid_blue)[0, 0], [-1, -1, 1])
        for invalid in (np.zeros((3, 3)), np.zeros((0, 3, 3), dtype=np.uint8),
                        np.zeros((3, 3, 3), dtype=np.float32)):
            with self.assertRaises(ValueError):
                preprocess(invalid)

    def test_strict_weights_and_deterministic_distribution(self):
        """A loaded technical checkpoint produces the same ten probabilities on repeat."""
        frame = np.random.default_rng(20).integers(0, 256, size=(180, 320, 3), dtype=np.uint8)
        first = self.scorer.score(frame)
        second = self.scorer.score(frame)
        self.assertEqual(first, second)
        self.assertEqual(len(first[1]), 10)
        self.assertGreaterEqual(first[0], 1)
        self.assertLessEqual(first[0], 10)
        self.assertEqual(self.scorer.environment["model_hashes"], MODEL_HASHES)
        self.assertEqual(self.scorer.model.count_params(), 3239114)


if __name__ == "__main__":
    unittest.main()
