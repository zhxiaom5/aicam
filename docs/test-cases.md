# AiCam 测试用例文档

> 版本: v0.1 | 日期: 2026-06-09 | 状态: Draft（Mac M5 + Python sidecar 修订版）

## 追踪约定

- 每个 TC 关联一个或多个 FEAT，标注所属测试层级
- 状态: [x] 已实现 [~] 部分实现 [ ] 未实现
- 功能完成后必须保证所有关联 TC 100% 通过

---

## TC-001: 系统状态接口 [x]

- **关联**: FEAT-009
- **层级**: 集成测试
- **前置条件**: 数据库已初始化，有种子数据
- **步骤**:
  1. GET /api/system/status
  2. 解析 JSON 响应
- **期望结果**: 返回 cameras_total > 0, total_events > 0, 所有字段类型正确
- **覆盖风险**: API 可用性、JSON 序列化正确性
- **实现**: api_integration_test.go TestSystemStatusEndpoint

## TC-002: 摄像头列表接口 [x]

- **关联**: FEAT-009
- **层级**: 集成测试
- **前置条件**: 数据库有 2 个摄像头种子数据
- **步骤**:
  1. GET /api/system/cameras
  2. 解析 JSON 数组
- **期望结果**: 返回 2 个摄像头
- **覆盖风险**: 数据查询正确性
- **实现**: api_integration_test.go TestGetCamerasEndpoint

## TC-003: 人物列表接口 [x]

- **关联**: FEAT-010
- **层级**: 集成测试
- **前置条件**: 数据库有 3 个人物种子数据
- **步骤**:
  1. GET /api/persons
  2. 解析 JSON 数组
- **期望结果**: 返回 3 个人物
- **覆盖风险**: 人物查询正确性
- **实现**: api_integration_test.go TestGetPersonsEndpoint

## TC-004: 人物分类筛选 [x]

- **关联**: FEAT-010
- **层级**: 集成测试
- **前置条件**: 数据库有 child 类别人物
- **步骤**:
  1. GET /api/persons?category=child
  2. 解析 JSON 数组
- **期望结果**: 过滤结果正确
- **覆盖风险**: 查询参数过滤正确性
- **实现**: api_integration_test.go TestPersonsFilterByCategory

## TC-005: 事件列表接口 [x]

- **关联**: FEAT-008
- **层级**: 集成测试
- **前置条件**: 数据库有 2 个事件种子数据
- **步骤**:
  1. GET /api/search/events
  2. 解析 JSON 数组
- **期望结果**: 返回 2 个事件
- **覆盖风险**: 事件查询正确性
- **实现**: api_integration_test.go TestGetEventsEndpoint

## TC-006: 重新扫描触发接口 [x]

- **关联**: FEAT-009
- **层级**: 集成测试
- **前置条件**: 数据库已初始化
- **步骤**:
  1. POST /api/system/rescan
  2. 解析 JSON 响应
- **期望结果**: status 为 ok
- **覆盖风险**: POST 路由可用性
- **实现**: api_integration_test.go TestRescanEndpoint

## TC-007: 更新人物接口 [x]

- **关联**: FEAT-010
- **层级**: 集成测试
- **前置条件**: 数据库有人物 id=1
- **步骤**:
  1. PUT /api/persons/1
  2. 解析 JSON 响应
- **期望结果**: status 为 ok
- **覆盖风险**: PUT 路由可用性
- **实现**: api_integration_test.go TestUpdatePersonEndpoint

---

## TC-008: @TimeLapse 目录扫描 [ ]

- **关联**: FEAT-001
- **层级**: 集成测试
- **前置条件**: `@TimeLapse/` 目录存在且有摄像头子目录
- **步骤**:
  1. 调用 ScannerWorker.Scan("/Users/ted/mnt/disk_for_cam/@TimeLapse")
  2. 检查返回的摄像头列表和录像文件列表
- **期望结果**: 发现 8 个摄像头子目录，忽略 @SSRECMETA，正确解析录像文件名
- **覆盖风险**: 目录发现、目录排除、文件过滤

## TC-009: 录像文件名解析 [ ]

- **关联**: FEAT-001
- **层级**: 单元测试
- **前置条件**: 摄像头子目录 + AM/PM 格式文件名
- **步骤**:
  1. 输入文件名 "正常-梅州摄像头1-20251025-231609-1761405369.mp4"
  2. 解析摄像头名、日期、时间、随机 ID
- **期望结果**: camera_name="正常-梅州摄像头1", date=2025-10-25, time=23:16:09
- **覆盖风险**: 文件名解析正则正确性

## TC-010: 录像文件名解析—无摄像头名前缀 [ ]

- **关联**: FEAT-001
- **层级**: 单元测试
- **前置条件**: 录像文件中不包含摄像头名前缀
- **步骤**:
  1. 输入变体文件名（如简短格式）
  2. 尝试解析
- **期望结果**: 回退到父目录名作为摄像头名，或返回解析错误
- **覆盖风险**: 文件名格式变化时的降级行为

## TC-011: Python sidecar 启动与健康检查 [ ]

- **关联**: FEAT-001
- **层级**: 集成测试
- **前置条件**: Python 3.11 + pyserver/venv 已安装
- **步骤**:
  1. Go 主进程启动 pyserver
  2. 轮询 GET /status
- **期望结果**: 返回真实设备状态，至少包含 ready/gpu/mode/models/error；GPU-only 正常时 ready=true 且 gpu=true
- **覆盖风险**: sidecar 启动、就绪检测、自动重试

## TC-012: Python sidecar 意外退出自动重启 [ ]

- **关联**: FEAT-001
- **层级**: 集成测试
- **前置条件**: Python sidecar 正在运行
- **步骤**:
  1. 手动 kill Python sidecar 进程
  2. 观察 Go 主进程行为
- **期望结果**: Go 自动重启 sidecar（最多 3 次），恢复后 health check 通过
- **覆盖风险**: sidecar 崩溃恢复

## TC-013: Python sidecar 人形检测推理 [ ]

- **关联**: FEAT-001
- **层级**: 推理测试
- **前置条件**: Python sidecar 运行中，YOLOv8n 模型已加载
- **步骤**:
  1. 发送包含人物的 JPEG 帧到 POST /detect
  2. 解析响应 JSON
- **期望结果**: 返回至少 1 个 person_detection，confidence > 0.5
- **覆盖风险**: 人形检测推理正确性、CoreML 后端路径

## TC-014: Python sidecar 人脸检测推理 [ ]

- **关联**: FEAT-001
- **层级**: 推理测试
- **前置条件**: Python sidecar 运行中，SCRFD 模型已加载
- **步骤**:
  1. 发送包含人脸的 JPEG 帧到 POST /detect
  2. 检查 face 结果
- **期望结果**: 返回至少 1 个 face_detection，包含 bbox + keypoints
- **覆盖风险**: 人脸检测推理正确性

## TC-015: Python sidecar 人脸特征提取 [ ]

- **关联**: FEAT-001, FEAT-002
- **层级**: 推理测试
- **前置条件**: Python sidecar 运行中，ArcFace 模型已加载
- **步骤**:
  1. 发送人脸裁剪 JPEG 到 POST /recognize
  2. 检查 embedding 长度
- **期望结果**: 返回 512 维 float32 数组
- **覆盖风险**: ArcFace 特征提取正确性

## TC-016: 同人特征匹配 [ ]

- **关联**: FEAT-001, FEAT-002
- **层级**: 推理测试
- **前置条件**: 同一人的两张不同人脸图像
- **步骤**:
  1. 对两张图像分别调用 POST /recognize
  2. Go 端计算余弦相似度
- **期望结果**: 余弦相似度 > 0.6
- **覆盖风险**: 人脸识别人物匹配正确性

