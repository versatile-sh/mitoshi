import { join } from 'node:path'
import { expect, test } from '@playwright/test'

for (const n of [1, 2, 3, 4]) {
  test(`shows the title, visit ${n}`, async ({ page }) => {
    await page.goto(`file://${join(__dirname, '..', 'page.html')}`)
    await expect(page).toHaveTitle('Shop')
  })
}
