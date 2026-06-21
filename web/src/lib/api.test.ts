import { describe, expect, it, vi, afterEach } from 'vitest'

import { getEvents, getSummaries, getVideoOverlay, reviewEvent } from './api'

describe('getEvents', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('normalizes null person labels to an empty array and thumbnail URLs', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: true,
        json: async () => [
          {
            id: 1,
            camera_name: '山东老家天井2',
            event_type: 'fall',
            severity: 'medium',
            start_time: '2026-04-15T17:07:24Z',
            end_time: '2026-04-15T17:07:26Z',
            person_labels: null,
            confidence: 0.65,
            snapshot_url: 'event-1.jpg',
            reviewed: false,
            video_file_id: 18,
            frame_offset_sec: 24,
          },
        ],
      }),
    )

    const events = await getEvents()

    expect(events).toHaveLength(1)
    expect(events[0].personLabels).toEqual([])
    expect(events[0].cameraName).toBe('山东老家天井2')
    expect(events[0].snapshotUrl).toBe('/api/thumbnails?path=event-1.jpg')
  })

  it('posts reviewed status to the backend', async () => {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({ status: 'ok', reviewed: true }),
    })
    vi.stubGlobal('fetch', fetchMock)

    await reviewEvent(7, true)

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/events/7/review',
      expect.objectContaining({
        method: 'POST',
      }),
    )
  })

  it('passes query params when loading filtered events', async () => {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => [],
    })
    vi.stubGlobal('fetch', fetchMock)

    await getEvents({
      camera_id: '33',
      date_from: '2026-06-14',
      date_to: '2026-06-14',
    })

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/search/events?camera_id=33&date_from=2026-06-14&date_to=2026-06-14',
      expect.any(Object),
    )
  })

  it('normalizes paged event responses for management pages', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: true,
        json: async () => ({
          total: 1,
          page: 1,
          page_size: 50,
          results: [
            {
              id: 2,
              camera_name: '客厅',
              event_type: 'fall',
              severity: 'medium',
              start_time: '2026-06-16T04:00:00Z',
              person_labels: null,
              snapshot_url: 'event-2.jpg',
            },
          ],
        }),
      }),
    )

    const events = await getEvents()

    expect(events).toHaveLength(1)
    expect(events[0].personLabels).toEqual([])
    expect(events[0].snapshotUrl).toBe('/api/thumbnails?path=event-2.jpg')
  })

  it('parses structured summary content from JSON strings', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: true,
        json: async () => [
          {
            id: 9,
            date: '2026-06-14',
            camera_id: 33,
            generated_at: '2026-06-15T08:00:00Z',
            content: JSON.stringify({
              status: 'ready',
              status_message: '已生成真实摘要',
              persons: [
                {
                  label: '正正',
                  category: 'unknown',
                  appearances: 31,
                  time_ranges: ['19:33:41~19:34:54'],
                },
              ],
              bodies: [
                {
                  label: 'body-11',
                  category: 'unknown',
                  appearances: 12,
                  time_ranges: ['19:33:41~19:35:01'],
                },
              ],
              danger_events: [
                {
                  event_type: 'fall',
                  count: 1,
                  time_ranges: ['19:34:57~19:35:02'],
                },
              ],
              face_appearance_count: 2,
              body_appearance_count: 5,
              event_count: 1,
              event_type_counts: { fall: 1 },
              activity_count: 344,
              activity_percent: 0.39,
              hourly_face_appearances: Array.from({ length: 24 }, (_, hour) => hour === 19 ? 2 : 0),
              hourly_body_appearances: Array.from({ length: 24 }, (_, hour) => hour === 19 ? 5 : 0),
              hourly_events: Array.from({ length: 24 }, (_, hour) => hour === 19 ? 1 : 0),
              hourly_activity: Array.from({ length: 24 }, (_, hour) => hour === 19 ? 3 : 0),
            }),
          },
        ],
      }),
    )

    const summaries = await getSummaries('2026-06-14')

    expect(summaries).toHaveLength(1)
    expect(summaries[0].content.faceAppearanceCount).toBe(2)
    expect(summaries[0].content.persons[0].timeRanges).toEqual(['19:33:41~19:34:54'])
    expect(summaries[0].content.bodies[0].timeRanges).toEqual(['19:33:41~19:35:01'])
    expect(summaries[0].content.dangerEvents[0].eventType).toBe('fall')
    expect(summaries[0].content.eventTypeCounts.fall).toBe(1)
    expect(summaries[0].content.hourlyFaceAppearances[19]).toBe(2)
    expect(summaries[0].content.hourlyBodyAppearances[19]).toBe(5)
    expect(summaries[0].content.hourlyEvents[19]).toBe(1)
    expect(summaries[0].content.hourlyActivity[19]).toBe(3)
  })

  it('requests overlay timeline using video and source filters', async () => {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({ video_file_id: 18, mode: 'face', source_id: 7, frames: [] }),
    })
    vi.stubGlobal('fetch', fetchMock)

    await getVideoOverlay(18, {
      mode: 'face',
      appearanceId: 7,
      startOffsetSec: 12,
      endOffsetSec: 17,
    })

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/videos/18/overlay?mode=face&appearance_id=7&start_offset_sec=12&end_offset_sec=17',
      expect.any(Object),
    )
  })
})
