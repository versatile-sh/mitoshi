import { expect, test, type Page } from '@playwright/test'
import { at, open, placeOf, settle } from './open'
import { REPO, RUN } from './pages'

const JOBS = `/run/${RUN}?tab=jobs`
const SHOP = 'versatile-sh/web-shop'

test.beforeEach(({}, info) => {
  test.skip(info.project.name !== '1280x720', 'one desktop size is enough for a behaviour check')
})

const bar = (page: Page) => page.evaluate(() => location.pathname + location.search + location.hash)

const title = (page: Page) => page.getByRole('heading', { level: 1 })

test.describe('an address from before the paths', () => {
  for (const [before, now, name] of [
    ['/?demo#/repos', '/repos?demo', 'Repositories'],
    ['/?demo&range=7d#/runs?status=failed', '/runs?status=failed&demo&range=7d', 'Runs'],
    [`/?demo#/queue?repo=${SHOP}&label=linux`, `/queue?label=linux&demo&var-repo=${SHOP}`, 'Performance'],
    [`/trends?demo&repo=${SHOP}&workflow=ci`, `/trends?demo&var-repo=${SHOP}&var-workflow=ci`, 'Performance'],
    [`/tests/flaky/${SHOP}?demo`, `/tests/flaky?demo&var-repo=${SHOP}`, 'Tests'],
    [
      `/?demo#/e2e/${REPO}?tab=errors&error=bb8253d5d158fe64`,
      `/tests?tab=errors&open=${REPO}/bb8253d5d158fe64&demo&var-repo=${REPO}`,
      'Tests',
    ],
    [`/?demo#${JOBS}`, `${JOBS}&demo`, 'Playwright and Jest'],
    [`/?demo#/r/${REPO}/workflows`, `/r/${REPO}/workflows?demo`, 'vtc'],
    ['/?demo&q=timeout#/logs', '/logs?q=timeout&demo', 'Logs'],
    ['/?demo#/admin/audit', '/settings/audit?demo', 'Settings'],
    ['/?demo&viewPanel=cost-time#/cost', '/cost?viewPanel=cost-time&demo', 'Performance'],
  ] as const)
    test(`opens its page and is written the way it is now: ${before}`, async ({ page }) => {
      await page.goto(before)
      await expect(title(page)).toContainText(name)
      expect(await bar(page)).toBe(now)
    })

  test('opens its page in a tab that already runs, and Back leads to the page before', async ({ page }) => {
    await open(page, '/repos')
    await page.evaluate((hash) => (location.hash = hash), `#${JOBS}`)
    await expect(page.getByRole('tab', { name: /^Jobs/ })).toHaveAttribute('aria-selected', 'true')
    expect(await bar(page)).toBe(`${JOBS}&demo`)
    await page.goBack()
    await expect(title(page)).toHaveText('Repositories')
    expect(await bar(page)).toBe('/repos?demo')
  })
})

test.describe('the address of a page', () => {
  test('opens the same page after a reload, and Back and Forward go through the pages', async ({ page }) => {
    await open(page, '/runs')
    const row = page.locator('#content a.route-link[href^="/run/"]').first()
    const run = await row.getAttribute('href')
    await row.click()
    await expect.poll(() => placeOf(page)).toBe(run)
    await page.getByRole('tab', { name: /^Jobs/ }).click()
    await expect(page.getByRole('tab', { name: /^Jobs/ })).toHaveAttribute('aria-selected', 'true')
    const name = await title(page).textContent()
    const jobs = await bar(page)
    await page.reload()
    await expect(title(page)).toHaveText(name ?? '')
    await expect(page.getByRole('tab', { name: /^Jobs/ })).toHaveAttribute('aria-selected', 'true')
    expect(await bar(page)).toBe(jobs)
    await page.goBack()
    await page.goBack()
    await expect(title(page)).toHaveText('Runs')
    await page.goForward()
    await expect(title(page)).toHaveText(name ?? '')
  })

  test('keeps the time range, the filters and the sample data on the way to another page', async ({
    page,
  }) => {
    await open(page, '/runs?status=failed', 'range=7d&var-branch=main')
    await page.getByRole('navigation').getByRole('link', { name: 'Repositories' }).first().click()
    await expect(title(page)).toHaveText('Repositories')
    expect(await bar(page)).toBe('/repos?demo&range=7d&var-branch=main')
  })

  test('is the one a new tab opens with, from the middle button of the mouse', async ({ page, context }) => {
    await open(page, '/runs', 'range=7d')
    const row = page.locator('#content a.route-link[href^="/run/"]').first()
    const [tab] = await Promise.all([context.waitForEvent('page'), row.click({ button: 'middle' })])
    await settle(tab)
    expect(await placeOf(tab)).toMatch(/^\/run\//)
    expect(await bar(tab)).toContain('demo&range=7d')
    expect(await placeOf(page)).toBe('/runs')
  })

  test('is in the link that the menu of a run copies', async ({ page, context }) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write'])
    await open(page, '/runs', 'range=7d')
    const row = page.locator('#content a.route-link[href^="/run/"]').first()
    const copy = page.getByRole('menuitem', { name: 'Copy link' })
    await expect(async () => {
      await row.click({ button: 'right' })
      await expect(copy).toBeVisible({ timeout: 1_000 })
    }).toPass()
    await copy.click()
    const link = await page.evaluate(() => navigator.clipboard.readText())
    expect(link).toMatch(/^http:\/\/127\.0\.0\.1:\d+\/run\/[^#]*\?demo&range=7d$/)
    await page.goto(link)
    await expect(page.getByRole('tab', { name: /^Jobs/ })).toBeVisible()
  })

  test('holds the words of the log search, and no other page takes them along', async ({ page }) => {
    await open(page, '/logs')
    const words = page.getByRole('searchbox', { name: 'Log query' })
    await words.fill('timeout')
    await words.press('Enter')
    await expect.poll(() => placeOf(page)).toBe('/logs?q=timeout')
    await page.reload()
    await expect(words).toHaveValue('timeout')
    await page.getByRole('navigation').getByRole('link', { name: 'Runs' }).first().click()
    await expect(title(page)).toHaveText('Runs')
    expect(await bar(page)).toBe('/runs?demo')
  })

  test('that names no page says so, and a file that is not there is no page', async ({ page }) => {
    await open(page, '/nowhere')
    await expect(page.getByText('/nowhere')).toBeVisible()
    expect((await page.request.get('/assets/gone.js')).status()).toBe(404)
  })
})
