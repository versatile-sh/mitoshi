import { expect, test, type Locator, type Page } from '@playwright/test'
import { placeOf as placeIn } from '../src/app/address'
import { panels } from '../src/features/board/catalog'
import { demoAnswer } from './demoAnswer'
import { open, placeOf, seed, settle } from './open'

const DASHBOARD = '/?tab=dashboard'
const TEAM_STATUS = `${DASHBOARD}&board=shared.team-status`
const DESKTOPS = ['1280x720', '1440x900']
const PHONE = '390x844'

type Box = { x: number; y: number; width: number; height: number }

const boxOf = async (at: Locator): Promise<Box> => {
  const found = await at.boundingBox()
  if (!found) throw new Error(`${at} is not on screen`)
  return found
}

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })

const tab = (page: Page, name: string) => page.getByRole('tab', { name, exact: true })

const openList = async (page: Page, name: string) => {
  await tab(page, name).click()
  await expect(page.getByRole('dialog', { name: 'Dashboards' })).toBeVisible()
}

const paneOf = (page: Page, title: string) =>
  page.locator('.board-pane').filter({
    has: page.locator('.cell-title, .stat-title, .board-bar-title', { hasText: new RegExp(`^${title}$`) }),
  })

const said = (page: Page, words: string) => expect(page.getByText(words, { exact: true })).toBeAttached()

const edit = async (page: Page) => {
  await open(page, DASHBOARD)
  await button(page, 'Edit').click()
  await expect(button(page, 'Failure rate')).toBeVisible()
}

const drag = async (page: Page, from: { x: number; y: number }, to: { x: number; y: number }) => {
  await page.mouse.move(from.x, from.y)
  await page.mouse.down()
  await page.mouse.move(from.x + 12, from.y + 12, { steps: 3 })
  await page.mouse.move(to.x, to.y, { steps: 12 })
}

const addFromGallery = async (page: Page, title: string) => {
  const gallery = page.getByRole('dialog', { name: 'Add a panel' })
  await gallery.getByRole('searchbox', { name: 'Search the panels' }).fill(title)
  await gallery.getByRole('button', { name: `Add ${title}`, exact: true }).click()
  await gallery.getByRole('button', { name: 'Done' }).click()
}

const copied = async (page: Page, item: string) => {
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write'])
  await page.getByRole('menuitem', { name: item, exact: true }).click()
  await expect(page.getByRole('menuitem', { name: 'Copied' })).toBeVisible()
  return page.evaluate(() => navigator.clipboard.readText())
}

const COSTS = {
  id: 'costs',
  name: 'Costs',
  root: {
    dir: 'row',
    size: 1,
    parts: [
      { id: 'cost', panel: 'cost', size: 0.5 },
      { id: 'wait', panel: 'wait', size: 0.5 },
    ],
  },
}

const withCosts = (page: Page) =>
  seed(page, 'dark', {
    'mitoshi-workspace': JSON.stringify({ org: '', favourites: [], boards: { list: [COSTS] } }),
  })

/** Puts dashboards into the browser once, so the next page finds what became of them. */
const keepOnce = async (page: Page, list: readonly unknown[]) => {
  await open(page, DASHBOARD)
  await page.evaluate(
    (kept) => localStorage.setItem('mitoshi-workspace', kept),
    JSON.stringify({ org: '', favourites: [], boards: { list } }),
  )
}

test.beforeEach(({ page }) => seed(page, 'dark'))

test('a dashboard fills the window, so the page has nothing to scroll', async ({ page }, info) => {
  test.skip(['1024x768', PHONE].includes(info.project.name), 'under 52rem of width it is one column')
  await open(page, DASHBOARD)
  const seen = await page.evaluate(() => {
    const content = document.querySelector('#content')
    const board = document.querySelector('.board')
    if (!content || !board) throw new Error('there is no dashboard')
    const { bottom, width, height } = board.getBoundingClientRect()
    const areas = [...board.querySelectorAll(':scope > .board-pane')].map((pane) => {
      const box = pane.getBoundingClientRect()
      return box.width * box.height
    })
    return {
      toScroll: content.scrollHeight - content.clientHeight,
      underIt: Math.abs(innerHeight - bottom),
      covered: areas.reduce((sum, area) => sum + area, 0) / (width * height),
    }
  })
  expect(seen.toScroll).toBeLessThanOrEqual(1)
  expect(seen.underIt).toBeLessThanOrEqual(1)
  expect(seen.covered).toBeCloseTo(1, 1)
})

