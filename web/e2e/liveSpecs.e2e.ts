import { expect, test, type Page } from '@playwright/test'
import { at } from './open'
import { crowdOf, RUN } from './pages'

const TESTS = `/run/${RUN}?tab=tests&view=specs`
const LIST = '#live-specs > .cell-body'
const ROW = 36

const open = async (page: Page, query = 'demo=live') => {
  await page.goto(at(TESTS, query))
  await expect(page.locator(`${LIST} tbody`).first()).toBeVisible()
  await page.waitForLoadState('networkidle')
}

/** Scrolls the list to `offset`, puts `arrivals` new specs above it and returns how far the first row in view moved. */
const moved = (page: Page, offset: number, arrivals: number) =>
  page.evaluate(
    async ([selector, top, count]) => {
      const list = document.querySelector(selector)
      const first = list?.querySelector('tbody')
      if (!list || !first) return Number.NaN
      const frame = () => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)))
      list.scrollTo({ top, behavior: 'instant' })
      await frame()
      const under = list.querySelector('th')?.getBoundingClientRect().bottom ?? 0
      const row = [...list.querySelectorAll('tbody > tr')].find(
        (r) => r.getBoundingClientRect().bottom > under + 1,
      )
      if (!row || list.scrollTop !== top) return Number.NaN
      const before = row.getBoundingClientRect().top
      for (let i = 0; i < count; i++) first.before(first.cloneNode(true))
      await frame()
      return Math.abs(row.getBoundingClientRect().top - before)
    },
    [LIST, offset, arrivals] as const,
  )

test.describe('the specs of a run that goes', () => {
  test.beforeEach(({}, info) => {
    test.skip(
      !['1280x720', '390x844'].includes(info.project.name),
      'one desktop and one phone size are enough for a behaviour check',
    )
  })

  test('stay where they are in view when others end', async ({ page }) => {
    await crowdOf(2, 60, 2)(page)
    await open(page)
    for (const offset of [1, 20, ROW, 60, 100, 160, 700])
      for (const arrivals of [1, 5])
        expect(await moved(page, offset, arrivals), `${arrivals} at ${offset}`).toBeLessThanOrEqual(1)
  })

  test('leave the page light however many end', async ({ page }) => {
    await crowdOf(230, 100, 230)(page)
    await open(page)
    const more = page.locator('#live-specs').getByRole('button', { name: /^Show \d+ more/ })
    await expect(more).toHaveText('Show 100 more of 25200 rows')
    for (const rows of [200, 300, 400, 500]) {
      await more.click()
      await expect(page.locator(`${LIST} tbody > tr`)).toHaveCount(rows)
    }
    await expect(more).toHaveCount(0)
    await expect(page.locator('#live-specs')).toContainText('more specs that ended earlier')
    await expect(page.locator('.live-machine')).toHaveCount(200)
    await expect(page.locator('#live-machines')).toContainText('30 more machines are not listed')
    expect(await page.evaluate(() => document.querySelectorAll('*').length)).toBeLessThan(20_000)
  })

  test('follow the tabs without a gap when the page asks for a refresh', async ({ page }) => {
    await open(page, 'demo=live&sync=on-demand')
    await expect(page.getByText('Running, refresh to update.')).toBeVisible()
    const gap = await page.evaluate(() => {
      const of = (selector: string) => document.querySelector(selector)?.getBoundingClientRect()
      return (of('.run-panel')?.top ?? Number.NaN) - (of('.run-page [role=tab]')?.bottom ?? Number.NaN)
    })
    expect(gap).toBeLessThan(ROW)
  })
})
