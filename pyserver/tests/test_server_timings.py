import unittest
from unittest import mock
from io import BytesIO

import cv2
import numpy as np

from pyserver import server


def jpeg_bytes():
    img = np.zeros((64, 64, 3), dtype=np.uint8)
    ok, encoded = cv2.imencode(".jpg", img)
    if not ok:
        raise RuntimeError("failed to encode jpeg")
    return encoded.tobytes()


class FakeDetector:
    def detect(self, frame):
        return [{"bbox": [1, 2, 30, 40], "confidence": 0.9}]

    def status(self):
        return {"provider": "CoreMLExecutionProvider", "ready": True, "gpu": True}


class FakePoseEstimator(FakeDetector):
    calls = 0

    def estimate(self, frame):
        self.calls += 1
        return [{"keypoints": [[0, 0, 0.9]] * 17, "confidence": 0.8}]


class FakeFaceRecognizer:
    def recognize(self, crop):
        return [0.1] * 512

    def recognize_batch(self, crops):
        return [[0.1] * 512 for _ in crops]

    def status(self):
        return {"provider": "CoreMLExecutionProvider", "ready": True, "gpu": True}


class FakeBodyRecognizer(FakeFaceRecognizer):
    pass


class EmptyDetector(FakeDetector):
    def detect(self, frame):
        return []


class ServerTimingTests(unittest.TestCase):
    def setUp(self):
        server._models_ready = True
        server._startup_error = ""
        self.client = server.app.test_client()

    def test_detect_returns_timings_and_counts(self):
        with mock.patch.object(server, "_get_detector", return_value=FakeDetector()), \
             mock.patch.object(server, "_get_face_detector", return_value=FakeDetector()), \
             mock.patch.object(server, "_get_pose_estimator", return_value=FakePoseEstimator()), \
             mock.patch.object(server, "detect_roi_faces", return_value=[]):
            resp = self.client.post("/detect", data=jpeg_bytes(), content_type="image/jpeg")

        self.assertEqual(resp.status_code, 200)
        payload = resp.get_json()
        self.assertIn("timings", payload)
        self.assertIn("counts", payload)
        self.assertIn("person_ms", payload["timings"])
        self.assertEqual(payload["counts"]["persons"], 1)

    def test_detect_skips_pose_when_no_person(self):
        pose = FakePoseEstimator()
        pose.calls = 0
        with mock.patch.object(server, "_get_detector", return_value=EmptyDetector()), \
             mock.patch.object(server, "_get_face_detector", return_value=FakeDetector()), \
             mock.patch.object(server, "_get_pose_estimator", return_value=pose), \
             mock.patch.object(server, "detect_roi_faces", return_value=[]):
            resp = self.client.post("/detect", data=jpeg_bytes(), content_type="image/jpeg")

        self.assertEqual(resp.status_code, 200)
        payload = resp.get_json()
        self.assertTrue(payload["pose_skipped"])
        self.assertEqual(payload["counts"]["poses"], 0)
        self.assertEqual(pose.calls, 0)

    def test_batch_detect_returns_per_frame_timings(self):
        with mock.patch.object(server, "_get_detector", return_value=FakeDetector()), \
             mock.patch.object(server, "_get_face_detector", return_value=FakeDetector()), \
             mock.patch.object(server, "_get_pose_estimator", return_value=FakePoseEstimator()), \
             mock.patch.object(server, "detect_roi_faces", return_value=[]):
            resp = self.client.post(
                "/batch-detect",
                data={
                    "frames": [
                        (BytesIO(jpeg_bytes()), "10.jpg"),
                        (BytesIO(jpeg_bytes()), "11.jpg"),
                    ],
                },
                content_type="multipart/form-data",
            )

        self.assertEqual(resp.status_code, 200)
        payload = resp.get_json()
        self.assertEqual(len(payload["frames"]), 2)
        self.assertEqual(payload["frames"][0]["frame_id"], 10)
        self.assertIn("timings", payload["frames"][0])
        self.assertEqual(payload["counts"]["persons"], 2)

    def test_detect_frame_keeps_results_with_internal_parallel_stages(self):
        with mock.patch.object(server, "_get_detector", return_value=FakeDetector()), \
             mock.patch.object(server, "_get_face_detector", return_value=FakeDetector()), \
             mock.patch.object(server, "_get_pose_estimator", return_value=FakePoseEstimator()), \
             mock.patch.object(server, "detect_roi_faces", return_value=[]):
            persons, faces, poses, timings, counts, pose_skipped = server._detect_frame(np.zeros((64, 64, 3), dtype=np.uint8))

        self.assertFalse(pose_skipped)
        self.assertEqual(len(persons), 1)
        self.assertEqual(len(faces), 1)
        self.assertEqual(len(poses), 1)
        self.assertEqual(counts, {"persons": 1, "faces": 1, "poses": 1})
        self.assertIn("face_full_ms", timings)
        self.assertIn("face_roi_ms", timings)

    def test_recognize_returns_timings(self):
        with mock.patch.object(server, "_get_face_recognizer", return_value=FakeFaceRecognizer()):
            resp = self.client.post("/recognize", data=jpeg_bytes(), content_type="image/jpeg")

        self.assertEqual(resp.status_code, 200)
        payload = resp.get_json()
        self.assertEqual(len(payload["embedding"]), 512)
        self.assertIn("face_recognize_ms", payload["timings"])

    def test_recognize_body_returns_timings(self):
        with mock.patch.object(server, "_get_body_recognizer", return_value=FakeBodyRecognizer()):
            resp = self.client.post("/recognize-body", data=jpeg_bytes(), content_type="image/jpeg")

        self.assertEqual(resp.status_code, 200)
        payload = resp.get_json()
        self.assertEqual(len(payload["embedding"]), 512)
        self.assertIn("body_recognize_ms", payload["timings"])

    def test_batch_recognize_returns_crop_embeddings(self):
        with mock.patch.object(server, "_get_face_recognizer", return_value=FakeFaceRecognizer()):
            resp = self.client.post(
                "/batch-recognize",
                data={
                    "crops": [
                        (BytesIO(jpeg_bytes()), "1.jpg"),
                        (BytesIO(jpeg_bytes()), "2.jpg"),
                    ],
                },
                content_type="multipart/form-data",
            )

        self.assertEqual(resp.status_code, 200)
        payload = resp.get_json()
        self.assertEqual(len(payload["crops"]), 2)
        self.assertEqual(payload["crops"][0]["crop_id"], 1)
        self.assertEqual(len(payload["crops"][0]["embedding"]), 512)
        self.assertIn("face_recognize_ms", payload["timings"])

    def test_batch_recognize_body_returns_crop_embeddings(self):
        with mock.patch.object(server, "_get_body_recognizer", return_value=FakeBodyRecognizer()):
            resp = self.client.post(
                "/batch-recognize-body",
                data={
                    "crops": [
                        (BytesIO(jpeg_bytes()), "3.jpg"),
                        (BytesIO(jpeg_bytes()), "4.jpg"),
                    ],
                },
                content_type="multipart/form-data",
            )

        self.assertEqual(resp.status_code, 200)
        payload = resp.get_json()
        self.assertEqual(len(payload["crops"]), 2)
        self.assertEqual(payload["crops"][0]["crop_id"], 3)
        self.assertEqual(len(payload["crops"][0]["embedding"]), 512)
        self.assertIn("body_recognize_ms", payload["timings"])


if __name__ == "__main__":
    unittest.main()
