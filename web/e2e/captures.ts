import { test } from '@playwright/test'
import { shotFiles } from '../../docs/site/app/lib/shot-files'
import { open, seed, settle, themes } from './open'
import { pages } from './pages'

const FOLDER = process.env['CAPTURES'] ?? 'captures'

/** Two minutes after the newest record of the demo, so its live run looks live. */
const NOW = new Date('2026-12-18T15:59:00Z')

const REMEMBERED = { 'mitoshi-setup': JSON.stringify({ dismissed: true, confirmed: [] }) }

for (const theme of themes)
  test.describe(theme, () => {
    test.use({ colorScheme: theme, timezoneId: 'UTC', locale: 'en-US' })
    for (const source of new Set(Object.values(shotFiles).map((f) => f.source)))
      test(source, async ({ page }) => {
        const c = pages.find((p) => p.id === source)
        if (!c) throw new Error(`the layout suite has no page called ${source}`)
        await page.clock.setFixedTime(NOW)
        await seed(page, theme, REMEMBERED)
        await page.route('https://github.com/versatile-sh.png*', (route) => route.continue())
        if (c.mock) await c.mock(page)
        await open(page, c.place, c.query)
        if (c.prepare) {
          await c.prepare(page)
          await settle(page)
        }
        await page.screenshot({ path: `${FOLDER}/pages-${theme}-${source}.png` })
      })
  })
