#!/usr/bin/env python3
import os, sys, io, json, time, signal, logging
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
import numpy as np
import cv2
from flask import Flask, request, jsonify

sys.path.insert(0, str(Path(__file__).resolve().parent))
from models.detector import PersonDetector
from models.body_recognizer import BodyRecognizer
from models.face_detector import FaceDetector
from models.face_recall import detect_roi_faces, merge_face_detections
from models.face_recognizer import FaceRecognizer
from models.pose_estimator import PoseEstimator
from models.runtime import selected_backend, selected_cuda_device_id, selected_device_name

logging.basicConfig(level=logging.INFO, format="%(asctime)s [%(levelname)s] %(message)s")
log = logging.getLogger("sidecar")
app = Flask(__name__)

_detector = None
_face_detector = None
_face_recognizer = None
_pose_estimator = None
_body_recognizer = None
_models_ready = False
_start_time = time.time()
_model_status = {}
_startup_error = ""
_gpu_mode = "unavailable"
_pose_skip_when_no_person = os.environ.get("POSE_SKIP_WHEN_NO_PERSON", "true").lower() != "false"
_detect_executor = ThreadPoolExecutor(max_workers=max(2, int(os.environ.get("SIDECAR_DETECT_WORKERS", "3"))))

class ModelInferenceError(RuntimeError):
    def __init__(self, stage, model, message):
        super().__init__(message)
        self.stage = stage
        self.model = model
        self.backend = _gpu_mode
        self.message = str(message)

    def to_response(self):
        return {
            "error": self.message,
            "stage": self.stage,
            "model": self.model,
            "backend": self.backend,
        }

def _get_detector():
    global _detector
    if _detector is None: _detector = PersonDetector()
    return _detector

def _get_face_detector():
    global _face_detector
    if _face_detector is None: _face_detector = FaceDetector()
    return _face_detector

def _get_face_recognizer():
    global _face_recognizer
    if _face_recognizer is None: _face_recognizer = FaceRecognizer()
    return _face_recognizer

def _get_body_recognizer():
    global _body_recognizer
    if _body_recognizer is None: _body_recognizer = BodyRecognizer()
    return _body_recognizer

def _get_pose_estimator():
    global _pose_estimator
    if _pose_estimator is None: _pose_estimator = PoseEstimator()
    return _pose_estimator

def _decode_jpeg(data):
    arr = np.frombuffer(data, dtype=np.uint8)
    img = cv2.imdecode(arr, cv2.IMREAD_COLOR)
    if img is None: raise ValueError("invalid JPEG")
    return img

def _ms(start):
    return round((time.perf_counter() - start) * 1000, 3)

def _timed_call(fn, *args, **kwargs):
    start = time.perf_counter()
    return fn(*args, **kwargs), _ms(start)

def _frame_id_from_filename(name, fallback):
    try:
        stem = Path(name or "").stem
        return int(stem)
    except Exception:
        return fallback

