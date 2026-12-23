import { defineConfig } from '@playwright/test'
import suite from './playwright.config'

const FROM = process.env['CAPTURES_FROM']
const { webServer, ...shared } = suite

/** Takes the pictures of the site, the ones `docs/site/app/lib/shot-files.ts` names, from the demo of this build or of a running Mitoshi. */
export default defineConfig({
  ...shared,
  testMatch: 'captures.ts',
  reporter: 'list',
  timeout: 180_000,
  expect: { timeout: 90_000 },
  use: { ...suite.use, deviceScaleFactor: 2, bypassCSP: true, ...(FROM ? { baseURL: FROM } : {}) },
  projects: [{ name: 'site' }],
  ...(FROM || !webServer ? {} : { webServer }),
})
