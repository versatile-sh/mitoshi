import { describe, expect, it } from 'vite-plus/test'
import type { RunSummary } from '../../model/types'
import { BASE_SAMPLES, baseDelta, greenAt, openToGreen, toGreen } from './baseline'
import type { Check, CheckRollup, PrDetail } from './types'

let seq = 0

const run = (over: Partial<RunSummary> = {}): RunSummary => ({
  provider: 'github',
  repo: 'o/r',
  id: ++seq,
  attempt: 1,
  workflow: 'ci',
  branch: 'main',
  status: 'completed',
  conclusion: 'success',
  created_at: '2026-12-17T10:00:00Z',
  duration_s: 100,
  jobs_done: 3,
  jobs_total: 3,
  findings: 0,
  ...over,
})

const rollup = (state: CheckRollup['state']): CheckRollup => ({
  total: 2,
  success: 2,
  failure: 0,
  running: 0,
  queued: 0,
  skipped: 0,
  cancelled: 0,
  state,
  required_failing: [],
})

const check = (completed_at?: string): Check => ({
  id: ++seq,
  name: 'test',
  app: 'github-actions',
  status: 'completed',
  conclusion: 'success',
  duration_s: 60,
  url: '',
  required: false,
  annotations_count: 0,
  ...(completed_at ? { completed_at } : {}),
})

const detail = (over: Partial<PrDetail> = {}, state: CheckRollup['state'] = 'success'): PrDetail => ({
  pr: {
    repo: 'o/r',
    number: 9,
    title: 't',
    author: 'amy',
    branch: 'feat/x',
    base: 'main',
    state: 'open',
    draft: false,
    url: '',
    updated_at: '2026-12-18T10:00:00Z',
    head_sha: 'a'.repeat(40),
    checks: rollup(state),
  },
  runs: [],
  checks: [],
  ...over,
})

describe('baseDelta', () => {
  it('compares each successful head run with the median of the same workflow on the base branch', () => {
    const d = baseDelta(detail({ runs: [run({ id: 77, branch: 'feat/x', duration_s: 90 })] }), [
      run({ duration_s: 100 }),
      run({ duration_s: 120 }),
      run({ duration_s: 80 }),
    ])
    expect(d).toMatchObject({ base: 'main', head_s: 90, base_s: 100, pct: -10 })
    expect(d?.workflows).toEqual([{ run: 77, workflow: 'ci', head_s: 90, base_s: 100, pct: -10, samples: 3 }])
  })
  it('matches workflow names without case and ignores failed, cancelled and other-branch runs', () => {
    const d = baseDelta(detail({ runs: [run({ workflow: 'CI', branch: 'feat/x', duration_s: 200 })] }), [
      run({ duration_s: 100 }),
      run({ duration_s: 900, conclusion: 'failure' }),
      run({ duration_s: 900, conclusion: 'cancelled' }),
      run({ duration_s: 900, branch: 'dev' }),
    ])
    expect(d?.base_s).toBe(100)
    expect(d?.pct).toBe(100)
  })
  it(`keeps only the ${BASE_SAMPLES} newest base runs`, () => {
    const old = Array.from({ length: 5 }, () =>
      run({ duration_s: 10_000, created_at: '2026-12-01T00:00:00Z' }),
    )
    const recent = Array.from({ length: BASE_SAMPLES }, () => run({ duration_s: 100 }))
    expect(
      baseDelta(detail({ runs: [run({ branch: 'feat/x' })] }), [...old, ...recent])?.workflows[0],
    ).toMatchObject({
      base_s: 100,
      samples: BASE_SAMPLES,
    })
  })
  describe('with costs on every matched run', () => {
    it('compares the cost too', () => {
      const d = baseDelta(detail({ runs: [run({ branch: 'feat/x', cost_usd: 3 })] }), [run({ cost_usd: 2 })])
      expect(d?.cost).toEqual({ head: 3, base: 2, pct: 50 })
    })
  })
  describe('without a cost on one side', () => {
    it('leaves the cost out', () => {
      expect(
        baseDelta(detail({ runs: [run({ branch: 'feat/x' })] }), [run({ cost_usd: 2 })])?.cost,
      ).toBeNull()
    })
  })
  it('is null when no workflow has a baseline or no head run succeeded', () => {
    expect(baseDelta(detail({ runs: [run({ branch: 'feat/x', workflow: 'lint' })] }), [run()])).toBeNull()
    expect(
      baseDelta(detail({ runs: [run({ branch: 'feat/x', status: 'in_progress' })] }), [run()]),
    ).toBeNull()
  })
})

describe('greenAt and openToGreen', () => {
  it('take the last check to complete', () => {
    const d = detail({ checks: [check('2026-12-18T10:00:00Z'), check('2026-12-18T10:05:00Z')] })
    expect(greenAt(d)).toBe(Date.parse('2026-12-18T10:05:00Z'))
    expect(openToGreen(d, '2026-12-18T09:05:00Z')).toBe(3600)
  })
  it('fall back to the end of the runs', () => {
    const d = detail({ runs: [run({ created_at: '2026-12-18T10:00:00Z', duration_s: 120 })] })
    expect(openToGreen(d, '2026-12-18T10:00:00Z')).toBe(120)
  })
  it('stay null while the head is not green, the opening is unknown or comes after', () => {
    const red = detail({ checks: [check('2026-12-18T10:00:00Z')] }, 'failure')
    expect(greenAt(red)).toBeNull()
    const green = detail({ checks: [check('2026-12-18T10:00:00Z')] })
    expect(openToGreen(green, undefined)).toBeNull()
    expect(openToGreen(green, '2026-12-18T11:00:00Z')).toBeNull()
  })
})

describe('toGreen', () => {
  const now = Date.parse('2026-12-18T12:00:00Z')
  const opened = { available: true, closing: [], reviews: [], created_at: '2026-12-18T10:00:00Z' }
  const of = (state: CheckRollup['state'], pull: 'open' | 'merged') => {
    const read = detail({}, state)
    return toGreen({ ...read, pr: { ...read.pr, state: pull } }, opened, now)
  }

  it('counts on while an open pull request is not green', () => {
    expect(of('failure', 'open')).toEqual({ seconds: 7200, over: false })
  })
  it('does not count on after the merge', () => {
    expect(of('failure', 'merged')).toBeNull()
  })
  it('waits for the time of the opening', () => {
    expect(toGreen(detail({}, 'failure'), undefined, now)).toBe('reading')
  })
})
