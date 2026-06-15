#!/bin/bash
set -e
echo "Building AiCam..."
cd web && npm install --silent && npm run build && cd ..
go build -ldflags="-s -w" -o aicam .
echo "Build complete: ./aicam ($(ls -lh aicam | awk '{print $5}'))"
