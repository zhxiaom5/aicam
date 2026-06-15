"""OSNet-based body re-identification feature extractor."""

from pathlib import Path

import cv2
import numpy as np

from .runtime import build_model_status, resolve_model_path


MODEL_FILENAME = "osnet_x0_25_msmt17.onnx"
INPUT_WIDTH = 128
INPUT_HEIGHT = 256


class BodyRecognizer:
    def __init__(self):
        self._session = None
        self._providers = []
        self._input_name = ""
        self._last_error = ""

    def _model_path(self) -> Path:
        return resolve_model_path(MODEL_FILENAME)

    def _ensure_loaded(self):
        if self._session is not None:
            return
        import onnxruntime as ort

        model_path = self._model_path()
        if not model_path.exists():
            raise FileNotFoundError(f"missing model: {model_path}. run scripts/download_models.sh first")
        self._session = ort.InferenceSession(str(model_path), providers=["CoreMLExecutionProvider"])
        self._providers = self._session.get_providers()
        status = build_model_status(self._providers, "coreml", "")
        if not status["ready"]:
            raise RuntimeError(f"expected CoreML primary provider, got {self._providers}")
        self._input_name = self._session.get_inputs()[0].name

    def _preprocess(self, crop: np.ndarray) -> np.ndarray:
        resized = cv2.resize(crop, (INPUT_WIDTH, INPUT_HEIGHT))
        rgb = cv2.cvtColor(resized, cv2.COLOR_BGR2RGB).astype(np.float32) / 255.0
        mean = np.array([0.485, 0.456, 0.406], dtype=np.float32)
        std = np.array([0.229, 0.224, 0.225], dtype=np.float32)
        blob = (rgb - mean) / std
        blob = blob.transpose(2, 0, 1)[np.newaxis, ...]
        return blob

    def recognize(self, body_crop: np.ndarray) -> list[float]:
        try:
            self._ensure_loaded()
        except Exception as exc:
            self._last_error = str(exc)
            return []
        if body_crop is None or body_crop.size == 0:
            self._last_error = "empty crop"
            return []
        blob = self._preprocess(body_crop)
        outputs = self._session.run(None, {self._input_name: blob})
        embedding = np.array(outputs[0]).reshape(-1).astype(np.float32)
        norm = np.linalg.norm(embedding)
        if norm > 0:
            embedding = embedding / norm
        self._last_error = ""
        return embedding.tolist()

    def status(self) -> dict:
        if self._session is None:
            return build_model_status([], "coreml", self._last_error)
        return build_model_status(self._providers, "coreml", self._last_error)
