# SurveillanceStation GPU 智能分析插件 — 技术方案文档

> 版本: v1.1 | 日期: 2026-06-09 | 状态: Draft（Mac M5 + Python sidecar 修订版）

## 1. 架构总览

### 1.0.1 fnOS TCP 转发代理

`fnos-aicam-proxy/` 是独立于 AiCam 主服务的最小 TCP 转发组件，用于把 fnOS 插件入口暴露的端口转发到局域网内真实 AiCam 服务。

默认链路：

```text
客户端 -> fnOS:9087 -> fnos-aicam-proxy -> 192.168.50.157:9087
```

代理读取 YAML 配置：

```yaml
listen_host: 0.0.0.0
listen_port: 9087
upstream_host: 192.168.50.157
upstream_port: 9087
```

运行行为：

- 使用 Go 标准库 `net` 监听 TCP
- 每个客户端连接建立一个到上游的 TCP 连接
- 双向 `io.Copy` 转发原始字节流
- 任一方向结束后关闭两端连接
- 上游连接失败时关闭当前客户端连接，监听器继续接受后续连接
- 不做 HTTP 协议处理、TLS 终止、鉴权、缓存、重试队列或内容检查

fnOS 打包：

- 包名 `fnos-aicam-proxy`
- `platform=x86`
- `install_type=root`
- `service_port=9087`
- 生命周期脚本支持 `start`、`stop`、`status`
- 向导配置项覆盖监听端口、上游 IP 和上游端口
- 桌面入口打开 `http://fnOS-host:${wizard_listen_port}/`

### 1.0 Dashboard 加载策略

- 仪表盘首屏采用“壳先出、数据后到”模式：
  - 页面标题、操作按钮、卡片容器、时间线容器、摄像头状态容器、最近事件容器先同步渲染
  - `system status`、`inference status`、`timeline`、`cameras`、`events` 分别异步请求，互不阻塞
  - 每个分区独立维护 `loading / ready / error / empty` 状态
- 禁止使用单个 `Promise.all` 阻塞整个仪表盘内容显示
- 当某个分区尚未返回时：
  - 指标卡片显示加载中的占位值
  - 时间线、摄像头状态、最近事件显示局部“加载中”文案或骨架态
  - 已经返回的分区应立即展示真实数据，不等待其他分区
### 1.1 系统架构图

```
+---------------------------------------------------------------+
|                        Web UI (React)                         |
|                    http://127.0.0.1:8080                      |
+---------------------------+-----------------------------------+
                            | REST API
+---------------------------v-----------------------------------+
|                    API Server (Go net/http + chi)              |
| /search/faces /search/bodies /search/persons /summary /events |
+--+---------+---------+---------+------------------+-----------+
   |         |         |         |                  |
   v         v         v         v                  v
+------+ +-------+ +-------+ +--------+ +---------------------+
|Scan  | |FFmpeg | |Vision | |Summary | | Python Sidecar      |
|Worker| |Worker | |Worker | |Worker  | | (推理服务进程)       |
+--+---+ +---+---+ +---+---+ +----+---+ +----------+----------+
   |         |         |         |                  |
   v         v         v         |      JSON / HTTP / stdio
+--------------------------------v-----------------------+
|               Local Video Storage                       |
|  /Users/ted/mnt/disk_for_cam/@TimeLapse/                |
|    camera_name/ → YYYYMMDDAM/YYYYMMDDPP/ → .mp4        |
+--------------------------------------------------------+
   |
   v
+-------------------------------------------------------------+
|                    Shared Storage                           |
|  +------------------+  +------------------+                 |
|  | SQLite Index DB  |  | Face Embedding DB|                 |
|  +------------------+  +------------------+                 |
|  +------------------+  +------------------+                 |
|  | Task Queue (SQL) |  | Config (YAML)   |                 |
|  +------------------+  +------------------+                 |
+-------------------------------------------------------------+
```

### 1.2 数据目录结构

SurveillanceStation @TimeLapse 目录布局：

```
@TimeLapse/
├── 客厅摄像头/
│   ├── 20251025PM/
│   │   ├── 正常-梅州摄像头1-20251025-231609-1761405369.mp4
│   │   └── ...
│   ├── 20251030PM/
│   ├── 20251101AM/
│   └── @SSRECMETA/            # SS 元数据目录（忽略）
├── 梅州摄像头1/
├── 梅州摄像头2/
├── 山东老家天井2/
├── 正常-客厅双目摄像头/
├── 正常-山东老家天井/
├── 正常-山东老家天井2/
├── 正常-次卧摄像头/
```

录像文件命名格式：

```
{camera_name}-{YYYYMMDD}-{HHMMSS}-{random_id}.mp4
```

### 1.3 技术选型

| 组件 | 技术选择 | 理由 |
|------|----------|------|
| 后端语言 | Go | 单一二进制编译部署，零运行时依赖 |
| Web 框架 | `net/http` + `chi` router | 标准库优先，chi 轻量且与标准库兼容 |
| 前端 | React + Vite | 轻量，组件化，构建产物通过 `embed` 嵌入 Go binary |
| 推理框架 | Python sidecar (Python 3.11 + ultralytics + onnxruntime-silicon) | Mac M5 CoreML/Metal 加速，避免 arm64 CGo 编译复杂度 |
| 人形检测 | YOLOv8-nano (ultralytics) | 轻量快速，CoreML 后端 |
| 人形识别 | OSNet ONNX (onnxruntime-silicon) | 输出 ReID embedding，形成辅助身份候选 |
| 人脸检测 | SCRFD ONNX (onnxruntime-silicon) | 速度快精度高，Apple Silicon 优化 |
| 人脸识别 | ArcFace ONNX (onnxruntime-silicon) | 业界标准人脸特征提取 |
| 姿态估计 | YOLOv8n-pose (ultralytics) | 与检测统一框架 |
| 视频解码 | ffmpeg | macOS 原生支持，通过 Go `os/exec` 调用 |
| 数据库 | SQLite (WAL 模式)，`modernc.org/sqlite` 纯 Go 驱动 | 零 CGo 依赖，v1 够用 |
| 任务调度 | goroutine + channel + SQLite 任务表 | 语言内置并发，无需外部调度器 |
| 配置管理 | YAML 配置文件（`gopkg.in/yaml.v3`） | 简单可读 |
| 构建 | `go build` → 单一二进制 + Python 虚拟环境 | Go 前端 embed，Python 侧独立 venv |

### 1.3.1 真实 E2E 基线

- 真实端到端验证以 `/Users/ted/mnt/disk_for_cam/@TimeLapse/山东老家天井2` 为基线目录
- 首轮补扫描只选择单个日期目录（优先 `20260321AM`），避免 2GB 级录像导致首轮 E2E 超时
- 若该摄像头真实视频未产出人脸、事件或摘要，前端应展示真实空状态，不能以 mock 数据补齐

### 1.4 模块职责

### 1.4.1 本地端口分配策略

- 主仓库运行目录 `/Users/ted/Documents/AiCam` 继续优先使用：
  - Web: `127.0.0.1:8080`
  - Sidecar: `127.0.0.1:9090`
- 当运行目录位于 `~/.codex/worktrees/...` 等 worktree 路径时，启动阶段根据 `cwd` 计算稳定端口偏移量，优先使用：
  - `8080 + offset`
  - `9090 + offset`
- 若带偏移的目标端口仍被占用，则继续顺延寻找可用端口
- Go 主进程必须在启动日志中打印：
  - 当前运行目录
  - 实际 Web 地址
  - 实际 sidecar 地址
- 若当前实例运行于 Git worktree，则主进程还必须：
  - 解析 worktree `.git` 文件中的 `gitdir`
  - 反推出主仓库根目录
  - 以当前 worktree 自己的相对 `data/db/index.db`、`data/thumbnails`、`data/snapshots` 作为运行目录
  - 当本地数据库不存在且主仓库数据库存在时，通过 SQLite 一致性快照复制主库到当前 worktree 本地数据库
- 数据库快照初始化只在 worktree 本地数据库缺失时执行一次；初始化完成后，worktree 与主仓库数据库完全独立，不做双向同步
- 启动日志必须额外打印：
  - 实际数据库路径
  - 实际缩略图目录
  - 实际快照目录
  - 若本次由主仓库快照初始化，则打印来源数据库路径
- Web 监听使用预先占用的 listener 启动，避免“探测可用后马上被其他进程抢占”的竞态

#### Scanner Worker (扫描调度器)

- 扫描 @TimeLapse 录像目录，发现新录像文件
- 解析目录结构提取摄像头名：`@TimeLapse/{camera_name}/{YYYYMMDDAM|YYYYMMDDPP}/*.mp4`
- 从文件名解析时间信息：`{camera_name}-{YYYYMMDD}-{HHMMSS}-{random_id}.mp4`
- 维护录像文件索引表，跟踪分析状态（待分析/分析中/已完成）
- 按摄像头 + 时间顺序生成分析任务，避免重复分析
- 实现为 goroutine，通过 channel 与主流程通信

#### FFmpeg Worker (抽帧服务)