## TC-017: 不同人物特征区分 [ ]

- **关联**: FEAT-001, FEAT-002
- **层级**: 推理测试
- **前置条件**: 两个不同人的人脸图像
- **步骤**:
  1. 对两张图像分别调用 POST /recognize
  2. Go 端计算余弦相似度
- **期望结果**: 余弦相似度 < 0.4
- **覆盖风险**: 人脸识别区分能力

## TC-018: 空帧输入不崩溃 [ ]

- **关联**: FEAT-001
- **层级**: 推理测试
- **前置条件**: Python sidecar 运行中
- **步骤**:
  1. 发送纯色无内容 JPEG 到 POST /detect
- **期望结果**: 返回空列表，不报错
- **覆盖风险**: 空帧边界条件

## TC-019: GPU/Metal 不可用阻塞 [ ]

- **关联**: FEAT-001
- **层级**: 推理测试
- **前置条件**: 模拟 Metal 不可用环境（如 GPU 被占用）
- **步骤**:
  1. 在 sidecar 中禁用 Metal EP
  2. 轮询 GET /status
  3. 触发一次分析任务或重扫
- **期望结果**: /status 返回 gpu=false、ready=false 与明确 error；分析任务被拒绝或直接标记 error，不允许 CPU 回退继续执行
- **覆盖风险**: GPU-only 门禁失效、静默回退到 CPU

## TC-GPU-011: PersonDetector CoreML 主路径加载 [ ]

- **关联**: FEAT-001, FEAT-012
- **层级**: 推理测试
- **前置条件**: `yolov8n.onnx` 已准备，Apple Silicon CoreML 可用
- **步骤**:
  1. 初始化 `PersonDetector`
  2. 触发模型预热和状态查询
- **期望结果**: `status.ready=true`、`status.gpu=true`、`mode=coreml`；若整个 session 为 CPU 则判失败
- **覆盖风险**: YOLO 人形检测仍停留在 `.pt + mps` 路径、CoreML session 未真正建立

## TC-GPU-012: PoseEstimator CoreML 主路径加载 [ ]

- **关联**: FEAT-001, FEAT-012
- **层级**: 推理测试
- **前置条件**: `yolov8n-pose.onnx` 已准备，Apple Silicon CoreML 可用
- **步骤**:
  1. 初始化 `PoseEstimator`
  2. 触发模型预热和状态查询
- **期望结果**: `status.ready=true`、`status.gpu=true`、`mode=coreml`；若整个 session 为 CPU 则判失败
- **覆盖风险**: YOLO 姿态估计未切换到 ONNX/CoreML

## TC-GPU-013: SCRFD / ArcFace CoreML 状态判定不过度误伤 [ ]

- **关联**: FEAT-001, FEAT-012
- **层级**: 推理测试
- **前置条件**: `det_500m.onnx`、`w600k_mbf.onnx` 已准备
- **步骤**:
  1. 初始化 `FaceDetector` 与 `FaceRecognizer`
  2. 查询模型状态
- **期望结果**: 允许 ORT 辅助 CPU 节点存在，但只要主 session 仍为 CoreML 即判定为 ready/gpu
- **覆盖风险**: Apple Silicon 上 ORT provider 列表包含 CPU 时被误判为 GPU 不可用

## TC-GPU-014: sidecar /status 真实返回四模型状态 [ ]

- **关联**: FEAT-001, FEAT-012
- **层级**: 集成测试
- **前置条件**: sidecar 已启动
- **步骤**:
  1. 调用 `GET /status`
  2. 检查整体 `ready/gpu/mode/error`
  3. 检查 `models` 中四个模型状态
- **期望结果**: 返回真实状态；首个阻塞错误可直接定位到具体模型
- **覆盖风险**: sidecar 只返回笼统健康状态，无法定位 GPU-only 阻塞根因

## TC-GPU-015: GPU 不可用时重扫拒绝创建分析任务 [ ]

- **关联**: FEAT-001, FEAT-012
- **层级**: 集成测试
- **前置条件**: sidecar `ready=false` 或 `gpu=false`
- **步骤**:
  1. 调用 `POST /api/system/rescan`
  2. 检查 HTTP 状态与返回体
- **期望结果**: 返回明确 GPU-only 错误，不创建可执行分析任务
- **覆盖风险**: 重扫入口绕过 GPU-only 门禁，继续堆积慢任务

## TC-GPU-016: Scheduler 遇到 GPU-only 阻断快速失败 [ ]

- **关联**: FEAT-001, FEAT-012
- **层级**: 集成测试
- **前置条件**: 已存在待执行 `analysis_tasks`
- **步骤**:
  1. 模拟 sidecar GPU 不可用
  2. 启动 Scheduler 消费任务
- **期望结果**: 任务被标记为 `error`，并写入明确 `GPU-only mode: ...` 错误；不得长时间停留在 `processing`
- **覆盖风险**: 任务队列假运行、CPU 慢跑、页面误显示为分析中

## TC-FACE-017: SCRFD 预处理、CoreML 输出与坐标解码正确 [ ]

- **关联**: FEAT-001
- **层级**: 单元测试
- **前置条件**: 构造非正方形输入帧，并模拟 SCRFD 在 640x640 预处理输入上的输出
- **步骤**:
  1. 对原始帧执行预处理，确认使用 insightface 的 BGR->RGB 与 `(pixel - 127.5) / 128.0` 归一化
  2. 分别用 `(1, N, C)` 与 CoreML 常见 `(N, C)` 模拟输出执行后处理
  3. 检查 bbox/keypoints distance 已按 stride 放大，并按输出行数兼容每网格 2 个 anchor
  4. 检查 bbox 和关键点是否被准确映射回原始帧坐标
- **期望结果**: 回写后的 bbox / keypoints 与预期原始坐标一致，不因归一化、输出维度、stride 或 anchor 数错误造成漏检和系统性偏移
- **覆盖风险**: 远景小人脸因 SCRFD 输入/输出语义不一致导致肉眼可见人脸检出为 0，或框偏移导致后续裁脸失败

## TC-FACE-018: 人形 ROI 二次补检提升远景人脸召回 [ ]

- **关联**: FEAT-001
- **层级**: 单元测试
- **前置条件**: 构造包含人形检测框的场景，模拟全帧人脸检测为空、ROI 人脸检测有命中
- **步骤**:
  1. 先执行全帧人脸检测
  2. 对人形头肩 ROI 执行二次补检并映射回原图
  3. 合并全帧与 ROI 结果
- **期望结果**: 最终结果包含 ROI 检出的远景人脸，且坐标落在原图对应人形框头肩区域
- **覆盖风险**: 远景监控里全帧人脸过小导致完全漏检

---

## 人脸管理 / 人形管理 / 双模式检索专项

## TC-BODY-019: body_identities 迁移兼容空库与已有库 [ ]

- **关联**: FEAT-004, FEAT-013
- **层级**: 集成测试
- **前置条件**: 分别准备空库与已有 `persons/detections/video_files` 的旧库
- **步骤**:
  1. 启动数据库迁移
  2. 检查 `body_identities` 表和 `detections.body_identity_id/body_embedding/body_match_confidence`
- **期望结果**: 迁移可重复执行，不破坏旧数据
- **覆盖风险**: 线上库升级失败、旧数据丢失

## TC-BODY-020: 人形 embedding 写入与读取 [ ]

- **关联**: FEAT-004, FEAT-013
- **层级**: 单元测试
- **前置条件**: 已有 1 条 `detection_type='person'` 检测
- **步骤**:
  1. 写入 `body_embedding`
  2. 回读并校验长度与内容
- **期望结果**: embedding 以 BLOB 形式稳定存取
- **覆盖风险**: embedding 序列化错误

## TC-BODY-021: 人形候选身份列表接口 [ ]

