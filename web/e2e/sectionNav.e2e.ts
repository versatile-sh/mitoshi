import { expect, test, type Page } from '@playwright/test'

const bodyOf = (page: Page) => page.locator('#alerting-rules .cell-body')

const open = async (page: Page) => {
  await page.setViewportSize({ width: 1280, height: 600 })
  await page.goto('/?demo#/alerting/rules')
  await page.waitForLoadState('networkidle')
  await page.locator('.section-nav').waitFor()
}

const top = (page: Page, selector: string) =>
  page.evaluate((s) => document.querySelector(s)?.getBoundingClientRect().top ?? NaN, selector)

test.describe('section navigation bar', () => {
  test.beforeEach(({}, info) => {
    test.skip(info.project.name !== '1280x720', 'one desktop size is enough for a scroll position check')
  })

  test('stays pinned to the top of the panel while the list scrolls', async ({ page }) => {
    await open(page)
    const body = bodyOf(page)
    await body.evaluate((el) => {
      el.scrollTop = el.scrollHeight / 2
    })
    await expect(page.locator('.section-nav')).toBeInViewport()
    const gap = (await top(page, '.section-nav')) - (await top(page, '#alerting-rules .cell-body'))
    expect(Math.abs(gap)).toBeLessThanOrEqual(1)
  })

  test('jumps to the first section from the bottom and focuses its heading', async ({ page }) => {
    await open(page)
    const body = bodyOf(page)
    await body.evaluate((el) => {
      el.scrollTop = el.scrollHeight
    })
    const first = page.locator('.section-nav .segmented-item').first()
    await first.click()
    const heading = page.locator('#alerting-rules .al-section h3').first()
    await expect(heading).toBeInViewport({ ratio: 1 })
    await expect(heading).toBeFocused()
    const below = (await top(page, '#alerting-rules .al-section h3')) - (await top(page, '.section-nav'))
    expect(below).toBeGreaterThanOrEqual(0)
    await expect(first).toHaveAttribute('aria-current', 'location')
  })

  test('highlights the section in view while scrolling', async ({ page }) => {
    await open(page)
    const items = page.locator('.section-nav .segmented-item')
    await expect(items.first()).toHaveAttribute('aria-current', 'location')
    await bodyOf(page).evaluate((el) => {
      el.scrollTop = el.scrollHeight
    })
    await expect(items.last()).toHaveAttribute('aria-current', 'location')
  })

  test('opens a section by keyboard and focuses its heading', async ({ page }) => {
    await open(page)
    const second = page.locator('.section-nav .segmented-item').nth(1)
    await second.focus()
    await page.keyboard.press('Enter')
    const target = await second.evaluate((el) => document.activeElement?.closest('section')?.id ?? '')
    expect(target).toMatch(/^rules-/)
    await expect(page.locator(`#${target} h3`)).toBeFocused()
    await expect(page.locator(`#${target} h3`)).toBeInViewport({ ratio: 1 })
  })
})
