import { expect, test, type Locator, type Page } from '@playwright/test'
import { open } from './open'

const topOf = async (part: Locator): Promise<number> => (await part.boundingBox())?.y ?? Number.NaN

/** How far under the top of the panel a place of Help stands, once nothing moves by itself any more. What follows a scroll never ends, so it does not count. */
const depthOf = async (page: Page, place: Locator): Promise<number> => {
  await page.waitForFunction(() =>
    document
      .getAnimations()
      .every((each) => each.timeline !== document.timeline || each.playState !== 'running'),
  )
  return (await topOf(place)) - (await topOf(page.getByRole('dialog').getByRole('tabpanel')))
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
  await open(page, '/prs')
  const menu = page.getByRole('button', { name: 'Open menu' })
  if (await menu.isVisible()) await menu.click()
  await page.getByRole('button', { name: /^Demo session/ }).click()
  await page.getByRole('menuitem', { name: 'Documentation' }).click()
  const row = page.locator('[id="guide-the-menu/pull-requests"]')
  await expect(row.locator(':focus')).toHaveText('Pull requests')
  expect(await depthOf(page, row)).toBeCloseTo(16, -1)
})
