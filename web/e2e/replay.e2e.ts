import { expect, test, type Page } from '@playwright/test'
import { at, placeOf } from './open'
import { RUN } from './pages'
import { press } from './replayPages'

const TEST = `/run/${RUN}?tab=tests&test=ea9c3f6d3e0c34f917334f1b7ab7a895`
const PAGES = '**/demo/run/e2e/replay/*/page-*.html'
const OUTSIDE = 'http://outside.test'

const open = async (page: Page, place: string) => {
  await page.goto(at(place))
  await page.waitForLoadState('networkidle')
}

const steps = (page: Page) => page.getByRole('listbox', { name: 'Steps of the test' })
const chosen = (page: Page) => steps(page).getByRole('option', { selected: true })
const shown = (page: Page) => page.locator('iframe.replay-sheet.is-shown')
const timeLine = (page: Page) => page.getByRole('slider', { name: 'Time line' })
const holder = (page: Page) => page.evaluate(() => document.activeElement?.tagName)

test.describe('the replay of a test', () => {
  test.beforeEach(({}, info) => {
    test.skip(
      !['1280x720', '390x844'].includes(info.project.name),
      'one desktop and one phone size are enough for a behaviour check',
    )
  })

  test('opens from the test at the step that failed, and one press of Back returns', async ({ page }) => {
    await open(page, TEST)
    await page.getByRole('link', { name: 'Replay' }).first().click()
    await expect(chosen(page)).toContainText('Expect "toHaveText"')
    await expect(shown(page)).toHaveAttribute('title', /^Page after step 18, Expect "toHaveText"/)
    await expect.poll(() => placeOf(page)).toMatch(/retry=2&replay=18$/)
    await page.keyboard.press('ArrowLeft')
    await expect.poll(() => placeOf(page)).toMatch(/replay=17$/)
    await page.goBack()
    await expect(page.getByRole('heading', { name: 'pays with a saved card' })).toBeVisible()
    await expect(page.getByRole('link', { name: 'Replay' }).first()).toBeVisible()
  })

  test('is walked with the keyboard, without a new entry in the history', async ({ page }) => {
    await open(page, `${TEST}&retry=2&replay=0`)
    await expect(chosen(page)).toContainText('Expect "toHaveText"')
    const entries = await page.evaluate(() => history.length)
    await page.keyboard.press('Home')
    await expect(chosen(page)).toContainText('GET /api/cart')
    await page.keyboard.press('ArrowRight')
    await page.keyboard.press('ArrowRight')
    await expect(chosen(page)).toContainText('Navigate')
    await page.keyboard.press('End')
    await page.keyboard.press('ArrowRight')
    await expect(chosen(page)).toContainText('Expect "toHaveText"')
    await page.keyboard.press('b')
    await expect(shown(page)).toHaveAttribute('title', /^Page before step 18/)
    await expect(page.getByRole('radio', { name: 'Before' })).toBeChecked()
    await expect.poll(() => placeOf(page)).toMatch(/replay=18&side=before$/)
    expect(await page.evaluate(() => history.length)).toBe(entries)
  })

  test('plays from the first step to the last one and stops there', async ({ page }) => {
    await open(page, `${TEST}&retry=2&replay=15`)
    await expect(chosen(page)).toContainText('Click')
    await page.keyboard.press('Space')
    await expect(page.getByRole('button', { name: 'Pause' })).toBeVisible()
    await expect(chosen(page)).toContainText('Expect "toHaveText"')
    await expect(page.getByRole('button', { name: 'Play', exact: true })).toBeVisible()
    await expect(shown(page)).toHaveAttribute('title', /^Page after step 18/)
  })

  test('goes to a moment of the time line and says what it is', async ({ page }) => {
    await open(page, `${TEST}&retry=2&replay=0`)
    const line = timeLine(page)
    const box = await line.boundingBox()
    if (!box) throw new Error('the time line is not drawn')
    await page.mouse.move(box.x + box.width / 2, box.y + 10)
    await expect(page.locator('.replay-preview')).toContainText('3.4s')
    await page.mouse.down()
    await page.mouse.move(box.x + box.width * 0.09, box.y + 10, { steps: 4 })
    await page.mouse.up()
    await expect(line).toHaveAttribute('aria-valuetext', /^(5|6)\d\dms, Navigate/)
    await expect(chosen(page)).toContainText('Navigate')
    await expect(shown(page)).toHaveAttribute('title', /^Page before step 7/)
  })

  test('puts a second attempt beside it and goes to where they differ', async ({ page }) => {
    await open(page, `${TEST}&retry=1&replay=0`)
    await page.getByRole('button', { name: 'Compare with another attempt' }).click()
    await page.getByRole('option', { name: 'Attempt 1, failed' }).click()
    await expect(shown(page)).toHaveCount(2)
    const list = page.getByRole('tabpanel', { name: /^Differences/ })
    await expect(list).toContainText('503 here, 200 in attempt 1')
    await list.getByRole('button').first().click()
    await expect.poll(() => placeOf(page)).toMatch(/show=differences&with=0$/)
    await page.getByRole('button', { name: 'Compared with attempt 1' }).click()
    await page.getByRole('option', { name: 'Stop comparing' }).click()
    await expect(shown(page)).toHaveCount(1)
  })

  test('shows a message and a request in full, at their moment', async ({ page }) => {
    await open(page, `${TEST}&retry=2&replay=0`)
    await page.getByRole('tab', { name: /^Network/ }).click()
    await press(page, page.getByRole('radiogroup', { name: 'Requests' }).getByText('Failed 1'))
    const requests = page.getByRole('listbox', { name: 'Requests of the page' }).getByRole('option')
    await expect(requests).toHaveCount(1)
    await press(page, requests)
    await expect(page.getByRole('region', { name: 'GET request' })).toContainText('404 Not Found')
    await expect(timeLine(page)).toHaveAttribute('aria-valuetext', /^800ms|^8\d\dms/)
    await page.getByRole('tab', { name: /^Console/ }).click()
    await press(
      page,
      page.getByRole('listbox', { name: 'Messages of the console' }).getByRole('option').last(),
    )
    await expect(page.getByRole('region', { name: 'Warning' })).toBeVisible()
  })

  test('keeps the keyboard when a person clicks into the page of the test', async ({ page }) => {
    await open(page, `${TEST}&retry=2&replay=0`)
    await expect(shown(page)).toBeVisible()
    await shown(page).click({ position: { x: 60, y: 60 } })
    await expect
      .poll(() => page.evaluate(() => document.hasFocus() && document.activeElement?.className))
      .toMatch(/^replay-stage/)
    await page.keyboard.press('ArrowLeft')
    await expect(chosen(page)).toContainText('Expect "toBeVisible"')
  })

  test('lets a person select text of the page of the test', async ({ page }) => {
    await open(page, `${TEST}&retry=2&replay=0`)
    await expect(shown(page)).toBeVisible()
    const text = shown(page).contentFrame().getByText('Morning green')
    const mouse = await page.context().newCDPSession(page)
    await expect(async () => {
      const sheet = await shown(page).boundingBox()
      if (!sheet) throw new Error('the page is not drawn')
      const line = await text.evaluate((e) => {
        const r = e.getBoundingClientRect()
        return { x: r.x / innerWidth, y: (r.y + r.height / 4) / innerHeight, width: r.width / innerWidth }
      })
      const send = (type: 'mousePressed' | 'mouseMoved' | 'mouseReleased', part: number) =>
        mouse.send('Input.dispatchMouseEvent', {
          type,
          x: sheet.x + sheet.width * (line.x + line.width * part),
          y: sheet.y + sheet.height * line.y,
          button: 'left',
          buttons: type === 'mouseReleased' ? 0 : 1,
          clickCount: 1,
        })
      await send('mousePressed', 0.01)
      for (const part of [0.2, 0.5, 0.8, 0.99]) await send('mouseMoved', part)
      await send('mouseReleased', 0.99)
      expect(await text.evaluate(() => getSelection()?.toString())).toContain('Morning gree')
    }).toPass({ timeout: 15_000 })
    await page.keyboard.press('ArrowLeft')
    await expect(chosen(page)).toContainText('Expect "toBeVisible"')
  })
})

