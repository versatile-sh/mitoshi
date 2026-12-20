import { expect, test, type Page } from '@playwright/test'
import { REPO } from './pages'

const HEIGHT = 600
const PAGES: [string, number][] = [
  ['#/runs', 1],
  [`#/r/${REPO}/runs`, 1],
  ['#/cost', 0],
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

test.describe('sticky table header', () => {
  test.beforeEach(({}, info) => {
    test.skip(info.project.name !== '1280x720', 'one desktop size is enough for a scroll position check')
  })

  for (const [hash, minStuck] of PAGES) {
    test(`pins to the top of its panel body on ${hash}`, async ({ page }) => {
      await page.setViewportSize({ width: 1280, height: HEIGHT })
      await page.goto(`/?demo${hash}`)
      await page.waitForLoadState('networkidle')
      await page.locator('.dt.is-sticky th').first().waitFor()
      const stuck = (await probe(page)).filter((p) => p.scrolled)
      expect(stuck.length, `panels whose header reached the top on ${hash}`).toBeGreaterThanOrEqual(minStuck)
      for (const p of stuck) {
        expect(Math.abs(p.gap), `${p.id} header sits ${p.gap}px from the panel top`).toBeLessThanOrEqual(1)
      }
    })
  }
})
