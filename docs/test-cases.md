# AiCam 测试用例文档

> 版本: v0.1 | 日期: 2026-06-09 | 状态: Draft（Mac M5 + Python sidecar 修订版）

## 追踪约定

- 每个 TC 关联一个或多个 FEAT，标注所属测试层级
- 状态: [x] 已实现 [~] 部分实现 [ ] 未实现
- 功能完成后必须保证所有关联 TC 100% 通过

---

## fnOS TCP 转发代理测试组（2026-06-21）

## TC-FNOS-PROXY-001: 默认配置加载 [ ]

- **关联**: FEAT-015
- **层级**: 单元测试
- **前置条件**: 未提供配置文件或配置文件为空
- **步骤**:
  1. 加载 `fnos-aicam-proxy` 配置
  2. 读取监听地址和上游地址
- **期望结果**: 监听为 `0.0.0.0:9087`，上游为 `192.168.50.157:9087`
- **覆盖风险**: 默认端口或默认 NAS 地址错误导致 fnOS 安装后不可访问

## TC-FNOS-PROXY-002: 无效配置失败可见 [ ]

- **关联**: FEAT-015
- **层级**: 单元测试
- **前置条件**: 配置中端口越界、主机为空或上游与监听字段缺失
- **步骤**:
  1. 加载无效配置
  2. 启动代理
- **期望结果**: 进程启动前返回明确错误，不进入假运行状态
- **覆盖风险**: fnOS 显示已启动但代理没有监听或转发目标无效

## TC-FNOS-PROXY-003: TCP 双向转发 [ ]

- **关联**: FEAT-015
- **层级**: 集成测试
- **前置条件**: 本地启动一个测试 TCP 上游服务
- **步骤**:
  1. 启动 `fnos-aicam-proxy` 监听本地临时端口
  2. 客户端连接代理并发送字节
  3. 上游服务返回响应字节
- **期望结果**: 上游收到客户端字节，客户端收到上游响应，连接关闭后代理仍可继续接受新连接
- **覆盖风险**: 只支持单向复制、连接关闭泄漏、单次连接失败导致监听器退出

## TC-FNOS-PROXY-004: 上游不可达不影响监听 [ ]

- **关联**: FEAT-015
- **层级**: 集成测试
- **前置条件**: 代理配置为转发到未监听端口
- **步骤**:
  1. 客户端连接代理
  2. 代理拨号上游失败
  3. 再次连接代理
- **期望结果**: 当前客户端连接被关闭，代理进程继续运行并继续接受后续连接
- **覆盖风险**: NAS 服务重启或临时不可达时代理进程崩溃

## TC-FNOS-PROXY-005: fnOS FPK 打包产物 [ ]

- **关联**: FEAT-015
- **层级**: 部署 smoke test
- **前置条件**: 本机具备 Go 构建环境和 `fnpack` 或可下载 `fnpack`
- **步骤**:
  1. 执行 `fnos-aicam-proxy/scripts/build-fnos-fpk.sh`
  2. 检查 `dist/` 目录
- **期望结果**: 生成 `fnos-aicam-proxy-v<version>-x86_64.fpk` 和 `fnos-aicam-proxy-x86_64.fpk`
- **覆盖风险**: fnOS 模板缺文件、二进制架构错误、版本产物缺失

## Code Review 回归测试组（2026-06-21）

## TC-REVIEW-001: 录像索引幂等与任务去重 [ ]

- **关联**: FEAT-001, FEAT-012
- **层级**: 数据库集成测试
- **前置条件**: 同一摄像头、同一路径录像被 scanner 或 watcher 重复提交
- **步骤**:
  1. 对相同 `(camera_id, file_path)` 调用两次录像入库
  2. 对同一个 `video_file_id` 多次确保分析任务
- **期望结果**: 只保留 1 条 `video_files`，只存在 1 条 pending/processing 分析任务
- **覆盖风险**: 重复扫描导致任务管理膨胀、批量重检重复处理同一录像

## TC-REVIEW-002: 事件精确关联录像 [ ]

- **关联**: FEAT-008, FEAT-009
- **层级**: 数据库集成测试
- **前置条件**: 危险事件由某个视频的 detection 触发
- **步骤**:
  1. 插入录像、检测帧和事件
  2. 查询事件列表和 overlay 数据
- **期望结果**: `events.video_file_id` 为真实录像 id，事件检索和 overlay 优先按该 id 定位，不依赖时间窗猜测
- **覆盖风险**: 同摄像头同时间多录像、事件跳错视频、重跑清理误删其他事件

## TC-REVIEW-003: 重跑与中断恢复清理完整 [ ]

- **关联**: FEAT-009
- **层级**: 数据库集成测试
- **前置条件**: 某视频已有 detections、events、identity_appearances、summary 和 processing task
- **步骤**:
  1. 调用单视频重跑
  2. 模拟启动恢复 processing task
- **期望结果**: 该视频旧 detections/events/appearances/summaries 被清理，计数不叠加，任务重新 pending
- **覆盖风险**: 重新检测后仍显示旧人脸/人形/危险事件

## TC-REVIEW-004: 原子任务领取 [ ]

- **关联**: FEAT-009
- **层级**: 数据库集成测试
- **前置条件**: 同一数据库存在 pending task
- **步骤**:
  1. 并发调用 `ClaimNextPendingTask`
  2. 检查任务状态和领取结果
- **期望结果**: 同一个 task 只被一个 worker 领取，其余调用拿不到同一任务
- **覆盖风险**: 多 scheduler 或重复启动导致同一录像并发分析

## TC-REVIEW-005: 状态更新失败可见 [ ]

- **关联**: FEAT-009
- **层级**: 单元/集成测试
- **前置条件**: 数据库状态更新失败或目标 task 不存在
- **步骤**:
  1. 调用 `UpdateAnalysisTaskStatus`
  2. 检查返回错误
- **期望结果**: 调用方收到错误并记录，不再静默继续分析
- **覆盖风险**: UI 显示 done 但数据库实际没更新

## TC-REVIEW-006: sidecar 模型错误不得假成功 [ ]

- **关联**: FEAT-004, FEAT-008
- **层级**: 推理测试
- **前置条件**: person/face/pose 任一模型加载或推理异常
- **步骤**:
  1. 调用 `/detect`
  2. 触发 Analyzer 分析任务
- **期望结果**: `/detect` 返回结构化 5xx 错误，分析任务进入 error，不产生空检测 done
- **覆盖风险**: CUDA/模型异常时任务看似完成但人脸、人形、事件全空

## TC-REVIEW-007: 规则引擎真实配置与跌倒误报 [ ]

- **关联**: FEAT-008
- **层级**: 单元测试
- **前置条件**: 配置危险区域、身份分类和人形 bbox/pose
- **步骤**:
  1. 用 child/stranger/family 分类触发规则
  2. 输入竖直站立人形和横向躺倒人形
- **期望结果**: 规则读取真实分类；竖直站立不触发 fall，横向躺倒或 pose 规则触发 fall
- **覆盖风险**: 空分类导致儿童规则失效、站立人形被误判跌倒

## TC-REVIEW-008: 搜索服务端分页 [ ]

- **关联**: FEAT-003
- **层级**: 前端/API 测试
- **前置条件**: 检索结果超过第一页
- **步骤**:
  1. Search 页翻到第二页
  2. 检查 API 请求参数
- **期望结果**: 请求携带 `page/page_size`，展示服务端返回的 50 条之后结果，不做本地二次 slice
- **覆盖风险**: 真实结果超过第一页后不可访问

## TC-REVIEW-009: 任务摄像头聚合与批量操作完整性 [ ]

- **关联**: FEAT-009
- **层级**: API/前端测试
- **前置条件**: 多摄像头、多日期、多页任务
- **步骤**:
  1. 查询 `/api/tasks/summary`
  2. 在 Tasks 页选择多摄像头并批量重检/重聚合
- **期望结果**: 摄像头级总数稳定，批量操作覆盖筛选条件下完整日期集合，不限当前页
- **覆盖风险**: 只处理当前页导致用户点击后“没有效果”

## TC-REVIEW-010: NAS CUDA 离线部署安全 [ ]

- **关联**: FEAT-013
- **层级**: 部署 smoke test
- **前置条件**: DSM 7.2.1 + GTX1660，容器不可联网
- **步骤**:
  1. 用 `/volume1/disk_for_cam/@TimeLapse:/videos:ro` 启动镜像
  2. 执行 CUDA self-check 和扫描候选
  3. 尝试 `0.0.0.0` 空密码启动
- **期望结果**: CUDA provider 可用，scan candidates 返回真实摄像头；空密码公网绑定 fail-fast
- **覆盖风险**: NAS 路径挂错、CUDA 启动不可观测、空密码暴露内网服务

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

## TC-CAMERA-DELETE-001: 删除摄像头级联清理 AiCam 索引 [ ]

- **关联**: FEAT-012
- **层级**: 集成测试
- **前置条件**: 某摄像头已有录像索引、分析任务、人脸/人形/姿态 detections、identity_appearances、危险事件和每日摘要；另一摄像头也有独立数据
- **步骤**:
  1. 调用 `DELETE /api/system/cameras/{id}`
  2. 查询该摄像头关联的 `cameras`、`video_files`、`analysis_tasks`、`detections`、`identity_appearances`、`events`、`summaries`
  3. 查询另一摄像头的数据
  4. 检查测试用真实视频文件路径
- **期望结果**: 被删除摄像头的 AiCam 索引和识别结果全部清理；另一摄像头数据保留；真实视频文件未被删除；返回清理统计
- **覆盖风险**: 级联删除遗漏、误删其他摄像头、误删真实录像文件

## TC-CAMERA-DELETE-002: 删除正在分析的摄像头被拒绝 [ ]

- **关联**: FEAT-012
- **层级**: 集成测试
- **前置条件**: 目标摄像头存在 `analysis_tasks.status='processing'`
- **步骤**:
  1. 调用 `DELETE /api/system/cameras/{id}`
  2. 查询该摄像头和关联录像、任务、检测结果
- **期望结果**: API 返回 `409`；数据库不发生任何删除；前端展示“正在分析，稍后再删”
- **覆盖风险**: worker 正在写回时被删除导致脏数据或半删状态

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

## TC-GPU-017: 全局推理后端设置保存与校验 [ ]

