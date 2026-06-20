#!/usr/bin/env bash
set -euo pipefail

IMAGE="${AICAM_CUDA_IMAGE:-aicam:cuda}"
OUTPUT_DIR="${AICAM_IMAGE_OUTPUT_DIR:-dist}"
SAFE_NAME="${IMAGE//[:\/]/-}"
OUTPUT_PATH="${OUTPUT_DIR}/${SAFE_NAME}.tar.gz"
DOCKER_BIN="${DOCKER_BIN:-}"

if [ -z "$DOCKER_BIN" ]; then
  if command -v docker >/dev/null 2>&1; then
    DOCKER_BIN="$(command -v docker)"
  elif [ -x /usr/local/bin/docker ]; then
    DOCKER_BIN="/usr/local/bin/docker"
  else
    printf 'docker executable not found in PATH or /usr/local/bin/docker\n' >&2
    exit 1
  fi
fi

mkdir -p "$OUTPUT_DIR"

if ! "$DOCKER_BIN" image inspect "$IMAGE" >/dev/null 2>&1; then
  printf 'image not found: %s\n' "$IMAGE" >&2
  printf 'Build it first with: docker compose -f docker-compose.nas-cuda.yml build\n' >&2
  exit 1
fi

"$DOCKER_BIN" save "$IMAGE" | gzip -c > "$OUTPUT_PATH"
ls -lh "$OUTPUT_PATH"
printf 'offline install on NAS: docker load -i %s\n' "$OUTPUT_PATH"