const HOSTILE = `<!DOCTYPE html><html><head>
<base href="${OUTSIDE}/">
<meta http-equiv="refresh" content="0;url=${OUTSIDE}/refresh">
<link rel="stylesheet" href="${OUTSIDE}/style.css"><link rel="prefetch" href="${OUTSIDE}/prefetch">
<style>@import url(${OUTSIDE}/import.css);@font-face{font-family:x;src:url(${OUTSIDE}/font.woff2)}
body{font-family:x;background:url(${OUTSIDE}/background.png)}a,button{position:fixed;inset:0 0 50% 0}button{inset:50% 0 0 0}</style>
<script>try{top.stolen=document.cookie||'ran'}catch{}try{parent.postMessage('ran','*')}catch{}fetch('${OUTSIDE}/fetch')</script>
</head><body onload="parent.postMessage('ran','*')">
<img src="${OUTSIDE}/picture.png" onerror="parent.postMessage('ran','*')"><img src="x:" onerror="parent.postMessage('ran','*')">
<svg><script>parent.postMessage('ran','*')</script><image href="${OUTSIDE}/svg.png"/><use href="${OUTSIDE}/use.svg#a"/></svg>
<iframe src="${OUTSIDE}/frame"></iframe><iframe srcdoc="<script>parent.parent.postMessage('ran','*')</script>"></iframe>
<object data="${OUTSIDE}/object"></object><embed src="${OUTSIDE}/embed"><video src="${OUTSIDE}/video" autoplay></video>
<form action="${OUTSIDE}/send" method="post"><input name="password" autofocus value="typed"><button accesskey="s">Sign in</button></form>
<a href="${OUTSIDE}/link" target="_top" ping="${OUTSIDE}/ping">Go on</a>
</body></html>`

