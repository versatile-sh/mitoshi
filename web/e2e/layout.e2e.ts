import { expect, test, type Page } from '@playwright/test'
import { layoutChecks, type LayoutResult } from './layoutChecks'
import { bottomGapWaivers, pages, states } from './pages'

const themes = ['light', 'dark'] as const
type Theme = (typeof themes)[number]

const WIDE = 1280
const MID = 768

const attachResult = async (id: string, theme: Theme, result: LayoutResult, consoleErrors: string[]) => {
  await test.info().attach('layout', {
    body: JSON.stringify({ id, theme, project: test.info().project.name, ...result, consoleErrors }),
    contentType: 'application/json',
  })
}

const track = (page: Page): string[] => {
  const errors: string[] = []
  page.on('console', (m) => {
    if (m.type() === 'error') errors.push(`console: ${m.text()}`)
  })
  page.on('pageerror', (e) => errors.push(`pageerror: ${e.message}`))
  page.on('requestfailed', (r) => errors.push(`requestfailed: ${r.url()}`))
  page.on('response', (r) => {
    if (r.status() >= 400) errors.push(`http ${r.status()}: ${r.url()}`)
  })
  return errors
}

const AVATAR =
  '<svg xmlns="http://www.w3.org/2000/svg" width="40" height="40"><rect width="40" height="40" fill="gray"/></svg>'

/** The demo asks GitHub for avatars; answering here keeps the network of the machine out of the results. */
const answerAvatars = (page: Page) =>
  page.route(
    (url) => url.hostname === 'github.com' || url.hostname === 'avatars.githubusercontent.com',
    (route) => route.fulfill({ contentType: 'image/svg+xml', body: AVATAR }),
  )

const seed = async (page: Page, theme: Theme, extra: Record<string, string> = {}) => {
  await answerAvatars(page)
  await page.addInitScript(
    ({ t, kv }) => {
      localStorage.setItem('mitoshi-theme', t)
      for (const [k, v] of Object.entries(kv)) localStorage.setItem(k, v)
    },
    { t: theme, kv: extra },
  )
}

const settle = async (page: Page) => {
  await page.locator('#content, .lg-page').first().waitFor({ state: 'attached' })
  await page.waitForLoadState('networkidle')
  await expect(page.locator('[aria-busy="true"]'))
    .toHaveCount(0, { timeout: 5_000 })
    .catch(() => undefined)
  await page.evaluate(() => document.fonts.ready.then(() => undefined))
  await page.evaluate(
    () => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))),
  )
}

const open = async (page: Page, hash: string, query?: string) => {
  await page.goto(`/?demo${query ? `&${query}` : ''}${hash}`)
  await settle(page)
}

const audit = async (page: Page, id: string, theme: Theme, errors: string[]) => {
  const result = await page.evaluate(layoutChecks)
  await attachResult(id, theme, result, errors)
  const waived = (bottomGapWaivers[id] ?? '').trim() !== ''
  const report = result.violations
    .filter((v) => !(waived && v.check === 'bottom-gap'))
    .map((v) => `${v.check} ${v.px}px ${v.selector} "${v.text}" ${v.detail}`)
  expect(report, `layout violations on ${id} (${theme})`).toEqual([])
  expect(errors, `console errors on ${id} (${theme})`).toEqual([])
}

for (const theme of themes) {
  test.describe(`pages ${theme}`, () => {
    test.use({ colorScheme: theme })
    for (const c of pages) {
      test(c.id, async ({ page }: { page: Page }) => {
        const errors = track(page)
        await seed(page, theme)
        if (c.mock) await c.mock(page)
        await open(page, c.hash, c.query)
        if (c.prepare) {
          await c.prepare(page)
          await settle(page)
        }
        await audit(page, c.id, theme, errors)
      })
    }
  })

  test.describe(`states ${theme}`, () => {
    test.use({ colorScheme: theme })
    for (const c of states) {
      test(c.id, async ({ page, viewport }: { page: Page; viewport: { width: number } | null }) => {
        const width = viewport?.width ?? 0
        test.skip(Boolean(c.wideOnly) && width < WIDE, 'sidebar collapse exists only on wide screens')
        test.skip(
          Boolean(c.narrowOnly) && width >= MID,
          'the navigation drawer exists only on narrow screens',
        )
        test.skip(Boolean(c.skipNarrow) && width < MID, 'the control is hidden on narrow screens')
        const errors = track(page)
        await seed(page, theme, c.collapsed ? { 'mitoshi-sidebar': 'collapsed' } : {})
        await open(page, c.hash)
        if (c.setup) await c.setup(page)
        await page.evaluate(
          () => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))),
        )
        await audit(page, c.id, theme, errors)
      })
    }
  })
}
