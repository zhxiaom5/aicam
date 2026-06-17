from __future__ import annotations

from typing import Iterable


def _clamp(value: float, lower: float, upper: float) -> float:
    return max(lower, min(value, upper))


def build_face_search_regions(
    persons: list[dict],
    frame_width: int,
    frame_height: int,
    *,
    max_regions: int = 8,
    min_confidence: float = 0.3,
) -> list[dict]:
    ranked = []
    for idx, person in enumerate(persons):
        confidence = float(person.get("confidence", 0.0))
        if confidence < min_confidence:
            continue
        bbox = person.get("bbox") or []
        if len(bbox) != 4:
            continue
        x1, y1, x2, y2 = [float(v) for v in bbox]
        width = max(0.0, x2 - x1)
        height = max(0.0, y2 - y1)
        if width < 18 or height < 42:
            continue
        ranked.append((width * height, idx, confidence, x1, y1, x2, y2))

    ranked.sort(reverse=True)
    regions: list[dict] = []
    for _, person_index, confidence, x1, y1, x2, y2 in ranked[:max_regions]:
        width = x2 - x1
        height = y2 - y1
        templates = [
            (
                "head_focus",
                max(10.0, width * 0.16),
                max(8.0, height * 0.1),
                y1 + height * 0.42,
                max(8.0, height * 0.06),
            ),
            (
                "upper_body",
                max(12.0, width * 0.24),
                max(10.0, height * 0.1),
                y1 + height * 0.62,
                max(10.0, height * 0.08),
            ),
        ]
        for region_type, expand_x, expand_top, bottom_y, expand_bottom in templates:
            rx1 = _clamp(x1 - expand_x, 0.0, float(frame_width))
            ry1 = _clamp(y1 - expand_top, 0.0, float(frame_height))
            rx2 = _clamp(x2 + expand_x, 0.0, float(frame_width))
            ry2 = _clamp(bottom_y + expand_bottom, 0.0, float(frame_height))
            if rx2 - rx1 < 24 or ry2 - ry1 < 24:
                continue
            regions.append(
                {
                    "bbox": [float(rx1), float(ry1), float(rx2), float(ry2)],
                    "person_index": person_index,
                    "person_confidence": confidence,
                    "type": region_type,
                }
            )
    return regions


def project_face_detection(face: dict, roi: dict) -> dict:
    rx1, ry1, _, _ = [float(v) for v in roi["bbox"]]
    bbox = [float(v) for v in face.get("bbox", [])]
    keypoints = [[float(x), float(y)] for x, y in face.get("keypoints", [])]
    return {
        "bbox": [bbox[0] + rx1, bbox[1] + ry1, bbox[2] + rx1, bbox[3] + ry1],
        "keypoints": [[x + rx1, y + ry1] for x, y in keypoints],
        "confidence": float(face.get("confidence", 0.0)),
    }


def _bbox_iou(box_a: Iterable[float], box_b: Iterable[float]) -> float:
    ax1, ay1, ax2, ay2 = [float(v) for v in box_a]
    bx1, by1, bx2, by2 = [float(v) for v in box_b]
    inter_x1 = max(ax1, bx1)
    inter_y1 = max(ay1, by1)
    inter_x2 = min(ax2, bx2)
    inter_y2 = min(ay2, by2)
    inter_w = max(0.0, inter_x2 - inter_x1)
    inter_h = max(0.0, inter_y2 - inter_y1)
    inter = inter_w * inter_h
    area_a = max(0.0, ax2 - ax1) * max(0.0, ay2 - ay1)
    area_b = max(0.0, bx2 - bx1) * max(0.0, by2 - by1)
    union = area_a + area_b - inter
    if union <= 0:
        return 0.0
    return inter / union


def merge_face_detections(
    full_frame_faces: list[dict],
    roi_faces: list[dict],
    *,
    iou_threshold: float = 0.4,
) -> list[dict]:
    merged = sorted(
        [*full_frame_faces, *roi_faces],
        key=lambda face: float(face.get("confidence", 0.0)),
        reverse=True,
    )
    kept: list[dict] = []
    for face in merged:
        bbox = face.get("bbox") or []
        if len(bbox) != 4:
            continue
        if any(_bbox_iou(bbox, existing["bbox"]) > iou_threshold for existing in kept):
            continue
        kept.append(face)
    return kept


def detect_roi_faces(frame, persons: list[dict], face_detector) -> list[dict]:
    frame_height, frame_width = frame.shape[:2]
    regions = build_face_search_regions(persons, frame_width, frame_height)
    crops = []
    crop_regions = []
    thresholds = []
    for region in regions:
        x1, y1, x2, y2 = [int(round(v)) for v in region["bbox"]]
        crop = frame[y1:y2, x1:x2]
        if crop.size == 0:
            continue
        crops.append(crop)
        crop_regions.append(region)
        thresholds.append(0.18 if region.get("type") == "head_focus" else 0.22)
    if not crops:
        return []

    if hasattr(face_detector, "detect_batch"):
        batch_results = face_detector.detect_batch(crops, conf_thresholds=thresholds)
    else:
        batch_results = [
            face_detector.detect(crop, conf_threshold=threshold)
            for crop, threshold in zip(crops, thresholds)
        ]

    roi_faces: list[dict] = []
    for region, faces in zip(crop_regions, batch_results):
        for face in faces:
            roi_faces.append(project_face_detection(face, region))
    return roi_faces


def detect_faces_with_person_rois(
    frame,
    persons: list[dict],
    face_detector,
    full_frame_faces: list[dict] | None = None,
) -> list[dict]:
    if full_frame_faces is None:
        full_frame_faces = face_detector.detect(frame)
    roi_faces = detect_roi_faces(frame, persons, face_detector)
    return merge_face_detections(full_frame_faces, roi_faces)
