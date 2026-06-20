"""SCRFD 人脸检测器（buffalo_sc）

使用 onnxruntime 运行 insightface buffalo_sc 中的 SCRFD 检测模型。
模型自动从 insightface GitHub release 下载。
"""

import os
import urllib.request
from pathlib import Path
import numpy as np
import cv2

from .runtime import build_model_status, provider_options, resolve_model_path, selected_backend

MODEL_FILENAME = "det_500m.onnx"
BUFFALO_ZIP = "buffalo_sc.zip"
BUFFALO_URL = "https://github.com/deepinsight/insightface/releases/download/v0.7/buffalo_sc.zip"


def distance2bbox(points, distance, max_shape=None):
    x1 = points[:, 0] - distance[:, 0]
    y1 = points[:, 1] - distance[:, 1]
    x2 = points[:, 0] + distance[:, 2]
    y2 = points[:, 1] + distance[:, 3]
    if max_shape is not None:
        x1 = np.clip(x1, 0, max_shape[1])
        y1 = np.clip(y1, 0, max_shape[0])
        x2 = np.clip(x2, 0, max_shape[1])
        y2 = np.clip(y2, 0, max_shape[0])
    return np.stack([x1, y1, x2, y2], axis=-1)


def distance2kps(points, distance, max_shape=None):
    preds = []
    for i in range(0, distance.shape[1], 2):
        px = points[:, i % 2] + distance[:, i]
        py = points[:, i % 2 + 1] + distance[:, i + 1]
        if max_shape is not None:
            px = np.clip(px, 0, max_shape[1])
            py = np.clip(py, 0, max_shape[0])
        preds.append(px)
        preds.append(py)
    return np.stack(preds, axis=-1)


def nms(boxes, scores, iou_threshold=0.4):
    x1 = boxes[:, 0]
    y1 = boxes[:, 1]
    x2 = boxes[:, 2]
    y2 = boxes[:, 3]
    areas = (x2 - x1 + 1) * (y2 - y1 + 1)
    order = scores.argsort()[::-1]
    keep = []
    while order.size > 0:
        i = order[0]
        keep.append(i)
        xx1 = np.maximum(x1[i], x1[order[1:]])
        yy1 = np.maximum(y1[i], y1[order[1:]])
        xx2 = np.minimum(x2[i], x2[order[1:]])
        yy2 = np.minimum(y2[i], y2[order[1:]])
        w = np.maximum(0.0, xx2 - xx1 + 1)
        h = np.maximum(0.0, yy2 - yy1 + 1)
        inter = w * h
        ovr = inter / (areas[i] + areas[order[1:]] - inter)
        inds = np.where(ovr <= iou_threshold)[0]
        order = order[inds + 1]
    return keep


