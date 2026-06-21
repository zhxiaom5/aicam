#!/bin/sh
set -eu

CONFIG_PATH="${AICAM_CONFIG:-/app/config/config.yaml}"

if [ ! -f "$CONFIG_PATH" ]; then
  mkdir -p "$(dirname "$CONFIG_PATH")"
  cp /app/config.defaults/nas-cuda.yaml "$CONFIG_PATH"
fi

if [ "${AICAM_INFERENCE_BACKEND:-}" = "cuda" ] && [ "${AICAM_SKIP_CUDA_CHECK:-0}" != "1" ]; then
  python3 /app/scripts/check_cuda_runtime.py
fi

exec "$@"