- **关联**: FEAT-001, FEAT-012
- **层级**: 集成测试
- **前置条件**: 空库或已有库
- **步骤**:
  1. 保存 `inference_backend_mode=auto`
  2. 保存 `inference_backend_mode=nvidia_cuda` 且 `inference_gpu_device_id=1`
  3. 保存非法后端值
- **期望结果**: 合法配置可读取；非法配置返回 400；设置页可展示当前选择
- **覆盖风险**: 三类检测后端配置不一致、非法配置导致 sidecar 启动失败

## TC-GPU-018: NVIDIA 多卡自动推荐 [ ]

- **关联**: FEAT-001, FEAT-012
- **层级**: 集成测试
- **前置条件**: mock `nvidia-smi` 返回 RTX 3060、RTX 2060、GTX 1060
- **步骤**:
  1. 调用 `GET /api/system/gpu-devices`
  2. 检查推荐后端和推荐设备
- **期望结果**: `recommended_backend=nvidia_cuda`，推荐总显存最大的 RTX 3060
- **覆盖风险**: Windows/NAS 多卡环境自动选择较弱显卡

## TC-GPU-019: CUDA provider 满足 GPU-only 门禁 [ ]

- **关联**: FEAT-001, FEAT-012
- **层级**: 集成测试
- **前置条件**: sidecar `/status` 返回 `mode=cuda` 且各模型 `gpu=true`
- **步骤**:
  1. Scheduler 或 rescan 入口执行 GPU-only 校验
- **期望结果**: CUDA 状态通过门禁；CPU/unavailable 仍被拒绝
- **覆盖风险**: 新增 NVIDIA 后端后仍被旧 CoreML-only 规则误拦截

## TC-NAS-CUDA-001: DSM 7.2.1 CUDA 宿主环境只读检测 [ ]

- **关联**: FEAT-001, FEAT-012
- **层级**: 部署 / 集成测试
- **前置条件**: DSM 7.2.1 NAS 已安装 Container Manager 与 NVIDIA Runtime Library
- **步骤**:
  1. 只读执行 `uname -a`、`cat /etc.defaults/VERSION`
  2. 执行 `nvidia-smi`
  3. 执行 `docker info` 并检查 runtime
  4. 检查 `/dev/nvidia0`、`/dev/nvidiactl`、`/dev/nvidia-uvm`
- **期望结果**: DSM 为 7.2.1；GPU 为 GTX 1660 SUPER；驱动支持 CUDA 12.4；Docker runtime 包含 `nvidia`
- **覆盖风险**: 在不满足 CUDA Docker 条件的 NAS 上误部署，导致 sidecar 静默 CPU 回退

## TC-NAS-CUDA-002: CUDA 镜像内 ONNX Runtime 自检 [ ]

- **关联**: FEAT-001, FEAT-012
- **层级**: 部署 / 推理测试
- **前置条件**: 已构建 `aicam:cuda` 镜像，容器以 `runtime: nvidia` 启动
- **步骤**:
  1. 在容器内运行 `python3 scripts/check_cuda_runtime.py`
  2. 检查 `nvidia-smi`
  3. 检查 `onnxruntime.get_available_providers()`
  4. 创建最小 ONNX session
- **期望结果**: 可见 `CUDAExecutionProvider`；最小 session 首 provider 为 `CUDAExecutionProvider`；自检 exit code 为 0
- **覆盖风险**: `onnxruntime-gpu` 与 CUDA/cuDNN 版本不匹配，provider 可见但 session 创建时落回 CPU

## TC-NAS-CUDA-003: AiCam sidecar 使用 CUDA 模式启动 [ ]

- **关联**: FEAT-001, FEAT-012
- **层级**: 集成测试
- **前置条件**: `docker-compose.nas-cuda.yml` 设置 `AICAM_INFERENCE_BACKEND=cuda`、`AICAM_CUDA_DEVICE_ID=0`
- **步骤**:
  1. 启动容器
  2. 调用 `/api/system/inference-status`
  3. 检查每个模型状态
- **期望结果**: `ready=true`、`gpu=true`、`mode=cuda`；`person_detector`、`pose_estimator`、`face_detector`、`face_recognizer`、`body_recognizer` 首 provider 均为 `CUDAExecutionProvider`
- **覆盖风险**: Go 已传 CUDA 环境变量，但 Python sidecar 仍选择 auto/coreml/unavailable

## TC-NAS-CUDA-003B: 容器首次启动生成 NAS 默认配置 [ ]

- **关联**: FEAT-001, FEAT-012
- **层级**: 部署 / 集成测试
- **前置条件**: `/volume1/docker/aicam/config/config.yaml` 不存在，容器挂载 `/volume1/docker/aicam/config:/app/config`
- **步骤**:
  1. 使用 `docker-compose.nas-cuda.yml` 或等价 `docker run` 启动容器
  2. 检查 `/app/config/config.yaml`
  3. 访问 `http://NAS_IP:8080`
  4. 调用 `/api/system/inference-status`
- **期望结果**: 容器自动生成配置；Web 监听 `0.0.0.0:8080`；录像根目录为 `/videos`；sidecar 使用 `python3` 与 CUDA；宿主机端口映射可访问
- **覆盖风险**: 默认配置绑定容器内 `127.0.0.1` 或 sidecar 指向不存在的 `pyserver/venv`，导致容器启动后外部不可访问或推理不可用

## TC-NAS-CUDA-003C: CUDA 镜像内置标准模型 [ ]

- **关联**: FEAT-001, FEAT-012
- **层级**: 部署 / 推理测试
- **前置条件**: 构建前已执行 `scripts/prepare_docker_models.sh`，已构建 `aicam:cuda` 镜像
- **步骤**:
  1. 运行 `docker run --rm --runtime nvidia aicam:cuda ls -lh /app/models`
  2. 检查 `/app/models` 中的 `yolov8n.onnx`、`yolov8n-pose.onnx`、`det_500m.onnx`、`w600k_mbf.onnx`、`osnet_x0_25_msmt17.onnx`
  3. 不挂载 `/app/models` 启动容器
  4. 调用 `/api/system/inference-status`
- **期望结果**: 容器内模型文件完整；未挂载宿主模型目录时 sidecar 能从 `/app/models` 加载模型；模型 provider 首项为 `CUDAExecutionProvider`
- **覆盖风险**: 旧部署方式挂载空模型目录导致镜像内模型被遮蔽，或容器启动时尝试外网下载模型失败

## TC-NAS-CUDA-003D: 离线 NAS 通过镜像包一键运行 [ ]

- **关联**: FEAT-001, FEAT-012
- **层级**: 部署 / E2E 测试
- **前置条件**: 已在联网构建机执行 `scripts/export_cuda_image.sh` 生成 `aicam-cuda.tar.gz`；目标 NAS 无公网访问但有 Docker NVIDIA runtime
- **步骤**:
  1. 在 NAS 上执行 `docker load -i aicam-cuda.tar.gz`
  2. 不挂载 `/app/models`，使用 README 中的 `docker run` 命令启动容器
  3. 临时阻断容器公网访问或在无公网环境中启动
  4. 调用 `/api/system/inference-status`
- **期望结果**: 容器无需 `apt`、`pip`、模型下载即可启动；`ready=true`、`gpu=true`、`mode=cuda`；缺模型时返回明确缺失文件错误而不是尝试联网下载
- **覆盖风险**: 部署环境完全离线时容器因模型、Python 包或系统依赖缺失无法启动

## TC-NAS-CUDA-004: 只读挂载 Surveillance Station 录像目录 [ ]

- **关联**: FEAT-009, FEAT-012
- **层级**: 部署 / E2E 测试
- **前置条件**: 宿主机存在 `/volume1/disk_for_cam/@TimeLapse`，容器挂载为 `/videos:ro`
- **步骤**:
  1. 在设置页添加 `/videos`
  2. 执行路径校验
  3. 扫描识别摄像头
- **期望结果**: 后端识别真实摄像头目录；容器无法写入 `/videos`；录像扫描不依赖 Surveillance Video Extension
- **覆盖风险**: 容器误写录像目录或把 Synology 扩展当作 AiCam 分析依赖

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

## TC-FACE-021A: 低样本人脸生成可管理候选 [x]

- **前置条件**: 某录像包含少量真实人脸 detections，均已保存 `face_embedding`，但数量低于 `face_min_cluster_samples`
- **操作步骤**:
  1. 对该录像执行人脸重新聚合
  2. 查询 `GET /api/persons`
  3. 查询 `GET /api/search/faces`
- **期望结果**: 人脸管理返回至少一个可管理候选身份，检索页也能查到对应 appearance；真实检测不得只出现在检索页而管理页为空
- **覆盖风险**: sparse 人脸检测被留在 `person_id=NULL`，导致无法标注、合并和进入身份管理

## TC-BODY-021A: 低样本人形生成可管理候选 [x]

- **前置条件**: 某录像包含少量真实人形 detections，均已保存 `body_embedding`，但数量低于 `body_min_cluster_samples`
- **操作步骤**:
  1. 对该录像执行人形重新聚合
  2. 查询 `GET /api/bodies`
  3. 查询 `GET /api/search/bodies`
- **期望结果**: 人形管理返回至少一个可管理候选身份，检索页也能查到对应 appearance；真实检测不得只出现在检索页而管理页缺失
- **覆盖风险**: sparse 人形检测被留在 `body_identity_id=NULL`，导致无法人工打标、合并或绑定人脸身份

## TC-BODY-022: 人形候选身份编辑与合并 [ ]

- **关联**: FEAT-013
- **层级**: 集成测试
- **前置条件**: 至少 2 个 `body_identities`
- **步骤**:
  1. PUT `/api/bodies/{id}`
  2. POST `/api/bodies/merge`
- **期望结果**: 标签/分类更新成功，合并后检测记录重挂载到目标身份
- **覆盖风险**: 合并后出现悬挂 detection

## TC-FACE-026: 人脸身份批量合并选择主身份 [x]

- **关联**: FEAT-010
- **层级**: 后端集成 / 前端测试
- **前置条件**: 至少 2 个未合并人脸身份，且存在对应 detections 与 identity_appearances
- **步骤**:
  1. 在人脸管理页勾选多个人脸身份
  2. 点击“批量合并”
  3. 在弹窗中选择保留的主身份并确认
  4. 调用 `POST /api/persons/merge`，传入 `person_ids/target_id/target_label`
