import { useEffect, useState } from 'react'
import { ListTodo, RefreshCw } from 'lucide-react'
import { getCameras, getTasks } from '../lib/api'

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

export default function TasksPage() {
  const [tasks, setTasks] = useState<any[]>([])
  const [cameras, setCameras] = useState<any[]>([])
  const [selectedCamera, setSelectedCamera] = useState('')
  const [selectedStatus, setSelectedStatus] = useState('')
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    void getCameras().then(setCameras).catch(() => setCameras([]))
  }, [])

  useEffect(() => {
    let active = true
    void (async () => {
      setLoading(true)
      const params: Record<string, string> = { limit: '100' }
      if (selectedCamera) params.camera_id = selectedCamera
      if (selectedStatus) params.status = selectedStatus
      const data = await getTasks(params).catch(() => [])
      if (!active) {
        return
      }
      setTasks(Array.isArray(data) ? data : [])
      setLoading(false)
    })()
    return () => {
      active = false
    }
  }, [selectedCamera, selectedStatus])

  async function loadTasks() {
    setLoading(true)
    const params: Record<string, string> = { limit: '100' }
    if (selectedCamera) params.camera_id = selectedCamera
    if (selectedStatus) params.status = selectedStatus
    const data = await getTasks(params).catch(() => [])
    setTasks(Array.isArray(data) ? data : [])
    setLoading(false)
  }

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
        <select value={selectedCamera} onChange={(e) => setSelectedCamera(e.target.value)} style={inputStyle}>
          <option value="">全部摄像头</option>
          {cameras.map((camera: any) => (
            <option key={camera.id} value={camera.id}>{camera.name}</option>
          ))}
        </select>
        <select value={selectedStatus} onChange={(e) => setSelectedStatus(e.target.value)} style={inputStyle}>
          {statusOptions.map((option) => (
            <option key={option.value} value={option.value}>{option.label}</option>
          ))}
        </select>
      </div>

      <div style={panelStyle}>
        {loading ? (
          <div style={emptyState}>加载任务中...</div>
        ) : tasks.length === 0 ? (
          <div style={emptyState}>当前筛选条件下暂无任务</div>
        ) : (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
            {tasks.map((task) => (
              <div key={task.id} data-testid="task-row" style={rowStyle}>
                <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
                  <div style={{ width: 36, height: 36, borderRadius: 8, background: 'rgba(75,131,255,0.12)', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                    <ListTodo size={16} color="var(--accent-blue)" />
                  </div>
                  <div>
                    <div style={{ fontSize: 13, fontWeight: 600 }}>{task.cameraName || '未关联摄像头'}</div>
                    <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>{task.fileName || task.filePath || '未关联文件'}</div>
                  </div>
                </div>
                <div style={{ display: 'flex', alignItems: 'center', gap: 12, flexWrap: 'wrap', justifyContent: 'flex-end' }}>
                  <span style={{ ...badgeStyle, color: statusColor[task.status] || 'var(--text-secondary)', borderColor: `${statusColor[task.status] || '#6b7280'}55` }}>
                    {task.status}
                  </span>
                  <span style={{ fontSize: 11, color: 'var(--text-muted)' }}>{task.taskType}</span>
                  <span style={{ fontSize: 11, color: 'var(--text-muted)' }}>{task.createdAt || '无创建时间'}</span>
                </div>
                {task.errorMessage && (
                  <div style={{ gridColumn: '1 / -1', fontSize: 12, color: 'var(--accent-red)' }}>
                    {task.errorMessage}
                  </div>
                )}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  )
}

const panelStyle: React.CSSProperties = {
  background: 'var(--bg-secondary)',
  borderRadius: 10,
  border: '1px solid var(--border-color)',
  padding: 16,
}

const rowStyle: React.CSSProperties = {
  display: 'grid',
  gridTemplateColumns: '1fr auto',
  gap: 10,
  alignItems: 'center',
  padding: '12px 14px',
  borderRadius: 8,
  border: '1px solid var(--border-color)',
  background: 'var(--bg-tertiary)',
}

const emptyState: React.CSSProperties = {
  fontSize: 12,
  color: 'var(--text-muted)',
  textAlign: 'center',
  padding: 36,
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
