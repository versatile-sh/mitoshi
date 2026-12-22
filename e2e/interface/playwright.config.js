const { env } = require('node:process')
const { defineConfig } = require('@playwright/test')

module.exports = defineConfig({
  testDir: 'tests',
  reporter: 'line',
  use: {
    baseURL: 'http://127.0.0.1:4173',
    viewport: { width: 1280, height: 720 },
    launchOptions: { executablePath: env.PW_CHROMIUM },
  },
  projects: [{ name: 'chromium' }],
  webServer: { command: 'node server.js', url: 'http://127.0.0.1:4173' },
})
