"""YOLOv8n-pose 姿态估计器。

使用 ONNX Runtime + CoreMLExecutionProvider 运行 yolov8n-pose.onnx，
输出 17 个 COCO 关键点。
"""

import numpy as np

from .yolo_onnx import CoreMLYOLOBase, nms


class PoseEstimator(CoreMLYOLOBase):
    MODEL_NAME = "yolov8n-pose.onnx"

    def __init__(self, conf_threshold: float = 0.5):
        super().__init__(self.MODEL_NAME, conf_threshold=conf_threshold, iou_threshold=0.45)

    def estimate(self, frame: np.ndarray) -> list[dict]:
        try:
            self._ensure_loaded()
        except Exception as exc:
            self._last_error = str(exc)
            raise

        blob, scale, width, height = self._preprocess(frame)
        raw = self._session.run(None, {self._input_name: blob})[0][0].T
        scores = raw[:, 4]
        keep = scores >= self.conf_threshold
        if not np.any(keep):
            return []

        rows = raw[keep]
        boxes = self._xywh_to_xyxy(rows[:, :4], scale, width, height)
        scores = scores[keep]
        selected = nms(boxes, scores, self.iou_threshold)

        poses = []
        for idx in selected:
            row = rows[idx]
            keypoints = row[5:].reshape(17, 3).copy()
            keypoints[:, 0] = np.clip(keypoints[:, 0] / scale, 0, width)
            keypoints[:, 1] = np.clip(keypoints[:, 1] / scale, 0, height)
            poses.append({
                "keypoints": keypoints.tolist(),
                "confidence": float(scores[idx]),
            })
        self._last_error = ""
        return poses
