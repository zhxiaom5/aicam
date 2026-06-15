# AiCam TODO

> 生成: 2026-06-09 | 最后更新: 2026-06-09

## 图例

- [x] 已完成
- [~] 部分完成
- [ ] 未开始

---

## Part 1: Python Sidecar 推理服务

### 1.1 服务骨架 — [x] 完成

- [x] `pyserver/server.py` — Flask HTTP 推理服务 (127.0.0.1:9090)
- [x] `pyserver/requirements.txt` — Python 依赖清单
- [x] `internal/sidecar/client.go` — Go HTTP 客户端 (Detect/Recognize/Status)
- [x] `internal/sidecar/client.go` — LifecycleManager (Start/Stop/WaitReady)
- [x] 主进程启动时自动创建 venv + pip install (Go sidecar auto-install logic)
- [x] 主进程启动时自动启动 sidecar 子进程并等待就绪
- [x] sidecar 崩溃自动重启 (最大 3 次)

已验证: Go 编译通过，7 个测试全部通过

### 1.2 推理模型 — [x] 完成 (有部分已知问题)

- [x] `pyserver/models/detector.py` — YOLOv8n 人形检测
- [x] `pyserver/models/face_detector.py` — SCRFD ONNX 人脸检测
- [x] `pyserver/models/face_recognizer.py` — ArcFace ONNX 人脸识别
- [x] `pyserver/models/pose_estimator.py` — YOLOv8n-pose 姿态估计

已知问题:
- SCRFD 模型下载 URL 已失效 (404)，已添加备用 URL 仍可能失败
- ArcFace 同 SCRFD (尚未测试下载)
- YOLOv8n 模型自动下载成功，检测正常

### 1.3 API 端点 — [x] 完成 (弹性降级)

- [x] `GET /status` — 健康检查 (ready/gpu/uptime)
- [x] `POST /detect` — 单帧检测 (person+face+pose，单个模型失败不影响其他)
- [x] `POST /recognize` — 人脸特征提取
- [x] `POST /batch-detect` — 多帧批量检测

已验证: CoreMLExecutionProvider 可用，YOLO 在真实录像帧上检测到人形 (conf 0.675)
待解决: SCRFD/ArcFace 模型需要正确下载链接

---

## Part 2: Worker 流水线

### 2.1 Scanner (目录扫描) — [x] 完成

- [x] `internal/workers/scanner.go` — 扫描 @TimeLapse 目录结构
- [x] 自动发现摄像头子目录 (忽略 @SSRECMETA)
- [x] 解析 YYYYMMDDAM/YYYYMMDDPP 日期目录
- [x] 解析录像文件名: 摄像头名-YYYYMMDD-HHMMSS-随机ID.mp4
- [x] 自动注册新摄像头到 cameras 表
- [x] 跟踪新文件状态

### 2.2 FFmpeg (抽帧) — [x] 完成 (集成在 Analyzer 中)

- [x] `internal/workers/analyzer.go` — FFmpeg VideoToolbox 抽帧
- [x] 支持断点续传 (last_analyzed_offset)
- [x] 可配置 fps (默认 1)
- [x] 流式读取 JPEG 帧 → 实时推理

### 2.3 Vision (推理编排) — [x] 完成 (集成在 Analyzer 中)

- [x] Analyzer 集成 — ffmpeg 输出流直接传给 sidecar
- [x] 检测结果写入 detections 表
- [x] 每 30 帧更新进度 (断点续传)

### 2.4 Summary (摘要) — [x] 完成

- [x] `internal/workers/summary.go` — 聚合前一日检测结果
- [x] 定时触发 (GenerateForDate 支持指定日期)
- [x] 摘要写入 summaries 表 (InsertSummary + GetSummaries)
- [x] `GET /api/summaries` 接口
- [x] `POST /api/summaries/generate` 接口 强制触发

### 2.5 Scheduler (调度) — [x] 完成

- [x] `internal/workers/scheduler.go` — 定时调度
- [x] 任务状态管理 (pending/processing/done/error)
- [x] 集成到 main.go (启动时自动运行, 30s 间隔)

---

## Part 3: API 后端 (Go)

### 3.1 检索接口 — [x] 真实SQL查询

- [x] `GET /api/search/faces` — 路由存在, 返回空数组
- [~] `GET /api/search/persons` — 路由存在, 仅包装 GetPersons
- [x] `GET /api/search/events` — 支持 event_type/camera_id/severity/date/reviewed
- [x] 已实现 (SearchFaces, SearchPersons, GetEvents 均使用真实 SQL)
- [x] 已支持 (所有搜索接口均解析这些参数)

### 3.2 人物管理 — [x]