def _detect_frame(frame):
    face_detector = None
    full_face_future = None
    try:
        face_detector = _get_face_detector()
        full_face_future = _detect_executor.submit(_timed_call, face_detector.detect, frame)
    except Exception as e:
        raise ModelInferenceError("face_schedule", "face_detector", e)
    try:
        person_future = _detect_executor.submit(_timed_call, _get_detector().detect, frame)
        persons, person_ms = person_future.result()
    except Exception as e:
        raise ModelInferenceError("person", "person_detector", e)

    try:
        if full_face_future is None:
            full_frame_faces = []
            face_full_ms = 0.0
        else:
            full_frame_faces, face_full_ms = full_face_future.result()
    except Exception as e:
        raise ModelInferenceError("face", "face_detector", e)

    if face_detector is None:
        roi_future = None
    else:
        roi_future = _detect_executor.submit(_timed_call, detect_roi_faces, frame, persons, face_detector)
    pose_skipped = False
    pose_future = None
    try:
        if _pose_skip_when_no_person and len(persons) == 0:
            poses = []
            pose_ms = 0.0
            pose_skipped = True
        else:
            pose_future = _detect_executor.submit(_timed_call, _get_pose_estimator().estimate, frame)
    except Exception as e:
        raise ModelInferenceError("pose_schedule", "pose_estimator", e)

    try:
        if roi_future is None:
            roi_faces = []
            face_roi_ms = 0.0
        else:
            roi_faces, face_roi_ms = roi_future.result()
        faces = merge_face_detections(full_frame_faces, roi_faces)
    except Exception as e:
        log.warning(f"ROI face detection failed: {e}")
        faces = full_frame_faces
        face_roi_ms = 0.0

    if pose_future is not None:
        try:
            poses, pose_ms = pose_future.result()
        except Exception as e:
            raise ModelInferenceError("pose", "pose_estimator", e)

    face_ms = round(face_full_ms + face_roi_ms, 3)
    timings = {
        "person_ms": person_ms,
        "face_ms": face_ms,
        "face_full_ms": face_full_ms,
        "face_roi_ms": face_roi_ms,
        "pose_ms": pose_ms,
    }
    counts = {"persons": len(persons), "faces": len(faces), "poses": len(poses)}
    return persons, faces, poses, timings, counts, pose_skipped

def _batch_recognize_response(files, recognizer, timing_key):
    req_start = time.perf_counter()
    crops = []
    crop_ids = []
    results = []
    decode_ms_total = 0.0
    for idx, file in enumerate(files):
        crop_id = _frame_id_from_filename(file.filename, idx)
        try:
            decode_start = time.perf_counter()
            crop = _decode_jpeg(file.read())
            decode_ms_total += _ms(decode_start)
            crops.append(crop)
            crop_ids.append(crop_id)
        except ValueError as e:
            results.append({"crop_id": crop_id, "embedding": [], "error": str(e)})
    recognize_start = time.perf_counter()
    embeddings = recognizer.recognize_batch(crops)
    recognize_ms = _ms(recognize_start)
    for crop_id, embedding in zip(crop_ids, embeddings):
        results.append({"crop_id": crop_id, "embedding": embedding})
    timings = {
        "decode_ms": round(decode_ms_total, 3),
        timing_key: recognize_ms,
        "total_ms": _ms(req_start),
    }
    return jsonify({"crops": results, "timings": timings, "counts": {"crops": len(results)}})

@app.route("/status", methods=["GET"])
def status():
    return jsonify({
        "ready": _models_ready,
        "gpu": _models_ready,
        "mode": _gpu_mode,
        "backend": _gpu_mode,
        "device": selected_device_name() if _models_ready else "",
        "device_id": selected_cuda_device_id(),
        "config": {
            "inference_backend": os.environ.get("AICAM_INFERENCE_BACKEND", "auto"),
            "cuda_device_id": selected_cuda_device_id(),
        },
        "models": _model_status,
        "error": _startup_error,
        "uptime": round(time.time() - _start_time, 1),
    })

@app.route("/detect", methods=["POST"])
def detect():
    req_start = time.perf_counter()
    if not _models_ready:
        return jsonify({"error": _startup_error or "GPU-only mode unavailable"}), 503
    try:
        decode_start = time.perf_counter()
        frame = _decode_jpeg(request.get_data())
        decode_ms = _ms(decode_start)
    except ValueError as e:
        return jsonify({"error": str(e)}), 400
    try:
        persons, faces, poses, stage_timings, counts, pose_skipped = _detect_frame(frame)
    except ModelInferenceError as e:
        log.exception("detect failed stage=%s model=%s", e.stage, e.model)
        return jsonify(e.to_response()), 500
    timings = {
        "decode_ms": decode_ms,
        "person_ms": stage_timings["person_ms"],
        "face_ms": stage_timings["face_ms"],
        "pose_ms": stage_timings["pose_ms"],
        "total_ms": _ms(req_start),
    }
    log.info(
        "detect timings=%s counts=%s providers=%s",
        timings,
        counts,
        {
            "person": _get_detector().status().get("provider", ""),
            "face": _get_face_detector().status().get("provider", ""),
            "pose": _get_pose_estimator().status().get("provider", ""),
        },
    )
    return jsonify({"persons": persons, "faces": faces, "poses": poses, "timings": timings, "counts": counts, "pose_skipped": pose_skipped})

