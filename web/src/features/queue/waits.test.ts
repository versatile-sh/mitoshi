import { describe, expect, it } from 'vite-plus/test'
import { isQueueReport } from '../../model/guards'
import type { QueueGroup, QueueReport, SaturationSeries } from '../../model/types'
import type { Capacity } from './plan'
import { answerOf, jobsOf, kindName, labelWaits, readLine, runnersOf, skippedLine, spreadOf } from './waits'

const group = (label: string, wait_p95_s: number, jobs = 10): QueueGroup => ({
  label,
  kind: 'self-hosted',
  jobs,
  wait_p50_s: 5,
  wait_p95_s,
  wait_max_s: 900,
  exec_p50_s: 100,
  exec_p95_s: 400,
})

const series = (label: string, more: Partial<SaturationSeries> = {}): SaturationSeries => ({
  label,
  kind: 'self-hosted',
  peak_running: 4,
  peak_waiting: 2,
  running: [1, 4],
  waiting: [0, 2],
  runners_online: null,
  runners_busy: null,
  ...more,
})

const report = (more: Partial<QueueReport> = {}): QueueReport => ({
  labels: [group('linux', 13), group('macos', 275), group('bench', 13, 40)],
  repos: [],
  saturation: {
    since: '2026-12-01T00:00:00Z',
    until: '2026-12-02T00:00:00Z',
    bucket_s: 3600,
    series: [series('macos')],
    runners_online: null,
  },
  skipped: { unstarted: 0, invalid: 0 },
  runners: { read: 1, unavailable: 0 },
  reads: { repositories: 1, read: 1, pending: 0, unavailable: 0, skipped: 0 },
  coverage: { runs_considered: 1, runs_analysed: 1, runs_failed: 0, truncated: false },
  ...more,
})

const capacity = (now: number | null, waits: number[], more: Partial<Capacity> = {}): Capacity => ({
  label: 'macos',
  kind: 'self-hosted',
  jobs: 40,
  now,
  source: now === null ? null : 'seen',
  startS: 90,
  measuredP95: 20,
  replayP95: 11,
  busiest: 9,
  curve: waits.map((p95, i) => ({ runners: i + 1, p50: 0, p95 })),
  atLeast: false,
  ...more,
})

describe('labelWaits', () => {
  it('puts the longest wait first and the label with more jobs before its equal', () => {
    expect(labelWaits(report(), []).map((w) => w.group.label)).toEqual(['macos', 'bench', 'linux'])
  })

  it('gives each label its own replay and its own load, and leaves out what is not known', () => {
    const c = capacity(4, [10])
    const [macos, bench] = labelWaits(report(), [c])
    expect(macos?.capacity).toBe(c)
    expect(macos?.load?.peak_running).toBe(4)
    expect(bench?.capacity).toBeUndefined()
    expect(bench?.load).toBeUndefined()
  })

  it('is empty before the answer is here', () => {
    expect(labelWaits(undefined, [])).toEqual([])
  })
})

describe('answerOf', () => {
  it('says how many machines would have kept the target, and how many more that is', () => {
    expect(answerOf(capacity(2, [600, 120, 60]), 60)).toBe(
      '3 machines are needed for 95 of 100 jobs to start within 1m, 1 more than the 2 that ran at once while a job waited.',
    )
    expect(answerOf(capacity(2, [600, 120, 60], { source: 'online', atLeast: true }), 60)).toBe(
      'At least 3 machines are needed for 95 of 100 jobs to start within 1m, 1 more than the 2 online.',
    )
  })

  it('says that the machines there are do', () => {
    expect(answerOf(capacity(3, [600, 60, 10]), 60)).toBe(
      '2 machines are enough for 95 of 100 jobs to start within 1m, and 3 ran at once while a job waited.',
    )
    expect(answerOf(capacity(1, [10], { source: 'online' }), 60)).toBe(
      '1 machine is enough for 95 of 100 jobs to start within 1m, and 1 is online.',
    )
  })

  it('does not ask for machines when the jobs waited although there were enough', () => {
    const text = answerOf(capacity(3, [600, 60, 10], { measuredP95: 372 }), 60)
    expect(text).toContain('More machines would not have helped')
    expect(text).toContain('another cause')
  })

  it('says why more machines do not keep the target', () => {
    expect(answerOf(capacity(2, [600, 90]), 60)).toContain('a free one takes 1m 30s to start')
  })

  it('says how many would do when hardly a job waited', () => {
    expect(answerOf(capacity(null, [600, 10]), 60)).toBe(
      '2 machines are enough for 95 of 100 jobs to start within 1m. Fewer than 5 of 100 jobs waited 30s or longer, so none is missing.',
    )
  })
})

describe('the small print', () => {
  it('says which jobs are left out and why, in one sentence', () => {
    expect(skippedLine({ unstarted: 0, invalid: 25 }, 100)).toBe(
      '25 jobs are left out: GitHub gave no right start time for them.',
    )
    expect(skippedLine({ unstarted: 1, invalid: 25 }, 100)).toBe(
      '26 jobs are left out: 1 has not started, and GitHub gave no right start time for 25.',
    )
    expect(skippedLine({ unstarted: 1, invalid: 0 }, 3)).toBe('1 job is left out: it has not started.')
    expect(skippedLine({ unstarted: 3, invalid: 0 }, 3)).toBe('3 jobs are left out: they have not started.')
  })

  it('says nothing while too few are left out to move the figures', () => {
    expect(skippedLine({ unstarted: 0, invalid: 0 }, 0)).toBe('')
    expect(skippedLine({ unstarted: 5, invalid: 25 }, 610)).toBe('')
    expect(skippedLine({ unstarted: 5, invalid: 28 }, 610)).not.toBe('')
  })

  it('says a wait in words, not in percentiles', () => {
    expect(spreadOf(10, 275)).toBe('Usually 10s, the slowest 5% 4m 35s or more')
  })

  it('says how many runs were read only when it was not all of them', () => {
    const read = { runs_considered: 1305, runs_analysed: 150, runs_failed: 0, truncated: true }
    expect(readLine(read)).toBe('Read from 150 of 1,305 runs.')
    expect(readLine({ ...read, pending: 7 })).toBe('Read from 150 of 1,305 runs, 7 still loading.')
    expect(readLine({ ...read, runs_analysed: 1305 })).toBe('')
    expect(jobsOf(2105)).toBe('2,105 jobs')
  })

  it('counts the runners of a self-hosted label or says why it cannot', () => {
    const none = report({ runners: { read: 0, unavailable: 1, reason: 'the token may not list runners' } })
    expect(runnersOf(series('a', { runners_online: 3, runners_busy: 1 }), none)).toBe('3 online, 1 busy')
    expect(runnersOf(series('a'), none)).toBe('Not known: the token may not list runners')
    expect(runnersOf(series('a', { kind: 'github-hosted' }), none)).toBeNull()
  })

  it('has a name for each kind of runner', () => {
    expect(kindName('arc')).toBe('ARC scale set')
    expect(kindName('larger')).toBe('Larger runner')
  })
})

describe('the answer of the server', () => {
  it('is taken as it is, and refused when it is broken', () => {
    const good = report()
    expect(isQueueReport(good)).toBe(true)
    expect(isQueueReport({ ...good, labels: [{ label: 'x' }] })).toBe(false)
    expect(isQueueReport({ ...good, reads: { read: 1 } })).toBe(false)
    expect(isQueueReport({ ...good, saturation: { ...good.saturation, runners_online: 'many' } })).toBe(false)
  })
})
