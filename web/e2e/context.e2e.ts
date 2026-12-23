import { expect, test, type Locator, type Page } from '@playwright/test'
import { open } from './open'
import { REPO, RUN } from './pages'

const menuOf = (page: Page) => page.getByRole('menu')

const lit = (page: Page) => page.locator('[role="menuitem"][data-highlighted]')

const panels = (page: Page) => page.locator('section.cell[id]')

type Point = { x: number; y: number }

const middleOf = async (target: Locator): Promise<Point> => {
  const box = await target.boundingBox()
  return { x: (box?.x ?? 0) + (box?.width ?? 0) / 2, y: (box?.y ?? 0) + (box?.height ?? 0) / 2 }
}

/** Presses the right button until a menu answers, for its code comes when the page has nothing else to do. */
const rightClick = async (page: Page, target: Locator): Promise<Point> => {
  await target.scrollIntoViewIfNeeded()
  const at = await middleOf(target)
  await expect(async () => {
    await page.mouse.click(at.x, at.y, { button: 'right' })
    await expect(menuOf(page)).toBeVisible({ timeout: 1_500 })
  }).toPass()
  return at
}

const holdFinger = async (page: Page, target: Locator): Promise<void> => {
  await target.scrollIntoViewIfNeeded()
  const at = await middleOf(target)
  const hand = await page.context().newCDPSession(page)
  await expect(async () => {
    await hand.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [at] })
    await page.waitForTimeout(700)
    await hand.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
    await expect(menuOf(page)).toBeVisible({ timeout: 1_500 })
  }).toPass()
}

/** Whose menu the last press of the right button was left to. */
const listen = (page: Page) =>
  page.evaluate(() =>
    addEventListener('contextmenu', (e) =>
      setTimeout(() => {
        document.documentElement.dataset['asked'] = e.defaultPrevented ? 'ours' : 'browser'
      }),
    ),
  )

