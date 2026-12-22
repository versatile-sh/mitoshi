import { defineConfig } from '@playwright/test'
import suite from './playwright.config'

/** Takes the pictures of the site, the ones `docs/site/app/lib/shot-files.ts` names, from the demo. */
export default defineConfig({
  ...suite,
  testMatch: 'captures.ts',
  reporter: 'list',
  use: { ...suite.use, deviceScaleFactor: 3 },
  projects: [{ name: 'site' }],
})