- **关联**: FEAT-013
- **层级**: 集成测试
- **前置条件**: 数据库存在多个 `body_identities`
- **步骤**:
  1. GET `/api/bodies`
  2. 按 category 过滤
- **期望结果**: 返回真实候选身份、出现次数、关联状态与关联人脸信息
- **覆盖风险**: 人形管理页数据源缺失或字段不完整

## TC-BODY-022: 人形候选身份编辑与合并 [ ]

- **关联**: FEAT-013
- **层级**: 集成测试
- **前置条件**: 至少 2 个 `body_identities`
- **步骤**:
  1. PUT `/api/bodies/{id}`
  2. POST `/api/bodies/merge`
- **期望结果**: 标签/分类更新成功，合并后检测记录重挂载到目标身份
- **覆盖风险**: 合并后出现悬挂 detection

## TC-BODY-023: 人形身份绑定与解绑人脸身份 [ ]

- **关联**: FEAT-002, FEAT-013
- **层级**: 集成测试
- **前置条件**: 存在 1 个人脸身份和 1 个人形身份
- **步骤**:
  1. POST `/api/bodies/{id}/link-face`
  2. GET `/api/bodies`
  3. POST `/api/bodies/{id}/unlink-face`
- **期望结果**: 绑定后 `link_status=confirmed`，解绑后恢复 `unlinked`
- **覆盖风险**: 人脸/人形关联关系不一致

## TC-BODY-024: 人形检索接口过滤与分页 [ ]

- **关联**: FEAT-004, FEAT-009
- **层级**: 集成测试
- **前置条件**: 已有带 `body_identity_id` 的 person detections
- **步骤**:
  1. GET `/api/search/bodies?body_id=...`
  2. 追加 `camera_id/date_from/date_to/page/page_size`
- **期望结果**: 结果只返回命中条件的人形检索记录，并带真实 `video_file_id/frame_offset_sec/file_name`
- **覆盖风险**: 双模式检索切到人形后仍然查错表

## TC-BODY-025: BodyRecognizer CoreML 主路径加载 [ ]

- **关联**: FEAT-004, FEAT-013
- **层级**: 推理测试
- **前置条件**: `osnet_x0_25_msmt17.onnx` 已准备
- **步骤**:
  1. 初始化 `BodyRecognizer`
  2. 触发预热并查询 `/status`
- **期望结果**: `models.body_recognizer.ready=true` 且主 provider 为 `CoreMLExecutionProvider`
- **覆盖风险**: 人形 ReID 静默回退 CPU

## TC-BODY-026: 空 crop / 过小 bbox / 低置信 bbox 不崩溃 [ ]

- **关联**: FEAT-004, FEAT-013
- **层级**: 推理测试
- **前置条件**: sidecar 可用
- **步骤**:
  1. 输入空白 crop
  2. 输入高度 `< 80px` 的 bbox
  3. 输入置信度 `< 0.45` 的 bbox
- **期望结果**: 返回空 embedding 或被上游跳过，不崩溃、不污染聚类
- **覆盖风险**: 远景/噪声框导致任务失败

## TC-BODY-027: 导航与页面拆分 [ ]

- **关联**: FEAT-010, FEAT-013
- **层级**: 前端测试
- **前置条件**: 前端应用启动
- **步骤**:
  1. 检查侧边导航
  2. 打开 `/persons`
  3. 打开 `/bodies`
- **期望结果**: 同时存在“人脸管理”和“人形管理”；原“人物管理”文案已移除
- **覆盖风险**: 页面命名与功能语义继续混淆

## TC-BODY-028: 录像检索双模式切换 [ ]

- **关联**: FEAT-003, FEAT-004, FEAT-009
- **层级**: 前端测试
- **前置条件**: mock 或真实 API 提供 face/body 两套返回
- **步骤**:
  1. 打开 `/search`
  2. 切换 `人脸搜索`
  3. 切换 `人形搜索`
- **期望结果**: 切换后调用不同 API、不同身份下拉源、不同详情文案
- **覆盖风险**: UI 虽有切换但仍只调用人脸接口

## TC-E2E-066: 人形管理真实空状态或真实候选身份 [ ]

- **关联**: FEAT-013
- **层级**: 端到端测试
- **前置条件**: 使用真实目录完成至少 1 次补扫
- **步骤**:
  1. 浏览器进入 `/bodies`
  2. 观察候选身份列表或空状态
- **期望结果**: 页面展示真实候选身份；若没有结果，则展示真实空状态，不得有 mock 占位卡片
- **覆盖风险**: 页面仍混入假数据

## TC-E2E-067: 人形绑定人脸后在人形检索中可见 [ ]

- **关联**: FEAT-004, FEAT-009, FEAT-013
- **层级**: 端到端测试
- **前置条件**: 已存在至少 1 个可管理的人形候选和 1 个人脸身份
- **步骤**:
  1. 在 `/bodies` 绑定某个人形候选到某个人脸身份
  2. 进入 `/search` 切到 `人形搜索`
  3. 选择该人形身份并播放结果
- **期望结果**: 检索结果展示关联人脸信息并可播放真实视频
- **覆盖风险**: 管理动作未真正影响检索链路

## TC-FACE-019: 全帧与 ROI 人脸结果去重 [ ]

- **关联**: FEAT-001
- **层级**: 单元测试
- **前置条件**: 模拟同一张脸同时被全帧和 ROI 检出，IoU 高于阈值
- **步骤**:
  1. 生成一组全帧 detections 与一组 ROI detections
  2. 执行合并去重
- **期望结果**: 只保留 1 条最终结果，优先保留置信度更高的检测
- **覆盖风险**: 远景补检后重复入库，导致人脸数虚高和人物聚类污染

## TC-FACE-020: 山东老家天井2 远景视频真实补扫后有人脸入库 [ ]

- **关联**: FEAT-001, FEAT-012
- **层级**: 端到端测试
- **前置条件**: 真实目录 `/Users/ted/mnt/disk_for_cam/@TimeLapse/山东老家天井2` 可读，GPU-only sidecar 已就绪
- **步骤**:
  1. 在系统设置中保存真实录像目录并扫描摄像头
  2. 仅选择 `山东老家天井2` 的单个真实日期目录执行历史补扫
  3. 等待任务完成后检查任务管理、录像检索和数据库统计
- **期望结果**: 至少产生真实 `video_files` 和 `analysis_tasks`；若视频中存在可见远景人脸，则 `detections` 中出现 `face` 记录；若未命中，也必须能看到真实任务结果而非 mock
- **覆盖风险**: 实际远景视频链路只产出人形不产出人脸，前端页面仍显示空白或假数据

## TC-FACE-021: ROI 补检使用 head_focus / upper_body 双搜索窗 [ ]

- **关联**: FEAT-001, FEAT-002
- **层级**: 推理测试
- **前置条件**: 构造单个人形 bbox，顶部头肩区域可容纳远景小脸
- **步骤**:
  1. 调用 ROI 搜索窗生成逻辑
  2. 检查返回的搜索区域类型和覆盖范围
- **期望结果**: 至少生成 `head_focus` 与 `upper_body` 两类 ROI，且都限制在原图边界内
- **覆盖风险**: 补检窗过少或过宽，导致远景召回不足或误检飙升

## TC-FACE-022: 人脸缩略图回写人物与检索结果 [ ]

- **关联**: FEAT-002, FEAT-003, FEAT-010
- **层级**: 集成测试
- **前置条件**: 已存在 1 条成功的人脸 detection 与对应 person
- **步骤**:
  1. 写入带 `thumbnail_path` 的 face detection
  2. 若 `persons.thumbnail_path` 为空，则执行人物回填
  3. 查询 `/api/persons` 与 `/api/search/faces`
