import { useEffect, useMemo, useRef, useState } from 'react'
import { Play, Pause, SkipBack, SkipForward, Volume2, Maximize, Clock, ChevronsLeft, ChevronsRight } from 'lucide-react'
import { getVideoOverlay } from '../lib/api'
import type { VideoOverlayFrame } from '../lib/types'

interface VideoPlayerProps {
  videoFileId?: number
  videoFile?: string
  cameraName: string
  timestamp: string
  frameOffsetSec: number
  startOffsetSec?: number
  endOffsetSec?: number
  overlayMode?: 'face' | 'body' | 'event'
  overlaySourceId?: number
  onClose?: () => void
}

export default function VideoPlayer({ videoFileId, videoFile, cameraName, timestamp, frameOffsetSec, startOffsetSec, endOffsetSec, overlayMode, overlaySourceId, onClose }: VideoPlayerProps) {
  const videoRef = useRef<HTMLVideoElement | null>(null)
  const surfaceRef = useRef<HTMLDivElement | null>(null)
  const [playing, setPlaying] = useState(false)
  const [currentTime, setCurrentTime] = useState(0)
  const [duration, setDuration] = useState(0)
  const [playbackRate, setPlaybackRate] = useState(1)
  const [error, setError] = useState(() => videoFileId ? '' : '当前检索结果没有关联可播放录像')
  const [playbackWarning, setPlaybackWarning] = useState('')
  const [initialSeekDisabled, setInitialSeekDisabled] = useState(false)
  const initialSeekDoneRef = useRef(false)
  const [overlayState, setOverlayState] = useState<{ key: string; frames: VideoOverlayFrame[]; coordinateWidth: number; coordinateHeight: number }>({
    key: '',
    frames: [],
    coordinateWidth: 0,
    coordinateHeight: 0,
  })
  const [videoViewport, setVideoViewport] = useState(() => ({
    scale: 0,
    width: 0,
    height: 0,
    offsetX: 0,
    offsetY: 0,
    surfaceWidth: 1,
    surfaceHeight: 1,
  }))

  const streamURL = useMemo(() => {
    if (!videoFileId) return ''
    return `/api/videos/${videoFileId}/stream`
  }, [videoFileId])
  const displayError = error || (videoFileId ? '' : '当前检索结果没有关联可播放录像')
  const overlayKey = `${videoFileId || 0}:${overlayMode || ''}:${overlaySourceId || 0}:${startOffsetSec ?? ''}:${endOffsetSec ?? ''}`

  useEffect(() => {
    initialSeekDoneRef.current = false
  }, [videoFileId, frameOffsetSec, startOffsetSec, endOffsetSec])

  useEffect(() => {
    if (!videoRef.current) return
    videoRef.current.playbackRate = playbackRate
  }, [playbackRate, streamURL])

  useEffect(() => {
    if (!videoFileId || !overlayMode || !overlaySourceId) {
      return
    }
    let active = true
    void getVideoOverlay(videoFileId, {
      mode: overlayMode,
      appearanceId: overlayMode === 'event' ? undefined : overlaySourceId,
      eventId: overlayMode === 'event' ? overlaySourceId : undefined,
      startOffsetSec,
      endOffsetSec,
      scope: overlayMode === 'event' ? 'appearance' : 'video',
    })
      .then((payload) => {
        if (!active) return
        setOverlayState({
          key: overlayKey,
          frames: Array.isArray(payload?.frames) ? payload.frames : [],
          coordinateWidth: Number(payload?.coordinate_width || payload?.coordinateWidth || 0),
          coordinateHeight: Number(payload?.coordinate_height || payload?.coordinateHeight || 0),
        })
      })
      .catch(() => {
        if (!active) return
        setOverlayState({ key: overlayKey, frames: [], coordinateWidth: 0, coordinateHeight: 0 })
      })
    return () => {
      active = false
    }
  }, [videoFileId, overlayMode, overlaySourceId, startOffsetSec, endOffsetSec, overlayKey])

  useEffect(() => {
    const syncViewport = () => {
      const video = videoRef.current
      if (!video) return
      const naturalWidth = Number(video.videoWidth || 0)
      const naturalHeight = Number(video.videoHeight || 0)
      const clientWidth = Number(video.clientWidth || surfaceRef.current?.clientWidth || 0)
      const clientHeight = Number(video.clientHeight || surfaceRef.current?.clientHeight || 0)
      if (naturalWidth <= 0 || naturalHeight <= 0 || clientWidth <= 0 || clientHeight <= 0) {
        setVideoViewport((prev) => (
          prev.scale === 0 &&
          prev.surfaceWidth === Math.max(clientWidth, 1) &&
          prev.surfaceHeight === Math.max(clientHeight, 1)
        ) ? prev : {
          scale: 0,
          width: 0,
          height: 0,
          offsetX: 0,
          offsetY: 0,
          surfaceWidth: Math.max(clientWidth, 1),
          surfaceHeight: Math.max(clientHeight, 1),
        })
        return
      }
      const scale = Math.min(clientWidth / naturalWidth, clientHeight / naturalHeight)
      const width = naturalWidth * scale
      const height = naturalHeight * scale
      const next = {
        scale,
        width,
        height,
        offsetX: (clientWidth - width) / 2,
        offsetY: (clientHeight - height) / 2,
        surfaceWidth: clientWidth,
        surfaceHeight: clientHeight,
      }
      setVideoViewport((prev) => (
        prev.scale === next.scale &&
        prev.width === next.width &&
        prev.height === next.height &&
        prev.offsetX === next.offsetX &&
        prev.offsetY === next.offsetY &&
        prev.surfaceWidth === next.surfaceWidth &&
        prev.surfaceHeight === next.surfaceHeight
      ) ? prev : next)
    }

    syncViewport()
    if (typeof ResizeObserver !== 'undefined' && surfaceRef.current) {
      const observer = new ResizeObserver(() => syncViewport())
      observer.observe(surfaceRef.current)
      return () => observer.disconnect()
    }
    window.addEventListener('resize', syncViewport)
    return () => window.removeEventListener('resize', syncViewport)
  }, [])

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

  function changePlaybackRate(direction: -1 | 1) {
    setPlaybackRate((prev) => {
      const currentIndex = playbackRates.findIndex((rate) => rate === prev)
      const fallbackIndex = playbackRates.reduce((bestIndex, rate, index) => (
        Math.abs(rate - prev) < Math.abs(playbackRates[bestIndex] - prev) ? index : bestIndex
      ), 0)
      const nextIndex = Math.max(0, Math.min(playbackRates.length - 1, (currentIndex >= 0 ? currentIndex : fallbackIndex) + direction))
      return playbackRates[nextIndex]
    })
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
  const rawHighlightEnd = Math.max(highlightStart, endOffsetSec ?? highlightStart)
  const highlightEnd = rawHighlightEnd > highlightStart ? rawHighlightEnd : highlightStart + 1
  const trackMax = duration || Math.max(highlightEnd, frameOffsetSec, 1)
  const highlightLeftPct = trackMax > 0 ? (highlightStart / trackMax) * 100 : 0
  const highlightWidthPct = trackMax > 0 ? (Math.max(0, highlightEnd - highlightStart) / trackMax) * 100 : 0
  const isWithinHitRange = currentTime >= highlightStart && currentTime <= highlightEnd
  const hitAccent = overlayAccentColor(overlayMode)
  const activeOverlayFrame = useMemo(() => {
    if (!isWithinHitRange) return null
    const overlayFrames = overlayState.key === overlayKey ? overlayState.frames : []
    if (!overlayFrames.length) return null
    let currentIndex = -1
    for (let index = 0; index < overlayFrames.length; index += 1) {
      const frame = overlayFrames[index]
      if (frame.frameOffsetSec <= currentTime) {
        currentIndex = index
        continue
      }
      break
    }
    if (currentIndex < 0) return null

    const current = overlayFrames[currentIndex]
    const next = overlayFrames[currentIndex + 1]
    const maxInterpolationGapSec = 15
    const maxHoldSec = 3
    if (!next) {
      return currentTime - current.frameOffsetSec <= maxHoldSec ? current : null
    }
    const gap = next.frameOffsetSec - current.frameOffsetSec
    if (gap <= 0 || gap > maxInterpolationGapSec) {
      return currentTime - current.frameOffsetSec <= maxHoldSec ? current : null
    }
    const ratio = Math.max(0, Math.min(1, (currentTime - current.frameOffsetSec) / gap))
    return interpolateOverlayFrame(current, next, ratio)
  }, [currentTime, isWithinHitRange, overlayKey, overlayState.frames, overlayState.key])

  return (
    <div style={{
      background: '#000', borderRadius: 12, overflow: 'hidden',
      border: '1px solid var(--border-color)', position: 'relative',
    }}>
      <div style={{
        aspectRatio: '16/9', background: '#05070b',
        display: 'flex', alignItems: 'center', justifyContent: 'center',
        position: 'relative',
      }} ref={surfaceRef}>
        {streamURL ? (
          <video
            key={`${streamURL}:${initialSeekDisabled ? 'no-initial-seek' : 'initial-seek'}`}
            ref={videoRef}
            data-testid="video-player"
            src={streamURL}
            preload="metadata"
            playsInline
            style={{ width: '100%', height: '100%', background: '#000', objectFit: 'contain' }}
            onLoadedMetadata={() => {
              const video = videoRef.current
              if (!video) return
              setError('')
              setPlaybackWarning('')
              setInitialSeekDisabled(false)
              const loadedDuration = Number.isFinite(video.duration) ? video.duration : 0
              video.playbackRate = playbackRate
              setDuration(loadedDuration)
              const initialSeek = startOffsetSec ?? frameOffsetSec
              const targetTime = Math.min(Math.max(initialSeek, 0), loadedDuration || initialSeek)
              if (!initialSeekDisabled && !initialSeekDoneRef.current && targetTime > 0) {
                initialSeekDoneRef.current = true
                video.currentTime = targetTime
                setCurrentTime(targetTime)
              } else if (initialSeekDisabled) {
                setCurrentTime(video.currentTime || 0)
              }
              const naturalWidth = Number(video.videoWidth || 0)
              const naturalHeight = Number(video.videoHeight || 0)
              const clientWidth = Number(video.clientWidth || surfaceRef.current?.clientWidth || 0)
              const clientHeight = Number(video.clientHeight || surfaceRef.current?.clientHeight || 0)
              if (naturalWidth > 0 && naturalHeight > 0 && clientWidth > 0 && clientHeight > 0) {
                const scale = Math.min(clientWidth / naturalWidth, clientHeight / naturalHeight)
                setVideoViewport({
                  scale,
                  width: naturalWidth * scale,
                  height: naturalHeight * scale,
                  offsetX: (clientWidth - naturalWidth * scale) / 2,
                  offsetY: (clientHeight - naturalHeight * scale) / 2,
                  surfaceWidth: clientWidth,
                  surfaceHeight: clientHeight,
                })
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
              const message = mediaError?.message || '视频加载失败，可能是文件缺失或编码暂不支持'
              const initialSeek = Math.max(0, startOffsetSec ?? frameOffsetSec)
              if (!initialSeekDisabled && initialSeek > 0 && isInitialSeekFailure(message)) {
                initialSeekDoneRef.current = false
                setInitialSeekDisabled(true)
                setPlaybackWarning('该录像的浏览器索引不支持直接跳转，已切换为从头播放兼容模式。命中区间仍保留，可手动拖动查看。')
                setError('')
                setCurrentTime(0)
                setPlaying(false)
                return
              }
              setError(message)
              setPlaying(false)
            }}
          />
        ) : (
          <div style={{ color: 'var(--text-muted)', fontSize: 13 }}>暂无可播放录像</div>
        )}

        {activeOverlayFrame && videoViewport.scale > 0 && (
          <svg
            data-testid="video-overlay"
            style={{ position: 'absolute', inset: 0, pointerEvents: 'none' }}
            viewBox={`0 0 ${Math.max(videoViewport.surfaceWidth, 1)} ${Math.max(videoViewport.surfaceHeight, 1)}`}
            preserveAspectRatio="none"
          >
            {activeOverlayFrame.boxes.map((box) => {
              const color = overlayColor(box.type)
              const coordWidth = overlayState.key === overlayKey && overlayState.coordinateWidth > 0 ? overlayState.coordinateWidth : 1280
              const coordHeight = overlayState.key === overlayKey && overlayState.coordinateHeight > 0 ? overlayState.coordinateHeight : 720
              const overlayScale = Math.min(videoViewport.surfaceWidth / coordWidth, videoViewport.surfaceHeight / coordHeight)
              const overlayWidth = coordWidth * overlayScale
              const overlayHeight = coordHeight * overlayScale
              const overlayOffsetX = (videoViewport.surfaceWidth - overlayWidth) / 2
              const overlayOffsetY = (videoViewport.surfaceHeight - overlayHeight) / 2
              const rawX = overlayOffsetX + box.bbox[0] * overlayScale
              const rawY = overlayOffsetY + box.bbox[1] * overlayScale
              const rawWidth = Math.max(1, (box.bbox[2] - box.bbox[0]) * overlayScale)
              const rawHeight = Math.max(1, (box.bbox[3] - box.bbox[1]) * overlayScale)
              const minBoxSize = box.type === 'face' ? 28 : 18
              const width = Math.max(minBoxSize, rawWidth)
              const height = Math.max(minBoxSize, rawHeight)
              const x = Math.max(overlayOffsetX, rawX - Math.max(0, width - rawWidth) / 2)
              const y = Math.max(overlayOffsetY, rawY - Math.max(0, height - rawHeight) / 2)
              const shortLabel = box.label.length > 18 ? `${box.label.slice(0, 15)}...` : box.label
              const label = `${shortLabel} ${Math.round(box.confidence * 100)}%`
              const labelWidth = Math.min(150, Math.max(56, label.length * 7 + 16))
              const labelY = y >= 24 ? y - 24 : Math.min(videoViewport.surfaceHeight - 22, y + height + 4)
              return (
                <g key={box.detectionId} data-testid={`overlay-box-${box.detectionId}`}>
                  <rect
                    x={x}
                    y={y}
                    width={width}
                    height={height}
                    fill="none"
                    stroke={color}
                    strokeWidth="2.5"
                    rx="4"
                    vectorEffect="non-scaling-stroke"
                  />
                  <rect
                    x={x}
                    y={labelY}
                    width={labelWidth}
                    height="20"
                    rx="4"
                    fill={color}
                    opacity="0.88"
                  />
                  <text
                    x={x + 8}
                    y={labelY + 14}
                    fill="#fff"
                    fontSize="12"
                    fontWeight="600"
                    data-testid={`overlay-label-${box.detectionId}`}
                  >
                    {label}
                  </text>
                </g>
              )
            })}
          </svg>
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

        {!playing && streamURL && !displayError && (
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

        {displayError && (
          <div style={{
            position: 'absolute', inset: 0, display: 'flex', alignItems: 'center', justifyContent: 'center',
            background: 'rgba(0,0,0,0.55)', color: '#fff', fontSize: 13, padding: 24, textAlign: 'center',
          }}>
            {displayError}
          </div>
        )}
      </div>

      <div style={{ padding: '10px 16px', background: '#111' }}>
        {playbackWarning && (
          <div
            role="status"
            style={{
              marginBottom: 8,
              padding: '7px 10px',
              borderRadius: 8,
              border: '1px solid rgba(245,158,11,0.35)',
              background: 'rgba(245,158,11,0.12)',
              color: '#fbbf24',
              fontSize: 12,
              lineHeight: 1.5,
            }}
          >
            {playbackWarning}
          </div>
        )}
        <div style={{ position: 'relative', marginBottom: 10 }}>
          <div
            data-testid="appearance-highlight"
            style={{
              position: 'absolute',
              left: `${highlightLeftPct}%`,
              width: `${Math.max(highlightWidthPct, 0.75)}%`,
              top: '50%',
              transform: 'translateY(-50%)',
              height: 12,
              borderRadius: 999,
              background: `linear-gradient(90deg, ${hitAccent}ee, ${hitAccent}99)`,
              boxShadow: `0 0 0 1px ${hitAccent}, 0 0 14px ${hitAccent}66`,
              opacity: 0.86,
              pointerEvents: 'none',
              zIndex: 0,
            }}
          />
          <input
            type="range"
            min={0}
            max={trackMax}
            value={Math.min(currentTime, trackMax)}
            onChange={(e) => seek(Number(e.target.value))}
            style={{
              position: 'relative',
              zIndex: 1,
              width: '100%', height: 4, appearance: 'none', outline: 'none',
              background: `linear-gradient(to right, var(--accent-blue) ${progressPct}%, var(--bg-tertiary) ${progressPct}%)`,
              borderRadius: 2, cursor: 'pointer',
            }}
          />
        </div>
        <div
          data-testid="video-control-bar"
          style={{
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            gap: 10,
            flexWrap: 'wrap',
          }}
        >
          <div data-testid="primary-video-controls" style={{ display: 'flex', alignItems: 'center', gap: 8, flex: '0 0 auto' }}>
            <button onClick={() => void togglePlay()} style={btnStyle} disabled={!streamURL}>
              {playing ? <Pause size={16} /> : <Play size={16} />}
            </button>
            <button onClick={() => seek(currentTime - 10)} style={btnStyle} disabled={!streamURL}>
              <SkipBack size={14} />
            </button>
            <button onClick={() => seek(currentTime + 10)} style={btnStyle} disabled={!streamURL}>
              <SkipForward size={14} />
            </button>
            <div style={speedControlStyle} aria-label="播放速度">
              <button
                type="button"
                aria-label="慢放"
                onClick={() => changePlaybackRate(-1)}
                style={speedBtnStyle}
                disabled={!streamURL || playbackRate <= playbackRates[0]}
              >
                <ChevronsLeft size={14} />
              </button>
              <span data-testid="playback-rate" style={speedValueStyle}>
                {formatPlaybackRate(playbackRate)}
              </span>
              <button
                type="button"
                aria-label="快放"
                onClick={() => changePlaybackRate(1)}
                style={speedBtnStyle}
                disabled={!streamURL || playbackRate >= playbackRates[playbackRates.length - 1]}
              >
                <ChevronsRight size={14} />
              </button>
            </div>
          </div>
          <div
            data-testid="video-time-info"
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              gap: '4px 10px',
              flex: '1 1 180px',
              minWidth: 0,
              flexWrap: 'wrap',
            }}
          >
            <span style={{ fontSize: 12, color: 'var(--text-muted)', fontFamily: 'monospace' }}>
              {formatTime(currentTime)} / {formatTime(duration)}
            </span>
            <span
              data-testid="hit-range-text"
              style={{
                fontSize: 11,
                color: hitAccent,
                fontWeight: 800,
                padding: '2px 0',
              }}
            >
              命中区间 {formatTime(highlightStart)} - {formatTime(highlightEnd)}
            </span>
          </div>
          <div data-testid="utility-video-controls" style={{ display: 'flex', alignItems: 'center', gap: 4, flex: '0 0 auto' }}>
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

const playbackRates = [0.25, 0.5, 0.75, 1, 1.5, 2, 4, 8, 16]

function formatPlaybackRate(rate: number) {
  return `${Number.isInteger(rate) ? rate.toFixed(0) : rate.toString()}x`
}

function overlayColor(type: string) {
  switch (type) {
    case 'face':
      return '#4b83ff'
    case 'body':
      return '#22c7a8'
    case 'event-person':
      return '#f97316'
    default:
      return '#e5e7eb'
  }
}

function overlayAccentColor(mode?: 'face' | 'body' | 'event') {
  switch (mode) {
    case 'body':
      return '#22c7a8'
    case 'event':
      return '#f97316'
    case 'face':
    default:
      return '#4b83ff'
  }
}

function isInitialSeekFailure(message: string) {
  return /seek|demuxer|PIPELINE_ERROR_READ|pipeline_error_read/i.test(message)
}

function interpolateOverlayFrame(current: VideoOverlayFrame, next: VideoOverlayFrame, ratio: number): VideoOverlayFrame {
  const nextByTypeAndLabel = new Map<string, typeof next.boxes[number][]>()
  for (const box of next.boxes) {
    const key = `${box.type}:${box.label}`
    const boxes = nextByTypeAndLabel.get(key) || []
    boxes.push(box)
    nextByTypeAndLabel.set(key, boxes)
  }
  const boxes = current.boxes.map((box, index) => {
    const key = `${box.type}:${box.label}`
    const candidates = nextByTypeAndLabel.get(key) || []
    const target = candidates.shift() || next.boxes[index]
    if (!target) return box
    return {
      ...box,
      confidence: box.confidence + (target.confidence - box.confidence) * ratio,
      bbox: [
        box.bbox[0] + (target.bbox[0] - box.bbox[0]) * ratio,
        box.bbox[1] + (target.bbox[1] - box.bbox[1]) * ratio,
        box.bbox[2] + (target.bbox[2] - box.bbox[2]) * ratio,
        box.bbox[3] + (target.bbox[3] - box.bbox[3]) * ratio,
      ] as [number, number, number, number],
    }
  })
  return {
    frameOffsetSec: current.frameOffsetSec + (next.frameOffsetSec - current.frameOffsetSec) * ratio,
    timestamp: current.timestamp,
    boxes,
  }
}

const btnStyle: React.CSSProperties = {
  background: 'transparent', border: '1px solid var(--border-color)',
  borderRadius: 6, color: 'var(--text-secondary)', cursor: 'pointer',
  padding: '6px 8px', display: 'flex', alignItems: 'center',
  justifyContent: 'center', transition: 'all 0.15s',
}

const speedControlStyle: React.CSSProperties = {
  display: 'grid',
  gridTemplateColumns: '28px 44px 28px',
  alignItems: 'center',
  border: '1px solid var(--border-color)',
  borderRadius: 6,
  overflow: 'hidden',
  background: 'rgba(255,255,255,0.03)',
}

const speedBtnStyle: React.CSSProperties = {
  ...btnStyle,
  border: 0,
  borderRadius: 0,
  padding: '6px',
}

const speedValueStyle: React.CSSProperties = {
  minWidth: 44,
  textAlign: 'center',
  fontSize: 12,
  fontWeight: 700,
  color: 'var(--text-primary)',
  fontFamily: 'monospace',
  lineHeight: '26px',
}
