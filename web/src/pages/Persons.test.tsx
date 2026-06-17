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
      expect(screen.getByAltText('张三')).toBeTruthy()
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
})