- **期望结果**: 人脸管理和人脸检索均能拿到真实缩略图路径
- **覆盖风险**: 页面有真实人脸结果但长期只有默认图标

## TC-BODY-029: 人形缩略图回写候选身份与检索结果 [ ]

- **关联**: FEAT-004, FEAT-013
- **层级**: 集成测试
- **前置条件**: 已存在 1 条成功的人形 detection 与对应 `body_identity`
- **步骤**:
  1. 写入带 `thumbnail_path` 的 person detection
  2. 若 `body_identities.thumbnail_path` 为空，则执行候选身份回填
  3. 查询 `/api/bodies` 与 `/api/search/bodies`
- **期望结果**: 人形管理和人形检索均能拿到真实缩略图路径
- **覆盖风险**: 人形结果真实入库但前端长期只显示图标占位

## TC-UI-029: 人脸管理 / 人形管理展示真实代表图 [ ]

- **关联**: FEAT-010, FEAT-013
- **层级**: 前端测试
- **前置条件**: API 返回带 `thumbnail_path` 的人脸和人形数据
- **步骤**:
  1. 打开 `/persons`
  2. 打开 `/bodies`
- **期望结果**: 卡片优先渲染真实缩略图；仅在无图时回退图标占位
- **覆盖风险**: 数据存在但 UI 未消费图片字段

## TC-020: 人脸聚类正确性 [ ]

- **关联**: FEAT-002
- **层级**: 单元测试
- **前置条件**: 有 10 个模拟特征向量（5 个相似簇 + 5 个噪声）
- **步骤**:
  1. 调用 DBSCAN 聚类（eps=0.4, min_samples=3）
- **期望结果**: 5 个相似向量归入同一簇，噪声点标记为 -1
- **覆盖风险**: 聚类算法正确性

## TC-021: 人脸检索查询 [ ]

- **关联**: FEAT-003
- **层级**: 集成测试
- **前置条件**: 数据库有检测结果关联到 person_id=1
- **步骤**:
  1. GET /api/search/faces?person_id=1
  2. 检查返回结果
- **期望结果**: 返回该人物的检测记录，包含 camera_name、timestamp、frame_offset_sec、confidence
- **覆盖风险**: 人脸检索端到端查询

## TC-022: 人脸检索分页 [ ]

- **关联**: FEAT-003
- **层级**: 集成测试
- **前置条件**: 数据库有 100+ 条检测结果
- **步骤**:
  1. GET /api/search/faces?person_id=1&page=1&page_size=20
  2. GET /api/search/faces?person_id=1&page=2&page_size=20
- **期望结果**: 两页结果不重叠，total 正确
- **覆盖风险**: 分页逻辑正确性

## TC-022A: 录像检索结果可播放真实视频 [ ]

- **关联**: FEAT-003, FEAT-009
- **层级**: 集成测试
- **前置条件**: 数据库中存在可播放的 `video_files` 记录，检索结果包含 `video_file_id` 与 `frame_offset_sec`
- **步骤**:
  1. 调用 `GET /api/search/faces` 或进入录像检索页拿到一条结果
  2. 请求 `GET /api/videos/{id}/stream`
  3. 使用支持 `Range` 的浏览器播放器加载并跳转到 `frame_offset_sec`
- **期望结果**: 返回真实 `video/mp4` 内容；浏览器可正常解码并显示视频画面，不是仅进度条变化的黑屏占位
- **覆盖风险**: 检索页点击后仍是 mock 播放器、后端未提供视频流、Range 不可用导致无法 seek

## TC-022B: 人物页解释性空状态 [ ]

- **关联**: FEAT-010
- **层级**: 前端测试
- **前置条件**: `/api/persons` 返回空数组，`/api/system/status` 返回已存在 `total_person_detections > 0` 且 `total_faces_detected = 0`
- **步骤**:
  1. 打开人物管理页
  2. 等待页面加载完成
- **期望结果**: 页面明确展示“任务已跑过，但尚无人脸入库”的解释性空状态；不得误导为系统完全未分析
- **覆盖风险**: 用户把真实的“人脸结果为 0”误判成任务没跑、页面坏掉或接口未接通

## TC-023: 危险区域进入判定 [ ]

- **关联**: FEAT-007
- **层级**: 单元测试
- **前置条件**: 定义多边形区域 [[0,0],[100,0],[100,100],[0,100]]，人物中心点 (50,50)
- **步骤**:
  1. 调用规则引擎判定
- **期望结果**: 判定为进入危险区域
- **覆盖风险**: 点在多边形内算法

## TC-024: 危险区域未进入判定 [ ]

- **关联**: FEAT-007
- **层级**: 单元测试
- **前置条件**: 同上多边形，人物中心点 (200,200)
- **步骤**:
  1. 调用规则引擎判定
- **期望结果**: 判定为未进入
- **覆盖风险**: 点在多边形外算法

## TC-025: 攀爬判定 [ ]

- **关联**: FEAT-007
- **层级**: 单元测试
- **前置条件**: 姿态关键点肩部 Y < 画面 30%，持续 4 秒
- **步骤**:
  1. 输入连续 4 帧姿态数据（肩部 Y 均在 20% 处）
  2. 调用规则引擎
- **期望结果**: 触发 climbing 事件
- **覆盖风险**: 攀爬规则触发条件

## TC-026: 攀爬误报排除 [ ]

- **关联**: FEAT-007
- **层级**: 单元测试
- **前置条件**: 姿态关键点肩部 Y < 30%，但仅持续 2 秒
- **步骤**:
  1. 输入连续 2 帧姿态数据
  2. 调用规则引擎
- **期望结果**: 不触发事件
- **覆盖风险**: 攀爬规则持续时间阈值

## TC-027: 跌倒判定 [ ]

- **关联**: FEAT-007
- **层级**: 单元测试
- **前置条件**: 人形宽高比 > 1.5，髋部 Y > 80%，持续 6 秒
- **步骤**:
  1. 输入连续帧检测数据
  2. 调用规则引擎
- **期望结果**: 触发 fall 事件
- **覆盖风险**: 跌倒规则触发条件

## TC-028: 长时间静止判定 [ ]

- **关联**: FEAT-007
- **层级**: 单元测试
- **前置条件**: 人物中心点连续 31 秒移动 < 阈值
- **步骤**:
  1. 输入连续帧检测数据
  2. 调用规则引擎
- **期望结果**: 触发 still 事件
- **覆盖风险**: 静止规则触发条件

## TC-029: 孩子独自出现判定 [ ]

- **关联**: FEAT-007
- **层级**: 单元测试
- **前置条件**: 画面中仅检测到 child 类别，无 family
- **步骤**:
  1. 输入检测结果（仅 child 人物）
  2. 调用规则引擎
- **期望结果**: 触发 child_alone 事件
- **覆盖风险**: 独自出现规则

## TC-030: 陌生人靠近孩子判定 [ ]

- **关联**: FEAT-007
- **层级**: 单元测试
- **前置条件**: child 人脸框与 stranger 人脸框中心距离 < 画面宽度 15%
- **步骤**:
  1. 输入同时包含 child 和 stranger 的检测结果
  2. 调用规则引擎
- **期望结果**: 触发 stranger_near_child 事件
- **覆盖风险**: 陌生人靠近规则

## TC-031: 事件合并逻辑 [ ]

- **关联**: FEAT-007
- **层级**: 单元测试
- **前置条件**: 连续 5 帧触发同一危险类型
- **步骤**:
  1. 输入连续帧
  2. 调用规则引擎
- **期望结果**: 生成 1 个事件（而非 5 个），start_time 和 end_time 覆盖整个时间段
- **覆盖风险**: 连续事件合并

## TC-032: 数据库迁移空库执行 [ ]

