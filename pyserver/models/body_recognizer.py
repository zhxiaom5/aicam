"""OSNet-based body re-identification feature extractor."""

from pathlib import Path

import cv2
import numpy as np

from .runtime import build_model_status, provider_options, resolve_model_path, selected_backend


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
        self._session = ort.InferenceSession(str(model_path), providers=provider_options())
        self._providers = self._session.get_providers()
        status = build_model_status(self._providers, selected_backend(), "")
        if not status["ready"]:
            raise RuntimeError(f"expected GPU primary provider for {selected_backend()}, got {self._providers}")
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
        embedding = self._run_batch(blob)[0]
        self._last_error = ""
        return embedding.tolist()

    def recognize_batch(self, body_crops: list[np.ndarray]) -> list[list[float]]:
        try:
            self._ensure_loaded()
        except Exception as exc:
            self._last_error = str(exc)
            return [[] for _ in body_crops]
        valid_blobs = []
        valid_indexes = []
        results: list[list[float]] = [[] for _ in body_crops]
        for idx, crop in enumerate(body_crops):
            if crop is None or crop.size == 0:
                continue
            valid_blobs.append(self._preprocess(crop)[0])
            valid_indexes.append(idx)
        if not valid_blobs:
            self._last_error = "empty crop batch"
            return results
        batch = np.stack(valid_blobs, axis=0)
        try:
            embeddings = self._run_batch(batch)
        except Exception:
            embeddings = np.stack([self._run_batch(blob[np.newaxis, ...])[0] for blob in valid_blobs], axis=0)
        for idx, embedding in zip(valid_indexes, embeddings):
            results[idx] = embedding.tolist()
        self._last_error = ""
        return results

    def _run_batch(self, blob: np.ndarray) -> np.ndarray:
        outputs = self._session.run(None, {self._input_name: blob})
        embeddings = np.array(outputs[0]).reshape((blob.shape[0], -1)).astype(np.float32)
        norms = np.linalg.norm(embeddings, axis=1, keepdims=True)
        return np.divide(embeddings, norms, out=np.zeros_like(embeddings), where=norms > 0)

    def status(self) -> dict:
        if self._session is None:
            return build_model_status([], selected_backend(), self._last_error)
        return build_model_status(self._providers, selected_backend(), self._last_error)
