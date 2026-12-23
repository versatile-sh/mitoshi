import { expect, test, type Page } from '@playwright/test'

const open = async (page: Page) => {
  await page.goto('/?demo')
  await page.waitForLoadState('networkidle')
}

test.describe('lazy popover focus', () => {
  test.beforeEach(({}, info) => {
    test.skip(info.project.name !== '1280x720', 'one desktop size is enough for a focus check')
  })

  test('moves the focus into the list on the first keyboard open, as on every later one', async ({
    page,
  }) => {
    await open(page)
    const trigger = page.getByRole('button', { name: 'Time range' })
    await trigger.focus()
    await page.keyboard.press('Enter')
    await expect(page.locator('.list-option').first()).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(trigger).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page.locator('.list-option').first()).toBeFocused()
  })

  test('opens a lazy panel menu once from the keyboard, with focus on its first item', async ({ page }) => {
    await open(page)
    const trigger = page.getByRole('button', { name: /^Menu of / }).first()
    await trigger.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('menuitem').first()).toBeFocused()
    await expect(page.getByRole('menuitem')).toHaveCount(4)
  })

  test('opens on a mouse click that arrives before the chunk does', async ({ page }) => {
    await open(page)
    await page.getByRole('button', { name: 'Time range' }).click()
    await expect(page.locator('.list-option').first()).toBeVisible()
  })
})