- 接收分析任务（录像文件路径 + 时间段）
- 通过 `os/exec` 调用 ffmpeg 使用 VideoToolbox 硬件加速解码，按配置频率抽帧
- 输出 JPEG 帧写入临时目录，或通过 `io.Pipe` 传递到 Vision Worker
- 支持跳帧：已分析过的时间段自动跳过

#### Vision Worker (推理编排)

- 从 FFmpeg Worker 接收帧序列
- 通过 HTTP 请求或 stdio 调用 Python sidecar 推理服务
- 依次执行：人形检测 → 人形 ReID → 人脸检测 → 人脸识别 → 姿态估计
- 将结果写入索引数据库
- 危险动作规则引擎：基于检测结果 + 区域规则 + 姿态规则判定风险事件
- 控制最大并发推理数（Mac M5 默认 2，可配置）

#### Summary Worker (摘要生成)

- 定时触发（Go 内置 `time.Ticker`，默认每日 8:00）
- 查询索引数据库，聚合前一日数据
- 生成结构化摘要 JSON，存入数据库
- 摘要内容至少包括：`status`、`status_message`、`persons`、`bodies`、`danger_events`、`face_appearance_count`、`body_appearance_count`、`event_count`、`event_type_counts`、`activity_count`、`activity_percent`、`hourly_face_appearances`、`hourly_body_appearances`、`hourly_events`、`hourly_activity`
- 其中 `activity_count` 的产品语义为“活动片段数”，即将同一天同一摄像头的连续活动检测按时间缺口聚合后的录像段数；不再直接显示原始检测帧数
- `event_type_counts` 在前端必须解释为“按事件类型统计当日命中次数”，并渲染为横向分布条或等价图表，同时展示每类事件的次数与占比
- 四组 `hourly_*` 字段必须是长度为 24 的数组，数组下标对应 0-23 点；摘要页顶部四个指标必须以小时柱状图展示，点击柱子跳转到对应的录像检索或事件页面并携带 `camera_id/date_from/date_to/hour`
- `persons` 必须基于 `identity_appearances` 聚合，不得继续把帧级 detections 数误当“出现次数”
- `bodies` 必须基于 `identity_appearances(identity_type='body')` 与 `body_identities` 聚合，至少输出 `label`、`category`、`appearances`、`time_ranges`
- 对于未聚类的人脸和人形，Summary Worker 还必须从 `detections(person_id IS NULL)` 与 `detections(body_identity_id IS NULL)` 中按同视频 + 10 秒缺口规则现场聚合出“未识别人脸 / 未识别人形” appearance，并合并到 `persons` / `bodies` 展示层结果中
- `danger_events` 必须基于 `events` 按 `event_type` 聚合，至少输出 `event_type`、`count`、`time_ranges`
- 若当天该摄像头存在真实录像但没有任何人脸、人形或风险事件，也必须落一条 `status=empty` 的摘要记录，供前端展示“已分析但无命中”的真实状态

#### Python Sidecar (推理服务)

- 独立 Python 3.11 进程，通过 HTTP API 或 stdio JSON 协议与 Go 主进程通信
- 加载 `onnxruntime-silicon` session：
  - `yolov8n.onnx`（人形检测）
  - `yolov8n-pose.onnx`（姿态估计）
  - `osnet_x0_25_msmt17.onnx`（人形 ReID）
  - `det_500m.onnx`（SCRFD 人脸检测）
  - `w600k_mbf.onnx`（ArcFace 人脸识别）
- 所有主推理 session 都必须走 CoreML / Metal；不允许整个模型 session 回退为 CPU
- 允许 ORT 图内少量 shape/control 辅助节点或轻量后处理在 CPU 执行，不视为 CPU fallback
- 自动管理 ONNX 模型的下载、导出和缓存

#### API Server (Go net/http)

- RESTful API，提供检索、摘要、管理接口
- 人脸管理接口：`GET /api/persons`、`PUT /api/persons/{id}`、`POST /api/persons/merge`
- 人形管理接口：`GET /api/bodies`、`PUT /api/bodies/{id}`、`POST /api/bodies/merge`、`POST /api/bodies/{id}/link-face`、`POST /api/bodies/{id}/unlink-face`
- 批量合并接口支持 `target_id` 显式指定保留身份；后端必须校验目标身份属于本次选择且未被合并，并在事务内重挂 detections、identity_appearances，重建相关视频 appearance，刷新主身份 appearance 计数
- 三模式检索接口：`GET /api/search/faces`、`GET /api/search/bodies`、`GET /api/search/events`
- 三个检索接口统一支持 `view=clustered|raw`，默认 `clustered` 保持现有 appearance/event 段结果；`raw` 返回原始 evidence 级结果，用于排查检测样本为何没有进入聚类身份或最终事件
- 当未传具体 `person_id` / `body_id` 过滤时，检索接口除了返回已聚类身份的 `identity_appearances`，还必须把未聚类 detection 现场聚合成“未识别人脸 / 未识别人形” appearance 一并返回
- `GET /api/search/faces?view=raw` 返回 `detections.detection_type='face'` 的帧级样本，包含 `raw_detection_id/video_file_id/camera_id/frame_offset_sec/confidence/thumbnail_url/bbox/clustered_identity_id/clustered_identity_label`
- `GET /api/search/bodies?view=raw` 返回 `detections.detection_type='person'` 的帧级样本，支持按 `body_id/linked_person_id/camera_id/date_from/date_to` 过滤；该视图只用于证据排查，不作为人形身份管理对象
- `GET /api/search/events?view=raw` 返回危险事件的证据帧，优先使用 `events.detection_ids` 反查 detections；旧数据缺少 `detection_ids` 时按 `video_file_id + start/end offset` 兜底查询附近 detection，仍需标记为 raw evidence
- 左侧主导航应包含 `/events` 一级入口，展示名称为“危险事件”
- 前端路由约定：`/search?mode=face&person_id={id}`、`/search?mode=body&body_id={id}` 与 `/search?mode=event&event_id={id}` 可直接打开带预筛选条件的录像检索页面
- 录像检索的 `event` 模式使用 `/api/search/events`，支持 `event_type/severity/reviewed/camera_id/date_from/date_to` 过滤，前端适配为统一结果卡片并使用 `overlayMode=event` 播放真实命中框
- 时间分布图交互约定：人脸/人形管理页的近 7 天趋势图点击某一天的柱状条或日期文本时，应分别跳转到 `/search?mode=face&person_id={id}&date_from=YYYY-MM-DD&date_to=YYYY-MM-DD` 与 `/search?mode=body&body_id={id}&date_from=YYYY-MM-DD&date_to=YYYY-MM-DD`
- 每日摘要统计卡片跳转约定：
  - 人脸出现：`/search?mode=face&camera_id={camera_id}&date_from={date}&date_to={date}`
  - 人形出现：`/search?mode=body&camera_id={camera_id}&date_from={date}&date_to={date}`
  - 危险事件：`/events?camera_id={camera_id}&date_from={date}&date_to={date}`
  - 若摘要为全局摘要且无 `camera_id`，则仅带日期过滤
- 每日摘要页展示约定：后端可继续返回多条摄像头级 summary，前端默认按当前日期将所有摄像头级 summary 聚合成一张“全部摄像头”摘要；页面顶部提供日期与摄像头筛选，选择具体摄像头时仅聚合该摄像头数据，摘要卡内部不再提供二次筛选。
- 提供任务查询接口，暴露 `analysis_tasks` 的真实状态、错误信息和关联摄像头/录像文件；列表项必须额外返回 `video_start_time`，供前端批量弹窗提取真实可选日期
- 通过 `embed.FS` 托管 React 前端构建产物
- 无状态设计，所有状态在 SQLite

## 2. 数据模型

### 2.1 SQLite 表结构

#### cameras (摄像头)

| 字段 | 类型 | 说明 |
|------|------|------|
| id | INTEGER PK | 内部 ID |
| name | TEXT | 摄像头目录名（如"客厅摄像头"） |
| video_root | TEXT | 该摄像头在 @TimeLapse 下的路径 |
| enabled | INTEGER | 是否启用分析 |
| config | TEXT (JSON) | 摄像头专属配置（危险区域坐标等） |

#### video_files (录像文件)

| 字段 | 类型 | 说明 |
|------|------|------|
| id | INTEGER PK | 内部 ID |
| camera_id | INTEGER FK | 关联摄像头 |
| file_path | TEXT | 文件绝对路径 |
| file_name | TEXT | 文件名 |
| start_time | TEXT (ISO8601) | 录像开始时间（从文件名解析） |
| end_time | TEXT (ISO8601) | 录像结束时间 |
| duration_sec | REAL | 时长（秒） |
| file_size | INTEGER | 文件大小（字节） |
| status | TEXT | pending/processing/done/error |
| analyzed_frames | INTEGER | 已分析帧数 |
| total_frames_estimate | INTEGER | 预估总帧数 |
| last_analyzed_offset | REAL | 上次分析到的秒数偏移 |
| created_at | TEXT | 记录创建时间 |

#### persons (人物)