- **关联**: 基础设施
- **层级**: 集成测试
- **前置条件**: 空 SQLite 数据库
- **步骤**:
  1. 调用 db.Open(":memory:")
  2. 查询 sqlite_master
- **期望结果**: 7 张表全部创建成功
- **覆盖风险**: Schema 迁移正确性

## TC-033: 断点续传 [ ]

- **关联**: FEAT-001
- **层级**: 集成测试
- **前置条件**: video_files 表有一条记录 last_analyzed_offset=120（已分析 120 秒）
- **步骤**:
  1. 重新启动分析任务
  2. 检查 ffmpeg 调用参数
- **期望结果**: ffmpeg 从 120 秒处开始抽帧
- **覆盖风险**: 断点续传正确性

## TC-034: 录像文件不存在处理 [ ]

- **关联**: FEAT-001
- **层级**: 集成测试
- **前置条件**: video_files 表有一条记录指向不存在的文件
- **步骤**:
  1. ScannerWorker 尝试分析该文件
- **期望结果**: 标记 status=error，记录 error_message，不崩溃
- **覆盖风险**: 文件缺失的优雅处理

## TC-035: 摘要生成内容完整性 [x]

- **关联**: FEAT-005
- **层级**: 集成测试
- **前置条件**: 数据库有指定日期的检测和事件数据（3 个摄像头、各有多条 detections 和 events）
- **步骤**:
  1. 调用 SummaryWorker.GenerateForDate("2026-06-09")
  2. 查询 summaries 表
  3. GET /api/summaries?date=2026-06-09
- **期望结果**:
  - summaries 表插入 3 条记录（每个摄像头一条 + 可能一条汇总）
  - 每条 summary 的 content JSON 包含:
    - persons: 该摄像头当日出现的人物列表（含 label、category、time_ranges）
    - event_count: 事件数量
    - activity_count: 检测帧数
  - API 返回的 JSON 可正确解析
- **覆盖风险**: 摘要聚合逻辑正确性、多摄像头汇总、API 序列化

## TC-036: Sidecar HTTP 通信超时处理 [ ]

- **关联**: FEAT-001
- **层级**: 集成测试
- **前置条件**: Python sidecar 运行中
- **步骤**:
  1. 发送大量数据或延迟响应
- **期望结果**: Go 端按配置超时处理，不阻塞
- **覆盖风险**: sidecar 通信超时

## TC-037: Python 依赖缺失安装 [ ]

- **关联**: FEAT-001
- **层级**: 集成测试
- **前置条件**: pyserver/venv 不存在
- **步骤**:
  1. Go 主进程启动 sidecar
- **期望结果**: 自动执行 venv 创建 + pip install，sidecar 正常就绪
- **覆盖风险**: sidecar 自动环境安装

## TC-038: 前端检索页筛选交互 [ ]

- **关联**: FEAT-009
- **层级**: E2E 测试
- **前置条件**: 前后端均运行
- **步骤**:
  1. 打开检索页
  2. 选择人物筛选
  3. 选择摄像头筛选
  4. 设置日期范围
  5. 切换网格/列表视图
  6. 点击结果查看播放器
- **期望结果**: 筛选结果正确过滤，播放器面板显示检测详情
- **覆盖风险**: 前端检索完整交互流程

## TC-039: 前端人物管理合并交互 [ ]

- **关联**: FEAT-010
- **层级**: E2E 测试
- **前置条件**: 前后端均运行
- **步骤**:
  1. 打开人物管理页
  2. 勾选 2 个人物
  3. 点击合并按钮
  4. 确认合并
- **期望结果**: 合并弹窗正确显示，确认后人物列表更新
- **覆盖风险**: 合并交互流程

## TC-040: 前端设置页保存 [ ]

- **关联**: FEAT-012
- **层级**: E2E 测试
- **前置条件**: 前后端均运行
- **步骤**:
  1. 打开设置页
  2. 修改抽帧频率
  3. 点击保存
- **期望结果**: 显示已保存状态
- **覆盖风险**: 设置保存交互

## TC-049: 多录像目录设置读写 [ ]

- **关联**: FEAT-012
- **层级**: 集成测试
- **前置条件**: 空数据库或仅存在旧 `video_root` 默认配置
- **步骤**:
  1. PUT /api/settings 保存 2 个 `video_roots`
  2. GET /api/settings
- **期望结果**: 返回完整 `video_roots` 数组，包含 `id/name/path/enabled/watch_enabled/last_scan_at/last_error`
- **覆盖风险**: 多目录配置持久化、旧配置兼容迁移

## TC-050: 录像目录路径校验 [ ]

- **关联**: FEAT-012
- **层级**: 集成测试
- **前置条件**: 准备存在目录、普通文件路径和不存在路径
- **步骤**:
  1. POST /api/system/validate-path 提交存在目录
  2. POST /api/system/validate-path 提交普通文件
  3. POST /api/system/validate-path 提交不存在路径
- **期望结果**: 分别返回可读目录成功、非目录失败、不存在失败
- **覆盖风险**: 错误路径误保存、无效目录进入扫描链路

## TC-051: 多目录历史补扫描候选识别 [ ]

- **关联**: FEAT-012
- **层级**: 集成测试
- **前置条件**: 两个临时录像根目录，各自含摄像头目录和 `YYYYMMDDAM/PP` 录像目录
- **步骤**:
  1. 保存两个 `video_roots`
  2. GET /api/system/scan-candidates
- **期望结果**: 返回每个根目录下的摄像头列表和可补扫描日期列表
- **覆盖风险**: 多目录摄像头发现、日期目录识别

## TC-052: 按目录/摄像头/日期执行补扫描 [ ]

- **关联**: FEAT-012
- **层级**: 集成测试
- **前置条件**: 临时录像目录中存在多个摄像头、多个日期目录
- **步骤**:
  1. POST /api/system/rescan，body 带 `root_ids`、`camera_ids`、`dates`、`mode=history`
  2. 查询 cameras、video_files、analysis_tasks
- **期望结果**: 仅目标目录/摄像头/日期的录像被入库并创建分析任务
- **覆盖风险**: 补扫描过滤错误、重复扫描、跨目录串数据

## TC-053: 实时目录监听入库 [ ]

- **关联**: FEAT-012
- **层级**: 集成测试
- **前置条件**: 已保存启用监听的录像目录
- **步骤**:
  1. POST /api/system/watch/start
  2. 在被监听目录中新建日期目录并写入一个新录像文件
  3. GET /api/system/watch/status
  4. 查询 video_files 和 analysis_tasks
- **期望结果**: watcher 识别新文件，待文件稳定后入库并创建分析任务；watch status 返回最近事件
- **覆盖风险**: 监听未生效、半写入文件提前分析、新日期目录未加入监听

## TC-054: E2E 设置页多录像目录管理 [ ]

- **关联**: FEAT-012
- **层级**: E2E 测试
- **前置条件**: Go Server 运行中，可访问临时测试录像目录
- **步骤**:
  1. 打开 /settings
  2. 添加两个录像目录并保存
  3. 校验路径
  4. 扫描识别摄像头
  5. 选择摄像头和日期执行补扫描
  6. 开启实时扫描
- **期望结果**: 页面展示真实目录、摄像头、日期和扫描/监听状态，无硬编码单目录占位文案
- **覆盖风险**: 设置页真实 API 接入、多目录交互链路

---

## TC-055: 山东老家天井2 真实目录候选识别 [ ]

- **关联**: FEAT-012
- **层级**: 集成测试
- **前置条件**: `/Users/ted/mnt/disk_for_cam/@TimeLapse/山东老家天井2` 真实目录存在
- **步骤**:
  1. PUT /api/settings 保存根目录 `/Users/ted/mnt/disk_for_cam/@TimeLapse`
  2. GET /api/system/scan-candidates
