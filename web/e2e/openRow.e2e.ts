import { expect, test, type Page } from '@playwright/test'
import { demoAnswer } from './demoAnswer'
import { at, goTo } from './open'

const MANY = 1_000
const FAR = 700

type Line = Record<string, unknown>

const list = (page: Page) => page.getByRole('list', { name: /^Log lines/ })

const row = (page: Page, n: number) =>
  list(page)
    .getByRole('listitem')
    .filter({ hasText: `line number ${n}.` })

/** How far the panel of the lines is scrolled, or the page where it scrolls as a whole. */
const offset = (page: Page) =>
  list(page).evaluate((el) => {
    let box: Element | null = el
    while (
      box &&
      !(/auto|scroll/.test(getComputedStyle(box).overflowY) && box.scrollHeight > box.clientHeight)
    )
      box = box.parentElement
    return box?.scrollTop ?? 0
  })

const wheelTo = async (page: Page, n: number) => {
  await page.keyboard.press('Control+f')
  await expect(row(page, MANY - 1)).toBeAttached()
  await row(page, n).evaluate((el) => el.scrollIntoView({ block: 'center' }))
  await expect(row(page, n)).toBeInViewport()
}

test.describe('the open row of a long list', () => {
  test.beforeEach(async ({ page }, info) => {
    test.skip(info.project.name !== '1280x720', 'one size with room for a list and what is open beside it')
    await demoAnswer<Line[]>(page, 'logs.json*', (lines) =>
      Array.from({ length: MANY }, (_, i) => ({
        ...lines[0],
        n: i + 1,
        level: 'error',
        text: `line number ${i}.`,
        t: new Date(Date.UTC(2026, 10, 20) - i * 1000).toISOString(),
      })),
    )
    await page.goto(at('/logs'))
    await list(page).waitFor()
  })

  test('stays where it was pressed, and a link to it shows it at once', async ({ page }) => {
    await wheelTo(page, FAR)
    const before = await offset(page)
    await row(page, FAR).getByRole('button').click()
    await expect(row(page, FAR)).toHaveClass(/is-open/)
    expect(await offset(page)).toBe(before)

    await page.goto(page.url())
    await expect(row(page, FAR)).toHaveClass(/is-open/)
    await expect(row(page, FAR)).toBeInViewport()
  })

  test('does not take the list away from where the reader left it, on the way back', async ({ page }) => {
    await wheelTo(page, FAR)
    await row(page, FAR).getByRole('button').click()
    await expect(row(page, FAR)).toHaveClass(/is-open/)
    await row(page, 100).evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await expect(row(page, 100)).toBeInViewport()

    await goTo(page, '/runs')
    await expect(list(page)).toHaveCount(0)
    await page.goBack()
    await expect(row(page, 100)).toBeInViewport()
    await expect(row(page, FAR)).not.toBeInViewport()
  })
})
