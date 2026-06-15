import { test, expect } from '@playwright/test'

test.describe('AiCam Full-Stack E2E', () => {

  test('system status API returns valid JSON', async ({ request }) => {
    const resp = await request.get('/api/system/status')
    const data = await resp.json()
    expect(resp.ok()).toBeTruthy()
    expect(data).toHaveProperty('cameras_total')
    expect(data).toHaveProperty('total_events')
    expect(data).toHaveProperty('gpu_utilization')
  })

  test('cameras API returns camera list', async ({ request }) => {
    const resp = await request.get('/api/system/cameras')
    const data = await resp.json()
    expect(resp.ok()).toBeTruthy()
    expect(Array.isArray(data)).toBeTruthy()
    expect(data.length).toBeGreaterThan(0)
    expect(data[0]).toHaveProperty('name')
  })

  test('persons API returns persons list', async ({ request }) => {
    const resp = await request.get('/api/persons')
    const data = await resp.json()
    expect(resp.ok()).toBeTruthy()
    expect(Array.isArray(data)).toBeTruthy()
  })

  test('events API returns events list', async ({ request }) => {
    const resp = await request.get('/api/search/events')
    const data = await resp.json()
    expect(resp.ok()).toBeTruthy()
    expect(Array.isArray(data)).toBeTruthy()
  })

  test('UI → API integration: frontend loads and proxies to backend', async ({ page }) => {
    await page.goto('/')
    await page.waitForSelector('text=系统仪表盘', { timeout: 10000 })
    await expect(page.locator('h2')).toContainText('系统仪表盘')
  })

  test('UI search page loads and renders data', async ({ page }) => {
    await page.goto('/search')
    await page.waitForSelector('text=筛选条件', { timeout: 10000 })
    await expect(page.locator('h2')).toContainText('录像检索')
  })

  test('UI persons page loads', async ({ page }) => {
    await page.goto('/persons')
    await page.waitForSelector('text=人脸管理', { timeout: 10000 })
    await expect(page.locator('h2')).toContainText('人脸管理')
  })

  test('UI full navigation flow thru all 6 pages', async ({ page }) => {
    await page.goto('/')
    await expect(page.locator('h2')).toContainText('系统仪表盘')

    await page.click('text=录像检索')
    await expect(page.locator('h2')).toContainText('录像检索')

    await page.click('text=每日摘要')
    await expect(page.locator('h2')).toContainText('每日摘要')

    await page.click('text=人脸管理')
    await expect(page.locator('h2')).toContainText('人脸管理')

    await page.click('text=任务管理')
    await expect(page.locator('h2')).toContainText('任务管理')

    await page.click('text=系统设置')
    await expect(page.locator('h2')).toContainText('系统设置')
  })
})