| 字段 | 类型 | 说明 |
|------|------|------|
| id | INTEGER PK | 内部 ID |
| label | TEXT | 人物标签（孩子A/爸爸/陌生人-001） |
| category | TEXT | child/family/stranger/unknown |
| face_embedding | BLOB | 代表人脸特征向量 (512 floats) |
| thumbnail_path | TEXT | 代表人脸缩略图路径 |
| face_count | INTEGER | 该人物被检测到的总次数 |
| is_merged | INTEGER | 是否由聚类合并而来 |
| created_at | TEXT | 创建时间 |

#### body_identities (人形身份候选)

| 字段 | 类型 | 说明 |
|------|------|------|
| id | INTEGER PK | 内部 ID |
| label | TEXT | 人形身份标签（默认 Body-001） |
| category | TEXT | child/family/stranger/unknown |
| representative_embedding | BLOB | 代表人形特征向量 |
| thumbnail_path | TEXT | 代表人形截图路径 |
| appearance_count | INTEGER | 该候选身份出现总次数 |
| linked_face_person_id | INTEGER FK | 已人工关联的人脸身份 |
| link_status | TEXT | unlinked/suggested/confirmed |
| is_merged | INTEGER | 是否由聚类合并而来 |
| created_at | TEXT | 创建时间 |

#### detections (检测结果)

| 字段 | 类型 | 说明 |
|------|------|------|
| id | INTEGER PK | 内部 ID |
| video_file_id | INTEGER FK | 关联录像文件 |
| camera_id | INTEGER FK | 关联摄像头 |
| timestamp | TEXT (ISO8601) | 录像中的时间戳 |
| frame_offset_sec | REAL | 帧在录像中的秒数偏移 |
| detection_type | TEXT | person/face/pose |
| bbox | TEXT (JSON) | 边界框 [x,y,w,h] |
| confidence | REAL | 检测置信度 |
| person_id | INTEGER FK | 关联人物（人脸识别结果） |
| face_embedding | BLOB | 单次人脸检测的 ArcFace 特征向量，用于重新聚合 |
| body_identity_id | INTEGER FK | 关联人形身份候选 |
| body_embedding | BLOB | 人形 ReID 特征向量 |
| body_match_confidence | REAL | 人形匹配置信度 |
| pose_keypoints | TEXT (JSON) | 姿态关键点（仅姿态检测） |
| thumbnail_path | TEXT | 检测缩略图路径 |

说明：

- `timestamp` 必须使用 `video_files.start_time + frame_offset_sec` 计算得到，表示录像中的真实时间，不能写成分析执行时间。
- 当任务中断后被重新排队时，需要先清理该 `video_file_id` 已写入的部分检测结果，避免重复入库。
- `detection_type='person'` 继续作为底层人形检测记录来源，不单独新增人形检测明细表。

#### events (事件)

| 字段 | 类型 | 说明 |
|------|------|------|
| id | INTEGER PK | 内部 ID |
| camera_id | INTEGER FK | 关联摄像头 |
| event_type | TEXT | danger_zone/climbing/fall/still/child_alone/stranger_near_child |
| severity | TEXT | low/medium/high |
| start_time | TEXT | 事件开始时间 |
| end_time | TEXT | 事件结束时间 |
| person_ids | TEXT (JSON) | 涉及人物 ID 列表 |
| detection_ids | TEXT (JSON) | 关联检测结果 ID 列表 |
| confidence | REAL | 事件置信度 |
| snapshot_path | TEXT | 事件截图路径 |
| reviewed | INTEGER | 是否已查看 |

#### summaries (每日摘要)

| 字段 | 类型 | 说明 |
|------|------|------|
| id | INTEGER PK | 内部 ID |
| date | TEXT | 日期 (YYYY-MM-DD) |
| camera_id | INTEGER FK | 摄像头（NULL=全局摘要） |
| content | TEXT (JSON) | 摘要内容 JSON |
| generated_at | TEXT | 生成时间 |

#### analysis_tasks (分析任务队列)

| 字段 | 类型 | 说明 |
|------|------|------|
| id | INTEGER PK | 内部 ID |
| video_file_id | INTEGER FK | 关联录像文件 |
| task_type | TEXT | extract_frames/detect/recognize/summarize |
| status | TEXT | pending/processing/done/error |
| priority | INTEGER | 优先级（数字越小越优先） |
| retry_count | INTEGER | 重试次数 |
| error_message | TEXT | 错误信息 |
| created_at | TEXT | 创建时间 |
| started_at | TEXT | 开始时间 |
| completed_at | TEXT | 完成时间 |

该表需要通过只读任务查询接口暴露给前端任务管理页，用于真实 E2E 轮询：

- 任务 ID
- 摄像头名
- 录像文件名 / 文件路径
- task_type
- status（pending / processing / done / error）
- created_at / completed_at
- error_message

恢复策略：

- 服务启动时，若发现遗留 `processing` 任务，应重置为 `pending` 并重新进入调度。
- 对应 `video_files.status` 与分析进度需要一并回滚到可重跑状态，避免 UI 长期显示假性运行中。
- Scheduler 在处理单条任务时必须做 panic recover；若某条坏视频或分析逻辑触发 panic，只将该任务和对应录像标记为 `error`，并记录 panic 摘要与堆栈日志，不得导致整个 Go 进程退出。

### 2.2 人脸特征向量存储

- 使用 ArcFace 512 维特征向量
- 存储为 BLOB (512 x 4 bytes = 2048 bytes)
- 检索时使用余弦相似度，Go 中通过 `[]float32` 切片在内存中计算
- v1 不做向量数据库（SQLite 足以支持 10 万级人脸记录）

## 3. Python Sidecar 设计

### 3.1 通信协议

Go 主进程与 Python sidecar 通过 HTTP 通信：

```
Go Main Process          Python Sidecar (:9090)
     │                         │
     │── POST /detect ────────→│  ← 传入帧 JPEG bytes
     │  { frame: <base64> }    │
     │←── { persons: [...],   │  ← 返回检测结果
     │       faces: [...],    │
     │       poses: [...]     │
     │     }                  │
     │                         │
     │── POST /recognize ─────→│  ← 传入人脸裁剪图像
     │  { face: <base64> }    │
     │←── { embedding: [...] }│  ← 返回特征向量
     │                         │
     │── POST /recognize-body →│  ← 传入人形裁剪图像
     │  { body: <base64> }    │
     │←── { embedding: [...] }│  ← 返回人形 ReID 特征
     │                         │
     │── GET /status ─────────→│  ← 健康检查
     │←── { ready: true,      │
     │       gpu: true }      │
```

备选协议：Unix Domain Socket 或 stdio JSON-Lines（用于 latency 敏感场景）。

### 3.2 启动与生命周期

1. Go 主进程启动时检测 `pyserver/venv/` 是否存在
2. 如果不存在，执行 `python3 -m venv pyserver/venv && pip install -r requirements.txt`
3. 启动 Python sidecar 为子进程（`exec.Command("pyserver/venv/bin/python", "pyserver/server.py")`）
4. 轮询 health check 直到 sidecar 就绪
5. 如果 sidecar 进程异常退出，自动重启（最多 3 次）
6. Go 主进程退出时向 sidecar 发送 SIGTERM

### 3.3 Python 依赖

```
# pyserver/requirements.txt
flask>=3.0       或 fastapi+uvicorn
ultralytics>=8.0  # YOLOv8 人形检测 + 姿态估计
onnx>=1.17        # ONNX 运行时基础
onnxruntime-silicon>=1.17  # Apple Silicon CoreML 后端
numpy>=1.24
opencv-python-headless>=4.9
Pillow>=10.0
```

### 3.4 人形 ReID 工作流

1. `PersonDetector` 输出 person bbox
2. Go 侧过滤低置信和过小 bbox（默认高度 `< 80px` 或置信度 `< 0.45` 直接跳过）
3. Go 裁剪人形图像并调用 `POST /recognize-body`
4. Python sidecar 返回归一化 ReID embedding
5. Go 将 embedding 写入 `detections.body_embedding`
6. Go 以 cosine similarity + DBSCAN 形成 `body_identities`
7. 人形身份候选默认只作为辅助身份，不自动映射真实姓名；用户人工绑定后才关联到某个人脸身份
8. 每次成功写入人形 detection 时，同步生成 JPEG 缩略图并写入 `detections.thumbnail_path`；`body_identities.thumbnail_path` 优先复用首个稳定样本

## 4. API 设计

### 4.1 检索接口

#### GET /api/search/faces

按人脸检索录像片段。

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| person_id | int | 是 | 人物 ID |
| camera_id | int | 否 | 摄像头过滤 |
| date_from | string | 否 | 开始日期 (YYYY-MM-DD) |
| date_to | string | 否 | 结束日期 |
| page | int | 否 | 页码 (默认 1) |
| page_size | int | 否 | 每页数量 (默认 50) |

响应:
```json
{
  "total": 230,
  "page": 1,
  "page_size": 50,
  "results": [
    {
      "id": 1,
      "video_file_id": 18,
      "camera_name": "客厅摄像头",
      "timestamp": "2026-06-07T14:23:15",
      "video_file": "正常-梅州摄像头1-20251025-231609-1761405369.mp4",
      "frame_offset_sec": 1395.0,
      "confidence": 0.94,
      "thumbnail_url": "/api/thumbnails/det_001.jpg"
    }
  ]
}
```

