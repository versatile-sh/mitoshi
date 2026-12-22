import { expect, test, type Page } from '@playwright/test'
import { comparePages } from './comparePages'
import { REPO, RUN } from './pages'

const TESTS = `#/run/${RUN}?tab=tests`
const PULL = `#/pr/${REPO}/712`

const open = async (page: Page, hash: string, query = '') => {
  await page.goto(`/?demo&${query}${hash}`)
  await page.waitForLoadState('networkidle')
}

const hashOf = (page: Page) => page.evaluate(() => decodeURIComponent(location.hash))

const topOf = (page: Page, selector: string) =>
  page
    .locator(selector)
    .first()
    .evaluate((e) => Math.round(e.getBoundingClientRect().top))

test.describe('the comparison of browser tests', () => {
  test.beforeEach(({}, info) => {
    test.skip(info.project.name !== '1280x720', 'one desktop size is enough for a behaviour check')
  })

  test('open a new failure from the pull request, and go back to the comparison of its run', async ({
    page,
  }) => {
    await open(page, PULL)
    const rows = page.locator('#pr-tests li')
    await expect(rows.first()).toContainText('matches the reference image')
    await rows.first().click({ position: { x: 20, y: 20 } })
    await expect(page.getByRole('heading', { name: 'matches the reference image' })).toBeVisible()
    expect(await hashOf(page)).toContain('view=compare')
    await page.getByRole('link', { name: 'All tests' }).click()
    await expect(page.getByRole('button', { name: /^New failures/ })).toBeVisible()
  })

  test('show the rest of a long list where it is, and fold it again', async ({ page }) => {
    await comparePages(TESTS, PULL)
      .find((c) => c.id === 'pr-tests-long')
      ?.mock?.(page)
    await open(page, PULL)
    const rows = page.locator('#pr-tests li')
    await expect(rows).toHaveCount(6)
    const more = page.getByRole('button', { name: 'Show 44 more tests' })
    await more.scrollIntoViewIfNeeded()
    const before = await topOf(page, '#pr-tests li')
    await more.click()
    await expect(rows).toHaveCount(50)
    expect(await topOf(page, '#pr-tests li')).toBe(before)
    const fewer = page.getByRole('button', { name: 'Show fewer tests' })
    await expect(fewer).toHaveAttribute('aria-expanded', 'true')
    await fewer.press('Enter')
    await expect(rows).toHaveCount(6)
  })

  test('fold a list of the comparison with the keyboard and keep it folded while the page is read', async ({
    page,
  }) => {
    await open(page, `${TESTS}&view=compare`)
    const list = page.getByRole('button', { name: /^New failures/ })
    const row = page.getByRole('link', { name: /matches the reference image/ })
    await expect(row).toBeVisible()
    await list.focus()
    await page.keyboard.press('Enter')
    await expect(list).toHaveAttribute('aria-expanded', 'false')
    await expect(row).toHaveCount(0)
    await expect(list).toBeFocused()
    await page.keyboard.press('Space')
    await expect(row).toBeVisible()
  })

  test('keep the page small when every list is long and as much as possible is open', async ({ page }) => {
    await comparePages(TESTS, PULL)
      .find((c) => c.id === 'run-tests-compare-full')
      ?.mock?.(page)
    await open(page, `${TESTS}&view=compare`)
    const rows = page.locator('#e2e-view tbody[id] tr:not(.e2e-vs-cut)')
    await expect(rows).toHaveCount(25)
    const elements = await page.evaluate(async () => {
      const next = () =>
        document.querySelector<HTMLElement>('.e2e-vs-cut button') ??
        document.querySelector<HTMLElement>('.e2e-vs-fold[aria-expanded="false"]')
      for (let button = next(); button; button = next()) {
        button.click()
        await new Promise(requestAnimationFrame)
      }
      return document.querySelectorAll('*').length
    })
    expect(elements).toBeLessThan(20_000)
    await expect(rows).toHaveCount(500)
    await expect(page.getByText('Fold another list to see 75 more.')).toHaveCount(8)
  })

  test('open a test that only the base has in the run of the base', async ({ page }) => {
    await open(page, `${TESTS}&view=compare`, 'e2e=junit')
    const removed = page.locator('tbody[id]', { has: page.getByRole('img', { name: 'Not in this run' }) })
    await expect(removed.getByRole('link')).toHaveCount(2)
    for (const link of await removed.getByRole('link').all())
      await expect(link).toHaveAttribute('href', /\/run\/versatile-sh\/vtc\/50322552217\/1\?.*&test=/)
  })
})