- **期望结果**: 返回 `山东老家天井2` 摄像头及其真实日期目录，且不与 `正常-山东老家天井2` 混淆
- **覆盖风险**: 真实目录识别、同源命名摄像头误合并

## TC-056: 山东老家天井2 按日期补扫描 [ ]

- **关联**: FEAT-012
- **层级**: 集成测试
- **前置条件**: 已识别 `山东老家天井2`，选择真实日期目录 `20260321AM`
- **步骤**:
  1. POST /api/system/rescan，body 带目标 `root_ids`、`camera_ids`、`dates=["20260321AM"]`、`mode=history`
  2. 查询 `video_files` 和 `analysis_tasks`
- **期望结果**: 仅 `山东老家天井2` 对应日期录像入库并创建分析任务；重复执行不重复入库
- **覆盖风险**: 真实补扫过滤错误、跨摄像头串数据、重复入库

## TC-057: 山东老家天井2 分析任务真实推进 [ ]

- **关联**: FEAT-001, FEAT-012
- **层级**: 集成测试
- **前置条件**: `山东老家天井2` 已生成 `analysis_tasks`
- **步骤**:
  1. 启动 Scheduler
  2. 轮询任务状态
- **期望结果**: 任务状态从 `pending` 进入 `processing`，最终到 `done` 或带真实错误信息的 `error`
- **覆盖风险**: 任务只建不跑、错误信息被吞掉、状态无法被 UI 轮询

## TC-058: E2E 山东老家天井2 设置页到历史补扫 [ ]

- **关联**: FEAT-012
- **层级**: E2E 测试
- **前置条件**: Go Server 运行中，真实目录可访问
- **步骤**:
  1. 打开 `/settings`
  2. 保存根目录 `/Users/ted/mnt/disk_for_cam/@TimeLapse`
  3. 校验路径
  4. 扫描识别摄像头
  5. 只选择 `山东老家天井2` 和 `20260321AM`
  6. 触发历史补扫描
- **期望结果**: 页面只展示真实目录、真实摄像头、真实日期，并成功触发补扫描
- **覆盖风险**: 设置页仍保留 mock、真实摄像头选择链路断裂

## TC-059: E2E 任务管理真实进度展示 [ ]

- **关联**: FEAT-012
- **层级**: E2E 测试
- **前置条件**: `山东老家天井2` 历史补扫已触发
- **步骤**:
  1. 打开任务管理页
  2. 按摄像头或最新任务查看状态
- **期望结果**: 展示 `analysis_tasks` 的真实状态、对应录像文件和错误信息（如有）
- **覆盖风险**: 前端任务状态伪造、无法追踪真实任务

## TC-060: E2E 录像检索真实结果 [ ]

- **关联**: FEAT-003, FEAT-012
- **层级**: E2E 测试
- **前置条件**: `山东老家天井2` 至少 1 个录像文件已入库
- **步骤**:
  1. 打开 `/search`
  2. 按摄像头选择 `山东老家天井2`
  3. 选择对应日期范围
- **期望结果**: 展示真实录像检索结果；即使暂无人脸，也能返回真实录像记录或真实空状态
- **覆盖风险**: 检索页只能查人物、无法查真实录像

## TC-061: E2E 摘要/人物/事件真实状态 [ ]

- **关联**: FEAT-008, FEAT-010, FEAT-011, FEAT-012
- **层级**: E2E 测试
- **前置条件**: `山东老家天井2` 补扫描任务已实际执行
- **步骤**:
  1. 打开 `/summary`
  2. 打开 `/persons`
  3. 查看最近事件区域或事件相关页面
- **期望结果**: 页面展示真实摘要、真实人物、真实事件；若无数据，则展示真实空状态，不出现 mock 卡片或示例事件
- **覆盖风险**: 页面仍消费假数据、空状态与无数据状态混淆

## TC-062: E2E 仪表盘真实统计回归 [ ]

- **关联**: FEAT-009, FEAT-012
- **层级**: E2E 测试
- **前置条件**: `山东老家天井2` 已触发真实补扫描
- **步骤**:
  1. 打开 `/`
  2. 对比仪表盘卡片、顶部状态条与后端 API 返回
- **期望结果**: 摄像头数、录像索引数、人脸检测数、风险事件数、队列长度等来自真实 API，不再显示硬编码 `23%`、`347`、`1263` 等 mock 统计
- **覆盖风险**: 仪表盘和全局头部仍残留 mock 数据

## TC-063: 中断任务重启后恢复 [ ]

- **关联**: FEAT-001, FEAT-012
- **层级**: 单元/集成测试
- **前置条件**: 数据库中存在 `processing` 状态任务，且对应录像已产生部分检测结果
- **步骤**:
  1. 重启 Scheduler 或调用任务恢复逻辑
  2. 查询 `analysis_tasks`、`video_files`、`detections`
- **期望结果**:
  - `processing` 任务被重置为可继续执行的 `pending`
  - 对应 `video_files.status` 重置
  - 已产生的部分检测结果被清理，避免重复入库
- **覆盖风险**: 服务重启后任务永久卡住、重复检测、UI 长期显示 processing

## TC-064: 检测时间戳使用录像时间 [ ]

- **关联**: FEAT-005, FEAT-011, FEAT-012
- **层级**: 单元测试
- **前置条件**: 录像文件有 `start_time`，分析时存在 `frame_offset_sec`
- **步骤**:
  1. 计算 `start_time + frame_offset_sec`
  2. 将检测结果写入数据库
  3. 查询 `detections.timestamp`
- **期望结果**: `detections.timestamp` 对应真实录像时间，而非分析执行时间
- **覆盖风险**: 每日摘要按错误日期聚合、事件时间错误、检索页日期过滤失真

---


## TC-041: 人物管理 API [x]

- **关联**: FEAT-002
- **层级**: 集成测试
- **前置条件**: 数据库有 child/family 人物
- **步骤**:
  1. GET /api/persons
  2. GET /api/persons?category=child
- **期望结果**: 返回全部人物 / 按分类过滤
- **覆盖风险**: 人物 CRUD API 可用性
- **实现**: feat_integration_test.go TestFEAT002_PersonManagement

## TC-042: 检索 API [x]

- **关联**: FEAT-003, FEAT-004, FEAT-008
- **层级**: 集成测试
- **前置条件**: 数据库有种子数据
- **步骤**:
  1. GET /api/search/faces
  2. GET /api/search/persons
  3. GET /api/search/events
- **期望结果**: 返回有效 JSON（含 result/events 字段）
- **覆盖风险**: 检索 API 路由可用性
- **实现**: feat_integration_test.go TestFEAT003_SearchEndpoints

## TC-043: 手动触发摘要生成 [x]

- **关联**: FEAT-006
- **层级**: 集成测试
- **前置条件**: 数据库有 2026-06-08 ~ 2026-06-09 的检测数据
- **步骤**:
  1. POST /api/summaries/generate {"date_from": "2026-06-08", "date_to": "2026-06-09", "camera_ids": [1, 2]}
  2. GET /api/summaries?date=2026-06-08
  3. GET /api/summaries?date=2026-06-09
- **期望结果**:
  - 两个日期都有对应的 summary 记录
  - 仅 camera_id 1 和 2 有摘要（camera 3 无）
  - 摘要内容 JSON 格式正确
- **覆盖风险**: 日期范围过滤、摄像头过滤、强制触发正确性

## TC-APP-001: 人脸连续 2 小时只聚合为 1 次出现 [ ]

- **关联**: FEAT-002, FEAT-003
- **层级**: 单元测试 / 集成测试
- **前置条件**: 同一 `person_id` 在同一 `video_file_id` 内每秒产生一条 face detection，持续 2 小时
- **步骤**:
  1. 调用 appearance 聚合器重建该视频
  2. 查询 `identity_appearances`
  3. 查询 `persons.face_count`
