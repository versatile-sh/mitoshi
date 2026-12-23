import { expect, test, type Locator, type Page } from '@playwright/test'
import { demoAnswer } from './demoAnswer'
import { open, seed } from './open'
import { choose, REPO, RUN } from './pages'

type Seen = {
  shifts: { value: number; who: string }[]
  longest: number
  most: number
  properties: string[]
}

const HOME = '/'
const RUNS = '/runs'
const REPOS = '/repos'
const MANY = 300

/** More rows than two screens can show. */
const ON_SCREEN = 60

const LONGEST_MS = 320

/** The longest movement and some frames to spare. */
const OVER_MS = 400

/** A slow machine, where a page change that does not wait for the page shows. */
const SLOW = 4

/** What changes without a new layout. */
const PAINT = new Set(['transform', 'opacity', 'fill', 'stroke', 'visibility', 'boxShadow', 'd'])

type Moved = { node?: Node; previousRect: DOMRectReadOnly; currentRect: DOMRectReadOnly }

/** Records every layout shift, also the ones right after a click that the browser would forgive, but not the tools of a head that only get more empty room at their start, how many parts move at once, and of every movement how long it takes and what it changes. */
const watch = (page: Page) =>
  page.evaluate(() => {
    const seen: Seen = { shifts: [], longest: 0, most: 0, properties: [] }
    Object.assign(window, { seen })
    new PerformanceObserver((list) => {
      for (const e of list.getEntries()) {
        const { value, sources } = e as PerformanceEntry & { value: number; sources: Moved[] }
        const moved = sources.filter(({ node, previousRect: a, currentRect: b }) => {
          const tools = node instanceof Element && node.matches('.cell-actions')
          return !(tools && a.right === b.right && a.top === b.top && a.bottom === b.bottom)
        })
        if (moved.length === 0) continue
        const node = moved[0]?.node
        const el = node instanceof Element ? node : node?.parentElement
        seen.shifts.push({ value, who: el?.outerHTML.slice(0, 160) ?? '' })
      }
    }).observe({ type: 'layout-shift' })
    const about = ['offset', 'computedOffset', 'easing', 'composite', 'transformOrigin']
    const look = () => {
      let now = 0
      for (const { effect, timeline } of document.getAnimations()) {
        const { endTime, iterations } = effect?.getComputedTiming() ?? {}
        if (!(timeline instanceof DocumentTimeline) || iterations === Infinity) continue
        now += 1
        seen.longest = Math.max(seen.longest, Number(endTime))
        if (effect instanceof KeyframeEffect)
          for (const name of effect.getKeyframes().flatMap((k) => Object.keys(k)))
            if (!about.includes(name) && !seen.properties.includes(name)) seen.properties.push(name)
      }
      seen.most = Math.max(seen.most, now)
      requestAnimationFrame(look)
    }
    look()
  })

const seenBy = (page: Page) => page.evaluate(() => (window as unknown as { seen: Seen }).seen)

/** What still moves, apart from what a scroll drives and the marks of a run that is under way. */
const moving = (page: Page) =>
  page.evaluate(() =>
    document
      .getAnimations()
      .filter((a) => a.playState === 'running' && a.timeline instanceof DocumentTimeline)
      .filter((a) => a.effect?.getComputedTiming().iterations !== Infinity)
      .map((a) => {
        const target = a.effect instanceof KeyframeEffect ? a.effect.target : null
        return target?.outerHTML.slice(0, 120) ?? ''
      }),
  )

const ghosts = (page: Page) => page.locator('[data-ghost]')

type Frame = { fading: boolean; title: string; rolling: number; faint: string[]; left: number }

