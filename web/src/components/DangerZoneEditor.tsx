import { useState, useRef, useCallback } from 'react'
import { Plus, Trash2, Move, Undo2 } from 'lucide-react'
import type { DangerZone } from '../lib/types'

interface DangerZoneEditorProps {
  zones: DangerZone[]
  onChange: (zones: DangerZone[]) => void
  cameraName: string
}

export default function DangerZoneEditor({ zones, onChange, cameraName }: DangerZoneEditorProps) {
  const [activeZone, setActiveZone] = useState<number | null>(null)
  const [drawing, setDrawing] = useState(false)
  const [currentPoints, setCurrentPoints] = useState<[number, number][]>([])
  const canvasRef = useRef<HTMLDivElement>(null)
  const [canvasSize] = useState({ w: 720, h: 480 })

  const handleCanvasClick = useCallback((e: React.MouseEvent) => {
    if (!drawing) return
    const rect = canvasRef.current?.getBoundingClientRect()
    if (!rect) return
    const x = ((e.clientX - rect.left) / rect.width) * canvasSize.w
    const y = ((e.clientY - rect.top) / rect.height) * canvasSize.h
    setCurrentPoints(prev => [...prev, [Math.round(x), Math.round(y)] as [number, number]])
  }, [drawing, canvasSize])

  const finishDrawing = () => {
    if (currentPoints.length >= 3) {
      onChange([...zones, { name: `区域 ${zones.length + 1}`, polygon: currentPoints }])
    }
    setCurrentPoints([])
    setDrawing(false)
  }

  const deleteZone = (index: number) => {
    onChange(zones.filter((_, i) => i !== index))
    if (activeZone === index) setActiveZone(null)
  }

  const polyToPath = (poly: [number, number][]) => {
    if (poly.length < 2) return ''
    return poly.map((p, i) => `${i === 0 ? 'M' : 'L'} ${(p[0]/canvasSize.w)*100}% ${(p[1]/canvasSize.h)*100}%`).join(' ') + 'Z'
  }

  return (
    <div>
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 12 }}>
        <span style={{ fontSize: 13, color: 'var(--text-secondary)' }}>{cameraName} · 危险区域</span>
        <div style={{ display: 'flex', gap: 6 }}>
          {drawing ? (
            <>
              <button onClick={finishDrawing} style={smBtn}>
                <Undo2 size={13} /> 完成绘制
              </button>
              <button onClick={() => { setCurrentPoints([]); setDrawing(false) }} style={{...smBtn, color: 'var(--accent-red)'}}>
                取消
              </button>
            </>
          ) : (
            <button onClick={() => setDrawing(true)} style={smBtn}>
              <Plus size={13} /> 添加区域
            </button>
          )}
        </div>
      </div>

      {/* Canvas */}
      <div ref={canvasRef} onClick={handleCanvasClick} style={{
        width: '100%', aspectRatio: '3/2', background: '#0a0a0a', borderRadius: 8,
        border: '1px solid var(--border-color)', position: 'relative', overflow: 'hidden',
        cursor: drawing ? 'crosshair' : 'default',
      }}>
        {/* Grid overlay */}
        <svg width="100%" height="100%" style={{ position: 'absolute', inset: 0, pointerEvents: 'none' }}>
          <defs>
            <pattern id="grid" width="40" height="40" patternUnits="userSpaceOnUse">
              <path d="M 40 0 L 0 0 0 40" fill="none" stroke="rgba(255,255,255,0.04)" strokeWidth="1" />
            </pattern>
          </defs>
          <rect width="100%" height="100%" fill="url(#grid)" />
        </svg>
        {/* Camera name overlay */}
        <div style={{
          position: 'absolute', top: 8, left: 12, fontSize: 11,
          color: 'rgba(255,255,255,0.5)', fontFamily: 'monospace',
        }}>
          {cameraName.toUpperCase()} · 绘制危险区域
        </div>

        {/* Saved zones */}
        <svg width="100%" height="100%" style={{ position: 'absolute', inset: 0, pointerEvents: 'none' }}>
          {zones.map((zone, zi) => (
            <g key={zi}>
              <path d={polyToPath(zone.polygon)} fill="rgba(248,113,113,0.15)" stroke="rgba(248,113,113,0.7)" strokeWidth="2" />
              {zone.polygon.map((point, pi) => (
                <circle key={pi} cx={`${(point[0]/canvasSize.w)*100}%`} cy={`${(point[1]/canvasSize.h)*100}%`} r="4" fill="rgba(248,113,113,0.9)" />
              ))}
              <text x="50%" y="50%" textAnchor="middle" dominantBaseline="middle"
                fill="rgba(248,113,113,0.6)" fontSize="12" fontWeight="500">
                {zone.name}
              </text>
            </g>
          ))}
          {/* Current drawing */}
          {currentPoints.length > 0 && (
            <g>
              <polygon points={currentPoints.map(p => `${(p[0]/canvasSize.w)*100}% ${(p[1]/canvasSize.h)*100}%`).join(',')}
                fill="rgba(75,131,255,0.15)" stroke="rgba(75,131,255,0.7)" strokeWidth="2" strokeDasharray="4,3" />
              {currentPoints.map((point, pi) => (
                <circle key={pi} cx={`${(point[0]/canvasSize.w)*100}%`} cy={`${(point[1]/canvasSize.h)*100}%`} r="4" fill="rgba(75,131,255,0.9)" />
              ))}
            </g>
          )}
        </svg>

        {/* Drawing hint */}
        {drawing && (
          <div style={{
            position: 'absolute', bottom: 12, left: '50%', transform: 'translateX(-50%)',
            background: 'rgba(0,0,0,0.7)', color: 'var(--text-secondary)', fontSize: 11,
            padding: '4px 12px', borderRadius: 4,
          }}>
            点击画面添加顶点 ({currentPoints.length} 个点，至少3个)
          </div>
        )}
      </div>

      {/* Zone list */}
      {zones.length > 0 && (
        <div style={{ marginTop: 10, display: 'flex', flexDirection: 'column', gap: 6 }}>
          {zones.map((zone, zi) => (
            <div key={zi} style={{
              display: 'flex', alignItems: 'center', justifyContent: 'space-between',
              padding: '8px 10px', background: 'var(--bg-tertiary)', borderRadius: 6,
              border: '1px solid var(--border-color)',
            }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                <Move size={14} color="var(--text-muted)" />
                <span style={{ fontSize: 13 }}>{zone.name}</span>
                <span style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                  {zone.polygon.length} 个顶点
                </span>
              </div>
              <button onClick={() => deleteZone(zi)} style={{
                background: 'transparent', border: 'none', color: 'var(--text-muted)',
                cursor: 'pointer', padding: 4, borderRadius: 4, display: 'flex',
              }}>
                <Trash2 size={14} />
              </button>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

const smBtn: React.CSSProperties = {
  display: 'flex', alignItems: 'center', gap: 4, fontSize: 12,
  padding: '6px 10px', borderRadius: 6, border: '1px solid var(--border-color)',
  background: 'transparent', color: 'var(--text-secondary)', cursor: 'pointer',
}
