const { expect, test } = require('../interface-fixture')

test.describe('the list of orders', () => {
  test('creates an order', async ({ page }) => {
    await page.goto('/')
    await page.getByLabel('Search orders').fill('1042')
    await page.getByRole('button', { name: 'New order' }).click()
    await page.getByLabel('Customer').fill('Ana Silva')
    await page.getByRole('button', { name: 'Create' }).click()
    await expect(page.getByRole('dialog')).toBeHidden()
  })

  test('opens an order', async ({ page }) => {
    await page.goto('/')
    await page.getByRole('link', { name: 'Open' }).first().click()
    await expect(page.getByRole('heading', { name: 'Order', exact: true })).toBeVisible()
  })
})
