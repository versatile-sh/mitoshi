import { env } from 'node:process'
import { defineConfig, devices } from '@playwright/test'

const out = env['OUT'] ?? 'replay-samples'

export default defineConfig({
  testDir: '.',
  testMatch: '*.sample.ts',
  outputDir: `${out}/results`,
  retries: 2,
  workers: 1,
  timeout: 20_000,
  reporter: [['line'], ['blob', { outputFile: `${out}/report.zip` }]],
  use: {
    ...devices['Desktop Chrome'],
    trace: 'on',
    launchOptions: { executablePath: env['PW_CHROMIUM'] ?? '/usr/bin/chromium' },
  },
  projects: [{ name: 'chromium' }],
})