/** Records every frame of a page change: which page has the title, whether it still fades in, the figures that are not there whole, and how much of another page stands beside it. */
const watchOpening = (page: Page) =>
  page.evaluate(() => {
    const frames: Frame[] = []
    Object.assign(window, { frames })
    const whole = (el: Element | null): boolean =>
      el === null ||
      el.matches('.page') ||
      (Number(getComputedStyle(el).opacity) === 1 && whole(el.parentElement))
    const look = () => {
      frames.push({
        fading: document.querySelector('#content .page')?.getAnimations()[0]?.playState === 'running',
        title: document.querySelector('#content h1')?.textContent ?? '',
        rolling: document.querySelectorAll('.roll-copy').length,
        faint: Array.from(document.querySelectorAll('#content .stat-figure'))
          .filter((f) => !whole(f))
          .map((f) => f.textContent),
        left:
          document.querySelectorAll('#content [data-ghost]').length +
          document.querySelectorAll('#content .page').length -
          1 +
          document
            .getAnimations()
            .filter(
              ({ effect }) =>
                effect instanceof KeyframeEffect && effect.pseudoElement?.startsWith('::view-transition'),
            ).length,
      })
      requestAnimationFrame(look)
    }
    look()
  })

const framesOf = (page: Page) => page.evaluate(() => (window as unknown as { frames: Frame[] }).frames)

const slowDown = async (page: Page, rate: number) => {
  const session = await page.context().newCDPSession(page)
  await session.send('Emulation.setCPUThrottlingRate', { rate })
}

const menuItem = (page: Page, name: string): Locator =>
  page
    .getByRole('navigation')
    .first()
    .getByRole('link', { name: new RegExp(`^${name}`) })

const rest = async (page: Page) => {
  await page.waitForTimeout(OVER_MS)
  await expect.poll(() => moving(page)).toEqual([])
  await expect(ghosts(page)).toHaveCount(0)
}

const tab = (page: Page, name: RegExp): Locator => page.getByRole('tab', { name })

const pickRange = async (page: Page, name: RegExp) => {
  await page.getByRole('button', { name: /^Time range/ }).click()
  await page.getByRole('button', { name }).click()
}

const crowd = (many: number) => (page: Page) =>
  demoAnswer<{ repos: Record<string, unknown>[] }>(page, 'overview.json', (body) => ({
    ...body,
    repos: Array.from({ length: many }, (_, i) => ({
      ...body.repos[0],
      repo: `versatile-sh/repository-${String((i * 7 + 3) % many).padStart(3, '0')}`,
      p50_duration_s: 60 + ((i * 37) % 900),
      running: 0,
      queued: 0,
    })),
  }))

/** Answers with a run that goes on, and from the second time on with that run finished and one more. */
const newRun = async (page: Page) => {
  let asked = 0
  await demoAnswer<Record<string, unknown>[]>(page, 'runs.json', ([newest, ...older]) => {
    asked += 1
    if (asked === 1) return [{ ...newest, status: 'in_progress', conclusion: undefined }, ...older]
    const done = { ...newest, status: 'completed', conclusion: 'success' }
    return [{ ...done, id: 1, number: 1200, conclusion: 'failure' }, done, ...older]
  })
}

type Change = {
  name: string
  place: string
  prepare?: (page: Page) => Promise<unknown>
  act: (page: Page) => Promise<void>
  /** Only rows that stay are on screen afterwards: they move, and nothing new fades in. */
  staysOnly?: boolean
}

