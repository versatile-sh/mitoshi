import { expect, test, type Page } from '@playwright/test'
import { at } from './open'
import { REPO } from './pages'

const HEIGHT = 600
const PAGES: [string, number][] = [
  ['/runs', 1],
  [`/r/${REPO}/runs`, 1],
  ['/cost', 0],
]

const FLOWING: [string, number][] = [
  ['/tests?tab=runs', 390],
  ['/tests?tab=tests', 390],
  ['/tests?tab=runs', 900],
  ['/tests?tab=tests', 900],
]

type Probe = { id: string; scrolled: boolean; gap: number }

const probe = (page: Page): Promise<Probe[]> =>
  page.evaluate(async () => {
    const settle = () =>
      new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done())))
    const bodies = [...document.querySelectorAll<HTMLElement>('.cell-body')].filter(
      (b) => b.querySelector('.dt.is-sticky th') && b.scrollHeight > b.clientHeight + 1,
    )
    const out: Probe[] = []
    for (const body of bodies) {
      const th = body.querySelector<HTMLElement>('.dt.is-sticky th')
      if (!th) continue
      body.scrollTop = 0
      await settle()
      const rest = th.getBoundingClientRect().top - body.getBoundingClientRect().top
      body.scrollTop = body.scrollHeight
      await settle()
      const gap = th.getBoundingClientRect().top - body.getBoundingClientRect().top
      out.push({
        id: body.parentElement?.id ?? body.className,
        scrolled: body.scrollTop > rest,
        gap,
      })
    }
    return out
  })

/** What shows over a pinned header while its rows go by under it. */
const showsThrough = (page: Page): Promise<string[]> =>
  page.evaluate(() => {
    const body = [...document.querySelectorAll<HTMLElement>('.cell-body')].find(
      (b) => b.querySelector('.dt.is-sticky th') && b.scrollHeight > b.clientHeight + 1,
    )
    if (!body) return ['no panel with a pinned header scrolls']
    const heads = [...body.querySelectorAll<HTMLElement>('.dt.is-sticky th')]
    const seen = new Set<string>()
    for (let top = 0; top < 240; top += 4) {
      body.scrollTop = top
      for (const th of heads) {
        const box = th.getBoundingClientRect()
        for (let x = box.left + 4; x < box.right; x += 8)
          for (let y = box.top + 4; y < box.bottom; y += 8) {
            const hit = document.elementFromPoint(x, y)
            if (hit && !th.contains(hit)) seen.add(`${hit.tagName} ${hit.getAttribute('class') ?? ''}`)
          }
      }
    }
    return [...seen]
  })

/** Where the bars of the page end and the head of its table begins once the page is scrolled, and what a pointer finds on that head. */
const underTheBars = (page: Page) =>
  page.evaluate(async () => {
    const content = document.querySelector<HTMLElement>('.shell-content')
    const head = document.querySelector<HTMLElement>('.dt.is-sticky th')
    const bars = [...document.querySelectorAll('.page-bars, .page-bars > .section-tabs')].find(
      (el) => el.getBoundingClientRect().height > 0,
    )
    if (!content || !head || !bars) throw new Error('no list under the bars of a page')
    content.scrollTo({ top: 700, behavior: 'instant' })
    await new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done())))
    const at = head.getBoundingClientRect()
    const hit = document.elementFromPoint(at.left + at.width / 2, at.top + at.height / 2)
    return {
      scrolled: content.scrollTop,
      gap: at.top - bars.getBoundingClientRect().bottom,
      seen: head.contains(hit),
    }
  })

test.describe('sticky table header', () => {
  test.beforeEach(({}, info) => {
    test.skip(info.project.name !== '1280x720', 'one desktop size is enough for a scroll position check')
  })

  for (const place of ['/runs', '/tests?tab=tests', '/tests?tab=errors']) {
    test(`hides the rows that go by under it on ${place}`, async ({ page }) => {
      await page.setViewportSize({ width: 1280, height: HEIGHT })
      await page.goto(at(place))
      await page.waitForLoadState('networkidle')
      await page.locator('.dt.is-sticky th').first().waitFor()
      expect(await showsThrough(page)).toEqual([])
    })
  }

  for (const [place, width] of FLOWING) {
    test(`stays under the bars of the page on ${place} at ${width} px`, async ({ page }) => {
      await page.setViewportSize({ width, height: 844 })
      await page.goto(at(place))
      await page.locator('.dt.is-sticky th').first().waitFor()
      const { scrolled, gap, seen } = await underTheBars(page)
      expect(scrolled, 'the page scrolls').toBe(700)
      expect(Math.abs(gap), `the head stands ${gap}px from the bars`).toBeLessThanOrEqual(1)
      expect(seen, 'nothing lies over the head').toBe(true)
    })
  }

  for (const [place, minStuck] of PAGES) {
    test(`pins to the top of its panel body on ${place}`, async ({ page }) => {
      await page.setViewportSize({ width: 1280, height: HEIGHT })
      await page.goto(at(place))
      await page.waitForLoadState('networkidle')
      await page.locator('.dt.is-sticky th').first().waitFor()
      const stuck = (await probe(page)).filter((p) => p.scrolled)
      expect(stuck.length, `panels whose header reached the top on ${place}`).toBeGreaterThanOrEqual(minStuck)
      for (const p of stuck) {
        expect(Math.abs(p.gap), `${p.id} header sits ${p.gap}px from the panel top`).toBeLessThanOrEqual(1)
      }
    })
  }
})
