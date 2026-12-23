import { expect, test, type Page, type TestInfo } from '@playwright/test'
import { open } from './open'
import { choose, REPO } from './pages'

const isPhone = (info: TestInfo): boolean => info.project.name === '390x844'

/** The name of the run whose pipeline is on screen: the title of its panel, on a phone the link beside the way back. */
const shown = (page: Page, info: TestInfo, name: string) =>
  page.locator(isPhone(info) ? '.runs-back a' : '.cell-title').getByText(name, { exact: true })

test.describe('the CI of a pull request', () => {
  test.beforeEach(({}, info) => {
    test.skip(
      !['1280x720', '390x844'].includes(info.project.name),
      'one wide and one narrow screen are enough',
    )
  })

  test('opens from its overview, run by run, down to a job beside the pipeline', async ({ page }, info) => {
    await open(page, `/pr/${REPO}/712`)
    await page.locator('#pr-checks .fold-name').getByText('lint', { exact: true }).click()
    await expect(page.getByRole('tab', { name: /^Pipeline/ })).toHaveAttribute('aria-selected', 'true')
    await expect(shown(page, info, 'lint #1290')).toBeVisible()

    if (isPhone(info)) {
      await page.getByRole('link', { name: 'All runs' }).click()
      await page.locator('.fold-name').first().click()
    } else {
      await expect(page.locator('.fold-row.is-picked')).toContainText('lint')
      await page.locator('.fold-row-name').getByText('ci', { exact: true }).first().click()
    }
    await expect(shown(page, info, 'ci #1117')).toBeVisible()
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
    await choose('Pipeline: view', 'Timeline')(page)
    await expect(page).toHaveURL(/tab=timeline&run=50322554217(&demo|$)/)
    await expect(page.locator('#timeline')).toBeVisible()
  })

  test('leads to the last run when nothing ran on the latest commit', async ({ page }, info) => {
    await open(page, `/pr/${REPO}/701`)
    const checks = page.locator('#pr-state-checks')
    await expect(checks).toContainText('No CI run')
    await expect(checks).toContainText('on the latest commit · 1 other check passed')
    await expect(checks.locator('.rollup')).toHaveCount(0)
    await expect(page.getByText(/^The branch conflicts with main, and GitHub starts no/)).toBeVisible()
    await page.getByRole('link', { name: 'ci #1108', exact: true }).click()
    await expect(shown(page, info, 'ci #1108')).toBeVisible()
    await expect(
      page.locator('#run-canvas [data-job]').filter({ hasText: 'test-plan' }).first(),
    ).toBeVisible()

    await page.goBack()
    await expect(page.getByRole('link', { name: 'ci #1108', exact: true })).toBeVisible()
  })

  test('starts its name in the top bar with its number', async ({ page }) => {
    await open(page, `/pr/${REPO}/701`)
    await expect(page.locator('.crumb[aria-current]')).toContainText(/^#701/)
  })

  test('opens the commit of a run from its row and keeps the choice of the reader', async ({
    page,
  }, info) => {
    await open(page, `/pr/${REPO}/701?tab=pipeline`)
    const older = page.getByRole('button', { name: /379e30d/ })
    await expect(older).toHaveAttribute('aria-expanded', 'false')
    await older.click()
    await expect(older).toHaveAttribute('aria-expanded', 'true')
    await page.locator('.fold-row').filter({ hasText: '#1104' }).getByRole('link').click()
    await expect(shown(page, info, 'ci #1104')).toBeVisible()
    if (!isPhone(info)) await expect(older).toHaveAttribute('aria-expanded', 'true')
  })
})