- **期望结果**: 只生成 1 条 face appearance；`duration_sec` 覆盖完整持续时段；`detection_count` 等于原始帧级检测数；`persons.face_count=1`
- **覆盖风险**: 用户看到同一个人连续出现被误算成数千次出现

## TC-APP-002: 超过连续缺口阈值拆成多次出现 [ ]

- **关联**: FEAT-002, FEAT-003, FEAT-004
- **层级**: 单元测试 / 集成测试
- **前置条件**: 同一人脸或人形身份在同一视频内出现两段，中间缺口超过 `10s`
- **步骤**:
  1. 写入两段 detection
  2. 调用 appearance 聚合器
  3. 查询 appearance 数量和时间段
- **期望结果**: 生成 2 条 appearance；每条记录独立保存首次出现时间、结束时间、持续时间和检测帧数
- **覆盖风险**: 离开后再次进入画面被错误合并成一次出现

## TC-APP-003: 人形 appearance 与人脸 appearance 使用相同连续出现语义 [ ]

- **关联**: FEAT-004, FEAT-013
- **层级**: 单元测试 / 集成测试
- **前置条件**: 同一 `body_identity_id` 在同一视频内连续出现，另一个人形身份也在同视频出现
- **步骤**:
  1. 写入 person detection，分别绑定不同 `body_identity_id`
  2. 调用 appearance 聚合器
  3. 查询 `identity_appearances` 与 `body_identities.appearance_count`
- **期望结果**: 不同人形身份互不合并；每个身份按连续出现片段计数；`appearance_count` 等于片段数
- **覆盖风险**: 人形管理页把帧级检测数误当出现次数，或不同人形身份互相污染

## TC-APP-004: 人脸/人形检索默认返回 appearance 级结果 [ ]

- **关联**: FEAT-003, FEAT-004, FEAT-009
- **层级**: API / 前端测试
- **前置条件**: 数据库中同一视频有多条 detections，并已聚合为 appearance
- **步骤**:
  1. GET `/api/search/faces`
  2. GET `/api/search/bodies`
  3. 在录像检索页查看结果卡片与详情
- **期望结果**: API 和页面默认展示 appearance 数量、首次出现时间、持续时间、检测帧数；点击播放跳转到 `start_offset_sec`
- **覆盖风险**: 检索页重复展示同一人连续出现的几十/几百帧检测

## TC-APP-005: 录像检索播放器高亮命中时间段并默认跳到 appearance 起点 [ ]

- **关联**: FEAT-003, FEAT-004, FEAT-009
- **层级**: 前端测试 / E2E 测试
- **前置条件**: 检索结果包含 `video_file_id`、`start_offset_sec`、`end_offset_sec`、`duration_sec`
- **步骤**:
  1. 进入 `/search`，点击一条人脸或人形检索结果
  2. 观察播放器初始化后的 `currentTime`
  3. 观察进度条中的命中区间高亮
- **期望结果**: 播放器默认 seek 到 `start_offset_sec`；进度条展示从 `start_offset_sec` 到 `end_offset_sec` 的连续高亮区间；详情面板与播放器时间段一致
- **覆盖风险**: 用户只能看到单一时刻，无法理解这次命中在整段录像中的持续范围；点击检索结果后跳到错误时间点

## TC-044: E2E Dashboard 页面加载 [x]

- **关联**: FEAT-009
- **层级**: E2E 测试
- **前置条件**: Go Server 运行中，前端可访问
- **步骤**:
  1. 导航到 http://127.0.0.1:8080/
  2. 检查 h2 "系统仪表盘" 可见
- **期望结果**: Dashboard 页面加载成功
- **实现**: ui-e2e.spec.ts Test TC-044

## TC-045: E2E Settings 页面 + 重新扫描 [x]

- **关联**: FEAT-012
- **层级**: E2E 测试
- **前置条件**: Go Server 运行中
- **步骤**:
  1. 导航到 /settings
  2. 检查 h2 "系统设置" 可见
- **期望结果**: Settings 页面加载成功，含重新扫描按钮
- **实现**: ui-e2e.spec.ts Test TC-045

## TC-046: E2E Search 页面加载 [x]

- **关联**: FEAT-003
- **层级**: E2E 测试
- **前置条件**: Go Server 运行中
- **步骤**:
  1. 导航到 /search
  2. 检查 h2 "录像检索" 可见
- **期望结果**: Search 页面加载成功
- **实现**: ui-e2e.spec.ts Test TC-046

## TC-047: E2E Summary 页面加载 [x]

- **关联**: FEAT-005
- **层级**: E2E 测试
- **前置条件**: Go Server 运行中
- **步骤**:
  1. 导航到 /summary
  2. 检查 h2 "每日摘要" 可见
- **期望结果**: Summary 页面加载成功
- **实现**: ui-e2e.spec.ts Test TC-047

## TC-048: E2E Persons 页面加载 [x]

- **关联**: FEAT-010
- **层级**: E2E 测试
- **前置条件**: Go Server 运行中
- **步骤**:
  1. 导航到 /persons
  2. 检查 h2 "人物管理" 可见
- **期望结果**: Persons 页面加载成功
- **实现**: ui-e2e.spec.ts Test TC-048

## TC-UI-030: 人脸/人形管理一键跳转到录像检索 [ ]

- **关联**: FEAT-009, FEAT-010, FEAT-013
- **层级**: 前端测试 / E2E 测试
- **前置条件**: 已存在至少一个人脸身份或人形身份卡片
- **步骤**:
  1. 在 `/persons` 点击某个人脸身份卡片上的“查看录像”
  2. 断言页面跳转到 `/search?mode=face&person_id=...`
  3. 在 `/bodies` 点击某个人形身份卡片上的“查看录像”
  4. 断言页面跳转到 `/search?mode=body&body_id=...`
- **期望结果**: 录像检索页自动切换到正确模式，并预选当前身份，无需用户重复筛选
- **覆盖风险**: 身份管理与检索链路断裂、跳转后仍展示全部结果

## TC-FACE-020: 人脸识别高级设置保存与范围校验 [ ]

- **关联**: FEAT-003, FEAT-012
- **层级**: API / 前端测试
- **前置条件**: 系统设置接口可用
- **步骤**:
  1. GET `/api/settings`
  2. PUT `/api/settings` 保存 `face_confidence=0.65`、`face_min_cluster_samples=5`、`face_cluster_distance_threshold=0.42`
  3. PUT 保存越界值，例如 `face_confidence=0.2`
- **期望结果**: 合法值可保存并回读；越界值返回 400，不写入配置
- **覆盖风险**: UI 参数只展示不生效、错误参数污染分析配置

## TC-BODY-031: 人形识别高级设置保存与范围校验 [ ]

- **关联**: FEAT-012, FEAT-013
- **层级**: API / 前端测试
- **前置条件**: 系统设置接口可用
- **步骤**:
  1. GET `/api/settings`
  2. PUT `/api/settings` 保存 `body_confidence=0.45`、`body_min_cluster_samples=4`、`body_cluster_distance_threshold=0.28`
  3. PUT 保存越界值，例如 `body_confidence=1.5`
- **期望结果**: 合法值可保存并回读；越界值返回 400，不写入配置
- **覆盖风险**: 人形设置只是展示文案，或错误参数导致人形身份异常膨胀

## TC-BODY-032: 同一人形多条样本聚成一个身份 [ ]

- **关联**: FEAT-013
- **层级**: 集成测试
- **前置条件**: 同一视频中存在 4 条相似人形 embedding，阈值 `body_cluster_distance_threshold=0.28`
- **步骤**:
  1. 插入 4 条带相似 `body_embedding` 的 person detections
  2. 执行视频级人形聚类
  3. 查询 `body_identities`、`detections.body_identity_id`、`identity_appearances`
