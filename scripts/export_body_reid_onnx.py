#!/usr/bin/env python3
import importlib.util
import shutil
import subprocess
import sys
import urllib.request
from pathlib import Path


CACHE_DIR = Path.home() / ".cache" / "aicam" / "models"
CACHE_DIR.mkdir(parents=True, exist_ok=True)

TARGET_ONNX = CACHE_DIR / "osnet_x0_25_msmt17.onnx"
SOURCE_FILE = CACHE_DIR / "osnet_source.py"
WEIGHTS_FILE = CACHE_DIR / "osnet_x0_25_imagenet.pth"

OSNET_SOURCE_URL = "https://raw.githubusercontent.com/KaiyangZhou/deep-person-reid/master/torchreid/models/osnet.py"
OSNET_WEIGHTS_URL = "https://drive.google.com/uc?id=1rb8UN5ZzPKRc_xvtHlyDh-cSz88YX9hs"


def ensure_module(name: str, install: str):
    try:
        __import__(name)
    except Exception:
        subprocess.check_call([sys.executable, "-m", "pip", "install", install])


def ensure_source():
    if SOURCE_FILE.exists():
        return
    print(f"downloading OSNet source from {OSNET_SOURCE_URL}")
    urllib.request.urlretrieve(OSNET_SOURCE_URL, str(SOURCE_FILE))


def ensure_weights():
    if WEIGHTS_FILE.exists():
        return
    ensure_module("gdown", "gdown")
    import gdown

    print(f"downloading OSNet weights to {WEIGHTS_FILE}")
    gdown.download(OSNET_WEIGHTS_URL, str(WEIGHTS_FILE), quiet=False)


def load_osnet_module():
    spec = importlib.util.spec_from_file_location("aicam_osnet_source", SOURCE_FILE)
    if spec is None or spec.loader is None:
        raise RuntimeError(f"unable to load {SOURCE_FILE}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def main():
    if TARGET_ONNX.exists():
        print(f"{TARGET_ONNX.name} already cached: {TARGET_ONNX}")
        return

    ensure_source()
    ensure_weights()

    import torch

    osnet = load_osnet_module()
    model = osnet.osnet_x0_25(num_classes=1000, pretrained=False)
    state_dict = torch.load(str(WEIGHTS_FILE), map_location="cpu")
    model.load_state_dict(state_dict, strict=False)
    model.eval()

    dummy = torch.randn(1, 3, 256, 128)
    temp_onnx = TARGET_ONNX.with_suffix(".tmp.onnx")
    torch.onnx.export(
        model,
        dummy,
        str(temp_onnx),
        export_params=True,
        opset_version=17,
        do_constant_folding=True,
        input_names=["images"],
        output_names=["output"],
        dynamic_axes={"images": {0: "batch"}, "output": {0: "batch"}},
    )
    shutil.move(str(temp_onnx), str(TARGET_ONNX))
    print(f"saved {TARGET_ONNX}")


if __name__ == "__main__":
    main()
