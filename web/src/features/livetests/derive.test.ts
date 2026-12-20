import { describe, expect, it } from 'vite-plus/test'
import { applyBatch, isLive, liveElapsed, MAX_FINISHED, shortPkg, sortFinished, summarize } from './derive'
import { readBatch, readRunTests, type JobTests, type TestBatch, type TestResult } from './types'

const res = (seq: number, name: string, outcome: TestResult['outcome'] = 'pass', d = 1): TestResult => ({
  seq,
  pkg: 'p',
  name,
  outcome,
  duration_s: d,
  output: [],
})

const batch = (seq: number, finished: TestResult[] = [], extra: Partial<TestBatch> = {}): TestBatch => ({
  job_id: 1,
  seq,
  runner: 'go test',
  done: 0,
  total: 0,
  failed: 0,
  running: [],
  running_more: 0,
  finished,
  dropped: 0,
  ...extra,
})

describe('applyBatch', () => {
  it('adds a new job and sorts jobs by id', () => {
    const a = applyBatch([], batch(1, [], { job_id: 2 }), 10)
    const b = applyBatch(a.jobs, batch(1, [], { job_id: 1 }), 11)
    expect(b.jobs.map((j) => j.job_id)).toEqual([1, 2])
    expect(b.gap).toBe(false)
  })

  it('ignores a stale or repeated batch', () => {
    const a = applyBatch([], batch(3, [res(1, 'A')]), 10)
    const b = applyBatch(a.jobs, batch(3, [res(2, 'B')]), 20)
    expect(b.jobs).toBe(a.jobs)
  })

  it('appends only results newer than the last seen and replaces the running set', () => {
    const a = applyBatch([], batch(1, [res(1, 'A')], { running: [{ pkg: 'p', name: 'X', elapsed_s: 1, paused: false }] }), 10)
    const b = applyBatch(a.jobs, batch(2, [res(1, 'A'), res(2, 'B')]), 20)
    expect(b.jobs[0]?.finished.map((r) => r.name)).toEqual(['A', 'B'])
    expect(b.jobs[0]?.running).toEqual([])
    expect(b.jobs[0]?.received_at).toBe(20)
    expect(b.gap).toBe(false)
  })

  it('reports a gap when a batch number is skipped', () => {
    const a = applyBatch([], batch(1), 10)
    expect(applyBatch(a.jobs, batch(3), 20).gap).toBe(true)
  })

  it('caps the finished list keeping failures', () => {
    const many = Array.from({ length: MAX_FINISHED + 10 }, (_, i) => res(i + 2, `T${i}`))
    const a = applyBatch([], batch(1, [res(1, 'Bad', 'fail'), ...many]), 10)
    const names = a.jobs[0]?.finished.map((r) => r.name) ?? []
    expect(names).toHaveLength(MAX_FINISHED)
    expect(names[0]).toBe('Bad')
  })
})

describe('liveElapsed', () => {
  const t = { pkg: 'p', name: 'T', elapsed_s: 2, paused: false }
  it('ticks from the arrival time', () => expect(liveElapsed(t, 1000, 4000)).toBe(5))
  it('stands still while paused', () => expect(liveElapsed({ ...t, paused: true }, 1000, 9000)).toBe(2))
  it('never runs backwards when the clocks disagree', () => expect(liveElapsed(t, 5000, 4000)).toBe(2))
})

describe('sortFinished', () => {
  const rs = [res(1, 'A', 'pass', 3), res(2, 'B', 'fail', 1), res(3, 'C', 'skip', 0), { ...res(4, '', 'pass', 9) }]
  it('puts the slowest first and leaves package rows out', () =>
    expect(sortFinished(rs, 'slowest').map((r) => r.name)).toEqual(['A', 'B', 'C']))
  it('lists the newest first', () => expect(sortFinished(rs, 'recent').map((r) => r.name)).toEqual(['C', 'B', 'A']))
  it('keeps failures only', () => expect(sortFinished(rs, 'failed').map((r) => r.name)).toEqual(['B']))
})

describe('summarize', () => {
  it('reports progress, skips and the slowest test so far', () => {
    const job: JobTests = { ...batch(1, [res(1, 'A', 'pass', 3), res(2, 'B', 'skip', 0)], { done: 2, total: 8, failed: 1 }), received_at: 0 }
    const s = summarize(job)
    expect(s).toMatchObject({ done: 2, total: 8, failed: 1, skipped: 1, pct: 25 })
    expect(s.slowest?.name).toBe('A')
  })
  it('uses done as the total when the total is unknown', () => {
    const job: JobTests = { ...batch(1, [], { done: 4 }), received_at: 0 }
    expect(summarize(job).pct).toBe(100)
  })
})

describe('shortPkg', () => {
  it('keeps the last two segments', () => {
    expect(shortPkg('github.com/o/r/internal/sampler')).toBe('…/internal/sampler')
    expect(shortPkg('a/b')).toBe('a/b')
  })
})

describe('readers', () => {
  it('drops rows without a name or package and fills defaults', () => {
    const b = readBatch({ job_id: 3, seq: 1, running: [{ pkg: 'p', name: 'T', elapsed_s: 1.5 }, { pkg: 'p' }], finished: [{ pkg: 'p', outcome: 'weird' }, { seq: 1 }] })
    expect(b?.running).toEqual([{ pkg: 'p', name: 'T', elapsed_s: 1.5, paused: false }])
    expect(b?.finished).toHaveLength(1)
    expect(b?.finished[0]?.outcome).toBe('pass')
  })
  it('rejects a batch without a job', () => expect(readBatch({ seq: 1 })).toBeNull())
  it('reads a run body with jobs stamped at the given time', () => {
    expect(readRunTests({ jobs: [{ job_id: 1, seq: 2 }, 5] }, 77).jobs).toMatchObject([{ job_id: 1, received_at: 77 }])
    expect(readRunTests(null).jobs).toEqual([])
  })
})

const jobOf = (runner: string): JobTests => ({ ...batch(1), runner, received_at: 0 })

describe('isLive', () => {
  it('treats a sampler that pushes batches as live', () => {
    expect(isLive(jobOf('go test'))).toBe(true)
  })

  it('treats stored results and sampler artifacts as finished', () => {
    expect(isLive(jobOf('stored'))).toBe(false)
    expect(isLive(jobOf('artifact'))).toBe(false)
  })
})
