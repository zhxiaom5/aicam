import { describe, expect, it, vi, afterEach } from 'vitest'

import { getEvents, getSummaries, reviewEvent } from './api'

describe('getEvents', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('normalizes null person labels to an empty array', async () => {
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
            snapshot_url: '',
            reviewed: false,
          },
        ],
      }),
    )

    const events = await getEvents()

    expect(events).toHaveLength(1)
    expect(events[0].personLabels).toEqual([])
    expect(events[0].cameraName).toBe('山东老家天井2')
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
              face_appearance_count: 2,
              body_appearance_count: 5,
              event_count: 1,
              event_type_counts: { fall: 1 },
              activity_count: 344,
              activity_percent: 0.39,
            }),
          },
        ],
      }),
    )

    const summaries = await getSummaries('2026-06-14')

    expect(summaries).toHaveLength(1)
    expect(summaries[0].content.faceAppearanceCount).toBe(2)
    expect(summaries[0].content.persons[0].timeRanges).toEqual(['19:33:41~19:34:54'])
    expect(summaries[0].content.eventTypeCounts.fall).toBe(1)
  })
})
