import { expect, test, type Page } from '@playwright/test'
import { navPages } from '../src/shell/nav'
import { demoAnswer } from './demoAnswer'
import { filteredPages, toEntry, toPage, toView, without, type MenuPage } from './menuPages'
import { open, seed, settle } from './open'

const SHOP = 'versatile-sh/web-shop'
const VTC = 'versatile-sh/vtc'
const MOBILE = 'versatile-sh/mobile-app'
const DOCS = 'versatile-sh/docs-site'

const filters = (page: Page) => page.getByRole('group', { name: 'Filters of the page' })

const chip = (page: Page, name = 'Repository') =>
  filters(page).getByRole('button', { name: new RegExp(`^${name}`) })

const pick = async (page: Page, option: string, name = 'Repository') => {
  await chip(page, name).click()
  await page.getByRole('option', { name: option, exact: true }).click()
  await expect(page.getByRole('option')).toHaveCount(0)
}

const asked = (page: Page) => new URL(page.url()).searchParams

/** What a page says under its head, and the repositories that its links and its rows lead to. */
const contentOf = (page: Page) =>
  page.locator('main.page').evaluate((main) => {
    const parts = [...main.children].filter((el) => el instanceof HTMLElement && !el.matches('.page-head'))
    const places = parts
      .flatMap((el) => [...el.querySelectorAll('[href], [data-context]')])
      .flatMap((el) => [el.getAttribute('href') ?? '', el.getAttribute('data-context') ?? ''])
    const repos = places.flatMap((to) => {
      const { pathname, searchParams } = new URL(to, location.origin)
      const [, inPath] = /^\/(?:run|r|pr|tests\/results)\/([^/]+\/[^/]+)/.exec(pathname) ?? []
      return [...(inPath ? [inPath] : []), ...searchParams.getAll('var-repo')]
    })
    return {
      text: parts.map((el) => (el instanceof HTMLElement ? el.innerText : '')).join('\n'),
      repos: [...new Set(repos)],
    }
  })

test.beforeEach(async ({ page }, info) => {
  test.skip(info.project.name !== '1280x720', 'one desktop size is enough for a behaviour check')
  await seed(page, 'dark')
})

test('one repository, picked once, is what every page of the menu says and shows', async ({ page }) => {
  await page.clock.setFixedTime('2026-12-19T12:00:00Z')
  await open(page, '/')
  await chip(page).click()
  await page.getByRole('option', { name: 'web-shop', exact: true }).click()
  await page.keyboard.press('Escape')
  const nameless: { at: MenuPage; text: string }[] = []
  let on = ''
  for (const at of filteredPages) {
    if (at.entry !== on) await toEntry(page, at.entry)
    on = at.entry
    if (at.view) await toView(page, at.view)
    await settle(page)
    await expect(chip(page), at.id).toHaveText('Repositoryweb-shop')
    const { text, repos } = await contentOf(page)
    const others = repos.filter((repo) => repo !== SHOP)
    expect.soft(others, `other repositories on ${at.id}`).toEqual([])
    if (repos.length === 0) nameless.push({ at, text })
  }
  for (const { at, text } of nameless) {
    await toPage(page, at)
    await settle(page)
    const whole = (await contentOf(page)).text
    expect.soft(whole, `${at.id} shows the same with and without the filter`).not.toBe(text)
  }
})

test('a page without the filter has a reason, and the reason has a page', () => {
  const ids = navPages.map(({ id }) => String(id))
  expect(Object.keys(without).filter((id) => !ids.includes(id))).toEqual([])
})

test('a repository picked on one page holds on the next one and on the way back, and so does Clear', async ({
  page,
}) => {
  await open(page, '/runs')
  await toEntry(page, 'Performance')
  await expect(chip(page)).toHaveText('RepositoryAll')
  await pick(page, 'web-shop')
  await expect(chip(page)).toHaveText('Repositoryweb-shop')
  await page.goBack()
  await expect(page).toHaveURL(/\/runs\?/)
  await expect(chip(page)).toHaveText('Repositoryweb-shop')
  await page.goForward()
  await filters(page).getByRole('button', { name: 'Clear' }).click()
  await expect(chip(page)).toHaveText('RepositoryAll')
  await page.goBack()
  await expect(page).toHaveURL(/\/runs\?/)
  await expect(chip(page)).toHaveText('RepositoryAll')
})

test('a page that shows one repository or all says All while several are picked, and one picked there replaces them', async ({
  page,
}) => {
  await open(page, '/queue', `var-repo=${SHOP}&var-repo=${VTC}`)
  await expect(chip(page)).toHaveText('RepositoryAll')
  await page.goto(`/runs?demo&var-repo=${SHOP}&var-repo=${VTC}`)
  await expect(chip(page)).toHaveText('Repositoryweb-shop +1')
  await toEntry(page, 'Performance')
  await expect(chip(page)).toHaveText('RepositoryAll')
  await pick(page, 'vtc')
  await expect(chip(page)).toHaveText('Repositoryvtc')
  expect(asked(page).getAll('var-repo')).toEqual([VTC])
})

