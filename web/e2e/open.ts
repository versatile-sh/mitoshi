import { expect, type Page } from '@playwright/test'
import { placeOf as placeIn } from '../src/app/address'

export const themes = ['light', 'dark'] as const
export type Theme = (typeof themes)[number]

const AVATAR =
  '<svg xmlns="http://www.w3.org/2000/svg" width="40" height="40"><rect width="40" height="40" fill="gray"/></svg>'

/** The demo asks GitHub for avatars; answering here keeps the network of the machine out of the results. */
const answerAvatars = (page: Page) =>
  page.route(
    (url) => url.hostname === 'github.com' || url.hostname === 'avatars.githubusercontent.com',
    (route) => route.fulfill({ contentType: 'image/svg+xml', body: AVATAR }),
  )

/** Sets the theme and whatever else the browser remembers, before the first page. */
export const seed = async (page: Page, theme: Theme, extra: Record<string, string> = {}) => {
  await answerAvatars(page)
  await page.addInitScript(
    ({ t, kv }) => {
      if (window.top !== window) return
      localStorage.setItem('mitoshi-theme', t)
      for (const [k, v] of Object.entries(kv)) localStorage.setItem(k, v)
    },
    { t: theme, kv: extra },
  )
}

/** Waits until nothing on the screen is going to change by itself. */
export const settle = async (page: Page) => {
  await page.locator('#content, .lg-page').first().waitFor({ state: 'attached' })
  await page.waitForLoadState('networkidle')
  await expect(page.locator('[aria-busy="true"]'))
    .toHaveCount(0, { timeout: 5_000 })
    .catch(() => undefined)
  await page.evaluate(() => document.fonts.ready.then(() => undefined))
  await page.evaluate(
    () => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))),
  )
}

/** The address of a page of the demo; `query` is what it has in common with every page, such as a time range or another sample (`demo=live`). */
export const at = (place: string, query = ''): string => {
  const shared = /\bdemo\b/.test(query) ? query : ['demo', query].filter(Boolean).join('&')
  return `${place}${place.includes('?') ? '&' : '?'}${shared}`
}

/** What the address bar says about the page on screen, without what it has in common with every page. */
export const placeOf = async (page: Page) =>
  placeIn(await page.evaluate(() => `${location.pathname}${location.search}`))

/** Goes to another page of the demo the way a link does, without loading the app again; `query` is as in `at`. */
export const goTo = (page: Page, place: string, query?: string) =>
  page.evaluate(
    (to) => {
      history.pushState(null, '', to)
      dispatchEvent(new PopStateEvent('popstate'))
    },
    at(place, query),
  )

/** Opens an address of the demo and waits for it to settle. */
export const open = async (page: Page, place: string, query?: string) => {
  await page.goto(at(place, query))
  await settle(page)
}
