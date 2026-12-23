import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import type { BaseDelta, WorkflowDelta } from './baseline'
import { deltasOf } from './PrOverview'
import { PrTiles, PrTimes } from './PrTiles'
import { prSummary } from './testData'
import { verdictOf } from './verdict'

vi.stubGlobal('location', { pathname: '/', search: '' })

const words = (html: string): string => html.replaceAll(/<[^>]*>/g, ' ').replaceAll(/\s+/g, ' ')

const checks = {
  total: 10,
  success: 7,
  failure: 1,
  running: 2,
  queued: 0,
  skipped: 0,
  cancelled: 0,
  state: 'failure' as const,
  required_failing: ['lint'],
}

describe('PrTiles', () => {
  const html = renderToStaticMarkup(
    <PrTiles
      conditions={verdictOf(prSummary({ checks }), undefined).conditions}
      tests={{ words: '2 new failures', note: '6 of 9 passed', tone: 'danger' }}
      to={{ checks: '/pr/o/r/7?tab=pipeline&run=1', tests: '/pr/o/r/7?tab=tests' }}
    />,
  )

  it('always has four of them, so that the row is full', () => {
    expect(html.match(/<section id="pr-state-/g)).toHaveLength(4)
  })
  it('leads from a state to the place where it is shown whole', () => {
    expect(html).toContain('aria-label="Open the pipeline: Checks 1 required failing"')
    expect(html).toContain('aria-label="Open the tests: Tests 2 new failures"')
  })
  it('says that it still reads what nobody knows yet, and leads nowhere from there', () => {
    expect(words(html)).toMatch(/Review .*– Reading the reviews/)
    expect(html.match(/class="route-link row-link"/g)).toHaveLength(2)
  })
})

const against = (run: number, pct: number): WorkflowDelta => ({
  run,
  workflow: 'ci',
  head_s: 100 + pct,
  base_s: 100,
  pct,
  samples: 3,
})

const drawTimes = (
  queue_s: number | null,
  cost_usd: number | null,
  green = { seconds: 432_000, over: false },
  delta: BaseDelta | null = null,
) =>
  words(
    renderToStaticMarkup(
      <PrTimes
        figures={{
          wall: { seconds: 1180, run: 1, workflow: 'ci', runs: 2 },
          queue_s,
          runner: { seconds: 6960, jobs: 31 },
          cost_usd,
        }}
        delta={delta}
        green={green}
      />,
    ),
  )

describe('PrTimes', () => {
  it('keeps its four places and says why a figure is not known', () => {
    const out = drawTimes(null, null)
    expect(out).toContain('ci, the longest of 2 runs')
    expect(out).toContain('Not reported for these runs')
    expect(out).toContain('31 jobs added up ')
    expect(out).toContain('So far, not green yet')
  })
  it('compares the run it names, also when an earlier run has the same workflow', () => {
    const workflows = [against(2, 314), against(1, 50)]
    const delta: BaseDelta = { base: 'main', head_s: 564, base_s: 200, pct: 182, workflows, cost: null }
    expect(drawTimes(33, null, undefined, delta)).toContain('+50%')
    expect(deltasOf(delta).get(2)?.pct).toBe(314)
    expect(deltasOf({ ...delta, workflows: [against(1, 50)] }).size).toBe(0)
  })
  it('writes days and hours for a pull request that takes long, as everywhere', () => {
    expect(drawTimes(33, null, { seconds: 6.4 * 86_400, over: true })).toContain(' 6 d 10 h ')
    expect(drawTimes(33, null, { seconds: 29 * 3600 + 180, over: true })).toContain(' 29 h 03 m ')
  })
  it('adds the price to the time of the jobs when it is known', () => {
    expect(drawTimes(33, 3.42)).toContain('31 jobs added up · $3.42')
  })
})
