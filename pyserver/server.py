#!/usr/bin/env python3
import os, sys, io, json, time, signal, logging
from pathlib import Path
import numpy as np
import cv2
from flask import Flask, request, jsonify

sys.path.insert(0, str(Path(__file__).resolve().parent))
from models.detector import PersonDetector
from models.body_recognizer import BodyRecognizer
from models.face_detector import FaceDetector
from models.face_recall import detect_faces_with_person_rois
from models.face_recognizer import FaceRecognizer
from models.pose_estimator import PoseEstimator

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

@app.route("/status", methods=["GET"])
def status():
    return jsonify({
        "ready": _models_ready,
        "gpu": _models_ready,
        "mode": _gpu_mode,
        "models": _model_status,
        "error": _startup_error,
        "uptime": round(time.time() - _start_time, 1),
    })

@app.route("/detect", methods=["POST"])
def detect():
    if not _models_ready:
        return jsonify({"error": _startup_error or "GPU-only mode unavailable"}), 503
    try:
        frame = _decode_jpeg(request.get_data())
    except ValueError as e:
        return jsonify({"error": str(e)}), 400
    try:
        persons = _get_detector().detect(frame)
    except Exception as e:
        log.warning(f"person detection failed: {e}")
        persons = []
    try:
        faces = detect_faces_with_person_rois(frame, persons, _get_face_detector())
    except Exception as e:
        log.warning(f"face detection failed: {e}")
        faces = []
    try:
        poses = _get_pose_estimator().estimate(frame)
    except Exception as e:
        log.warning(f"pose estimation failed: {e}")
        poses = []
    return jsonify({"persons": persons, "faces": faces, "poses": poses})

@app.route("/recognize", methods=["POST"])
def recognize():
    if not _models_ready:
        return jsonify({"error": _startup_error or "GPU-only mode unavailable"}), 503
    try:
        face_crop = _decode_jpeg(request.get_data())
    except ValueError as e:
        return jsonify({"error": str(e)}), 400
    embedding = _get_face_recognizer().recognize(face_crop)
    return jsonify({"embedding": embedding})

@app.route("/recognize-body", methods=["POST"])
def recognize_body():
    if not _models_ready:
        return jsonify({"error": _startup_error or "GPU-only mode unavailable"}), 503
    try:
        body_crop = _decode_jpeg(request.get_data())
    except ValueError as e:
        return jsonify({"error": str(e)}), 400
    embedding = _get_body_recognizer().recognize(body_crop)
    return jsonify({"embedding": embedding})

@app.route("/batch-detect", methods=["POST"])
def batch_detect():
    if not _models_ready:
        return jsonify({"error": _startup_error or "GPU-only mode unavailable"}), 503
    data = request.get_json()
    if not data or "frames" not in data:
        return jsonify({"error": "missing frames"}), 400
    results = []
    for item in data["frames"]:
        fid = item.get("frame_id", 0)
        try:
            jpeg_bytes = bytes.fromhex(item["jpeg"]) if "jpeg" in item else b""
            if not jpeg_bytes: continue
            frame = _decode_jpeg(jpeg_bytes)
        except (ValueError, KeyError) as e:
            results.append({"frame_id": fid, "error": str(e)})
            continue
        persons = _get_detector().detect(frame)
        faces = detect_faces_with_person_rois(frame, persons, _get_face_detector())
        poses = _get_pose_estimator().estimate(frame)
        results.append({"frame_id": fid, "persons": persons, "faces": faces, "poses": poses})
    return jsonify({"frames": results})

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
        _gpu_mode = "coreml"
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
