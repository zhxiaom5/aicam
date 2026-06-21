import { useEffect, useMemo, useState } from 'react'
import { CheckSquare, ListTodo, RefreshCw, RotateCcw, Square } from 'lucide-react'
import { batchReaggregateTasks, batchRerunTasks, getCameras, getTaskSummaries, reaggregateTask, rerunTask } from '../lib/api'
import DateInput from '../components/DateInput'

const statusOptions = [
  { value: '', label: '全部状态' },
  { value: 'pending', label: '待处理' },
  { value: 'processing', label: '处理中' },
  { value: 'done', label: '已完成' },
  { value: 'error', label: '失败' },
]

const statusColor: Record<string, string> = {
  pending: 'var(--accent-yellow)',
  processing: 'var(--accent-blue)',
  done: 'var(--accent-green)',
  error: 'var(--accent-red)',
}

type TaskItem = {
  id: number
  videoFileId: number
  cameraId: number
  cameraName: string
  filePath: string
  fileName: string
  videoStartTime?: string
  taskType: string
  status: string
  priority?: number
  retryCount?: number
  errorMessage?: string
  createdAt?: string
  startedAt?: string
  completedAt?: string
  performance?: any
  videoCount?: number
  taskCount?: number
  aggregateDates?: string[]
}

type SelectedTaskMeta = {
  taskId: number
  cameraId: number
  cameraName: string
  dates: string[]
}

