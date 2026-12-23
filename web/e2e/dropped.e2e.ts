import { expect, test, type Page } from '@playwright/test'
import { at, open, seed, settle } from './open'

/** Every request that fails the first time it is asked, the way a browser ends all open requests when the network of the machine changes. */
const dropOnce = async (page: Page, what: RegExp): Promise<() => number> => {
  const dropped = new Set<string>()
  await page.route(what, async (route) => {
    const url = route.request().url()
    if (dropped.has(url)) return route.fallback()
    dropped.add(url)
    return route.abort('connectionaborted')
  })
  return () => dropped.size
}

test.beforeEach(async ({ page }, info) => {
  test.skip(info.project.name !== '1280x720', 'the network does not depend on the window')
  await seed(page, 'dark')
})

test('a connection that drops for a moment leaves no panel in error and no page without styles', async ({
  page,
}) => {
  const data = await dropOnce(page, /\/demo\/.*\.json/)
  const styles = await dropOnce(page, /\/assets\/[^/]*\.css$/)
  await page.goto(at('/?tab=dashboard'))
  await expect(page.locator('.board-pane .cell-body').first()).toBeVisible()
  await settle(page)
  expect(data()).toBeGreaterThan(3)
  expect(styles()).toBeGreaterThan(5)
  await expect(page.locator('.error-state')).toHaveCount(0)
  const unstyled = await page.evaluate(
    () =>
      [...document.querySelectorAll<HTMLLinkElement>('link[rel="stylesheet"]')].filter((l) => !l.sheet)
        .length,
  )
  expect(unstyled).toBe(0)
})

test('a part whose code was lost says so, and is there after the page loaded again', async ({ page }) => {
  let off = true
  await page.route(/\/assets\/HelpDrawer[^/]*\.js$/, (route) =>
    off ? route.abort('failed') : route.fallback(),
  )
  await open(page, '/runs')
  const help = page.getByRole('button', { name: 'Help, setup guide and page tour' })
  await help.click()
  await expect(page.getByText('The connection dropped for a moment')).toBeVisible()
  await expect(page.locator('.crash-state')).toHaveCount(0)
  await expect(page.getByRole('heading', { level: 1, name: 'Runs' })).toBeAttached()
  off = false
  await page.getByRole('button', { name: 'Load now' }).click()
  await settle(page)
  await expect(page.getByText('The connection dropped for a moment')).toHaveCount(0)
  await help.click()
  await expect(page.getByRole('dialog', { name: 'Help' })).toBeVisible()
})

test('code lost while it was brought ahead is not worth a word, and comes with the next page', async ({
  page,
}) => {
  let off = true
  await page.route(/\/assets\/HelpDrawer[^/]*\.js$/, (route) =>
    off ? route.abort('failed') : route.fallback(),
  )
  const lost = page.waitForEvent('requestfailed', (r) => /HelpDrawer/.test(r.url()))
  await open(page, '/runs')
  await lost
  await page.evaluate(() => Object.assign(window, { before: true }))
  await expect(page.getByText('The connection dropped for a moment')).toHaveCount(0)
  off = false
  await page.getByRole('link', { name: 'Insights' }).first().click()
  await expect(page.getByRole('heading', { level: 1, name: 'Insights' })).toBeAttached()
  expect(await page.evaluate(() => 'before' in window)).toBe(false)
  await page.getByRole('button', { name: 'Help, setup guide and page tour' }).click()
  await expect(page.getByRole('dialog', { name: 'Help' })).toBeVisible()
})

test('the script of the app that got lost is asked for again, and a page that never gets it says so', async ({
  page,
}) => {
  let off = true
  let pages = 0
  page.on('request', (r) => {
    if (r.isNavigationRequest() && r.frame() === page.mainFrame()) pages += 1
  })
  await page.route(/\/assets\/index-[^/]*\.js$/, (route) =>
    off ? route.abort('connectionaborted') : route.fallback(),
  )
  await page.goto(at('/runs'))
  await expect(page.getByText('The connection dropped before Mitoshi arrived.')).toBeVisible()
  expect(pages).toBe(2)
  off = false
  await page.evaluate(() => sessionStorage.clear())
  off = true
  const once = page.waitForEvent('framenavigated')
  await page.reload()
  await once
  off = false
  await expect(page.getByRole('heading', { level: 1, name: 'Runs' })).toBeAttached()
})