test.describe('a hostile page in a replay', () => {
  test.beforeEach(({}, info) => {
    test.skip(info.project.name !== '1280x720', 'the size of the screen does not change what a page may do')
  })

  test.afterEach(({ page }) => page.unrouteAll({ behavior: 'ignoreErrors' }))

  const poison = (page: Page) =>
    page.route(PAGES, async (route) => {
      const real = await route.fetch({
        headers: { ...(await route.request().allHeaders()), 'sec-fetch-dest': 'iframe' },
      })
      expect(real.headers()['content-security-policy']).toMatch(/default-src 'none'.*; sandbox$/)
      await route.fulfill({ status: 200, headers: real.headers(), body: HOSTILE })
    })

  const watch = async (page: Page) => {
    const outside: string[] = []
    await page.route(`${OUTSIDE}/**`, async (route) => {
      outside.push(route.request().url())
      await route.abort()
    })
    await page.addInitScript(() => {
      if (window !== top) return
      addEventListener('message', (e) => Object.assign(window, { heard: e.data }))
    })
    await page.context().addCookies([{ name: 'session', value: 'secret', url: 'http://127.0.0.1' }])
    return outside
  }

  test('runs nothing, asks for nothing, sends nothing and reads nothing', async ({ page, baseURL }) => {
    const outside = await watch(page)
    await poison(page)
    await open(page, `${TEST}&retry=2&replay=0`)
    await expect(shown(page)).toBeVisible()
    const frame = page.frames().find((f) => f.url().includes('/page-'))
    await expect(frame?.locator('button') ?? page.locator('none')).toHaveText('Sign in')
    const box = await shown(page).boundingBox()
    if (!box) throw new Error('the page is not drawn')
    await page.mouse.click(box.x + box.width / 2, box.y + box.height * 0.25)
    await page.mouse.click(box.x + box.width / 2, box.y + box.height * 0.75)
    await page.keyboard.press('Alt+s')
    await page.waitForTimeout(600)
    expect(outside).toEqual([])
    expect(new URL(page.url()).origin).toBe(baseURL)
    expect(await page.evaluate(() => Reflect.get(window, 'heard') ?? Reflect.get(window, 'stolen'))).toBe(
      undefined,
    )
    expect(await frame?.evaluate(() => origin)).toBe('null')
    expect(await page.evaluate(() => document.querySelector('iframe')?.contentDocument)).toBeNull()
  })

  test('takes neither the focus nor a key of the viewer', async ({ page }) => {
    await watch(page)
    await poison(page)
    await open(page, `${TEST}&retry=2&replay=0`)
    await expect(shown(page)).toBeVisible()
    expect(await holder(page)).not.toBe('IFRAME')
    for (let i = 0; i < 40; i += 1) {
      await page.keyboard.press('Tab')
      expect(await holder(page)).not.toBe('IFRAME')
    }
    await page.locator('.crumb[aria-current]').click()
    await page.keyboard.press('ArrowLeft')
    await expect(chosen(page)).toContainText('Expect "toBeVisible"')
  })

  test('is not served to a tab of its own', async ({ page }) => {
    await open(page, `${TEST}&retry=2&replay=0`)
    const address = await shown(page).getAttribute('src')
    const answer = await page.goto(address ?? '')
    expect(answer?.status()).toBe(403)
    expect(answer?.headers()['content-type']).toContain('application/problem+json')
  })
})
