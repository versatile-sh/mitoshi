import { expect, test, type Page } from '@playwright/test'
import { shotFiles } from '../../docs/site/app/lib/shot-files'
import { open, seed, settle, themes } from './open'

const FOLDER = process.env['CAPTURES'] ?? 'captures'

const REMEMBERED = { 'mitoshi-setup': JSON.stringify({ dismissed: true, confirmed: [] }) }

/** What belongs to the machine of the visitor and not to the product: the account card and the scrollbars. */
const OUT_OF_SIGHT =
  '.side-card.is-foot, .page-rail { display: none !important } * { scrollbar-color: transparent transparent !important }'

/** Waits for the file of every image that stands in the window, so that no picture shows an empty box. */
const imagesArrived = (page: Page) =>
  page.evaluate(() =>
    Promise.all(
      [...document.images]
        .filter((image) => image.getBoundingClientRect().top < innerHeight)
        .map((image) => image.decode()),
    ).then(() => undefined),
  )

for (const theme of themes)
  test.describe(theme, () => {
    test.use({ colorScheme: theme, timezoneId: 'UTC', locale: 'en-US' })
    for (const [id, file] of Object.entries(shotFiles))
      test(id, async ({ page }) => {
        await page.setViewportSize(file.window)
        await seed(page, theme, REMEMBERED)
        await open(page, file.place)
        await page.addStyleTag({ content: OUT_OF_SIGHT })
        await expect(page.getByText(file.shows).filter({ visible: true }).first()).toBeVisible()
        await imagesArrived(page)
        await settle(page)
        const corner = 'from' in file ? await page.locator(file.from).first().boundingBox() : null
        await page.screenshot({
          path: `${FOLDER}/${id}-${theme}.png`,
          clip: { x: corner?.x ?? 0, y: corner?.y ?? 0, ...file.part },
        })
      })
  })
