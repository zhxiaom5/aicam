// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'

import VideoPlayer from './VideoPlayer'

describe('VideoPlayer', () => {
  afterEach(() => {
    cleanup()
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
})
