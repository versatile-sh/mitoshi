import { expect, test } from '@playwright/test'

test('the first screen stands while every sheet is still on its way, and the app waits for them', async ({
  page,
}) => {
  let release = () => {}
  const held = new Promise<void>((resolve) => {
    release = resolve
  })
  await page.route('**/*.css', async (route) => {
    await held
    await route.continue()
  })
  const refused: string[] = []
  page.on('console', (message) => {
    if (message.type() === 'error') refused.push(message.text())
  })
  void page.goto('/?demo')
  const mark = page.locator('.boot-mark')
  await expect(mark).toBeVisible()
  const painted = () => page.evaluate(() => performance.getEntriesByName('first-contentful-paint').length)
  await expect.poll(painted).toBe(1)
  const size = await mark.evaluate((el) => Number.parseFloat(getComputedStyle(el).fontSize))
  expect(size).toBeGreaterThan(50)
  await expect(page.locator('.shell')).toHaveCount(0)
  await expect(page.locator('head link[rel="stylesheet"]')).toHaveCount(0)
  const before = await mark.boundingBox()
  release()
  await expect(page.locator('.shell')).toBeVisible()
  await expect(mark).toHaveCount(0)
  expect(before).not.toBeNull()
  expect(refused).toEqual([])
})