export default function TasksPage() {
  const [tasks, setTasks] = useState<TaskItem[]>([])
  const [totalTasks, setTotalTasks] = useState(0)
  const [cameras, setCameras] = useState<any[]>([])
  const [selectedCamera, setSelectedCamera] = useState('')
  const [selectedStatus, setSelectedStatus] = useState('')
  const [selectedDate, setSelectedDate] = useState('')
  const [loading, setLoading] = useState(true)
  const [page, setPage] = useState(1)
  const [rerunningId, setRerunningId] = useState<number | null>(null)
  const [reaggregatingId, setReaggregatingId] = useState<number | null>(null)
  const [selectedTaskMap, setSelectedTaskMap] = useState<Record<number, SelectedTaskMeta>>({})
  const [batchRunning, setBatchRunning] = useState<'rerun' | 'reaggregate' | ''>('')
  const [batchDialogMode, setBatchDialogMode] = useState<'rerun' | 'reaggregate' | ''>('')
  const [batchDialogDates, setBatchDialogDates] = useState<string[]>([])
  const [batchDialogError, setBatchDialogError] = useState('')
  const pageSize = 200

  useEffect(() => {
    void getCameras().then(setCameras).catch(() => setCameras([]))
  }, [])

  useEffect(() => {
    let active = true
    void (async () => {
      setLoading(true)
      const data = await getTaskSummaries(buildTaskParams(selectedCamera, selectedStatus, selectedDate, page, pageSize)).catch(() => ({
        items: [],
        total: 0,
      }))
      if (!active) {
        return
      }
      setTasks(toTaskSummaryItems(Array.isArray(data.items) ? data.items : []))
      setTotalTasks(Number(data.total || 0))
      setLoading(false)
    })()
    return () => {
      active = false
    }
  }, [selectedCamera, selectedStatus, selectedDate, page])

  const selectedItems = useMemo(() => Object.values(selectedTaskMap), [selectedTaskMap])
  const selectedCameraIDs = useMemo(
    () => Array.from(new Set(selectedItems.map((item) => item.cameraId).filter((id) => id > 0))).sort((a, b) => a - b),
    [selectedItems],
  )
  const selectedCameraNames = useMemo(
    () => Array.from(new Set(selectedItems.map((item) => item.cameraName).filter(Boolean))),
    [selectedItems],
  )
  const availableBatchDates = useMemo(() => {
    const dates = Array.from(new Set(selectedItems.flatMap((item) => item.dates).filter(Boolean)))
    dates.sort()
    return dates
  }, [selectedItems])
  const allVisibleSelected = tasks.length > 0 && tasks.every((task) => selectedTaskMap[task.id])

  async function loadTasks() {
    setLoading(true)
    const data = await getTaskSummaries(buildTaskParams(selectedCamera, selectedStatus, selectedDate, page, pageSize)).catch(() => ({
      items: [],
      total: 0,
    }))
    setTasks(toTaskSummaryItems(Array.isArray(data.items) ? data.items : []))
    setTotalTasks(Number(data.total || 0))
    setLoading(false)
  }

  async function handleRerun(task: TaskItem) {
    setRerunningId(task.id)
    try {
      const dates = task.aggregateDates?.length ? task.aggregateDates : [extractDate(task.videoStartTime)].filter(Boolean)
      if (task.taskCount && task.taskCount > 1 && task.cameraId && dates.length > 0) {
        await batchRerunTasks({ cameraIds: [task.cameraId], dates })
      } else {
        await rerunTask(task.id)
      }
      await loadTasks()
    } finally {
      setRerunningId(null)
    }
  }

  async function handleReaggregate(task: TaskItem) {
    setReaggregatingId(task.id)
    try {
      const dates = task.aggregateDates?.length ? task.aggregateDates : [extractDate(task.videoStartTime)].filter(Boolean)
      if (task.taskCount && task.taskCount > 1 && task.cameraId && dates.length > 0) {
        await batchReaggregateTasks({ cameraIds: [task.cameraId], dates })
      } else {
        await reaggregateTask(task.id)
      }
      await loadTasks()
    } finally {
      setReaggregatingId(null)
    }
  }

  function setTaskSelected(task: TaskItem, checked: boolean) {
    const meta = toSelectedTaskMeta(task)
    setSelectedTaskMap((prev) => {
      const next = { ...prev }
      if (checked && meta) {
        next[task.id] = meta
      } else {
        delete next[task.id]
      }
      return next
    })
  }

  function handleSelectVisible() {
    setSelectedTaskMap((prev) => {
      const next = { ...prev }
      for (const task of tasks) {
        const meta = toSelectedTaskMeta(task)
        if (meta) {
          next[task.id] = meta
        }
      }
      return next
    })
  }

  function handleClearSelection() {
    setSelectedTaskMap({})
  }

  function openBatchDialog(mode: 'rerun' | 'reaggregate') {
    if (selectedCameraIDs.length === 0) {
      return
    }
    const defaultDates =
      selectedDate && availableBatchDates.includes(selectedDate)
        ? [selectedDate]
        : availableBatchDates.length > 0
          ? [availableBatchDates[0]]
          : selectedDate
            ? [selectedDate]
            : []
    setBatchDialogMode(mode)
    setBatchDialogDates(defaultDates)
    setBatchDialogError(defaultDates.length === 0 ? '当前勾选结果中没有可用日期，请先勾选带录像日期的任务。' : '')
  }

  function closeBatchDialog() {
    if (batchRunning) {
      return
    }
    setBatchDialogMode('')
    setBatchDialogDates([])
    setBatchDialogError('')
  }

  async function submitBatchAction() {
    if (!batchDialogMode) return
    if (selectedCameraIDs.length === 0) {
      setBatchDialogError('请先勾选至少一个摄像头对应的任务。')
      return
    }
    if (batchDialogDates.length === 0) {
      setBatchDialogError('请至少选择一个日期。')
      return
    }
    setBatchRunning(batchDialogMode)
    setBatchDialogError('')
    try {
      const payload = { cameraIds: selectedCameraIDs, dates: batchDialogDates }
      if (batchDialogMode === 'rerun') {
        await batchRerunTasks(payload)
      } else {
        await batchReaggregateTasks(payload)
      }
      closeBatchDialog()
      await loadTasks()
    } catch (error: any) {
      setBatchDialogError(error?.message || '批量操作失败')
    } finally {
      setBatchRunning('')
    }
  }

  const totalPages = Math.max(1, Math.ceil(totalTasks / pageSize))
  const pageStart = totalTasks === 0 ? 0 : (page - 1) * pageSize + 1
  const pageEnd = Math.min(totalTasks, page * pageSize)

  return (
    <div>
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 16 }}>
        <div>
          <h2 style={{ fontSize: 20, fontWeight: 600, margin: 0 }}>任务管理</h2>
          <p style={{ fontSize: 13, color: 'var(--text-muted)', margin: '4px 0 0' }}>
            查看真实分析任务的排队、执行和失败状态
          </p>
        </div>
        <button onClick={() => void loadTasks()} style={actionBtn}>
          <RefreshCw size={14} /> 刷新
        </button>
      </div>

      <div style={{ ...panelStyle, marginBottom: 16, display: 'flex', gap: 10, flexWrap: 'wrap' }}>
        <select
          value={selectedCamera}
          onChange={(e) => {
            setSelectedCamera(e.target.value)
            setPage(1)
          }}
          style={inputStyle}
        >
          <option value="">全部摄像头</option>
          {cameras.map((camera: any) => (
            <option key={camera.id} value={camera.id}>{camera.name}</option>
          ))}
        </select>
        <select
          value={selectedStatus}
          onChange={(e) => {
            setSelectedStatus(e.target.value)
            setPage(1)
          }}
          style={inputStyle}
        >
          {statusOptions.map((option) => (
            <option key={option.value} value={option.value}>{option.label}</option>
          ))}
        </select>
        <DateInput
          aria-label="任务日期"
          value={selectedDate}
          onChange={(e) => {
            setSelectedDate(e.target.value)
            setPage(1)
          }}
          style={inputStyle}
        />
        <button onClick={handleSelectVisible} disabled={tasks.length === 0} style={actionBtn}>
          <CheckSquare size={14} /> 全部勾选
        </button>
        <button onClick={handleClearSelection} disabled={selectedItems.length === 0} style={actionBtn}>
          <Square size={14} /> 清空勾选
        </button>
        <button onClick={() => openBatchDialog('rerun')} disabled={selectedCameraIDs.length === 0 || batchRunning !== ''} style={actionBtn}>
          <RotateCcw size={14} /> 批量重新检测{selectedCameraIDs.length > 0 ? ` (${selectedCameraIDs.length}个摄像头)` : ''}
        </button>
        <button onClick={() => openBatchDialog('reaggregate')} disabled={selectedCameraIDs.length === 0 || batchRunning !== ''} style={actionBtn}>
          <RotateCcw size={14} /> 批量重新聚合{selectedCameraIDs.length > 0 ? ` (${selectedCameraIDs.length}个摄像头)` : ''}
        </button>
      </div>

      <div style={panelStyle}>
        {loading ? (
          <div style={emptyState}>加载任务中...</div>
        ) : tasks.length === 0 ? (
          <div style={emptyState}>当前筛选条件下暂无任务</div>
        ) : (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', color: 'var(--text-muted)', fontSize: 12 }}>
              <span>已勾选 {selectedItems.length} 个摄像头，归并为 {selectedCameraIDs.length} 个摄像头</span>
              <label style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                <input
                  type="checkbox"
                  aria-label="当前页全选"
                  checked={allVisibleSelected}
                  onChange={(e) => {
                    if (e.target.checked) {
                      handleSelectVisible()
                      return
                    }
                    setSelectedTaskMap((prev) => {
                      const next = { ...prev }
                      for (const task of tasks) {
                        delete next[task.id]
                      }
                      return next
                    })
                  }}
                />
                当前页全选
              </label>
            </div>
            {tasks.map((task) => (
              <div key={task.id} data-testid="task-row" style={rowStyle}>
                <div style={rowCheckboxStyle}>
                  <input
                    type="checkbox"
                    aria-label={`选择任务-${task.id}`}
                    checked={Boolean(selectedTaskMap[task.id])}
                    onChange={(e) => setTaskSelected(task, e.target.checked)}
                  />
                </div>
                <div style={{ display: 'flex', alignItems: 'center', gap: 10, minWidth: 0 }}>
                  <div style={{ width: 36, height: 36, borderRadius: 8, background: 'rgba(75,131,255,0.12)', display: 'flex', alignItems: 'center', justifyContent: 'center', flexShrink: 0 }}>
                    <ListTodo size={16} color="var(--accent-blue)" />
                  </div>
                  <div style={{ minWidth: 0 }}>
                    <div style={{ fontSize: 13, fontWeight: 600 }}>{task.cameraName || '未关联摄像头'}</div>
                    <div style={{ fontSize: 11, color: 'var(--text-muted)', overflow: 'hidden', textOverflow: 'ellipsis' }}>
                      {task.videoCount && task.videoCount > 1 ? `${task.videoCount} 个录像文件 · ${task.aggregateDates?.join('、') || '无日期'}` : (task.fileName || task.filePath || '未关联文件')}
                    </div>
                  </div>
                </div>
                <div style={{ display: 'flex', alignItems: 'center', gap: 12, flexWrap: 'wrap', justifyContent: 'flex-end' }}>
                  <span style={{ ...badgeStyle, color: statusColor[task.status] || 'var(--text-secondary)', borderColor: `${statusColor[task.status] || '#6b7280'}55` }}>
                    {task.status}
                  </span>
                  <span style={{ fontSize: 11, color: 'var(--text-muted)' }}>{task.taskType}</span>
                  <span style={{ fontSize: 11, color: 'var(--text-muted)' }}>{task.createdAt || '无创建时间'}</span>
                  <button
                    type="button"
                    onClick={() => void handleRerun(task)}
                    disabled={rerunningId === task.id}
                    style={smallActionBtn}
                    title="清理该录像旧检测结果并重新创建分析任务"
                  >
                    <RotateCcw size={13} />
                    {rerunningId === task.id ? '入队中' : '重新检测'}
                  </button>
                  <button
                    type="button"
                    onClick={() => void handleReaggregate(task)}
                    disabled={reaggregatingId === task.id}
                    style={smallActionBtn}
                    title="保留现有检测结果，按最新聚类参数重建身份与 appearance"
                  >
                    <RotateCcw size={13} />
                    {reaggregatingId === task.id ? '聚合中' : '重新聚合'}
                  </button>
                </div>
                {task.errorMessage && (
                  <div style={{ gridColumn: '1 / -1', fontSize: 12, color: 'var(--accent-red)' }}>
                    {task.errorMessage}
                  </div>
                )}
                <PerformanceDetails performance={task.performance} />
              </div>
            ))}
            <div style={paginationStyle}>
              <span>共 {totalTasks} 个摄像头，当前 {pageStart}-{pageEnd}</span>
              <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                <button style={pagerBtn} disabled={page <= 1 || loading} onClick={() => setPage((value) => Math.max(1, value - 1))}>
                  上一页
                </button>
                <span>{page} / {totalPages}</span>
                <button style={pagerBtn} disabled={page >= totalPages || loading} onClick={() => setPage((value) => Math.min(totalPages, value + 1))}>
                  下一页
                </button>
              </div>
            </div>
          </div>
        )}
      </div>

      {batchDialogMode && (
        <div style={modalBackdropStyle} onClick={closeBatchDialog}>
          <div style={modalPanelStyle} onClick={(event) => event.stopPropagation()}>
            <div style={{ display: 'flex', justifyContent: 'space-between', gap: 12, alignItems: 'flex-start' }}>
              <div>
                <h3 style={{ margin: 0, fontSize: 18, fontWeight: 600 }}>{batchDialogMode === 'rerun' ? '批量重新检测' : '批量重新聚合'}</h3>
                <p style={{ margin: '6px 0 0', fontSize: 12, color: 'var(--text-muted)' }}>
                  已选择 {selectedCameraNames.length} 个摄像头，统一应用同一组日期。
                </p>
              </div>
              <button style={actionBtn} onClick={closeBatchDialog} disabled={batchRunning !== ''}>关闭</button>
            </div>
            <div style={{ marginTop: 14, padding: 12, borderRadius: 8, background: 'var(--bg-tertiary)', border: '1px solid var(--border-color)' }}>
              <div style={{ fontSize: 12, color: 'var(--text-muted)', marginBottom: 6 }}>摄像头</div>
              <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                {selectedCameraNames.map((name) => (
                  <span key={name} style={chipStyle}>{name}</span>
                ))}
              </div>
            </div>
            <div style={{ marginTop: 14 }}>
              <div style={{ fontSize: 13, fontWeight: 600, marginBottom: 8 }}>选择日期</div>
              {availableBatchDates.length === 0 ? (
                <div style={modalEmptyStyle}>当前勾选结果里没有可用于批量处理的真实录像日期。</div>
              ) : (
                <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                  {availableBatchDates.map((date) => {
                    const checked = batchDialogDates.includes(date)
                    return (
                      <label key={date} style={{ ...dateChipStyle, borderColor: checked ? 'var(--accent-blue)' : 'var(--border-color)' }}>
                        <input
                          type="checkbox"
                          checked={checked}
                          onChange={(event) => {
                            setBatchDialogDates((prev) => {
                              if (event.target.checked) {
                                return Array.from(new Set([...prev, date])).sort()
                              }
                              return prev.filter((item) => item !== date)
                            })
                          }}
                        />
                        {date}
                      </label>
                    )
                  })}
                </div>
              )}
            </div>
            {batchDialogError && <div style={{ marginTop: 12, color: 'var(--accent-red)', fontSize: 12 }}>{batchDialogError}</div>}
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8, marginTop: 18 }}>
              <button style={actionBtn} onClick={closeBatchDialog} disabled={batchRunning !== ''}>取消</button>
              <button style={primaryBtnStyle} onClick={() => void submitBatchAction()} disabled={batchRunning !== '' || availableBatchDates.length === 0}>
                {batchRunning === 'rerun' ? '重新检测中...' : batchRunning === 'reaggregate' ? '重新聚合中...' : '确认提交'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}

