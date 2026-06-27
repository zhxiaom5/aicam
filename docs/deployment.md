# AiCam Deployment

AiCam can run locally, in Docker, or on a NAS with NVIDIA CUDA.

## Local Binary

```bash
go build -o aicam .
AICAM_CONFIG=/path/to/config.yaml ./aicam
```

Open `http://127.0.0.1:8080` unless your config uses a different address.

## Local Docker

```bash
AICAM_VIDEO_ROOT=/path/to/recordings docker compose up -d
```

The default compose file mounts:

```text
./data -> /app/data
./deploy/local-docker/config.yaml -> /app/config.yaml
$AICAM_VIDEO_ROOT -> /videos:ro
```

Use `/videos` as the recording root inside AiCam.

## NAS CUDA Docker

Prerequisites:

- NVIDIA driver available on the host.
- Docker or Container Manager with NVIDIA runtime support.
- A recording root mounted read-only into the container.

Build:

```bash
./scripts/prepare_docker_models.sh
docker compose -f docker-compose.nas-cuda.yml build
```

Run:

```bash
export AICAM_CONFIG_DIR=/path/to/aicam/config
export AICAM_DATA_DIR=/path/to/aicam/data
export AICAM_VIDEO_ROOT=/path/to/surveillance/recordings
export AICAM_PASSWORD='change-me'
docker compose -f docker-compose.nas-cuda.yml up -d
```

The container sees recordings at `/videos`. Configure AiCam to scan `/videos`.

## Offline CUDA Image

Prepare models and export the image:

```bash
./scripts/prepare_docker_models.sh
docker compose -f docker-compose.nas-cuda.yml build
./scripts/export_cuda_image.sh
```

On the target NAS:

```bash
docker load -i dist/aicam-cuda.tar.gz
```

Then run the compose file or an equivalent `docker run` command with config,
data, and video mounts.

## Model Files

Model files are not stored in Git. Required files:

- `yolov8n.onnx`
- `yolov8n-pose.onnx`
- `det_500m.onnx`
- `w600k_mbf.onnx`
- `osnet_x0_25_msmt17.onnx`

Set `AICAM_MODEL_SOURCE` before `scripts/prepare_docker_models.sh` if your model
cache is not in the default location.

## Configuration Files

Runtime configuration is external. Keep private values outside Git:

- Recording root paths.
- Passwords.
- NAS addresses.
- Database paths.
- Model cache paths.

Use example configs as templates and copy them into your deployment directory.

## Health Checks

For CUDA deployments:

```bash
docker exec aicam python3 /app/scripts/check_cuda_runtime.py
```

The web API also exposes inference status:

```bash
curl http://localhost:8080/api/system/inference-status
```

If the GPU provider is unavailable, fix the container runtime or driver mapping
before running detection tasks.
