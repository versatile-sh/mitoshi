import { expect, test, type Page } from '@playwright/test'
import { at, placeOf } from './open'

const LABEL = '[data-slot="palette-label"]'

/** The rows as a person sees them: each stands in the page by its id and is put in its place with a transform. */
const labels = (page: Page): Promise<string[]> =>
  page
    .getByRole('option')
    .evaluateAll(
      (rows, label) =>
        rows
          .toSorted((a, b) => Number(a.ariaPosInSet) - Number(b.ariaPosInSet))
          .map((row) => row.querySelector(label)?.textContent ?? ''),
      LABEL,
    )

const openPalette = async (page: Page, place = '/') => {
  await page.goto(at(place))
  await page.getByRole('button', { name: 'Search or jump to' }).waitFor()
  await page.waitForLoadState('networkidle')
  await page.keyboard.press('Control+k')
  const input = page.getByRole('combobox', { name: 'Command palette' })
  await input.waitFor()
  return input
}

const marked = (page: Page) => page.locator('[role="option"][data-highlighted]')

/** Keeps a part of the code on its way until the returned function is called. */
const holdCode = async (page: Page, file: RegExp): Promise<() => void> => {
  let release = (): void => undefined
  const free = new Promise<void>((resolve) => {
    release = resolve
  })
  await page.route(file, async (route) => {
    await free
    await route.continue()
  })
  return () => release()
}

