import { expect, test } from '@playwright/test'
import { shotFiles } from '../../docs/site/app/lib/shot-files'
import { open, seed, settle, themes } from './open'

const FOLDER = process.env['CAPTURES'] ?? 'captures'

/** Two minutes after the newest record of the demo, so its live run looks live. */
const NOW = new Date('2026-12-18T15:59:00Z')

const REMEMBERED = { 'mitoshi-setup': JSON.stringify({ dismissed: true, confirmed: [] }) }

/** What belongs to the machine of the visitor and not to the product: the account card and the scrollbars. */
const OUT_OF_SIGHT =
  '.side-card.is-foot, .page-rail { display: none !important } * { scrollbar-width: none !important }'

for (const theme of themes)
  test.describe(theme, () => {
    test.use({ colorScheme: theme, timezoneId: 'UTC', locale: 'en-US' })
    for (const [id, file] of Object.entries(shotFiles))
      test(id, async ({ page }) => {
        await page.setViewportSize(file.window)
        await page.clock.setFixedTime(NOW)
        await seed(page, theme, REMEMBERED)
        await open(page, file.place)
        await page.addStyleTag({ content: OUT_OF_SIGHT })
        await expect(page.getByText(file.shows).filter({ visible: true }).first()).toBeVisible()
        await settle(page)
        await page.screenshot({ path: `${FOLDER}/${id}-${theme}.png`, clip: file.part })
      })
  })
