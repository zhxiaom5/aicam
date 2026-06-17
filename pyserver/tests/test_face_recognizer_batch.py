import unittest

import numpy as np

from pyserver.models.face_recognizer import FaceRecognizer


class _FakeIO:
    def __init__(self, shape):
        self.shape = shape
        self.name = "input"


class _FixedOutputSession:
    def get_inputs(self):
        return [_FakeIO(["None", 3, 112, 112])]

    def get_outputs(self):
        return [_FakeIO([1, 512])]


class _DynamicOutputSession:
    def get_inputs(self):
        return [_FakeIO(["None", 3, 112, 112])]

    def get_outputs(self):
        return [_FakeIO(["None", 512])]


class BatchAwareFaceRecognizer(FaceRecognizer):
    def __init__(self, session):
        super().__init__()
        self._session = session
        self._input_name = "input"
        self._supports_batch = self._model_supports_batch()
        self.run_shapes = []

    def _ensure_loaded(self):
        return None

    def _run_batch(self, blob):
        self.run_shapes.append(tuple(blob.shape))
        batch = blob.shape[0]
        embeddings = np.ones((batch, 512), dtype=np.float32)
        norms = np.linalg.norm(embeddings, axis=1, keepdims=True)
        return embeddings / norms


class FaceRecognizerBatchTests(unittest.TestCase):
    def test_fixed_output_shape_skips_doomed_coreml_batch_attempt(self):
        recognizer = BatchAwareFaceRecognizer(_FixedOutputSession())
        crops = [np.zeros((32, 32, 3), dtype=np.uint8) for _ in range(3)]

        embeddings = recognizer.recognize_batch(crops)

        self.assertEqual(len(embeddings), 3)
        self.assertEqual(recognizer.run_shapes, [
            (1, 3, 112, 112),
            (1, 3, 112, 112),
            (1, 3, 112, 112),
        ])
        self.assertFalse(recognizer.status()["batch_supported"])

    def test_dynamic_output_shape_uses_single_model_batch(self):
        recognizer = BatchAwareFaceRecognizer(_DynamicOutputSession())
        crops = [np.zeros((32, 32, 3), dtype=np.uint8) for _ in range(3)]

        embeddings = recognizer.recognize_batch(crops)

        self.assertEqual(len(embeddings), 3)
        self.assertEqual(recognizer.run_shapes, [(3, 3, 112, 112)])
        self.assertTrue(recognizer.status()["batch_supported"])


if __name__ == "__main__":
    unittest.main()