test.describe('on a desktop', () => {
  test.beforeEach(({}, info) => {
    test.skip(!DESKTOPS.includes(info.project.name), 'two desktop sizes are enough')
  })

  test('the line between two panels shares their room anew, and stays there', async ({ page }) => {
    await open(page, DASHBOARD)
    const left = paneOf(page, 'Failure rate')
    const right = paneOf(page, 'Usual waiting time')
    const [leftBefore, rightBefore] = [await boxOf(left), await boxOf(right)]
    const line = { x: rightBefore.x, y: leftBefore.y + leftBefore.height / 2 }
    await page.mouse.move(line.x, line.y)
    await page.mouse.down()
    await page.mouse.move(line.x + 90, line.y, { steps: 9 })
    await page.mouse.up()
    const [leftAfter, rightAfter] = [await boxOf(left), await boxOf(right)]
    expect(leftAfter.width - leftBefore.width).toBeGreaterThan(80)
    expect(leftAfter.width + rightAfter.width).toBeCloseTo(leftBefore.width + rightBefore.width, 0)
    await page.reload()
    await settle(page)
    expect((await boxOf(left)).width).toBeCloseTo(leftAfter.width, 0)
  })

  test('a row of figures is as high as they need, until its line is pulled', async ({ page }) => {
    await open(page, DASHBOARD)
    const figure = paneOf(page, 'Estimated cost')
    const list = paneOf(page, 'Needs attention')
    const usual = await boxOf(figure)
    expect(usual.height).toBeLessThan(110)
    const line = { x: usual.x + usual.width / 2, y: usual.y + usual.height }
    await page.mouse.move(line.x, line.y)
    await page.mouse.down()
    await page.mouse.move(line.x, line.y + 80, { steps: 8 })
    await page.mouse.up()
    expect((await boxOf(figure)).height).toBeGreaterThan(usual.height + 60)
    await page.reload()
    await settle(page)
    const higher = await boxOf(figure)
    expect(higher.height).toBeGreaterThan(usual.height + 60)
    await page.mouse.dblclick(line.x, higher.y + higher.height)
    await expect.poll(() => boxOf(figure)).toEqual(usual)
    expect((await boxOf(list)).y).toBeCloseTo(usual.y + usual.height, -1)
  })

  test('a list that goes on fades at its lower end, until its last row is there', async ({ page }) => {
    await open(page, DASHBOARD)
    const list = paneOf(page, 'Needs attention').locator('.cell')
    const fade = () => list.evaluate((cell) => Number(getComputedStyle(cell, '::after').opacity))
    await expect.poll(fade).toBe(1)
    await list.locator('.cell-body').evaluate((body) => body.scrollTo(0, body.scrollHeight))
    await expect.poll(fade).toBe(0)
  })

  test('a panel covers the others until Escape', async ({ page }) => {
    await open(page, DASHBOARD)
    const pane = paneOf(page, 'Needs attention')
    const before = await boxOf(pane)
    const board = await boxOf(page.locator('.board'))
    await pane.hover()
    await button(page, 'Maximise Needs attention').click()
    await expect.poll(() => boxOf(pane)).toEqual(board)
    await page.keyboard.press('Escape')
    await expect.poll(() => boxOf(pane)).toEqual(before)
  })

  test('a panel that is dragged stands where its mark was, also after a reload', async ({ page }) => {
    await open(page, DASHBOARD)
    const pane = paneOf(page, 'Failure rate')
    const before = await boxOf(pane)
    await button(page, 'Edit').click()
    await expect(button(page, 'Failure rate')).toBeVisible()
    expect(await boxOf(pane)).toEqual(before)
    const onto = await boxOf(paneOf(page, 'Estimated cost'))
    await drag(
      page,
      { x: before.x + 60, y: before.y + 20 },
      { x: onto.x + onto.width * 0.8, y: onto.y + onto.height / 2 },
    )
    const mark = page.locator('.board-mark')
    await expect(mark).toHaveAttribute('data-shown', '')
    expect((await boxOf(mark)).x).toBeGreaterThan(onto.x)
    await page.mouse.up()
    await said(page, 'Failure rate moved right of Estimated cost')
    await button(page, 'Save').click()
    await expect(button(page, 'Edit')).toBeVisible()
    const saved = await boxOf(pane)
    expect(saved.x).toBeGreaterThan((await boxOf(paneOf(page, 'Estimated cost'))).x)
    await page.reload()
    await settle(page)
    expect(await boxOf(pane)).toEqual(saved)
  })

  test('the picture of a panel that is dragged never leaves the board', async ({ page }) => {
    await edit(page)
    const board = await boxOf(page.locator('.board'))
    const from = await boxOf(paneOf(page, 'Needs attention'))
    await drag(
      page,
      { x: from.x + 60, y: from.y + 20 },
      { x: board.x + board.width - 4, y: board.y + board.height - 4 },
    )
    const picture = await boxOf(page.locator('.board-pane[data-lifted]'))
    expect(picture.x + picture.width).toBeLessThanOrEqual(board.x + board.width + 1)
    expect(picture.y + picture.height).toBeLessThanOrEqual(board.y + board.height + 1)
    await page.keyboard.press('Escape')
    await page.mouse.up()
    await expect(page.locator('.board-pane[data-lifted]')).toHaveCount(0)
  })

  test('the keyboard alone moves a panel, resizes it and takes both back', async ({ page }) => {
    await edit(page)
    const pane = paneOf(page, 'Failure rate')
    const grip = button(page, 'Failure rate')
    const before = await boxOf(pane)
    await grip.focus()
    await page.keyboard.press('ArrowRight')
    await said(page, 'Failure rate moved right of Usual waiting time')
    await expect.poll(async () => (await boxOf(pane)).x).toBeGreaterThan(before.x + 100)
    const moved = await boxOf(pane)
    await page.keyboard.press('Shift+ArrowRight')
    await expect.poll(async () => (await boxOf(pane)).width).toBeGreaterThan(moved.width + 10)
    await expect(grip).toBeFocused()
    await page.keyboard.press('Control+z')
    await page.keyboard.press('Control+z')
    await expect.poll(() => boxOf(pane)).toEqual(before)
    await button(page, 'Cancel').click()
    await expect(button(page, 'Edit')).toBeVisible()
  })

  test('a panel from the gallery stands on the dashboard', async ({ page }) => {
    await edit(page)
    await button(page, 'Add a panel').click()
    const gallery = page.getByRole('dialog', { name: 'Add a panel' })
    const pictures = gallery.locator('.gallery-view')
    await expect(pictures.first().locator('.stat-value')).toContainText('%')
    await expect(pictures.locator('.cell-head, .stat-head')).toHaveCount(0)
    await expect(pictures.locator(':is(.btn, .segmented, .ch-rank-tick, input):visible')).toHaveCount(0)
    await addFromGallery(page, 'Deploys by day')
    await button(page, 'Save').click()
    await expect(paneOf(page, 'Deploys by day')).toBeVisible()
  })

  test('a dashboard of one’s own has a name and an address, comes back, and leaves the default as it was', async ({
    page,
  }) => {
    await open(page, DASHBOARD)
    const usual = await page.locator('.board-pane').count()
    await openList(page, 'Dashboard')
    await page.getByRole('menuitem', { name: 'New dashboard' }).click()
    await expect(page.getByRole('textbox', { name: 'Name' })).toBeFocused()
    await page.keyboard.type('Release week')
    await page.keyboard.press('Enter')
    await expect(page.getByText('Release week has no panel yet')).toBeVisible()
    await page.locator('.board-empty').getByRole('button', { name: 'Add a panel' }).click()
    await addFromGallery(page, 'Deploys by day')
    await button(page, 'Save').click()
    await expect.poll(() => placeOf(page)).toBe(`${DASHBOARD}&board=release-week`)
    await open(page, DASHBOARD)
    await expect.poll(() => placeOf(page)).toBe(`${DASHBOARD}&board=release-week`)
    await expect(page.locator('.board-pane')).toHaveCount(1)
    await expect(paneOf(page, 'Deploys by day')).toBeVisible()
    await openList(page, 'Release week')
    await page.getByRole('menuitem', { name: /^Dashboard/ }).click()
    await expect(page.locator('.board-pane')).toHaveCount(usual)
    await expect(tab(page, 'Dashboard')).toBeFocused()
    await page.goBack()
    await expect(paneOf(page, 'Deploys by day')).toBeVisible()
  })

  test('a change that was not saved is still there after another page and a reload', async ({ page }) => {
    await edit(page)
    const usual = await page.locator('.board-pane').count()
    await button(page, 'Add a panel').click()
    await addFromGallery(page, 'Deploys by day')
    await tab(page, 'Trends').click()
    await expect.poll(() => placeOf(page)).toBe('/?tab=trends')
    await page.reload()
    await settle(page)
    await tab(page, 'Dashboard').click()
    await expect(paneOf(page, 'Deploys by day')).toBeVisible()
    await openList(page, 'Dashboard')
    await expect(page.getByRole('menuitem', { name: /^Dashboard/ })).toContainText('not saved')
    await page.keyboard.press('Escape')
    await button(page, 'Cancel').click()
    await button(page, 'Discard?').click()
    await expect(page.locator('.board-pane')).toHaveCount(usual)
    await expect(paneOf(page, 'Deploys by day')).toHaveCount(0)
  })

  test('another name keeps the address, and Delete asks with the name', async ({ page }) => {
    const root = { id: 'cost', panel: 'cost', size: 1 }
    await keepOnce(page, [{ id: 'release-week', name: 'Release week', root }])
    await open(page, `${DASHBOARD}&board=release-week`)
    await openList(page, 'Release week')
    await page.getByRole('menuitem', { name: 'Rename' }).click()
    await page.getByRole('textbox', { name: 'Name' }).fill('Costs of the release')
    await page.keyboard.press('Enter')
    await expect(tab(page, 'Costs of the release')).toBeFocused()
    expect(await placeOf(page)).toBe(`${DASHBOARD}&board=release-week`)
    await openList(page, 'Costs of the release')
    await page.getByRole('menuitem', { name: 'Delete' }).click()
    const question = page.getByRole('group', { name: 'Delete Costs of the release?' })
    await expect(question.getByRole('button', { name: 'Keep it' })).toBeFocused()
    await question.getByRole('button', { name: 'Keep it' }).click()
    await page.getByRole('menuitem', { name: 'Delete' }).click()
    await question.getByRole('button', { name: 'Delete' }).click()
    await open(page, `${DASHBOARD}&board=release-week`)
    await expect(page.getByText('There is no dashboard “release-week” here')).toBeVisible()
    await page.getByRole('link', { name: 'Open the default dashboard' }).click()
    await expect(page.locator('.board-pane').first()).toBeVisible()
  })

  test('a dashboard that everybody sees is saved for all of them', async ({ page }) => {
    await open(page, TEAM_STATUS)
    await expect(tab(page, 'Team status')).toBeVisible()
    const before = await page.locator('.board-pane').count()
    await button(page, 'Edit').click()
    await button(page, 'Failure rate').press('Delete')
    await button(page, 'Save for all').click()
    await expect(button(page, 'Edit')).toBeFocused()
    await expect(page.locator('.board-pane')).toHaveCount(before - 1)
    await openList(page, 'Team status')
    const shared = page.getByRole('group', { name: 'Shared with everybody' })
    await expect(shared.getByRole('menuitem')).toHaveText(['Release day', 'Team status'])
  })

  test('sharing moves a dashboard of one’s own to everybody, and back', async ({ page }) => {
    const list = [{ id: 'costs', name: 'Costs', root: { id: 'cost', panel: 'cost', size: 1 } }]
    await seed(page, 'dark', {
      'mitoshi-workspace': JSON.stringify({ org: '', favourites: [], boards: { list } }),
    })
    await open(page, `${DASHBOARD}&board=costs`)
    await openList(page, 'Costs')
    await expect(page.getByRole('group', { name: 'Mine' }).getByRole('menuitem')).toHaveText(['Costs'])
    await page.getByRole('menuitem', { name: 'Share with everybody' }).click()
    await expect(page.getByRole('textbox', { name: 'Name' })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect.poll(() => placeOf(page)).toBe(`${DASHBOARD}&board=shared.costs`)
    await openList(page, 'Costs')
    await expect(page.getByRole('group', { name: 'Mine' })).toHaveCount(0)
    await page.getByRole('menuitem', { name: 'Stop sharing' }).click()
    const question = page.getByRole('group', { name: 'Stop sharing Costs?' })
    await expect(question.getByRole('button', { name: 'Keep it' })).toBeFocused()
    await question.getByRole('button', { name: 'Stop sharing' }).click()
    await expect.poll(() => placeOf(page)).toBe(`${DASHBOARD}&board=costs`)
    await expect(tab(page, 'Costs')).toBeFocused()
    await expect(paneOf(page, 'Estimated cost')).toBeVisible()
  })

  test('whoever may not change a shared dashboard edits a copy of it', async ({ page }) => {
    await demoAnswer<{ list: unknown }>(page, 'dashboards.json', ({ list }) => ({ can_share: false, list }))
    await open(page, TEAM_STATUS)
    await button(page, 'Edit a copy').click()
    await expect.poll(() => placeOf(page)).toBe(`${DASHBOARD}&board=copy-of-team-status`)
    await expect(button(page, 'Save')).toBeVisible()
    await button(page, 'Cancel').click()
    await expect.poll(() => placeOf(page)).toBe(TEAM_STATUS)
    await expect(button(page, 'Edit a copy')).toBeFocused()
    await openList(page, 'Team status')
    for (const name of ['Rename', 'Stop sharing', 'Delete'])
      await expect(page.getByRole('menuitem', { name })).toHaveCount(0)
  })

  test('a link brings a dashboard to somebody else, who can edit a copy of it', async ({ page, browser }) => {
    await withCosts(page)
    await open(page, `${DASHBOARD}&board=costs`)
    await openList(page, 'Costs')
    const link = new URL(await copied(page, 'Copy link'))
    expect(link.searchParams.get('layout')).toBe('r2*500*cost*500*wait')
    const reader = await browser.newPage({ viewport: page.viewportSize() })
    await seed(reader, 'dark')
    const place = placeIn(`${link.pathname}${link.search}`)
    await open(reader, place)
    await expect(tab(reader, 'Costs')).toBeVisible()
    await expect(paneOf(reader, 'Estimated cost')).toBeVisible()
    await expect(reader.locator('.board-pane')).toHaveCount(2)
    await openList(reader, 'Costs')
    await expect(reader.getByRole('menuitem', { name: /^Costs/ })).toContainText('from a link')
    await reader.keyboard.press('Escape')
    await button(reader, 'Edit a copy').click()
    await expect.poll(() => placeOf(reader)).toBe(`${DASHBOARD}&board=costs`)
    await button(reader, 'Cancel').click()
    await expect.poll(() => placeOf(reader)).toBe(place)
    await button(reader, 'Edit a copy').click()
    await button(reader, 'Save').click()
    await expect(button(reader, 'Edit')).toBeVisible()
    await open(reader, DASHBOARD)
    await expect(tab(reader, 'Costs')).toBeVisible()
    await expect(reader.locator('.board-pane')).toHaveCount(2)
    await reader.close()
  })

  test('a link that is cut short says so and leads to the default dashboard', async ({ page }) => {
    await open(page, `${DASHBOARD}&layout=r2*500*cost&title=Costs`)
    await expect(page.getByText('This link brings no dashboard')).toBeVisible()
    await page.getByRole('link', { name: 'Open the default dashboard' }).click()
    await expect(paneOf(page, 'Failure rate')).toBeVisible()
  })

  test('a dashboard is written as the configuration that gives it to everybody', async ({ page }) => {
    await withCosts(page)
    await open(page, `${DASHBOARD}&board=costs`)
    await openList(page, 'Costs')
    expect(await copied(page, 'Copy as configuration')).toBe(
      [
        'dashboard:',
        '  panels:',
        '    - { id: cost, type: cost, span: 6 }',
        '    - { id: wait, type: wait, span: 6 }',
        '',
      ].join('\n'),
    )
  })

  test('the keyboard alone opens the list of the dashboards and leaves it', async ({ page }) => {
    await open(page, DASHBOARD)
    await tab(page, 'Dashboard').focus()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('menuitem', { name: /^Dashboard/ })).toBeFocused()
    for (const name of ['Release day', 'Team status', 'New dashboard']) {
      await page.keyboard.press('ArrowDown')
      await expect(page.getByRole('menuitem', { name })).toBeFocused()
    }
    await page.keyboard.press('Escape')
    await expect(page.getByRole('dialog', { name: 'Dashboards' })).toHaveCount(0)
    await expect(tab(page, 'Dashboard')).toBeFocused()
    await page.keyboard.press('ArrowLeft')
    await expect(tab(page, 'Breakdown')).toBeFocused()
  })
})

