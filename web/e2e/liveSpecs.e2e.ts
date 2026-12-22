import { expect, test, type Page } from '@playwright/test'
import { RUN } from './pages'

const TESTS = `#/run/${RUN}?tab=tests&view=specs`
const LIST = '#live-specs > .cell-body'
const ROW = 36

const open = async (page: Page, query = '') => {
  await page.goto(`/?demo&run=live${query}${TESTS}`)
  await expect(page.locator(`${LIST} tbody`).first()).toBeVisible()
  await page.waitForLoadState('networkidle')
}

test.describe('the specs of a run that goes', () => {
  test.beforeEach(({}, info) => {
    test.skip(
      !['1280x720', '390x844'].includes(info.project.name),
      'one desktop and one phone size are enough for a behaviour check',
    )
  })

  test('follow the tabs without a gap when the page asks for a refresh', async ({ page }) => {
    await open(page, '&sync=on-demand')
    await expect(page.getByText('Running, refresh to update.')).toBeVisible()
    const gap = await page.evaluate(() => {
      const of = (selector: string) => document.querySelector(selector)?.getBoundingClientRect()
      return (of('.run-panel')?.top ?? Number.NaN) - (of('.run-page [role=tab]')?.bottom ?? Number.NaN)
    })
    expect(gap).toBeLessThan(ROW)
  })
})
