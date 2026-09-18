"""Offline adapter for Google's Apache-2.0 MUSIQ KonIQ-10k v1 SavedModel.

Use the original exported graph, including its multiscale preprocessing.
Only convert decoded BGR pictures to lossless PNG bytes; do not resize them.
Model provenance and license evidence are linked in README.md.
"""

from pathlib import Path

import cv2
import numpy as np

from evidence import checked_path


MODEL_HANDLE = "google/musiq/TensorFlow2/koniq-10k/1"
MODEL_HASHES = {
    "saved_model.pb": "1186283c7abbdfc06f4186291ff7f23cf4d5c082e9c2e79f7986fd683d7c2b67",
    "variables/variables.data-00000-of-00001": "39943618e43e40617b9816f3e319cac2300f258fac632be96ca5de096d661aa3",
    "variables/variables.index": "1a6371f6096ad26dd6ae262deeb1395e2aa31357835a5455dec7b6d6385e9578",
}
LICENSE_SHA256 = "cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30"


def verified_model(root):
    """Require the complete pinned export before letting TensorFlow read its graph."""
    root = Path(root)
    checked_path(root, "LICENSE", LICENSE_SHA256)
    model_root = root / "saved_model"
    files = {str(path.relative_to(model_root)) for path in model_root.rglob("*") if path.is_file()}
    if files != set(MODEL_HASHES):
        raise ValueError("unexpected or missing MUSIQ SavedModel files")
    for name, sha in MODEL_HASHES.items():
        checked_path(model_root, name, sha)
    return model_root


def png_bytes(frame):
    """Preserve native dimensions and RGB values without another lossy encoding."""
    if frame.dtype != np.uint8 or frame.ndim != 3 or frame.shape[2] != 3 or not frame.size:
        raise ValueError("MUSIQ requires a nonempty uint8 BGR frame")
    ok, encoded = cv2.imencode(".png", frame, [cv2.IMWRITE_PNG_COMPRESSION, 1])
    if not ok:
        raise ValueError("cannot encode MUSIQ input")
    return encoded.tobytes()


def quality_score(value):
    """Reject invalid graph outputs; never clamp evidence into a plausible range."""
    value = np.asarray(value)
    if value.shape != () or not np.isfinite(value) or not 0 <= value <= 100:
        raise ValueError("invalid MUSIQ scalar quality score")
    return float(value)


class MusiqKonIQ:
    """Run the unmodified official export with bounded deterministic CPU inference."""

    def __init__(self, root):
        """Validate graph identity and the exact byte-input/scalar-output signature."""
        model_root = verified_model(root)
        import tensorflow as tf

        tf.config.set_visible_devices([], "GPU")
        tf.config.threading.set_intra_op_parallelism_threads(2)
        tf.config.threading.set_inter_op_parallelism_threads(1)
        tf.keras.utils.set_random_seed(17)
        tf.config.experimental.enable_op_determinism()
        self.tf = tf
        self.model = tf.saved_model.load(str(model_root))
        self.predict = self.model.signatures["serving_default"]
        expected_input = ((), {"image_bytes_tensor": tf.TensorSpec((), tf.string, "image_bytes_tensor")})
        expected_output = {"output_0": tf.TensorSpec((), tf.float32, "output_0")}
        if (self.predict.structured_input_signature != expected_input
                or self.predict.structured_outputs != expected_output):
            raise ValueError("unexpected MUSIQ serving signature")
        self.environment = {
            "tensorflow": tf.__version__, "numpy": np.__version__,
            "model_handle": MODEL_HANDLE, "model_hashes": MODEL_HASHES,
            "license_sha256": LICENSE_SHA256,
            "preprocessing": "native_BGR_to_lossless_PNG_then_official_SavedModel_multiscale_graph",
            "batch_size": 1, "inter_op_threads": 1,
            "deterministic_ops": True, "oneDNN": False,
        }

    def score(self, frame):
        """Score one picture; this measures neither motion nor useful clip coverage."""
        output = self.predict(image_bytes_tensor=self.tf.constant(png_bytes(frame)))
        return quality_score(output["output_0"].numpy())