#### GET /api/search/bodies

按人形身份候选检索录像片段。

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| body_id | int | 否 | 人形身份候选 ID |
| linked_person_id | int | 否 | 已关联的人脸身份过滤 |
| camera_id | int | 否 | 摄像头过滤 |
| date_from | string | 否 | 开始日期 (YYYY-MM-DD) |
| date_to | string | 否 | 结束日期 |
| page | int | 否 | 页码 (默认 1) |
| page_size | int | 否 | 每页数量 (默认 50) |

响应结构与 `/api/search/faces` 保持一致，但额外返回：

- `identity_type = "body"`
- `identity_label`
- `linked_face_person_id` / `linked_face_label`

#### GET /api/videos/{id}/stream

按 `video_file_id` 返回真实录像文件流，供录像检索页和后续事件回放页面直接播放。

- 必须支持浏览器 `Range` 请求，确保拖动、快进和 `currentTime` 跳转正常工作
- 文件不存在、不可读或数据库无该记录时，返回明确错误码和真实错误信息
- 前端播放器在拿到元数据后，根据检索结果中的 `frame_offset_sec` 跳转到目标时间点，而不是伪造本地进度条

#### GET /api/search/persons

按时间段查询出现过的人物。

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| camera_id | int | 否 | 摄像头过滤 |
| date_from | string | 否 | 开始日期 |
| date_to | string | 否 | 结束日期 |
| category | string | 否 | child/family/stranger |

响应:
```json
{
  "results": [
    {
      "person_id": 1,
      "label": "孩子A",
      "category": "child",
      "appearances": 45,
      "first_seen": "2026-06-07T08:15:00",
      "last_seen": "2026-06-07T18:30:00",
      "thumbnail_url": "/api/thumbnails/person_001.jpg"
    }
  ]
}
```

#### GET /api/search/events

按事件类型检索风险片段。

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| event_type | string | 否 | danger_zone/climbing/fall/still/child_alone/stranger_near_child |
| camera_id | int | 否 | 摄像头过滤 |
| severity | string | 否 | low/medium/high |
| date_from | string | 否 | 开始日期 |
| date_to | string | 否 | 结束日期 |
| reviewed | bool | 否 | 是否已查看 |

- 返回结果必须包含真实 `end_time`
- 返回结果必须尽量补足真实 `snapshot_url`
  - 优先使用 `events.snapshot_path`
  - 若事件本身没有截图，则允许回退到同时间点相关 detection 的缩略图
  - 若两者都不存在，则前端显示真实空状态
- 返回结果必须补充事件关联录像上下文：
  - `camera_id`
  - `video_file_id`
  - `file_name`
  - `frame_offset_sec`
  - `start_offset_sec`
  - `end_offset_sec`
- `person_labels` 必须从 `person_ids` 真实解析；若暂无关联身份则返回空数组而不是伪造姓名
- 事件详情页“打开录像检索”必须基于事件返回的真实摄像头与日期上下文跳转，不得只是进入无筛选条件的检索页

### 4.2 摘要接口

#### GET /api/summaries

获取每日摘要列表。

- `content` 为结构化摘要 JSON；前端必须解析并渲染为统计图和摘要信息，不能直接输出原始 JSON 文本
- 前端默认消费同一日期的全部返回项并聚合展示为单张“全部摄像头”摘要；当用户选择具体摄像头时，按 `camera_id` 过滤或在前端过滤后展示单摄像头摘要

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| date | string | 否 | 日期 (默认今天) |
| camera_id | int | 否 | 摄像头过滤 |

#### POST /api/summaries/generate

手动触发摘要生成。

```json
{
  "date_from": "2026-06-01",
  "date_to": "2026-06-07",
  "camera_ids": [1, 2]
}
```

### 4.3 人物管理接口

#### GET /api/persons

人物列表。

#### PUT /api/persons/{id}

更新人物标签和分类。

#### POST /api/persons/merge

合并多个人物为同一人。

```json
{
  "person_ids": [3, 7, 12],
  "target_id": 3,
  "target_label": "访客-张"
}
```

未传 `target_id` 时兼容旧客户端，默认使用 `person_ids[0]`。合并后被合并 `persons.is_merged=1`，后续匹配和列表只使用 `is_merged=0` 的身份。

#### GET /api/persons/{id}/faces

查看某个人物的所有人脸样本。

#### POST /api/bodies/merge

合并多个人形候选身份为同一人形身份。

```json
{
  "body_ids": [5, 9, 13],
  "target_id": 9,
  "target_label": "Body-9"
}
```

未传 `target_id` 时兼容旧客户端，默认使用 `body_ids[0]`。合并后被合并 `body_identities.is_merged=1`，后续 ReID 匹配和列表只使用 `is_merged=0` 的身份。

### 4.4 设置接口

#### GET /api/settings

获取当前配置。

- 返回值应包含 `identity_categories`：
  - `value`: 稳定内部值，如 `child/family/stranger/unknown/custom_xxx`
  - `label`: 页面显示名
  - `builtin`: 是否为保留分类
- 必须始终返回四个保留分类：`child / family / stranger / unknown`
- 人脸管理、人形管理、摘要页分类展示、录像检索人物分类展示都应优先消费该配置
- 人脸管理与人形管理的分类选择器旁应提供快捷导航，跳转到 `/settings#identity-categories`

#### PUT /api/settings

更新配置（抽帧频率、摘要时间、危险区域、多录像目录、实时监听开关等）。

- 支持更新 `identity_categories`
- 服务端校验：
  - `value` 必须唯一且非空
  - `label` 必须非空
  - `child / family / stranger / unknown` 不可缺失
  - 仅允许删除 `builtin=false` 的自定义分类

#### identity_categories 规则

- 保留分类 `child/family/stranger/unknown` 的 `value` 是规则引擎依赖的稳定语义键
- 用户允许修改其中文显示名，但规则引擎仍按 `value` 工作，不按 `label` 工作
- 自定义分类允许用于人脸管理 / 人形管理打标，但不会自动参与儿童安全规则判断

#### POST /api/system/validate-path

校验录像目录绝对路径是否存在、是否为目录、是否可读。

### 4.5 系统接口

#### GET /api/system/status

系统状态：分析队列长度、推理后端状态、已分析录像数、最近错误。

- 返回值应同时包含 `total_person_detections`、`total_pose_detections`、`completed_tasks`
- 返回值应额外包含真实 `cpu_utilization`；GPU 指标仅在运行时可探测时返回真实值，否则通过 `gpu_stats_available=false` 与说明文案明确告知不可用
- 用于前端区分：
  - 尚未开始分析
  - 已完成人形/姿态分析但人脸链路为 0
  - 已产出可聚类人物数据

#### GET /api/system/cameras

摄像头列表及分析状态。摄像头从 `@TimeLapse/` 目录自动发现，存入 SQLite。

#### DELETE /api/system/cameras/{id}

从 AiCam 当前数据库中移除摄像头。后端必须在单个事务内删除该摄像头关联的录像索引、分析任务、detections、identity appearances、危险事件和摘要，并刷新人脸/人形 identity 的 appearance 计数；如果某个 identity 已没有任何剩余 detection/appearance，则一并清理。该接口只删除 AiCam 生成的数据和索引，绝不能删除录像目录中的真实视频文件。若该摄像头存在 `processing` 分析任务，返回 `409` 并保持数据库不变。

#### POST /api/system/rescan

触发录像目录重新扫描，支持按 `root_ids`、`camera_ids`、`dates` 过滤历史补扫描。

#### GET /api/system/scan-candidates

返回已配置录像目录下识别出的摄像头和可补扫描日期列表。

#### POST /api/system/watch/start

启动目录监听实时扫描。

#### POST /api/system/watch/stop

停止目录监听实时扫描。

#### GET /api/system/watch/status

返回目录监听状态、已监听目录、最近事件和最近错误。

#### GET /api/tasks

返回分析任务分页，支持按 `camera_id`、`status`、`date`、`limit`、`offset` 过滤，用于任务管理页与真实 E2E 轮询补扫描结果。

返回结构：

```json
{
  "items": [],
  "total": 0,
  "limit": 20,
  "offset": 0
}
```

`items` 中每条任务包含关联录像、摄像头、状态、错误信息和 `performance` 摘要。旧版只返回数组的调用方应在前端 API 层兼容，但后端新接口以分页对象为准。

#### POST /api/tasks/{id}/rerun

按任务重新检测关联录像。后端在同一事务中定位任务关联的 `video_file_id`，清理该录像的旧 `detections`、`identity_appearances`、关联风险事件和同摄像头同日期摘要，将 `video_files` 重置为 `pending`，删除该录像旧分析任务并创建新的 `pending analyze` 任务。该接口只重新入队，不直接执行推理；Scheduler 继续按 GPU-only 规则消费任务。

#### POST /api/tasks/batch/rerun

