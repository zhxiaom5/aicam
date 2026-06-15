from pathlib import Path


CACHE_DIR = Path.home() / ".cache" / "aicam" / "models"


def ensure_cache_dir() -> Path:
    CACHE_DIR.mkdir(parents=True, exist_ok=True)
    return CACHE_DIR


def resolve_model_path(model_name: str) -> Path:
    candidates = [
        ensure_cache_dir() / model_name,
        Path.cwd() / model_name,
        Path(__file__).resolve().parents[2] / model_name,
    ]
    for candidate in candidates:
        if candidate.exists():
            return candidate
    return ensure_cache_dir() / model_name


def is_coreml_primary_provider(providers: list[str]) -> bool:
    return bool(providers) and providers[0] == "CoreMLExecutionProvider"


def build_model_status(providers: list[str], expected_device: str, error: str) -> dict:
    ready = expected_device == "coreml" and is_coreml_primary_provider(providers)
    return {
        "ready": ready,
        "gpu": ready,
        "mode": "coreml" if ready else "unavailable",
        "device": providers[0] if providers else expected_device,
        "provider": ",".join(providers) if providers else expected_device,
        "error": "" if ready else error,
    }
