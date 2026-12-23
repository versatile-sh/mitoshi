import { expect, test, type Locator, type Page } from '@playwright/test'
import { at } from './open'
import { RUN } from './pages'

const TEST = `/run/${RUN}?tab=tests&test=ea9c3f6d3e0c34f917334f1b7ab7a895`
const INSIGHTS = `/run/${RUN}?tab=insights`
const HEIGHT = 620
const TWO_PANES = 'a wide window scrolls the list and the open insight, never the page'

const open = async (page: Page, place: string) => {
  await page.goto(at(place))
  await page.waitForLoadState('networkidle')
}

const offset = (page: Page) => page.evaluate(() => document.getElementById('content')?.scrollTop ?? 0)

const scrollTo = async (page: Page, y: number) => {
  await page.evaluate((top) => document.getElementById('content')?.scrollTo({ top, behavior: 'instant' }), y)
  await expect.poll(() => offset(page)).toBeGreaterThan(0)
}

/** Scrolls until the page is at exactly `y`: a page that still loads is too short to get there at first. */
const scrollToExactly = (page: Page, y: number) =>
  expect
    .poll(() =>
      page.evaluate((top) => {
        const content = document.getElementById('content')
        content?.scrollTo({ top, behavior: 'instant' })
        return content?.scrollTop
      }, y),
    )
    .toBe(y)

const topOf = async (control: Locator) => (await control.boundingBox())?.y ?? Number.NaN

/** Scrolls until `control` is near the top of the page and returns where it is on the screen. */
const bringUp = async (page: Page, control: Locator) => {
  await scrollTo(page, (await offset(page)) + (await topOf(control)) - 120)
  return topOf(control)
}

test.describe('the scroll of the page', () => {
  test.beforeEach(async ({ page }, info) => {
    test.skip(
      !['1280x720', '390x844'].includes(info.project.name),
      'one desktop and one phone size are enough for a behaviour check',
    )
    const width = page.viewportSize()?.width ?? 1280
    await page.setViewportSize({ width, height: HEIGHT })
  })

  for (const name of [/^Attempt 1/, /^Attempt 2/]) {
    test(`stays when the pointer picks ${name.source.slice(1)}`, async ({ page }) => {
      await open(page, TEST)
      const attempt = page.getByRole('tab', { name })
      const before = await bringUp(page, attempt)
      await attempt.click()
      await expect(attempt).toHaveAttribute('aria-selected', 'true')
      await page.waitForLoadState('networkidle')
      expect(Math.abs((await topOf(attempt)) - before)).toBeLessThanOrEqual(1)
    })
  }

  test('stays when the arrow keys move between attempts', async ({ page }) => {
    await open(page, TEST)
    const third = page.getByRole('tab', { name: /^Attempt 3/ })
    const before = await bringUp(page, third)
    await third.focus()
    for (const [key, name] of [
      ['ArrowLeft', /^Attempt 2/],
      ['ArrowLeft', /^Attempt 1/],
      ['End', /^Attempt 3/],
    ] as const) {
      await page.keyboard.press(key)
      const attempt = page.getByRole('tab', { name })
      await expect(attempt).toBeFocused()
      await expect(attempt).toHaveAttribute('aria-selected', 'true')
      expect(Math.abs((await topOf(attempt)) - before)).toBeLessThanOrEqual(1)
    }
  })

  test('starts at the top of another tab and returns to its place on back', async ({ page }, info) => {
    test.skip(info.project.name !== '390x844', TWO_PANES)
    await open(page, INSIGHTS)
    await scrollToExactly(page, 300)
    await page.getByRole('tab', { name: 'Artifacts' }).dispatchEvent('click')
    await expect.poll(() => offset(page)).toBe(0)
    await page.goBack()
    await expect.poll(() => offset(page)).toBe(300)
  })

  test('returns to its place when the reader scrolled and left within one frame', async ({ page }, info) => {
    test.skip(info.project.name !== '390x844', TWO_PANES)
    await open(page, INSIGHTS)
    await scrollToExactly(page, 100)
    const artifacts = page.getByRole('tab', { name: 'Artifacts' })
    await artifacts.evaluate((tab: HTMLElement) => {
      document.getElementById('content')?.scrollTo({ top: 300, behavior: 'instant' })
      tab.click()
    })
    await expect(artifacts).toHaveAttribute('aria-selected', 'true')
    await expect.poll(() => offset(page)).toBe(0)
    await page.goBack()
    await expect.poll(() => offset(page)).toBe(300)
  })
})