- **期望结果**: 被合并身份隐藏；detections 与 identity_appearances 全部重挂到主身份；主身份 `face_count` 按 appearance 数重算；录像检索、趋势和摘要统一展示主身份
- **覆盖风险**: 批量合并只更新列表展示但没有修正底层检测和统计，导致后续检索仍分裂

## TC-BODY-022A: 人形候选身份批量合并选择主身份 [x]

- **关联**: FEAT-013
- **层级**: 后端集成 / 前端测试
- **前置条件**: 至少 2 个未合并人形身份，且存在对应 detections 与 identity_appearances
- **步骤**:
  1. 在人形管理页勾选多个人形身份
  2. 点击“批量合并”
  3. 在弹窗中选择保留的主身份并确认
  4. 调用 `POST /api/bodies/merge`，传入 `body_ids/target_id/target_label`
- **期望结果**: 被合并身份隐藏；detections 与 identity_appearances 全部重挂到主身份；主身份 `appearance_count` 按 appearance 数重算；录像检索、趋势和摘要统一展示主身份
- **覆盖风险**: 人形身份人工修正后没有影响历史结果和后续 ReID 匹配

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

## TC-SEARCH-028B: 录像检索危险事件模式 [ ]

- **关联**: FEAT-008, FEAT-009
- **层级**: 前端测试
- **前置条件**: `/api/search/events` 返回真实事件或真实空数组
- **步骤**:
  1. 打开 `/search`
  2. 切换到 `危险事件搜索`
  3. 使用事件类型、风险等级、查看状态、摄像头和日期筛选
  4. 点击一条事件结果
- **期望结果**: 页面调用 `/api/search/events`；筛选区不展示人脸/人形身份下拉；结果卡片展示事件类型、风险等级、状态和关联录像；播放器跳转到事件 `start_offset_sec` 并使用事件 overlay
- **覆盖风险**: 危险事件只能在事件页查看，无法在统一录像检索体验中检索和回放

## TC-SEARCH-028C: 事件详情跳转录像检索事件模式 [ ]

- **关联**: FEAT-008, FEAT-009
- **层级**: 前端测试
- **前置条件**: 事件详情页存在一条真实事件
- **步骤**:
  1. 打开 `/events?event_id=<id>`
  2. 点击“打开录像检索”
  3. 检查跳转后的 URL 与选中结果
- **期望结果**: 跳转到 `/search?mode=event&event_id=<id>`，并携带事件摄像头和日期范围；录像检索页自动选中该事件
- **覆盖风险**: 从事件页进入检索时丢失上下文，只能看到无筛选的默认人脸检索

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

## TC-UI-030: 人脸管理缩略图可点击放大预览 [x]

- **关联**: FEAT-010
- **层级**: 前端测试
- **前置条件**: `/api/persons` 返回带 `thumbnailUrl` 的人脸身份
- **步骤**:
  1. 打开 `/persons`
  2. 点击某个人脸卡片的代表缩略图或“查看大图”
  3. 点击关闭按钮
- **期望结果**: 页面弹出居中的大图预览框，显示更大尺寸人脸图片和身份名；关闭后回到列表，不影响打标、分类和查看录像操作
- **覆盖风险**: 缩略图太小无法辨认身份，用户无法可靠打标

## TC-UI-031: 人形管理缩略图可点击放大预览 [x]

- **关联**: FEAT-013
- **层级**: 前端测试
- **前置条件**: `/api/bodies` 返回带 `thumbnailPath` 的人形候选身份
- **步骤**:
  1. 打开 `/bodies`
  2. 点击某个人形卡片的代表缩略图或“查看大图”
  3. 点击关闭按钮
- **期望结果**: 页面弹出居中的大图预览框，显示更大尺寸人形图片和候选身份标签；关闭后回到列表，不影响打标、分类、关联人脸和查看录像操作
- **覆盖风险**: 人形缩略图太小无法辨认具体人物，用户无法可靠打标或关联到人脸身份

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
    - activity_count: 活动片段数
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
  2. 修改抽帧间隔
  3. 点击保存
- **期望结果**: 显示已保存状态
- **覆盖风险**: 设置保存交互

## TC-PERF-068: 系统设置支持 FPS、关键帧与批量 seek 抽帧模式 [x]

- **关联**: FEAT-011, FEAT-012
- **层级**: 集成测试 / 前端测试
- **前置条件**: 系统设置接口可读写
- **步骤**:
  1. `GET /api/settings` 读取 `frame_extraction_mode`
  2. `PUT /api/settings` 保存 `frame_extraction_mode=fps`
  3. `PUT /api/settings` 保存 `frame_extraction_mode=keyframe`
  4. `PUT /api/settings` 保存 `frame_extraction_mode=seek`
  5. `PUT /api/settings` 保存 `seek_batch_size=4`
  6. 在设置页切换抽帧模式、seek 批大小并保存
- **期望结果**: 默认值为 `fps`；只接受 `fps|keyframe|seek`；`seek_batch_size` 只接受 1-16 的整数；前端设置页可见并保存该参数；Analyzer 根据该值生成对应 ffmpeg 参数
- **覆盖风险**: 关键帧模式只存在于前端本地状态，或错误输入导致分析使用未知抽帧策略

## TC-PERF-070: 批量 seek 单进程抽取多个时间点 [x]

- **关联**: FEAT-001, FEAT-012
- **层级**: 单元测试 / 性能回归测试
- **前置条件**: `frame_extraction_mode=seek`, `seek_batch_size=4`, `frame_interval_sec=2`
- **步骤**:
  1. Analyzer 生成 offset `0,2,4,6`
  2. 构建批量 seek ffmpeg 参数
  3. 从输出 pipe 读取 4 张 JPEG
  4. 检查每张 `ffmpegFrame` 的 `FrameOffset`
- **期望结果**: 单个 ffmpeg 命令包含 4 个 `-ss/-i` 输入和 `concat` filter；输出 4 帧；每帧 offset 分别为 `0,2,4,6`
- **覆盖风险**: seek 优化仍然每帧启动一个进程，或批量输出后丢失真实帧时间点

## TC-PERF-069: FPS 抽帧模式支持 2 秒抽 1 帧 [x]

- **关联**: FEAT-011, FEAT-012
- **层级**: 单元测试 / 集成测试 / 前端测试
- **前置条件**: `frame_extraction_mode=fps`
- **步骤**:
  1. `PUT /api/settings` 保存 `frame_interval_sec=2`
  2. Analyzer 构建 ffmpeg 参数
  3. 设置页保存抽帧间隔
- **期望结果**: ffmpeg 使用 `fps=0.5` 等效参数；`frame_offset_sec` 按 2 秒递增；旧 `fps=1` 设置仍兼容为 1 秒间隔
- **覆盖风险**: UI 显示为间隔但后端仍按每秒帧数理解，导致实际抽帧密度错误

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
- **前置条件**: 两个临时录像根目录，各自含摄像头目录、`YYYYMMDDAM/PP` 录像目录和 `@eaDir` 等系统目录
- **步骤**:
  1. 保存两个 `video_roots`
  2. GET /api/system/scan-candidates
- **期望结果**: 返回每个根目录下的真实摄像头列表和可补扫描日期列表，`@eaDir`、`@SSRECMETA`、隐藏目录不作为摄像头返回
- **覆盖风险**: 多目录摄像头发现、日期目录识别、NAS 系统目录误识别为摄像头

## TC-052: 按目录/摄像头/日期执行补扫描 [ ]

- **关联**: FEAT-012
- **层级**: 集成测试
- **前置条件**: 临时录像目录中存在多个摄像头、多个日期目录
- **步骤**:
  1. POST /api/system/rescan，body 带 `root_ids`、`camera_ids`、`dates`、`mode=history`
  2. 查询 cameras、video_files、analysis_tasks
  3. 对同一目录/摄像头/日期再次执行补扫描
- **期望结果**: 仅目标目录/摄像头/日期的录像被入库并创建分析任务；重复补扫描不重复入库，返回 `total_videos`、`existing_videos`、`new_videos` 和 `queued_tasks`，前端展示命中/新增/已存在/入队数量而不是只显示新增 0
- **覆盖风险**: 补扫描过滤错误、重复扫描、跨目录串数据、重复补扫时 UI 误把“新增 0”展示为“扫描 0”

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

## TC-063E: 坏视频或分析 panic 只影响单条任务 [ ]

- **关联**: FEAT-001, FEAT-012
- **层级**: 单元/集成测试
- **前置条件**: 队列中至少有 2 条 `pending` 分析任务；第一条任务在分析阶段触发 panic 或等效的未恢复异常
- **步骤**:
  1. 启动 Scheduler 处理待分析任务
  2. 让第一条任务在 `AnalyzeVideo` 调用期间触发 panic
  3. 查询任务状态、录像状态，并检查后续任务是否继续被消费
- **期望结果**:
  - 第一条任务被标记为 `error`
  - 对应 `video_files.status` 被标记为 `error`
  - Scheduler 记录 panic 摘要与堆栈日志
  - 第二条及后续任务仍可继续进入 `processing/done/error`，服务进程不退出
- **覆盖风险**: 单个坏视频或坏帧导致整个 AiCam 进程退出，9087 无法访问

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

## TC-UI-031: 人脸/人形趋势图点击日期可跳转到录像检索 [ ]

- **关联**: FEAT-009, FEAT-010, FEAT-013
- **层级**: 前端测试 / E2E 测试
- **前置条件**: 已存在至少一个人脸身份或人形身份卡片，且近 7 天趋势图中至少一天有出现记录
- **步骤**:
  1. 在 `/persons` 点击某个人脸身份卡片趋势图中某一天的柱状条或日期文本
  2. 断言页面跳转到 `/search?mode=face&person_id=...&date_from=YYYY-MM-DD&date_to=YYYY-MM-DD`
  3. 在 `/bodies` 点击某个人形身份卡片趋势图中某一天的柱状条或日期文本
  4. 断言页面跳转到 `/search?mode=body&body_id=...&date_from=YYYY-MM-DD&date_to=YYYY-MM-DD`
- **期望结果**: 趋势图不仅展示统计，还能通过柱状条或日期文本直接下钻到对应日期的录像检索结果，并自动应用身份与日期过滤
- **覆盖风险**: 趋势图仅作展示，无法直接查看当天相关录像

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

