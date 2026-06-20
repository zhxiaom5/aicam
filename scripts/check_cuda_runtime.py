#!/usr/bin/env python3
"""Validate that CUDA is usable by ONNX Runtime inside the AiCam container."""

from __future__ import annotations

import json
import subprocess
import sys
import tempfile
from pathlib import Path


def fail(message: str) -> None:
    print(json.dumps({"ok": False, "error": message}, ensure_ascii=False), file=sys.stderr)
    raise SystemExit(1)


def run_nvidia_smi() -> str:
    try:
        return subprocess.check_output(
            [
                "nvidia-smi",
                "--query-gpu=index,name,driver_version,memory.total",
                "--format=csv,noheader,nounits",
            ],
            text=True,
            stderr=subprocess.STDOUT,
            timeout=10,
        ).strip()
    except FileNotFoundError:
        fail("nvidia-smi not found in container")
    except subprocess.CalledProcessError as exc:
        fail(f"nvidia-smi failed: {exc.output.strip()}")
    except subprocess.TimeoutExpired:
        fail("nvidia-smi timed out")


def build_identity_model(path: Path) -> None:
    import onnx
    from onnx import TensorProto, helper

    x = helper.make_tensor_value_info("x", TensorProto.FLOAT, [1, 1])
    y = helper.make_tensor_value_info("y", TensorProto.FLOAT, [1, 1])
    node = helper.make_node("Identity", ["x"], ["y"])
    graph = helper.make_graph([node], "aicam_cuda_smoke", [x], [y])
    model = helper.make_model(graph, opset_imports=[helper.make_opsetid("", 11)])
    model.ir_version = 8
    onnx.save(model, path)


def validate_onnxruntime() -> dict:
    import numpy as np
    import onnxruntime as ort

    providers = ort.get_available_providers()
    if "CUDAExecutionProvider" not in providers:
        fail(f"CUDAExecutionProvider not available, providers={providers}")

    with tempfile.TemporaryDirectory() as tmp:
        model_path = Path(tmp) / "identity.onnx"
        build_identity_model(model_path)
        session = ort.InferenceSession(
            str(model_path),
            providers=[("CUDAExecutionProvider", {"device_id": 0})],
        )
        session_providers = session.get_providers()
        if not session_providers or session_providers[0] != "CUDAExecutionProvider":
            fail(f"session fell back from CUDA, session_providers={session_providers}")
        output = session.run(None, {"x": np.array([[1.0]], dtype=np.float32)})
        if float(output[0][0][0]) != 1.0:
            fail("identity model returned unexpected output")

    return {
        "onnxruntime_version": ort.__version__,
        "available_providers": providers,
        "session_providers": session_providers,
    }


def main() -> None:
    gpu = run_nvidia_smi()
    ort_info = validate_onnxruntime()
    print(
        json.dumps(
            {
                "ok": True,
                "gpu": gpu,
                **ort_info,
            },
            ensure_ascii=False,
            indent=2,
        )
    )


if __name__ == "__main__":
    main()
