import unittest

import numpy as np

from pyserver.models.face_detector import FaceDetector
from pyserver.models.face_recall import (
    build_face_search_regions,
    detect_faces_with_person_rois,
    merge_face_detections,
    project_face_detection,
)


class FaceDetectorMappingTests(unittest.TestCase):
    def test_preprocess_uses_insightface_mean_std_normalization(self):
        detector = FaceDetector()
        frame = np.full((320, 640, 3), 127.5, dtype=np.float32)

        blob, meta = detector._preprocess(frame)

        self.assertEqual(blob.shape, (1, 3, 640, 640))
        self.assertAlmostEqual(float(blob[:, :, :320, :640].mean()), 0.0, places=4)
        self.assertEqual(meta["resized_width"], 640)
        self.assertEqual(meta["resized_height"], 320)

    def test_postprocess_scales_scrfd_distances_by_stride(self):
        detector = FaceDetector(conf_threshold=0.5)
        meta = {
            "scale": 1.0,
            "orig_width": 640,
            "orig_height": 640,
            "input_width": 640,
            "input_height": 640,
            "resized_width": 640,
            "resized_height": 640,
        }
        outputs = [
            np.zeros((1, 80 * 80), dtype=np.float32),
            np.zeros((1, 40 * 40), dtype=np.float32),
            np.zeros((1, 20 * 20), dtype=np.float32),
            np.zeros((1, 80 * 80, 4), dtype=np.float32),
            np.zeros((1, 40 * 40, 4), dtype=np.float32),
            np.zeros((1, 20 * 20, 4), dtype=np.float32),
            np.zeros((1, 80 * 80, 10), dtype=np.float32),
            np.zeros((1, 40 * 40, 10), dtype=np.float32),
            np.zeros((1, 20 * 20, 10), dtype=np.float32),
        ]
        outputs[0][0, 0] = 0.99
        outputs[3][0, 0] = [1.0, 2.0, 3.0, 4.0]
        outputs[6][0, 0] = [1.0, 1.0, 2.0, 1.0, 1.5, 2.0, 1.0, 3.0, 2.0, 3.0]

        detections = detector._postprocess(outputs, meta, conf_threshold=0.5)

        self.assertEqual(len(detections), 1)
        self.assertEqual(detections[0]["bbox"], [0.0, 0.0, 24.0, 32.0])
        self.assertEqual(detections[0]["keypoints"][0], [8.0, 8.0])

    def test_postprocess_accepts_coreml_scrfd_outputs_without_batch_dimension(self):
        detector = FaceDetector(conf_threshold=0.5)
        meta = {
            "scale": 1.0,
            "orig_width": 640,
            "orig_height": 640,
            "input_width": 640,
            "input_height": 640,
            "resized_width": 640,
            "resized_height": 640,
        }
        outputs = [
            np.zeros((80 * 80 * 2, 1), dtype=np.float32),
            np.zeros((40 * 40 * 2, 1), dtype=np.float32),
            np.zeros((20 * 20 * 2, 1), dtype=np.float32),
            np.zeros((80 * 80 * 2, 4), dtype=np.float32),
            np.zeros((40 * 40 * 2, 4), dtype=np.float32),
            np.zeros((20 * 20 * 2, 4), dtype=np.float32),
            np.zeros((80 * 80 * 2, 10), dtype=np.float32),
            np.zeros((40 * 40 * 2, 10), dtype=np.float32),
            np.zeros((20 * 20 * 2, 10), dtype=np.float32),
        ]
        outputs[0][1, 0] = 0.99
        outputs[3][1] = [1.0, 1.0, 2.0, 2.0]
        outputs[6][1] = [1.0, 1.0, 2.0, 1.0, 1.5, 2.0, 1.0, 3.0, 2.0, 3.0]

        detections = detector._postprocess(outputs, meta, conf_threshold=0.5)

        self.assertEqual(len(detections), 1)
        self.assertEqual(detections[0]["bbox"], [0.0, 0.0, 16.0, 16.0])
        self.assertEqual(detections[0]["keypoints"][0], [8.0, 8.0])

    def test_map_detection_to_original_scales_bbox_and_keypoints(self):
        detector = FaceDetector()
        meta = {
            "scale": 0.5,
            "orig_width": 1280,
            "orig_height": 720,
            "input_width": 640,
            "input_height": 640,
            "resized_width": 640,
            "resized_height": 360,
        }
        detection = {
            "bbox": [100.0, 120.0, 140.0, 180.0],
            "keypoints": [[110.0, 130.0], [130.0, 130.0], [120.0, 145.0], [112.0, 165.0], [128.0, 165.0]],
            "confidence": 0.93,
        }

        mapped = detector._map_detection_to_original(detection, meta)

        self.assertEqual(mapped["bbox"], [200.0, 240.0, 280.0, 360.0])
        self.assertEqual(
            mapped["keypoints"],
            [[220.0, 260.0], [260.0, 260.0], [240.0, 290.0], [224.0, 330.0], [256.0, 330.0]],
        )
        self.assertEqual(mapped["confidence"], 0.93)


