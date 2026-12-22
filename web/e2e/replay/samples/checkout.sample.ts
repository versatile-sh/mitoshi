import { expect, test as base } from '@playwright/test'
import { serveSite } from '../serve'

const test = base.extend<{ shop: string }>({
  shop: async ({ page: _ }, use, { retry }) => {
    let checks = 0
    const site = await serveSite(() => (++checks > 2 && retry === 1 ? { status: 503 } : { state: 'pending' }))
    await use(site.url)
    site.close()
  },
})

test.describe('Checkout', () => {
  test.beforeEach(async ({ page, shop }) => {
    await test.step('Start with two items in the cart', async () => {
      const cart = await page.request.get(`${shop}/api/cart`)
      expect((await cart.json()).items).toHaveLength(2)
    })
  })

  test('pays with a saved card', { tag: ['@smoke', '@payments'] }, async ({ page, shop }) => {
    await test.step('Open the cart', async () => {
      await page.goto(`${shop}/cart`)
      await expect(page.getByRole('listitem')).toHaveCount(2)
    })
    await test.step('Fill the payment form', async () => {
      await page.getByLabel('Visa ending in 4242').check()
      await page.getByLabel('Security code').fill('737')
      await page.getByLabel('Delivery note').fill('Ring twice')
      await page.getByLabel('Deliver to').check()
    })
    await page.getByRole('button', { name: 'Pay' }).click()
    await expect(page.getByRole('status')).toHaveText('Payment accepted')
  })
})
