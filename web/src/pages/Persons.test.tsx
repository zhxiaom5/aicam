// @vitest-environment jsdom

import { cleanup, render, screen, waitFor } from '@testing-library/react'
import { fireEvent } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { MemoryRouter, Route, Routes } from 'react-router-dom'

import PersonsPage from './Persons'

vi.mock('../lib/api', () => ({
  getSettings: vi.fn().mockResolvedValue({
    identityCategories: [
      { value: 'child', label: '孩子', builtin: true },
      { value: 'family', label: '家人', builtin: true },
      { value: 'stranger', label: '陌生人', builtin: true },
      { value: 'unknown', label: '未分类', builtin: true },
      { value: 'visitor', label: '访客', builtin: false },
    ],
  }),
  getPersonChart: vi.fn().mockResolvedValue([]),
  getPersons: vi.fn().mockResolvedValue([]),
  getSystemStatus: vi.fn().mockResolvedValue({
    completedTasks: 14,
    totalPersonDetections: 13367,
    totalPoseDetections: 16387,
    totalFacesDetected: 0,
  }),
  mergePersons: vi.fn(),
  updatePerson: vi.fn(),
}))

describe('PersonsPage', () => {
  afterEach(() => {
    cleanup()
  })

  it('shows explanatory empty state when analysis ran but faces are still zero', async () => {
    render(
      <MemoryRouter>
        <PersonsPage />
      </MemoryRouter>,
    )

    await waitFor(() => {
      expect(screen.getByText('当前尚无人脸入库')).toBeTruthy()
    })
    expect(screen.getByText('人脸管理')).toBeTruthy()
    expect(screen.getByText('已完成 14 个分析任务。')).toBeTruthy()
    expect(screen.getByText(/13367 条人形检测、16387 条姿态检测/)).toBeTruthy()
  })

  it('renders real face thumbnail when thumbnailPath exists', async () => {
    const { getPersons } = await import('../lib/api')
    vi.mocked(getPersons).mockResolvedValueOnce([
      {
        id: 1,
        label: '张三',
        category: 'family',
        thumbnailUrl: '/api/thumbnails?path=face-1.jpg',
        faceCount: 5,
      },
    ] as any)

    render(
      <MemoryRouter>
        <PersonsPage />
      </MemoryRouter>,
    )

    await waitFor(() => {
      const thumbnail = screen.getByAltText('张三')
      expect(thumbnail).toBeTruthy()
      expect(thumbnail.getAttribute('style')).toContain('width: auto')
      expect(thumbnail.getAttribute('style')).toContain('height: 180px')
      expect(thumbnail.getAttribute('style')).toContain('object-fit: contain')
    })
  })

  it('uses a two-column clustered layout and wraps long face labels', async () => {
    const longLabel = 'face-1782037563771351606'
    const { getPersons } = await import('../lib/api')
    vi.mocked(getPersons).mockResolvedValueOnce([
      {
        id: 11,
        label: longLabel,
        category: 'unknown',
        thumbnailUrl: '/api/thumbnails?path=face-long.jpg',
        faceCount: 1,
      },
    ] as any)

    render(
      <MemoryRouter>
        <PersonsPage />
      </MemoryRouter>,
    )

    await waitFor(() => {
      const grid = screen.getByTestId('person-card-grid')
      expect(grid.getAttribute('style')).toContain('repeat(2, minmax(0, 1fr))')
      const label = screen.getByText(longLabel)
      expect(label.getAttribute('style')).toContain('overflow-wrap: anywhere')
      expect(label.getAttribute('style')).toContain('word-break: break-all')
    })
  })

  it('opens a larger face preview when clicking thumbnail', async () => {
    const { getPersons } = await import('../lib/api')
    vi.mocked(getPersons).mockResolvedValueOnce([
      {
        id: 1,
        label: '张三',
        category: 'family',
        thumbnailUrl: '/api/thumbnails?path=face-1.jpg',
        faceCount: 5,
      },
    ] as any)

    render(
      <MemoryRouter>
        <PersonsPage />
      </MemoryRouter>,
    )

    await waitFor(() => {
      expect(screen.getByAltText('张三')).toBeTruthy()
    })
    fireEvent.click(screen.getByAltText('张三'))

    await waitFor(() => {
      expect(screen.getByText('人脸预览')).toBeTruthy()
      expect(screen.getByAltText('张三 大图')).toBeTruthy()
    })

    fireEvent.click(screen.getByText('关闭'))
    await waitFor(() => {
      expect(screen.queryByText('人脸预览')).toBeNull()
    })
  })

  it('navigates to filtered search when clicking 查看录像', async () => {
    const { getPersons } = await import('../lib/api')
    vi.mocked(getPersons).mockResolvedValueOnce([
      {
        id: 7,
        label: '阿姨',
        category: 'family',
        faceCount: 1,
      },
    ] as any)

    render(
      <MemoryRouter initialEntries={['/persons']}>
        <Routes>
          <Route path="/persons" element={<PersonsPage />} />
          <Route path="/search" element={<div>录像检索页</div>} />
        </Routes>
      </MemoryRouter>,
    )

    await waitFor(() => {
      expect(screen.getByText('查看录像')).toBeTruthy()
    })
    fireEvent.click(screen.getByText('查看录像'))

    await waitFor(() => {
      expect(screen.getByText('录像检索页')).toBeTruthy()
    })
  })

  it('uses category options from settings', async () => {
    const { getPersons } = await import('../lib/api')
    vi.mocked(getPersons).mockResolvedValueOnce([
      {
        id: 8,
        label: '访客A',
        category: 'visitor',
        faceCount: 1,
      },
    ] as any)

    render(
      <MemoryRouter>
        <PersonsPage />
      </MemoryRouter>,
    )

    await waitFor(() => {
      expect(screen.getByDisplayValue('访客')).toBeTruthy()
    })
  })

  it('navigates to filtered search when clicking a trend bar date', async () => {
    const today = new Date().toISOString().slice(0, 10)
    const { getPersons, getPersonChart } = await import('../lib/api')
    vi.mocked(getPersons).mockResolvedValueOnce([
      {
        id: 9,
        label: '阿姨',
        category: 'family',
        faceCount: 1,
      },
    ] as any)
    vi.mocked(getPersonChart).mockResolvedValueOnce([
      { date: today, appearances: 2 },
    ] as any)

    render(
      <MemoryRouter initialEntries={['/persons']}>
        <Routes>
          <Route path="/persons" element={<PersonsPage />} />
          <Route path="/search" element={<div>录像检索页</div>} />
        </Routes>
      </MemoryRouter>,
    )

    await waitFor(() => {
      expect(screen.getByLabelText(`${today} 2次出现`)).toBeTruthy()
    })
    fireEvent.click(screen.getByLabelText(`${today} 2次出现`))

    await waitFor(() => {
      expect(screen.getByText('录像检索页')).toBeTruthy()
    })
  })

  it('navigates to settings category section when clicking 管理分类', async () => {
    const { getPersons } = await import('../lib/api')
    vi.mocked(getPersons).mockResolvedValueOnce([
      {
        id: 10,
        label: '阿姨',
        category: 'family',
        faceCount: 1,
      },
    ] as any)

    render(
      <MemoryRouter initialEntries={['/persons']}>
        <Routes>
          <Route path="/persons" element={<PersonsPage />} />
          <Route path="/settings" element={<div>系统设置页</div>} />
        </Routes>
      </MemoryRouter>,
    )

    await waitFor(() => {
      expect(screen.getByText('管理分类')).toBeTruthy()
    })
    fireEvent.click(screen.getByText('管理分类'))

    await waitFor(() => {
      expect(screen.getByText('系统设置页')).toBeTruthy()
    })
  })

  it('opens batch merge dialog and submits the chosen target person', async () => {
    const { getPersons, mergePersons } = await import('../lib/api')
    vi.mocked(getPersons).mockResolvedValueOnce([
      {
        id: 1,
        label: '阿姨',
        category: 'family',
        thumbnailUrl: '/api/thumbnails?path=face-1.jpg',
        faceCount: 3,
      },
      {
        id: 2,
        label: '正正',
        category: 'child',
        thumbnailUrl: '/api/thumbnails?path=face-2.jpg',
        faceCount: 9,
      },
    ] as any)
    vi.mocked(mergePersons).mockResolvedValueOnce({ status: 'ok' } as any)

    render(
      <MemoryRouter>
        <PersonsPage />
      </MemoryRouter>,
    )

    await waitFor(() => {
      expect(screen.getByText('阿姨')).toBeTruthy()
      expect(screen.getByText('正正')).toBeTruthy()
    })

    fireEvent.click(screen.getByLabelText('选择人脸-1'))
    fireEvent.click(screen.getByLabelText('选择人脸-2'))
    fireEvent.click(screen.getByText('批量合并 2 人'))

    await waitFor(() => {
      expect(screen.getByText('合并人脸身份')).toBeTruthy()
    })
    expect((screen.getByLabelText('保留正正') as HTMLInputElement).checked).toBe(true)

    fireEvent.click(screen.getByLabelText('保留阿姨'))
    fireEvent.click(screen.getByText('确认合并'))

    await waitFor(() => {
      expect(mergePersons).toHaveBeenCalledWith({
        personIds: [1, 2],
        targetId: 1,
        targetLabel: '阿姨',
      })
    })
  })
})
