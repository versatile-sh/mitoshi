import { describe, expect, it } from 'vite-plus/test'
import type { JobView, RunView } from '../../model/types'
import { job, view } from '../run/testViews'
import { runQuestion } from './runQuestion'

const run = { repo: 'o/r', id: 42, workflow: 'ci', number: 1118 }

const passed = (id: number, name = `job ${id}`): JobView => job({ id, name, conclusion: 'success' })
const failed = (id: number, name: string): JobView => job({ id, name, conclusion: 'failure' })
const running = (id: number): JobView => job({ id, status: 'in_progress', conclusion: '' })
const queued = (id: number): JobView => job({ id, status: 'queued', conclusion: '' })

const took = (seconds: number, cost: number | null): RunView => {
  const v = view([passed(1), passed(2)], 'completed')
  return {
    ...v,
    analysis: { ...v.analysis, totals: { ...v.analysis.totals, wall_s: seconds, cost_usd: cost } },
  }
}

describe('the question before all jobs run again', () => {
  it('says how many jobs start, of which run', () => {
    expect(runQuestion('rerun', run, view([passed(1), passed(2)])).happens).toBe(
      'All 2 jobs of ci #1118 start again as a new attempt.',
    )
    expect(runQuestion('rerun', run, view([passed(1)])).happens).toBe(
      'The job of ci #1118 starts again as a new attempt.',
    )
    expect(runQuestion('rerun', run).happens).toBe('Every job of ci #1118 starts again as a new attempt.')
  })

  it('says what the last attempt took, and its cost when it had one', () => {
    expect(runQuestion('rerun', run, took(641, 0.56)).stays).toContain(
      'The last one took 10m\u00a041s and cost about $0.56.',
    )
    expect(runQuestion('rerun', run, took(641, null)).stays).toContain('The last one took 10m\u00a041s.')
    expect(runQuestion('rerun', run).stays).toBe('Earlier attempts keep their logs and results.')
  })

  it('counts every job and names no time after an attempt that ran only some of them', () => {
    const second = took(72, 0.01)
    const again = runQuestion('rerun', run, { ...second, jobs: [passed(1), { ...passed(2), kept: true }] })
    expect(again.happens).toBe('All 2 jobs of ci #1118 start again as a new attempt.')
    expect(again.stays).toBe('Earlier attempts keep their logs and results.')
  })
})

describe('the question before the failed jobs run again', () => {
  it('counts and names them, and the jobs that come with them', () => {
    const two = runQuestion('rerun-failed', run, view([passed(1), failed(2, 'check'), failed(3, 'race (2)')]))
    expect(two.happens).toBe(
      '2 failed jobs of ci #1118 start again as a new attempt, with the jobs that need them.',
    )
    expect(two.failed.map((j) => j.name)).toEqual(['check', 'race (2)'])
    const one = runQuestion('rerun-failed', run, view([passed(1), failed(2, 'check')]))
    expect(one.title).toBe('Run the failed job again?')
    expect(one.happens).toBe(
      '1 failed job of ci #1118 starts again as a new attempt, with the jobs that need it.',
    )
  })

  it('names no job when the run was not read yet', () => {
    const q = runQuestion('rerun-failed', run)
    expect(q.failed).toEqual([])
    expect(q.happens).toContain('The failed jobs of ci #1118 start again')
  })
})

const ask = (jobs?: JobView[]) => runQuestion('cancel', run, jobs && view(jobs))

describe('the question before a run is cancelled', () => {
  it('says which jobs stop and that no other starts', () => {
    expect(ask([passed(1), running(2), running(3), queued(4)]).happens).toBe(
      '2 running jobs of ci #1118 stop now, and no other job starts.',
    )
    expect(ask([running(2)]).happens).toBe('1 running job of ci #1118 stops now, and no other job starts.')
    expect(ask([queued(1), queued(2)]).happens).toBe('No job of ci #1118 has started yet, and none will.')
    expect(ask([passed(1), queued(2)]).happens).toBe(
      'The waiting job of ci #1118 never starts, and the run ends now.',
    )
    expect(ask([passed(1), queued(2), queued(3)]).happens).toBe(
      'The 2 waiting jobs of ci #1118 never start, and the run ends now.',
    )
    expect(ask([passed(1), passed(2)]).happens).toBe('No other job of ci #1118 starts, and the run ends now.')
    expect(ask().happens).toBe('The running jobs of ci #1118 stop now, and no other job starts.')
  })

  it('says what is kept', () => {
    expect(ask([running(1)]).stays).toBe('A cancelled job cannot go on later, only start again.')
    expect(ask([passed(1), running(2)]).stays).toContain('The job that ended keeps its result.')
    expect(ask([passed(1), passed(2), running(3)]).stays).toContain(
      'The 2 jobs that ended keep their results.',
    )
    expect(ask().stays).toContain('Jobs that ended keep their results.')
  })
})

describe('a run without a number', () => {
  it('is named by its workflow', () => {
    const { number: _number, ...bare } = run
    expect(runQuestion('cancel', bare).sent).toContain('GitHub cancels this run of ci.')
  })
})