test('the answer for the repository before is muted while the next one is on its way, and goes when that fails', async ({
  page,
}) => {
  const main = page.getByRole('main')
  const line = page.locator('.shell-top[data-fetching]')
  const body = main.locator('.page-body')
  const count = main.getByRole('tab', { name: 'Flaky' }).locator('.tab-count')
  const row = main.getByRole('row').nth(1)
  let answer = () => {}
  const held = new Promise<void>((go) => {
    answer = go
  })
  await page.route('**/demo/flaky/web-shop.json', async (route) => {
    await held
    await route.fulfill({ status: 502, json: { code: 'upstream', status: 502, title: 'Bad Gateway' } })
  })
  await open(page, '/tests/flaky', `var-repo=${VTC}`)
  await expect(line).toHaveCount(0)
  const before = await row.innerText()
  await pick(page, 'web-shop')
  await expect(chip(page)).toHaveText('Repositoryweb-shop')
  await expect(line).toHaveAttribute('data-fetching', 'choice')
  await expect(body).toHaveCSS('opacity', '0.5')
  await expect(count).toHaveCSS('opacity', '0.5')
  await expect(row).toHaveText(before, { useInnerText: true })
  answer()
  await expect(main.getByText('web-shop could not be read')).toBeVisible()
  await expect(main.getByRole('button', { name: 'Try again' })).toBeVisible()
  await expect(main.getByRole('row')).toHaveCount(0)
  await expect(line).toHaveCount(0)
  await expect(body).toHaveCSS('opacity', '1')
})

test('a question that changes by itself moves no line and mutes nothing', async ({ page }) => {
  await open(page, '/prs', 'refresh=5s')
  const rows = page.getByRole('main').getByRole('row')
  const before = await rows.count()
  await page.route('**/demo/fleet/docs-site/prs.json', () => {})
  const asked = page.waitForRequest('**/demo/fleet/docs-site/prs.json')
  await demoAnswer<{ repos: { repo: string; open_prs: number }[] }>(page, 'overview.json', (body) => ({
    ...body,
    repos: body.repos.map((r) => (r.repo === DOCS ? { ...r, open_prs: 1 } : r)),
  }))
  await asked
  await settle(page)
  await expect(rows).toHaveCount(before)
  await expect(page.locator('.shell-top[data-fetching]')).toHaveCount(0)
  await expect(page.locator('main > .page-body')).toHaveCSS('opacity', '1')
})

test('the tests are those of the repository that is picked, from one of their pages to the next', async ({
  page,
}) => {
  await open(page, '/tests?tab=tests')
  const rows = page.locator('#e2e-list tbody tr')
  await expect(rows).not.toHaveCount(0)
  const all = await rows.count()
  await pick(page, 'web-shop')
  await expect.poll(() => rows.count()).toBeLessThan(all)
  await toView(page, 'Flaky')
  await expect(page).toHaveURL(/\/tests\/flaky\?/)
  await expect(chip(page)).toHaveText('Repositoryweb-shop')
  await toEntry(page, 'Performance')
  await expect(chip(page)).toHaveText('Repositoryweb-shop')
})

test('a workflow holds from page to page, and is offered only where the page obeys it', async ({ page }) => {
  await open(page, '/trends', `var-repo=${MOBILE}`)
  await pick(page, 'release', 'Workflow')
  await expect(chip(page, 'Workflow')).toHaveText('Workflowrelease')
  await toView(page, 'Queue')
  await expect(page).toHaveURL(/\/queue\?/)
  await expect(chip(page, 'Workflow')).toHaveCount(0)
  await toView(page, 'What to change')
  await expect(chip(page, 'Workflow')).toHaveText('Workflowrelease')
  await toEntry(page, 'Failures')
  await expect(chip(page, 'Workflow')).toHaveText('Workflowrelease')
})

test('the money is that of the repository and the branch type that are picked', async ({ page }) => {
  const figure = (id: string) => page.locator(`#${id}`)
  const lists = page.getByRole('radiogroup', { name: 'Show the cost by' })
  await open(page, '/cost')
  const whole = await figure('cost-total').innerText()
  await expect(figure('cost-month')).toContainText('of $300.00')
  await pick(page, 'web-shop')
  await expect(figure('cost-month')).toContainText('of $25.00')
  await expect(figure('cost-total')).not.toHaveText(whole)
  await expect(lists.getByRole('radio', { name: 'Workflows' })).toBeChecked()
  await filters(page).getByRole('button', { name: 'Filters' }).click()
  const menu = page.getByRole('dialog', { name: 'Filters' })
  await menu.getByRole('button', { name: 'Branch type' }).click()
  await menu.getByRole('option', { name: 'Pull request' }).click()
  await page.keyboard.press('Escape')
  await expect(filters(page).getByRole('button', { name: 'Filters 1' })).toBeVisible()
  await expect(figure('cost-month')).toContainText('Expected')
  await expect(lists.getByRole('radio', { name: 'Budgets' })).toHaveCount(0)
})

test('the changes tried on one workflow go when another one is picked', async ({ page }) => {
  await open(page, '/tuning?tab=what-if&workflow=ci&edit=shards:e2e:4', `var-repo=${MOBILE}`)
  await expect(chip(page, 'Workflow')).toHaveText('Workflowci')
  expect(asked(page).getAll('edit')).toEqual(['shards:e2e:4'])
  await pick(page, 'release', 'Workflow')
  await expect(chip(page, 'Workflow')).toHaveText('Workflowrelease')
  expect(asked(page).has('edit')).toBe(false)
})