@app.route("/recognize", methods=["POST"])
def recognize():
    req_start = time.perf_counter()
    if not _models_ready:
        return jsonify({"error": _startup_error or "GPU-only mode unavailable"}), 503
    try:
        decode_start = time.perf_counter()
        face_crop = _decode_jpeg(request.get_data())
        decode_ms = _ms(decode_start)
    except ValueError as e:
        return jsonify({"error": str(e)}), 400
    recognize_start = time.perf_counter()
    embedding = _get_face_recognizer().recognize(face_crop)
    timings = {
        "decode_ms": decode_ms,
        "face_recognize_ms": _ms(recognize_start),
        "total_ms": _ms(req_start),
    }
    log.info("recognize timings=%s provider=%s", timings, _get_face_recognizer().status().get("provider", ""))
    return jsonify({"embedding": embedding, "timings": timings})

@app.route("/recognize-body", methods=["POST"])
def recognize_body():
    req_start = time.perf_counter()
    if not _models_ready:
        return jsonify({"error": _startup_error or "GPU-only mode unavailable"}), 503
    try:
        decode_start = time.perf_counter()
        body_crop = _decode_jpeg(request.get_data())
        decode_ms = _ms(decode_start)
    except ValueError as e:
        return jsonify({"error": str(e)}), 400
    recognize_start = time.perf_counter()
    embedding = _get_body_recognizer().recognize(body_crop)
    timings = {
        "decode_ms": decode_ms,
        "body_recognize_ms": _ms(recognize_start),
        "total_ms": _ms(req_start),
    }
    log.info("recognize-body timings=%s provider=%s", timings, _get_body_recognizer().status().get("provider", ""))
    return jsonify({"embedding": embedding, "timings": timings})

@app.route("/batch-detect", methods=["POST"])
def batch_detect():
    req_start = time.perf_counter()
    if not _models_ready:
        return jsonify({"error": _startup_error or "GPU-only mode unavailable"}), 503
    files = request.files.getlist("frames")
    if not files and request.is_json:
        data = request.get_json()
        files = []
        if data and "frames" in data:
            # Backward-compatible path for older tests/tools. Prefer multipart in production.
            for item in data["frames"]:
                class _MemoryFile:
                    def __init__(self, filename, payload):
                        self.filename = filename
                        self._payload = payload
                    def read(self):
                        return self._payload
                fid = item.get("frame_id", len(files))
                payload = bytes.fromhex(item.get("jpeg", ""))
                files.append(_MemoryFile(f"{fid}.jpg", payload))
    if not files:
        return jsonify({"error": "missing frames"}), 400
    results = []
    totals = {"decode_ms": 0.0, "person_ms": 0.0, "face_ms": 0.0, "pose_ms": 0.0}
    total_counts = {"persons": 0, "faces": 0, "poses": 0}
    for idx, file in enumerate(files):
        fid = _frame_id_from_filename(file.filename, idx)
        try:
            decode_start = time.perf_counter()
            frame = _decode_jpeg(file.read())
            decode_ms = _ms(decode_start)
        except ValueError as e:
            results.append({"frame_id": fid, "error": str(e)})
            continue
        try:
            persons, faces, poses, timings, counts, pose_skipped = _detect_frame(frame)
        except ModelInferenceError as e:
            log.exception("batch-detect failed frame=%s stage=%s model=%s", fid, e.stage, e.model)
            return jsonify(e.to_response()), 500
        timings["decode_ms"] = decode_ms
        timings["total_ms"] = round(decode_ms + timings["person_ms"] + timings["face_ms"] + timings["pose_ms"], 3)
        for key in totals:
            totals[key] += timings.get(key, 0.0)
        for key in total_counts:
            total_counts[key] += counts.get(key, 0)
        results.append({
            "frame_id": fid,
            "persons": persons,
            "faces": faces,
            "poses": poses,
            "timings": timings,
            "counts": counts,
            "pose_skipped": pose_skipped,
        })
    totals["total_ms"] = _ms(req_start)
    log.info("batch-detect frames=%d timings=%s counts=%s", len(results), totals, total_counts)
    return jsonify({"frames": results, "timings": totals, "counts": total_counts})