class FaceDetector:
    _cache_dir = Path.home() / ".cache" / "aicam" / "models"
    STRIDES = [8, 16, 32]

    def __init__(self, conf_threshold: float = 0.3):
        self.conf_threshold = conf_threshold
        self._session = None
        self._providers = []
        self._last_error = ""
        self._input_name = ""
        self._batch_supported = False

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
        print(f"[face_detector] downloading {BUFFALO_URL} ...")
        urllib.request.urlretrieve(BUFFALO_URL, str(zip_path))
        import zipfile
        with zipfile.ZipFile(str(zip_path)) as z:
            z.extract(str(self._cache_dir))
        zip_path.unlink()
        # Rename det_500m.onnx if extracted to subdir
        extracted = self._cache_dir / "det_500m.onnx"
        if not extracted.exists():
            for f in self._cache_dir.iterdir():
                if f.is_dir() and (f / "det_500m.onnx").exists():
                    os.rename(str(f / "det_500m.onnx"), str(extracted))
                    break
        print("[face_detector] download done")

    def _ensure_loaded(self):
        if self._session is not None:
            return
        import onnxruntime as ort
        self._download()
        self._session = ort.InferenceSession(str(self._model_path()), providers=provider_options())
        self._providers = self._session.get_providers()
        self._input_name = self._session.get_inputs()[0].name
        self._batch_supported = self._detect_batch_support()
        status = build_model_status(self._providers, selected_backend(), "")
        if not status["ready"]:
            raise RuntimeError(f"expected GPU primary provider for {selected_backend()}, got {self._providers}")

    def _detect_batch_support(self) -> bool:
        if self._session is None:
            return False
        input_shape = self._session.get_inputs()[0].shape
        if input_shape and input_shape[0] == 1:
            return False
        output_shapes = [output.shape for output in self._session.get_outputs()]
        if any(shape and shape[0] == 1 for shape in output_shapes):
            return False
        return True

    def _map_detection_to_original(self, detection: dict, meta: dict) -> dict:
        scale = float(meta["scale"])
        orig_width = float(meta["orig_width"])
        orig_height = float(meta["orig_height"])
        bbox = np.array(detection["bbox"], dtype=np.float32).copy()
        bbox[[0, 2]] = np.clip(bbox[[0, 2]] / scale, 0, orig_width)
        bbox[[1, 3]] = np.clip(bbox[[1, 3]] / scale, 0, orig_height)

        keypoints = np.array(detection["keypoints"], dtype=np.float32).copy()
        keypoints[:, 0] = np.clip(keypoints[:, 0] / scale, 0, orig_width)
        keypoints[:, 1] = np.clip(keypoints[:, 1] / scale, 0, orig_height)
        return {
            "bbox": bbox.astype(float).tolist(),
            "keypoints": keypoints.astype(float).tolist(),
            "confidence": float(detection["confidence"]),
        }

    def _postprocess(self, outputs, meta, conf_threshold: float):
        dets = []
        input_height = int(meta["input_height"])
        input_width = int(meta["input_width"])
        resized_height = int(meta["resized_height"])
        resized_width = int(meta["resized_width"])
        for idx, stride in enumerate(self.STRIDES):
            scores = self._output_rows(outputs[idx]).reshape(-1)
            bboxes = self._output_rows(outputs[idx + 3])
            kps = self._output_rows(outputs[idx + 6])

            feat_h = input_height // stride
            feat_w = input_width // stride
            anchor_x, anchor_y = np.meshgrid(np.arange(feat_w), np.arange(feat_h))
            anchors = np.stack([anchor_x.ravel() * stride, anchor_y.ravel() * stride], axis=1)
            num_anchors = max(1, scores.shape[0] // max(1, anchors.shape[0]))
            if num_anchors > 1:
                anchors = np.repeat(anchors, num_anchors, axis=0)
            row_count = min(scores.shape[0], bboxes.shape[0], kps.shape[0], anchors.shape[0])
            scores, bboxes, kps, anchors = (
                scores[:row_count],
                bboxes[:row_count],
                kps[:row_count],
                anchors[:row_count],
            )

            keep = scores > conf_threshold
            if not keep.any():
                continue
            scores, bboxes, kps = scores[keep], bboxes[keep] * stride, kps[keep] * stride
            anchors = anchors[keep]
            decoded_boxes = distance2bbox(anchors, bboxes, (resized_height, resized_width))
            decoded_kps = distance2kps(anchors, kps, (resized_height, resized_width))

            for i in range(len(scores)):
                dets.append(self._map_detection_to_original({
                    "bbox": decoded_boxes[i].tolist(),
                    "keypoints": decoded_kps[i].reshape(-1, 2).tolist(),
                    "confidence": float(scores[i]),
                }, meta))

        if len(dets) > 1:
            boxes_arr = np.array([d["bbox"] for d in dets])
            scores_arr = np.array([d["confidence"] for d in dets])
            keep_idx = nms(boxes_arr, scores_arr, 0.4)
            dets = [dets[i] for i in keep_idx]
        return dets

    def _output_rows(self, output):
        arr = np.asarray(output)
        if arr.ndim == 3 and arr.shape[0] == 1:
            return arr[0]
        return arr

    def detect(self, frame: np.ndarray, conf_threshold: float | None = None) -> list[dict]:
        try:
            self._ensure_loaded()
        except Exception as e:
            self._last_error = str(e)
            print(f"[face_detector] model not available: {e}")
            return []
        blob, meta = self._preprocess(frame)
        return self._detect_preprocessed(blob, meta, conf_threshold if conf_threshold is not None else self.conf_threshold)

    def detect_batch(
        self,
        frames: list[np.ndarray],
        conf_thresholds: list[float] | None = None,
    ) -> list[list[dict]]:
        if not frames:
            return []
        try:
            self._ensure_loaded()
        except Exception as e:
            self._last_error = str(e)
            print(f"[face_detector] model not available: {e}")
            return [[] for _ in frames]

        thresholds = conf_thresholds or [self.conf_threshold] * len(frames)
        if len(thresholds) != len(frames):
            raise ValueError("conf_thresholds length must match frames length")

        preprocessed = [self._preprocess(frame) for frame in frames]
        if not self._batch_supported:
            return [
                self._detect_preprocessed(blob, meta, threshold)
                for (blob, meta), threshold in zip(preprocessed, thresholds)
            ]

        blobs = np.concatenate([blob for blob, _ in preprocessed], axis=0)
        try:
            outputs = self._session.run(None, {self._input_name: blobs})
        except Exception as e:
            self._batch_supported = False
            self._last_error = f"batch disabled after failed run: {e}"
            return [
                self._detect_preprocessed(blob, meta, threshold)
                for (blob, meta), threshold in zip(preprocessed, thresholds)
            ]

        results: list[list[dict]] = []
        for idx, ((_, meta), threshold) in enumerate(zip(preprocessed, thresholds)):
            per_frame_outputs = []
            for output in outputs:
                arr = np.asarray(output)
                if arr.ndim >= 3 and arr.shape[0] == len(frames):
                    per_frame_outputs.append(arr[idx:idx + 1])
                else:
                    per_frame_outputs.append(arr)
            results.append(self._postprocess(per_frame_outputs, meta, threshold))
        return results

    def _detect_preprocessed(self, blob, meta, conf_threshold: float) -> list[dict]:
        outputs = self._session.run(None, {self._input_name: blob})
        return self._postprocess(outputs, meta, conf_threshold)

    def status(self) -> dict:
        if self._session is None:
            return build_model_status([], selected_backend(), self._last_error)
        status = build_model_status(self._providers, selected_backend(), self._last_error)
        status["batch_supported"] = self._batch_supported
        return status

    def _preprocess(self, frame):
        h, w = frame.shape[:2]
        target = 640
        scale = target / max(h, w)
        new_w, new_h = int(round(w * scale)), int(round(h * scale))
        resized = cv2.resize(frame, (new_w, new_h)).astype(np.float32)
        canvas = np.zeros((target, target, 3), dtype=np.float32)
        canvas[:new_h, :new_w] = resized
        # Match insightface SCRFD preprocessing: BGR input -> RGB blob, mean/std normalized.
        canvas = canvas[:, :, ::-1]
        blob = (canvas - 127.5) / 128.0
        blob = blob.transpose(2, 0, 1)[np.newaxis, ...]
        return blob, {
            "scale": scale,
            "orig_width": w,
            "orig_height": h,
            "input_width": target,
            "input_height": target,
            "resized_width": new_w,
            "resized_height": new_h,
        }
