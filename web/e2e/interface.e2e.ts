import { expect, test, type Page } from '@playwright/test'
import { readFile } from 'node:fs/promises'
import { demoAnswer } from './demoAnswer'
import { interfacePages, VIEW } from './interfacePages'
import { open, seed } from './open'
import { REPO, RUN } from './pages'

type Json = Record<string, unknown>

const TESTS = `#/run/${RUN}?tab=tests`
const PULL = `#/pr/${REPO}/712`
const USED = `${TESTS}&tool=interface`
const ACCESS = `${TESTS}&tool=accessibility`
const MAP = `${USED}&page=${encodeURIComponent(VIEW)}`
const MOST_NODES = 20_000

const mock = async (page: Page, id: string) => {
  const found = interfacePages(TESTS, PULL, REPO).find((c) => c.id === id)
  if (!found?.mock) throw new Error(`no answer to change for ${id}`)
  await found.mock(page)
}

const queryOf = (page: Page) =>
  page.evaluate(() => Object.fromEntries(new URLSearchParams(location.hash.split('?').slice(1).join('?'))))

const placesOf = (page: Page) =>
  page.evaluate(() =>
    Object.fromEntries(
      [...document.querySelectorAll('.e2e-head, #interface-map, #interface-list')].map((e) => {
        const { x, y, width, height } = e.getBoundingClientRect()
        return [e.id || 'head', [x, y, width, height].map(Math.round).join(' ')]
      }),
    ),
  )

const nodesOf = (page: Page) => page.evaluate(() => document.querySelectorAll('*').length)

const pick = async (page: Page, filter: RegExp, option: RegExp) => {
  await page.locator('.e2e-filters').getByRole('button', { name: filter }).click()
  await page.getByRole('option', { name: option }).click()
  await page.keyboard.press('Escape')
}

const copied = async (page: Page, button: string) => {
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write'])
  await page.getByRole('button', { name: button, exact: true }).click()
  return page.evaluate(() => navigator.clipboard.readText())
}

const saved = async (page: Page, link: string) => {
  const file = page.waitForEvent('download')
  await page.getByRole('link', { name: link }).click()
  return readFile(await (await file).path(), 'utf8')
}

