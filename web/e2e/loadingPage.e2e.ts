import { expect, test } from '@playwright/test'
import { layoutChecks } from './layoutChecks'
import { RUN } from './pages'

const FIRST = [
  { name: 'a page of a group', hash: '#/tests/flaky', file: /\/assets\/FlakyPage-[^/]+\.js$/ },
  {
    name: 'a tab of a run',
    hash: `#/run/${RUN}?tab=failures`,
    file: /\/assets\/FailuresTab-[^/]+\.js$/,
  },
]

for (const { name, hash, file } of FIRST)
  test(`${name} obeys the layout of every page while its files arrive`, async ({ page }) => {
    let arrive = () => {}
    const held = new Promise<void>((resolve) => {
      arrive = resolve
    })
    await page.route(file, async (route) => {
      await held
      await route.continue()
    })
    await page.goto(`/?demo${hash}`)
    const waiting = page.getByText('Fetching the page.')
    await expect(waiting).toBeVisible()
    const { violations } = await page.evaluate(layoutChecks)
    expect(violations.map((v) => `${v.check} ${v.px}px ${v.selector} ${v.detail}`)).toEqual([])
    arrive()
    await expect(waiting).toBeHidden()
  })
