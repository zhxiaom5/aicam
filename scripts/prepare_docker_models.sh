#!/usr/bin/env bash
set -euo pipefail

SOURCE_DIR="${AICAM_MODEL_SOURCE:-$HOME/.cache/aicam/models}"
TARGET_DIR="${AICAM_DOCKER_MODEL_DIR:-models}"
REQUIRED_MODELS=(
  yolov8n.onnx
  yolov8n-pose.onnx
  det_500m.onnx
  w600k_mbf.onnx
  osnet_x0_25_msmt17.onnx
)

mkdir -p "$TARGET_DIR"

missing=()
for model in "${REQUIRED_MODELS[@]}"; do
  if [ ! -s "$SOURCE_DIR/$model" ]; then
    missing+=("$model")
    continue
  fi
  cp "$SOURCE_DIR/$model" "$TARGET_DIR/$model"
done

if [ "${#missing[@]}" -gt 0 ]; then
  printf 'missing required model(s) in %s:\n' "$SOURCE_DIR" >&2
  printf '  %s\n' "${missing[@]}" >&2
  printf 'Run the local model preparation/download flow first, or set AICAM_MODEL_SOURCE to a directory containing these files.\n' >&2
  exit 1
fi

printf 'prepared Docker model context in %s:\n' "$TARGET_DIR"
for model in "${REQUIRED_MODELS[@]}"; do
  ls -lh "$TARGET_DIR/$model"
done