## TC-EVT-031A: 危险事件识别高级设置保存与范围校验 [ ]

- **关联**: FEAT-007, FEAT-012
- **层级**: API / 前端测试
- **前置条件**: 系统设置接口可用
- **步骤**:
  1. GET `/api/settings`
  2. PUT `/api/settings` 保存 `danger_zone_confidence=0.9`、`fall_aspect_ratio_threshold=1.8`、`fall_confidence=0.7`、`child_alone_confidence=0.85`、`stranger_near_child_distance_ratio=0.2`、`stranger_near_child_confidence=0.75`
  3. PUT 保存越界值，例如 `stranger_near_child_distance_ratio=1.5`
- **期望结果**: 合法值可保存并回读；越界值返回 400，不写入配置
- **覆盖风险**: 危险事件设置只是展示文案，或非法阈值进入规则引擎导致误报/漏报

## TC-EVT-031B: 危险事件设置页展示真实规则参数 [ ]

- **关联**: FEAT-007, FEAT-012
- **层级**: 前端测试
- **前置条件**: `/settings` 可正常加载
- **步骤**:
  1. 打开 `/settings`
  2. 检查“危险事件识别设置”面板
  3. 修改其中一项后点击“保存设置”
- **期望结果**: 面板展示真实规则参数控件；保存时调用真实 `PUT /api/settings` 字段，而不是只改前端本地状态
- **覆盖风险**: 页面看起来有设置项，但分析链路完全不读取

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

## TC-EVT-037A: 跌倒规则使用可配置宽高比阈值 [ ]

- **关联**: FEAT-007, FEAT-012
- **层级**: 规则单元测试
- **前置条件**: 规则引擎支持注入 `fall_aspect_ratio_threshold`
- **步骤**:
  1. 使用默认阈值 `1.5` 对 `w/h=1.6` 的人形执行规则
  2. 使用更高阈值 `2.0` 对同一人形执行规则
- **期望结果**: 默认阈值触发 `fall`；提高阈值后不触发
- **覆盖风险**: 设置项保存成功但规则仍使用旧硬编码 1.5

## TC-EVT-037B: 陌生人靠近孩子规则使用可配置距离比例 [ ]

- **关联**: FEAT-007, FEAT-012
- **层级**: 规则单元测试
- **前置条件**: 规则引擎支持注入 `stranger_near_child_distance_ratio`
- **步骤**:
  1. 使用默认比例 `0.15` 运行 child/stranger 邻近规则
  2. 使用更低比例 `0.05` 对同一输入再次运行
- **期望结果**: 默认比例触发 `stranger_near_child`；更低比例下不触发
- **覆盖风险**: UI 中距离阈值可调，但规则判定范围不变
- **期望结果**: 不生成人形身份；两条 detection 保留为未归类样本
- **覆盖风险**: 远景、路人、偶发误检生成大量噪声身份

## TC-DANGER-038: 跌倒规则拒绝单帧误报 [x]

- **关联**: FEAT-007, FEAT-012
- **层级**: 规则单元测试
- **前置条件**: 单帧人形 bbox 宽高比超过阈值，但没有连续轨迹证据
- **步骤**:
  1. 构造 1 帧 `FrameObservation`
  2. 调用 `RuleEngine.EvaluateVideo`
- **期望结果**: 不生成 `fall` 事件
- **覆盖风险**: 单帧 bbox 异常导致大量跌倒误报

## TC-DANGER-039: 跌倒规则必须达到持续时间 [x]

- **关联**: FEAT-007, FEAT-012
- **层级**: 规则单元测试
- **前置条件**: 同一人形轨迹连续 2 帧横向躺倒，持续时间达到 `danger_fall_min_duration_sec`
- **步骤**:
  1. 构造同一轨迹 2 帧横向 bbox
  2. 调用 `RuleEngine.EvaluateVideo`
- **期望结果**: 生成 1 个 `fall` 事件，包含起止时间、bbox 和 detection_ids
- **覆盖风险**: 连续轨迹无法聚合或事件重复生成

## TC-DANGER-040: 危险区域只匹配当前摄像头 [x]

- **关联**: FEAT-007
- **层级**: 规则单元测试
- **前置条件**: camera 1 和 camera 2 都配置了危险区域，当前视频属于 camera 1
- **步骤**:
  1. 构造 child 轨迹落入 camera 2 区域但不落入 camera 1 区域
  2. 调用 `RuleEngine.EvaluateVideo`
- **期望结果**: 不生成 `danger_zone`；落入 camera 1 区域时才生成
- **覆盖风险**: 跨摄像头危险区域串用导致误报

## TC-DANGER-041: 未知身份不触发儿童语义规则 [x]

- **关联**: FEAT-007
- **层级**: 规则单元测试
- **前置条件**: 同一人形轨迹分类为 `unknown`
- **步骤**:
  1. 构造 unknown 轨迹连续出现
  2. 调用 `RuleEngine.EvaluateVideo`
- **期望结果**: 不生成 `child_alone` 或 `stranger_near_child`
- **覆盖风险**: 未识别身份被错误当成儿童或陌生人

## TC-DANGER-042: 视频完成后聚类结果驱动危险事件 [ ]

- **关联**: FEAT-007
- **层级**: 集成测试
- **前置条件**: 视频已写入 person detections，body 聚类后回填 `body_identity_id`，该 body 已绑定人脸身份并分类为 `child`
- **步骤**:
  1. 执行 Analyzer 完成该视频检测与聚类
  2. 查询 `events`
- **期望结果**: 危险事件在聚类后生成，`events.evidence_json`、`rule_version`、`detection_ids` 均有真实值
- **覆盖风险**: Analyzer 仍在聚类前用空分类 map 生成事件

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

## TC-DASH-050: 仪表盘首屏先渲染、分区异步回填 [ ]

- **关联**: FEAT-009
- **层级**: 前端测试
- **前置条件**: 仪表盘各接口存在不同响应耗时
- **步骤**:
  1. 打开仪表盘页面
  2. 模拟 `system status`、`events`、`timeline`、`cameras`、`inference status` 分别延迟返回
  3. 在请求未完成前观察页面
  4. 按接口完成顺序逐步观察页面替换
- **期望结果**: 页面标题、容器和占位态立即显示；每个分区在自身接口完成后独立替换为真实数据；不再出现整页等待所有接口完成后才整体渲染
- **覆盖风险**: 仪表盘因单个慢接口阻塞整页，用户感知为“页面卡死”
## TC-EVT-051: 最近事件区域展示真实事件并支持持久化已查看 [ ]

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

## TC-DASH-051B: 最近活动混合展示三类检测并统一查看状态 [x]

- **关联**: FEAT-003, FEAT-004, FEAT-006, FEAT-009
- **层级**: 前端测试
- **前置条件**: 仪表盘接口返回人脸 appearance、人形 appearance 和危险事件
- **步骤**:
  1. 打开仪表盘
  2. 查看“最近活动”标题、未查看计数和卡片列表
  3. 对人脸、人形、危险事件分别检查卡片布局
  4. 点击人脸或人形卡片的“标为已查看”
- **期望结果**: 标题不再显示“危险事件未查看”，而是显示全部活动未查看数；人脸、人形、危险事件卡片统一展示缩略图、类型、置信度、身份/事件名称、摄像头、时间、持续时间或事件状态、录像文件和查看按钮；人脸/人形点击后在当前页面标为已查看，危险事件点击后调用持久化 reviewed API
- **覆盖风险**: 最近活动实际混合三类数据但标题和布局仍按危险事件设计，人脸/人形缺少查看状态导致无法管理已看内容

## TC-EVT-052: 点击最近事件进入真实事件详情页 [ ]

- **关联**: FEAT-006, FEAT-009
- **层级**: 前端 / E2E 测试
- **前置条件**: 至少存在 1 条真实事件
- **步骤**:
  1. 打开仪表盘
  2. 点击一条最近事件卡片或“查看全部事件”
  3. 检查事件详情页是否加载该事件
- **期望结果**: 跳转到真实事件页，展示真实事件详情、时间、摄像头、置信度和查看状态
- **覆盖风险**: 卡片点击无效或仍跳到无关页面

## TC-EVT-053: 事件记录页展示真实截图、结束时间与关联录像上下文 [ ]

- **关联**: FEAT-006, FEAT-009
- **层级**: API / 前端测试
- **前置条件**: 数据库中已有真实事件；若 `events.snapshot_path` 为空，则存在同时间点相关 detection 缩略图
- **步骤**:
  1. 调用 `GET /api/search/events`
  2. 打开 `/events?event_id=<真实事件ID>`
  3. 检查左侧事件卡片预览图与右侧详情截图区
  4. 检查开始时间、结束时间、关联摄像头、涉及人物、关联录像与打开录像检索按钮
- **期望结果**: 事件页优先展示真实事件截图，缺失时回退到真实 detection 缩略图；开始/结束时间和录像上下文来自真实后端字段；打开录像检索时带上真实筛选上下文
- **覆盖风险**: 事件页继续显示占位黑框、空结束时间、无关联录像上下文，导致用户无法从事件追溯原视频

## TC-EVT-054: 左侧导航暴露危险事件一级入口 [ ]

- **关联**: FEAT-006
- **层级**: 前端测试 / E2E 测试
- **前置条件**: 应用正常加载
- **步骤**:
  1. 打开任意页面
  2. 检查左侧一级导航是否存在“危险事件”
  3. 点击“危险事件”
  4. 检查是否进入 `/events`
- **期望结果**: 用户可从左侧一级导航直接进入危险事件管理页面，且当前导航高亮正确
- **覆盖风险**: 事件页虽然存在，但没有主导航入口，用户无法发现或快速进入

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

## TC-SUM-052A: 每日摘要风险事件分布展示真实条形分布与占比 [ ]

- **关联**: FEAT-005, FEAT-011
- **层级**: 前端测试
- **前置条件**: 某日期 summary 的 `event_type_counts` 至少包含 2 类风险事件
- **步骤**:
  1. 打开 `/summary`
  2. 检查“风险事件分布”区域标题和说明文案
  3. 检查每个风险类型是否显示名称、次数、占比与条形长度