test.describe('the interface that the tests use', () => {
  test.beforeEach(async ({ page }, info) => {
    test.skip(info.project.name !== '1280x720', 'one desktop size is enough for a behaviour check')
    await seed(page, 'light')
  })

  test('open a view from the list and come back to the list as it was', async ({ page }) => {
    await open(page, `${USED}&q=attempt`)
    const row = page.locator('#interface-view tbody a.row-link').first()
    const name = (await row.textContent()) ?? ''
    await row.click()
    await expect(page.locator('#interface-map .ui-box').first()).toBeVisible()
    expect((await queryOf(page))['page']).toBe(name.trim())
    await page.getByRole('link', { name: 'All views' }).click()
    await expect(page.getByRole('searchbox', { name: 'Search views' })).toHaveValue('attempt')
    await page.goBack()
    await expect(page.locator('#interface-map .ui-box').first()).toBeVisible()
  })

  test('walk over the map with the keyboard and open a control beside it', async ({ page }) => {
    await open(page, MAP)
    const boxes = page.locator('#interface-map').getByRole('option')
    await expect(boxes.first()).toBeVisible()
    expect(await page.locator('#interface-map [role="option"][tabindex="0"]').count()).toBe(1)
    await page.locator('#interface-map [role="option"][tabindex="0"]').focus()
    await page.keyboard.press('Home')
    await expect(boxes.first()).toBeFocused()
    await page.keyboard.press('ArrowRight')
    await expect(boxes.nth(1)).toBeFocused()
    await page.keyboard.press('ArrowLeft')
    await expect(boxes.first()).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(boxes.first()).not.toBeFocused()
    await page.keyboard.press('End')
    await expect(boxes.last()).toBeFocused()
    await page.keyboard.press('Enter')
    const chosen = await boxes.last().getAttribute('data-control')
    expect((await queryOf(page))['control']).toBe(chosen)
    await expect(boxes.last()).toHaveAttribute('aria-selected', 'true')
    await expect(page.locator(`[id="control-${chosen}"]`)).toBeInViewport()
    await expect(page.locator(`[id="control-${chosen}"] > button`)).toHaveAttribute('aria-expanded', 'true')
    await page.keyboard.press('Enter')
    await expect(page.locator('.ui-fold.is-open')).toHaveCount(0)
    await page.keyboard.press('Tab')
    await expect(page.locator('#interface-map').getByRole('option').and(page.locator(':focus'))).toHaveCount(
      0,
    )
  })

  test('reach every box of the map with one arrow', async ({ page }) => {
    await open(page, MAP)
    const boxes = page.locator('#interface-map').getByRole('option')
    const all = await boxes.count()
    await page.locator('#interface-map [role="option"][tabindex="0"]').focus()
    await page.keyboard.press('Home')
    const seen = new Set<string | null>()
    for (let i = 0; i < all; i++) {
      seen.add(await page.evaluate(() => document.activeElement?.getAttribute('data-control') ?? null))
      await page.keyboard.press('ArrowRight')
    }
    expect(seen.size).toBe(all)
  })

  test('tell used from unused without a colour', async ({ page }) => {
    await open(page, MAP)
    const styleOf = (selector: string) =>
      page
        .locator(selector)
        .first()
        .evaluate((e) => getComputedStyle(e).borderTopStyle)
    expect(await styleOf('#interface-map .ui-box.is-used')).toBe('solid')
    expect(await styleOf('#interface-map .ui-box.is-unused')).toBe('dashed')
    await expect(page.locator('#interface-map .ui-box.is-used').first()).toHaveAttribute(
      'aria-label',
      /used by \d+ tests?/,
    )
    await expect(page.locator('#interface-map .ui-box.is-unused').first()).toHaveAttribute(
      'aria-label',
      /not used by a test/,
    )
  })

  test('move no panel when a control, a layer or a filter changes', async ({ page }) => {
    await open(page, MAP)
    await expect(page.locator('#interface-map .ui-box').first()).toBeVisible()
    const before = await placesOf(page)
    await page.locator('.ui-box.is-used').first().click()
    await expect(page.locator('.ui-fold.is-open')).toBeVisible()
    expect(await placesOf(page)).toEqual(before)
    await page.getByRole('button', { name: /^Layer of the page/ }).click()
    await page.locator('[data-slot="popover-content"]').getByRole('option').last().click()
    await expect(page.locator('.ui-box.is-behind').first()).toBeAttached()
    expect(await placesOf(page)).toEqual(before)
    await page.locator('#interface-list .segmented-item', { hasText: 'Not used' }).click()
    await expect(page.locator('.ui-box.is-dim, .ui-box.is-unused').first()).toBeAttached()
    expect(await placesOf(page)).toEqual(before)
  })

  test('go from a control to the test that used it and back to the control', async ({ page }) => {
    const report = { id: '', title: '' }
    await demoAnswer<{ runs: { framework: string; tests: Json[] }[] }>(page, 'run/e2e.json', (body) => {
      const listed = body.runs[0]?.tests[0]
      report.id = String(listed?.['id'])
      report.title = (listed?.['title_path'] as string[]).at(-1) ?? ''
      return body
    })
    await page.route('**/demo/run/interface/view/*', async (route) => {
      const answer = (await (await route.fetch()).json()) as Json
      const tests = (answer['tests'] as Json[]).map((t) => Object.assign({}, t, { id: report.id }))
      await route.fulfill({ json: { ...answer, tests } })
    })
    await open(page, MAP)
    await page.locator('.ui-box.is-used').first().click()
    const open_ = page.locator('.ui-fold.is-open')
    await expect(open_.getByRole('heading', { name: /^Used by/ })).toBeVisible()
    await open_.locator('.ui-tests a').first().click()
    await expect(page.getByRole('heading', { name: report.title })).toBeVisible()
    await page.goBack()
    await expect(open_).toBeVisible()
  })

  test('narrow the controls, and keep the filters in the address', async ({ page }) => {
    await open(page, USED)
    await page.locator('#interface-view .segmented-item', { hasText: 'Controls' }).click()
    const count = page.locator('#interface-view .cell-meta')
    await expect(count).toHaveText(/^\d+ controls$/)
    const all = (await count.textContent()) ?? ''
    const shown = async () => Number.parseInt((await count.textContent()) ?? '')
    await pick(page, /^State/, /^Not used/)
    await expect(count).toHaveText(/^\d+ of \d+$/)
    const unused = await shown()
    await pick(page, /^Kind/, /^Button/)
    await expect.poll(shown).toBeLessThan(unused)
    const both = await shown()
    const search = page.getByRole('searchbox', { name: 'Search controls' })
    await search.fill('menu')
    await expect.poll(shown).toBeLessThan(both)
    const few = (await count.textContent()) ?? ''
    for (const name of await page.locator('#interface-view tbody .e2e-name-own').allTextContents())
      expect(name.toLowerCase()).toContain('menu')
    await page.reload()
    await expect(search).toHaveValue('menu')
    await expect(count).toHaveText(few)
    await page.getByRole('button', { name: 'Clear', exact: true }).click()
    await expect(count).toHaveText(all)
  })

  test('show the rest of a long list where it is', async ({ page }) => {
    await open(page, `${USED}&list=controls`)
    const rows = page.locator('#interface-view tbody tr')
    await expect(rows).toHaveCount(100)
    await page.getByRole('button', { name: /^Show \d+ more/ }).click()
    await expect.poll(() => rows.count()).toBeGreaterThan(100)
  })

  test('hand the controls without a test to an agent, and all of them to a spreadsheet', async ({ page }) => {
    await open(page, USED)
    const prompt = await copied(page, 'Copy controls for AI')
    expect(prompt).toMatch(/^# \d+ controls without a test\n/)
    expect(prompt).toContain(`- Repository: ${REPO}`)
    expect(prompt).toContain('## New in this run')
    const [columns, ...lines] = (await saved(page, 'Save the controls of this run as CSV')).trim().split('\n')
    expect(columns).toMatch(/^repo,run_id,run_attempt,view,.*,tests,state/)
    expect(lines.length).toBeGreaterThan(100)
  })

  test('keep the page light with thousands of controls', async ({ page }) => {
    await mock(page, 'interface-crowded-controls')
    await mock(page, 'interface-map-crowded')
    await mock(page, 'accessibility-crowded')
    await open(page, `${USED}&list=controls`)
    await expect(page.locator('#interface-view tbody tr')).toHaveCount(100)
    expect(await nodesOf(page)).toBeLessThan(MOST_NODES)
    await open(page, MAP)
    await expect(page.locator('#interface-map .ui-box')).toHaveCount(1000)
    await expect(page.getByText('The map draws the first 1000 controls.')).toBeVisible()
    expect(await nodesOf(page)).toBeLessThan(MOST_NODES)
    await open(page, ACCESS)
    await expect(page.locator('#access-view .ui-fold')).toHaveCount(100)
    expect(await nodesOf(page)).toBeLessThan(MOST_NODES)
  })

  test('show the interface of a run that has no browser report', async ({ page }) => {
    await demoAnswer<Json>(page, 'run/e2e.json', (body) => ({ ...body, runs: [], coverage: [] }))
    await open(page, TESTS)
    await page.locator('.segmented-item', { hasText: 'Interface' }).first().click()
    await expect(page.locator('#interface-view')).toBeVisible()
  })
})

test.describe('the accessibility of the tested pages', () => {
  test.beforeEach(async ({ page }, info) => {
    test.skip(info.project.name !== '1280x720', 'one desktop size is enough for a behaviour check')
    await seed(page, 'light')
  })

  test('go from a problem to its element on the map, and from there back to the problem', async ({
    page,
  }) => {
    await open(page, `${ACCESS}&q=${encodeURIComponent(VIEW.split('?')[0] ?? '')}`)
    await page.locator('#access-view .ui-fold-head').first().click()
    const problem = (await queryOf(page))['problem']
    const at = page.locator('.ui-fold.is-open .ui-tests a[href*="control"]').first()
    await at.click()
    await expect(page.locator('#interface-map .ui-box[aria-selected="true"]')).toHaveCount(1)
    await page.locator('.ui-fold.is-open .ui-tests a[href*="problem="]').first().click()
    await expect(page.locator('#access-view .ui-fold.is-open')).toBeInViewport()
    expect(problem).toBeTruthy()
  })

  test('narrow the problems to one rule from the list of rules', async ({ page }) => {
    await open(page, `${ACCESS}&list=rules`)
    const row = page.locator('#access-view tbody tr').first()
    const count = Number(await row.locator('td').last().textContent())
    await row.locator('a.row-link').click()
    await expect(page.locator('#access-view .cell-meta')).toHaveText(new RegExp(`^${count} of`))
    await page.getByRole('button', { name: 'Clear', exact: true }).click()
    await expect(page.locator('#access-view .cell-meta')).not.toContainText(' of ')
  })

  test('narrow the problems by severity and hand them to an agent', async ({ page }) => {
    await open(page, ACCESS)
    await pick(page, /^Severity/, /^Serious/)
    await page.getByRole('searchbox', { name: 'Search problems' }).fill('visible text')
    await expect(page.locator('#access-view .cell-meta')).toHaveText(/^\d+ of \d+$/)
    const prompt = await copied(page, 'Copy problems for AI')
    expect(prompt).toMatch(/^# \d+ accessibility problems? to fix\n/)
    expect(prompt).toContain('- Success criteria: 2.5.3')
    const csv = await saved(page, 'Save the problems of this run as CSV')
    expect(csv).toMatch(/^repo,run_id,run_attempt,rule,tool,title,severity,wcag,/)
  })

  test('list what a person has to judge apart from the problems', async ({ page }) => {
    await open(page, ACCESS)
    await page.locator('#access-view .segmented-item', { hasText: 'To review' }).click()
    await expect(page.getByRole('heading', { name: 'For a person to judge' })).toBeVisible()
    await expect(page.locator('#access-view .ui-fold').first()).toBeVisible()
    expect((await queryOf(page))['list']).toBe('review')
  })
})

test.describe('the interface over time', () => {
  test.beforeEach(async ({ page }, info) => {
    test.skip(info.project.name !== '1280x720', 'one desktop size is enough for a behaviour check')
    await seed(page, 'light')
  })

  test('draw the problems in the place of the share, and open nothing by itself', async ({ page }) => {
    await open(page, '#/tests/interface')
    const trend = page.locator('#interface-trend')
    await expect(trend.getByRole('heading', { name: 'Controls in use' })).toBeVisible()
    const at = await trend.boundingBox()
    await trend.locator('.segmented-item', { hasText: 'Problems' }).click()
    await expect(trend.getByRole('heading', { name: 'Accessibility problems' })).toBeVisible()
    expect(await trend.boundingBox()).toEqual(at)
    expect(await page.evaluate(() => location.hash)).toBe('#/tests/interface')
  })

  test('narrow to a repository and lead from a view to its map', async ({ page }) => {
    await open(page, '#/tests/interface')
    await page.getByRole('button', { name: /^Repository/ }).click()
    await page.locator('[data-slot="popover-content"]').getByRole('option', { name: REPO }).click()
    await expect.poll(() => page.evaluate(() => location.hash)).toBe(`#/tests/interface/${REPO}`)
    const row = page.locator('#interface-views tbody a.row-link').first()
    const name = (await row.textContent()) ?? ''
    await row.click()
    await expect(page.locator('#interface-map .ui-box').first()).toBeVisible()
    expect((await queryOf(page))['page']).toBe(name.trim())
  })

  test('save its lists for a spreadsheet', async ({ page }) => {
    await open(page, '#/tests/interface')
    expect(await saved(page, 'Save the views as CSV')).toMatch(/^repo,workflow,run_id,run_attempt,view,/)
    expect(await saved(page, 'Save the rules as CSV')).toMatch(/^repo,workflow,rule,tool,title,severity,/)
  })
})

test.describe('the interface in a pull request', () => {
  test.beforeEach(async ({ page }, info) => {
    test.skip(info.project.name !== '1280x720', 'one desktop size is enough for a behaviour check')
    await seed(page, 'light')
  })

  test('say what the change did and lead to the run', async ({ page }) => {
    await mock(page, 'pr-interface')
    await open(page, PULL)
    const said = page.locator('#pr-tests')
    await expect(said).toContainText(
      '7 new controls without a test, 1 control lost the last test, 3 new accessibility problems',
    )
    await expect(said).toContainText('No new control without a test')
    await said.getByRole('link', { name: 'Interface', exact: true }).first().click()
    await expect(page.locator('#interface-view')).toBeVisible()
  })
})
