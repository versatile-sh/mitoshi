import { expect, test, type Page } from '@playwright/test'
import { demoAnswer } from './demoAnswer'
import { at } from './open'

const MANY = 1_000
const NEVER_MORE_AT_FIRST = 100

type Line = Record<string, unknown>

const rows = (page: Page) => page.getByRole('list', { name: /^Log lines/ }).getByRole('listitem')

const drawn = (page: Page) => rows(page).count()

/** Scrolls to the end whatever scrolls the lines: their panel in a wide window, the page in a narrow one. */
const toTheEnd = (page: Page) =>
  rows(page)
    .first()
    .evaluate((row) => {
      for (let box = row.parentElement; box; box = box.parentElement)
        if (/auto|scroll/.test(getComputedStyle(box).overflowY) && box.scrollHeight > box.clientHeight)
          box.scrollTo({ top: box.scrollHeight, behavior: 'instant' })
    })

test.describe('a list of a thousand rows', () => {
  test.beforeEach(async ({ page }, info) => {
    test.skip(
      !['1280x720', '390x844'].includes(info.project.name),
      'one desktop and one phone size are enough for a behaviour check',
    )
    await demoAnswer<Line[]>(page, 'logs.json*', (lines) =>
      Array.from({ length: MANY }, (_, i) => ({
        ...lines[0],
        n: i + 1,
        level: 'error',
        text: `line number ${i}`,
      })),
    )
    await page.goto(at('/logs'))
    await rows(page).first().waitFor()
    await page.waitForLoadState('networkidle')
  })

  test('draws no more than a window shows until somebody asks for more', async ({ page }) => {
    await page.waitForTimeout(500)
    expect(await drawn(page)).toBeLessThan(NEVER_MORE_AT_FIRST)
  })

  test('is there down to its last row for a reader who scrolls', async ({ page }) => {
    await toTheEnd(page)
    await expect.poll(() => drawn(page)).toBe(MANY)
    await toTheEnd(page)
    await expect(rows(page).last()).toBeInViewport()
  })

  test('is there whole for the search of the browser', async ({ page }) => {
    await page.keyboard.press('Control+f')
    await expect.poll(() => drawn(page)).toBe(MANY)
  })
})
