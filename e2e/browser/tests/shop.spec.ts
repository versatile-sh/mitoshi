import { join } from 'node:path'
import { expect, test } from '@playwright/test'

const page = `file://${join(__dirname, '..', 'page.html')}`

test.describe('shop', () => {
  test('adds an item', async ({ page: p }) => {
    await p.goto(page)
    await p.locator('#add').click()
    await expect(p.locator('#count')).toHaveText('1')
  })

  test('shows the total', async ({ page: p }) => {
    await p.goto(page)
    await test.step('add two items', async () => {
      await p.locator('#add').click()
      await p.locator('#add').click()
    })
    await test.step('read the total', async () => {
      await expect(p.locator('#total')).toHaveText('42', { timeout: 500 })
    })
  })

  test('finds the item on a retry', async ({ page: p }, info) => {
    await p.goto(page)
    await expect(p.locator('#count')).toHaveText(info.retry ? '0' : '9', { timeout: 300 })
  })

  test('knows that the discount is wrong', async ({ page: p }) => {
    test.fail()
    await p.goto(page)
    await expect(p.locator('#total')).toHaveText('10', { timeout: 300 })
  })

  test.skip('pays with a gift card', async () => {})
})
