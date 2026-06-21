# AiCam

群晖 SurveillanceStation GPU 智能分析插件。独立 AI 服务，对监控录像进行离线分析：人脸/人形识别与检索、每日视频摘要、儿童危险动作识别。

## 当前状态

**v0.1 本机真实链路验证阶段** — Go 单体服务已嵌入 React 前端，页面使用真实后端 API；Mac Apple Silicon + Python sidecar + CoreML 推理链路已跑通单录像真实识别。

当前重点能力：

- 多录像目录配置、扫描识别摄像头、历史补扫和目录监听入口
- 人脸/人形检测、身份候选管理、录像检索双模式
- 人脸识别高级设置：检测置信度、生成身份最少样本数、聚类相似度差异阈值
- appearance 聚合：连续出现默认按一次出现统计，保留开始/结束/持续时间
- 仪表盘 CPU 实时采样、GPU 指标真实探测或明确不可用提示、真实事件页与已查看状态持久化

详见 [TODO.md](TODO.md) 完整进度清单。

## 文档导航

| 文档 | 用途 |
|------|------|
| [AGENTS.md](AGENTS.md) | 项目协作宪法，定义规则、边界、流程和质量标准 |
| [docs/prd.md](docs/prd.md) | 产品需求文档，`FEAT-*` 编号 |
| [docs/technical-design.md](docs/technical-design.md) | 技术方案文档，架构、数据模型、API、流水线、部署 |
| [docs/test-cases.md](docs/test-cases.md) | 测试用例文档，`TC-*` 编号，与 `FEAT-*` 双向追踪 |
| [TODO.md](TODO.md) | 实现进度清单 |

## 快速开始

```bash
# 构建并启动单体服务
go build -o aicam .
./aicam
```

服务默认监听 `127.0.0.1:8080`，React 构建产物通过 Go `embed` 嵌入二进制。前端开发模式仍可使用 `cd web && npm run dev`。

## DSM 7.2.1 + NVIDIA Docker

目标 NAS 环境：DSM 7.2.1、Docker/Container Manager、`nvidia-container-runtime`、GTX 1660 SUPER。CUDA 版本使用专用文件：

```bash
# 构建 CUDA 镜像
./scripts/prepare_docker_models.sh
docker compose -f docker-compose.nas-cuda.yml build

# 验证容器内 CUDA / ONNX Runtime
docker compose -f docker-compose.nas-cuda.yml run --rm aicam python3 scripts/check_cuda_runtime.py

# 启动服务（可信局域网内默认无内置密码鉴权）
docker compose -f docker-compose.nas-cuda.yml up -d

# 导出离线部署包
./scripts/export_cuda_image.sh
```

CUDA 镜像默认把标准 ONNX 模型、Python 依赖、ffmpeg、CUDA/cuDNN runtime、前端和 Go 服务打包进镜像，运行时设置 `AICAM_OFFLINE=1`，不需要容器访问公网，也不需要宿主机安装 Python、ffmpeg 或模型文件。`scripts/prepare_docker_models.sh` 会从本机模型缓存准备 Docker build context；模型文件不提交到 Git。离线 NAS 上只需要先 `docker load -i aicam-cuda.tar.gz`，再执行下面的启动命令。

如果不用 compose，也可以一行启动已经构建好的镜像：

```bash
docker run -d --name aicam --restart unless-stopped --runtime nvidia -p 9087:8080 -e AICAM_INFERENCE_BACKEND=cuda -e AICAM_CUDA_DEVICE_ID=0 -e AICAM_CONFIG=/app/config/config.yaml -e AICAM_MODEL_DIR=/app/models -e AICAM_OFFLINE=1 -e NVIDIA_VISIBLE_DEVICES=0 -e NVIDIA_DRIVER_CAPABILITIES=compute,utility,video -v /volume1/docker/aicam/config:/app/config -v /volume1/docker/aicam/data:/app/data -v /volume1/disk_for_cam/@TimeLapse:/videos:ro aicam:cuda
```

默认挂载：

```text
/volume1/docker/aicam/config -> /app/config
/volume1/docker/aicam/data   -> /app/data
/volume1/disk_for_cam/@TimeLapse -> /videos:ro
```

首次启动时如果 `/volume1/docker/aicam/config/config.yaml` 不存在，容器会自动生成 NAS CUDA 默认配置：Web 监听 `0.0.0.0:8080`，录像目录为 `/videos`，推理后端为 CUDA。当前部署默认面向可信局域网，Web/API 不启用密码鉴权。

CUDA 镜像入口会在启动前运行 `scripts/check_cuda_runtime.py`。如果 ONNX Runtime CUDA provider 不可用，容器会 fail-fast，避免 Web 页面显示“已启动”但实际只能产出空检测。

CUDA 部署成功后，`/api/system/inference-status` 应显示 `mode=cuda`、`gpu=true`，模型 provider 首项为 `CUDAExecutionProvider`。

## fnOS TCP 转发代理

`fnos-aicam-proxy/` 是一个独立的 fnOS 原生 TCP 转发小包，用于把 fnOS 插件入口转发到局域网内 AiCam 服务。默认监听 `0.0.0.0:9087`，转发到 `192.168.50.157:9087`。

```bash
cd fnos-aicam-proxy
go test ./...
scripts/build-fnos-fpk.sh
```

产物位于 `fnos-aicam-proxy/dist/`：

```text
fnos-aicam-proxy-v<version>-x86_64.fpk
fnos-aicam-proxy-x86_64.fpk
```

该代理只做原始 TCP 字节转发，不做 HTTP 反向代理、TLS、鉴权或协议解析；仅面向可信局域网使用。

## 技术栈

- 后端：Go（`net/http` + chi router）
- 前端：React + Vite，构建产物嵌入 Go binary
- 推理：Python sidecar + onnxruntime-silicon/CoreML 或 onnxruntime-gpu/CUDA + ONNX 模型
- 数据库：SQLite（WAL 模式，`modernc.org/sqlite`）
- 视频解码：ffmpeg + VideoToolbox

## 协作规则

- 功能开发前必须先确认 `FEAT-*` → `TC-*` 追踪关系
- 禁止在测试 case 设计完成前进入实现
- 所有 shell 命令默认使用 `rtk` 前缀（参见 `/Users/ted/.codex/RTK.md`）
- 完整规则见 [AGENTS.md](AGENTS.md)
