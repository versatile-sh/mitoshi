import { test } from '@playwright/test'
import { shotFiles } from '../../docs/site/app/lib/shot-files'
import { open, seed, themes } from './open'

const FOLDER = process.env['CAPTURES'] ?? 'captures'

/** Two minutes after the newest record of the demo, so its live run looks live. */
const NOW = new Date('2026-12-18T15:59:00Z')

const REMEMBERED = { 'mitoshi-setup': JSON.stringify({ dismissed: true, confirmed: [] }) }

for (const theme of themes)
  test.describe(theme, () => {
    test.use({ colorScheme: theme, timezoneId: 'UTC', locale: 'en-US' })
    for (const [id, file] of Object.entries(shotFiles))
      test(id, async ({ page }) => {
        await page.setViewportSize(file.window)
        await page.clock.setFixedTime(NOW)
        await seed(page, theme, REMEMBERED)
        await open(page, file.hash)
        await page.screenshot({ path: `${FOLDER}/${id}-${theme}.png`, clip: file.part })
      })
  })