class FaceRecallTests(unittest.TestCase):
    def test_build_face_search_regions_focuses_upper_body(self):
        persons = [{"bbox": [100.0, 80.0, 220.0, 420.0], "confidence": 0.88}]

        regions = build_face_search_regions(persons, frame_width=1280, frame_height=720)

        self.assertGreaterEqual(len(regions), 2)
        region_types = {region["type"] for region in regions}
        self.assertIn("head_focus", region_types)
        self.assertIn("upper_body", region_types)
        for region in regions:
            x1, y1, x2, y2 = region["bbox"]
            self.assertLessEqual(y1, 80.0)
            self.assertLess(y2, 420.0)
            self.assertGreaterEqual(x1, 0.0)
            self.assertLessEqual(x2, 1280.0)
            self.assertGreater(y2 - y1, 48.0)

    def test_build_face_search_regions_keeps_tiny_distant_person(self):
        persons = [{"bbox": [600.0, 120.0, 636.0, 220.0], "confidence": 0.74}]

        regions = build_face_search_regions(persons, frame_width=1280, frame_height=720)

        self.assertGreaterEqual(len(regions), 1)
        self.assertTrue(all(region["bbox"][2] > region["bbox"][0] for region in regions))

    def test_project_face_detection_maps_roi_face_back_to_frame(self):
        roi = {"bbox": [300.0, 120.0, 460.0, 300.0]}
        local_face = {
            "bbox": [20.0, 30.0, 60.0, 90.0],
            "keypoints": [[25.0, 35.0], [55.0, 35.0], [40.0, 55.0], [28.0, 80.0], [52.0, 80.0]],
            "confidence": 0.81,
        }

        projected = project_face_detection(local_face, roi)

        self.assertEqual(projected["bbox"], [320.0, 150.0, 360.0, 210.0])
        self.assertEqual(
            projected["keypoints"],
            [[325.0, 155.0], [355.0, 155.0], [340.0, 175.0], [328.0, 200.0], [352.0, 200.0]],
        )
        self.assertEqual(projected["confidence"], 0.81)

    def test_merge_face_detections_deduplicates_overlapping_faces(self):
        full_frame = [
            {"bbox": [320.0, 150.0, 360.0, 210.0], "keypoints": [], "confidence": 0.78},
        ]
        roi_faces = [
            {"bbox": [322.0, 152.0, 358.0, 208.0], "keypoints": [], "confidence": 0.91},
        ]

        merged = merge_face_detections(full_frame, roi_faces, iou_threshold=0.4)

        self.assertEqual(len(merged), 1)
        self.assertEqual(merged[0]["confidence"], 0.91)
        self.assertEqual(merged[0]["bbox"], [322.0, 152.0, 358.0, 208.0])

    def test_roi_face_recall_uses_batch_detector_with_per_roi_thresholds(self):
        class BatchFaceDetector:
            def __init__(self):
                self.full_frame_calls = 0
                self.batch_calls = []

            def detect(self, frame, conf_threshold=None):
                self.full_frame_calls += 1
                return []

            def detect_batch(self, frames, conf_thresholds=None):
                self.batch_calls.append((len(frames), list(conf_thresholds or [])))
                results = []
                for _ in frames:
                    results.append([{
                        "bbox": [4.0, 5.0, 18.0, 22.0],
                        "keypoints": [[6.0, 8.0]],
                        "confidence": 0.73,
                    }])
                return results

        frame = np.zeros((240, 320, 3), dtype=np.uint8)
        persons = [{"bbox": [100.0, 40.0, 160.0, 210.0], "confidence": 0.91}]
        detector = BatchFaceDetector()

        faces = detect_faces_with_person_rois(frame, persons, detector)

        self.assertEqual(detector.full_frame_calls, 1)
        self.assertEqual(len(detector.batch_calls), 1)
        batch_size, thresholds = detector.batch_calls[0]
        self.assertEqual(batch_size, 2)
        self.assertEqual(thresholds, [0.18, 0.22])
        self.assertGreaterEqual(len(faces), 1)
        self.assertGreater(faces[0]["bbox"][0], 90.0)
        self.assertGreater(faces[0]["bbox"][1], 20.0)


if __name__ == "__main__":
    unittest.main()
