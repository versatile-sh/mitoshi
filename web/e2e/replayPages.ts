import { expect, type Locator, type Page } from '@playwright/test'
import type { Replay, Step } from '../src/features/replay/types'
import { demoAnswer } from './demoAnswer'
import { settle } from './open'
import type { PageCase } from './pages'

const TEST = 'ea9c3f6d3e0c34f917334f1b7ab7a895'
const STEPS = 2_000
const LINES = 3_000

const edited = (edit: (r: Replay) => Partial<Replay>) => (page: Page) =>
  demoAnswer<Replay>(page, 'run/e2e/replay/*.json', (r) => ({ ...r, ...edit(r) }))

const long = (r: Replay): Partial<Replay> => {
  const total = STEPS * 20
  const last = r.steps.at(-1)
  const steps = Array.from({ length: STEPS }, (_, i): Step | undefined => {
    const s = r.steps[6 + (i % 10)]
    return (
      s && {
        ...s,
        parent: 0,
        name: `${s.name} in the ${i + 1}th round of a test that fills one form again and again`,
        target: `getByRole('row', { name: 'Delivery address number ${i + 1}' }).getByLabel('Street and house number')`,
        start_ms: i * 20,
        end_ms: i * 20 + 18,
      }
    )
  }).filter((s) => s !== undefined)
  const url = `https://shop.example.com/${'a-very-long-part-of-an-address/'.repeat(8)}cart`
  return {
    duration_ms: total,
    steps: last ? [...steps, { ...last, parent: 0, start_ms: total - 40, end_ms: total }] : steps,
    failed: steps.length + 1,
    pages: r.pages.map((p) => ({ ...p, url })),
    console: Array.from({ length: LINES }, (_, i) => ({
      at_ms: i * 13,
      level: i % 5 === 0 ? ('error' as const) : ('log' as const),
      text: `Message ${i} of a page that prints ${'very '.repeat(40)}long lines`,
      where: `${url}:1:1`,
      uncaught: false,
      test: false,
    })),
    requests: r.requests.length
      ? Array.from({ length: LINES }, (_, i) => ({
          ...(r.requests[i % r.requests.length] ?? r.requests[0]),
          at_ms: i * 13,
          url: `${url}?page=${i}`,
        }))
      : [],
    cut: ['steps', 'console', 'requests'],
  } as Partial<Replay>
}

const bare = (r: Replay): Partial<Replay> => ({
  tool: 'cypress',
  version: '15.2.0',
  steps: r.steps.slice(-1).map((s) => ({ ...s, parent: 0, before: 0, after: 0, source: [] })),
  failed: 1,
  pages: [],
  frames: [],
  console: [],
  requests: [],
  files: [],
  missing: ['pages', 'frames', 'console', 'requests', 'source'],
})

const unrecorded = (page: Page) =>
  demoAnswer<{ attempts: { media: object[] }[] }>(page, `run/e2e/test/${TEST}.json`, (d) => ({
    ...d,
    attempts: d.attempts.map((a) => ({ ...a, media: a.media.map((m) => ({ ...m, replay: false })) })),
  }))

/** Presses a target once the browser has drawn the place it scrolled to: before that a press can end in the frame that was there. */
export const press = async (page: Page, target: Locator) => {
  await target.scrollIntoViewIfNeeded()
  await settle(page)
  await target.click()
}

const drawn = async (page: Page) => {
  await expect(page.locator('iframe.replay-sheet.is-shown')).toHaveCount(1)
  await expect(page.locator('iframe.replay-sheet:not(.is-shown)')).toHaveCount(0)
}

const pick = (list: string) => async (page: Page) => {
  await drawn(page)
  await press(page, page.getByRole('listbox', { name: list }).getByRole('option').nth(3))
  await expect(page.locator('.replay-more')).toBeVisible()
  await drawn(page)
}

/** The replay of the failed test of the demo run: each list, two attempts, a very long one, one with nothing but a step, and none. */
export const replayPages = (tests: string): PageCase[] => {
  const at = (query: string) => `${tests}&test=${TEST}&${query}`
  return [
    { id: 'run-test-replay', place: at('retry=2&replay=0') },
    { id: 'run-test-replay-source', place: at('retry=2&replay=15&show=source') },
    {
      id: 'run-test-replay-network',
      place: at('retry=2&replay=15&side=before&show=network'),
      prepare: pick('Requests of the page'),
    },
    {
      id: 'run-test-replay-console',
      place: at('retry=2&replay=15&show=console'),
      prepare: pick('Messages of the console'),
    },
    { id: 'run-test-replay-compare', place: at('retry=1&replay=0&with=0&show=differences') },
    { id: 'run-test-replay-long', place: at('retry=2&replay=1200&show=steps'), mock: edited(long) },
    { id: 'run-test-replay-long-network', place: at('retry=2&replay=0&show=network'), mock: edited(long) },
    { id: 'run-test-replay-bare', place: at('retry=2&replay=0&show=console'), mock: edited(bare) },
    { id: 'run-test-replay-none', place: at('retry=2&replay=0'), mock: unrecorded },
  ]
}