function toSelectedTaskMeta(task: TaskItem): SelectedTaskMeta | null {
  if (!task.cameraId) {
    return null
  }
  const dates = task.aggregateDates?.length ? task.aggregateDates : [extractDate(task.videoStartTime)].filter(Boolean)
  if (dates.length === 0) {
    return null
  }
  return {
    taskId: task.id,
    cameraId: task.cameraId,
    cameraName: task.cameraName || `摄像头-${task.cameraId}`,
    dates,
  }
}

function toTaskSummaryItems(items: any[]): TaskItem[] {
  return items
    .filter((item) => item && item.cameraId > 0 && !isSystemCameraName(item.cameraName))
    .map((item) => {
      if (!item.latestTask && item.id && item.videoFileId !== undefined) {
        return {
          ...item,
          aggregateDates: [extractDate(item.videoStartTime)].filter(Boolean),
          taskCount: item.taskCount || 1,
          videoCount: item.videoCount || 1,
        }
      }
      const latest = item.latestTask || {}
      const statusCounts = item.statusCounts || {}
      const dates = Array.isArray(item.dates) ? item.dates.filter(Boolean).sort() : []
      const status = highestStatusFromCounts(statusCounts, latest.status || 'done')
      return {
        id: latest.id || item.cameraId,
        videoFileId: latest.videoFileId || 0,
        cameraId: item.cameraId,
        cameraName: item.cameraName,
        filePath: latest.filePath || '',
        fileName: latest.fileName || '',
        videoStartTime: latest.videoStartTime || '',
        taskType: latest.taskType || 'analyze',
        status,
        priority: latest.priority,
        retryCount: latest.retryCount,
        errorMessage: latest.errorMessage,
        createdAt: latest.createdAt || '',
        startedAt: latest.startedAt || '',
        completedAt: latest.completedAt || '',
        performance: latest.performance,
        videoCount: item.videoCount || 0,
        taskCount: item.taskCount || 0,
        aggregateDates: dates,
      }
    })
}

