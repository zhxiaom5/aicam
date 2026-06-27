// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import VideoPlayer from './VideoPlayer'

const apiMocks = vi.hoisted(() => ({
  getVideoOverlay: vi.fn().mockResolvedValue({
    videoFileId: 18,
    mode: 'face',
    sourceId: 7,
    frames: [
      {
        frameOffsetSec: 180,
        timestamp: '2026-04-15T17:07:42Z',
        boxes: [
          {
            detectionId: 91,
            type: 'face',
            label: '阿姨',
            confidence: 0.91,
            bbox: [100, 120, 200, 260],
          },
        ],
      },
      {
        frameOffsetSec: 182,
        timestamp: '2026-04-15T17:07:44Z',
        boxes: [
          {
            detectionId: 92,
            type: 'face',
            label: '阿姨',
            confidence: 0.95,
            bbox: [180, 200, 320, 360],
          },
        ],
      },
    ],
  }),
}))

vi.mock('../lib/api', () => ({
  getVideoOverlay: apiMocks.getVideoOverlay,
}))

describe('VideoPlayer', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('renders a real video element wired to the stream endpoint', () => {
    render(
      <VideoPlayer
        videoFileId={18}
        videoFile="sample.mp4"
        cameraName="山东老家天井2"
        timestamp="2026-04-15T17:04:42Z"
        frameOffsetSec={187}
        startOffsetSec={180}
        endOffsetSec={205}
        overlayMode="face"
        overlaySourceId={7}
      />,
    )

    const video = screen.getByTestId('video-player') as HTMLVideoElement
    expect(video.getAttribute('src')).toBe('/api/videos/18/stream')
  })

  it('seeks to the requested frame offset after metadata loads', () => {
    render(
      <VideoPlayer
        videoFileId={18}
        videoFile="sample.mp4"
        cameraName="山东老家天井2"
        timestamp="2026-04-15T17:04:42Z"
        frameOffsetSec={187}
        startOffsetSec={180}
        endOffsetSec={205}
        overlayMode="face"
        overlaySourceId={7}
      />,
    )

    const video = screen.getByTestId('video-player') as HTMLVideoElement
    Object.defineProperty(video, 'duration', { configurable: true, value: 600 })
    Object.defineProperty(video, 'currentTime', { configurable: true, writable: true, value: 0 })

    fireEvent.loadedMetadata(video)

    expect(video.currentTime).toBe(180)
    expect(screen.getByText('00:03:00 / 00:10:00')).toBeTruthy()
    expect(screen.getByText('命中区间 00:03:00 - 00:03:25')).toBeTruthy()
    const highlight = screen.getByTestId('appearance-highlight')
    expect(highlight.getAttribute('style')).toContain('left: 30%')
    expect(highlight.getAttribute('style')).toContain('width: 4.166666666666666%')
  })

  it('falls back to no initial seek when the browser demuxer rejects seeking', async () => {
    render(
      <VideoPlayer
        videoFileId={29}
        videoFile="broken-seek.mp4"
        cameraName="正常-客厅双目摄像头"
        timestamp="2026-06-23T19:03:59Z"
        frameOffsetSec={48}
        startOffsetSec={48}
        endOffsetSec={55}
        overlayMode="face"
        overlaySourceId={527}
      />,
    )

    const video = screen.getByTestId('video-player') as HTMLVideoElement
    Object.defineProperty(video, 'duration', { configurable: true, value: 58 })
    Object.defineProperty(video, 'currentTime', { configurable: true, writable: true, value: 0 })
    Object.defineProperty(video, 'error', {
      configurable: true,
      value: { message: 'PipelineStatus::PIPELINE_ERROR_READ: FFmpegDemuxer: demuxer seek failed' },
    })

    fireEvent.loadedMetadata(video)
    expect(video.currentTime).toBe(48)

    fireEvent.error(video)

    expect(await screen.findByText(/已切换为从头播放兼容模式/)).toBeTruthy()
    await waitFor(() => {
      expect((screen.getByTestId('video-player') as HTMLVideoElement).getAttribute('src')).toBe('/api/videos/29/stream')
    })

    const fallbackVideo = screen.getByTestId('video-player') as HTMLVideoElement
    Object.defineProperty(fallbackVideo, 'duration', { configurable: true, value: 58 })
    Object.defineProperty(fallbackVideo, 'currentTime', { configurable: true, writable: true, value: 0 })
    fireEvent.loadedMetadata(fallbackVideo)

    expect(fallbackVideo.currentTime).toBe(0)
    expect(screen.getByText('00:00:00 / 00:00:58')).toBeTruthy()
    expect(screen.getByText('命中区间 00:00:48 - 00:00:55')).toBeTruthy()
  })

  it('adjusts playback speed with slow and fast controls', () => {
    render(
      <VideoPlayer
        videoFileId={18}
        videoFile="sample.mp4"
        cameraName="山东老家天井2"
        timestamp="2026-04-15T17:04:42Z"
        frameOffsetSec={187}
      />,
    )

    const video = screen.getByTestId('video-player') as HTMLVideoElement
    Object.defineProperty(video, 'playbackRate', { configurable: true, writable: true, value: 1 })

    expect(screen.getByTestId('playback-rate').textContent).toBe('1x')

    fireEvent.click(screen.getByLabelText('快放'))
    expect(screen.getByTestId('playback-rate').textContent).toBe('1.5x')
    expect(video.playbackRate).toBe(1.5)

    fireEvent.click(screen.getByLabelText('快放'))
    expect(screen.getByTestId('playback-rate').textContent).toBe('2x')
    expect(video.playbackRate).toBe(2)

    fireEvent.click(screen.getByLabelText('慢放'))
    expect(screen.getByTestId('playback-rate').textContent).toBe('1.5x')
    expect(video.playbackRate).toBe(1.5)
  })

  it('keeps playback controls from compressing the timestamp and hit range', () => {
    render(
      <VideoPlayer
        videoFileId={18}
        videoFile="sample.mp4"
        cameraName="山东老家天井2"
        timestamp="2026-04-15T17:04:42Z"
        frameOffsetSec={187}
        startOffsetSec={180}
        endOffsetSec={205}
        overlayMode="face"
        overlaySourceId={7}
      />,
    )

    const controlBar = screen.getByTestId('video-control-bar')
    const primaryControls = screen.getByTestId('primary-video-controls')
    const timeInfo = screen.getByTestId('video-time-info')
    const utilityControls = screen.getByTestId('utility-video-controls')

    expect(controlBar.getAttribute('style')).toContain('flex-wrap: wrap')
    expect(primaryControls.getAttribute('style')).toContain('flex: 0 0 auto')
    expect(timeInfo.getAttribute('style')).toContain('flex-wrap: wrap')
    expect(timeInfo.getAttribute('style')).toContain('min-width: 0')
    expect(utilityControls.getAttribute('style')).toContain('flex: 0 0 auto')
    expect(screen.getByTestId('playback-rate').getAttribute('style')).toContain('min-width: 44px')
  })

  it('renders overlay labels and updates to the nearest frame on time changes', async () => {
    render(
      <VideoPlayer
        videoFileId={18}
        videoFile="sample.mp4"
        cameraName="山东老家天井2"
        timestamp="2026-04-15T17:04:42Z"
        frameOffsetSec={187}
        startOffsetSec={180}
        endOffsetSec={205}
        overlayMode="face"
        overlaySourceId={7}
      />,
    )

    const video = screen.getByTestId('video-player') as HTMLVideoElement
    Object.defineProperty(video, 'duration', { configurable: true, value: 600 })
    Object.defineProperty(video, 'currentTime', { configurable: true, writable: true, value: 0 })
    Object.defineProperty(video, 'videoWidth', { configurable: true, value: 640 })
    Object.defineProperty(video, 'videoHeight', { configurable: true, value: 360 })
    Object.defineProperty(video, 'clientWidth', { configurable: true, value: 640 })
    Object.defineProperty(video, 'clientHeight', { configurable: true, value: 360 })

    fireEvent.loadedMetadata(video)

    expect(await screen.findByText('阿姨 91%')).toBeTruthy()
    expect(apiMocks.getVideoOverlay).toHaveBeenCalledWith(18, expect.objectContaining({ scope: 'video' }))

    video.currentTime = 183
    fireEvent.timeUpdate(video)

    expect(await screen.findByText('阿姨 95%')).toBeTruthy()
  })

  it('keeps tiny face boxes visible instead of rendering only a label strip', async () => {
    apiMocks.getVideoOverlay.mockResolvedValueOnce({
      videoFileId: 18,
      mode: 'face',
      sourceId: 7,
      coordinateWidth: 1280,
      coordinateHeight: 720,
      frames: [
        {
          frameOffsetSec: 180,
          timestamp: '2026-04-15T17:07:42Z',
          boxes: [
            {
              detectionId: 93,
              type: 'face',
              label: 'face-1781557363795586000',
              confidence: 0.86,
              bbox: [300, 430, 340, 490],
            },
          ],
        },
      ],
    })
    render(
      <VideoPlayer
        videoFileId={18}
        videoFile="sample.mp4"
        cameraName="正常-客厅摄像头2"
        timestamp="2026-06-14T19:34:34Z"
        frameOffsetSec={180}
        startOffsetSec={180}
        endOffsetSec={198}
        overlayMode="face"
        overlaySourceId={7}
      />,
    )

    const video = screen.getByTestId('video-player') as HTMLVideoElement
    Object.defineProperty(video, 'duration', { configurable: true, value: 360 })
    Object.defineProperty(video, 'currentTime', { configurable: true, writable: true, value: 0 })
    Object.defineProperty(video, 'videoWidth', { configurable: true, value: 1280 })
    Object.defineProperty(video, 'videoHeight', { configurable: true, value: 720 })
    Object.defineProperty(video, 'clientWidth', { configurable: true, value: 640 })
    Object.defineProperty(video, 'clientHeight', { configurable: true, value: 360 })

    fireEvent.loadedMetadata(video)

    const box = await screen.findByTestId('overlay-box-93')
    const rects = box.querySelectorAll('rect')
    expect(Number(rects[0].getAttribute('width'))).toBeGreaterThanOrEqual(28)
    expect(Number(rects[0].getAttribute('height'))).toBeGreaterThanOrEqual(28)
    expect(Number(rects[1].getAttribute('width'))).toBeLessThanOrEqual(150)
  })

  it('maps overlay boxes using the analysis coordinate space instead of the source video resolution', async () => {
    apiMocks.getVideoOverlay.mockResolvedValueOnce({
      videoFileId: 18,
      mode: 'event',
      sourceId: 1028,
      coordinateWidth: 1280,
      coordinateHeight: 720,
      frames: [
        {
          frameOffsetSec: 94,
          timestamp: '2026-06-16T04:56:46Z',
          boxes: [
            {
              detectionId: 1028,
              type: 'event-person',
              label: '跌倒/躺倒',
              confidence: 0.65,
              bbox: [817.75, 453.25, 885.25, 693.75],
            },
          ],
        },
      ],
    })

    render(
      <VideoPlayer
        videoFileId={18}
        videoFile="event.mp4"
        cameraName="正常-客厅摄像头2"
        timestamp="2026-06-16T04:56:46Z"
        frameOffsetSec={94}
        startOffsetSec={94}
        endOffsetSec={94}
        overlayMode="event"
        overlaySourceId={1028}
      />,
    )

    const video = screen.getByTestId('video-player') as HTMLVideoElement
    Object.defineProperty(video, 'duration', { configurable: true, value: 127 })
    Object.defineProperty(video, 'currentTime', { configurable: true, writable: true, value: 0 })
    Object.defineProperty(video, 'videoWidth', { configurable: true, value: 2560 })
    Object.defineProperty(video, 'videoHeight', { configurable: true, value: 1440 })
    Object.defineProperty(video, 'clientWidth', { configurable: true, value: 640 })
    Object.defineProperty(video, 'clientHeight', { configurable: true, value: 360 })

    fireEvent.loadedMetadata(video)

    const box = await screen.findByTestId('overlay-box-1028')
    const rect = box.querySelector('rect')
    expect(Number(rect?.getAttribute('x'))).toBeCloseTo(408.875, 3)
    expect(Number(rect?.getAttribute('y'))).toBeCloseTo(226.625, 3)
  })

  it('keeps event boxes visible only inside the detected event time range', async () => {
    apiMocks.getVideoOverlay.mockResolvedValueOnce({
      videoFileId: 18,
      mode: 'event',
      sourceId: 1028,
      coordinateWidth: 1280,
      coordinateHeight: 720,
      frames: [
        {
          frameOffsetSec: 94,
          timestamp: '2026-06-16T04:56:46Z',
          boxes: [
            {
              detectionId: 1028,
              type: 'event-person',
              label: '跌倒/躺倒',
              confidence: 0.65,
              bbox: [817.75, 453.25, 885.25, 693.75],
            },
          ],
        },
      ],
    })

    render(
      <VideoPlayer
        videoFileId={18}
        videoFile="event.mp4"
        cameraName="正常-客厅摄像头2"
        timestamp="2026-06-16T04:56:46Z"
        frameOffsetSec={94}
        startOffsetSec={94}
        endOffsetSec={94}
        overlayMode="event"
        overlaySourceId={1028}
      />,
    )

    const video = screen.getByTestId('video-player') as HTMLVideoElement
    Object.defineProperty(video, 'duration', { configurable: true, value: 127 })
    Object.defineProperty(video, 'currentTime', { configurable: true, writable: true, value: 0 })
    Object.defineProperty(video, 'videoWidth', { configurable: true, value: 2560 })
    Object.defineProperty(video, 'videoHeight', { configurable: true, value: 1440 })
    Object.defineProperty(video, 'clientWidth', { configurable: true, value: 640 })
    Object.defineProperty(video, 'clientHeight', { configurable: true, value: 360 })

    fireEvent.loadedMetadata(video)

    expect(screen.getByTestId('hit-range-text').textContent).toContain('命中区间 00:01:34 - 00:01:35')
    expect(await screen.findByTestId('overlay-box-1028')).toBeTruthy()

    video.currentTime = 95.5
    fireEvent.timeUpdate(video)

    expect(screen.queryByTestId('video-overlay')).toBeNull()
  })

  it('interpolates overlay boxes between adjacent detection frames', async () => {
    apiMocks.getVideoOverlay.mockResolvedValueOnce({
      videoFileId: 18,
      mode: 'face',
      sourceId: 7,
      coordinateWidth: 1280,
      coordinateHeight: 720,
      frames: [
        {
          frameOffsetSec: 10,
          timestamp: '2026-06-14T19:33:44Z',
          boxes: [
            {
              detectionId: 91,
              type: 'face',
              label: '阿姨',
              confidence: 0.8,
              bbox: [100, 100, 200, 200],
            },
          ],
        },
        {
          frameOffsetSec: 20,
          timestamp: '2026-06-14T19:33:54Z',
          boxes: [
            {
              detectionId: 92,
              type: 'face',
              label: '阿姨',
              confidence: 0.9,
              bbox: [300, 300, 400, 400],
            },
          ],
        },
      ],
    })

    render(
      <VideoPlayer
        videoFileId={18}
        videoFile="sample.mp4"
        cameraName="正常-客厅摄像头2"
        timestamp="2026-06-14T19:33:44Z"
        frameOffsetSec={10}
        startOffsetSec={10}
        endOffsetSec={20}
        overlayMode="face"
        overlaySourceId={7}
      />,
    )

    const video = screen.getByTestId('video-player') as HTMLVideoElement
    Object.defineProperty(video, 'duration', { configurable: true, value: 60 })
    Object.defineProperty(video, 'currentTime', { configurable: true, writable: true, value: 0 })
    Object.defineProperty(video, 'videoWidth', { configurable: true, value: 1280 })
    Object.defineProperty(video, 'videoHeight', { configurable: true, value: 720 })
    Object.defineProperty(video, 'clientWidth', { configurable: true, value: 640 })
    Object.defineProperty(video, 'clientHeight', { configurable: true, value: 360 })

    fireEvent.loadedMetadata(video)
    video.currentTime = 15
    fireEvent.timeUpdate(video)

    const box = await screen.findByTestId('overlay-box-91')
    const rect = box.querySelector('rect')
    expect(Number(rect?.getAttribute('x'))).toBeCloseTo(100, 3)
    expect(Number(rect?.getAttribute('y'))).toBeCloseTo(100, 3)
  })

  it('renders the hit range text in bold and hides overlay boxes outside the hit range', async () => {
    apiMocks.getVideoOverlay.mockResolvedValueOnce({
      videoFileId: 18,
      mode: 'face',
      sourceId: 7,
      coordinateWidth: 1280,
      coordinateHeight: 720,
      frames: [
        {
          frameOffsetSec: 10,
          timestamp: '2026-06-14T19:33:44Z',
          boxes: [
            {
              detectionId: 91,
              type: 'face',
              label: '阿姨',
              confidence: 0.91,
              bbox: [100, 120, 200, 260],
            },
          ],
        },
        {
          frameOffsetSec: 20,
          timestamp: '2026-06-14T19:33:54Z',
          boxes: [
            {
              detectionId: 92,
              type: 'face',
              label: '阿姨',
              confidence: 0.95,
              bbox: [180, 200, 320, 360],
            },
          ],
        },
      ],
    })

    render(
      <VideoPlayer
        videoFileId={18}
        videoFile="sample.mp4"
        cameraName="正常-客厅摄像头2"
        timestamp="2026-06-14T19:33:44Z"
        frameOffsetSec={10}
        startOffsetSec={10}
        endOffsetSec={20}
        overlayMode="face"
        overlaySourceId={7}
      />,
    )

    const video = screen.getByTestId('video-player') as HTMLVideoElement
    Object.defineProperty(video, 'duration', { configurable: true, value: 60 })
    Object.defineProperty(video, 'currentTime', { configurable: true, writable: true, value: 0 })
    Object.defineProperty(video, 'videoWidth', { configurable: true, value: 1280 })
    Object.defineProperty(video, 'videoHeight', { configurable: true, value: 720 })
    Object.defineProperty(video, 'clientWidth', { configurable: true, value: 640 })
    Object.defineProperty(video, 'clientHeight', { configurable: true, value: 360 })

    fireEvent.loadedMetadata(video)

    const hitRange = screen.getByTestId('hit-range-text')
    expect(hitRange.textContent).toContain('命中区间 00:00:10 - 00:00:20')
    expect(hitRange.getAttribute('style')).toContain('font-weight: 800')
    expect(hitRange.getAttribute('style')).not.toContain('border:')
    expect(hitRange.getAttribute('style')).not.toContain('background:')

    expect(await screen.findByTestId('video-overlay')).toBeTruthy()

    video.currentTime = 9
    fireEvent.timeUpdate(video)
    expect(screen.queryByTestId('video-overlay')).toBeNull()

    video.currentTime = 15
    fireEvent.timeUpdate(video)
    expect(await screen.findByTestId('video-overlay')).toBeTruthy()

    video.currentTime = 21
    fireEvent.timeUpdate(video)
    expect(screen.queryByTestId('video-overlay')).toBeNull()
  })
})