- **期望结果**: 页面明确说明“按事件类型统计当日命中次数”；每类事件显示真实次数和占比；不同事件类型之间有明显长度差异的分布条，不再只是标题配数字列表
- **覆盖风险**: 区域名叫“分布”但没有分布图和统计口径，用户无法理解数据含义

## TC-SUM-052B: 每日摘要展示人形身份摘要与危险事件摘要 [ ]

- **关联**: FEAT-005, FEAT-011, FEAT-013
- **层级**: 集成 / 前端测试
- **前置条件**: 某日期 summary 记录同时包含 `persons`、`bodies`、`danger_events`
- **步骤**:
  1. 调用 `GET /api/summaries?date=...`
  2. 打开 `/summary`
  3. 检查“人脸身份摘要”下方是否继续展示“人形身份摘要”
  4. 检查“人形身份摘要”下方是否继续展示“危险事件摘要”
- **期望结果**: 页面按真实摘要结构展示三层摘要区块；人形身份摘要显示标签、分类、出现次数与时间段；危险事件摘要显示事件类型、次数与代表时间段
- **覆盖风险**: 摘要页只有人脸摘要，用户无法在同一页面查看当天的人形候选与危险事件明细摘要

## TC-SUM-052C: 每日摘要四项指标按小时柱状图展示并可跳转 [x]

- **关联**: FEAT-005, FEAT-009, FEAT-010, FEAT-011
- **层级**: 后端集成 / 前端测试
- **前置条件**: 某日期 summary 内容包含 `hourly_face_appearances`、`hourly_body_appearances`、`hourly_events`、`hourly_activity`
- **步骤**:
  1. 调用 `GET /api/summaries?date=...`
  2. 打开 `/summary`
  3. 检查“人脸出现 / 人形出现 / 危险事件 / 活动片段数”四项均渲染 0-23 点共 24 根柱子
  4. 点击某小时柱子
- **期望结果**: 四项指标都按小时柱状图展示；点击人脸/人形/活动柱跳转到 `/search` 并携带 `camera_id/date_from/date_to/hour`，点击危险事件柱跳转到 `/events` 并携带相同上下文
- **覆盖风险**: 摘要页只有总数，无法定位具体小时；或只有一项图表可跳转，其余指标仍停留在静态数字

## TC-SUM-052D: 每日摘要默认聚合全部摄像头且支持顶部摄像头筛选 [x]

- **关联**: FEAT-005, FEAT-011
- **层级**: 前端测试
- **前置条件**: 某日期存在至少 2 个摄像头的 summary 记录，且人脸、人形、危险事件与小时统计不完全相同
- **步骤**:
  1. 打开 `/summary`
  2. 选择目标日期，保持摄像头筛选为“全部摄像头”
  3. 检查页面是否只显示一张“全部摄像头”摘要卡
  4. 将顶部摄像头筛选切换为某个具体摄像头
- **期望结果**: 默认摘要卡合并所有摄像头统计、身份摘要、危险事件摘要和小时柱状图；切换摄像头后只展示该摄像头摘要；摘要卡内部不再出现摄像头/日期二次筛选
- **覆盖风险**: 每日摘要按摄像头拆成多张卡导致页面冗长，或筛选位置分散导致用户误以为需要逐个摄像头查看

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

## TC-RUNTIME-054: worktree 启动自动避让 Web / sidecar 端口冲突 [ ]

- **关联**: FEAT-012
- **层级**: 集成测试
- **前置条件**: 默认端口 `8080/9090` 已被其他进程占用；当前实例从 Codex worktree 启动
- **步骤**:
  1. 模拟 `cwd` 为 worktree 路径
  2. 启动端口分配逻辑
  3. 检查实际选中的 Web / sidecar 端口
- **期望结果**: 当前实例不会抢占 `8080/9090`，而是选择稳定偏移后的可用端口，并输出真实监听地址
- **覆盖风险**: 多个 worktree 抢同一端口，用户打开浏览器后连到错误实例

## TC-RUNTIME-055: 主仓库默认端口未占用时保持 8080 / 9090 [ ]

- **关联**: FEAT-012
- **层级**: 单元 / 集成测试
- **前置条件**: 当前运行目录为主仓库目录；默认端口空闲
- **步骤**:
  1. 以主仓库路径执行端口分配逻辑
  2. 检查输出端口
- **期望结果**: 仍使用 `8080/9090`，不因为新策略改变主仓库默认访问地址
- **覆盖风险**: 修复 worktree 冲突时误伤主仓库的固定地址习惯

## TC-RUNTIME-056: worktree 首次启动从主数据库快照初始化本地 SQLite [ ]

- **关联**: FEAT-012
- **层级**: 单元 / 集成测试
- **前置条件**:
  - 当前运行目录为 Git worktree
  - worktree 本地 `data/db/index.db` 不存在
  - 主仓库 `data/db/index.db` 已存在并包含测试数据
- **步骤**:
  1. 解析 worktree 对应的主仓库根目录
  2. 执行运行时数据库准备逻辑
  3. 打开 worktree 本地数据库并读取测试数据
- **期望结果**:
  - worktree 本地数据库被创建
  - 数据内容与主仓库快照一致
  - 日志或返回值标记本次使用了主库快照初始化
- **覆盖风险**: worktree 从空库起步导致页面看起来“数据丢了”，或误共享主库造成并发写冲突

## TC-RUNTIME-057: worktree 本地数据库已存在时不得重复覆盖 [ ]

- **关联**: FEAT-012
- **层级**: 单元测试
- **前置条件**:
  - 当前运行目录为 Git worktree
  - 主仓库数据库存在
  - worktree 本地数据库也已存在且包含独立数据
- **步骤**:
  1. 再次执行运行时数据库准备逻辑
  2. 读取 worktree 本地数据库内容
- **期望结果**:
  - 现有 worktree 数据库保持不变
  - 不会再次从主库覆盖
  - 返回值或日志明确本次未执行快照初始化
- **覆盖风险**: worktree 调试数据被主库覆盖，导致本地复现环境不稳定

## TC-PERF-058: sidecar detect 返回分段耗时与检测数量 [x]

- **关联**: FEAT-001, FEAT-004, FEAT-007
- **层级**: 推理 / API 测试
- **前置条件**: GPU-only sidecar 已就绪
- **步骤**:
  1. POST 一帧 JPEG 到 `/detect`
  2. 读取响应中的 `timings` 和 `counts`
- **期望结果**: 返回 `decode_ms/person_ms/face_ms/pose_ms/total_ms` 与 `persons/faces/poses` 数量；GPU-only 状态不变
- **覆盖风险**: 只能看到总耗时，无法定位 person/face/pose 哪段拖慢

## TC-PERF-059: sidecar recognize 返回人脸与人形识别耗时 [x]

- **关联**: FEAT-001, FEAT-013
- **层级**: 推理 / API 测试
- **前置条件**: GPU-only sidecar 已就绪
- **步骤**:
  1. POST 人脸 crop 到 `/recognize`
  2. POST 人形 crop 到 `/recognize-body`
- **期望结果**: 两个接口都返回 embedding 和 `timings.total_ms`，且分别包含 `face_recognize_ms` / `body_recognize_ms`
- **覆盖风险**: embedding 小模型耗时被主检测耗时掩盖

## TC-PERF-060: 分析任务持久化 performance_json 并通过任务 API 返回 [x]

- **关联**: FEAT-009, FEAT-012
- **层级**: 集成测试
- **前置条件**: 已存在完成的分析任务
- **步骤**:
  1. 写入或更新任务的 `performance_json`
  2. GET `/api/tasks`
  3. 检查返回对象中的 `performance`
- **期望结果**: API 返回结构化性能摘要；旧任务没有性能数据时兼容为空对象
- **覆盖风险**: 性能只写日志，任务完成后无法回看

## TC-PERF-061: 任务管理页展示性能明细 [x]

- **关联**: FEAT-012
- **层级**: 前端测试
- **前置条件**: `/api/tasks` 返回包含 `performance` 的任务
- **步骤**:
  1. 打开 `/tasks`
  2. 查看任务行下方性能明细
- **期望结果**: 展示总耗时、处理速度、最慢阶段、帧数和检测数量；无性能数据时显示真实空状态
- **覆盖风险**: 后端已有打点但用户无法在界面判断瓶颈

## TC-TASK-063: 任务管理接口返回分页结果 [ ]

- **关联**: FEAT-012
- **层级**: 集成测试
- **前置条件**: 已存在多条 `analysis_tasks`
- **步骤**:
  1. GET `/api/tasks?limit=10&offset=10`
  2. 检查响应结构和任务条目
- **期望结果**: 返回 `items/total/limit/offset`；`items` 只包含当前页任务，`total` 为筛选条件下的真实总数
- **覆盖风险**: 任务量增大后前端一次性拉取全部任务导致页面卡顿或遗漏分页状态

## TC-TASK-063B: 任务管理页按摄像头聚合展示 [ ]

- **关联**: FEAT-012
- **层级**: 前端测试
- **前置条件**: `/tasks` 返回 25 条录像级任务，归属于 9 个真实摄像头，且存在 `@eaDir` 等系统摄像头脏数据
- **步骤**:
  1. 打开 `/tasks`
  2. 检查任务列表行数与摄像头聚合结果
  3. 勾选全部行
- **期望结果**: 页面默认按真实摄像头聚合展示 9 行，不展示 `@eaDir`；每行展示该摄像头录像数、最新任务状态和检测汇总；全选后批量操作按摄像头集合提交
- **覆盖风险**: 录像级任务过多导致用户误以为任务数异常，系统目录污染摄像头列表

## TC-TASK-063D: 单连接 SQLite 下任务聚合接口不得死锁 [x]

- **关联**: FEAT-012
- **层级**: 集成测试
- **前置条件**: SQLite 连接池 `MaxOpenConns=1`，存在多个摄像头及多条分析任务
- **步骤**:
  1. 调用 `GetAnalysisTaskSummariesPage`
  2. 在超时时间内等待返回
  3. 同时检查每个摄像头都包含最新任务信息
- **期望结果**: 接口快速返回摄像头聚合结果；不得在读取聚合 `rows` 时再次查询最新任务导致连接池自锁
- **覆盖风险**: 任务页轮询与后台调度竞争数据库连接时，全站 API 被 RWMutex 写等待阻塞

## TC-TASK-063C: Linux/NVIDIA 容器 ffmpeg 抽帧失败不能标记 done [ ]

