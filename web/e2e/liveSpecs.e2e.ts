import { expect, test, type Page, type TestInfo } from '@playwright/test'
import { at } from './open'
import { crowdOf, RUN } from './pages'

const TESTS = `/run/${RUN}?tab=tests&view=specs`
const LIST = '#live-specs > .cell-body'
const ROW = 36

const isPhone = (info: TestInfo): boolean => info.project.name === '390x844'

const open = async (page: Page, query = 'demo=live') => {
  await page.goto(at(TESTS, query))
  await expect(page.locator(`${LIST} tbody`).first()).toBeVisible()
  await page.waitForLoadState('networkidle')
}

/** Scrolls to `offset` of the list, in the list itself or on a phone in the page, puts `arrivals` new specs above it and returns how far the first row in view moved. */
const moved = (page: Page, info: TestInfo, offset: number, arrivals: number) =>
  page.evaluate(
    async ([selector, scroller, by, count]) => {
      const list = document.querySelector(`${selector} table`)
      const pane = document.querySelector(scroller)
      const first = list?.querySelector('tbody')
      if (!list || !pane || !first) return Number.NaN
      const frame = () => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)))
      const start = list.getBoundingClientRect().top - pane.getBoundingClientRect().top + pane.scrollTop
      const top = Math.round(start) + by
      pane.scrollTo({ top, behavior: 'instant' })
      await frame()
      const under = list.querySelector('th')?.getBoundingClientRect().bottom ?? 0
      const row = [...list.querySelectorAll('tbody > tr')].find(
        (r) => r.getBoundingClientRect().bottom > under + 1,
      )
      if (!row || pane.scrollTop !== top) return Number.NaN
      const before = row.getBoundingClientRect().top
      for (let i = 0; i < count; i++) first.before(first.cloneNode(true))
      await frame()
      return Math.abs(row.getBoundingClientRect().top - before)
    },
    [LIST, isPhone(info) ? '.shell-content' : LIST, offset, arrivals] as const,
  )

test.describe('the specs of a run that goes', () => {
  test.beforeEach(({}, info) => {
    test.skip(
      !['1280x720', '390x844'].includes(info.project.name),
      'one desktop and one phone size are enough for a behaviour check',
    )
  })

  test('stay where they are in view when others end', async ({ page }, info) => {
    await crowdOf(2, 60, 2)(page)
    await open(page)
    for (const offset of [1, 20, ROW, 60, 100, 160, 700])
      for (const arrivals of [1, 5])
        expect(await moved(page, info, offset, arrivals), `${arrivals} at ${offset}`).toBeLessThanOrEqual(1)
  })

  test('leave the page light however many end', async ({ page }, info) => {
    await crowdOf(230, 100, 230)(page)
    await open(page)
    const more = page.locator('#live-specs').getByRole('button', { name: /^Show \d+ more/ })
    await expect(more).toHaveText(`Show 100 more of ${isPhone(info) ? '25,280' : '25,200'} rows`)
    for (const rows of isPhone(info) ? [120, 220, 320, 420, 500] : [200, 300, 400, 500]) {
      await more.click()
      await expect(page.locator(`${LIST} tbody > tr`)).toHaveCount(rows)
    }
    await expect(more).toHaveCount(0)
    await expect(page.locator('#live-specs')).toContainText('more specs that ended earlier')
    await expect(page.locator('.live-machine')).toHaveCount(200)
    await expect(page.locator('#live-machines')).toContainText('30 more machines are not listed')
    expect(await page.evaluate(() => document.querySelectorAll('*').length)).toBeLessThan(20_000)
  })

  test('follow the tabs without a gap on a server that waits to be asked for a refresh', async ({ page }) => {
    await open(page, 'demo=live&sync=on-demand')
    await expect(page.getByRole('button', { name: 'Refresh from GitHub' })).toBeVisible()
    const gap = await page.evaluate(() => {
      const of = (selector: string) => document.querySelector(selector)?.getBoundingClientRect()
      return (of('.run-panel')?.top ?? Number.NaN) - (of('.run-page [role=tab]')?.bottom ?? Number.NaN)
    })
    expect(gap).toBeLessThan(ROW)
  })
})
