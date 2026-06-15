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

## 技术栈

- 后端：Go（`net/http` + chi router）
- 前端：React + Vite，构建产物嵌入 Go binary
- 推理：Python sidecar + onnxruntime-silicon/CoreML + ultralytics/ONNX 模型
- 数据库：SQLite（WAL 模式，`modernc.org/sqlite`）
- 视频解码：ffmpeg + VideoToolbox

## 协作规则

- 功能开发前必须先确认 `FEAT-*` → `TC-*` 追踪关系
- 禁止在测试 case 设计完成前进入实现
- 所有 shell 命令默认使用 `rtk` 前缀（参见 `/Users/ted/.codex/RTK.md`）
- 完整规则见 [AGENTS.md](AGENTS.md)