批量重新检测所选摄像头在所选日期下命中的录像。请求体包含 `camera_ids` 与 `dates` 两个数组；后端先查出所有匹配 `video_files`，按视频文件去重后复用单录像重检逻辑执行清理与重新入队。返回成功数量、失败数量和每个录像的结果明细。

#### POST /api/tasks/{id}/reaggregate

按任务重新聚合关联录像，但不重新抽帧、不重新推理。后端定位 `video_file_id` 后：

- 保留该录像现有 `detections`
- 删除该录像旧 `identity_appearances`
- 读取最新人脸聚类设置：`face_confidence`、`face_min_cluster_samples`、`face_cluster_distance_threshold`
- 读取最新人形聚类设置：`body_confidence`、`body_min_cluster_samples`、`body_cluster_distance_threshold`
- 重新执行 `ReclusterFacesForVideo`
- 重新执行 `ReclusterBodiesForVideo`
- 重新执行 `RebuildIdentityAppearancesForVideo`
- 不重建危险事件，因为危险事件依赖规则引擎推理阶段和危险规则设置；危险事件仍需通过“重新检测”生效

返回值至少包含 `status`、`video_file_id` 与重建完成标记，供任务管理页刷新。

#### POST /api/tasks/batch/reaggregate

批量重新聚合所选摄像头在所选日期下命中的录像。请求体包含 `camera_ids` 与 `dates` 两个数组；后端先查出所有匹配 `video_files`，按视频文件去重后复用单录像重聚合逻辑，对每条录像重建人脸/人形聚类和 appearance，并刷新对应日期摘要。返回成功数量、失败数量和每个录像的结果明细。

#### GET /api/system/inference-status

Python sidecar 推理服务状态：是否在线、GPU/Metal 可用性、模型加载状态。
返回值中的 `models` 需要至少包含 `person_detector`、`pose_estimator`、`face_detector`、`face_recognizer` 的 `ready/gpu/mode/device/provider/device_id/backend/error`；Go 主进程只在四个模型都满足 GPU-only 条件时才允许创建或执行分析任务。推理后端由全局设置 `inference_backend_mode=auto|mac_coreml|nvidia_cuda` 与 `inference_gpu_device_id` 控制；`auto` 在 Apple Silicon 上选择 CoreML，在 NVIDIA 多卡环境中选择总显存最大的可用 CUDA 设备。

#### GET /api/system/gpu-devices

返回本机可用 GPU 设备与推荐配置。Mac 返回 Apple Silicon/CoreML 设备；NVIDIA 环境通过 `nvidia-smi` 获取 `id/name/uuid/memory_total_mb/memory_free_mb`，并推荐总显存最大的可用设备。

#### POST /api/events/{id}/review

更新事件的 `reviewed` 状态，供仪表盘和事件详情页持久化“已查看”交互。

## 5. 分析流水线 (Pipeline)

### 5.1 主流程

```
录像文件发现 → 抽帧 → Python Sidecar 推理 → 危险动作判定 → 索引写入
```

### 5.2 各阶段详细设计

#### 阶段 1: 录像文件发现

1. Scanner Worker 扫描 1 个或多个已配置录像目录
2. 每个录像目录下的一级子目录视为一个摄像头
3. 对每个摄像头目录，递归扫描 `YYYYMMDDAM/` 和 `YYYYMMDDPP/` 下的 .mp4 文件
4. 从文件名解析时间信息：`{摄像头名}-{YYYYMMDD}-{HHMMSS}-{random_id}.mp4`
   - 提取 YYYYMMDD 为日期，HHMMSS 为开始时间
   - 回退方案：读取文件修改时间作为近似
5. 对比 `video_files` 表，新文件插入为 `pending`
6. 忽略 `@SSRECMETA` 目录
7. 如开启实时扫描，则通过目录监听捕获新日期目录和新录像文件，待文件大小稳定后再入库并创建分析任务

#### 阶段 2: 抽帧 (FFmpeg Worker)

```bash
ffmpeg -hwaccel videotoolbox \
  -i <input> \
  -vf "fps=1,scale=1280:720" \
  -f image2pipe -vcodec mjpeg -
```

- 使用 VideoToolbox 硬件解码（macOS 原生）
- 默认 `frame_extraction_mode=fps`：按 `frame_interval_sec` 间隔抽帧，默认 1 秒 1 帧；例如 `frame_interval_sec=2` 表示每 2 秒抽 1 帧
- 可选 `frame_extraction_mode=keyframe`：ffmpeg 使用 `-skip_frame nokey` 仅输出关键帧，再缩放为 1280x720 MJPEG；该模式适合 GOP 较小的监控录像，可能降低关键帧间短暂动作/人脸召回，不作为默认模式
- 可选 `frame_extraction_mode=seek`：Analyzer 按 `frame_interval_sec` 生成时间点，并按 `seek_batch_size` 聚合为小批量 ffmpeg seek；每批使用多个 `-ss <offset> -i <file>` 输入，并用多个 `-map/-frames:v 1` 输出到临时 JPEG，再按 offset 顺序读回。该模式不顺序扫完整视频，在 GOP 较小或全 I 帧视频上通常更快，但在长 GOP 视频上可能因为反复 seek 退化
- Go 通过 `os/exec` 启动 ffmpeg 子进程，stdout 通过大缓冲 reader 传递 JPEG 帧到 Vision Worker，避免按字节直接读取 pipe 造成系统调用放大
- ffmpeg 使用 `-hide_banner -loglevel error -nostdin` 降低无关 stderr 输出和 stdin 交互风险；这些参数不得改变抽帧频率、分辨率或检测召回语义
- `seek_batch_size` 默认 4，可配置范围 1-16；`1` 表示逐点 seek，便于回归对比；批量 seek 的每个输出帧必须携带原始目标 offset，Analyzer 不得用输出顺序推断真实时间点之外的值
- 记录当前偏移量，支持断点续传

#### 阶段 3: Python Sidecar 推理

Vision Worker 将 JPEG 帧发送到 Python sidecar：

1. **人形检测**: `model.predict(frame, conf=0.5)` → YOLOv8n 输出 bbox 列表
2. **人脸检测**: onnxruntime-silicon 运行 SCRFD → 人脸边界框 + 5 点关键点
   - 先做全帧检测，再对每个人形框的头肩 ROI 做二次补检
   - ROI 补检时可对裁剪区域进行放大，优先提升远景小人脸召回
   - 全帧与 ROI 检测结果通过 IoU 去重后合并，统一映射回原始帧坐标
3. **人脸识别**: 裁剪人脸 → onnxruntime-silicon 运行 ArcFace → 512 维特征向量
4. **姿态估计**: `model.predict(frame, conf=0.5)` → YOLOv8n-pose → 17 关键点

Python sidecar 返回结构化 JSON，Go 将结果写入 SQLite。

性能打点：

- `/detect` 返回 `timings` 与 `counts`，其中 `timings` 至少包含 `decode_ms/person_ms/face_ms/pose_ms/total_ms`
- `/batch-detect` 使用 `multipart/form-data` 接收多帧 JPEG，返回每帧 `frame_id/persons/faces/poses/timings/counts/error`；Go Analyzer 按小批量窗口调用后仍逐帧顺序处理和落库
- `/recognize` 返回 `timings.decode_ms/face_recognize_ms/total_ms`
- `/recognize-body` 返回 `timings.decode_ms/body_recognize_ms/total_ms`
- `/batch-recognize` 与 `/batch-recognize-body` 使用 `multipart/form-data` 接收多个 crop，返回每个 `crop_id` 的 embedding 和错误；sidecar 优先尝试模型 batch，若模型不支持动态 batch，则在同一 HTTP 请求内按 crop 串行执行，保持结果语义
- ArcFace 模型必须在加载时判断 CoreML 是否支持模型级 batch；若输出 shape 固定为 batch=1 或预检失败，后续批量请求不得每批重复尝试失败的 batch run，应直接进入逐 crop fast path，避免无效 CoreML 调度开销；该优化不改变 embedding 计算语义
- SCRFD ROI 补检通过 `detect_batch` 接口统一处理多个人形头肩 crop；若模型 batch 维固定为 1，则加载后标记为不支持模型级 batch，并在同一接口内按 crop 顺序执行，不得每批重复触发已知失败的 CoreML batch run。ROI 批处理必须保持每个 ROI 的阈值、坐标映射和 IoU 去重语义不变
- Analyzer 汇总任务级性能摘要，保存到 `analysis_tasks.performance_json`
- 任务级摘要只保存聚合值，不保存逐帧明细；字段覆盖帧数、检测数量、处理速度、各阶段耗时、最慢阶段、p50/p95 单帧耗时
- 任务管理页消费 `/api/tasks` 返回的 `performance` 对象展示性能明细；没有性能数据时展示空状态
- `ffmpeg_read_ms` 代表 Go 从 ffmpeg stdout 获取下一帧 JPEG 的等待与读取耗时；实现上必须使用缓冲读取，并由独立读取 goroutine 持续 drain ffmpeg stdout 到有界队列，避免 Analyzer 在 GPU/HTTP 推理期间阻塞 pipe，进而把下游处理背压误计入 `ffmpeg_read_ms`
- ffmpeg 帧队列默认保持较小上限，避免本地大文件分析时因为预读过多 JPEG 帧造成内存膨胀；如果队列满，允许 ffmpeg 读取端等待，但该等待不计入 `ffmpeg_read_ms`
- Analyzer 默认 batch 窗口为 4 帧，降低每帧 HTTP 往返开销；若 sidecar 不支持 batch 接口，则回退到逐帧 `/detect`，但不得回退到 CPU 推理
- 当前 Go 规则引擎尚未消费 pose keypoints；sidecar 可在 `pose_skip_when_no_person=true` 时对没有 person 的帧跳过 pose，以减少无归属对象帧的姿态推理成本。该优化必须在响应中标记 `pose_skipped=true`，并保留 persons 非空时的 pose 路径
- sidecar `/detect` 内部可使用小线程池并行互不依赖的模型阶段：先并行启动人形检测与全帧人脸检测；拿到人形框后，再并行执行 ROI 人脸补检与姿态估计。全帧人脸与 ROI 人脸仍共享同一个 SCRFD session 顺序执行，避免同 session 并发引入 CoreML 不稳定；返回的 `timings` 记录各阶段自身耗时，`total_ms` 以请求墙钟时间为准
- 暂不上默认的优化：降低抽帧率、降低分辨率、关闭 ROI 人脸补检、pose 降频、强制将 SCRFD/NMS 后处理搬到 GPU。这些要么改变召回语义，要么收益依赖模型/provider 实测

