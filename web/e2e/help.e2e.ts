import { expect, test, type Locator, type Page } from '@playwright/test'
import { open } from './open'

const LOW_WINDOW = 460

const topOf = async (part: Locator): Promise<number> => (await part.boundingBox())?.y ?? Number.NaN

const textOf = (page: Page): Locator => page.getByRole('dialog').getByRole('tabpanel')

/** How far under the top of the panel a place of Help stands, once nothing moves by itself any more. What follows a scroll never ends, so it does not count. */
const depthOf = async (page: Page, place: Locator): Promise<number> => {
  await page.waitForFunction(() =>
    document
      .getAnimations()
      .every((each) => each.timeline !== document.timeline || each.playState !== 'running'),
  )
  return (await topOf(place)) - (await topOf(textOf(page)))
}

/** Opens Help from the menu, at the guide of the page. */
const openGuide = async (page: Page, path: string): Promise<void> => {
  await open(page, path)
  const menu = page.getByRole('button', { name: 'Open menu' })
  if (await menu.isVisible()) await menu.click()
  await page.getByRole('button', { name: /^Demo session/ }).click()
  await page.getByRole('menuitem', { name: 'Documentation' }).click()
}

test('a link to a chapter opens it under the bar of the guide and gives it the focus', async ({ page }) => {
  await open(page, '/setup?token=abc')
  await page.getByRole('button', { name: 'Continue' }).click()
  await page.getByRole('link', { name: 'What each right is for' }).click()
  const chapter = page.getByRole('heading', { name: 'The rights of the App' })
  await expect(chapter).toBeFocused()
  expect(await depthOf(page, chapter)).toBeCloseTo(16, -1)
})

test('a guide that opens at a text longer than the window shows the start of it', async ({ page }) => {
  await page.setViewportSize({ width: page.viewportSize()?.width ?? 0, height: LOW_WINDOW })
  await openGuide(page, '/prs')
  const row = page.locator('[id="guide-the-menu/pull-requests"]')
  await expect(row.locator(':focus')).toHaveText('Pull requests')
  expect(await depthOf(page, row)).toBeCloseTo(16, -1)
})

test('a press on the text of a guide leaves it where it is', async ({ page }) => {
  await openGuide(page, '/')
  const chapter = page.locator('#guide-home')
  const depth = await depthOf(page, chapter)
  await textOf(page).getByText('A tab for each question.').click()
  await expect(textOf(page)).toBeFocused()
  expect(await depthOf(page, chapter)).toBe(depth)
})

for (const { press, delay } of [
  { press: 'a short', delay: 0 },
  { press: 'a long', delay: 150 },
])
  test(`${press} press on a link at the lower edge of a guide follows it`, async ({ page }) => {
    await openGuide(page, '/')
    const link = textOf(page).getByRole('link', { name: 'The dashboard' }).last()
    await link.evaluate((el) => {
      const text = el.closest('[role="tabpanel"]')
      if (text) text.scrollTop += el.getBoundingClientRect().bottom + 2 - text.getBoundingClientRect().bottom
    })
    await link.click({ delay })
    const chapter = page.getByRole('heading', { name: 'The dashboard', exact: true })
    await expect(chapter).toBeFocused()
    expect(await depthOf(page, chapter)).toBeCloseTo(16, -1)
  })