function highestStatusFromCounts(statusCounts: Record<string, number>, fallback: string) {
  const statusRank: Record<string, number> = { processing: 4, pending: 3, error: 2, done: 1 }
  let best = fallback
  for (const [status, count] of Object.entries(statusCounts)) {
    if (Number(count || 0) <= 0) continue
    if ((statusRank[status] || 0) > (statusRank[best] || 0)) {
      best = status
    }
  }
  return best
}

function isSystemCameraName(name?: string) {
  return !name || name.startsWith('@') || name.startsWith('.')
}

function extractDate(value?: string) {
  if (!value) return ''
  return value.slice(0, 10)
}

function buildTaskParams(cameraID: string, status: string, date: string, page: number, pageSize: number) {
  const params: Record<string, string> = {
    limit: String(pageSize),
    offset: String((Math.max(1, page) - 1) * pageSize),
  }
  if (cameraID) params.camera_id = cameraID
  if (status) params.status = status
  if (date) params.date = date
  return params
}

function PerformanceDetails({ performance }: { performance?: any }) {
  if (!performance || typeof performance !== 'object') {
    return (
      <div style={performanceEmptyStyle}>
        暂无性能数据
      </div>
    )
  }
  const counts = [
    `帧 ${metric(performance, 'frames')}`,
    `人形 ${metric(performance, 'personDetections', 'person_detections')}`,
    `人脸 ${metric(performance, 'faceDetections', 'face_detections')}`,
    `姿态 ${metric(performance, 'poseDetections', 'pose_detections')}`,
    `事件 ${metric(performance, 'events')}`,
  ].join(' · ')
  return (
    <div style={performanceStyle}>
      <span>总耗时 {formatSeconds(metric(performance, 'wallSeconds', 'wall_seconds'))}</span>
      <span>速度 {formatSpeed(metric(performance, 'videoSecondsPerSecond', 'video_seconds_per_second'))}</span>
      <span>最慢 {metricText(performance, 'slowestStage', 'slowest_stage') || '未知'}</span>
      <span>P95 {formatMS(metric(performance, 'frameP95Ms', 'frame_p95_ms'))}</span>
      <span>{counts}</span>
    </div>
  )
}

