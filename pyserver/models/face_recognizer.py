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

from .runtime import build_model_status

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

    def _model_path(self) -> Path:
        self._cache_dir.mkdir(parents=True, exist_ok=True)
        return self._cache_dir / MODEL_FILENAME

    def _download(self):
        model_path = self._model_path()
        if model_path.exists():
            return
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
        providers = ["CoreMLExecutionProvider"]
        self._session = ort.InferenceSession(str(self._model_path()), providers=providers)
        self._providers = self._session.get_providers()
        status = build_model_status(self._providers, "coreml", "")
        if not status["ready"]:
            raise RuntimeError(f"expected CoreMLExecutionProvider as primary provider, got {self._providers}")
        self._input_name = self._session.get_inputs()[0].name

    def recognize(self, face_crop: np.ndarray) -> list[float]:
        try:
            self._ensure_loaded()
        except Exception as e:
            self._last_error = str(e)
            print(f"[face_recognizer] model not available: {e}")
            return []
        aligned = self._preprocess(face_crop)
        outputs = self._session.run(None, {self._input_name: aligned})
        embedding = outputs[0].flatten().tolist()
        norm = np.linalg.norm(embedding)
        if norm > 0:
            embedding = (np.array(embedding) / norm).tolist()
        return embedding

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
            return build_model_status([], "coreml", self._last_error)
        return build_model_status(self._providers, "coreml", self._last_error)
