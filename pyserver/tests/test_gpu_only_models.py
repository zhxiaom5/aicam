import unittest

from pyserver.models.detector import PersonDetector
from pyserver.models.body_recognizer import BodyRecognizer
from pyserver.models.face_detector import FaceDetector
from pyserver.models.face_recognizer import FaceRecognizer
from pyserver.models.pose_estimator import PoseEstimator
from pyserver.models.runtime import build_model_status, is_coreml_primary_provider


class RuntimePolicyTests(unittest.TestCase):
    def test_coreml_with_aux_cpu_nodes_is_accepted(self):
        self.assertTrue(is_coreml_primary_provider(["CoreMLExecutionProvider", "CPUExecutionProvider"]))

    def test_cpu_only_is_rejected(self):
        self.assertFalse(is_coreml_primary_provider(["CPUExecutionProvider"]))

    def test_build_model_status_reports_coreml_ready(self):
        status = build_model_status(
            providers=["CoreMLExecutionProvider", "CPUExecutionProvider"],
            expected_device="coreml",
            error="",
        )
        self.assertTrue(status["ready"])
        self.assertTrue(status["gpu"])
        self.assertEqual(status["mode"], "coreml")

    def test_build_model_status_rejects_cpu_session(self):
        status = build_model_status(
            providers=["CPUExecutionProvider"],
            expected_device="coreml",
            error="fell back",
        )
        self.assertFalse(status["ready"])
        self.assertFalse(status["gpu"])
        self.assertEqual(status["mode"], "unavailable")
        self.assertEqual(status["error"], "fell back")


class DetectorDefaultsTests(unittest.TestCase):
    def test_person_detector_uses_onnx_model(self):
        detector = PersonDetector()
        self.assertTrue(detector.MODEL_NAME.endswith(".onnx"))

    def test_pose_estimator_uses_onnx_model(self):
        estimator = PoseEstimator()
        self.assertTrue(estimator.MODEL_NAME.endswith(".onnx"))

    def test_face_detector_status_accepts_coreml_plus_cpu(self):
        detector = FaceDetector()
        detector._session = object()
        detector._providers = ["CoreMLExecutionProvider", "CPUExecutionProvider"]
        status = detector.status()
        self.assertTrue(status["ready"])
        self.assertTrue(status["gpu"])
        self.assertEqual(status["mode"], "coreml")

    def test_face_recognizer_status_accepts_coreml_plus_cpu(self):
        recognizer = FaceRecognizer()
        recognizer._session = object()
        recognizer._providers = ["CoreMLExecutionProvider", "CPUExecutionProvider"]
        status = recognizer.status()
        self.assertTrue(status["ready"])
        self.assertTrue(status["gpu"])
        self.assertEqual(status["mode"], "coreml")

    def test_body_recognizer_status_accepts_coreml_plus_cpu(self):
        recognizer = BodyRecognizer()
        recognizer._session = object()
        recognizer._providers = ["CoreMLExecutionProvider", "CPUExecutionProvider"]
        status = recognizer.status()
        self.assertTrue(status["ready"])
        self.assertTrue(status["gpu"])
        self.assertEqual(status["mode"], "coreml")


if __name__ == "__main__":
    unittest.main()
