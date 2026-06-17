import cv2
import numpy as np

from .runtime import build_model_status, provider_options, resolve_model_path, selected_backend


def nms(boxes: np.ndarray, scores: np.ndarray, iou_threshold: float) -> list[int]:
    if len(boxes) == 0:
        return []
    x1 = boxes[:, 0]
    y1 = boxes[:, 1]
    x2 = boxes[:, 2]
    y2 = boxes[:, 3]
    areas = np.maximum(0.0, x2 - x1) * np.maximum(0.0, y2 - y1)
    order = scores.argsort()[::-1]
    keep: list[int] = []
    while order.size > 0:
        i = int(order[0])
        keep.append(i)
        xx1 = np.maximum(x1[i], x1[order[1:]])
        yy1 = np.maximum(y1[i], y1[order[1:]])
        xx2 = np.minimum(x2[i], x2[order[1:]])
        yy2 = np.minimum(y2[i], y2[order[1:]])
        w = np.maximum(0.0, xx2 - xx1)
        h = np.maximum(0.0, yy2 - yy1)
        inter = w * h
        union = areas[i] + areas[order[1:]] - inter
        iou = np.divide(inter, union, out=np.zeros_like(inter), where=union > 0)
        remaining = np.where(iou <= iou_threshold)[0]
        order = order[remaining + 1]
    return keep


class CoreMLYOLOBase:
    def __init__(self, model_name: str, conf_threshold: float = 0.5, iou_threshold: float = 0.45):
        self.model_name = model_name
        self.conf_threshold = conf_threshold
        self.iou_threshold = iou_threshold
        self._session = None
        self._providers: list[str] = []
        self._input_name = ""
        self._last_error = ""

    def _ensure_loaded(self):
        if self._session is not None:
            return
        import onnxruntime as ort

        model_path = resolve_model_path(self.model_name)
        if not model_path.exists():
            raise FileNotFoundError(f"missing model: {model_path}. run scripts/download_models.sh first")
        self._session = ort.InferenceSession(str(model_path), providers=provider_options())
        self._providers = self._session.get_providers()
        self._input_name = self._session.get_inputs()[0].name
        if not build_model_status(self._providers, selected_backend(), "").get("ready"):
            raise RuntimeError(f"expected GPU primary provider for {selected_backend()}, got {self._providers}")

    def _preprocess(self, frame: np.ndarray):
        h, w = frame.shape[:2]
        scale = 640.0 / max(h, w)
        new_w, new_h = int(round(w * scale)), int(round(h * scale))
        resized = cv2.resize(frame, (new_w, new_h))
        canvas = np.zeros((640, 640, 3), dtype=np.uint8)
        canvas[:new_h, :new_w] = resized
        blob = canvas.astype(np.float32).transpose(2, 0, 1)[np.newaxis, ...] / 255.0
        return blob, scale, w, h

    def _xywh_to_xyxy(self, xywh: np.ndarray, scale: float, width: int, height: int) -> np.ndarray:
        boxes = np.empty_like(xywh)
        boxes[:, 0] = (xywh[:, 0] - xywh[:, 2] / 2.0) / scale
        boxes[:, 1] = (xywh[:, 1] - xywh[:, 3] / 2.0) / scale
        boxes[:, 2] = (xywh[:, 0] + xywh[:, 2] / 2.0) / scale
        boxes[:, 3] = (xywh[:, 1] + xywh[:, 3] / 2.0) / scale
        boxes[:, [0, 2]] = np.clip(boxes[:, [0, 2]], 0, width)
        boxes[:, [1, 3]] = np.clip(boxes[:, [1, 3]], 0, height)
        return boxes

    def status(self) -> dict:
        return build_model_status(self._providers, selected_backend(), self._last_error)