const changes: Change[] = [
  { name: 'another tab of a repository', place: `/r/${REPO}`, act: (p) => tab(p, /^Runs/).click() },
  { name: 'another tab of a run', place: `/run/${RUN}`, act: (p) => tab(p, /^Jobs/).click() },
  {
    name: 'another attempt of a test',
    place: `/run/${RUN}?tab=tests&test=9dfa2ec86c9f9c35a6307b106fa2df0d`,
    act: (p) =>
      p
        .getByRole('tab', { selected: false, name: /^Attempt/ })
        .first()
        .click(),
  },
  { name: 'another view of a tab', place: `/r/${REPO}/trends`, act: choose('Trends view', 'Health') },
  {
    name: 'a filter that hides rows',
    place: RUNS,
    act: choose('Status', 'Failed'),
    staysOnly: true,
  },
  {
    name: 'a search',
    place: RUNS,
    act: async (p) => {
      const field = p.getByPlaceholder(/^Search runs/)
      const before = await field.boundingBox()
      await field.fill('shard')
      await expect(p.getByText(/^\d+ of \d+ runs$/)).toBeVisible()
      expect(await field.boundingBox()).toEqual(before)
    },
    staysOnly: true,
  },
  { name: 'another time range', place: HOME, act: (p) => pickRange(p, /7 days/) },
  { name: 'another tab of the settings', place: '/settings', act: (p) => p.getByRole('tab').nth(1).click() },
  {
    name: 'a filter of the repositories',
    place: REPOS,
    prepare: crowd(12),
    act: (p) => p.getByLabel('Search repositories').fill('-01'),
  },
  {
    name: 'an insight that opens',
    place: '/insights',
    act: (p) => p.locator('.ins-toggle[aria-expanded="false"]').first().click(),
  },
  {
    name: 'runs that arrive',
    place: RUNS,
    prepare: newRun,
    act: (p) =>
      p
        .getByRole('button', { name: /^Refresh/ })
        .first()
        .click(),
  },
]

const sort = (page: Page) => page.getByRole('button', { name: 'Repository', exact: true }).click()

const firstRow = (page: Page) => page.locator('tbody tr').first()

