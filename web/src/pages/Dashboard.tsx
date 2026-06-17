import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Activity, AlertTriangle, Camera, Cpu, HardDrive, RefreshCw, Users, Video } from 'lucide-react'
import { getCameras, getEvents, getInferenceStatus, getSearchBodies, getSearchFaces, getSystemStatus, getTimeline, reviewEvent, toThumbnailUrl } from '../lib/api'
import EventCard from '../components/EventCard'

function Spinner({ label = '加载中...' }: { label?: string }) {
  return (
    <div style={{ display: 'inline-flex', alignItems: 'center', gap: 8, color: 'var(--text-muted)' }}>
      <style>{'@keyframes dash-spin{from{transform:rotate(0deg)}to{transform:rotate(360deg)}}'}</style>
      <span style={{ display: 'inline-flex', animation: 'dash-spin 1s linear infinite' }}>
        <RefreshCw size={14} />
      </span>
      <span style={{ fontSize: 12 }}>{label}</span>
    </div>
  )
}

function StatusCard({
  label,
  value,
  sub,
  icon: Icon,
  loading = false,
}: { label: string; value: string | number; sub: string; icon: any; loading?: boolean }) {
  return (
    <div style={{ background: 'var(--bg-secondary)', borderRadius: 10, border: '1px solid var(--border-color)', padding: 16, display: 'flex', gap: 12 }}>
      <div style={{ width: 40, height: 40, borderRadius: 10, background: 'rgba(75,131,255,0.12)', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
        <Icon size={18} color="var(--accent-blue)" />
      </div>
      <div>
        <div style={{ fontSize: 22, fontWeight: 600 }}>{loading ? '加载中' : value}</div>
        <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>{label}</div>
        <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>{loading ? '数据更新中' : sub}</div>
      </div>
    </div>
  )
}

export default function Dashboard() {
  const navigate = useNavigate()
  const [status, setStatus] = useState<any>(null)
  const [inference, setInference] = useState<any>(null)
  const [cameras, setCameras] = useState<any[]>([])
  const [events, setEvents] = useState<any[]>([])
  const [recentFaces, setRecentFaces] = useState<any[]>([])
  const [recentBodies, setRecentBodies] = useState<any[]>([])
  const [timeline, setTimeline] = useState<any[]>([])
  const [loading, setLoading] = useState({
    status: true,
    inference: true,
    cameras: true,
    events: true,
    faces: true,
    bodies: true,
    timeline: true,
  })

  useEffect(() => {
    void load()
  }, [])

  async function load() {
    setLoading({
      status: true,
      inference: true,
      cameras: true,
      events: true,
      faces: true,
      bodies: true,
      timeline: true,
    })

    void getSystemStatus()
      .then(setStatus)
      .catch(() => setStatus(null))
      .finally(() => setLoading((prev) => ({ ...prev, status: false })))

    void getCameras()
      .then(setCameras)
      .catch(() => setCameras([]))
      .finally(() => setLoading((prev) => ({ ...prev, cameras: false })))

    void getEvents()
      .then(setEvents)
      .catch(() => setEvents([]))
      .finally(() => setLoading((prev) => ({ ...prev, events: false })))

    void getSearchFaces({ page_size: '4' })
      .then((data) => setRecentFaces(Array.isArray(data?.results) ? data.results : []))
      .catch(() => setRecentFaces([]))
      .finally(() => setLoading((prev) => ({ ...prev, faces: false })))

    void getSearchBodies({ page_size: '4' })
      .then((data) => setRecentBodies(Array.isArray(data?.results) ? data.results : []))
      .catch(() => setRecentBodies([]))
      .finally(() => setLoading((prev) => ({ ...prev, bodies: false })))

    void getTimeline()
      .then(setTimeline)
      .catch(() => setTimeline([]))
      .finally(() => setLoading((prev) => ({ ...prev, timeline: false })))

    void getInferenceStatus()
      .then(setInference)
      .catch(() => setInference(null))
      .finally(() => setLoading((prev) => ({ ...prev, inference: false })))
  }

  async function handleReview(eventId: number) {
    await reviewEvent(eventId, true)
    setEvents((prev) => prev.map((event) => event.id === eventId ? { ...event, reviewed: true } : event))
  }

  const recentActivities = [
    ...events.slice(0, 6).map((event) => ({
      id: `event-${event.id}`,
      type: 'event' as const,
      timestamp: event.startTime || '',
      reviewed: Boolean(event.reviewed),
      raw: event,
    })),
    ...recentFaces.slice(0, 6).map((item) => ({
      id: `face-${item.id}`,
      type: 'face' as const,
      timestamp: item.startTime || item.timestamp || '',
      reviewed: true,
      raw: item,
    })),
    ...recentBodies.slice(0, 6).map((item) => ({
      id: `body-${item.id}`,
      type: 'body' as const,
      timestamp: item.startTime || item.timestamp || '',
      reviewed: true,
      raw: item,
    })),
  ].sort((a, b) => String(b.timestamp || '').localeCompare(String(a.timestamp || ''))).slice(0, 6)

  return (
    <div>
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 20 }}>
        <div>
          <h2 style={{ fontSize: 20, fontWeight: 600, margin: 0 }}>系统仪表盘</h2>
          <p style={{ fontSize: 13, color: 'var(--text-muted)', margin: '4px 0 0' }}>系统运行状态与最近活动概览</p>
        </div>
        <button onClick={() => void load()} style={smallBtn}>
          <RefreshCw size={14} /> 刷新
        </button>
      </div>

      {!loading.inference && inference && (
        <div style={{ ...panelStyle, marginBottom: 20, borderColor: inference.gpu ? 'var(--border-color)' : 'rgba(248,113,113,0.4)' }}>
          <div style={{ fontSize: 13, fontWeight: 600, marginBottom: 6 }}>推理后端</div>
          <div style={{ fontSize: 12, color: inference.gpu ? 'var(--text-secondary)' : 'var(--accent-red)' }}>
            {inference.gpu ? `GPU-only 已启用: ${inference.mode || 'mps/coreml'}` : `GPU-only 模式阻塞: ${inference.error || '推理后端不可用'}`}
          </div>
        </div>
      )}
      {loading.inference && (
        <div style={{ ...panelStyle, marginBottom: 20 }}>
          <div style={{ fontSize: 13, fontWeight: 600, marginBottom: 6 }}>推理后端</div>
          <Spinner label="推理后端状态加载中..." />
        </div>
      )}

      <>
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: 12, marginBottom: 20 }}>
            <StatusCard
              icon={Cpu}
              label="CPU 使用率"
              value={`${Number(status?.cpuUtilization || 0).toFixed(1)}%`}
              sub="系统实时采样"
              loading={loading.status}
            />
            <StatusCard
              icon={Cpu}
              label="GPU 使用率"
              value={status?.gpuStatsAvailable ? `${status?.gpuUtilization || 0}%` : '不可用'}
              sub={status?.gpuStatsAvailable
                ? `显存 ${(status?.gpuMemoryUsed || 0).toFixed(1)}/${(status?.gpuMemoryTotal || 0).toFixed(1)}GB`
                : (status?.gpuStatsNote || '当前环境未提供实时 GPU 指标')}
              loading={loading.status}
            />
            <StatusCard icon={Camera} label="摄像头" value={status?.camerasTotal || 0} sub={`分析中 ${status?.camerasAnalyzing || 0} 个`} loading={loading.status} />
            <StatusCard icon={Video} label="录像已建索引" value={status?.totalVideosIndexed || 0} sub={`数据库 ${status?.dbSize || '0 MB'}`} loading={loading.status} />
            <StatusCard icon={Users} label="人脸出现次数" value={status?.totalFaceAppearances || 0} sub={`检测帧数 ${status?.totalFacesDetected || 0}`} loading={loading.status} />
            <StatusCard icon={AlertTriangle} label="风险事件" value={status?.totalEvents || 0} sub={`队列 ${status?.queueLength || 0}`} loading={loading.status} />
            <StatusCard icon={HardDrive} label="存储用量" value={status?.storageUsed || '0 GB'} sub={`上限 ${status?.storageTotal || '0 GB'}`} loading={loading.status} />
        </div>

        <div style={{ display: 'grid', gridTemplateColumns: '1fr 320px', gap: 20 }}>
        <div style={{ display: 'flex', flexDirection: 'column', gap: 20 }}>
          <div style={panelStyle}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, marginBottom: 12 }}>
              <Activity size={16} color="var(--accent-blue)" />
              <span style={{ fontSize: 14, fontWeight: 500 }}>今日活动时间线</span>
            </div>
            {loading.timeline ? (
              <Spinner label="时间线加载中..." />
            ) : timeline.length > 0 ? (
              <>
                <div style={{ display: 'flex', alignItems: 'flex-end', gap: 3, height: 90 }}>
                  {timeline.map((entry: any, index: number) => (
                    <div key={index} style={{ flex: 1, display: 'flex', flexDirection: 'column', alignItems: 'center', gap: 3 }}>
                      <div style={{ width: '100%', borderRadius: '3px 3px 0 0', minHeight: 4, height: `${Math.max(4, Math.min(72, entry.activity || 0))}px`, background: 'linear-gradient(to top, var(--accent-blue), rgba(75,131,255,0.35))' }} />
                      {index % 4 === 0 && <span style={{ fontSize: 10, color: 'var(--text-muted)' }}>{String(entry.hour).padStart(2, '0')}:00</span>}
                    </div>
                  ))}
                </div>
                <div style={{ fontSize: 11, color: 'var(--text-muted)', marginTop: 8 }}>峰值: {Math.max(...timeline.map((item: any) => item.activity || 0), 0)} 帧/小时</div>
              </>
            ) : (
              <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>今日暂无活动时间线数据</div>
            )}
          </div>

          <div style={panelStyle}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, marginBottom: 12 }}>
              <Camera size={16} color="var(--accent-blue)" />
              <span style={{ fontSize: 14, fontWeight: 500 }}>摄像头状态</span>
            </div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
              {loading.cameras ? (
                <Spinner label="摄像头状态加载中..." />
              ) : cameras.length > 0 ? cameras.map((camera) => (
                <div key={camera.id} style={{ padding: '10px 12px', borderRadius: 8, border: '1px solid var(--border-color)', background: 'var(--bg-tertiary)' }}>
                  <div style={{ fontSize: 13, fontWeight: 500 }}>{camera.name}</div>
                  <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                    {camera.enabled ? '已启用' : '已停用'} · root_id {camera.rootId || 0}
                  </div>
                </div>
              )) : <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>暂无摄像头</div>}
            </div>
          </div>
        </div>

        <div style={panelStyle}>
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 12 }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
              <AlertTriangle size={16} color="var(--accent-red)" />
              <span style={{ fontSize: 14, fontWeight: 500 }}>最近活动</span>
            </div>
            <span style={{ fontSize: 11, color: 'var(--text-muted)' }}>
              {loading.events || loading.faces || loading.bodies
                ? '加载中'
                : `${events.filter((event) => !event.reviewed).length} 个危险事件未查看`}
            </span>
          </div>
          <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
            {loading.events || loading.faces || loading.bodies ? (
              <Spinner label="最近活动加载中..." />
            ) : recentActivities.length > 0 ? recentActivities.map((item) => (
              item.type === 'event' ? (
                <EventCard
                  key={item.id}
                  event={item.raw}
                  onReview={() => void handleReview(item.raw.id)}
                  onClick={() => navigate(`/events?event_id=${item.raw.id}`)}
                />
              ) : (
                <RecentAppearanceCard
                  key={item.id}
                  kind={item.type}
                  item={item.raw}
                  onClick={() => {
                    const params = new URLSearchParams()
                    params.set('mode', item.type)
                    if (item.raw.cameraName) {
                      const matchedCamera = cameras.find((camera) => camera.name === item.raw.cameraName)
                      if (matchedCamera?.id) params.set('camera_id', String(matchedCamera.id))
                    }
                    const sourceDate = String(item.raw.startTime || item.raw.timestamp || '')
                    if (sourceDate) {
                      const day = sourceDate.slice(0, 10)
                      params.set('date_from', day)
                      params.set('date_to', day)
                    }
                    navigate(`/search?${params.toString()}`)
                  }}
                />
              )
            )) : <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>暂无最近活动</div>}
          </div>
          <button onClick={() => navigate('/events')} style={{ ...smallBtn, width: '100%', justifyContent: 'center', marginTop: 12 }}>
            查看全部危险事件
          </button>
        </div>
      </div>
      </>
    </div>
  )
}

