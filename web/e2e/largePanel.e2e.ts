import { expect, test, type Page } from '@playwright/test'
import { open, seed } from './open'

const TRENDS = '#/r/versatile-sh/web-shop/trends'

const NAME = 'Run duration'
const OTHER = 'Runs by result'

/** Half a pixel of rounding on every side. */
const NEAR = 1

const panel = (page: Page, name: string) =>
  page.locator('#content .cell').filter({ has: page.getByRole('heading', { name, exact: true }) })

const menuOf = (page: Page, name: string) =>
  page.getByRole('button', { name: `Menu of ${name}`, exact: true })

const maximise = async (page: Page) => {
  await menuOf(page, NAME).click()
  await page.getByRole('menuitem', { name: 'Maximise', exact: true }).click()
}

const fillsThePage = async (page: Page) => {
  await expect(panel(page, OTHER)).toBeHidden()
  const [own, room] = await Promise.all([
    panel(page, NAME).boundingBox(),
    page.locator('#content .page').boundingBox(),
  ])
  if (!own || !room) throw new Error('the panel or the page has no box')
  expect(Math.abs(own.x - room.x)).toBeLessThanOrEqual(NEAR)
  expect(Math.abs(own.width - room.width)).toBeLessThanOrEqual(NEAR)
  expect(Math.abs(own.y + own.height - (room.y + room.height))).toBeLessThanOrEqual(NEAR)
  expect(own.height).toBeGreaterThan(room.height * 0.8)
}

test.describe('a maximised panel', () => {
  test.beforeEach(async ({ page }, info) => {
    test.skip(!['1440x900', '390x844'].includes(info.project.name), 'a wide and a narrow window are enough')
    await seed(page, 'dark')
    await open(page, TRENDS)
  })

  test('has the whole page, and Escape puts it back with the focus where it was', async ({ page }) => {
    const before = await panel(page, NAME).boundingBox()
    await maximise(page)
    await fillsThePage(page)
    await expect(page).toHaveURL(/[?&]viewPanel=/)
    await page.keyboard.press('Escape')
    await expect(panel(page, OTHER)).toBeVisible()
    await expect(page).not.toHaveURL(/viewPanel=/)
    await expect(menuOf(page, NAME)).toBeFocused()
    expect(await panel(page, NAME).boundingBox()).toEqual(before)
  })

  test('keeps the page after a reload, and its own button puts it back', async ({ page }) => {
    await maximise(page)
    await page.reload()
    await fillsThePage(page)
    await panel(page, NAME).getByRole('button', { name: 'Restore', exact: true }).click()
    await expect(panel(page, OTHER)).toBeVisible()
  })

  test('stays when Escape closes the menu over it', async ({ page }) => {
    await maximise(page)
    await menuOf(page, NAME).click()
    await expect(page.getByRole('menuitem', { name: 'Restore', exact: true })).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('menuitem')).toHaveCount(0)
    await fillsThePage(page)
  })
})
