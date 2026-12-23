import { describe, expect, it } from 'vite-plus/test'
import {
  applyBatch,
  applyEvent,
  changeText,
  isLive,
  liveElapsed,
  MAX_FINISHED,
  rowsOf,
  shortPkg,
  slowerBy,
  sortFinished,
  summarize,
} from './derive'
import { readSuite } from './suite'
import { readBatch, readRunTests, type JobTests, type TestBatch, type TestResult } from './types'

const res = (seq: number, name: string, outcome: TestResult['outcome'] = 'pass', d = 1): TestResult => ({
  seq,
  pkg: 'p',
  name,
  outcome,
  duration_s: d,
  output: [],
  at: '',
  from_attempt: 0,
})

const suite = readSuite({ specs: 1 })

const batch = (seq: number, finished: TestResult[] = [], extra: Partial<TestBatch> = {}): TestBatch => ({
  job_id: 1,
  seq,
  t: 0,
  runner: 'go test',
  done: 0,
  total: 0,
  failed: 0,
  running: [],
  running_more: 0,
  finished,
  dropped: 0,
  suite: null,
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
    const a = applyBatch(
      [],
      batch(1, [res(1, 'A')], { running: [{ pkg: 'p', name: 'X', elapsed_s: 1, paused: false }] }),
      10,
    )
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

  it('caps the tests of a browser suite before its spec files', () => {
    const many = Array.from({ length: MAX_FINISHED + 10 }, (_, i) => res(i + 2, `T${i}`))
    const a = applyBatch([], batch(1, [res(1, ''), ...many], { suite }), 10)
    expect(a.jobs[0]?.finished).toHaveLength(MAX_FINISHED)
    expect(a.jobs[0]?.finished[0]?.name).toBe('')
  })

  it('caps a list that holds nothing but failures', () => {
    const many = Array.from({ length: MAX_FINISHED + 10 }, (_, i) => res(i + 1, `T${i}`, 'fail'))
    const a = applyBatch([], batch(1, many), 10)
    expect(a.jobs[0]?.finished).toHaveLength(MAX_FINISHED)
    expect(a.jobs[0]?.finished[0]?.name).toBe('T10')
  })

  it('starts the job over when its sampler was started again', () => {
    const a = applyBatch([], batch(9, [res(1, 'Old'), res(40, 'Older')], { t: 1000 }), 10)
    const b = applyBatch(a.jobs, batch(1, [res(1, 'New')], { t: 2000 }), 20)
    expect(b.jobs[0]?.finished.map((r) => r.name)).toEqual(['New'])
    expect(b.gap).toBe(false)
  })
})

describe('applyEvent', () => {
  const shown = { run_attempt: 2, jobs: applyBatch([], batch(1, [res(1, 'A')]), 10).jobs }
  const next = batch(2, [res(2, 'B')])
  const names = (tests: typeof shown) => tests.jobs[0]?.finished.map((r) => r.name)

  it('adds a batch of the attempt on screen', () => {
    const { tests, stale } = applyEvent(shown, next, { of: 2, asked: 0, now: 20 })
    expect(names(tests)).toEqual(['A', 'B'])
    expect(stale).toBe(false)
  })

  it('changes nothing for a batch of an older attempt', () => {
    expect(applyEvent(shown, next, { of: 1, asked: 0, now: 20 })).toEqual({ tests: shown, stale: false })
  })

  it('asks for the snapshot when a newer attempt starts', () => {
    expect(applyEvent(shown, next, { of: 3, asked: 0, now: 20 })).toEqual({ tests: shown, stale: true })
  })

  it('stays on the attempt that the address names', () => {
    expect(applyEvent(shown, next, { of: 3, asked: 2, now: 20 })).toEqual({ tests: shown, stale: false })
  })

  it('takes the attempt of the first batch when the page has none', () => {
    const { tests } = applyEvent({ run_attempt: 0, jobs: [] }, next, { of: 3, asked: 0, now: 20 })
    expect(tests.run_attempt).toBe(3)
    expect(names(tests)).toEqual(['B'])
  })

  it('adds a batch of a server that does not tell the attempt', () => {
    expect(names(applyEvent(shown, next, { of: 0, asked: 0, now: 20 }).tests)).toEqual(['A', 'B'])
  })

  it('asks for the snapshot when a batch was missed', () => {
    expect(applyEvent(shown, batch(5), { of: 2, asked: 0, now: 20 }).stale).toBe(true)
  })
})

describe('liveElapsed', () => {
  const t = { pkg: 'p', name: 'T', elapsed_s: 2, paused: false }
  it('ticks from the arrival time', () => expect(liveElapsed(t, 1000, 4000)).toBe(5))
  it('stands still while paused', () => expect(liveElapsed({ ...t, paused: true }, 1000, 9000)).toBe(2))
  it('never runs backwards when the clocks disagree', () => expect(liveElapsed(t, 5000, 4000)).toBe(2))
})

