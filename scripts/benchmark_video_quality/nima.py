"""Offline adapter for idealo's Apache-2.0 MobileNet technical NIMA checkpoint.

Architecture/preprocessing follow idealo image-quality-assessment at
dceaf7c2d218bc6e80b21d6e147e3b56a21b7f31 (Copyright 2018 idealo internet GmbH).
Adaptations: decoded BGR inputs, deterministic direct inference, strict output
checks, and bounded CPU threads. No training or implicit ImageNet downloads.
See README.md for the original source/license and checkpoint provenance.
"""

import math

import numpy as np

from evidence import checked_path


SOURCE_COMMIT = "dceaf7c2d218bc6e80b21d6e147e3b56a21b7f31"
MODEL_HASHES = {
    "weights_mobilenet_technical_0.11.hdf5": "78c8bb95098fd27695de4147465f4fd504d0ca5e11699a487534854b5aeb3036",
    "LICENSE": "835bc2574a1aa994f6adaa3ae62c47fb700c1e03ec5d33af81824406aa2aa494",
}


def mean_rating(probabilities):
    """Validate ten rating probabilities before deriving the author's 1–10 mean."""
    values = np.asarray(probabilities, dtype=np.float64)
    if (values.shape != (10,) or not np.all(np.isfinite(values))
            or np.any(values < 0) or np.any(values > 1)
            or not math.isclose(float(values.sum()), 1, abs_tol=1e-5)):
        raise ValueError("invalid NIMA rating distribution")
    return float(np.dot(values / values.sum(), np.arange(1, 11)))


def preprocess(frame):
    """Match author's RGB load_img default: nearest-neighbor 224-square, then [-1,1]."""
    from PIL import Image

    if frame.dtype != np.uint8 or frame.ndim != 3 or frame.shape[2] != 3 or not frame.size:
        raise ValueError("NIMA requires a nonempty uint8 BGR frame")
    rgb = Image.fromarray(frame[:, :, ::-1]).resize((224, 224), Image.Resampling.NEAREST)
    return np.asarray(rgb, dtype=np.float32) / 127.5 - 1


class NimaTechnical:
    """Load all technical weights strictly; expose distributions as research evidence."""

    def __init__(self, root):
        """Validate artifacts before importing TensorFlow or constructing a network."""
        paths = {name: checked_path(root, name, sha) for name, sha in MODEL_HASHES.items()}
        import tensorflow as tf
        import keras
        import PIL

        tf.config.set_visible_devices([], "GPU")
        tf.config.threading.set_intra_op_parallelism_threads(2)
        tf.config.threading.set_inter_op_parallelism_threads(1)
        tf.keras.utils.set_random_seed(17)
        tf.config.experimental.enable_op_determinism()
        base = tf.keras.applications.MobileNet(
            input_shape=(224, 224, 3), weights=None, include_top=False, pooling="avg")
        # Author's predictor uses dropout=0. The training config's .75 dropout
        # is inactive at inference either way; retain the prediction topology.
        output = tf.keras.layers.Dense(10, activation="softmax")(
            tf.keras.layers.Dropout(0)(base.output))
        self.model = tf.keras.Model(base.inputs, output)
        self.model.load_weights(str(paths["weights_mobilenet_technical_0.11.hdf5"]))
        self.environment = {
            "tensorflow": tf.__version__, "keras": keras.__version__, "pillow": PIL.__version__,
            "numpy": np.__version__, "source_commit": SOURCE_COMMIT, "model_hashes": MODEL_HASHES,
            "preprocessing": "BGR_to_RGB_PIL_nearest_224x224_float32_minus1_to1",
            "training": False, "batch_size": 1, "inter_op_threads": 1,
            "deterministic_ops": True, "oneDNN": False,
        }

    def score(self, frame):
        """Return one picture's mean and raw rating distribution; never imply motion quality."""
        probabilities = self.model(preprocess(frame)[None, ...], training=False).numpy()[0]
        return mean_rating(probabilities), probabilities.tolist()