test.describe('the right button', () => {
  test.beforeEach(({}, info) => {
    test.skip(info.project.name !== '1280x720', 'one desktop size is enough for a behaviour check')
  })

  test('opens the actions of the row under the pointer, none of them lit, and gives the focus back', async ({
    page,
  }) => {
    await open(page, '/runs')
    const row = page.locator('a.row-link').first()
    await row.focus()
    const at = await rightClick(page, row)
    await expect(menuOf(page)).toHaveAccessibleName(/^Actions of run /)
    await expect(page.getByRole('menuitem', { name: 'Open run' })).toBeVisible()
    await expect(lit(page)).toHaveCount(0)
    const box = await menuOf(page).boundingBox()
    expect(Math.abs((box?.x ?? 0) - at.x)).toBeLessThan(8)
    await page.keyboard.press('ArrowDown')
    await expect(lit(page)).toHaveText('Open run')
    await page.keyboard.press('Escape')
    await expect(menuOf(page)).toHaveCount(0)
    await expect(row).toBeFocused()
  })

  test('opens the menu of a panel where its head was pressed, the first time as every other', async ({
    page,
  }) => {
    await open(page, '/')
    const head = panels(page).first().getByRole('heading').first()
    for (const turn of ['first', 'second']) {
      const at = await rightClick(page, head)
      await expect(menuOf(page), turn).toHaveAccessibleName(/^Actions of /)
      await expect(lit(page), turn).toHaveCount(0)
      const box = await menuOf(page).boundingBox()
      expect(Math.abs((box?.x ?? 0) - at.x), turn).toBeLessThan(8)
      await page.keyboard.press('Escape')
      await expect(menuOf(page)).toHaveCount(0)
    }
  })

  test('says on the name of a page what can be done with what the page is about', async ({ page }) => {
    for (const [place, name] of [
      [`/run/${RUN}?tab=jobs`, /^Actions of run /],
      [`/r/${REPO}/runs`, /^Actions of repository /],
      [`/pr/${REPO}/701`, /^Actions of pull request 701$/],
    ] as const) {
      await open(page, place)
      await rightClick(page, page.locator('.crumb[aria-current="page"]'))
      await expect(menuOf(page)).toHaveAccessibleName(name)
    }
  })

  test('opens a changed file at an address of its own, from its row in the tree', async ({ page }) => {
    await open(page, `/pr/${REPO}/709?tab=files`)
    const file = page.locator('[data-file="testdata/timings.json"]')
    const fold = file.getByRole('button').first()
    await expect(fold).toHaveAttribute('aria-expanded', 'false')
    const row = page.getByRole('treeitem', { name: /^testdata\/timings\.json,/ })
    await rightClick(page, row)
    await page.getByRole('menuitem', { name: 'Open changes' }).click()
    await expect(page).toHaveURL(/[?&]file=testdata%2Ftimings\.json/)
    await expect(fold).toHaveAttribute('aria-expanded', 'true')
    await expect(fold).toBeInViewport()
    await rightClick(page, row)
    await expect(page.getByRole('menuitem', { name: 'Copy path' })).toBeVisible()
    await expect(page.getByRole('menuitem', { name: 'Open changes' })).toHaveCount(0)
  })

  test('opens what a button has below it, and closes it again', async ({ page }) => {
    await open(page, '/runs')
    const button = page.getByRole('button', { name: 'Filters' }).first()
    await expect(async () => {
      await button.click({ button: 'right' })
      await expect(button).toHaveAttribute('aria-expanded', 'true', { timeout: 1_500 })
    }).toPass()
    await button.click({ button: 'right' })
    await expect(button).toHaveAttribute('aria-expanded', 'false')
  })

  test('leaves the browser its own menu with Shift, in a field and where nothing is', async ({ page }) => {
    await open(page, '/runs')
    const row = page.locator('a.row-link').first()
    await rightClick(page, row)
    await page.keyboard.press('Escape')
    await expect(menuOf(page)).toHaveCount(0)
    await listen(page)
    const asked = page.locator('html')
    await row.click({ button: 'right', modifiers: ['Shift'] })
    await expect(asked).toHaveAttribute('data-asked', 'browser')
    await page.keyboard.press('Escape')
    await row.click({ button: 'right' })
    await expect(asked).toHaveAttribute('data-asked', 'ours')
    await page.keyboard.press('Escape')
    await page.getByRole('searchbox').first().click({ button: 'right' })
    await expect(asked).toHaveAttribute('data-asked', 'browser')
    await expect(menuOf(page)).toHaveCount(0)
  })
})

test.describe('the button of the menu of a panel', () => {
  test.beforeEach(({}, info) => {
    test.skip(info.project.name !== '1280x720', 'one desktop size is enough for a behaviour check')
  })

  test('lights no item for the mouse and the first one for the keyboard', async ({ page }) => {
    await open(page, '/')
    const button = page.getByRole('button', { name: /^Menu of / }).first()
    for (const turn of ['first', 'second']) {
      await button.click()
      await expect(menuOf(page), turn).toBeVisible()
      await expect(lit(page), turn).toHaveCount(0)
      await page.keyboard.press('Escape')
      await expect(menuOf(page)).toHaveCount(0)
    }
    await button.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('menuitem').first()).toBeFocused()
    await expect(lit(page)).toHaveCount(1)
  })
})

test.describe('a finger that stays', () => {
  test.use({ hasTouch: true })
  test.beforeEach(({}, info) => {
    test.skip(info.project.name !== '390x844', 'a finger is checked at the size of a phone')
  })

  test('opens the actions of a row and the menu of a panel, none of them lit', async ({ page }) => {
    await open(page, '/runs')
    const place = page.url()
    await holdFinger(page, page.locator('a.row-link').first())
    await expect(menuOf(page)).toHaveAccessibleName(/^Actions of run /)
    await expect(lit(page)).toHaveCount(0)
    expect(page.url()).toBe(place)
    await open(page, '/')
    await holdFinger(page, panels(page).first().getByRole('heading').first())
    await expect(menuOf(page)).toHaveAccessibleName(/^Actions of /)
    await expect(lit(page)).toHaveCount(0)
  })
})