test.describe('command palette', () => {
  test.beforeEach(({}, info) => {
    test.skip(info.project.name !== '1280x720', 'one desktop size is enough for a results check')
  })

  test('lists the rows of the final query, however the query was typed', async ({ page }) => {
    const input = await openPalette(page)
    for (const query of ['settings', 'cost', 'fail']) {
      await input.fill('')
      await input.fill(query)
      await expect.poll(() => labels(page).then((l) => l.length)).toBeGreaterThan(0)
      await page.waitForTimeout(400)
      const wanted = await labels(page)
      await input.fill('')
      await page.keyboard.type(query, { delay: 20 })
      await expect.poll(() => labels(page)).toEqual(wanted)
    }
  })

  test('has the closest name on top at every letter', async ({ page }) => {
    const input = await openPalette(page)
    await page.keyboard.type('settings', { delay: 20 })
    await expect.poll(() => labels(page).then((l) => l[0])).toBe('Settings')
    await expect(input).toHaveValue('settings')
    await input.fill('')
    for (const letter of 'runs') {
      await page.keyboard.type(letter)
      await expect.poll(() => labels(page).then((l) => l[0]?.toLowerCase().startsWith('r'))).toBe(true)
    }
    await expect.poll(() => labels(page).then((l) => l[0])).toBe('Runs')
  })

  test('keeps the row of a result while its name is typed, and underlines the letters', async ({ page }) => {
    await openPalette(page)
    const row = page
      .getByRole('option')
      .filter({ has: page.locator(LABEL, { hasText: /^mitoshi$/ }) })
      .first()
    const underlined = () => row.locator(`${LABEL} mark`).allTextContents()
    await page.keyboard.type('mi')
    await expect.poll(async () => (await underlined()).join('')).toBe('mi')
    await row.evaluate((el) => el.setAttribute('data-seen', ''))
    let typed = 'mi'
    for (const letter of 'toshi') {
      await page.keyboard.type(letter)
      await expect.poll(underlined).toEqual([typed, letter])
      typed += letter
    }
    await expect(row).toHaveAttribute('data-seen', '')
  })

  test('shows the letters that match in a row too narrow for its text', async ({ page }) => {
    await openPalette(page)
    await page.setViewportSize({ width: 320, height: 568 })
    await page.keyboard.type('keyboard')
    const row = page.getByRole('option').filter({ hasText: 'A date field that reads the keyboard' }).first()
    const marks = row.locator(`${LABEL} mark`)
    await expect.poll(async () => (await marks.allTextContents()).join('')).toBe('keyboard')
    const room = await row.locator(LABEL).evaluate((label) => {
      const [first, last] = [label.querySelector('mark'), label.querySelector('mark:last-of-type')]
      const box = label.getBoundingClientRect()
      return {
        left: (first?.getBoundingClientRect().left ?? 0) - box.left,
        right: box.right - (last?.getBoundingClientRect().right ?? Infinity),
      }
    })
    expect(room.left).toBeGreaterThan(0)
    expect(room.right).toBeGreaterThanOrEqual(-1)
  })

  test('is driven from the keyboard: the marked row is always in sight', async ({ page }) => {
    await openPalette(page)
    await page.keyboard.press('End')
    await expect(marked(page)).toBeInViewport({ ratio: 1 })
    await page.keyboard.press('Home')
    await expect(marked(page)).toHaveAttribute('aria-posinset', '1')
    await expect(marked(page)).toBeInViewport({ ratio: 1 })
    await page.keyboard.type('failures')
    await expect.poll(() => labels(page).then((l) => l[0])).toBe('Failures')
    await page.keyboard.press('Enter')
    await expect.poll(() => placeOf(page)).toBe('/failures')
    await expect(page.getByRole('combobox', { name: 'Command palette' })).toHaveCount(0)
  })

  test('opens with what was typed before the app was there', async ({ page }) => {
    const start = await holdCode(page, /\/assets\/index-[^/]+\.js$/)
    await page.goto(at('/'), { waitUntil: 'commit' })
    await page.locator('.boot').waitFor()
    await page.keyboard.press('Control+k')
    await page.keyboard.type('vtcx')
    await page.keyboard.press('Backspace')
    start()
    const input = page.getByRole('combobox', { name: 'Command palette' })
    await expect(input).toHaveValue('vtc', { timeout: 30_000 })
    await expect.poll(() => labels(page).then((l) => l[0])).toBe('vtc')
  })

  for (const place of ['/', '/?tab=dashboard'])
    test(`gives a panel of ${place} the whole of it, and puts it back`, async ({ page }) => {
      const large = page.locator('[data-large], [data-whole]')
      await page.goto(at(place))
      await page.locator('section.cell[id]').first().waitFor()
      await page.keyboard.press('Control+k')
      await page.keyboard.type('maximise')
      await expect.poll(() => labels(page).then((l) => l[0])).toMatch(/^Maximise /)
      await page.keyboard.press('Enter')
      await expect(large).toHaveCount(1)
      await page.keyboard.press('Control+k')
      await page.keyboard.type('restore')
      await expect.poll(() => labels(page).then((l) => l[0])).toMatch(/^Restore /)
      await page.keyboard.press('Enter')
      await expect(large).toHaveCount(0)
    })

  test('takes the keys in the search of Settings from its first opening on', async ({ page }) => {
    await page.goto(at('/settings/display'))
    await page.getByRole('button', { name: 'Find a setting' }).click()
    const input = page.getByRole('combobox', { name: 'Find a setting' })
    await expect(input).toBeFocused()
    await page.keyboard.type('dark')
    await expect.poll(() => labels(page).then((l) => l[0])).toBe('Theme')
  })

  test('opens the actions of the marked result with Tab, also before their code is there, and gives the focus back to the field', async ({
    page,
  }) => {
    const bring = await holdCode(page, /\/assets\/ContextHost-[^/]+\.js$/)
    await page.goto(at('/'))
    await page.getByRole('button', { name: 'Search or jump to' }).click()
    await page.keyboard.type('vtc')
    await expect.poll(() => labels(page).then((l) => l[0])).toBe('vtc')
    await page.keyboard.press('Tab')
    bring()
    await expect(page.getByRole('menuitem').first()).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('menu')).toHaveCount(0)
    await expect(page.getByRole('combobox', { name: 'Command palette' })).toBeFocused()
  })
})