身份出现片段聚合：

- `detections` 保留帧级原始记录，供调试、展开明细和重新聚合使用
- Analyzer 每个视频分析完成后重建该视频的 `identity_appearances`，按 `face/person_id/video_file_id` 与 `body/body_identity_id/video_file_id` 聚合
- 默认连续缺口阈值为 `10s`；相邻同身份检测间隔 `<=10s` 合并，`>10s` 拆成新的出现片段
- appearance 记录保存 `start_time/end_time/start_offset_sec/end_offset_sec/duration_sec/detection_count/best_detection_id/confidence/thumbnail_path`
- `persons.face_count` 与 `body_identities.appearance_count` 由 appearance 数回写，不再按帧级 detection 递增
- 录像检索默认返回 appearance 级结果，点击播放跳转到 `start_offset_sec`
- 录像检索、人脸管理、人形管理和危险事件管理的前端默认展示 `view=clustered`；切到 `view=raw` 时必须显示说明文案，明确 raw 是逐帧或证据级排查视图，不支持身份编辑、分类、合并或事件已查看等管理操作
- 前端播放器消费 `start_offset_sec/end_offset_sec/duration_sec`：默认 seek 到 `start_offset_sec`，并在进度条上叠加命中区间高亮，帮助用户理解该人脸/人形/危险事件在整段录像中的真实持续范围；当结果只有单帧或 `start_offset_sec=end_offset_sec` 时，前端按最小 1 秒采样窗口展示高亮，避免命中区间在控制条上不可见
- 前端播放器提供统一播放速度控制，速度档位为 `0.25x/0.5x/0.75x/1x/1.5x/2x/4x/8x/16x`；控件由左侧慢放按钮、中央当前速度、右侧快放按钮组成，切换后必须同步设置原生 `<video>.playbackRate`
- 前端播放器额外消费 `GET /api/videos/{id}/overlay` 返回的逐帧检测框时间线：人脸/人形模式按 `appearance_id` 反查对应 appearance 时间段内的 detections，危险事件模式按 `event_id` 优先使用事件自身触发对象 `bbox`，其次取 `detection_ids`，为空时按事件时间窗回退到该录像内的人形 detections；播放器仅显示“当前命中结果”的框，并且只在当前播放时间落入命中区间时显示；命中区间外必须隐藏 overlay，避免在非检测时间误导用户
- `GET /api/videos/{id}/overlay` 必须返回 `coordinate_width/coordinate_height`，当前分析抽帧坐标系为 `1280x720`。前端绘制 bbox 时必须以该坐标系映射到播放器画面，不得直接使用源视频自然分辨率，否则 2560x1440 等源视频会出现检测框偏移。
- 人脸/人形检索页调用 overlay 时使用 `scope=video`，加载同一身份在当前视频中的完整轨迹，避免点击单个 1 帧 appearance 后播放器只能显示静态框。播放器在相邻检测帧间隔不超过阈值时对 bbox 做线性插值；间隔过大时不跨 appearance 长距离漂移。

远景人脸召回补充约束：

- SCRFD 预处理的缩放比例、padding 后输入尺寸必须显式保留，并在后处理阶段准确反算到原始帧坐标
- SCRFD 输入必须保持 insightface 语义：BGR 解码帧转 RGB，按 `(pixel - 127.5) / 128.0` 归一化，不能用简单 `/255.0` 替代
- SCRFD CoreML 输出可能是无 batch 维的 `(N, C)`，后处理必须同时兼容 `(1, N, C)` 与 `(N, C)`
- SCRFD bbox/keypoint distance 输出必须先乘对应 stride；anchor 数量按输出行数推断，兼容 `det_500m` 每网格 2 个 anchor
- 不允许直接用原始帧尺寸生成 anchor 后解码 640 输入上的输出，这会导致远景人脸框位置和尺寸失真
- ROI 补检默认只覆盖人形上半身，避免对整个人形区域无差别放大造成误检激增
- ROI 补检至少保留两类搜索窗：`head_focus` 与 `upper_body`，并允许对 ROI 使用低于全帧的检测阈值，以提升远景小人脸召回
- 若全帧和 ROI 同时命中同一张脸，保留置信度更高的一条检测记录
- 每次成功写入人脸 detection 时，同步生成 JPEG 裁脸缩略图并写入 `detections.thumbnail_path`；`persons.thumbnail_path` 在为空时由首个有效裁脸回填

#### 阶段 4: 危险动作规则引擎

在 Go 端运行视频级规则引擎（与推理平台无关）。Analyzer 不再逐帧立即写入风险事件，而是在视频所有 detections 写入并完成 face/body 聚类后，从 `detections` 读取已回填的 `body_identity_id`、已绑定人脸身份和分类，构造 `FrameObservation`，再按 IoU / body identity 将同一人形关联成 `PersonTrack`。规则引擎只基于连续轨迹段生成事件。

1. **危险区域进入**: 仅使用当前 `camera_id` 的危险区域，多边形命中点采用人形脚点/底部中心点；必须是明确 `child` 分类的轨迹，且达到最小命中帧数和持续时间
2. **攀爬**: v1 保留为区域/姿态规则入口；未配置攀爬区域时不应仅靠单帧 bbox 生成攀爬事件
3. **跌倒/躺倒**: 同一人形轨迹持续满足横向 bbox 比例阈值才触发；单帧异常不触发，竖直站立不触发
4. **长时间静止**: 同一人形轨迹持续时间超过阈值，且中心点移动距离小于画面尺度阈值才触发
5. **孩子独自出现**: 只基于明确 `child` / `family` / `stranger` 分类判断；`unknown` 不触发儿童语义事件
6. **陌生人靠近孩子**: 必须同时存在明确 `child` 与 `stranger` 轨迹，且二者连续接近达到最小帧数

危险事件识别设置来自系统设置，当前接入并真实生效的字段为：

- `danger_zone_confidence` 默认 `0.85`
- `fall_aspect_ratio_threshold` 默认 `1.5`
- `fall_confidence` 默认 `0.65`
- `child_alone_confidence` 默认 `0.8`
- `stranger_near_child_distance_ratio` 默认 `0.15`
- `stranger_near_child_confidence` 默认 `0.7`
- `danger_min_event_frames` 默认 `2`
- `danger_fall_min_duration_sec` 默认 `3`
- `danger_zone_min_duration_sec` 默认 `1`
- `danger_still_min_duration_sec` 默认 `60`

规则引擎必须从 `GET /api/settings` / `PUT /api/settings` 持久化配置中读取上述字段，而不是继续使用硬编码常量。设置修改后只影响后续重新检测/重新分析任务，不回写历史事件。

`events` 保存聚合后的事件段，必须包含 `video_file_id`、`detection_ids`、`bbox`、`evidence_json`、`rule_version` 和 `review_status`。`evidence_json` 至少记录规则名、触发帧数、起止 offset 和关键阈值，用于事件详情排障和后续误报校准。

### 5.3 人脸聚类策略

- 每天对新出现的 unknown 人物运行一次聚类
- 人脸算法: 余弦相似度 + DBSCAN，Go 中实现；参数来自系统设置：`face_confidence` 默认 0.65、`face_min_cluster_samples` 默认 5、`face_cluster_distance_threshold` 默认 0.42
- 人形算法: 基于 `detections.body_embedding` 的余弦相似度 + DBSCAN，Go 中实现；参数来自系统设置：`body_confidence` 默认 0.45、`body_min_cluster_samples` 默认 4、`body_cluster_distance_threshold` 默认 0.28
- 人形与人脸一样，按视频完成后统一重聚类，不再只依赖逐帧在线匹配；设置调整后需要重新识别或对目标视频重新聚类
- Analyzer 对每条 face detection 保存 `face_embedding`，不再逐帧立即创建 person；视频分析完成后按阈值聚类，满足最少样本数的簇作为稳定身份生成或匹配 person，并回填 `detections.person_id`。未达到最少样本数但具有 embedding 的剩余检测按同一相似度阈值形成候选身份，确保真实人脸不会只出现在检索页而从人脸管理页消失。
- 人形 ReID 聚类遵循同一策略：稳定簇优先，低样本真实检测生成可管理候选 `body_identity`，后续可人工合并、打标或绑定到人脸身份。
- 修改人脸识别设置后，旧的无 `face_embedding` 数据需要重新识别；已有 embedding 的数据可重新聚合
- 聚类后自动合并同簇人物
- 用户可手动拆分/合并

