import { expect, test } from '@playwright/test'
import { open } from './open'
import { REPO } from './pages'

test.describe('the CI of a pull request', () => {
  test.beforeEach(({}, info) => {
    test.skip(
      !['1280x720', '390x844'].includes(info.project.name),
      'one wide and one narrow screen are enough',
    )
  })

  test('opens from its overview, run by run, down to a job', async ({ page }) => {
    await open(page, `#/pr/${REPO}/712`)
    await page.getByRole('link', { name: 'Open pipeline of lint' }).click()
    await expect(page.getByRole('tab', { name: /^Pipeline/ })).toHaveAttribute('aria-selected', 'true')
    await expect(page.locator('.pr-run[aria-current="true"]')).toContainText('lint')

    await page.locator('.pr-run').filter({ hasText: 'ci' }).first().click()
    await expect(page.locator('.pr-run[aria-current="true"]')).toContainText('ci')
    await expect(page).toHaveURL(/tab=pipeline&run=50322554217$/)

    await page.locator('#timeline [data-tl-key]').filter({ hasText: 'e2e-browsers' }).first().click()
    await expect(page).toHaveURL(/#\/run\/.*tab=jobs&job=\d+/)
  })

  test('leads to the last run when nothing ran on the latest commit', async ({ page }) => {
    await open(page, `#/pr/${REPO}/701`)
    await expect(page.locator('.pr-cond-text').first()).toHaveText(
      'No CI run on this commit · 1 other check passed',
    )
    await expect(page.locator('.pr-sub-rollup')).toHaveText('no CI run')
    await expect(page.locator('.pr-sub-bar, .pr-cond-bar')).toHaveCount(0)
    await expect(page.getByText(/^The branch conflicts with main, and GitHub starts no/)).toBeVisible()
    await page.getByRole('link', { name: 'Open last pipeline' }).click()
    await expect(page.locator('.pr-run[aria-current="true"]')).toContainText('#1811')
    await expect(page.locator('#timeline .tl-text').filter({ hasText: 'test-plan' })).toBeVisible()

    await page.goBack()
    await expect(page.getByRole('link', { name: 'Open last pipeline' })).toBeVisible()
  })

  test('has its number whole in the top bar', async ({ page }) => {
    await open(page, `#/pr/${REPO}/701`)
    const name = page.locator('.crumb[aria-current] .crumb-text')
    await expect(name).toHaveText('#701')
    expect(await name.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0)
  })

  test('opens the commit of a run from its row and keeps the choice of the reader', async ({ page }) => {
    await open(page, `#/pr/${REPO}/701?tab=pipeline`)
    const older = page.getByRole('button', { name: /a15c02e/ })
    await expect(older).toHaveAttribute('aria-expanded', 'false')
    await older.click()
    await page.locator('.pr-run').filter({ hasText: '#1802' }).click()
    await expect(page.locator('.pr-run[aria-current="true"]')).toContainText('#1802')
    await expect(older).toHaveAttribute('aria-expanded', 'true')
  })
})
