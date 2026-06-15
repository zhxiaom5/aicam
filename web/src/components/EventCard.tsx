import { useState } from 'react'
import { Eye, EyeOff, AlertTriangle, ArrowUp, Heart, Pause, User, Users } from 'lucide-react'
import type { EventItem, EventType } from '../lib/types'

const eventIcons: Record<EventType, typeof AlertTriangle> = {
  danger_zone: AlertTriangle,
  climbing: ArrowUp,
  fall: Heart,
  still: Pause,
  child_alone: User,
  stranger_near_child: Users,
}

const eventLabels: Record<EventType, string> = {
  danger_zone: '危险区域进入',
  climbing: '攀爬',
  fall: '跌倒/躺倒',
  still: '长时间静止',
  child_alone: '孩子独自出现',
  stranger_near_child: '陌生人靠近孩子',
}

const severityColors: Record<string, string> = {
  low: 'var(--accent-green)',
  medium: 'var(--accent-yellow)',
  high: 'var(--accent-red)',
}

interface EventCardProps {
  event: EventItem
  onReview?: (id: number) => void
  onClick?: (event: EventItem) => void
}

export default function EventCard({ event, onReview, onClick }: EventCardProps) {
  const [imgError, setImgError] = useState(false)
  const Icon = eventIcons[event.eventType]
  const color = severityColors[event.severity]
  const personLabels = Array.isArray(event.personLabels) ? event.personLabels : []

  const formatTime = (t: string) => {
    const d = new Date(t)
    return `${d.getMonth()+1}月${d.getDate()}日 ${d.getHours().toString().padStart(2,'0')}:${d.getMinutes().toString().padStart(2,'0')}`
  }

  return (
    <div onClick={() => onClick?.(event)} style={{
      background: 'var(--bg-secondary)', borderRadius: 10,
      border: `1px solid ${event.reviewed ? 'var(--border-color)' : `${color}44`}`,
      overflow: 'hidden', cursor: onClick ? 'pointer' : 'default',
      transition: 'all 0.15s',
    }}
    onMouseEnter={e => { e.currentTarget.style.borderColor = color }}
    onMouseLeave={e => { e.currentTarget.style.borderColor = event.reviewed ? 'var(--border-color)' : `${color}44` }}
    >
      {/* Snapshot */}
      <div style={{
        height: 100, background: '#0a0a0a', position: 'relative',
        display: 'flex', alignItems: 'center', justifyContent: 'center',
      }}>
        {!imgError && event.snapshotUrl ? (
          <img
            src={event.snapshotUrl}
            alt={eventLabels[event.eventType]}
            onError={() => setImgError(true)}
            style={{ width: '100%', height: '100%', objectFit: 'cover' }}
          />
        ) : (
          <div style={{
            width: '100%', height: '100%',
            display: 'flex', alignItems: 'center', justifyContent: 'center',
            color: 'var(--text-muted)', fontSize: 12,
          }}>
            <Icon size={28} color={color} style={{ opacity: 0.4 }} />
          </div>
        )}
        {/* Severity badge */}
        <div style={{
          position: 'absolute', top: 8, right: 8, fontSize: 10,
          padding: '2px 8px', borderRadius: 4, fontWeight: 600,
          color: '#fff', background: color,
        }}>
          {event.severity === 'high' ? '高危' : event.severity === 'medium' ? '中危' : '低危'}
        </div>
      </div>

      {/* Info */}
      <div style={{ padding: 10 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 6, marginBottom: 6 }}>
          <Icon size={14} color={color} />
          <span style={{ fontSize: 13, fontWeight: 500 }}>{eventLabels[event.eventType]}</span>
        </div>
        <div style={{ fontSize: 11, color: 'var(--text-muted)', lineHeight: 1.6 }}>
          <div>{event.cameraName} · {formatTime(event.startTime)}</div>
          <div>涉及: {personLabels.length > 0 ? personLabels.join(', ') : '未关联人物'}</div>
          <div>置信度: {(event.confidence * 100).toFixed(0)}%</div>
        </div>
      </div>

      {/* Actions */}
      <div style={{
        padding: '6px 10px', borderTop: '1px solid var(--border-color)',
        display: 'flex', justifyContent: 'flex-end',
      }}>
        <button onClick={e => { e.stopPropagation(); onReview?.(event.id) }} style={{
          background: 'transparent', border: 'none', color: event.reviewed ? 'var(--accent-green)' : 'var(--text-muted)',
          cursor: 'pointer', fontSize: 11, display: 'flex', alignItems: 'center', gap: 4, padding: '4px 8px', borderRadius: 4,
        }}>
          {event.reviewed ? <Eye size={12} /> : <EyeOff size={12} />}
          {event.reviewed ? '已查看' : '标为已查看'}
        </button>
      </div>
    </div>
  )
}