function metric(performance: Record<string, any>, camelKey: string, snakeKey?: string) {
  return performance[camelKey] ?? (snakeKey ? performance[snakeKey] : undefined) ?? 0
}

function metricText(performance: Record<string, any>, camelKey: string, snakeKey?: string) {
  return String(performance[camelKey] ?? (snakeKey ? performance[snakeKey] : '') ?? '')
}

function formatSeconds(value: any) {
  const n = Number(value || 0)
  if (!Number.isFinite(n) || n <= 0) return '-'
  return `${n.toFixed(1)}s`
}

function formatSpeed(value: any) {
  const n = Number(value || 0)
  if (!Number.isFinite(n) || n <= 0) return '-'
  return `${n.toFixed(2)}x`
}

function formatMS(value: any) {
  const n = Number(value || 0)
  if (!Number.isFinite(n) || n <= 0) return '-'
  return `${n.toFixed(1)}ms`
}

const panelStyle: React.CSSProperties = {
  background: 'var(--bg-secondary)',
  borderRadius: 10,
  border: '1px solid var(--border-color)',
  padding: 16,
}

const rowStyle: React.CSSProperties = {
  display: 'grid',
  gridTemplateColumns: '32px 1fr auto',
  gap: 10,
  alignItems: 'center',
  padding: '12px 14px',
  borderRadius: 8,
  border: '1px solid var(--border-color)',
  background: 'var(--bg-tertiary)',
}