describe('sortFinished', () => {
  const rs = [res(1, 'A', 'pass', 3), res(2, 'B', 'fail', 1), res(3, 'C', 'skip', 0)]
  it('puts the slowest first', () =>
    expect(sortFinished(rs, 'slowest').map((r) => r.name)).toEqual(['A', 'B', 'C']))
  it('lists the newest first', () =>
    expect(sortFinished(rs, 'recent').map((r) => r.name)).toEqual(['C', 'B', 'A']))
  it('keeps failures only', () => expect(sortFinished(rs, 'failed').map((r) => r.name)).toEqual(['B']))
})

describe('rowsOf', () => {
  const spec = res(4, '', 'pass', 9)

  it('leaves the row of a package out', () => {
    expect(rowsOf({ finished: [res(1, 'A'), spec], suite: null }).map((r) => r.name)).toEqual(['A'])
    expect(rowsOf({ finished: [spec], suite: null })).toEqual([])
  })

  it('lists the spec files of a browser suite that sends no test', () => {
    expect(rowsOf({ finished: [spec], suite })).toEqual([spec])
    expect(rowsOf({ finished: [res(1, 'A'), spec], suite }).map((r) => r.name)).toEqual(['A'])
  })
})

describe('summarize', () => {
  it('reports progress, skips and the slowest test so far', () => {
    const job: JobTests = {
      ...batch(1, [res(1, 'A', 'pass', 3), res(2, 'B', 'skip', 0)], { done: 2, total: 8, failed: 1 }),
      received_at: 0,
    }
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
    const b = readBatch({
      job_id: 3,
      seq: 1,
      running: [{ pkg: 'p', name: 'T', elapsed_s: 1.5 }, { pkg: 'p' }],
      finished: [{ pkg: 'p', outcome: 'weird' }, { seq: 1 }],
    })
    expect(b?.running).toEqual([{ pkg: 'p', name: 'T', elapsed_s: 1.5, paused: false }])
    expect(b?.finished).toHaveLength(1)
    expect(b?.finished[0]?.outcome).toBe('pass')
  })
  it('rejects a batch without a job', () => expect(readBatch({ seq: 1 })).toBeNull())
  it('reads a run body with jobs stamped at the given time', () => {
    expect(readRunTests({ jobs: [{ job_id: 1, seq: 2 }, 5] }, 77).jobs).toMatchObject([
      { job_id: 1, received_at: 77 },
    ])
    expect(readRunTests(null)).toEqual({ run_attempt: 0, jobs: [] })
  })

  it('dates a job back to the moment its sampler was last heard', () => {
    const { run_attempt, jobs } = readRunTests(
      { run_attempt: 2, jobs: [{ job_id: 1, silent_s: 30 }] },
      100_000,
    )
    expect(run_attempt).toBe(2)
    expect(jobs[0]?.received_at).toBe(70_000)
  })

  it('reads the state of a browser suite and leaves unknown times unknown', () => {
    const b = readBatch({
      job_id: 3,
      t: '2026-12-21T12:00:00Z',
      finished: [{ seq: 1, pkg: 'a.cy.ts', outcome: 'pass', at: '2026-12-21T12:00:00Z', from_attempt: 1 }],
      suite: {
        shard: 2,
        shards: 4,
        together: true,
        specs: 3,
        tests: { tests: 2, failed: 1, flaky: 1 },
        trouble: [
          {
            spec: 'a.cy.ts',
            title: ['Login', 'works', 5],
            outcome: 'flaky',
            retries: 0,
            at: '2026-12-21T12:00:00Z',
          },
          { spec: 'b.cy.ts', outcome: 'anything else' },
        ],
      },
    })
    expect(b?.t).toBe(Date.parse('2026-12-21T12:00:00Z'))
    expect(b?.finished[0]).toMatchObject({ at: '2026-12-21T12:00:00Z', from_attempt: 1 })
    expect(b?.suite).toMatchObject({
      shard: 2,
      shards: 4,
      together: true,
      ended: false,
      specs: 3,
      carried: 0,
    })
    expect(b?.suite?.tests).toEqual({ tests: 2, passed: 0, failed: 1, flaky: 1, skipped: 0, not_run: 0 })
    expect(b?.suite?.trouble).toMatchObject([
      { title: ['Login', 'works'], outcome: 'flaky', retries: 0, duration_ms: null },
      { title: [], outcome: 'failed', retries: null },
    ])
  })

  it('knows a job without a browser suite', () => {
    expect(readBatch({ job_id: 3 })?.suite).toBeNull()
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

describe('a change of the time of a test', () => {
  it('is a share that is said as percent with its sign', () => {
    expect([0.61, 0, -0.254].map(changeText)).toEqual(['+61%', '0%', '−25%'])
  })

  it('is as many seconds as the newest run took more than the middle of the runs before', () => {
    expect(slowerBy({ latest_s: 30, regression_pct: 0.5 })).toBeCloseTo(10, 6)
  })
})
