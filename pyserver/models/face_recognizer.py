"""ArcFace 人脸识别器（buffalo_sc w600k_mbf）

使用 onnxruntime 运行 insightface buffalo_sc 中的 ArcFace 模型。
模型自动从 insightface GitHub release 下载。
输出 512 维人脸特征向量。
"""

import os
import math
import urllib.request
from pathlib import Path
import numpy as np
import cv2

from .runtime import build_model_status, provider_options, resolve_model_path, selected_backend

MODEL_FILENAME = "w600k_mbf.onnx"
BUFFALO_ZIP = "buffalo_sc.zip"
BUFFALO_URL = "https://github.com/deepinsight/insightface/releases/download/v0.7/buffalo_sc.zip"
INPUT_SIZE = 112


class FaceRecognizer:
    _cache_dir = Path.home() / ".cache" / "aicam" / "models"

    def __init__(self):
        self._session = None
        self._providers = []
        self._last_error = ""
        self._input_name = ""
        self._supports_batch = None

    def _model_path(self) -> Path:
        return resolve_model_path(MODEL_FILENAME)

    def _download(self):
        model_path = self._model_path()
        if model_path.exists():
            return
        if os.environ.get("AICAM_OFFLINE", "").strip().lower() in {"1", "true", "yes"}:
            raise FileNotFoundError(f"missing model: {model_path}; AICAM_OFFLINE=1 disables runtime downloads")
        self._cache_dir.mkdir(parents=True, exist_ok=True)
        zip_path = self._cache_dir / BUFFALO_ZIP
        print(f"[face_recognizer] downloading {BUFFALO_URL} ...")
        urllib.request.urlretrieve(BUFFALO_URL, str(zip_path))
        import zipfile
        with zipfile.ZipFile(str(zip_path)) as z:
            z.extract(str(self._cache_dir))
        zip_path.unlink()
        extracted = self._cache_dir / "w600k_mbf.onnx"
        if not extracted.exists():
            for f in self._cache_dir.iterdir():
                if f.is_dir() and (f / "w600k_mbf.onnx").exists():
                    os.rename(str(f / "w600k_mbf.onnx"), str(extracted))
                    break
        print("[face_recognizer] download done")

    def _ensure_loaded(self):
        if self._session is not None:
            return
        import onnxruntime as ort
        self._download()
        self._session = ort.InferenceSession(str(self._model_path()), providers=provider_options())
        self._providers = self._session.get_providers()
        status = build_model_status(self._providers, selected_backend(), "")
        if not status["ready"]:
            raise RuntimeError(f"expected GPU primary provider for {selected_backend()}, got {self._providers}")
        self._input_name = self._session.get_inputs()[0].name
        self._supports_batch = self._model_supports_batch()

    def recognize(self, face_crop: np.ndarray) -> list[float]:
        try:
            self._ensure_loaded()
        except Exception as e:
            self._last_error = str(e)
            print(f"[face_recognizer] model not available: {e}")
            return []
        aligned = self._preprocess(face_crop)
        embedding = self._run_batch(aligned)[0]
        return embedding.tolist()

    def recognize_batch(self, face_crops: list[np.ndarray]) -> list[list[float]]:
        try:
            self._ensure_loaded()
        except Exception as e:
            self._last_error = str(e)
            print(f"[face_recognizer] model not available: {e}")
            return [[] for _ in face_crops]
        valid_blobs = []
        valid_indexes = []
        results: list[list[float]] = [[] for _ in face_crops]
        for idx, crop in enumerate(face_crops):
            if crop is None or crop.size == 0:
                continue
            valid_blobs.append(self._preprocess(crop)[0])
            valid_indexes.append(idx)
        if not valid_blobs:
            return results
        batch = np.stack(valid_blobs, axis=0)
        if self._supports_batch:
            try:
                embeddings = self._run_batch(batch)
            except Exception as e:
                self._last_error = f"batch disabled after failure: {e}"
                self._supports_batch = False
                embeddings = np.stack([self._run_batch(blob[np.newaxis, ...])[0] for blob in valid_blobs], axis=0)
        else:
            embeddings = np.stack([self._run_batch(blob[np.newaxis, ...])[0] for blob in valid_blobs], axis=0)
        for idx, embedding in zip(valid_indexes, embeddings):
            results[idx] = embedding.tolist()
        return results

    def _model_supports_batch(self) -> bool:
        try:
            input_shape = list(self._session.get_inputs()[0].shape)
            output_shape = list(self._session.get_outputs()[0].shape)
        except Exception:
            return False
        input_batch = input_shape[0] if input_shape else 1
        output_batch = output_shape[0] if output_shape else 1
        input_dynamic = isinstance(input_batch, str) or input_batch is None or input_batch == "None" or input_batch == -1
        output_dynamic = isinstance(output_batch, str) or output_batch is None or output_batch == "None" or output_batch == -1
        if not input_dynamic:
            return False
        # The current buffalo_sc ArcFace model reports output [1, 512]. CoreML fails
        # multi-crop runs for that shape, so skip the doomed batch attempt.
        return output_dynamic or (isinstance(output_batch, int) and output_batch > 1)

    def _run_batch(self, blob: np.ndarray) -> np.ndarray:
        outputs = self._session.run(None, {self._input_name: blob})
        embeddings = np.array(outputs[0]).reshape((blob.shape[0], -1)).astype(np.float32)
        norms = np.linalg.norm(embeddings, axis=1, keepdims=True)
        embeddings = np.divide(embeddings, norms, out=np.zeros_like(embeddings), where=norms > 0)
        return embeddings

    def _preprocess(self, face_crop: np.ndarray) -> np.ndarray:
        resized = cv2.resize(face_crop, (INPUT_SIZE, INPUT_SIZE))
        rgb = cv2.cvtColor(resized, cv2.COLOR_BGR2RGB)
        blob = rgb.astype(np.float32) / 255.0
        mean = np.array([0.5, 0.5, 0.5], dtype=np.float32)
        std = np.array([0.5, 0.5, 0.5], dtype=np.float32)
        blob = (blob - mean) / std
        # NCHW format (standard ArcFace)
        blob = blob.transpose(2, 0, 1)[np.newaxis, ...]
        return blob

    def status(self) -> dict:
        if self._session is None:
            return build_model_status([], selected_backend(), self._last_error)
        status = build_model_status(self._providers, selected_backend(), self._last_error)
        status["batch_supported"] = bool(self._supports_batch)
        return status
