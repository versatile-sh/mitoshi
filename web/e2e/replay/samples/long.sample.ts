import { env } from 'node:process'
import { expect, test } from '@playwright/test'
import { serveSite } from '../serve'

const STEPS = Number(env['STEPS'] ?? 0)

test('takes many steps', async ({ page }, info) => {
  test.skip(STEPS === 0 || info.retry > 0, 'set STEPS to make a long trace')
  test.setTimeout(0)
  const site = await serveSite()
  await page.goto(`${site.url}/cart`)
  const note = page.getByLabel('Delivery note')
  for (let i = 1; i <= STEPS / 2; i++) {
    await note.fill(`Ring ${i} times`)
    await page.getByLabel(i % 2 ? 'Visa ending in 4242' : 'Another card').check()
  }
  site.close()
  await expect(note).toHaveValue('never')
})
