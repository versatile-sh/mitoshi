import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../../app/store'
import type { JobView, RunView } from '../../../model/types'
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

const draw = (jobs: Partial<JobView>[], caches?: RunCaches, going: RunView | null = null): string => {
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
          dim={false}
        />
      </ul>
    </Provider>,
  )
}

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