const rowCheckboxStyle: React.CSSProperties = {
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
}

const performanceStyle: React.CSSProperties = {
  gridColumn: '1 / -1',
  display: 'flex',
  flexWrap: 'wrap',
  gap: 8,
  paddingTop: 8,
  borderTop: '1px solid rgba(148,163,184,0.16)',
  color: 'var(--text-muted)',
  fontSize: 11,
}

const performanceEmptyStyle: React.CSSProperties = {
  gridColumn: '1 / -1',
  paddingTop: 8,
  borderTop: '1px solid rgba(148,163,184,0.16)',
  color: 'var(--text-muted)',
  fontSize: 11,
}

const emptyState: React.CSSProperties = {
  fontSize: 12,
  color: 'var(--text-muted)',
  textAlign: 'center',
  padding: 36,
}

const paginationStyle: React.CSSProperties = {
  display: 'flex',
  justifyContent: 'space-between',
  alignItems: 'center',
  gap: 12,
  color: 'var(--text-muted)',
  fontSize: 12,
  paddingTop: 8,
}

const badgeStyle: React.CSSProperties = {
  fontSize: 11,
  padding: '4px 8px',
  borderRadius: 999,
  border: '1px solid var(--border-color)',
  textTransform: 'lowercase',
}

const inputStyle: React.CSSProperties = {
  padding: '8px 10px',
  borderRadius: 6,
  border: '1px solid var(--border-color)',
  background: 'var(--bg-tertiary)',
  color: 'var(--text-primary)',
  fontSize: 12,
  minWidth: 160,
}

