import { expect, test } from '@playwright/test'
import { layoutChecks } from './layoutChecks'
import { at } from './open'
import { RUN } from './pages'

const FIRST = [
  {
    name: 'a page of a group',
    title: 'Tests',
    place: '/tests/flaky',
    file: /\/assets\/FlakyPage-[^/]+\.js$/,
  },
  {
    name: 'a tab of a run',
    title: 'Run',
    place: `/run/${RUN}?tab=failures`,
    file: /\/assets\/FailuresTab-[^/]+\.js$/,
  },
]

for (const { name, title, place, file } of FIRST)
  test(`${name} obeys the layout of every page and has its name while its files arrive`, async ({ page }) => {
    let arrive = () => {}
    const held = new Promise<void>((resolve) => {
      arrive = resolve
    })
    await page.route(file, async (route) => {
      await held
      await route.continue()
    })
    await page.goto(at(place))
    const waiting = page.locator('.page.is-opening')
    await expect(waiting).toBeVisible()
    await expect(waiting.getByRole('heading')).toHaveText([title])
    const { violations } = await page.evaluate(layoutChecks)
    expect(violations.map((v) => `${v.check} ${v.px}px ${v.selector} ${v.detail}`)).toEqual([])
    arrive()
    await expect(waiting).toBeHidden()
  })

test('a filter waits for the page it belongs to, and its list then stays open', async ({ page }) => {
  let arrive = () => {}
  const held = new Promise<void>((resolve) => {
    arrive = resolve
  })
  await page.route(/\/assets\/FlakyPage-[^/]+\.js$/, async (route) => {
    await held
    await route.continue()
  })
  await page.goto(at('/tests/flaky'))
  await expect(page.locator('.page.is-opening .page-tools')).toHaveJSProperty('inert', true)
  const click = page.getByRole('button', { name: /^Repository/ }).click()
  arrive()
  await click
  await expect(page.getByRole('option').first()).toBeVisible()
  await expect(page.locator('.page.is-opening')).toHaveCount(0)
})
