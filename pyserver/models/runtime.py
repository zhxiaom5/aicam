import os
import platform
import shutil
import subprocess
from pathlib import Path


CACHE_DIR = Path.home() / ".cache" / "aicam" / "models"


def ensure_cache_dir() -> Path:
    CACHE_DIR.mkdir(parents=True, exist_ok=True)
    return CACHE_DIR


def resolve_model_path(model_name: str) -> Path:
    model_dir = os.environ.get("AICAM_MODEL_DIR", "").strip()
    candidates = [
        Path(model_dir) / model_name if model_dir else None,
        Path("/app/models") / model_name,
        ensure_cache_dir() / model_name,
        Path.cwd() / model_name,
        Path(__file__).resolve().parents[2] / model_name,
    ]
    for candidate in candidates:
        if candidate is not None and candidate.exists():
            return candidate
    return ensure_cache_dir() / model_name


def normalize_backend(mode: str | None = None) -> str:
    selected = (mode or os.environ.get("AICAM_INFERENCE_BACKEND") or "auto").strip().lower()
    if selected == "mac_coreml":
        selected = "coreml"
    if selected == "nvidia_cuda":
        selected = "cuda"
    if selected == "auto":
        if platform.system() == "Darwin":
            return "coreml"
        if shutil.which("nvidia-smi"):
            return "cuda"
        return "unavailable"
    if selected in {"coreml", "cuda"}:
        return selected
    return "unavailable"


def selected_cuda_device_id() -> str:
    explicit = os.environ.get("AICAM_CUDA_DEVICE_ID", "").strip()
    if explicit != "":
        return explicit
    return recommended_cuda_device_id()


def recommended_cuda_device_id() -> str:
    if not shutil.which("nvidia-smi"):
        return ""
    try:
        output = subprocess.check_output(
            [
                "nvidia-smi",
                "--query-gpu=index,memory.total,memory.free",
                "--format=csv,noheader,nounits",
            ],
            text=True,
            timeout=3,
        )
    except Exception:
        return ""
    best_id = ""
    best_free = -1
    best_total = -1
    for line in output.splitlines():
        parts = [part.strip() for part in line.split(",")]
        if len(parts) < 3:
            continue
        try:
            idx = parts[0]
            total = int(float(parts[1]))
            free = int(float(parts[2]))
        except ValueError:
            continue
        if free > best_free or (free == best_free and total > best_total):
            best_id = idx
            best_free = free
            best_total = total
    return best_id


def selected_backend() -> str:
    return normalize_backend()


def selected_device_name() -> str:
    backend = selected_backend()
    if backend == "coreml":
        return "Apple Silicon GPU/CoreML"
    if backend == "cuda":
        device_id = selected_cuda_device_id() or "0"
        if shutil.which("nvidia-smi"):
            try:
                output = subprocess.check_output(
                    [
                        "nvidia-smi",
                        "--query-gpu=index,name",
                        "--format=csv,noheader,nounits",
                    ],
                    text=True,
                    timeout=3,
                )
                for line in output.splitlines():
                    parts = [part.strip() for part in line.split(",")]
                    if len(parts) >= 2 and parts[0] == device_id:
                        return parts[1]
            except Exception:
                pass
        return f"CUDA device {device_id}"
    return "unavailable"


def provider_options() -> list[tuple[str, dict]]:
    backend = selected_backend()
    if backend == "coreml":
        return [("CoreMLExecutionProvider", {})]
    if backend == "cuda":
        device_id = selected_cuda_device_id()
        options = {}
        if device_id != "":
            options["device_id"] = int(device_id)
        return [("CUDAExecutionProvider", options)]
    return []


def provider_names() -> list[str]:
    return [provider for provider, _ in provider_options()]


def expected_provider_name(backend: str | None = None) -> str:
    normalized = normalize_backend(backend)
    if normalized == "coreml":
        return "CoreMLExecutionProvider"
    if normalized == "cuda":
        return "CUDAExecutionProvider"
    return ""


def is_gpu_primary_provider(providers: list[str], backend: str | None = None) -> bool:
    expected = expected_provider_name(backend)
    return bool(expected) and bool(providers) and providers[0] == expected


def build_model_status(providers: list[str], expected_backend: str | None = None, error: str = "") -> dict:
    backend = normalize_backend(expected_backend)
    ready = is_gpu_primary_provider(providers, backend)
    device_id = selected_cuda_device_id() if backend == "cuda" else ""
    return {
        "ready": ready,
        "gpu": ready,
        "mode": backend if ready else "unavailable",
        "backend": backend if ready else "unavailable",
        "device_id": device_id,
        "device": selected_device_name() if ready else (providers[0] if providers else backend),
        "provider": ",".join(providers) if providers else backend,
        "error": "" if ready else error,
    }
