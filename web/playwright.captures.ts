import { defineConfig } from '@playwright/test'
import suite from './playwright.config'

/** Takes the pictures of the site, the ones `docs/site/app/lib/shot-files.ts` names, from the screens of the layout suite. */
export default defineConfig({
  ...suite,
  testMatch: 'captures.ts',
  reporter: 'list',
  projects: [{ name: '1440x900', use: { viewport: { width: 1440, height: 900 } } }],
})