@app.route("/batch-recognize", methods=["POST"])
def batch_recognize():
    if not _models_ready:
        return jsonify({"error": _startup_error or "GPU-only mode unavailable"}), 503
    files = request.files.getlist("crops")
    if not files:
        return jsonify({"error": "missing crops"}), 400
    response = _batch_recognize_response(files, _get_face_recognizer(), "face_recognize_ms")
    log.info("batch-recognize crops=%d", len(files))
    return response

@app.route("/batch-recognize-body", methods=["POST"])
def batch_recognize_body():
    if not _models_ready:
        return jsonify({"error": _startup_error or "GPU-only mode unavailable"}), 503
    files = request.files.getlist("crops")
    if not files:
        return jsonify({"error": "missing crops"}), 400
    response = _batch_recognize_response(files, _get_body_recognizer(), "body_recognize_ms")
    log.info("batch-recognize-body crops=%d", len(files))
    return response

def _preload_models():
    global _models_ready, _model_status, _startup_error, _gpu_mode
    log.info("preloading models...")
    try:
        detector = _get_detector()
        detector._ensure_loaded()
        log.info("  [ok] PersonDetector")
        _model_status["person_detector"] = detector.status()

        face_detector = _get_face_detector()
        face_detector._ensure_loaded()
        log.info("  [ok] FaceDetector")
        _model_status["face_detector"] = face_detector.status()

        face_recognizer = _get_face_recognizer()
        face_recognizer._ensure_loaded()
        log.info("  [ok] FaceRecognizer")
        _model_status["face_recognizer"] = face_recognizer.status()

        body_recognizer = _get_body_recognizer()
        body_recognizer._ensure_loaded()
        log.info("  [ok] BodyRecognizer")
        _model_status["body_recognizer"] = body_recognizer.status()

        pose_estimator = _get_pose_estimator()
        pose_estimator._ensure_loaded()
        log.info("  [ok] PoseEstimator")
        _model_status["pose_estimator"] = pose_estimator.status()

        failing = next((name for name, st in _model_status.items() if not st.get("ready") or not st.get("gpu")), "")
        if failing:
            raise RuntimeError(f"{failing} not on GPU: {_model_status[failing].get('error') or _model_status[failing].get('provider') or _model_status[failing].get('device')}")

        _models_ready = True
        _gpu_mode = selected_backend()
        _startup_error = ""
        log.info("all models loaded")
    except Exception as e:
        _models_ready = False
        _gpu_mode = "unavailable"
        _startup_error = str(e)
        if _detector is not None:
            _model_status["person_detector"] = _detector.status()
        if _face_detector is not None:
            _model_status["face_detector"] = _face_detector.status()
        if _face_recognizer is not None:
            _model_status["face_recognizer"] = _face_recognizer.status()
        if _body_recognizer is not None:
            _model_status["body_recognizer"] = _body_recognizer.status()
        if _pose_estimator is not None:
            _model_status["pose_estimator"] = _pose_estimator.status()
        log.error(f"model preloading failed: {e}")

if __name__ == "__main__":
    import threading
    threading.Thread(target=_preload_models, daemon=True).start()
    host = os.environ.get("SIDECAR_HOST", "127.0.0.1")
    port = int(os.environ.get("SIDECAR_PORT", "9090"))
    log.info(f"AiCam sidecar starting on {host}:{port}")
    app.run(host=host, port=port, debug=False, use_reloader=False)
