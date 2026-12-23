import { expect, test, type Page } from '@playwright/test'
import { open, seed } from './open'

/** What the scrollbar of the page shows and what there is to scroll. */
const bar = (page: Page) =>
  page.evaluate(() => {
    const box = document.querySelector('#content')
    const rail = document.querySelector('.page-rail')
    const thumb = document.querySelector('.page-thumb')
    if (!box || !rail || !thumb) throw new Error('the page has no scrollbar')
    return {
      scrolls: box.scrollHeight - box.clientHeight > 1,
      shown: getComputedStyle(rail).visibility === 'visible',
      long: thumb.getBoundingClientRect().height > 0,
    }
  })

test.beforeEach(async ({ page }, info) => {
  test.skip(info.project.name !== '1280x720', 'the window changes its size here')
  await seed(page, 'dark')
})

test('the scrollbar of the page goes when a smaller window has nothing more to scroll', async ({ page }) => {
  await page.setViewportSize({ width: 1904, height: 945 })
  await open(page, '/?tab=dashboard')
  await page.setViewportSize({ width: 1440, height: 900 })
  await expect.poll(() => bar(page)).toMatchObject({ scrolls: false, shown: false })
  await page.setViewportSize({ width: 1280, height: 720 })
  await expect.poll(() => bar(page)).toMatchObject({ scrolls: false, shown: false })
})

test('the scrollbar of the page follows content that grows and shrinks in a page whose size stays', async ({
  page,
}) => {
  await open(page, '/?tab=dashboard')
  const grow = (px: number) =>
    page.evaluate((size) => {
      const main = document.querySelector<HTMLElement>('#content > .page')
      if (!main) throw new Error('no page')
      main.style.blockSize = `${main.getBoundingClientRect().height}px`
      const inner = main.querySelector<HTMLElement>('.page-body') ?? main
      inner.style.flexShrink = '0'
      inner.style.minBlockSize = `${size}px`
    }, px)
  await grow(2_000)
  await expect.poll(() => bar(page)).toEqual({ scrolls: true, shown: true, long: true })
  await grow(0)
  await expect.poll(() => bar(page)).toMatchObject({ scrolls: false, shown: false })
})