- **期望结果**: 只生成 1 个 body identity；4 条 detection 关联到同一 `body_identity_id`；生成 appearance
- **覆盖风险**: 同一个人被拆成大量人形身份

## TC-BODY-033: 低于最少样本数不生成人形身份 [ ]

- **关联**: FEAT-013
- **层级**: 集成测试
- **前置条件**: 同一视频中只有 2 条相似人形 embedding，`body_min_cluster_samples=4`
- **步骤**:
  1. 插入 2 条带相似 `body_embedding` 的 person detections
  2. 执行视频级人形聚类
  3. 查询 `body_identities` 和 `detections.body_identity_id`
- **期望结果**: 不生成人形身份；两条 detection 保留为未归类样本
- **覆盖风险**: 远景、路人、偶发误检生成大量噪声身份

## TC-FACE-021: 人脸 detection 保存 ArcFace embedding [ ]

- **关联**: FEAT-003
- **层级**: 单元 / 集成测试
- **前置条件**: 已有视频和摄像头记录
- **步骤**:
  1. 插入 `detection_type='face'` 且带 `face_embedding` 的 detection
  2. 从 DB 读取该 detection 的 embedding
- **期望结果**: embedding 以 BLOB 稳定保存，可用于后续重新聚合
- **覆盖风险**: 调参后无法重聚合，只能重新跑视频

## TC-FACE-022: 同一人多张人脸样本聚成一个身份 [ ]

- **关联**: FEAT-003
- **层级**: 集成测试
- **前置条件**: 同一视频中存在 5 条相似人脸 embedding，阈值 `face_cluster_distance_threshold=0.42`
- **步骤**:
  1. 插入 5 条带相似 embedding 的 face detections
  2. 执行视频级人脸聚合
  3. 查询 `persons`、`detections.person_id`、`identity_appearances`
- **期望结果**: 只生成 1 个 person；5 条 detection 关联到同一 `person_id`；生成 appearance
- **覆盖风险**: 同一个人在远景视频中被拆成大量身份

## TC-FACE-023: 低于最少样本数不生成身份 [ ]

- **关联**: FEAT-003
- **层级**: 集成测试
- **前置条件**: 同一视频中只有 2 条相似人脸 embedding，`face_min_cluster_samples=5`
- **步骤**:
  1. 插入 2 条带 embedding 的 face detections
  2. 执行视频级人脸聚合
  3. 查询 `persons` 与 `detections.person_id`
- **期望结果**: 不生成 person；detection 保留为未聚合样本
- **覆盖风险**: 单帧/少量误检生成大量无意义身份

## TC-FACE-024: 聚类阈值越高身份数量越少 [ ]

- **关联**: FEAT-003
- **层级**: 集成测试
- **前置条件**: 准备两组中等相似的人脸 embedding
- **步骤**:
  1. 使用较低 `face_cluster_distance_threshold` 聚合
  2. 清理身份并使用较高阈值重新聚合
  3. 对比生成的 person 数
- **期望结果**: 较高阈值不应生成更多身份，通常会合并为更少身份
- **覆盖风险**: 设置语义与用户预期相反

## TC-DASH-049: 仪表盘 CPU / GPU 指标真实口径 [ ]

- **关联**: FEAT-009
- **层级**: 集成 / 前端测试
- **前置条件**: 服务运行中，可访问 `/api/system/status`
- **步骤**:
  1. 调用 `/api/system/status`
  2. 打开仪表盘
  3. 检查 CPU 指标与 GPU 指标卡片
- **期望结果**: CPU 利用率展示真实值；GPU 若可探测则展示真实利用率和显存，若当前平台不可探测则明确显示“不可用”，不得继续显示伪造的 `0/6GB`
- **覆盖风险**: 仪表盘继续展示历史 mock 指标，误导用户判断系统状态

## TC-EVT-050: 最近事件区域展示真实事件并支持持久化已查看 [ ]

- **关联**: FEAT-006, FEAT-009
- **层级**: API / 前端测试
- **前置条件**: 数据库中已有真实事件记录
- **步骤**:
  1. GET `/api/search/events`
  2. 在仪表盘查看最近事件
  3. 点击“标为已查看”
  4. 刷新页面
- **期望结果**: 仪表盘事件列表来自真实 API；查看状态写回后端并在刷新后保持
- **覆盖风险**: 最近事件区域仍是 mock，或只改本地状态不持久化

## TC-EVT-051: 点击最近事件进入真实事件详情页 [ ]

- **关联**: FEAT-006, FEAT-009
- **层级**: 前端 / E2E 测试
- **前置条件**: 至少存在 1 条真实事件
- **步骤**:
  1. 打开仪表盘
  2. 点击一条最近事件卡片或“查看全部事件”
  3. 检查事件详情页是否加载该事件
- **期望结果**: 跳转到真实事件页，展示真实事件详情、时间、摄像头、置信度和查看状态
- **覆盖风险**: 卡片点击无效或仍跳到无关页面

## TC-SUM-052: 每日摘要展示真实结构化统计而非原始 JSON [ ]

- **关联**: FEAT-005, FEAT-011
- **层级**: 集成 / 前端测试
- **前置条件**: 某日期存在 summary 记录，`content` 包含人脸、人形、风险事件与活动统计
- **步骤**:
  1. 调用 `GET /api/summaries?date=...`
  2. 打开 `/summary`
  3. 检查摘要卡片中的统计图和正文
- **期望结果**: 页面按结构化字段展示真实柱状统计和可读摘要，不直接输出原始 JSON 文本
- **覆盖风险**: 页面虽然走了真实 API，但仍停留在调试态输出，用户无法阅读

## TC-SUM-053: 每日摘要空状态区分未生成与已分析无命中 [ ]

- **关联**: FEAT-005, FEAT-011
- **层级**: 集成 / 前端测试
- **前置条件**:
  - 场景 A：当天无 summary 记录
  - 场景 B：当天存在 `status=empty` 的 summary 记录
- **步骤**:
  1. 分别打开 `/summary`
  2. 选择对应日期
  3. 检查摘要说明文案
- **期望结果**:
  - 场景 A：明确提示“暂无摘要记录”或“可能尚未生成”
  - 场景 B：明确提示“已分析但无命中”或等价真实状态
- **覆盖风险**: 用户无法区分系统没跑、接口失败、还是当天真实没有识别结果

## TC-CHART-054: 人脸/人形管理近 7 天趋势图在稀疏数据下仍可读 [ ]

- **关联**: FEAT-010, FEAT-013
- **层级**: 前端测试
- **前置条件**: 某个身份在最近 7 天内只有 1 天有 appearance 数据，其他日期为 0
- **步骤**:
  1. 打开 `/persons` 或 `/bodies`
  2. 查看身份卡片底部趋势图
- **期望结果**: 图表按最近 7 天固定槽位展示；只有 1 个数据点时，只出现 1 根柱子而不是整条铺满的色块；底部有日期刻度；无数据时显示明确空状态
- **覆盖风险**: 稀疏数据在 flex 拉伸后看起来像损坏的蓝条，用户无法理解原功能


## 测试统计

| 状态 | 数量 |
|------|------|
| [x] 已实现 | 7 (TC-001 ~ TC-007) |
| [~] 部分实现 | 0 |
| [ ] 未实现 | 33 (TC-008 ~ TC-040) |
| **合计** | **43** |

| 层级 | 已实现 | 未实现 |
|------|--------|--------|
| 单元测试 | 0 | 12 |
| 集成测试 | 7 | 15 |
| 推理测试 | 0 | 7 |
| E2E 测试 | 5 | 3 |