## 6. 目录结构

```
aicam/
├── go.mod
├── go.sum
├── main.go                        # 程序入口
├── config.yaml                    # 主配置文件
├── README.md
├── TODO.md
├── AGENTS.md
├── api_integration_test.go        # API 集成测试
├── docs/
│   ├── prd.md
│   ├── technical-design.md
│   └── test-cases.md
├── pyserver/                      # Python 推理服务
│   ├── server.py                  # HTTP 推理服务入口
│   ├── requirements.txt           # Python 依赖
│   ├── models/                    # 模型定义
│   │   ├── detector.py            # YOLO 人形检测包装
│   │   ├── face_detector.py       # SCRFD 人脸检测
│   │   ├── face_recognizer.py     # ArcFace 人脸识别
│   │   └── pose_estimator.py      # YOLOv8-pose 姿态估计
│   └── venv/                      # Python 虚拟环境（gitignored）
├── internal/
│   ├── api/                       # HTTP 接口层
│   │   ├── router.go              # 路由注册
│   │   ├── search.go              # 检索接口
│   │   ├── summaries.go           # 摘要接口
│   │   ├── persons.go             # 人物管理接口
│   │   ├── settings.go            # 设置接口
│   │   ├── system.go              # 系统状态接口
│   │   └── middleware.go          # 中间件（日志、密码认证）
│   ├── sidecar/                   # Python sidecar 通信
│   │   └── client.go              # HTTP/stdio 客户端
│   ├── db/                        # 数据访问层
│   │   ├── sqlite.go              # SQLite 连接管理
│   │   ├── migrations.go          # 数据库迁移
│   │   ├── models.go              # 数据模型定义
│   │   ├── cameras.go             # 摄像头 CRUD
│   │   ├── videos.go              # 录像文件 CRUD
│   │   ├── persons.go             # 人物 CRUD
│   │   ├── detections.go          # 检测结果 CRUD
│   │   ├── events.go              # 事件 CRUD
│   │   ├── summaries.go           # 摘要 CRUD
│   │   └── tasks.go               # 任务队列 CRUD
│   ├── workers/                   # Worker 协程
│   │   ├── scanner.go             # 录像目录扫描
│   │   ├── ffmpeg.go              # 抽帧服务
│   │   ├── vision.go              # 推理编排
│   │   ├── summary.go             # 摘要生成
│   │   └── scheduler.go           # 任务调度
│   ├── engine/                    # 规则引擎（纯 Go）
│   │   ├── cluster.go             # 人脸聚类
│   │   └── rules.go               # 危险动作规则引擎
│   ├── config/                    # 配置管理
│   │   └── config.go              # YAML 配置加载
│   └── adapter/                   # 外部适配器
│       └── ss_api.go              # SurveillanceStation API 适配器（预留）
├── web/                           # React 前端
│   ├── package.json
│   ├── vite.config.ts
│   ├── index.html
│   ├── src/
│   │   ├── App.tsx
│   │   ├── main.tsx
│   │   ├── pages/
│   │   │   ├── Dashboard.tsx      # 仪表盘
│   │   │   ├── Search.tsx         # 检索页面
│   │   │   ├── Summary.tsx        # 摘要页面
│   │   │   ├── Persons.tsx        # 人物管理
│   │   │   ├── Tasks.tsx          # 任务管理
│   │   │   └── Settings.tsx       # 设置页面
│   │   ├── components/
│   │   │   ├── Layout.tsx         # 页面布局
│   │   │   ├── VideoPlayer.tsx    # 录像播放器
│   │   │   ├── EventCard.tsx      # 事件卡片
│   │   │   └── DangerZoneEditor.tsx # 危险区域编辑器
│   │   └── lib/
│   │       ├── api.ts             # API 客户端
│   │       ├── types.ts           # TypeScript 类型
│   │       └── fixtures/          # 测试专用 fixture，生产页面不得引用 mock 数据
│   ├── e2e/                       # E2E 测试
│   └── dist/                      # 构建产物（gitignored，go:embed 使用）
├── data/                          # 运行时数据
│   ├── db/
│   │   └── index.db               # SQLite 数据库
│   ├── thumbnails/                # 检测缩略图
│   └── snapshots/                 # 事件截图
└── scripts/
    ├── setup.sh                   # 首次环境安装脚本
    └── build.sh                   # 构建脚本
```

## 7. Python Sidecar 通信协议

### 7.1 HTTP API

Python sidecar 监听 `127.0.0.1:9090`，提供以下端点：

#### POST /detect

输入：JPEG 帧 bytes（binary）
输出：人形检测、人脸检测、姿态估计结果

```json
{
  "persons": [
    {"bbox": [x1,y1,x2,y2], "confidence": 0.92}
  ],
  "faces": [
    {"bbox": [x1,y1,x2,y2], "keypoints": [[x,y],...], "confidence": 0.95}
  ],
  "poses": [
    {"keypoints": [[x,y,conf],...], "confidence": 0.88}
  ]
}
```

#### POST /recognize

输入：人脸裁剪图像 JPEG bytes（binary）
输出：512 维特征向量

```json
{
  "embedding": [0.123, -0.456, ..., 0.789]
}
```

#### POST /batch-detect

输入：多帧批量
输出：批量检测结果

```json
{
  "frames": [
    {"frame_id": 0, "persons": [...], "faces": [...], "poses": [...]},
    {"frame_id": 1, "persons": [...], "faces": [...], "poses": [...]}
  ]
}
```

### 7.2 错误处理

- sidecar 返回 HTTP 500 + 错误描述
- Go 端重试 3 次后放弃，标记失败帧
- sidecar 进程崩溃时 Go 自动重启

## 8. 配置

### 8.1 默认配置

```yaml
surveillance:
  video_root: /Users/ted/mnt/disk_for_cam/@TimeLapse
  file_extensions: [.mp4]

analysis:
  fps: 1
  detection_confidence: 0.5
  face_confidence: 0.6
  max_workers: 2

summary:
  schedule_time: "08:00"
  lookback_days: 1

cameras: []

web:
  host: "127.0.0.1"
  port: 8080

storage:
  db_path: data/db/index.db
  thumbnail_dir: data/thumbnails
  snapshot_dir: data/snapshots
  retention_days: 90

sidecar:
  host: "127.0.0.1"
  port: 9090
  python: "python3"
  venv_path: "pyserver/venv"
  auto_install: true
  startup_timeout_sec: 30
  max_restarts: 3
```

## 9. 部署方案

### 9.1 Mac M5 直接运行

```bash
# 0. 前提条件
brew install ffmpeg   # VideoToolbox 硬件解码
python3.11 -m venv pyserver/venv   # 或由 Go 自动创建

# 1. 构建 Go 二进制
go build -o aicam .

# 2. 运行（自动启动 Python sidecar）
./aicam

# 3. 前端开发模式（可选）
cd web && npm run dev
```

### 9.2 Docker 部署（通用 / CPU 开发镜像）

```yaml
version: '3.8'
services:
  aicam:
    build: .
    ports:
      - "127.0.0.1:8080:8080"
    volumes:
      - ./config.yaml:/app/config.yaml:ro
      - ./data:/app/data
      - /volume1/disk_for_cam/@TimeLapse:/videos:ro
```

### 9.3 DSM 7.2.1 + NVIDIA CUDA Docker 部署

目标宿主环境为 DSM 7.2.1、Container Manager / Docker 24、`nvidia-container-runtime`、NVIDIA GTX 1660 SUPER、驱动 550.x、CUDA capability 12.4。AiCam 在该环境中使用 CUDA 专用镜像运行，Surveillance Station 只负责录像落盘；AiCam 通过只读挂载录像目录扫描，不依赖 Surveillance Video Extension。

#### 镜像分层

```text
frontend stage: node:20-alpine
  - npm ci
  - npm run build

gobuild stage: golang:1.26.2-alpine
  - go mod download
  - embed web/dist
  - CGO_ENABLED=0 go build -o aicam .

runtime stage: nvidia/cuda:12.4.x-cudnn-runtime-ubuntu22.04
  - python3 / pip / ffmpeg
  - pyserver/requirements.cuda.txt
  - onnxruntime-gpu + CUDAExecutionProvider
  - /app/models 内置标准 ONNX 模型
  - AICAM_OFFLINE=1，运行时禁止模型下载
  - scripts/check_cuda_runtime.py
  - deploy/nas-cuda/config.yaml 作为首次启动默认配置
```

