import { useMemo, useRef, useState } from 'react'
import { Play, Pause, SkipBack, SkipForward, Volume2, Maximize, Clock } from 'lucide-react'

interface VideoPlayerProps {
  videoFileId?: number
  videoFile?: string
  cameraName: string
  timestamp: string
  frameOffsetSec: number
  startOffsetSec?: number
  endOffsetSec?: number
  onClose?: () => void
}

export default function VideoPlayer({ videoFileId, videoFile, cameraName, timestamp, frameOffsetSec, startOffsetSec, endOffsetSec, onClose }: VideoPlayerProps) {
  const videoRef = useRef<HTMLVideoElement | null>(null)
  const [playing, setPlaying] = useState(false)
  const [currentTime, setCurrentTime] = useState(0)
  const [duration, setDuration] = useState(0)
  const [error, setError] = useState(() => videoFileId ? '' : '当前检索结果没有关联可播放录像')

  const streamURL = useMemo(() => {
    if (!videoFileId) return ''
    return `/api/videos/${videoFileId}/stream`
  }, [videoFileId])

  async function togglePlay() {
    const video = videoRef.current
    if (!video) return
    if (video.paused) {
      try {
        await video.play()
        setPlaying(true)
      } catch (err) {
        setError(err instanceof Error ? err.message : '视频播放失败')
      }
      return
    }
    video.pause()
    setPlaying(false)
  }

  function seek(nextTime: number) {
    const video = videoRef.current
    if (!video) return
    const safeDuration = Number.isFinite(video.duration) && video.duration > 0 ? video.duration : duration
    const clamped = Math.max(0, Math.min(safeDuration || nextTime, nextTime))
    video.currentTime = clamped
    setCurrentTime(clamped)
  }

  function formatTime(seconds: number) {
    const safe = Number.isFinite(seconds) ? Math.max(0, seconds) : 0
    const h = Math.floor(safe / 3600)
    const m = Math.floor((safe % 3600) / 60)
    const sec = Math.floor(safe % 60)
    return `${h.toString().padStart(2, '0')}:${m.toString().padStart(2, '0')}:${sec.toString().padStart(2, '0')}`
  }

  const progressPct = duration > 0 ? (currentTime / duration) * 100 : 0
  const highlightStart = Math.max(0, startOffsetSec ?? frameOffsetSec)
  const highlightEnd = Math.max(highlightStart, endOffsetSec ?? highlightStart)
  const trackMax = duration || Math.max(highlightEnd, frameOffsetSec, 1)
  const highlightLeftPct = trackMax > 0 ? (highlightStart / trackMax) * 100 : 0
  const highlightWidthPct = trackMax > 0 ? (Math.max(0, highlightEnd - highlightStart) / trackMax) * 100 : 0

  return (
    <div style={{
      background: '#000', borderRadius: 12, overflow: 'hidden',
      border: '1px solid var(--border-color)', position: 'relative',
    }}>
      <div style={{
        aspectRatio: '16/9', background: '#05070b',
        display: 'flex', alignItems: 'center', justifyContent: 'center',
        position: 'relative',
      }}>
        {streamURL ? (
          <video
            key={streamURL}
            ref={videoRef}
            data-testid="video-player"
            src={streamURL}
            preload="metadata"
            playsInline
            style={{ width: '100%', height: '100%', background: '#000', objectFit: 'contain' }}
            onLoadedMetadata={() => {
              const video = videoRef.current
              if (!video) return
              const loadedDuration = Number.isFinite(video.duration) ? video.duration : 0
              setDuration(loadedDuration)
              const initialSeek = startOffsetSec ?? frameOffsetSec
              const targetTime = Math.min(Math.max(initialSeek, 0), loadedDuration || initialSeek)
              if (targetTime > 0) {
                video.currentTime = targetTime
                setCurrentTime(targetTime)
              }
            }}
            onTimeUpdate={() => {
              const video = videoRef.current
              if (!video) return
              setCurrentTime(video.currentTime || 0)
              if (Number.isFinite(video.duration) && video.duration > 0) {
                setDuration(video.duration)
              }
            }}
            onPlay={() => setPlaying(true)}
            onPause={() => setPlaying(false)}
            onEnded={() => setPlaying(false)}
            onError={() => {
              const mediaError = videoRef.current?.error
              setError(mediaError?.message || '视频加载失败，可能是文件缺失或编码暂不支持')
              setPlaying(false)
            }}
          />
        ) : (
          <div style={{ color: 'var(--text-muted)', fontSize: 13 }}>暂无可播放录像</div>
        )}

        <div style={{
          position: 'absolute', top: 12, left: 16,
          display: 'flex', flexDirection: 'column', gap: 4,
          pointerEvents: 'none',
        }}>
          <span style={{ fontSize: 13, color: 'rgba(255,255,255,0.92)', fontWeight: 500 }}>
            {cameraName}
          </span>
          <span style={{ fontSize: 11, color: 'rgba(255,255,255,0.68)' }}>
            {timestamp}
          </span>
          {videoFile && (
            <span style={{ fontSize: 11, color: 'rgba(255,255,255,0.52)' }}>
              {videoFile}
            </span>
          )}
        </div>

        {!playing && streamURL && !error && (
          <button
            type="button"
            onClick={() => void togglePlay()}
            style={{
              width: 56, height: 56, borderRadius: '50%',
              background: 'rgba(0,0,0,0.6)', border: '1px solid rgba(255,255,255,0.12)',
              display: 'flex', alignItems: 'center', justifyContent: 'center',
              cursor: 'pointer', position: 'absolute', top: '50%', left: '50%',
              transform: 'translate(-50%, -50%)',
            }}
          >
            <Play size={24} color="white" />
          </button>
        )}

        {error && (
          <div style={{
            position: 'absolute', inset: 0, display: 'flex', alignItems: 'center', justifyContent: 'center',
            background: 'rgba(0,0,0,0.55)', color: '#fff', fontSize: 13, padding: 24, textAlign: 'center',
          }}>
            {error}
          </div>
        )}
      </div>

      <div style={{ padding: '10px 16px', background: '#111' }}>
        <div style={{ position: 'relative', marginBottom: 10 }}>
          <div
            data-testid="appearance-highlight"
            style={{
              position: 'absolute',
              left: `${highlightLeftPct}%`,
              width: `${Math.max(highlightWidthPct, 0.75)}%`,
              top: '50%',
              transform: 'translateY(-50%)',
              height: 8,
              borderRadius: 999,
              background: 'rgba(75,131,255,0.28)',
              pointerEvents: 'none',
            }}
          />
          <input
            type="range"
            min={0}
            max={trackMax}
            value={Math.min(currentTime, trackMax)}
            onChange={(e) => seek(Number(e.target.value))}
            style={{
              width: '100%', height: 4, appearance: 'none', outline: 'none',
              background: `linear-gradient(to right, var(--accent-blue) ${progressPct}%, var(--bg-tertiary) ${progressPct}%)`,
              borderRadius: 2, cursor: 'pointer',
            }}
          />
        </div>
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            <button onClick={() => void togglePlay()} style={btnStyle} disabled={!streamURL}>
              {playing ? <Pause size={16} /> : <Play size={16} />}
            </button>
            <button onClick={() => seek(currentTime - 10)} style={btnStyle} disabled={!streamURL}>
              <SkipBack size={14} />
            </button>
            <button onClick={() => seek(currentTime + 10)} style={btnStyle} disabled={!streamURL}>
              <SkipForward size={14} />
            </button>
            <span style={{ fontSize: 12, color: 'var(--text-muted)', fontFamily: 'monospace', marginLeft: 8 }}>
              {formatTime(currentTime)} / {formatTime(duration)}
            </span>
            <span style={{ fontSize: 11, color: 'var(--text-muted)' }}>
              命中区间 {formatTime(highlightStart)} - {formatTime(highlightEnd)}
            </span>
          </div>
          <div style={{ display: 'flex', alignItems: 'center', gap: 4 }}>
            <button style={btnStyle} disabled><Volume2 size={14} /></button>
            <button style={btnStyle} disabled><Clock size={14} /></button>
            <button
              style={btnStyle}
              disabled={!streamURL}
              onClick={() => videoRef.current?.requestFullscreen?.()}
            >
              <Maximize size={14} />
            </button>
            {onClose && <button onClick={onClose} style={btnStyle}>关闭</button>}
          </div>
        </div>
      </div>
    </div>
  )
}

const btnStyle: React.CSSProperties = {
  background: 'transparent', border: '1px solid var(--border-color)',
  borderRadius: 6, color: 'var(--text-secondary)', cursor: 'pointer',
  padding: '6px 8px', display: 'flex', alignItems: 'center',
  justifyContent: 'center', transition: 'all 0.15s',
}
