import { describe, expect, it } from 'vite-plus/test'
import type { QueueGroup, RunnerStat } from '../../model/types'
import { jobsByLabel, jobsByOs, runnerTime } from './shares'

const runner = (over: Partial<RunnerStat>): RunnerStat => ({
  runner: 'ubuntu-latest',
  os: 'Linux',
  jobs: 1,
  runner_s: 60,
  billed_min: 1,
  cost_usd: null,
  queue_p50_s: 0,
  ...over,
})

describe('runner shares', () => {
  it('adds the jobs of every runner of one operating system', () => {
    const out = jobsByOs([runner({ jobs: 3 }), runner({ runner: 'big', jobs: 2 }), runner({ os: 'macOS', jobs: 1 })])
    expect(out).toEqual([
      { key: 'Linux', label: 'Linux', value: 5 },
      { key: 'macOS', label: 'macOS', value: 1 },
    ])
  })

  it('names an empty operating system unknown', () => {
    expect(jobsByOs([runner({ os: '' })])[0]?.label).toBe('unknown')
  })

  it('sizes the runners by runner time', () => {
    expect(runnerTime([runner({ runner_s: 90 })])).toEqual([{ key: 'ubuntu-latest/Linux', label: 'ubuntu-latest', value: 90 }])
  })

  it('counts jobs per queue label', () => {
    const g: QueueGroup = {
      label: 'self-hosted',
      kind: 'self-hosted',
      jobs: 7,
      wait_p50_s: 1,
      wait_p95_s: 2,
      wait_max_s: 3,
      exec_p50_s: 4,
      exec_p95_s: 5,
    }
    expect(jobsByLabel([g])).toEqual([{ key: 'self-hosted', label: 'self-hosted', value: 7 }])
  })
})
