import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { runHref } from '../../../app/route'
import { createStore } from '../../../app/store'
import type { JobView, RunView, StepView } from '../../../model/types'
import { thingAt } from '../../context/target'
import type { RunCaches } from '../../performance/cacheUses'
import { job, view } from '../testViews'
import { CanvasNode } from './CanvasNode'
import type { Box } from './plan'

const missed: RunCaches = {
  jobs: [
    {
      jobId: 2,
      name: '',
      state: 'read',
      uses: [
        { step: 3, name: '', action: 'actions/cache', result: 'missed', key: '', sizeBytes: null, ms: null },
      ],
    },
  ],
  pending: 0,
  reason: '',
}

const caching: StepView = {
  number: 1,
  name: 'Run actions/cache',
  status: 'completed',
  conclusion: 'success',
  duration_s: 60,
  pct_of_job: 100,
  kind: 'cache',
}

const draw = (
  jobs: Partial<JobView>[],
  caches?: RunCaches,
  going: RunView | null = null,
  bare = false,
): string => {
  const box: Box = {
    id: 'race',
    name: 'race',
    legs: jobs.map((j, i) => ({ job: job({ id: i + 1, name: `race (${i})`, ...j }), name: String(i) })),
  }
  return renderToStaticMarkup(
    <Provider store={createStore()}>
      <ul>
        <CanvasNode
          box={box}
          at={{ id: 'race', x: 10, y: 20, width: 264, height: 80 }}
          caches={caches}
          going={going}
          picked={2}
          stop={1}
          after="after build"
          bare={bare}
        />
      </ul>
    </Provider>,
  )
}

const run = { repo: 'o/r', id: 5, attempt: 2 }

const thingsIn = (out: string) =>
  [...out.matchAll(/<(\w+)[^>]*? class="([\w-]+)[^>]*? data-context="([^"]+)"/g)].map(
    ([, , part, address]) => {
      const { kind, ...of } = thingAt((address ?? '').replaceAll('&amp;', '&'), runHref(run)) ?? {
        kind: null,
      }
      return [part, kind, 'job' in of ? of.job : null, 'step' in of ? of.step : null]
    },
  )

const sharesIn = (out: string): number[] => [...out.matchAll(/flex-grow:(\d+)/g)].map((m) => Number(m[1]))

describe('CanvasNode', () => {
  it('says under a matrix that a cache missed, and leads to the step that found nothing', () => {
    const out = draw([{}, {}], missed)
    expect(out).toMatch(/class="strip-note strip-cache is-miss" data-job="2" data-piece="3"/)
    expect(out).toContain('Open its log in race 1')
  })

  it('gives every job of a matrix a button of its own and marks the picked one', () => {
    const out = draw([{}, {}, {}])
    expect(out.match(/class="cv-leg"/g)).toHaveLength(3)
    expect(out).toMatch(/class="cv-leg" data-job="2" aria-pressed="true"/)
    expect(out.match(/tabindex="0"/gi)).toHaveLength(1)
  })

  it('says what its menu is about: the job, the step of a piece, the step that missed', () => {
    const step_views = [{ ...caching, number: 3 }]
    const started_at = '2026-12-18T00:00:00Z'
    expect(thingsIn(draw([{ started_at, duration_s: 60, step_views }]))).toEqual([
      ['cv-job', 'job', 1, null],
      ['strip-piece', 'step', 1, 3],
    ])
    expect(thingsIn(draw([{ conclusion: 'skipped' }, { conclusion: 'skipped' }], missed))).toEqual([
      ['cv-job', 'job', 1, null],
      ['cv-leg', 'job', 1, null],
      ['cv-leg', 'job', 2, null],
      ['cv-foot', 'job', 1, null],
      ['strip-note', 'step', 2, 3],
    ])
  })

  it('keeps its place and its state while its turn to be drawn has not come', () => {
    const failed = [{ conclusion: 'failure' as const }]
    const whole = draw(failed)
    const bare = draw(failed, undefined, null, true)
    const box = /<li class="cv-node is-failed" style="[^"]+" data-box="race">/
    expect(bare.match(box)?.[0]).toBe(whole.match(box)?.[0])
    expect(bare).toMatch(/data-box="race"><\/li>/)
  })

  it('tells a screen reader what a job waited for', () => {
    expect(draw([{}])).toContain('<span class="visually-hidden">after build</span>')
  })
})

describe('a node of a run that goes on', () => {
  const at = '2026-12-18T00:01:00Z'
  const live = { status: 'in_progress', started_at: '2026-12-18T00:00:00Z', duration_s: 60 } as const
  const going: RunView = { ...view([]), at }

  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(Date.parse(at) + 12_000)
  })
  afterEach(() => {
    vi.useRealTimers()
  })

  it('counts its time from the report to now', () => {
    expect(draw([live], undefined, going)).toContain('<em class="mono">1m 12s</em>')
    expect(draw([live])).toContain('<em class="mono">1m 00s</em>')
  })

  it('fills its strip with what still runs, next to what was expected', () => {
    const expected = { ...live, progress: { level: 'estimated', pct: 50, basis: '', eta_s: 60 } } as const
    expect(sharesIn(draw([expected]))).toEqual([6000, 6000])
    expect(sharesIn(draw([expected], undefined, going))).toEqual([7200, 4800])
  })

  it('leaves the jobs of a matrix that ended as they were', () => {
    const out = draw([live, { started_at: at, duration_s: 30 }], undefined, going)
    expect(out).toContain('<em class="mono">30s</em>')
    expect(out.match(/<em class="mono">1m 12s<\/em>/g)).toHaveLength(2)
  })
})