- **关联**: FEAT-001, FEAT-012
- **层级**: 集成测试
- **前置条件**: 容器运行在 Linux/NVIDIA CUDA 环境，输入视频可被 `ffmpeg -ss 0 -i file -frames:v 1` 正常抽出 JPEG
- **步骤**:
  1. Analyzer 构建 fps 抽帧参数
  2. 执行分析任务
  3. 检查任务状态、错误信息和检测结果
- **期望结果**: Linux 环境不使用 macOS `videotoolbox`；ffmpeg 返回错误或抽到 0 帧时任务标记为 error 并展示真实错误；能抽到帧时进入 sidecar 检测并产生真实性能数据
- **覆盖风险**: ffmpeg 因平台硬件加速参数错误抽 0 帧，但任务仍显示 done，导致人脸/人形/危险事件全部为空

## TC-TASK-063A: 任务管理接口支持按日期过滤 [ ]

- **关联**: FEAT-012
- **层级**: 集成测试
- **前置条件**: 已存在不同录像日期的多条 `analysis_tasks`
- **步骤**:
  1. GET `/api/tasks?date=2026-06-16`
  2. 检查响应任务列表
- **期望结果**: 只返回录像日期为 `2026-06-16` 的任务，`total` 也按日期过滤后的真实总数返回
- **覆盖风险**: 前端日期筛选只是本地假筛选，或筛到了任务创建时间而不是录像日期

## TC-TASK-064: 任务行重新检测会清理旧结果并重新入队 [ ]

- **关联**: FEAT-012
- **层级**: 集成测试 / 前端测试
- **前置条件**: 某录像已有完成任务、检测结果、appearance、事件和每日摘要
- **步骤**:
  1. POST `/api/tasks/{id}/rerun`
  2. 查询该录像的检测、appearance、事件、摘要和新任务
- **期望结果**: 原 detections、appearance、事件、摘要被清理；`video_files` 重置为 pending；创建新的 analyze 任务
- **覆盖风险**: 重新检测只改前端状态、旧结果重复统计、旧摘要或旧事件污染重跑结果

## TC-TASK-064A: 任务行重新聚合仅重建身份与 appearance [ ]

- **关联**: FEAT-003, FEAT-004, FEAT-009, FEAT-012, FEAT-013
- **层级**: 集成测试 / 前端测试
- **前置条件**: 某录像已有 face/person detections、旧 identity_appearances 和旧 person/body 聚类结果
- **步骤**:
  1. 修改系统设置中的人脸或人形聚类参数
  2. POST `/api/tasks/{id}/reaggregate`
  3. 查询该录像 detections、identity_appearances、persons、body_identities、events
- **期望结果**:
  - detections 保留不变
  - identity_appearances 被删除后按新参数重建
  - persons / body_identities 按新聚类参数更新
  - events 不会因为重新聚合被重建或重新推理
- **覆盖风险**: 重新聚合误触发全量重分析，或聚类参数改完后无法作用于历史 detections

## TC-TASK-064B: 任务页支持按摄像头集合 + 多日期批量重新检测 [ ]

- **关联**: FEAT-012
- **层级**: 集成测试 / 前端测试
- **前置条件**: `/tasks` 返回多条任务
- **步骤**:
  1. 在任务页勾选一个或多个任务行
  2. 点击“批量重新检测”
  3. 在弹窗中多选日期并提交
  4. 检查对应 API 请求
- **期望结果**: 前端向真实批量接口提交 `camera_ids + dates`；后端按所选摄像头在所选日期下命中的录像逐个重建分析任务
- **覆盖风险**: 批量操作只改前端状态、仍按 `task_ids` 发送、误处理未勾选摄像头或错误日期

## TC-TASK-064C: 任务页支持按摄像头集合 + 多日期批量重新聚合 [ ]

- **关联**: FEAT-003, FEAT-004, FEAT-012, FEAT-013
- **层级**: 集成测试 / 前端测试
- **前置条件**: `/tasks` 返回多条任务，且这些录像已有 detections
- **步骤**:
  1. 在任务页勾选一个或多个任务行
  2. 点击“批量重新聚合”
  3. 在弹窗中多选日期并提交
  4. 检查对应 API 请求与后端结果
- **期望结果**: 前端向真实批量接口提交 `camera_ids + dates`；后端逐条重建这些摄像头在这些日期下的聚类与 appearance，不重新推理
- **覆盖风险**: 批量重聚合遗漏部分选中项、仍按单任务语义发送、错误触发重新检测

## TC-TASK-064D: 任务页显式全选/清空勾选 [ ]

- **关联**: FEAT-012
- **层级**: 前端测试
- **前置条件**: `/tasks` 返回至少两条任务
- **步骤**:
  1. 点击“全部勾选”
  2. 检查当前页所有任务行都进入已选状态
  3. 点击“清空勾选”
- **期望结果**: 当前页勾选状态、批量计数和按钮可用性都同步更新
- **覆盖风险**: 无显式全选入口、勾选状态残留、批量操作计数错误

## TC-SEARCH-065A: 检索结果包含未识别人脸 appearance [ ]

- **关联**: FEAT-003, FEAT-009
- **层级**: 集成测试
- **前置条件**: 某日期存在 `detection_type='face'` 且 `person_id IS NULL` 的检测记录
- **步骤**:
  1. 调用 `GET /api/search/faces?date_from=...&date_to=...`
  2. 检查返回结果
- **期望结果**: 返回中包含 `identity_label='未识别人脸'` 的连续出现片段，而不是空结果
- **覆盖风险**: 未聚类人脸被检索接口完全吞掉

## TC-SEARCH-065B: 检索结果包含未识别人形 appearance [ ]

- **关联**: FEAT-004, FEAT-009
- **层级**: 集成测试
- **前置条件**: 某日期存在 `detection_type='person'` 且 `body_identity_id IS NULL` 的检测记录
- **步骤**:
  1. 调用 `GET /api/search/bodies?date_from=...&date_to=...`
  2. 检查返回结果
- **期望结果**: 返回中包含 `identity_label='未识别人形'` 的连续出现片段，而不是空结果
- **覆盖风险**: 未聚类人形被检索接口完全吞掉

## TC-SUMMARY-065C: 每日摘要展示未识别人脸/未识别人形 [ ]

- **关联**: FEAT-011
- **层级**: 集成测试 + 前端测试
- **前置条件**: 当天存在未聚类的人脸或人形 detection
- **步骤**:
  1. 生成该日期摘要
  2. 打开每日摘要页
- **期望结果**: 人脸身份摘要 / 人形身份摘要中出现“未识别人脸”或“未识别人形”条目，并展示真实出现次数与时间段
- **覆盖风险**: 摘要只显示已聚类身份，未识别命中被误判为 0

## TC-OVERLAY-065: 人脸命中播放器返回逐帧框时间线 [ ]

- **关联**: FEAT-003, FEAT-012
- **层级**: 集成测试
- **前置条件**: 某个 face appearance 已存在，且同时间段内存在多条 `detection_type='face'` 记录
- **步骤**:
  1. 调用 `GET /api/videos/{id}/overlay?mode=face&appearance_id=...`
  2. 检查返回的 `frames[].boxes[].bbox/label/confidence`
- **期望结果**: 返回按 `frame_offset_sec` 升序的人脸框时间线，只包含该 appearance 关联身份的人脸检测
- **覆盖风险**: 播放器能跳到命中时间，但没有逐帧框或串到其他身份

## TC-OVERLAY-066: 危险事件在 detection_ids 为空时回退到时间窗内人形框 [ ]

- **关联**: FEAT-007, FEAT-012
- **层级**: 集成测试
- **前置条件**: 某条 event 的 `detection_ids=[]`，但同录像同时间窗内存在 `detection_type='person'` 记录
- **步骤**:
  1. 调用 `GET /api/videos/{id}/overlay?mode=event&event_id=...`
  2. 检查返回 frames 是否来自事件时间窗内的人形 detections
- **期望结果**: 返回危险事件对应的人形框时间线，不因 `detection_ids` 为空而丢失框
- **覆盖风险**: 事件播放器只有静态截图，无法在视频里看到危险对象

## TC-OVERLAY-066B: 危险事件优先使用触发 detection 的逐帧框 [ ]

- **关联**: FEAT-007, FEAT-012
- **层级**: 集成测试
- **前置条件**: 某条 event 同时保存了 `detection_ids` 与静态 `bbox`
- **步骤**:
  1. 调用 `GET /api/videos/{id}/overlay?mode=event&event_id=...`
  2. 检查 `frames[].boxes[].bbox` 是否来自 `detection_ids` 对应的 person detection，且可随时间变化
- **期望结果**: 危险事件播放器优先框住触发危险规则的人形检测对象；只有没有 detection 明细时才使用事件静态 `bbox`
- **覆盖风险**: 跌倒/躺倒等事件使用静态或错误框，无法像摄像头检测画面一样跟随目标对象

## TC-OVERLAY-066C: 未识别人脸/人形检索结果也能返回目标框 [ ]

- **关联**: FEAT-003, FEAT-004, FEAT-009
- **层级**: 集成测试
- **前置条件**: 检索结果为“未识别人脸”或“未识别人形”，没有 `identity_appearances.id`
- **步骤**:
  1. 调用 `/api/videos/{id}/overlay?mode=face&start_offset_sec=...&end_offset_sec=...`
  2. 调用 `/api/videos/{id}/overlay?mode=body&start_offset_sec=...&end_offset_sec=...`
- **期望结果**: 返回对应时间窗内 `person_id IS NULL` 的人脸框和 `body_identity_id IS NULL` 的人形框，播放器仍能框住具体目标对象
- **覆盖风险**: 未聚类结果只有命中时间段横条，没有目标框，用户无法确认具体检测对象

## TC-OVERLAY-067: 播放器按当前时间渲染并阶梯更新检测框 [ ]

- **关联**: FEAT-012
- **层级**: 前端测试
- **前置条件**: `VideoPlayer` 已拿到多帧 overlay timeline
- **步骤**:
  1. 打开播放器并触发 metadata 加载
  2. 将 `currentTime` 依次推进到两个检测帧之间
  3. 观察 overlay 框和标签
- **期望结果**: 播放器按最近检测帧和下一检测帧更新框；当存在下一帧时，框位置随当前播放时间线性插值
- **覆盖风险**: 框不跟时间走、频繁闪烁或出现错误插值

