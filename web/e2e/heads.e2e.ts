import { expect, test, type Locator, type Page } from '@playwright/test'
import { demoAnswer } from './demoAnswer'
import { filteredPages, toPage } from './menuPages'
import { goTo, open, seed, settle } from './open'
import { REPO, RUN } from './pages'

const MENU = [
  '/',
  '/repos',
  '/prs',
  '/runs',
  '/failures',
  '/insights',
  '/tests',
  '/trends',
  '/queue',
  '/cost',
  '/logs',
  '/alerting',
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
  for (const place of MENU) {
    await open(page, place)
    const title = await box(page.getByRole('heading', { level: 1 }))
    middles[place] = Math.round(title.y + title.height / 2)
  }
  expect(new Set(Object.values(middles)).size, JSON.stringify(middles)).toBe(1)
})

test('a phone keeps one row of filters and counts the ones it folds', async ({ page }, info) => {
  test.skip(info.project.name !== phone, 'only a phone folds the filters')
  await open(page, '/', 'var-workflow=ci&var-event=push')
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

test('the filters stand at one height on every page, and on a phone at one edge', async ({ page }, info) => {
  const picked = `var-repo=${REPO}`
  const places: Record<string, string> = {}
  await open(page, '/', picked)
  for (const at of filteredPages) {
    await toPage(page, at, picked)
    const { x, y } = await box(filters(page).getByRole('button').first())
    places[at.id] = info.project.name === phone ? `${Math.round(x)} ${Math.round(y)}` : `${Math.round(y)}`
  }
  expect(new Set(Object.values(places)).size, JSON.stringify(places)).toBe(1)
})

test('the head of Performance stays as tall as it is, whatever view is open and whatever is filtered', async ({
  page,
}, info) => {
  test.skip(info.project.name === phone, 'a phone gives the filters a row')
  const repo = 'var-repo=versatile-sh/orders-api'
  const heads: Record<string, string> = {}
  await open(page, '/trends')
  for (const place of ['/trends?', '/tuning?', '/queue?', '/cost?', '/delivery?', '/tuning?tab=what-if&'])
    for (const held of ['range=7d', repo, `${repo}&var-workflow=release&var-ref=other`]) {
      await goTo(page, `${place}${held}`)
      await settle(page)
      const row = page.locator('.page-head')
      const beyond = await row.evaluate((el) => el.scrollWidth - el.clientWidth)
      heads[`${place}${held}`] = `${Math.round((await box(row)).height)} high, ${beyond} beyond its edge`
    }
  expect([...new Set(Object.values(heads))], JSON.stringify(heads, null, 2)).toHaveLength(1)
  expect(Object.values(heads)[0]).toContain(' 0 beyond')
})

for (const [place, panel] of [
  ['/logs', '#logs-lines'],
  ['/insights', '#fleet-insights'],
  ['/failures', '#fleet-failures'],
  ['/repos?health=failing,warn', '#repos-table'],
] as const)
  test(`the head of ${panel} is two rows on a phone, both from the left edge`, async ({ page }, info) => {
    test.skip(info.project.name !== phone, 'only a phone breaks the head')
    await open(page, place)
    const head = page.locator(`${panel} > .cell-head`)
    const title = await box(head.locator('.cell-title'))
    const count = await box(head.locator('.cell-meta'))
    expect(count.y).toBeLessThan(title.y + title.height)
    const first = await box(head.locator('.cell-actions').locator('button, input, select').first())
    expect(first.x - title.x).toBeLessThan(40)
  })

const TOOLS = ['Service logs', 'Deployments']

const twoLinksOut = (page: Page) =>
  demoAnswer<{ extensions: Record<string, unknown> }>(page, 'config.json', (body) => ({
    ...body,
    extensions: {
      ...body.extensions,
      links: TOOLS.map((title) => ({
        id: title,
        extension: 'tools',
        title,
        on: ['repository', 'run', 'job', 'pull_request'],
        url: 'https://tools.example.com/{repo}',
      })),
    },
  }))

for (const [head, place, menu] of [
  ['a run', `/run/${RUN}`, 'More run actions'],
  ['a job', `/run/${RUN}?tab=jobs&job=155230101903`, 'Open in another tool'],
  ['a repository', `/r/${REPO}`, 'Open in another tool'],
  ['a pull request', `/pr/${REPO}/712`, 'Open in another tool'],
] as const)
  test(`the head of ${head} keeps one row of buttons and names the links of extensions in a menu`, async ({
    page,
  }, info) => {
    test.skip(!['1280x720', phone].includes(info.project.name), 'one desktop and one phone size are enough')
    await twoLinksOut(page)
    await open(page, place)
    const trigger = page.getByRole('button', { name: menu })
    const spread = await trigger.evaluate((el) => {
      const row = el.closest('.head-bar, .section-tabs, .cell-head, .sheet-views')
      const middles = [...(row?.querySelectorAll('.btn, .popover-trigger') ?? [])].map((b) => {
        const { top, height } = b.getBoundingClientRect()
        return top + height / 2
      })
      return Math.max(...middles) - Math.min(...middles)
    })
    expect(spread).toBeLessThanOrEqual(1)
    const sideways = await page
      .locator('.shell-content')
      .evaluate((content) => content.scrollWidth - content.clientWidth)
    expect(sideways).toBe(0)
    await trigger.click()
    const width = page.viewportSize()?.width ?? 0
    for (const name of TOOLS) {
      const item = await box(page.getByRole('menuitem', { name }))
      expect(item.x).toBeGreaterThanOrEqual(0)
      expect(item.x + item.width).toBeLessThanOrEqual(width)
    }
  })

test('a fact that the head of a repository has no room for is out of reach too, and back with the room', async ({
  page,
}, info) => {
  test.skip(info.project.name !== '1024x768', 'the size at which the last fact finds no room')
  await page.clock.setFixedTime('2026-12-19T12:00:00Z')
  await open(page, `/r/${REPO}`)
  const facts = page.locator('.head-facts > *')
  const reach = () =>
    facts.evaluateAll((all) =>
      all.map((fact) => {
        const row = fact.parentElement?.getBoundingClientRect()
        const shown = row !== undefined && fact.getBoundingClientRect().top < row.bottom
        return { shown, reachable: fact.closest('[inert]') === null }
      }),
    )
  const narrow = await reach()
  expect(narrow.some(({ shown }) => !shown)).toBe(true)
  expect(narrow.filter(({ shown, reachable }) => shown !== reachable)).toEqual([])
  await page.setViewportSize({ width: 1920, height: 1080 })
  await expect
    .poll(async () => (await reach()).every(({ shown, reachable }) => shown && reachable))
    .toBe(true)
})

test('the runs of every repository stand on one line and are drawn in one width', async ({ page }, info) => {
  test.skip(info.project.name !== '1280x720', 'one size is enough')
  await open(page, '/repos')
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
  await open(page, '/repos')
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

test('the menu shows every entry without a scroll on a laptop', async ({ page }, info) => {
  test.skip(info.project.name !== '1280x720', 'the low windows are set here')
  await open(page, '/')
  const menu = page.getByRole('navigation', { name: 'Primary' })
  await expect(menu.locator('.nav-pin'), 'the sample follows three runs').toHaveCount(3)
  for (const height of [768, 720, 625]) {
    await page.setViewportSize({ width: 1366, height })
    await expect
      .poll(() => menu.evaluate((el) => el.scrollHeight - el.clientHeight), { message: `${height}px high` })
      .toBeLessThanOrEqual(0)
    await expect(menu.getByRole('link', { name: 'Alerting' })).toBeInViewport({ ratio: 1 })
  }
})

const WITH_TABS = [
  '/tests',
  '/tests?tab=failing',
  '/tests?tab=runs',
  `/tests?tab=flaky&var-repo=${REPO}`,
  '/tests/flaky',
  '/tests/speed',
  '/tests/interface',
]

test('the tabs of the tests are whole on a laptop, whatever stands at their end', async ({ page }, info) => {
  test.skip(info.project.name === phone, 'a phone scrolls its tabs')
  const cut: Record<string, number> = {}
  for (const place of WITH_TABS) {
    await open(page, place)
    const strips = page.locator('.section-tabs > .tabs:visible')
    await expect(strips.first(), place).toBeVisible()
    for (const strip of await strips.all()) {
      const beyond = await strip.evaluate((el) => el.scrollWidth - el.clientWidth)
      if (beyond > 1) cut[place] = beyond
    }
  }
  expect(cut).toEqual({})
})

test('a strip of tabs fades where it goes on, and only there', async ({ page }, info) => {
  test.skip(info.project.name !== phone, 'only a phone scrolls its tabs')
  let long = 0
  for (const place of WITH_TABS) {
    await open(page, place)
    const strip = page.locator('.section-tabs > .tabs:visible').first()
    await expect(strip, place).toBeVisible()
    const { hidden, size } = await strip.evaluate((el) => ({
      hidden: el.scrollWidth - el.clientWidth - el.scrollLeft,
      size: Number.parseFloat(getComputedStyle(el, '::after').inlineSize),
    }))
    const fade = () => strip.evaluate((el) => Number(getComputedStyle(el, '::after').opacity))
    expect(await fade(), place).toBeCloseTo(Math.min(1, hidden / size), 1)
    await strip.evaluate((el) => el.scrollTo({ left: el.scrollWidth, behavior: 'instant' }))
    await expect.poll(fade, { message: place }).toBe(0)
    long += hidden >= size ? 1 : 0
  }
  expect(long).toBeGreaterThan(0)
})

test('the open tab stands clear of the fade of its strip', async ({ page }, info) => {
  test.skip(info.project.name !== phone, 'only a phone scrolls its tabs')
  let pushed = 0
  for (const place of ['/tests?tab=specs', '/tests?tab=tests', '/tests?tab=errors']) {
    await open(page, place)
    const strip = page.locator('.section-tabs > .tabs:visible').first()
    const tab = strip.getByRole('tab', { selected: true })
    await expect(tab, place).toBeVisible()
    const at = await strip.evaluate((el) => ({
      moved: el.scrollLeft,
      hidden: el.scrollWidth - el.clientWidth - el.scrollLeft,
      fade: Number.parseFloat(getComputedStyle(el, '::after').inlineSize),
    }))
    const [name, around] = [await box(tab), await box(strip)]
    const free = around.x + around.width - (name.x + name.width)
    expect(name.x, place).toBeGreaterThanOrEqual(around.x - 1)
    expect(free, place).toBeGreaterThanOrEqual(Math.min(at.hidden, at.fade) - 1)
    pushed += at.moved > 0 ? 1 : 0
  }
  expect(pushed).toBeGreaterThan(0)
})

const WITH_TOOLS = [
  '/runs',
  '/failures',
  '/insights',
  '/tests',
  '/repos',
  '/prs',
  `/r/${REPO}/runs`,
  `/r/${REPO}/prs`,
]

test('a row of tools stays one line on a small laptop', async ({ page }, info) => {
  test.skip(!['1024x768', '1280x720'].includes(info.project.name), 'the widths at which a row once broke')
  const broken: string[] = []
  let seen = 0
  for (const place of WITH_TOOLS) {
    await open(page, place)
    for (const row of await page.locator('.toolbar:visible').all()) {
      const { height } = await box(row)
      seen += 1
      if (height > 44) broken.push(`${place}: ${Math.round(height)}px`)
    }
  }
  expect(seen).toBeGreaterThan(5)
  expect(broken).toEqual([])
})
