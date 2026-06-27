import { existsSync } from 'node:fs'
import { test, expect } from '@playwright/test'

const rootPath = process.env.AICAM_E2E_VIDEO_ROOT || ''
const cameraName = '山东老家天井2'
const dateName = '20260321AM'

test.describe('Shandong full flow', () => {
  test.skip(!rootPath || !existsSync(`${rootPath}/${cameraName}`), 'AICAM_E2E_VIDEO_ROOT real camera directory not mounted')

  test('[TC-058][TC-059][TC-060][TC-061][TC-062] 山东老家天井2 真实链路', async ({ page, request }) => {
    test.setTimeout(240000)

    await page.goto('/settings')
    await expect(page.getByRole('heading', { name: '系统设置', level: 2 })).toBeVisible()

    const pathInput = page.getByPlaceholder('/absolute/path/to/@TimeLapse').first()
    await pathInput.fill(rootPath)
    await page.getByRole('button', { name: '保存设置' }).click()

    await page.getByRole('button', { name: '校验' }).first().click()
    await expect(page.getByText('路径可用')).toBeVisible({ timeout: 15000 })

    await page.getByRole('button', { name: /扫描识别摄像头/ }).click()
    await expect(page.getByRole('button', { name: `${cameraName} @ @TimeLapse`, exact: true })).toBeVisible({ timeout: 30000 })

    await page.getByRole('button', { name: new RegExp(`@TimeLapse · ${rootPath.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}`) }).click()
    await page.getByRole('button', { name: `${cameraName} @ @TimeLapse`, exact: true }).click()
    await page.getByRole('button', { name: dateName }).click()
    await page.getByRole('button', { name: /开始补扫描/ }).click()
    await expect(page.getByText(/发现 \d+ 个摄像头，新增 \d+ 个录像文件。|GPU-only 模式阻塞|补扫描失败/)).toBeVisible({ timeout: 30000 })

    await page.getByRole('link', { name: '任务管理' }).click()
    await expect(page.getByRole('heading', { name: '任务管理', level: 2 })).toBeVisible()

    await page.waitForFunction(async () => {
      const resp = await fetch('/api/tasks?limit=100')
      const tasks = await resp.json()
      return Array.isArray(tasks) && tasks.some((task) => task.camera_name === '山东老家天井2')
    }, undefined, { timeout: 120000 })
    await page.getByRole('button', { name: '刷新' }).click()
    await expect(page.getByTestId('task-row').filter({ hasText: cameraName }).first()).toBeVisible({ timeout: 30000 })

    await page.getByRole('link', { name: '录像检索' }).click()
    await expect(page.getByRole('heading', { name: '录像检索', level: 2 })).toBeVisible()
    const selects = page.locator('select')
    await selects.nth(1).selectOption({ label: cameraName })
    await expect(page.getByText(/(\d+ 条结果|暂无结果)/).first()).toBeVisible({ timeout: 30000 })

    await page.getByRole('link', { name: '每日摘要' }).click()
    await expect(page.getByRole('heading', { name: '每日摘要', level: 2 })).toBeVisible()

    await page.getByRole('link', { name: '人脸管理' }).click()
    await expect(page.getByRole('heading', { name: '人脸管理', level: 2 })).toBeVisible()

    await page.getByRole('link', { name: '仪表盘' }).click()
    await expect(page.getByRole('heading', { name: '系统仪表盘', level: 2 })).toBeVisible()

    const statusResp = await request.get('/api/system/status')
    const status = await statusResp.json()
    await expect(page.getByText(new RegExp(`队列\\s*${status.queue_length}`)).first()).toBeVisible()
  })
})