CUDA 镜像不内置个人数据、录像、数据库或 token。标准公开 ONNX 模型在构建时复制到 `/app/models`，Python wheel、ffmpeg、CUDA/cuDNN runtime、Go 后端和前端构建产物均在镜像构建阶段固化，运行时不需要公网、pip、apt 或模型下载。数据库、缩略图和录像目录仍通过 volume 挂载：

```text
/volume1/docker/aicam/config      -> /app/config
/volume1/docker/aicam/data        -> /app/data
/volume1/disk_for_cam/@TimeLapse  -> /videos:ro
```

如果需要替换模型，可手工挂载 `/volume1/docker/aicam/models -> /app/models` 覆盖镜像内置模型；该模式会遮蔽镜像内模型，目录必须包含完整模型集合：`yolov8n.onnx`、`yolov8n-pose.onnx`、`det_500m.onnx`、`w600k_mbf.onnx`、`osnet_x0_25_msmt17.onnx`。

容器入口脚本读取 `AICAM_CONFIG`，默认值为 `/app/config/config.yaml`。如果该文件不存在，入口脚本会从 `/app/config.defaults/nas-cuda.yaml` 初始化一份配置。默认配置必须满足：

- `web.host=0.0.0.0`，确保 Docker 端口映射可访问。
- 当前部署默认面向可信局域网，`web.password` 字段仅保留兼容旧配置，服务不再启用内置密码鉴权；公网暴露必须依赖外部网关或反向代理访问控制。
- `surveillance.video_root=/videos`，对应只读录像挂载。
- `sidecar.python_bin=python3`，使用镜像内已安装依赖的系统 Python。
- `sidecar.backend_mode=cuda`、`sidecar.gpu_device_id=0`。
- `storage.*` 均指向 `/app/data` 下的持久化挂载。

#### Docker runtime

优先使用 DSM 7.2.1 上的 Docker NVIDIA runtime：

```yaml
runtime: nvidia
environment:
  AICAM_INFERENCE_BACKEND: cuda
  AICAM_CUDA_DEVICE_ID: "0"
  AICAM_OFFLINE: "1"
  NVIDIA_VISIBLE_DEVICES: "0"
  NVIDIA_DRIVER_CAPABILITIES: "compute,utility,video"
```

#### 离线镜像分发

联网构建机完成 `docker compose -f docker-compose.nas-cuda.yml build` 后，执行 `scripts/export_cuda_image.sh` 生成 `dist/aicam-cuda.tar.gz`。离线 NAS 只需要：

```bash
docker load -i aicam-cuda.tar.gz
docker run ... aicam:cuda
```

该离线包必须包含 `/app/aicam`、`/app/pyserver`、Python site-packages、`ffmpeg`、CUDA/cuDNN runtime 和 `/app/models`。宿主机仍必须提供 NVIDIA 驱动与 Docker NVIDIA runtime，这是 GPU 容器访问显卡的唯一外部前置条件。

如果某台 NAS 的 Compose UI 不支持 `runtime: nvidia`，才退回显式透传 `/dev/nvidia0`、`/dev/nvidiactl`、`/dev/nvidia-uvm`。当前 `192.168.50.157` 已检测到 `nvidia-container-runtime` 和 `nvidia-container-cli`，因此首选 runtime 方案。

#### CUDA 自检

容器启动前或部署验证阶段必须运行：

```bash
python3 scripts/check_cuda_runtime.py
```

自检至少覆盖：

- `nvidia-smi` 可执行且能看到 GPU。
- `onnxruntime.get_available_providers()` 包含 `CUDAExecutionProvider`。
- 创建最小 ONNX session 时 `session.get_providers()[0] == "CUDAExecutionProvider"`。
- 失败时以非 0 exit code 退出，错误信息用于任务阻塞与部署排障。
- CUDA 镜像 entrypoint 在 `AICAM_INFERENCE_BACKEND=cuda` 时默认执行该自检；除非显式设置 `AICAM_SKIP_CUDA_CHECK=1`，自检失败会阻止服务启动。

#### 运行时状态

CUDA 部署成功后 `/api/system/inference-status` 应返回：

```json
{
  "ready": true,
  "gpu": true,
  "mode": "cuda",
  "device": "NVIDIA GeForce GTX 1660 SUPER"
}
```

各模型状态的首 provider 必须为 `CUDAExecutionProvider`；允许 ONNX Runtime 在 provider 列表后附带 `CPUExecutionProvider` 作为辅助节点兜底，但不得让整个 session 首 provider 变成 CPU。

### 9.4 手动触发扫描

```bash
curl -X POST http://127.0.0.1:8080/api/system/rescan
```

## 10. Mac M5 推理性能估算

### 10.1 Apple Silicon 推理能力

| 模型 | 输入尺寸 | 单帧推理时间 | 推理后端 |
|------|----------|-------------|---------|
| YOLOv8n (检测) | 640x640 | ~10-15ms | CoreML / ANE |
| SCRFD (人脸) | 640x640 | ~8-12ms | onnxruntime-silicon (CoreML) |
| ArcFace (识别) | 112x112 | ~3-5ms | onnxruntime-silicon (CoreML) |
| YOLOv8n-pose | 640x640 | ~12-18ms | CoreML / ANE |
| **合计 (串行)** | - | **~35-50ms/帧** | |

### 10.2 单路摄像头分析吞吐

- 每秒 1 帧，每帧推理 ~40ms → 1 秒录像分析耗时 ~40ms
- 理论加速比: ~25x（1 小时录像约 2-3 分钟分析完成）
- 4 路摄像头 24 小时录像: 约 10-15 分钟分析时间（串行）

### 10.3 存储估算

- 数据库: 1 路摄像头 30 天，约 2.6M 帧，约 200MB
- 缩略图: 每张 ~10KB JPEG，约 26GB（可配置保留策略压缩）
- 建议: 缩略图保留 30 天，事件截图保留 90 天

## 11. 风险与缓解

| 风险 | 影响 | 概率 | 缓解措施 |
|------|------|------|----------|
| Python sidecar 进程异常退出 | 高 | 低 | Go 自动重启机制，最多 3 次 |
| onnxruntime-silicon CoreML 兼容性 | 高 | 低 | 进入 GPU-only 阻塞状态，拒绝分析任务并暴露明确错误 |
| NAS CUDA 镜像 CUDA/cuDNN/ORT 版本不匹配 | 高 | 中 | 使用 CUDA 专用 requirements 与启动前自检；失败时阻塞分析，不创建慢速 CPU 任务 |
| DSM Compose 忽略 `runtime: nvidia` | 高 | 低 | 文档保留手动 `/dev/nvidia*` 透传备用方案，并通过 `check_cuda_runtime.py` 验证 |
| 离线 NAS 首次启动尝试下载模型或依赖 | 高 | 低 | 镜像内置模型和依赖，设置 `AICAM_OFFLINE=1`，缺模型时直接失败并报告缺失文件 |
| qt5 incompatibility: ultralytics 不需要 GUI | 低 | 低 | 设置 YOLO_VERBOSE=0，禁用 GUI |
| macOS 文件系统权限 | 中 | 低 | 配置文档明确读写路径 |
| Sidecar 通信延迟 | 中 | 低 | 支持 Unix Domain Socket 降低延迟 |
| 人脸识别准确率不足 | 中 | 低 | 允许用户手动标注纠正，反馈到聚类 |
| 危险动作误报过多 | 中 | 高 | 可调节阈值，用户标记误报反馈 |
| NAS 移植时 CUDA 替代 CoreML | 高 | 中 | sidecar 层抽象推理后端，切换后端不影响 Go 逻辑 |

## 12. 开发环境

### 12.1 前置依赖

```bash
# macOS 前提
xcode-select --install  # 包含 Metal 框架
brew install ffmpeg
brew install go

# Python 虚拟环境（推荐 Python 3.11）
python3.11 -m venv pyserver/venv
source pyserver/venv/bin/activate
pip install -r pyserver/requirements.txt
```

### 12.2 Go 依赖清单

```
module github.com/user/aicam

go 1.21

require (
    github.com/go-chi/chi/v5     # 轻量 HTTP router
    gopkg.in/yaml.v3              # YAML 配置解析
    modernc.org/sqlite            # 纯 Go SQLite 驱动
)
```

### 12.3 本地开发

```bash
# 启动 Python sidecar（开发模式）
cd pyserver && source venv/bin/activate && python server.py

# Go 后端
go run . -config config.yaml

# React 前端（开发模式）
cd web && npm run dev
```

### 12.4 构建产物

```
$ go build -o aicam .
$ ls -lh aicam
-rwxr-xr-x 1 ted staff 15M Jun  9 12:00 aicam
```

## 13. 后续版本规划

| 版本 | 内容 |
|------|------|
| v1.0 | 完整测试 + Docker 容器化部署 |
| v1.1 | 实时 RTSP 流分析 + 实时报警 |
| v1.2 | 移动端适配 Web UI |
| v1.3 | 多 NAS 节点分布式分析 |
| v2.0 | 接入本地 LLM 做自然语言视频问答 |
