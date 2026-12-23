import { expect, test, type Locator, type Page } from '@playwright/test'
import { panels } from '../src/features/board/catalog'
import { open, seed, settle } from './open'

const DASHBOARD = '/?tab=dashboard'
const DESKTOP = '1440x900'
const PHONE = '390x844'

type Box = { x: number; y: number; width: number; height: number }

const boxOf = async (at: Locator): Promise<Box> => {
  const found = await at.boundingBox()
  if (!found) throw new Error(`${at} is not on screen`)
  return found
}

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })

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
    test.skip(info.project.name !== DESKTOP, 'one desktop size is enough')
  })

  test('the line between two panels shares their room anew, and stays there', async ({ page }) => {
    await open(page, DASHBOARD)
    const left = paneOf(page, 'Failure rate')
    const right = paneOf(page, 'Median queue wait')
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
    await said(page, 'Failure rate moved right of Median queue wait')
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
    await gallery.getByRole('searchbox', { name: 'Search the panels' }).fill('deploys by day')
    await gallery.getByRole('button', { name: 'Add Deploys by day', exact: true }).click()
    await gallery.getByRole('button', { name: 'Done' }).click()
    await button(page, 'Save').click()
    await expect(paneOf(page, 'Deploys by day')).toBeVisible()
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
    test.skip(info.project.name !== DESKTOP, 'one size is enough: a panel knows only the size of its place')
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
