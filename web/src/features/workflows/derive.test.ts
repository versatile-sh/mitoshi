import { describe, expect, it } from 'vite-plus/test'
import { DEPENDABOT, workflowOf } from '../../lib/workflow'
import type { Conclusion, RunSummary } from '../../model/types'
import { hasFile, workflowRows } from './derive'
import type { RepoWorkflow } from './types'

const run = (
  id: number,
  workflow: string,
  conclusion: Conclusion,
  at: string,
  duration_s: number,
): RunSummary => ({
  provider: 'github',
  repo: 'o/r',
  id,
  attempt: 1,
  workflow,
  status: conclusion === '' ? 'in_progress' : 'completed',
  conclusion,
  created_at: at,
  duration_s,
  jobs_done: 0,
  jobs_total: 0,
  findings: 0,
})

const runs = [
  run(4, 'ci', '', '2026-12-20T10:00:00Z', 30),
  run(3, 'ci', 'failure', '2026-12-19T10:00:00Z', 300),
  run(2, 'ci', 'success', '2026-12-18T10:00:00Z', 100),
  run(1, 'ci', 'success', '2026-12-17T10:00:00Z', 200),
  run(9, 'old', 'success', '2026-12-01T10:00:00Z', 50),
]

const registered = (id: number, name: string, file: string): RepoWorkflow => ({
  id,
  name,
  path: `dynamic/dependabot/${file}`,
  state: 'active',
  disabled: false,
})

describe('workflowRows', () => {
  it('counts only the runs in range and reads the last run from all of them', () => {
    const rows = workflowRows(
      [
        { id: 1, name: 'ci', path: '.github/workflows/ci.yml', state: 'active', disabled: false },
        {
          id: 2,
          name: 'nightly',
          path: '.github/workflows/nightly.yml',
          state: 'disabled_manually',
          disabled: true,
        },
        { id: 3, name: 'old', path: '.github/workflows/old.yml', state: 'active', disabled: false },
      ],
      runs,
      runs.slice(0, 4),
    )
    expect(rows.map((r) => r.name)).toEqual(['ci', 'old', 'nightly'])
    const ci = rows[0]
    expect(ci?.last?.id).toBe(4)
    expect(ci?.total).toBe(4)
    expect(ci?.passRate).toBeCloseTo(66.67, 1)
    expect(ci?.medianS).toBe(200)
    expect(rows[1]?.total).toBe(0)
    expect(rows[1]?.passRate).toBeNull()
    expect(rows[2]?.disabled).toBe(true)
  })

  it('leaves cancelled runs out of the usual time, because they stopped early', () => {
    const early = [5, 6, 7].map((id) => run(id, 'ci', 'cancelled', '2026-12-19T11:00:00Z', 2))
    const [ci] = workflowRows(undefined, [...runs, ...early], [...runs, ...early])
    expect(ci?.total).toBe(7)
    expect(ci?.medianS).toBe(200)
  })

  it('lists a workflow that only appears in the runs when the provider list is missing', () => {
    const rows = workflowRows(undefined, runs, runs)
    expect(rows.map((r) => [r.name, r.path, r.key])).toEqual([
      ['ci', null, 'ci'],
      ['old', null, 'old'],
    ])
  })

  it('is one row for Dependabot: what GitHub registered for it with the runs of its updates', () => {
    const listed = [
      registered(1, 'Dependabot Updates', 'dependabot-updates'),
      registered(2, 'Dependency Graph', 'update-graph'),
    ]
    const updates = ['pip in /. - Update #7', 'docker in /. - Update #8'].map((name, i) =>
      run(i, workflowOf(name), 'success', '2026-12-20T10:00:00Z', 60),
    )
    expect(workflowRows(listed, updates, updates)).toMatchObject([
      { name: DEPENDABOT, path: 'dynamic/dependabot/dependabot-updates', total: 2 },
      { name: 'Dependency Graph', total: 0 },
    ])
  })
})

describe('hasFile', () => {
  it('is true for a workflow of the repository, also when GitHub did not list it', () => {
    expect(hasFile({ name: 'ci', path: '.github/workflows/ci.yml' })).toBe(true)
    expect(hasFile({ name: 'ci', path: null })).toBe(true)
  })

  it('is false for what GitHub starts without a file', () => {
    expect(hasFile({ name: 'CodeQL', path: 'dynamic/github-code-scanning/codeql' })).toBe(false)
    expect(hasFile({ name: DEPENDABOT, path: 'dynamic/dependabot/dependabot-updates' })).toBe(false)
    expect(hasFile({ name: DEPENDABOT, path: null })).toBe(false)
  })
})
