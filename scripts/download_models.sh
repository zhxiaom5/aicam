#!/bin/bash
set -e
CACHE_DIR="$HOME/.cache/aicam/models"
mkdir -p "$CACHE_DIR"

echo "=== Downloading Models from InsightFace v0.7 ==="

# buffalo_sc.zip contains: det_500m.onnx + w600k_mbf.onnx
ZIP="$CACHE_DIR/buffalo_sc.zip"
if [ ! -f "$CACHE_DIR/det_500m.onnx" ] || [ ! -f "$CACHE_DIR/w600k_mbf.onnx" ]; then
    echo "Downloading buffalo_sc.zip (14MB)..."
    curl -sL -o "$ZIP" "https://github.com/deepinsight/insightface/releases/download/v0.7/buffalo_sc.zip"
    cd "$CACHE_DIR" && unzip -o "$ZIP" && rm "$ZIP"
    echo "Done: $(ls -lh $CACHE_DIR/det_500m.onnx $CACHE_DIR/w600k_mbf.onnx)"
else
    echo "Models already cached"
fi

echo ""
echo "=== Exporting YOLO ONNX models for Apple Silicon ==="
PYTHON_BIN="${PYTHON_BIN:-pyserver/venv/bin/python3}"
if [ ! -x "$PYTHON_BIN" ]; then
    PYTHON_BIN="$(command -v python3)"
fi
"$PYTHON_BIN" scripts/export_yolo_onnx.py

echo ""
echo "=== Exporting OSNet body ReID ONNX model ==="
"$PYTHON_BIN" scripts/export_body_reid_onnx.py

echo ""
echo "Restart sidecar to load new models."
