# AiCam

AiCam is a self-hosted video analytics service for surveillance recordings. It
scans recorded video directories, runs offline AI analysis, and provides a web UI
for face search, body search, danger-event review, daily summaries, and task
management.

AiCam is designed for trusted LAN deployments such as a NAS or a local
workstation. It does not require integration with a camera vendor UI and does not
upload videos to cloud services.

## Features

- Multi-root recording directory management.
- Camera discovery from directory structure.
- Historical backfill and directory watcher based incremental scans.
- Face detection, face identity clustering, labeling, merging, and search.
- Body detection, body identity candidates, labeling, merging, and search.
- Danger-event detection and review.
- Daily summaries by date and camera.
- Search playback with hit ranges and object overlays.
- GPU inference through Apple CoreML or NVIDIA CUDA, depending on deployment.
- SQLite storage with local thumbnails and snapshots.

## Documentation

| Document | Purpose |
| --- | --- |
| [docs/user-guide.md](docs/user-guide.md) | Web UI usage guide |
| [docs/deployment.md](docs/deployment.md) | Local, Docker, NAS CUDA, and offline deployment |
| [docs/prd.md](docs/prd.md) | Product requirements and feature tracking |
| [docs/technical-design.md](docs/technical-design.md) | Architecture, data model, APIs, and pipeline design |
| [docs/test-cases.md](docs/test-cases.md) | Test cases and traceability |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Contribution rules |
| [SECURITY.md](SECURITY.md) | Security guidance |

## Quick Start

Build and run the all-in-one Go service:

```bash
go build -o aicam .
./aicam
```

By default the service listens on `127.0.0.1:8080`. Open the web UI and configure
one or more recording roots in **System Settings**.

For Docker:

```bash
AICAM_VIDEO_ROOT=/path/to/recordings docker compose up -d
```

For NAS CUDA deployment, see [docs/deployment.md](docs/deployment.md).

## Recording Directory Layout

AiCam expects a recording root with camera folders and date folders:

```text
recording-root/
  Camera-A/
    20260623AM/
      Camera-A-20260623-090000-000001.mp4
    20260623PM/
      Camera-A-20260623-180000-000002.mp4
  Camera-B/
    20260623AM/
      Camera-B-20260623-091000-000003.mp4
```

The root path is deployment-specific and should be provided through the web UI,
`config.yaml`, Docker volumes, or environment variables. Do not hard-code private
paths in source code.

## Configuration

AiCam reads `config.yaml` by default. Override it with:

```bash
AICAM_CONFIG=/path/to/config.yaml ./aicam
```

Common environment variables:

| Variable | Meaning |
| --- | --- |
| `AICAM_CONFIG` | Path to the runtime config file |
| `AICAM_PASSWORD` | Optional web password |
| `AICAM_MODEL_DIR` | Directory containing ONNX models |
| `AICAM_INFERENCE_BACKEND` | `auto`, `coreml`, or `cuda` |
| `AICAM_CUDA_DEVICE_ID` | CUDA device id for NVIDIA deployments |
| `AICAM_VIDEO_ROOT` | Docker host recording root for examples |

Model files are not committed to Git. Use the scripts in `scripts/` to prepare or
download model files before Docker builds.

## Development

Useful checks:

```bash
go test ./...
npm --prefix web run lint
npm --prefix web run test
npm --prefix web run build
```

Python sidecar tests, when the local virtual environment exists:

```bash
pyserver/venv/bin/python -m pytest pyserver/tests
```

## FAQ

**Why does the management page show fewer faces/bodies than search?**
Search can show raw detections or clustered appearances. Management pages default
to clustered identities. Switch between **clustered** and **raw** views to debug
unclustered samples.

**Why are scan results empty?**
Check that the configured root exists inside the container, camera folders match
the expected layout, and file extensions are included in the config.

**Why is CUDA unavailable?**
Check NVIDIA driver/runtime availability, container GPU access, and
`/api/system/inference-status`. The CUDA image runs a startup self-check so
provider errors fail fast.

**Why can thumbnails exist but video playback fail?**
The browser needs a playable container/codec and a readable video stream. Some
camera files may need remuxing or transcoding before browser playback.

## License

MIT