## TC-OVERLAY-068: 播放器在人脸/人形检测帧之间插值移动框 [ ]

- **关联**: FEAT-003, FEAT-004, FEAT-012
- **层级**: 前端测试
- **前置条件**: `VideoPlayer` 已拿到同一对象在相邻时间点的两帧 bbox
- **步骤**:
  1. 打开播放器并加载 overlay timeline
  2. 将播放时间推进到两帧中间
  3. 读取渲染出的检测框位置
- **期望结果**: 检测框位置按当前播放时间在线性插值位置显示，而不是固定停留在上一帧
- **覆盖风险**: 人脸、人形、危险事件框不随对象移动，用户误以为识别对象错位

## TC-OVERLAY-069: 人脸/人形 overlay 支持同视频身份轨迹 [ ]

- **关联**: FEAT-003, FEAT-004, FEAT-012
- **层级**: 集成测试
- **前置条件**: 同一身份在同一视频中有多个 appearance
- **步骤**:
  1. 调用 `GET /api/videos/{id}/overlay?mode=face&appearance_id=...&scope=video`
  2. 调用 `GET /api/videos/{id}/overlay?mode=body&appearance_id=...&scope=video`
- **期望结果**: 返回同一身份在该视频内的完整检测帧轨迹，而不是只返回当前 appearance 片段
- **覆盖风险**: 点击单个检索结果后，播放器只能显示一帧框，无法随播放显示同一对象后续移动

## TC-OVERLAY-070: 三类检测播放器只在命中时间范围内显示框并高亮控制条 [ ]

- **关联**: FEAT-003, FEAT-004, FEAT-007, FEAT-012
- **层级**: 前端测试
- **前置条件**: 人脸、人形、危险事件三类结果均包含 `start_offset_sec/end_offset_sec`，危险事件可为单帧命中
- **步骤**:
  1. 分别在录像检索人脸模式、人形模式、危险事件模式或危险事件详情页打开播放器
  2. 检查控制条中命中时间范围是否以加粗或不同颜色显著高亮
  3. 将播放时间移动到命中范围内，检查画面上是否绘制当前检测对象框
  4. 将播放时间移动到命中范围外，检查检测框是否隐藏
- **期望结果**: 三类检测都只在命中时间范围内显示真实检测框；控制条明确标识命中范围；单帧命中按最小 1 秒采样窗口展示，避免时间段和检测框不可见
- **覆盖风险**: 检测框长期停留在非命中时间、控制条无法看出命中区间、危险事件单帧命中因时间过短看不到框

## TC-PLAYER-071: 统一播放器支持慢放与快放 [x]

- **关联**: FEAT-003, FEAT-004, FEAT-007, FEAT-009
- **层级**: 前端测试
- **前置条件**: 任一人脸、人形或危险事件检索结果可打开共享录像播放器
- **步骤**:
  1. 打开播放器并检查默认速度显示
  2. 点击“快放”按钮
  3. 再点击“慢放”按钮
  4. 检查原生 video 元素的 `playbackRate`
- **期望结果**: 默认显示 `1x`；快放按档位提升，慢放按档位降低；当前速度文案与 `<video>.playbackRate` 始终一致，速度被限制在 `0.25x` 到 `16x`
- **覆盖风险**: 不同页面复用播放器时速度控件缺失，或 UI 显示速度但真实播放器未变速

  3. 在任务管理页点击行内“重新检测”按钮
- **期望结果**: 旧检测、appearance、关联事件和同日摘要被清理；录像状态回到 `pending`；新建 `pending analyze` 任务；前端刷新分页列表并显示真实状态
- **覆盖风险**: 重新检测只改前端状态、旧结果重复统计、旧摘要或旧事件污染重跑结果

## TC-PERF-062: ffmpeg pipe 使用缓冲读取降低读帧开销 [x]

- **关联**: FEAT-001, FEAT-004, FEAT-007
- **层级**: 单元测试 / 性能回归测试
- **前置条件**: 存在连续 JPEG 帧模拟 ffmpeg stdout
- **步骤**:
  1. 将多帧 JPEG 拼接为模拟 pipe 数据
  2. 使用 Analyzer 的帧 reader 包装底层 reader
  3. 连续调用 `nextJPEG` 读取全部帧
  4. 统计底层 reader 的实际 `Read` 次数
- **期望结果**: 所有 JPEG 帧可正确解析；底层读取次数显著小于 JPEG 字节数，证明没有退化成每字节一次底层 pipe 读取
- **覆盖风险**: `ffmpeg_read_ms` 被 Go 端无缓冲按字节读取放大，误判为硬件解码或 GPU 推理瓶颈

## TC-PERF-063: sidecar batch detect 返回逐帧结果与耗时 [x]

- **关联**: FEAT-001, FEAT-004, FEAT-007
- **层级**: 推理 / API 测试
- **前置条件**: GPU-only sidecar 已就绪，准备两帧 JPEG
- **步骤**:
  1. 使用 `multipart/form-data` POST 到 `/batch-detect`
  2. 检查响应中的 `frames`
  3. 对比每个 `frame_id` 的 persons/faces/poses/counts/timings
- **期望结果**: 每帧都有独立结果、错误隔离和分段耗时；不使用 hex JSON 导致 payload 膨胀
- **覆盖风险**: batch 接口减少了 HTTP 次数但丢失帧顺序、错误或性能可观测性

## TC-PERF-064: sidecar batch recognize 返回人脸与人形 embedding [x]

- **关联**: FEAT-001, FEAT-013
- **层级**: 推理 / API 测试
- **前置条件**: GPU-only sidecar 已就绪，准备多个人脸 crop 与人形 crop
- **步骤**:
  1. POST 多个人脸 crop 到 `/batch-recognize`
  2. POST 多个人形 crop 到 `/batch-recognize-body`
  3. 检查返回的 `crop_id`、embedding 和 timings
- **期望结果**: 每个有效 crop 返回 embedding；空 crop 或坏图只影响对应 crop；GPU-only 状态不变
- **覆盖风险**: embedding 批量化后无法按 crop 回填 detection，或某个坏 crop 影响整个批次

## TC-PERF-071: ArcFace 不重复尝试 CoreML 不支持的模型级 batch [x]

- **关联**: FEAT-001, FEAT-003, FEAT-012
- **层级**: 推理单元测试 / 性能回归测试
- **前置条件**: ArcFace ONNX 在 CoreML 下输入支持动态 batch，但输出 shape 固定为 `[1,512]`
- **步骤**:
  1. 加载 FaceRecognizer
  2. 调用 `recognize_batch` 传入多个 face crop
  3. 检查执行路径
- **期望结果**: sidecar 识别模型不支持真 batch 后，直接逐 crop 调用单张推理；不得每批先触发一次必失败的 CoreML batch run；返回 embedding 数量和顺序不变
- **覆盖风险**: 每个 batch 都浪费约数百毫秒在已知失败的 CoreML batch 调度上，导致 `face_recognize_ms` 被无效开销放大

## TC-PERF-072: ROI 人脸补检通过 detect_batch 保持串行语义一致 [x]

- **关联**: FEAT-001, FEAT-004, FEAT-012
- **层级**: 推理单元测试 / 性能回归测试
- **前置条件**: 构造包含多个人形框的帧；SCRFD CoreML 模型可能不支持模型级 batch
- **步骤**:
  1. 对同一帧生成多个 `head_focus` / `upper_body` ROI
  2. 调用 ROI 人脸补检
  3. 检查 fake detector 的 `detect_batch` 调用和最终合并结果
- **期望结果**: ROI crop 通过一次批量接口传入；每个 ROI 保留自身阈值；坐标映射、去重和返回顺序与逐 ROI 串行检测一致；模型不支持真 batch 时不重复尝试失败的 batch run
- **覆盖风险**: ROI 批处理为了性能改变远景人脸召回、阈值或坐标映射

## TC-PERF-073: sidecar detect 内部并行不改变检测结果 [x]

- **关联**: FEAT-001, FEAT-004, FEAT-007
- **层级**: 推理单元测试 / 性能回归测试
- **前置条件**: 使用 fake detector / face detector / pose estimator，分别返回固定 persons/faces/poses
- **步骤**:
  1. 调用 sidecar `_detect_frame`
  2. 检查人形检测与全帧人脸检测可重叠执行
  3. 检查 ROI 人脸补检与姿态估计在拿到 person 后可重叠执行
  4. 对比返回 persons/faces/poses/counts/timings
- **期望结果**: 返回结果与串行语义一致；`total_ms` 按墙钟时间统计；任一阶段失败时只影响对应结果并记录 warning，不导致整帧崩溃
- **覆盖风险**: 并行化导致 CoreML session 竞争、漏检、重复检测或危险动作输入缺失

## TC-PERF-065: Analyzer 使用 batch detect 降低 HTTP 调用次数且 detection 计数不变 [x]

- **关联**: FEAT-001, FEAT-004, FEAT-007
- **层级**: 单元 / 集成测试
- **前置条件**: 使用 mock sidecar batch client 和多帧测试视频输入
- **步骤**:
  1. 运行 Analyzer 小批量分析
  2. 统计 batch detect 调用次数
  3. 检查 person/face/pose detections 与逐帧模式一致
- **期望结果**: 调用次数从 N 帧降为 `ceil(N/batch_size)`；`FrameOffsetSec`、timestamp 和 detection 计数不变
- **覆盖风险**: batch detect 优化改变时间线或检测结果

## TC-PERF-066: 无 person 帧跳过 pose 且有 person 帧仍执行 pose [x]

- **关联**: FEAT-004, FEAT-007
- **层级**: 推理 / 规则回归测试
- **前置条件**: sidecar 配置 `POSE_SKIP_WHEN_NO_PERSON=true`
- **步骤**:
  1. 模拟 person detector 返回空列表
  2. 调用 `/detect`
  3. 模拟 person detector 返回至少 1 人
  4. 再次调用 `/detect`
- **期望结果**: 无 person 时不调用 pose，返回 `pose_skipped=true`；有 person 时仍调用 pose；当前 RuleEngine 在有无 pose 输入下事件结果一致
- **覆盖风险**: 为提速误伤危险动作召回，或跳过 pose 后统计/任务状态异常

