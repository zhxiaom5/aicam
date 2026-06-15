#!/bin/bash
set -e
echo "=== AiCam Setup ==="
command -v go >/dev/null 2>&1 || { echo "Error: Go required"; exit 1; }
command -v node >/dev/null 2>&1 || { echo "Error: Node.js required"; exit 1; }
command -v python3 >/dev/null 2>&1 || { echo "Error: Python 3.11+ required"; exit 1; }
cd web && npm install && cd ..
python3 -m venv pyserver/venv
source pyserver/venv/bin/activate
pip install -q -r pyserver/requirements.txt
deactivate
./scripts/download_models.sh
cd web && npm run build && cd ..
go build -o aicam .
echo "Setup complete: ./aicam"
