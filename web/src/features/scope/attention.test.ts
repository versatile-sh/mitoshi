import { describe, expect, it } from 'vite-plus/test'
import type { RunSummary } from '../../model/types'
import { runAt } from '../repos/runAt.fixture'
import { concernsOf, slowerWorkflows } from './attention'

const START = Date.UTC(2026, 11, 20)

const run = (n: number, over: Partial<RunSummary>): RunSummary => ({
  ...runAt(new Date(START + n * 3600_000).toISOString()),
  id: n,
  status: 'completed',
  conclusion: 'success',
  workflow: 'ci',
  branch: 'main',
  duration_s: 100,
  ...over,
})

const series = (workflow: string, seconds: number[], from = 0): RunSummary[] =>
  seconds.map((duration_s, i) => run(from + i, { workflow, duration_s }))

describe('slowerWorkflows', () => {
  it('names a workflow whose newer runs take longer', () => {
    const [first] = slowerWorkflows(series('ci', [100, 100, 100, 200, 200, 200]))
    expect(first?.workflow).toBe('ci')
    expect(first?.pct).toBeGreaterThan(50)
  })

  it('leaves out a change of a few seconds, a workflow that got faster and one with few runs', () => {
    expect(slowerWorkflows(series('lint', [10, 10, 10, 14, 14, 14]))).toEqual([])
    expect(slowerWorkflows(series('ci', [200, 200, 200, 100, 100, 100]))).toEqual([])
    expect(slowerWorkflows(series('ci', [100, 200]))).toEqual([])
  })

  it('puts the workflow that lost the most time first', () => {
    const runs = [
      ...series('short', [60, 60, 60, 120, 120, 120]),
      ...series('long', [600, 600, 600, 900, 900, 900], 10),
    ]
    expect(slowerWorkflows(runs).map((s) => s.workflow)).toEqual(['long', 'short'])
  })
})

describe('concernsOf', () => {
  it('lists what still fails, then what got slower, then what has passed since', () => {
    const runs = [
      ...series('ci', [100, 100, 100, 200, 200, 200]),
      run(20, { workflow: 'docs', conclusion: 'failure' }),
      run(21, { workflow: 'docs' }),
      run(22, { workflow: 'e2e', conclusion: 'failure' }),
    ]
    const said = concernsOf(runs).map((c) => {
      if (c.kind === 'slower') return `slower ${c.slower.workflow}`
      return `${c.trouble.open ? 'fails' : 'passed'} ${c.trouble.run.workflow}`
    })
    expect(said).toEqual(['fails e2e', 'slower ci', 'passed docs'])
  })

  it('is empty when every run passed at the same pace', () => {
    expect(concernsOf(series('ci', [100, 100, 100, 100]))).toEqual([])
  })
})
