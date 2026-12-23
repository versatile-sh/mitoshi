import { describe, expect, it } from 'vite-plus/test'
import type { CacheUse, RunCaches } from '../../performance/cacheUses'
import type { StepView } from '../../../model/types'
import { job } from '../testViews'
import { cacheCount, drawnPieces, pieceText, stepOfPiece, stripOf, timedPieces, toneOf } from './strip'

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

const moment = (second: number): string => `2026-12-18T00:00:${String(second).padStart(2, '0')}Z`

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

  it('never folds a step that failed or a cache that missed', () => {
    const quick = [
      ...steps,
      step({ number: 6, duration_s: 0, conclusion: 'failure' }),
      step({ number: 7, kind: 'cache', duration_s: 0 }),
    ]
    const { pieces } = stripOf(job({ id: 1, step_views: quick }), caches(1, [use(7, 'missed')]), 0)
    expect(pieces.map((p) => [p.key, p.tone])).toEqual([
      [1, 'idle'],
      [3, 'work'],
      [6, 'fail'],
      [7, 'miss'],
      [2, 'idle'],
    ])
  })

  it('says the whole name of a step, however long, and no more of a short one than its label', () => {
    const long = `go test ${'./internal/some/package '.repeat(6)}`.trim()
    const titles = ['Run make', `Run ${long}`].map((name) => {
      const [piece] = stripOf(job({ id: 1, step_views: [step({ name })] }), undefined, 0).pieces
      return piece && pieceText(piece).title
    })
    expect(titles).toEqual(['make', `Run ${long}`])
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

describe('the pieces that are drawn', () => {
  const thin = Array.from({ length: 40 }, (_, i) =>
    step({ number: i + 1, kind: i % 2 ? 'setup' : 'test', duration_s: 1 }),
  )
  const long = step({ number: 50, kind: 'test', duration_s: 360 })

  it('are all of them where there is room', () => {
    const strip = stripOf(job({ id: 1, duration_s: 40, step_views: thin }), undefined, 0)
    expect(drawnPieces(strip, 400)).toHaveLength(40)
  })

  it('join where they would be too thin to see, and keep their steps and their time', () => {
    const strip = stripOf(job({ id: 1, duration_s: 400, step_views: [...thin, long] }), undefined, 0)
    const drawn = drawnPieces(strip, 240)
    expect(drawn.length).toBeLessThan(20)
    expect(drawn.every((p) => (p.seconds / 400) * 240 >= 2.5)).toBe(true)
    expect(drawn[0]?.steps.length).toBeGreaterThan(1)
  })

  it('keep a cache hit apart from the setup around it, however short it was', () => {
    const steps = [
      step({ number: 1, kind: 'setup', duration_s: 1 }),
      step({ number: 2, kind: 'cache', duration_s: 0.4 }),
      step({ number: 3, kind: 'setup', duration_s: 1 }),
      long,
    ]
    const strip = stripOf(job({ id: 1, duration_s: 362, step_views: steps }), caches(1, [use(2, 'exact')]), 0)
    expect(strip.pieces.map((p) => p.tone)).toEqual(['idle', 'hit', 'idle', 'work'])
    expect(drawnPieces(strip, 40).map((p) => p.tone)).toEqual(['hit', 'work'])
  })

  it('always keep a failure and a cache miss', () => {
    const steps = [
      step({ number: 1, kind: 'cache', duration_s: 1 }),
      step({ number: 2, kind: 'test', duration_s: 0, conclusion: 'failure' }),
      long,
    ]
    const strip = stripOf(
      job({ id: 1, duration_s: 361, step_views: steps }),
      caches(1, [use(1, 'missed')]),
      0,
    )
    expect(drawnPieces(strip, 20).map((p) => p.tone)).toEqual(['miss', 'fail', 'work'])
  })

  it('are never none for a job that took time', () => {
    const strip = stripOf(job({ id: 1, duration_s: 900, step_views: thin.slice(0, 1) }), undefined, 0)
    expect(drawnPieces(strip, 12)).toHaveLength(1)
  })
})

describe('the count of caches', () => {
  const facts = caches(1, [use(1, 'exact'), use(2, 'partial'), use(3, 'missed'), use(4, 'saved')])

  it('counts restores, leaves saves out and knows which step missed and which hit', () => {
    expect(cacheCount(facts, [1])).toEqual({
      hit: 2,
      miss: 1,
      first: { job: 1, step: 3 },
      firstHit: { job: 1, step: 1 },
    })
  })

  it('counts the jobs of a matrix together', () => {
    const [first] = facts.jobs
    const both = { ...facts, jobs: first ? [first, { ...first, jobId: 2 }] : [] }
    expect(cacheCount(both, [2, 1])).toEqual({
      hit: 4,
      miss: 2,
      first: { job: 2, step: 3 },
      firstHit: { job: 2, step: 1 },
    })
  })

  it('is empty without facts', () => {
    expect(cacheCount(facts, [2])).toEqual({ hit: 0, miss: 0, first: null, firstHit: null })
    expect(cacheCount(undefined, [1])).toEqual({ hit: 0, miss: 0, first: null, firstHit: null })
  })
})

describe('the pieces on a time axis', () => {
  const j = job({
    started_at: moment(0),
    duration_s: 40,
    step_views: [
      step({ number: 1, kind: 'setup', duration_s: 1, started_at: moment(0) }),
      step({ number: 2, kind: 'checkout', duration_s: 1, started_at: moment(3) }),
      step({ number: 3, kind: 'test', duration_s: 30, started_at: moment(5) }),
    ],
  })

  const at = (one: typeof j, px: number) => timedPieces(stripOf(one, undefined, 0, 0), px)

  it('stand where their steps ran, gaps included', () => {
    expect(at(j, 20).map((p) => [p.from, p.seconds])).toEqual([
      [0, 1],
      [3, 1],
      [5, 30],
    ])
  })

  it('join steps too thin to see and cover the time from the first to the last of them', () => {
    const [first, second] = at(j, 2)
    expect(first).toMatchObject({ from: 0, seconds: 4 })
    expect(first?.steps).toHaveLength(2)
    expect(second).toMatchObject({ from: 5, seconds: 30 })
  })

  it('open a step only when they stand for one', () => {
    const [first, second] = at(j, 2)
    expect(stepOfPiece(first)).toBeUndefined()
    expect(stepOfPiece(second)).toBe(3)
    expect(stepOfPiece(undefined)).toBeUndefined()
  })

  it('show a job without steps as one piece, and a job that never ran as none', () => {
    const bare = job({ started_at: moment(0), duration_s: 12 })
    const [only] = at(bare, 1)
    expect(only).toMatchObject({ tone: 'work', from: 0, seconds: 12 })
    expect(only && pieceText(only)).toEqual({ title: 'No steps reported', text: '12s' })
    expect(at(job({ status: 'queued' }), 1)).toEqual([])
  })
})