const actionBtn: React.CSSProperties = {
  display: 'flex',
  alignItems: 'center',
  gap: 6,
  padding: '8px 12px',
  borderRadius: 8,
  border: '1px solid var(--border-color)',
  background: 'transparent',
  color: 'var(--text-secondary)',
  cursor: 'pointer',
  fontSize: 12,
}

const primaryBtnStyle: React.CSSProperties = {
  ...actionBtn,
  background: 'rgba(75,131,255,0.18)',
  color: 'var(--text-primary)',
  borderColor: 'rgba(75,131,255,0.35)',
}

const smallActionBtn: React.CSSProperties = {
  ...actionBtn,
  padding: '6px 9px',
  minHeight: 30,
}

const pagerBtn: React.CSSProperties = {
  ...actionBtn,
  padding: '6px 10px',
  minHeight: 30,
}

const modalBackdropStyle: React.CSSProperties = {
  position: 'fixed',
  inset: 0,
  background: 'rgba(15,23,42,0.55)',
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
  padding: 24,
  zIndex: 50,
}

const modalPanelStyle: React.CSSProperties = {
  width: 'min(680px, 100%)',
  background: 'var(--bg-secondary)',
  borderRadius: 12,
  border: '1px solid var(--border-color)',
  padding: 18,
  boxShadow: '0 24px 64px rgba(15,23,42,0.32)',
}

const modalEmptyStyle: React.CSSProperties = {
  padding: 16,
  borderRadius: 8,
  border: '1px dashed var(--border-color)',
  color: 'var(--text-muted)',
  fontSize: 12,
}

const chipStyle: React.CSSProperties = {
  padding: '6px 10px',
  borderRadius: 999,
  border: '1px solid var(--border-color)',
  color: 'var(--text-secondary)',
  fontSize: 12,
}

const dateChipStyle: React.CSSProperties = {
  display: 'inline-flex',
  alignItems: 'center',
  gap: 8,
  padding: '8px 10px',
  borderRadius: 8,
  border: '1px solid var(--border-color)',
  background: 'var(--bg-tertiary)',
  color: 'var(--text-secondary)',
  fontSize: 12,
}
