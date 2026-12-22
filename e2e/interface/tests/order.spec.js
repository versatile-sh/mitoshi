const { expect, test } = require('../interface-fixture')

test.describe('an order', () => {
  test('is paid', async ({ page }) => {
    await page.goto('/orders/7')
    await page.getByRole('button', { name: 'Pay' }).click()
    await expect(page.getByRole('button', { name: 'Paid' })).toBeVisible()
  })

  test('is rated', async ({ page }) => {
    await page.goto('/orders/1042')
    await page.frameLocator('iframe').getByRole('button').click()
    await expect(page.frameLocator('iframe').getByRole('button')).toHaveText('Thank you')
    await page.getByRole('button', { name: 'Give feedback' }).click()
  })
})
