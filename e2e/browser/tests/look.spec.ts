import { join } from 'node:path'
import { env } from 'node:process'
import { expect, test } from '@playwright/test'

test('keeps the look of the page @visual', async ({ page }) => {
  await page.goto(`file://${join(__dirname, '..', 'page.html')}?box=${env.BOX ?? 'seagreen'}`)
  await expect(page).toHaveScreenshot('page.png', { timeout: 2000 })
})
