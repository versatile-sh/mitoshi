import { expect, test, type Page, type TestInfo } from '@playwright/test'
import { open } from './open'
import { REPO } from './pages'

const isPhone = (info: TestInfo): boolean => info.project.name === '390x844'

/** The name of the run whose pipeline is on screen: the title of its panel, on a phone the link beside the way back. */
const shown = (page: Page, name: string) =>
  page.locator('.cell-title, .runs-back a').getByText(name, { exact: true })

test.describe('the CI of a pull request', () => {
  test.beforeEach(({}, info) => {
    test.skip(
      !['1280x720', '390x844'].includes(info.project.name),
      'one wide and one narrow screen are enough',
    )
  })

  test('opens from its overview, run by run, down to a job beside the pipeline', async ({ page }, info) => {
    await open(page, `/pr/${REPO}/712`)
    await page.getByRole('link', { name: 'Open pipeline of lint' }).click()
    await expect(page.getByRole('tab', { name: /^Pipeline/ })).toHaveAttribute('aria-selected', 'true')
    await expect(shown(page, 'lint #1290')).toBeVisible()

    if (isPhone(info)) {
      await page.getByRole('link', { name: 'All runs' }).click()
      await page.locator('.commit-name').first().click()
    } else {
      await expect(page.locator('.commit-run.is-picked')).toContainText('lint')
      await page.locator('.commit-run-name').getByText('ci', { exact: true }).click()
    }
    await expect(shown(page, 'ci #1117')).toBeVisible()
    await expect(page).toHaveURL(/tab=pipeline&run=50322554217(&demo|$)/)

    await page.locator('#run-canvas [data-job]').filter({ hasText: 'e2e-browsers' }).first().click()
    await expect(page).toHaveURL(/\/pr\/.*tab=pipeline&run=50322554217&job=\d+/)
    await expect(page.getByRole('heading', { name: 'e2e-browsers' })).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page).not.toHaveURL(/job=/)
  })

  test('shows the same run on the canvas and on the time axis', async ({ page }) => {
    await open(page, `/pr/${REPO}/712?tab=pipeline&run=50322554217`)
    await expect(page.locator('#run-canvas')).toBeVisible()
    await page.getByRole('radio', { name: 'Timeline' }).click()
    await expect(page).toHaveURL(/tab=timeline&run=50322554217(&demo|$)/)
    await expect(page.locator('#timeline')).toBeVisible()
  })

  test('leads to the last run when nothing ran on the latest commit', async ({ page }) => {
    await open(page, `/pr/${REPO}/701`)
    await expect(page.locator('.pr-cond-text').first()).toHaveText(
      'No CI run on this commit · 1 other check passed',
    )
    await expect(page.locator('.pr-sub-rollup')).toHaveText('no CI run')
    await expect(page.locator('.pr-sub-bar, .pr-cond-bar')).toHaveCount(0)
    await expect(page.getByText(/^The branch conflicts with main, and GitHub starts no/)).toBeVisible()
    await page.getByRole('link', { name: 'Open last pipeline' }).click()
    await expect(shown(page, 'ci #1811')).toBeVisible()
    await expect(
      page.locator('#run-canvas [data-job]').filter({ hasText: 'test-plan' }).first(),
    ).toBeVisible()

    await page.goBack()
    await expect(page.getByRole('link', { name: 'Open last pipeline' })).toBeVisible()
  })

  test('starts its name in the top bar with its number', async ({ page }) => {
    await open(page, `/pr/${REPO}/701`)
    await expect(page.locator('.crumb[aria-current]')).toContainText(/^#701/)
  })

  test('opens the commit of a run from its row and keeps the choice of the reader', async ({
    page,
  }, info) => {
    await open(page, `/pr/${REPO}/701?tab=pipeline`)
    const older = page.getByRole('button', { name: /a15c02e/ })
    await expect(older).toHaveAttribute('aria-expanded', 'false')
    await older.click()
    await expect(older).toHaveAttribute('aria-expanded', 'true')
    await page.locator('.commit-run').filter({ hasText: '#1802' }).getByRole('link').click()
    await expect(shown(page, 'ci #1802')).toBeVisible()
    if (!isPhone(info)) await expect(older).toHaveAttribute('aria-expanded', 'true')
  })
})