function RecentAppearanceCard({
  kind,
  item,
  onClick,
}: {
  kind: 'face' | 'body'
  item: any
  onClick: () => void
}) {
  const accent = kind === 'face' ? 'var(--accent-blue)' : 'var(--accent-green)'
  const badge = kind === 'face' ? '人脸' : '人形'
  const timestamp = new Date(item.startTime || item.timestamp || '')
  const timeLabel = Number.isNaN(timestamp.getTime())
    ? (item.startTime || item.timestamp || '未记录时间')
    : `${timestamp.getMonth() + 1}月${timestamp.getDate()}日 ${timestamp.getHours().toString().padStart(2, '0')}:${timestamp.getMinutes().toString().padStart(2, '0')}`
  const durationSec = Number(item.durationSec || 0)
  const durationLabel = durationSec > 0 ? `${Math.round(durationSec)}秒` : '瞬时命中'

  return (
    <button
      type="button"
      onClick={onClick}
      style={{
        width: '100%',
        textAlign: 'left',
        background: 'var(--bg-secondary)',
        borderRadius: 10,
        border: `1px solid ${accent}33`,
        padding: 10,
        cursor: 'pointer',
        display: 'grid',
        gridTemplateColumns: '84px 1fr',
        gap: 10,
      }}
    >
      <div
        style={{
          height: 84,
          borderRadius: 8,
          overflow: 'hidden',
          background: '#0a0a0a',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
        }}
      >
        {item.thumbnailUrl ? (
          <img
            src={toThumbnailUrl(item.thumbnailUrl)}
            alt={item.identityLabel || item.personLabel || badge}
            style={{ width: '100%', height: '100%', objectFit: 'cover' }}
          />
        ) : (
          <Users size={22} color={accent} />
        )}
      </div>
      <div style={{ minWidth: 0 }}>
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8, marginBottom: 6 }}>
          <span
            style={{
              fontSize: 10,
              fontWeight: 700,
              color: accent,
              padding: '2px 6px',
              borderRadius: 999,
              background: `${accent}22`,
            }}
          >
            {badge}
          </span>
          <span style={{ fontSize: 11, color: 'var(--text-muted)' }}>
            {(Number(item.confidence || 0) * 100).toFixed(0)}%
          </span>
        </div>
        <div style={{ fontSize: 13, fontWeight: 600, color: 'var(--text-primary)', marginBottom: 4 }}>
          {item.identityLabel || item.personLabel || `未识别${badge}`}
        </div>
        <div style={{ fontSize: 11, color: 'var(--text-muted)', lineHeight: 1.6 }}>
          <div>{item.cameraName}</div>
          <div>{timeLabel} · 持续 {durationLabel}</div>
          <div>{item.fileName || '未关联录像'}</div>
        </div>
      </div>
    </button>
  )
}

const panelStyle: React.CSSProperties = {
  background: 'var(--bg-secondary)',
  borderRadius: 10,
  border: '1px solid var(--border-color)',
  padding: 16,
}

const smallBtn: React.CSSProperties = {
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
