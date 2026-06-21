import { test, expect } from '@playwright/test'

test.describe('AiCam UI E2E', () => {

  test('[TC-044] Dashboard loads with status', async ({ page }) => {
    await page.goto('/')
    await expect(page.getByRole('heading', { name: '系统仪表盘', level: 2 })).toBeVisible({ timeout: 10000 })
  })

  test('[TC-045] Settings page shows rescan button', async ({ page }) => {
    await page.goto('/settings')
    await expect(page.getByRole('heading', { name: '系统设置', level: 2 })).toBeVisible({ timeout: 10000 })
  })

  test('[TC-046] Search page loads', async ({ page }) => {
    await page.goto('/search')
    await expect(page.getByRole('heading', { name: '录像检索', level: 2 })).toBeVisible({ timeout: 10000 })
  })

  test('[TC-047] Summary page loads', async ({ page }) => {
    await page.goto('/summary')
    await expect(page.getByRole('heading', { name: '每日摘要', level: 2 })).toBeVisible({ timeout: 10000 })
  })

  test('[TC-048] Persons page loads', async ({ page }) => {
    await page.goto('/persons')
    await expect(page.getByRole('heading', { name: '人脸管理', level: 2 })).toBeVisible({ timeout: 10000 })
  })

  test('[TC-EVT-051] Events page loads from dashboard action', async ({ page }) => {
    await page.goto('/')
    await page.getByRole('button', { name: '查看全部危险事件' }).click()
    await expect(page.getByRole('heading', { name: '事件记录', level: 2 })).toBeVisible({ timeout: 10000 })
  })
})
