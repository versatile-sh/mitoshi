import { expect, test, type Locator, type Page } from '@playwright/test'
import { open, seed } from './open'

const MENU = [
  '#/',
  '#/repos',
  '#/prs',
  '#/runs',
  '#/failures',
  '#/insights',
  '#/tests',
  '#/trends',
  '#/queue',
  '#/cost',
  '#/logs',
  '#/alerting',
]

const phone = '390x844'

const box = async (at: Locator) => {
  const found = await at.boundingBox()
  if (!found) throw new Error(`${at} is not on screen`)
  return found
}

test.beforeEach(({ page }) => seed(page, 'dark'))

const filters = (page: Page) => page.getByRole('group', { name: 'Filters of the page' })

test('every page of the menu starts its title at the same height', async ({ page }, info) => {
  test.skip(!['1280x720', phone].includes(info.project.name), 'one desktop and one phone size are enough')
  const middles: Record<string, number> = {}
  for (const hash of MENU) {
    await page.goto('about:blank')
    await open(page, hash)
    const title = await box(page.getByRole('heading', { level: 1 }))
    middles[hash] = Math.round(title.y + title.height / 2)
  }
  expect(new Set(Object.values(middles)).size, JSON.stringify(middles)).toBe(1)
})

test('a phone keeps one row of filters and counts the ones it folds', async ({ page }, info) => {
  test.skip(info.project.name !== phone, 'only a phone folds the filters')
  await open(page, '#/', 'var-workflow=ci&var-event=push')
  const bar = filters(page)
  const control = bar.getByRole('button', { name: 'Filters 2' })
  const row = await box(control)
  expect((await box(bar)).height).toBeLessThanOrEqual(row.height + 1)
  await expect(bar.getByRole('button', { name: 'Repository' })).toBeVisible()
  await expect(bar.getByRole('button', { name: 'Workflow' })).toBeHidden()
  await control.click()
  await expect(control).toHaveAttribute('aria-expanded', 'true')
  const menu = page.getByRole('dialog', { name: 'Filters' })
  await expect(menu.getByRole('button', { name: 'Workflow ci' })).toBeVisible()
  await menu.getByRole('button', { name: 'Clear all filters' }).click()
  await page.keyboard.press('Escape')
  await expect(bar.getByRole('button', { name: 'Filters', exact: true })).toBeVisible()
})

test('the filters stand at the same place on every page of a phone', async ({ page }, info) => {
  test.skip(info.project.name !== phone, 'only a phone gives the filters a row')
  const places: Record<string, string> = {}
  for (const hash of ['#/', '#/repos', '#/failures', '#/insights']) {
    await page.goto('about:blank')
    await open(page, hash)
    const first = await box(filters(page).getByRole('button').first())
    places[hash] = `${Math.round(first.x)} ${Math.round(first.y)}`
  }
  expect(new Set(Object.values(places)).size, JSON.stringify(places)).toBe(1)
})

for (const [hash, panel] of [
  ['#/logs', '#logs-lines'],
  ['#/insights', '#fleet-insights'],
  ['#/failures', '#fleet-failures'],
  ['#/repos?health=failing,warn', '#repos-table'],
] as const)
  test(`the head of ${panel} is two rows on a phone, both from the left edge`, async ({ page }, info) => {
    test.skip(info.project.name !== phone, 'only a phone breaks the head')
    await open(page, hash)
    const head = page.locator(`${panel} > .cell-head`)
    const title = await box(head.locator('.cell-title'))
    const count = await box(head.locator('.cell-meta'))
    expect(count.y).toBeLessThan(title.y + title.height)
    const first = await box(head.locator('.cell-actions').locator('button, input, select').first())
    expect(first.x - title.x).toBeLessThan(40)
  })

test('the runs of every repository stand on one line and are drawn in one width', async ({ page }, info) => {
  test.skip(info.project.name !== '1280x720', 'one size is enough')
  await open(page, '#/repos')
  const places = await page.locator('#repos-table tbody tr').evaluateAll((rows) =>
    rows.map((row) => {
      const bars = row.querySelector('.rl-bars')?.getBoundingClientRect()
      const figure = row.querySelector('td.col-num > *')?.getBoundingClientRect()
      return [bars?.left, bars?.width, figure?.right].map((n) => Math.round(n ?? -1)).join(' ')
    }),
  )
  expect(places.length).toBeGreaterThan(5)
  expect([...new Set(places)]).toHaveLength(1)
})

test('a sorted column of figures keeps its label over its figures', async ({ page }, info) => {
  test.skip(info.project.name !== '1280x720', 'one size is enough')
  await open(page, '#/repos')
  const label = page.locator('th.col-num .dt-sort').first()
  const { right, edge } = await label.evaluate((el) => {
    const text = [...el.childNodes].find((n) => n.nodeType === Node.TEXT_NODE)
    const range = document.createRange()
    if (text) range.selectNodeContents(text)
    const cell = el.closest('th')
    const pad = cell ? Number.parseFloat(getComputedStyle(cell).paddingInlineEnd) : 0
    return {
      right: range.getBoundingClientRect().right,
      edge: (cell?.getBoundingClientRect().right ?? 0) - pad,
    }
  })
  expect(Math.abs(right - edge)).toBeLessThan(2)
})