## TC-PERF-067: ffmpeg stdout 独立读取队列避免推理背压污染读帧耗时 [x]

- **关联**: FEAT-011
- **层级**: 单元 / 性能回归测试
- **前置条件**: 构造多帧 JPEG pipe 数据；Analyzer 下游消费可被模拟为慢消费者
- **步骤**:
  1. 使用 `streamJPEGFrames` 从 pipe 读取 JPEG 帧
  2. 在消费者读取前等待读取 goroutine 预读到有界队列
  3. 再逐帧消费队列并确认 EOF
- **期望结果**: 读取 goroutine 能在消费者处理前提前 drain 多帧数据；返回帧数量正确；EOF 正确传播；读取耗时仅来自 `nextJPEG`，不包含消费者推理等待
- **覆盖风险**: 本地磁盘视频分析时 `ffmpeg_read_ms` 被 GPU/HTTP 推理背压放大，误判为 ffmpeg/磁盘瓶颈

## TC-SUM-054: 每日摘要统计卡片可一键跳到录像检索 [ ]

- **关联**: FEAT-005, FEAT-009, FEAT-011
- **层级**: 前端测试
- **前置条件**: 某日某摄像头存在真实摘要记录
- **步骤**:
  1. 打开 `/summary`
  2. 点击“人脸出现”统计卡片
  3. 检查是否跳转到 `/search`
  4. 检查查询参数是否自动带上 `mode=face`、`camera_id`、`date_from`、`date_to`
  5. 返回后点击“人形出现”统计卡片
- **期望结果**: 录像检索自动切换到正确模式，并应用摘要对应的摄像头和日期过滤，无需用户重复设置
- **覆盖风险**: 摘要页统计只能看不能追，用户无法从聚合结果快速定位原始录像

## TC-SUM-055: 每日摘要危险事件卡片可一键跳到事件记录 [ ]

- **关联**: FEAT-005, FEAT-006, FEAT-011
- **层级**: 前端测试
- **前置条件**: 某日某摄像头存在真实摘要记录，且 `event_count > 0`
- **步骤**:
  1. 打开 `/summary`
  2. 点击“危险事件”统计卡片
  3. 检查是否跳转到 `/events`
  4. 检查查询参数是否自动带上 `camera_id`、`date_from`、`date_to`
- **期望结果**: 事件记录页自动应用摘要对应的摄像头和日期过滤，直接展示该摘要范围内的真实事件
- **覆盖风险**: 摘要页的危险事件统计无法下钻，用户只能看到总数却无法追到事件明细

## TC-CHART-056: 人脸/人形管理近 7 天趋势图在稀疏数据下仍可读 [ ]

- **关联**: FEAT-010, FEAT-013
- **层级**: 前端测试
- **前置条件**: 某个身份在最近 7 天内只有 1 天有 appearance 数据，其他日期为 0
- **步骤**:
  1. 打开 `/persons` 或 `/bodies`
  2. 查看身份卡片底部趋势图
- **期望结果**: 图表按最近 7 天固定槽位展示；只有 1 个数据点时，只出现 1 根柱子而不是整条铺满的色块；底部有日期刻度；无数据时显示明确空状态
- **覆盖风险**: 稀疏数据在 flex 拉伸后看起来像损坏的蓝条，用户无法理解原功能

## TC-SET-057: 系统设置支持身份分类管理 [ ]

- **关联**: FEAT-010, FEAT-012, FEAT-013
- **层级**: 前端 / API 测试
- **前置条件**: 已打开 `/settings`
- **步骤**:
  1. 检查“身份分类管理”区块存在
  2. 新增一个自定义分类，如 `访客`
  3. 保存设置
  4. 刷新页面后再次读取设置
- **期望结果**: 新分类真实落到 `GET /api/settings` 返回值中；系统设置页面回显该分类；不是只改本地状态
- **覆盖风险**: 分类管理只是前端占位，没有真实持久化

## TC-SET-058: 保留分类不可删除，自定义分类可删除 [ ]

- **关联**: FEAT-012
- **层级**: API / 前端测试
- **前置条件**: 设置中存在保留分类与至少 1 个自定义分类
- **步骤**:
  1. 尝试删除 `孩子`
  2. 尝试删除自定义分类
- **期望结果**: 保留分类删除入口禁用或后端拒绝；自定义分类可以删除并保存成功
- **覆盖风险**: 用户误删保留分类后导致规则语义缺失

## TC-SET-059: 人脸管理与人形管理消费真实分类配置 [ ]

- **关联**: FEAT-010, FEAT-012, FEAT-013
- **层级**: 前端测试
- **前置条件**: 设置中存在自定义分类 `访客`
- **步骤**:
  1. 打开 `/persons`
  2. 检查分类下拉中存在 `访客`
  3. 打开 `/bodies`
  4. 检查分类下拉中存在 `访客`
- **期望结果**: 人脸管理与人形管理都从真实设置读取分类，不再写死 `孩子/家人/陌生人/未分类`
- **覆盖风险**: 系统设置虽支持分类管理，但核心页面仍然使用硬编码分类列表

## TC-SET-060: 人脸管理与人形管理提供分类管理快捷入口 [ ]

- **关联**: FEAT-010, FEAT-012, FEAT-013
- **层级**: 前端测试 / E2E 测试
- **前置条件**: `/settings` 已存在身份分类管理区块
- **步骤**:
  1. 在 `/persons` 点击分类下拉旁的“管理分类”
  2. 断言跳转到 `/settings#identity-categories`
  3. 在 `/bodies` 点击分类下拉旁的“管理分类”
  4. 断言跳转到 `/settings#identity-categories`
- **期望结果**: 用户可从人脸管理和人形管理直接进入系统设置中的身份分类管理区域，无需手动切换菜单查找
- **覆盖风险**: 分类功能虽然存在，但入口太深，用户误以为页面不支持分类管理

## TC-UI-061: 日期输入框点击任意位置打开日期选择器 [x]

- **关联**: FEAT-009, FEAT-011, FEAT-012
- **层级**: 前端测试
- **前置条件**: 页面包含原生日期输入，例如录像检索的开始/结束日期、每日摘要日期、任务管理日期
- **步骤**:
  1. 打开包含日期筛选的页面
  2. 点击日期输入框文本区域，而不是只点击日历图标
  3. 聚焦日期输入框
- **期望结果**: 支持 `showPicker` 的浏览器会打开原生日期选择器；不支持时仍保留原生 date input 可输入能力
- **覆盖风险**: 用户只能点很小的日历图标才能选择日期，点击输入框主体没有任何反应

## TC-RAW-062: 搜索接口默认保持聚类后结果 [ ]

- **关联**: FEAT-003, FEAT-004, FEAT-008, FEAT-009
- **层级**: API 测试
- **前置条件**: 数据库中同时存在 face/person detections、identity_appearances 和危险事件
- **步骤**:
  1. 调用 `/api/search/faces`、`/api/search/bodies`、`/api/search/events`，不传 `view`
  2. 检查返回结构与现有 clustered 结果一致
- **期望结果**: 默认仍返回 appearance 或事件段，不因新增 raw 视图破坏现有页面
- **覆盖风险**: 新增 `view` 参数后导致旧页面和旧 API 调用语义改变

## TC-RAW-063: 人脸和人形 raw 检索返回原始检测样本 [ ]

- **关联**: FEAT-003, FEAT-004, FEAT-009, FEAT-010, FEAT-013
- **层级**: API / 前端测试
- **前置条件**: 某录像存在原始 face/person detections，部分已聚类，部分未聚类
- **步骤**:
  1. 调用 `/api/search/faces?view=raw`
  2. 调用 `/api/search/bodies?view=raw`
  3. 检查返回字段 `raw_detection_id/video_file_id/camera_id/frame_offset_sec/confidence/thumbnail_url/bbox/clustered_identity_id`
- **期望结果**: raw 结果逐帧返回真实检测样本；已聚类样本展示归属身份，未聚类样本保留为空或未归属文案
- **覆盖风险**: 检索页看得到原始样本，但管理页解释不了为什么没有聚类身份

## TC-RAW-064: 危险事件 raw 检索返回事件证据帧 [ ]

- **关联**: FEAT-007, FEAT-008, FEAT-009
- **层级**: API 测试
- **前置条件**: 危险事件包含 `detection_ids`，旧事件可缺少 `detection_ids`
- **步骤**:
  1. 调用 `/api/search/events?view=raw`
  2. 对有 `detection_ids` 的事件检查 raw 结果来自对应 detections
  3. 对缺少 `detection_ids` 的事件检查按 `video_file_id + start/end offset` 兜底返回证据帧
- **期望结果**: raw 事件结果是证据帧，不是最终事件段；字段包含 `event_id/raw_detection_id/bbox/frame_offset_sec`
- **覆盖风险**: 危险事件聚类前/后概念混淆，用户无法追踪事件证据来源

## TC-RAW-065: 四个页面默认聚类后并支持 URL 恢复 raw 状态 [ ]

- **关联**: FEAT-009, FEAT-010, FEAT-013, FEAT-014
- **层级**: 前端测试 / E2E 测试
- **前置条件**: 打开 `/search`、`/persons`、`/bodies`、`/events`
- **步骤**:
  1. 不带 `view` 参数打开四个页面
  2. 点击 `聚类前`
  3. 刷新页面或直接打开 `?view=raw`
- **期望结果**: 四个页面默认选中 `聚类后`；切换 raw 后 URL 写入 `view=raw`，刷新后保持 raw 状态
- **覆盖风险**: 用户切换后刷新丢状态，或默认口径不是最终管理数据

## TC-RAW-066: raw 管理页隐藏身份和事件管理操作 [ ]

- **关联**: FEAT-010, FEAT-013, FEAT-014
- **层级**: 前端测试
- **前置条件**: `/persons?view=raw`、`/bodies?view=raw`、`/events?view=raw` 均有 raw 数据
- **步骤**:
  1. 检查人脸 raw 卡片
  2. 检查人形 raw 卡片
  3. 检查危险事件 raw 证据帧
- **期望结果**: 人脸/人形 raw 卡片只支持查看录像和查看大图，不展示编辑、分类、合并、绑定；危险事件 raw 不展示“标记已查看”，并说明证据帧不是最终事件
- **覆盖风险**: 用户把原始检测样本当成可管理身份或最终事件，导致统计口径混乱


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
