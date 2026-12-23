import { expect, test, type Page } from '@playwright/test'
import { TOURS } from '../src/features/help/tourSteps'
import { open } from './open'
import { RUN } from './pages'

const places = { home: '/', run: `/run/${RUN}` } as const

/** What each stop of a tour may point at; the forms of one stop share its title. */
const stopsOf = (id: keyof typeof TOURS): string[][] =>
  [...new Set(TOURS[id].map((stop) => stop.title))].map((title) =>
    TOURS[id].filter((stop) => stop.title === title).map((stop) => stop.target),
  )

/** Opens Help where this size has it: the button of the top bar, or the menu of a phone. */
const openHelp = async (page: Page) => {
  const button = page.locator('#help-button')
  if (await button.isVisible()) return button.click()
  await page.getByRole('button', { name: 'Open menu' }).click()
  await page.getByRole('button', { name: /^Demo session/ }).click()
  return page.getByRole('menuitem', { name: 'Documentation' }).click()
}

/** The step on screen and whether its target can be seen: `hidden` when the head of it or most of it is off the screen or under another layer. */
const readStop = (page: Page, targets: string[]): Promise<string[]> =>
  page.evaluate((selectors) => {
    const step = document.querySelector('.tour-pop:not([data-closing]) .tour-step')?.textContent ?? ''
    const ring = document.querySelector('.tour-ring')?.getBoundingClientRect()
    if (!ring) return [step, 'hidden']
    const from = { x: Math.max(ring.left, 0), y: Math.max(ring.top, 0) }
    const to = { x: Math.min(ring.right, innerWidth), y: Math.min(ring.bottom, innerHeight) }
    const isSeen = (x: number, y: number) =>
      selectors.some((selector) => document.elementFromPoint(x, y)?.closest(selector))
    const head = isSeen((from.x + to.x) / 2, ring.top + 10)
    const parts = [0.1, 0.3, 0.5, 0.7, 0.9].filter((part) =>
      isSeen(from.x + (to.x - from.x) * part, from.y + (to.y - from.y) * part),
    )
    return [step, head && parts.length > 1 ? 'in sight' : 'hidden']
  }, targets)

for (const id of ['home', 'run'] as const)
  test(`every stop of the tour of ${id} points at something in sight`, async ({ page }) => {
    const stops = stopsOf(id)
    await open(page, places[id])
    await openHelp(page)
    await page.getByRole('button', { name: 'Page tour', exact: true }).click()
    for (const [at, targets] of stops.entries()) {
      await expect.poll(() => readStop(page, targets)).toEqual([`${at + 1} of ${stops.length}`, 'in sight'])
      await page.locator('[data-tour-next]').click()
    }
    await expect(page.locator('.tour-pop')).toHaveCount(0)
  })
