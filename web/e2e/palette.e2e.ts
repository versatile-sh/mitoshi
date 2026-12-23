import { expect, test, type Page } from '@playwright/test'

const labels = (page: Page) => page.locator('[data-slot="palette-label"]').allTextContents()

const openPalette = async (page: Page) => {
  await page.goto('/?demo')
  await page.waitForLoadState('networkidle')
  await page.keyboard.press('Control+k')
  const input = page.getByRole('combobox', { name: 'Command palette' })
  await input.waitFor()
  return input
}

test.describe('command palette', () => {
  test.beforeEach(({}, info) => {
    test.skip(info.project.name !== '1280x720', 'one desktop size is enough for a results check')
  })

  test('lists the rows of the final query, however the query was typed', async ({ page }) => {
    const input = await openPalette(page)
    for (const query of ['settings', 'cost', 'fail']) {
      await input.fill('')
      await input.fill(query)
      await expect.poll(() => labels(page).then((l) => l.length)).toBeGreaterThan(0)
      await page.waitForTimeout(400)
      const wanted = await labels(page)
      await input.fill('')
      await page.keyboard.type(query, { delay: 20 })
      await expect.poll(() => labels(page)).toEqual(wanted)
    }
  })

  test('narrows the list while the query grows, with no row left over from a shorter one', async ({
    page,
  }) => {
    const input = await openPalette(page)
    await page.keyboard.type('settings', { delay: 20 })
    await expect.poll(() => labels(page)).toEqual(['Settings'])
    await expect(input).toHaveValue('settings')
  })
})
