import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: './e2e',
  timeout: 180000,
  retries: 1,
  use: {
    headless: true,
    viewport: { width: 1440, height: 900 },
    baseURL: 'http://127.0.0.1:8081',
  },
  webServer: {
    command: 'cd .. && AICAM_CONFIG=web/e2e/config.e2e.yaml rtk go run .',
    port: 8081,
    reuseExistingServer: false,
    timeout: 120000,
  },
})
