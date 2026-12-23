import { expect, test, type Locator, type Page } from '@playwright/test'
import { at, goTo } from './open'
import { RUN } from './pages'

const TEST = `/run/${RUN}?tab=tests&test=ea9c3f6d3e0c34f917334f1b7ab7a895`
const INSIGHTS = `/run/${RUN}?tab=insights`
const OTHER_RUN = 'versatile-sh/web-shop/50322593997/1'
const HEIGHT = 620

/** Places that the shorter of the two sizes can scroll to as well. */
const [NEAR, FAR] = [80, 200]

const open = async (page: Page, place: string) => {
  await page.goto(at(place))
  await page.waitForLoadState('networkidle')
}

/** The longest part of the page: the body of a panel in a wide window, the whole page in a narrow one. */
const longest = (page: Page) =>
  page.evaluateHandle(() => {
    const boxes = [...document.querySelectorAll('#content, #content *')].filter((el) =>
      /auto|scroll/.test(getComputedStyle(el).overflowY),
    )
    const rest = (el: Element) => el.scrollHeight - el.clientHeight
    return boxes.toSorted((a, b) => rest(b) - rest(a))[0] ?? document.body
  })

const offset = async (page: Page) => (await longest(page)).evaluate((el) => Math.round(el.scrollTop))

/** Scrolls until the page is at exactly `y`: a page that still loads is too short to get there at first. */
const scrollToExactly = (page: Page, y: number) =>
  expect
    .poll(async () => {
      const box = await longest(page)
      await box.evaluate((el, top) => el.scrollTo({ top, behavior: 'instant' }), y)
      return offset(page)
    })
    .toBe(y)

const topOf = async (control: Locator) => (await control.boundingBox())?.y ?? Number.NaN

/** Scrolls whatever holds `control` until its top edge is just out of sight, and returns where the control is on the screen. */
const bringUp = async (control: Locator) => {
  await control.waitFor()
  const moved = await control.evaluate((el) => {
    let box = el.parentElement
    while (
      box &&
      !(/auto|scroll/.test(getComputedStyle(box).overflowY) && box.scrollHeight > box.clientHeight)
    )
      box = box.parentElement
    if (!box) return 0
    box.scrollBy({
      top: el.getBoundingClientRect().top - box.getBoundingClientRect().top + 8,
      behavior: 'instant',
    })
    return box.scrollTop
  })
  expect(moved).toBeGreaterThan(0)
  return topOf(control)
}

/** How a drawing stands: its zoom and, where it is longer than the screen, how far it is scrolled. */
const standing = async (page: Page, drawing: string) =>
  `${await page.locator(drawing).getAttribute('style')} at ${await offset(page)}`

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
      const before = await bringUp(attempt)
      await attempt.click()
      await expect(attempt).toHaveAttribute('aria-selected', 'true')
      await page.waitForLoadState('networkidle')
      expect(Math.abs((await topOf(attempt)) - before)).toBeLessThanOrEqual(1)
    })
  }

  test('stays when the arrow keys move between attempts', async ({ page }) => {
    await open(page, TEST)
    const third = page.getByRole('tab', { name: /^Attempt 3/ })
    const before = await bringUp(third)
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

  test('starts at the top of another tab and returns to its place on back', async ({ page }) => {
    await open(page, INSIGHTS)
    await scrollToExactly(page, FAR)
    await goTo(page, `/run/${RUN}?tab=artifacts`)
    await expect(page.getByRole('tab', { name: 'Artifacts' })).toHaveAttribute('aria-selected', 'true')
    await expect.poll(() => offset(page)).toBe(0)
    await page.goBack()
    await expect.poll(() => offset(page)).toBe(FAR)
  })

  test('returns to its place when the reader scrolled and left within one frame', async ({ page }) => {
    await open(page, INSIGHTS)
    await scrollToExactly(page, NEAR)
    const box = await longest(page)
    await box.evaluate(
      (el, [top, place]) => {
        el.scrollTo({ top, behavior: 'instant' })
        history.pushState(null, '', place)
        dispatchEvent(new PopStateEvent('popstate'))
      },
      [FAR, at(`/run/${RUN}?tab=artifacts`)] as const,
    )
    await expect(page.getByRole('tab', { name: 'Artifacts' })).toHaveAttribute('aria-selected', 'true')
    await expect.poll(() => offset(page)).toBe(0)
    await page.goBack()
    await expect.poll(() => offset(page)).toBe(FAR)
  })

  for (const [view, drawing, drawn, other] of [
    ['canvas', '[data-world]', '.cv-stage[data-settled] .cv-node', 'graph'],
    ['graph', '[data-names]', '.tl-word', 'canvas'],
  ] as const) {
    test(`returns to the zoom that the reader left the ${view} of a run in`, async ({ page }) => {
      await page.emulateMedia({ reducedMotion: 'reduce' })
      await open(page, `/run/${RUN}?tab=${view}`)
      const picture = page.locator(drawing)
      const stands = () => standing(page, drawing)
      await page.locator(drawn).first().waitFor()
      const whole = await stands()
      for (const _ of [1, 2, 3]) await page.getByRole('button', { name: 'Zoom in' }).click()
      await expect.poll(stands).not.toBe(whole)
      const left = await stands()
      await goTo(page, `/run/${RUN}?tab=artifacts`)
      await expect(picture).toHaveCount(0)
      await page.goBack()
      await expect.poll(stands).toBe(left)
    })

    test(`keeps the zoom of the ${view} while the reader looks at the ${other}, until another page is open`, async ({
      page,
    }) => {
      await page.emulateMedia({ reducedMotion: 'reduce' })
      await open(page, `/run/${RUN}?tab=${view}`)
      const picture = page.locator(drawing)
      const stands = () => standing(page, drawing)
      await page.locator(drawn).first().waitFor()
      const whole = await stands()
      for (const _ of [1, 2, 3]) await page.getByRole('button', { name: 'Zoom in' }).click()
      await expect.poll(stands).not.toBe(whole)
      const left = await stands()
      await goTo(page, `/run/${RUN}?tab=${other}`)
      await expect(picture).toHaveCount(0)
      await goTo(page, `/run/${RUN}?tab=${view}`)
      await expect.poll(stands).toBe(left)
      await goTo(page, '/runs')
      await expect(picture).toHaveCount(0)
      await goTo(page, `/run/${RUN}?tab=${view}`)
      await expect.poll(stands).toBe(whole)
    })

    test(`shows the ${view} of another run from its own start`, async ({ page }) => {
      await page.emulateMedia({ reducedMotion: 'reduce' })
      await open(page, `/run/${OTHER_RUN}?tab=${view}`)
      const picture = page.locator(drawing)
      const stands = () => standing(page, drawing)
      await page.locator(drawn).first().waitFor()
      const start = await stands()
      await goTo(page, `/run/${RUN}?tab=${view}`)
      await expect.poll(stands).not.toBe(start)
      for (const _ of [1, 2, 3]) await page.getByRole('button', { name: 'Zoom in' }).click()
      await goTo(page, `/run/${OTHER_RUN}?tab=${view}`)
      await expect.poll(stands).toBe(start)
    })
  }
})
