#!/bin/sh
set -eu

CONFIG_PATH="${AICAM_CONFIG:-/app/config/config.yaml}"

if [ ! -f "$CONFIG_PATH" ]; then
  mkdir -p "$(dirname "$CONFIG_PATH")"
  cp /app/config.defaults/nas-cuda.yaml "$CONFIG_PATH"
fi

exec "$@"
