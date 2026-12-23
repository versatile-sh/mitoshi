import { expect, test, type Page } from '@playwright/test'
import { demoAnswer } from './demoAnswer'
import { at, goTo, placeOf } from './open'
import { REPO, RUN } from './pages'

const TESTS = `/run/${RUN}?tab=tests`
const CARD = `${TESTS}&test=ea9c3f6d3e0c34f917334f1b7ab7a895`
const VISUAL = `${TESTS}&test=3894cdafc802da9e7090e580471f10a5&retry=1`

type Detail = { attempts: { steps: object[] }[] }

const open = async (page: Page, place: string) => {
  await page.goto(at(place))
  await page.waitForLoadState('networkidle')
}

test.describe('browser tests', () => {
  test.beforeEach(({}, info) => {
    test.skip(info.project.name !== '1280x720', 'one desktop size is enough for a behaviour check')
  })

  test('step through the failures with j and k, and never while the reader types', async ({ page }) => {
    await open(page, `${TESTS}&test=3894cdafc802da9e7090e580471f10a5`)
    const group = page.getByRole('group', { name: 'Failures of this run' })
    await expect(group).toContainText('Failure 1 of 2')
    await page.keyboard.press('j')
    await expect(group).toContainText('Failure 2 of 2')
    await expect(page.getByRole('heading', { name: 'pays with a saved card' })).toBeVisible()
    await page.keyboard.press('j')
    await expect(group).toContainText('Failure 2 of 2')
    await page.keyboard.press('k')
    await expect(group).toContainText('Failure 1 of 2')
    await open(page, TESTS)
    await page.getByRole('searchbox', { name: 'Search tests' }).fill('')
    await page.keyboard.type('jk')
    await expect.poll(() => placeOf(page)).toContain('q=jk')
    expect(await placeOf(page)).not.toContain('test=')
  })

  test('keep the filters in the address, through a test and back', async ({ page }) => {
    await open(page, `${TESTS}&view=tests`)
    await page.getByRole('button', { name: 'Filters', exact: true }).click()
    await page.getByRole('button', { name: 'Result', exact: true }).click()
    await page.getByRole('option', { name: /^Failed/ }).click()
    await page.keyboard.press('Escape')
    await expect.poll(() => placeOf(page)).toContain('outcome=failed')
    await expect(page.locator('#e2e-view tbody tr')).toHaveCount(2)
    await page.getByRole('link', { name: /pays with a saved card/ }).click()
    await expect.poll(() => placeOf(page)).toContain('outcome=failed&test=')
    await page.goBack()
    await expect.poll(() => placeOf(page)).toMatch(/outcome=failed$/)
    await expect(page.locator('#e2e-view tbody tr')).toHaveCount(2)
    await page.reload()
    await expect(page.locator('#e2e-view tbody tr')).toHaveCount(2)
  })

  test('move between attempts with the arrow keys and keep the attempt in the address', async ({ page }) => {
    await open(page, CARD)
    const third = page.getByRole('tab', { name: /^Attempt 3/ })
    await expect(third).toHaveAttribute('aria-selected', 'true')
    await third.focus()
    await page.keyboard.press('ArrowLeft')
    await expect(page.getByRole('tab', { name: /^Attempt 2/ })).toBeFocused()
    await expect.poll(() => placeOf(page)).toContain('retry=1')
    await page.keyboard.press('Home')
    await expect(page.getByRole('tab', { name: /^Attempt 1/ })).toBeFocused()
    await expect.poll(() => placeOf(page)).toContain('retry=0')
  })

  test('open the media with the keyboard and give the focus back on Escape', async ({ page }) => {
    await open(page, CARD)
    const first = page.locator('button.media-open').first()
    await first.focus()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog')
    await expect(dialog).toContainText('1 of 3')
    await page.keyboard.press('ArrowLeft')
    await expect(dialog).toContainText('3 of 3')
    await expect(dialog.locator('video')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(dialog).toHaveCount(0)
    await expect(first).toBeFocused()
    expect(await placeOf(page)).toContain('test=')
  })

  test('copy a failed test as one prompt with its run, attempts and error', async ({ page, context }) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write'])
    await open(page, CARD)
    await page.getByRole('button', { name: 'Copy this test for AI' }).click()
    const text = await page.evaluate(() => navigator.clipboard.readText())
    expect(text).toMatch(/^# 1 test to fix\n/)
    expect(text).toContain(`- Repository: ${REPO}`)
    expect(text).toMatch(/- Branch: \S+\n- Commit: [0-9a-f]{7,40}\n/)
    expect(text).toContain('## Checkout › pays with a saved card')
    expect(text).toMatch(/- First failing commit: [0-9a-f]{7,}/)
    expect(text).toContain('- Failed step: Check the payment status › Expect "toHaveText"')
    expect(text).toContain(
      "> 27 |       await expect(page.getByRole('status')).toHaveText('Payment accepted')",
    )
  })

  test('show the whole name of a failed step on a phone', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 })
    await open(page, CARD)
    const name = page.locator('#e2e-steps .is-failed > .e2e-step-row .clip', {
      hasText: 'Check the payment status',
    })
    await expect(name).toBeVisible()
    expect(
      await name.evaluate((e) => e.scrollWidth <= e.clientWidth && e.scrollHeight <= e.clientHeight),
    ).toBe(true)
  })

  test('fold the steps that passed and open the way to the one that failed', async ({ page }) => {
    await demoAnswer<Detail>(page, 'run/e2e/test/ea9c3f6d*.json', (detail) => {
      const looks = Array.from({ length: 30 }, (_, i) => ({
        title: `Look at page ${i}`,
        category: 'test.step',
        depth: 0,
        offset_ms: 0,
        duration_ms: 1,
      }))
      for (const a of detail.attempts) a.steps.unshift(...looks)
      return detail
    })
    await open(page, CARD)
    await expect(page.getByRole('heading', { name: 'pays with a saved card' })).toBeInViewport()
    const panel = page.locator('#e2e-steps')
    const row = (hasText: string | RegExp) => panel.locator('.e2e-step-name', { hasText })
    await panel.getByRole('button', { name: 'Go to the failed step' }).click()
    await expect(row(/^Look at page 0$/)).not.toBeInViewport()
    await expect(row('Expect "toHaveText"')).toBeInViewport({ ratio: 1 })
    await expect(panel.getByRole('button', { name: /Check the payment status/ })).toHaveAttribute(
      'aria-expanded',
      'true',
    )
    const hooks = panel.getByRole('button', { name: /^Before Hooks/ })
    const inside = panel.getByRole('button', { name: /^beforeEach hook/ })
    await expect(hooks).toHaveAttribute('aria-expanded', 'false')
    await expect(inside).toHaveCount(0)
    await hooks.focus()
    await page.keyboard.press('Enter')
    await expect(inside).toBeVisible()
    await page.keyboard.press('Space')
    await expect(inside).toHaveCount(0)
    await expect(hooks).toBeFocused()
  })

  test('read a tall screenshot at its actual size with the arrow keys', async ({ page }) => {
    await open(page, CARD)
    await page.getByRole('button', { name: /full-page\.png$/ }).click()
    const dialog = page.getByRole('dialog')
    const size = dialog.getByRole('button', { name: 'Actual size' })
    const frame = await dialog.locator('.media-box').boundingBox()
    await size.click()
    const region = dialog.getByRole('region', { name: 'full-page.png at its actual size' })
    expect(await region.boundingBox()).toEqual(frame)
    expect(await region.locator('img').evaluate((el) => el.clientHeight)).toBeGreaterThan(3000)
    await page.keyboard.press('ArrowDown')
    await expect.poll(() => region.evaluate((el) => el.scrollTop)).toBeGreaterThan(0)
    await region.focus()
    const before = await region.evaluate((el) => el.scrollTop)
    await page.keyboard.press('ArrowDown')
    await expect.poll(() => region.evaluate((el) => el.scrollTop)).toBeGreaterThan(before)
    await page.keyboard.press('ArrowRight')
    await expect(dialog).toContainText('2 of 3')
    await size.click()
    await expect(region).toHaveCount(0)
    await page.keyboard.press('ArrowRight')
    await expect(dialog).toContainText('3 of 3')
    await expect(size).toHaveCount(0)
  })

  test('hold the size of a media box while its file loads', async ({ page }) => {
    const waiting: (() => void)[] = []
    await page.route('**/demo/media/*', async (route) => {
      await new Promise<void>((go) => waiting.push(go))
      await route.continue()
    })
    await page.goto(at(VISUAL))
    const boxes = page.locator('#e2e-compare .media-box')
    await expect(boxes).toHaveCount(2)
    await expect(boxes.first()).toHaveAttribute('data-state', 'loading')
    const panel = page.locator('#e2e-compare')
    const before = await panel.boundingBox()
    await expect.poll(() => waiting.length).toBeGreaterThanOrEqual(2)
    for (const go of waiting) go()
    await expect(boxes.first()).toHaveAttribute('data-state', 'ready')
    await expect(boxes.last()).toHaveAttribute('data-state', 'ready')
    expect(await panel.boundingBox()).toEqual(before)
  })

  test('compare two screenshots with a slider the keyboard can move', async ({ page }) => {
    await open(page, VISUAL)
    await page.locator('#e2e-compare .segmented-item', { hasText: 'Slider' }).click()
    const slider = page.getByRole('slider', { name: 'Share of the expected image that is shown' })
    await slider.focus()
    await page.keyboard.press('ArrowRight')
    await expect(slider).toHaveAttribute('aria-valuetext', '51% expected, 49% actual')
    await page.keyboard.press('End')
    await expect(slider).toHaveAttribute('aria-valuetext', '100% expected, 0% actual')
  })

  test('keep the choice of the comparison beside its menu, however narrow the window is', async ({
    page,
  }) => {
    await open(page, VISUAL)
    const head = page.locator('#e2e-compare > .cell-head')
    const menu = head.locator('.panel-menu')
    for (const width of [1280, 900, 768, 700, 620, 560, 480, 420, 360]) {
      await page.setViewportSize({ width, height: 900 })
      const choice = head.locator('.segmented-picker, .segmented-host:not(.is-compact) > .segmented')
      await expect(choice).toHaveCount(1)
      const gap = async () => {
        const [left, right] = [await choice.boundingBox(), await menu.boundingBox()]
        if (!left || !right) return 0
        const above = left.y + left.height <= right.y || right.y + right.height <= left.y
        return above ? 0 : right.x - (left.x + left.width)
      }
      await expect.poll(gap, { message: `${width} px wide` }).toBeGreaterThanOrEqual(0)
    }
  })

  test('wait for a run whose reports are still being read, then show it', async ({ page }) => {
    let asked = 0
    await page.route('**/demo/run/e2e.json', async (route) => {
      asked += 1
      if (asked > 1) return route.continue()
      return route.fulfill({
        status: 503,
        headers: { 'Retry-After': '5' },
        json: { code: 'not_ready', title: 'Reading the reports', status: 503 },
      })
    })
    await page.goto(at(TESTS))
    await expect(page.getByText('Reading the test reports of this run')).toBeVisible()
    await expect(page.locator('#e2e-view')).toBeVisible({ timeout: 15_000 })
    expect(asked).toBeGreaterThan(1)
  })

  test('never open a repository by themselves, not even the last one seen', async ({ page }) => {
    const picker = page.getByRole('button', { name: /^Repository/ })
    await open(page, `/r/${REPO}`)
    await goTo(page, '/tests')
    await expect(picker).toContainText('All')
    await page.reload()
    await expect(picker).toContainText('All')
    expect(await placeOf(page)).toBe('/tests')
  })
})

test('the repository list opens in place, whole on the screen, and only a choice narrows the page', async ({
  page,
}) => {
  await open(page, '/tests')
  await page.getByRole('button', { name: /^Repository/ }).click()
  const list = page.locator('[data-slot="popover-content"]')
  const choice = list.getByRole('option', { name: 'vtc', exact: true })
  await expect(choice).toBeVisible()
  const box = await list.boundingBox()
  const size = page.viewportSize()
  expect(box?.x).toBeGreaterThanOrEqual(0)
  expect(box?.y).toBeGreaterThanOrEqual(0)
  expect((box?.x ?? 0) + (box?.width ?? 0)).toBeLessThanOrEqual(size?.width ?? 0)
  expect((box?.y ?? 0) + (box?.height ?? 0)).toBeLessThanOrEqual(size?.height ?? 0)
  expect(await list.evaluate((el) => el.scrollHeight - el.clientHeight)).toBeLessThanOrEqual(1)
  expect(new URL(page.url()).searchParams.has('var-repo')).toBe(false)
  await choice.click()
  await expect.poll(() => new URL(page.url()).searchParams.getAll('var-repo')).toEqual([REPO])
  await expect(list).toHaveCount(0)
})
