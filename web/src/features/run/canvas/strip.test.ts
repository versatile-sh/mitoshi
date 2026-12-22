import { describe, expect, it } from 'vite-plus/test'
import type { CacheUse, RunCaches } from '../../performance/cacheUses'
import type { StepView } from '../../../model/types'
import { job } from '../testViews'
import { cacheCount, pieceText, stripOf, toneOf } from './strip'

const step = (over: Partial<StepView>): StepView => ({
  number: 1,
  name: 'Run make',
  status: 'completed',
  conclusion: 'success',
  duration_s: 10,
  pct_of_job: 0,
  kind: 'other',
  ...over,
})

const use = (at: number, result: CacheUse['result']): CacheUse => ({
  step: at,
  name: 'go',
  action: 'actions/cache',
  result,
  key: 'k',
  sizeBytes: 1024 * 1024,
  ms: 1500,
})

const caches = (jobId: number, uses: CacheUse[]): RunCaches => ({
  jobs: [{ jobId, name: '', state: 'read', uses }],
  pending: 0,
  reason: '',
})

describe('the colour of a step', () => {
  it('says how it ended before anything else', () => {
    const failed = step({ number: 1, kind: 'cache', conclusion: 'failure' })
    expect(toneOf(failed, use(1, 'exact'))).toBe('fail')
    expect(toneOf(step({ number: 1, status: 'in_progress' }), null)).toBe('live')
  })

  it('says what the cache did', () => {
    const s = step({ number: 1, kind: 'cache' })
    expect(
      (['exact', 'restored', 'partial', 'missed', 'not_restored', 'saved', 'kept'] as const).map((r) =>
        toneOf(s, use(1, r)),
      ),
    ).toEqual(['hit', 'hit', 'part', 'miss', 'miss', 'idle', 'idle'])
  })

  it('does not guess a hit or a miss with no facts', () => {
    expect(toneOf(step({ number: 1, kind: 'cache' }), null)).toBe('idle')
  })

  it('tells your work from what surrounds it', () => {
    const kinds = ['build', 'test', 'lint', 'other', 'setup', 'checkout', 'install', 'upload'] as const
    expect(kinds.map((kind) => toneOf(step({ number: 1, kind }), null))).toEqual([
      'work',
      'work',
      'work',
      'work',
      'idle',
      'idle',
      'idle',
      'idle',
    ])
  })
})

describe('the strip of a job', () => {
  const steps = [
    step({ number: 1, kind: 'setup', duration_s: 2 }),
    step({ number: 2, kind: 'other', duration_s: 0.2 }),
    step({ number: 3, kind: 'test', duration_s: 60 }),
    step({ number: 4, kind: 'other', duration_s: 0.4 }),
    step({ number: 5, kind: 'upload', duration_s: 0, conclusion: 'skipped' }),
  ]

  it('folds the steps under a second into one piece at the end', () => {
    const { pieces } = stripOf(job({ id: 1, step_views: steps }), undefined, 0)
    expect(pieces.map((p) => p.steps.length)).toEqual([1, 1, 2])
    const last = pieces.at(-1)
    expect(last && pieceText(last).title).toBe('2 short steps')
  })

  it('never folds a step that failed', () => {
    const failed = [...steps, step({ number: 6, duration_s: 0, conclusion: 'failure' })]
    const { pieces } = stripOf(job({ id: 1, step_views: failed }), undefined, 0)
    expect(pieces.some((p) => p.tone === 'fail' && p.key === 6)).toBe(true)
  })

  it('leaves room for what is still expected of a job that runs', () => {
    const live = job({
      id: 1,
      status: 'in_progress',
      duration_s: 30,
      progress: { level: 'estimated', pct: 50, basis: '', eta_s: 30 },
      step_views: [step({ number: 1, status: 'in_progress', duration_s: 30 })],
    })
    expect(stripOf(live, undefined, 10)).toMatchObject({ left: 20, total: 60 })
    expect(stripOf(live, undefined, 10).pieces[0]).toMatchObject({ tone: 'live', seconds: 40 })
  })

  it('says what the cache did in words', () => {
    const { pieces } = stripOf(job({ id: 1, step_views: steps }), caches(1, [use(1, 'missed')]), 0)
    expect(pieces[0] && pieceText(pieces[0]).text).toBe('2s · Cache miss, 1.0 MB in 2s')
  })
})

describe('the count of caches', () => {
  it('counts restores and leaves saves out', () => {
    const facts = caches(1, [use(1, 'exact'), use(2, 'partial'), use(3, 'missed'), use(4, 'saved')])
    expect(cacheCount(facts, 1)).toEqual({ hit: 2, miss: 1 })
    expect(cacheCount(facts, 2)).toEqual({ hit: 0, miss: 0 })
    expect(cacheCount(undefined, 1)).toEqual({ hit: 0, miss: 0 })
  })
})
