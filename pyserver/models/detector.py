"""YOLOv8n 人形检测器

使用 ONNX Runtime + CoreMLExecutionProvider 运行 yolov8n.onnx，
只保留 COCO person(class=0) 检测结果。
"""

import numpy as np

from .yolo_onnx import CoreMLYOLOBase, nms


class PersonDetector(CoreMLYOLOBase):
    COCO_PERSON_CLASS = 0
    MODEL_NAME = "yolov8n.onnx"

    def __init__(self, conf_threshold: float = 0.5):
        super().__init__(self.MODEL_NAME, conf_threshold=conf_threshold, iou_threshold=0.45)

    def detect(self, frame: np.ndarray) -> list[dict]:
        try:
            self._ensure_loaded()
        except Exception as exc:
            self._last_error = str(exc)
            raise

        blob, scale, width, height = self._preprocess(frame)
        raw = self._session.run(None, {self._input_name: blob})[0][0].T
        scores = raw[:, 4 + self.COCO_PERSON_CLASS]
        keep = scores >= self.conf_threshold
        if not np.any(keep):
            return []

        boxes = self._xywh_to_xyxy(raw[keep, :4], scale, width, height)
        scores = scores[keep]
        selected = nms(boxes, scores, self.iou_threshold)
        detections = []
        for idx in selected:
            x1, y1, x2, y2 = boxes[idx].tolist()
            detections.append({
                "bbox": [float(x1), float(y1), float(x2), float(y2)],
                "confidence": float(scores[idx]),
            })
        self._last_error = ""
        return detections
