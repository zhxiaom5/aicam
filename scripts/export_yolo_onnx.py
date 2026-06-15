#!/usr/bin/env python3
import shutil
from pathlib import Path

from ultralytics import YOLO


CACHE_DIR = Path.home() / ".cache" / "aicam" / "models"
CACHE_DIR.mkdir(parents=True, exist_ok=True)


def ensure_export(pt_name: str, onnx_name: str):
    output_path = CACHE_DIR / onnx_name
    if output_path.exists():
        print(f"{onnx_name} already cached: {output_path}")
        return

    print(f"exporting {pt_name} -> {onnx_name}")
    model = YOLO(pt_name)
    exported = Path(model.export(format="onnx", imgsz=640, simplify=True, opset=17))
    shutil.move(str(exported), str(output_path))
    print(f"saved {output_path}")


def main():
    ensure_export("yolov8n.pt", "yolov8n.onnx")
    ensure_export("yolov8n-pose.pt", "yolov8n-pose.onnx")


if __name__ == "__main__":
    main()