test.describe('movement', () => {
  test.use({ reducedMotion: 'no-preference' })

  test.beforeEach(async ({ page }, info) => {
    test.skip(info.project.name !== '1440x900', 'one size is enough for a behaviour check')
    await seed(page, 'light')
  })

  for (const { name, place, prepare, act, staysOnly } of changes)
    test(`moves without a shift, by paint alone and within a third of a second for ${name}`, async ({
      page,
    }) => {
      await prepare?.(page)
      await open(page, place)
      await rest(page)
      await watch(page)
      await act(page)
      await rest(page)
      const { shifts, longest, properties } = await seenBy(page)
      expect(shifts).toEqual([])
      expect(longest).toBeGreaterThan(0)
      expect(longest).toBeLessThanOrEqual(LONGEST_MS)
      expect(properties).toContain(staysOnly ? 'transform' : 'opacity')
      expect(properties.filter((p) => !PAINT.has(p) && !/color$/i.test(p))).toEqual([])
    })

  test('opens a page whole: its title comes with the fade, and its figures stand from the first frame', async ({
    page,
  }) => {
    await open(page, REPOS)
    await rest(page)
    await slowDown(page, SLOW)
    await watchOpening(page)
    await menuItem(page, 'Home').click()
    await expect(page.locator('#content .stat-figure').first()).toBeVisible()
    await page.waitForTimeout(2 * OVER_MS)
    await rest(page)
    const frames = await framesOf(page)
    const opened = frames.findIndex((f) => f.title === 'Home')
    expect(frames[opened]?.fading).toBe(true)
    expect(frames.slice(opened).map((f) => f.title)).not.toContain('Repositories')
    expect(frames.filter((f) => f.rolling > 0)).toEqual([])
    expect(frames.flatMap((f) => f.faint)).toEqual([])
  })

  test('leaves nothing of the old page beside the new one', async ({ page }) => {
    await open(page, REPOS)
    await rest(page)
    await watchOpening(page)
    await menuItem(page, 'Runs').click()
    await expect(page.getByRole('heading', { name: 'Runs', exact: true })).toBeVisible()
    await rest(page)
    const frames = await framesOf(page)
    expect(frames.some((f) => f.title === 'Runs')).toBe(true)
    expect(frames.filter((f) => f.left > 0)).toEqual([])
  })

  test('names the page that opens while its code is on the way', async ({ page }) => {
    let arrive: () => void = () => undefined
    const held = new Promise<void>((done) => {
      arrive = done
    })
    await page.route(/AlertingPage-[^/]+\.js$/, async (route) => {
      await held
      await route.continue()
    })
    await page.goto('/alerting?demo')
    const title = page.locator('#content h1')
    await expect(title).toHaveText('Alerting')
    await expect(page.locator('#content .skeleton').first()).toBeVisible()
    await expect(page.locator('#content .cell-title')).toHaveCount(0)
    arrive()
    await expect(page.locator('#content .cell-title').first()).toBeVisible()
    await expect(title).toHaveText('Alerting')
  })

  test('shows the new tab at once and ends with nothing of the old one', async ({ page }) => {
    await open(page, `/r/${REPO}`)
    await tab(page, /^Trends/).click()
    await tab(page, /^Failures/).click()
    await tab(page, /^Insights/).click()
    await expect(tab(page, /^Insights/)).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByRole('tabpanel')).toHaveCount(1)
    await rest(page)
  })

  test('lets the reader use a page that is still fading in', async ({ page }) => {
    await open(page, HOME)
    await page.evaluate(() => {
      for (const a of ['Repositories', 'Runs']) {
        const link = Array.from(document.querySelectorAll<HTMLElement>('.nav-item')).find(
          (n) => n.textContent?.startsWith(a) ?? false,
        )
        link?.click()
      }
    })
    await expect(page.getByRole('heading', { name: 'Runs', exact: true })).toBeVisible()
    await rest(page)
  })

  test('keeps a dialog whole while it fades out', async ({ page }) => {
    await open(page, '/?tab=trends')
    await page.getByRole('button', { name: 'Menu of Run duration', exact: true }).click()
    await page.getByRole('menuitem', { name: 'Show as table' }).click()
    const dialog = page.getByRole('dialog', { name: 'Run duration as a table', exact: true })
    await expect(dialog.getByRole('table')).toBeVisible()
    await rest(page)
    const heights = page.evaluate(
      () =>
        new Promise<number[]>((done) => {
          const seen: number[] = []
          const look = () => {
            const box = document.querySelector<HTMLElement>('[role="dialog"]')
            if (box?.checkVisibility()) seen.push(box.offsetHeight)
            if (box) requestAnimationFrame(look)
            else done(seen)
          }
          look()
        }),
    )
    await page.keyboard.press('Escape')
    const seen = await heights
    expect(seen.length).toBeGreaterThan(1)
    expect(seen.filter((h) => h !== seen[0])).toEqual([])
  })

  test('glides the rows of a sorted table, and only the ones on screen', async ({ page }) => {
    await crowd(MANY)(page)
    await open(page, REPOS)
    await expect(page.locator('tbody tr')).not.toHaveCount(1)
    await sort(page)
    await rest(page)
    const before = await firstRow(page).textContent()
    await watch(page)
    await sort(page)
    await expect(firstRow(page)).not.toHaveText(before ?? '')
    await rest(page)
    const { most } = await seenBy(page)
    expect(most).toBeGreaterThan(0)
    expect(most).toBeLessThan(ON_SCREEN)
  })
})

test.describe('movement for a reader who asked for less', () => {
  test.beforeEach(async ({ page }, info) => {
    test.skip(info.project.name !== '1440x900', 'one size is enough for a behaviour check')
    await seed(page, 'light')
  })

  for (const { name, place, prepare, act } of changes)
    test(`does not happen for ${name}`, async ({ page }) => {
      await prepare?.(page)
      await open(page, place)
      await act(page)
      expect(await ghosts(page).count()).toBe(0)
      const moved = await page.evaluate(
        () =>
          document.getAnimations().filter((a) => {
            const { duration, iterations } = a.effect?.getComputedTiming() ?? {}
            return a.timeline instanceof DocumentTimeline && iterations !== Infinity && Number(duration) > 1
          }).length,
      )
      expect(moved).toBe(0)
    })
})
