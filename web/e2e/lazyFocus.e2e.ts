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

  test('adds no rule to the page at a first opening, which would lay out every element again', async ({
    page,
  }) => {
    await page.addInitScript(() => {
      const write = Reflect.get(CSSStyleSheet.prototype, 'replaceSync')
      const seen = { rules: 0 }
      Reflect.set(globalThis, 'seen', seen)
      Reflect.set(CSSStyleSheet.prototype, 'replaceSync', function (this: CSSStyleSheet, css: string) {
        seen.rules += 1
        return write.call(this, css)
      })
    })
    await open(page)
    const rules = () => page.evaluate(() => Reflect.get(globalThis, 'seen').rules)
    const atStart = await rules()
    await page.getByRole('button', { name: 'Time range' }).click()
    await expect(page.locator('.list-option').first()).toBeVisible()
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: 'Filters', exact: true }).click()
    await expect(page.getByRole('dialog').first()).toBeVisible()
    await page.keyboard.press('Escape')
    await page
      .getByRole('button', { name: /^Menu of / })
      .first()
      .click()
    await expect(page.getByRole('menuitem').first()).toBeVisible()
    await page.keyboard.press('Escape')
    await page.locator('#help-button').click()
    await expect(page.getByRole('dialog', { name: 'Help' })).toBeVisible()
    await page.keyboard.press('Escape')
    await page.keyboard.press('Control+k')
    await expect(page.getByRole('dialog').getByRole('combobox')).toBeVisible()
    expect(atStart).toBeGreaterThan(0)
    expect(await rules()).toBe(atStart)
  })

  test('goes back to its button inside a drawer, which holds the focus that is lost', async ({ page }) => {
    await open(page)
    await page.locator('#help-button').click()
    const help = page.getByRole('dialog', { name: 'Help' })
    await help.getByRole('tab', { name: 'Guide' }).click()
    const guides = help.getByRole('button', { name: /^Guide: / })
    await guides.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByPlaceholder('Find a guide')).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(guides).toBeFocused()
  })

  test('opens on a click whose button moves while the chunk is on its way', async ({ page }) => {
    await page.route(/\/assets\/Popover-[^/]*\.js$/, async (route) => {
      await page.waitForTimeout(500)
      await route.continue()
    })
    await open(page)
    const account = page.getByRole('button', { name: /Demo session/ })
    await account.click()
    await page.evaluate(() => document.querySelector('.side-account')?.before(document.createElement('div')))
    await expect(page.getByRole('menuitem', { name: 'Documentation' })).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(account).toBeFocused()
  })
})
