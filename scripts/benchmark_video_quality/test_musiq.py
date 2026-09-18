"""Guard native-picture fidelity, scalar outputs, export identity, and real MUSIQ inference."""

import importlib.util
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import cv2
import numpy as np

from musiq import MODEL_HASHES, MusiqKonIQ, png_bytes, quality_score, verified_model


class MusiqContractTests(unittest.TestCase):
    """Check the adapter without downloading or loading TensorFlow."""

    def test_native_lossless_roundtrip(self):
        """Non-square pictures retain every BGR pixel, including channel identity."""
        frame = np.random.default_rng(21).integers(0, 256, (37, 91, 3), dtype=np.uint8)
        decoded = cv2.imdecode(np.frombuffer(png_bytes(frame), dtype=np.uint8), cv2.IMREAD_COLOR)
        np.testing.assert_array_equal(decoded, frame)
        for invalid in (np.zeros((3, 3)), np.zeros((0, 3, 3), dtype=np.uint8),
                        np.zeros((3, 3, 3), dtype=np.float32)):
            with self.assertRaises(ValueError):
                png_bytes(invalid)

    def test_scalar_output_contract(self):
        """Preserve valid endpoints and reject missing/nonfinite/out-of-range evidence."""
        for value in (0, 53.25, 100):
            self.assertEqual(quality_score(value), value)
        for value in ([], [50], [[50]], np.nan, np.inf, -1, 101):
            with self.assertRaises(ValueError):
                quality_score(value)

    def test_missing_export_rejected_before_runtime_load(self):
        """Absent artifacts cannot fall back to downloads or a randomly initialized model."""
        with tempfile.TemporaryDirectory() as directory:
            with self.assertRaises(ValueError):
                MusiqKonIQ(directory)

    def test_export_inventory_and_hashes(self):
        """Require every pinned graph file and no extra asset consumed by the loader."""
        with tempfile.TemporaryDirectory() as directory:
            model_root = Path(directory) / "saved_model"
            for name in MODEL_HASHES:
                path = model_root / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.touch()
            with patch("musiq.checked_path") as check:
                self.assertEqual(verified_model(directory), model_root)
                self.assertEqual(check.call_count, len(MODEL_HASHES) + 1)
                for name, sha in MODEL_HASHES.items():
                    check.assert_any_call(model_root, name, sha)
                (model_root / "unexpected").touch()
                with self.assertRaises(ValueError):
                    verified_model(directory)
            with self.assertRaises(ValueError):
                verified_model(directory)


@unittest.skipUnless(os.environ.get("QUALITY_BENCHMARK_MODEL") == "musiq"
                     and importlib.util.find_spec("tensorflow"), "requires the isolated MUSIQ service")
class MusiqInferenceTests(unittest.TestCase):
    """Exercise the actual verified export, not a mock model or an unverified port."""

    @classmethod
    def setUpClass(cls):
        """Load one immutable export for the model-specific tests."""
        cls.scorer = MusiqKonIQ("/models")

    def test_official_byte_input_parity_and_repeatability(self):
        """Independent TF PNG encoding equals the BGR adapter without a resize."""
        tf = self.scorer.tf
        frame = np.random.default_rng(22).integers(0, 256, (180, 320, 3), dtype=np.uint8)
        png = tf.io.encode_png(tf.constant(frame[:, :, ::-1]))
        np.testing.assert_array_equal(tf.io.decode_png(png_bytes(frame)).numpy(), frame[:, :, ::-1])
        direct = quality_score(self.scorer.predict(image_bytes_tensor=png)["output_0"].numpy())
        self.assertEqual(direct, self.scorer.score(frame))
        self.assertEqual(direct, self.scorer.score(frame))
        self.assertEqual(self.scorer.environment["model_hashes"], MODEL_HASHES)


if __name__ == "__main__":
    unittest.main()