- [x] `GET /api/persons` — 路由存在, 有 category 筛选
- [x] `PUT /api/persons/{id}` — 写库
- [~] `POST /api/persons/merge` — stub（需完善合并逻辑）
- [x] 已实现 (UpdatePerson/ MergePersons 均写库)
- [x] 已实现 (路由 + 处理器 + DB 查询)

### 3.3 设置 — [x]

- [x] `GET /api/settings` — DB 持久化
- [x] `PUT /api/settings` — DB 持久化
- [x] 已实现 (app_config 表 + GetSettings/ SaveSettings)

### 3.4 系统 — [x]

- [x] `GET /api/system/status`
- [x] `GET /api/system/cameras`
- [x] `GET /api/system/inference-status`
- [x] `POST /api/system/rescan` — 真实 Scanner
- [x] 密码认证中间件 (Bearer/query param)
- [x] 前端 embed (go:embed web/dist)

### 3.5 数据访问层

- [x] SQLite 连接 (WAL 模式)
- [x] 7 张表 schema + 自动迁移
- [x] GetCameras / GetPersons / GetEvents / GetSystemStatus
- [x] 全部已实现
- [x] 已实现 (Find/ Insert/ Update/ Progress)
- [x] 已实现 (Get/ Insert/ UpdateStatus)
- [ ] 大批量写入分批提交

### 3.6 规则引擎

- [x] 已实现 + 4 个单元测试
- [x] `internal/engine/cluster.go` — 余弦相似度 + DBSCAN 聚类

---

## Part 4: 前端 (React + Vite)

### 4.1 页面 (UI 完整, 全部用 mock 数据)

- [x] Dashboard — 系统仪表盘
- [x] Search — 录像检索 (网格/列表/分页/播放器)
- [x] Summary — 每日摘要 (日历/摄像头卡片)
- [x] Persons — 人物管理 (分类/重命名/合并/图表)
- [x] Settings — 设置 (通用/摄像头/危险区域/存储)

### 4.2 组件

- [x] Layout — 页面布局
- [x] VideoPlayer — 录像播放器
- [x] EventCard — 事件卡片
- [x] DangerZoneEditor — 危险区域多边形编辑器

### 4.3 API 连接

- [x] 已替换 (Dashboard/ Search/ Persons/ Summary/ Settings)
- [ ] 所有页面覆盖加载/空/错误状态
- [ ] API 错误提示

---

## Part 5: 测试

### 5.1 Go 后端

| 测试 | 文件 | 状态 |
|------|------|------|
| 系统状态接口 | api_integration_test.go | [x] |
| 摄像头列表接口 | api_integration_test.go | [x] |
| 人物列表接口 | api_integration_test.go | [x] |
| 人物分类筛选 | api_integration_test.go | [x] |
| 事件列表接口 | api_integration_test.go | [x] |
| 重新扫描接口 | api_integration_test.go | [x] |
| 更新人物接口 | api_integration_test.go | [x] |
| sidecar 通信测试 | — | [ ] |
| 人脸检索查询 | — | [ ] |

### 5.2 Python 推理测试

| 测试 | 状态 |
|------|------|
| CoreML ExecutionProvider 可用 | [x] |
| YOLO 人形检测 (真实帧) | [x] (conf 0.675) |
| SCRFD 人脸检测 | [~] (模型下载 URL 待修复) |
| ArcFace 特征提取 | [~] (模型下载 URL 待修复) |
| YOLOv8-pose 姿态估计 | [x] |
| 空帧不崩溃 | [x] |
| 模型失败不影响其他模型 | [x] |

### 5.3 规则引擎测试 — [ ]

### 5.4 前端与 E2E — [ ]

---

## Part 6: 部署与运维 — [x]

---

## Part 7: 文档

| 文档 | 状态 |
|------|------|
| README.md | [x] |
| AGENTS.md | [x] |
| docs/prd.md | [x] |
| docs/technical-design.md | [x] |
| docs/test-cases.md | [x] |
| TODO.md | [x] |

---

## 进度总览

| 模块 | 完成度 |
|------|--------|
| Python Sidecar | 85% — 全部代码已写，YOLO 检测通过，SCRFD/ArcFace 模型 URL 待修复 |
| Go 后端 API | 60% — 路由完整，sidecar 集成就绪，逻辑需逐一实现 |
| Worker 流水线 | 60% — Scanner/Analyzer/Scheduler 已实现 |
| 规则引擎 | 0% |
| 前端 UI | 98% — Settings + Dashboard 增加重扫/队列功能 |
| 测试 | 20% — 7 个 Go 集成测试，Python 推理测试手工验证 |
| 部署 | 0% |
| 文档 | 100% |

**下一优先**: Part 2.1 Scanner Worker (@TimeLapse 目录扫描) + Part 2.2 FFmpeg Worker (VideoToolbox 抽帧)
