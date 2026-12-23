import { expect, test, type Page } from '@playwright/test'
import { at, placeOf } from './open'
import { choose, REPO, RUN } from './pages'

const open = async (page: Page, place: string) => {
  await page.goto(at(place))
  await page.waitForLoadState('networkidle')
}

const title = (page: Page) => page.getByRole('heading', { level: 1 })

const boxesOf = (page: Page, ...selectors: string[]) =>
  page.evaluate(
    (all) =>
      all.map((selector) => {
        const box = document.querySelector(selector)?.getBoundingClientRect()
        return box ? [box.x, box.y, box.height].map(Math.round) : null
      }),
    selectors,
  )

const HEAD = ['.crumb[aria-current] .crumb-text', '.page-views']

const watchHead = (page: Page) =>
  page.evaluate((all) => {
    const look = () => {
      for (const selector of all)
        if (!document.querySelector(selector)) document.documentElement.dataset['lost'] = selector
      requestAnimationFrame(look)
    }
    look()
  }, HEAD)

test.beforeEach(({}, info) => {
  test.skip(
    !['1280x720', '390x844'].includes(info.project.name),
    'one desktop and one phone size are enough for a behaviour check',
  )
})

test.describe('the pages behind one menu entry', () => {
  test('share a title and a switch that stay where they are', async ({ page }) => {
    await open(page, '/tests')
    await expect(page).toHaveTitle('> ~/mitoshi')
    await expect(title(page)).toHaveText('Tests')
    await watchHead(page)
    const before = await boxesOf(page, ...HEAD)
    for (const [view, place] of [
      ['Flaky', '/tests/flaky'],
      ['Speed', '/tests/speed'],
      ['Interface', '/tests/interface'],
      ['Results', '/tests'],
    ] as const) {
      await choose('Tests: view', view)(page)
      await expect.poll(() => placeOf(page)).toBe(place)
      await expect(title(page)).toHaveText('Tests')
      await expect.poll(() => boxesOf(page, ...HEAD)).toEqual(before)
    }
    await expect(page.locator('html'), 'a frame without the title or the switch').not.toHaveAttribute(
      'data-lost',
    )
  })

  test('keep the repository on screen and answer to the back button', async ({ page }) => {
    const chip = page.getByRole('button', { name: /^Repository/ })
    await open(page, `/tests/flaky?var-repo=${REPO}`)
    await choose('Tests: view', 'Results')(page)
    await expect.poll(() => placeOf(page)).toBe('/tests')
    await expect(chip).toHaveText('Repositoryvtc')
    await page.goBack()
    await expect.poll(() => placeOf(page)).toBe('/tests/flaky')
    await expect(chip).toHaveText('Repositoryvtc')
  })
})

test.describe('the tabs of a run', () => {
  test('hold their place when a tab has views and when it has none', async ({ page }) => {
    await open(page, `/run/${RUN}`)
    const strip = '.section-tabs [role="tablist"]'
    await expect(page.locator(strip)).toBeVisible()
    const before = await boxesOf(page, strip)
    for (const name of [/^Jobs/, /^Failures/, /^Insights/]) {
      const tab = page.getByRole('tab', { name })
      await tab.click()
      await expect(tab).toHaveAttribute('aria-selected', 'true')
      expect(await boxesOf(page, strip)).toEqual(before)
    }
  })

  test('open a list on a phone, and a sheet over it only for the row that was tapped', async ({
    page,
  }, info) => {
    test.skip(info.project.name !== '390x844', 'a wide window shows the open row beside its list')
    await open(page, `/run/${RUN}`)
    const sheet = page.getByRole('dialog')
    for (const name of [/^Failures/, /^Insights/, /^Tests/, 'Pipeline', /^Jobs/]) {
      const tab = page.getByRole('tab', { name })
      await tab.click()
      await expect(tab).toHaveAttribute('aria-selected', 'true')
      await page.waitForLoadState('networkidle')
      await expect(page.getByRole('tabpanel')).toBeVisible()
      await expect(sheet).toHaveCount(0)
    }
    expect(await placeOf(page)).toBe(`/run/${RUN}?tab=jobs`)
    await page.locator('#jobs-master .job-row').first().click()
    await expect(sheet).toBeVisible()
    await sheet.getByRole('button', { name: 'Close' }).click()
    await expect(sheet).toHaveCount(0)
    expect(await placeOf(page)).toBe(`/run/${RUN}?tab=jobs`)
  })

  test('open every view of the jobs, each with an address', async ({ page }) => {
    await open(page, `/run/${RUN}?tab=jobs`)
    for (const [view, tab] of [
      ['Split jobs', 'shards'],
      ['Workflow file', 'workflow'],
      ['List', 'jobs'],
    ] as const) {
      await choose('Jobs: view', view)(page)
      await expect.poll(() => placeOf(page)).toContain(`/run/${RUN}?tab=${tab}`)
      await expect(page.getByRole('tab', { name: /^Jobs/ })).toHaveAttribute('aria-selected', 'true')
      await expect(page.getByRole('tabpanel')).toBeVisible()
    }
  })

  test('open the canvas and the timeline of the pipeline, each with an address', async ({ page }) => {
    await open(page, `/run/${RUN}?tab=canvas`)
    for (const [view, tab, panel] of [
      ['Timeline', 'graph', '#timeline'],
      ['Canvas', 'canvas', '#run-canvas'],
    ] as const) {
      await choose('Pipeline: view', view)(page)
      await expect.poll(() => placeOf(page)).toContain(`/run/${RUN}?tab=${tab}`)
      await expect(page.getByRole('tab', { name: 'Pipeline' })).toHaveAttribute('aria-selected', 'true')
      await expect(page.locator(panel)).toBeVisible()
    }
  })
})