test('a phone puts the panels below each other and moves them with buttons', async ({ page }, info) => {
  test.skip(info.project.name !== PHONE, 'only a phone has no room beside a panel')
  await edit(page)
  const first = paneOf(page, 'Needs attention')
  const second = paneOf(page, 'Slowest workflows')
  expect((await boxOf(first)).y).toBeLessThan((await boxOf(second)).y)
  await button(page, 'Move Needs attention down').click()
  await expect.poll(async () => (await boxOf(first)).y > (await boxOf(second)).y).toBe(true)
  await button(page, 'Save').click()
  await expect(button(page, 'Edit')).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
})

const COLUMNS = 4
const ON_ONE = 12

const inParts = <T>(all: readonly T[], size: number): T[][] =>
  Array.from({ length: Math.ceil(all.length / size) }, (_, i) => all.slice(i * size, (i + 1) * size))

const row = (ids: readonly string[], size: number) => ({
  dir: 'row',
  size,
  parts: ids.map((id) => ({ id, panel: id, size: 1 / ids.length })),
})

const boardOf = (ids: readonly string[]) => {
  const rows = inParts(ids, COLUMNS)
  return { dir: 'column', size: 1, parts: rows.map((r) => row(r, 1 / rows.length)) }
}

for (const [i, ids] of inParts(Object.keys(panels), ON_ONE).entries())
  test(`every panel of the gallery fills its place, board ${i + 1}`, async ({ page }, info) => {
    test.skip(!DESKTOPS.includes(info.project.name), 'a panel knows only the size of its place')
    const list = [{ id: 'default', name: 'Default', root: boardOf(ids) }]
    await seed(page, 'dark', {
      'mitoshi-workspace': JSON.stringify({ org: '', favourites: [], boards: { open: 'default', list } }),
    })
    await open(page, DASHBOARD)
    const wrong = () =>
      page.locator('.board-pane').evaluateAll((panes) =>
        panes.flatMap((pane, at) => {
          const place = pane.getBoundingClientRect()
          const drawn = [...pane.querySelectorAll('.cell, .stat')].filter(
            (e) => e.getClientRects().length > 0,
          )
          const box = drawn[0]?.getBoundingClientRect()
          const fills =
            drawn.length === 1 &&
            box !== undefined &&
            Math.abs(box.width - place.width) < 2 &&
            Math.abs(box.height - place.height) < 2
          return fills && !pane.querySelector('.error-state') ? [] : [at]
        }),
      )
    await expect(page.locator('.board-pane')).toHaveCount(ids.length)
    await expect.poll(async () => (await wrong()).map((at) => ids[at])).toEqual([])
  })
