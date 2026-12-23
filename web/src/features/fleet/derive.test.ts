import { describe, expect, it } from 'vite-plus/test'
import { readVariables } from '../../app/variables'
import type { RunSummary } from '../../model/types'
import {
  facets,
  isFailed,
  isLocalRepo,
  joinLists,
  newestFirst,
  rateTone,
  scopeRuns,
  slowestWorkflows,
} from './derive'

const run = (over: Partial<RunSummary>): RunSummary => ({
  provider: 'github',
  repo: 'o/a',
  id: 1,
  attempt: 1,
  workflow: 'ci',
  branch: 'main',
  event: 'push',
  actor: 'maria',
  status: 'completed',
  conclusion: 'success',
  created_at: '2026-12-18T10:00:00Z',
  duration_s: 100,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
  ...over,
})

describe('joinLists', () => {
  const failure = { status: 502 }

  it('keeps the runs that came, newest first, and names the repositories without an answer', () => {
    const old = run({ id: 1, created_at: '2026-12-17T10:00:00Z' })
    const recent = run({ id: 2, repo: 'o/b' })
    expect(
      joinLists([
        { repo: 'o/a', runs: [old] },
        { repo: 'o/c', runs: null, error: failure },
        { repo: 'o/b', runs: [recent] },
      ]),
    ).toEqual({ data: { runs: [recent, old], unreachable: ['o/c'] } })
  })

  it('is what went wrong when no repository answered, never an empty list', () => {
    expect(
      joinLists([
        { repo: 'o/a', runs: null, error: failure },
        { repo: 'o/b', runs: null, error: { status: 500 } },
      ]),
    ).toEqual({ error: failure })
  })

  it('is empty when there is nothing to ask for', () => {
    expect(joinLists([])).toEqual({ data: { runs: [], unreachable: [] } })
  })
})

describe('isLocalRepo', () => {
  it('recognises the local provider owner', () => {
    expect(isLocalRepo('local/va')).toBe(true)
    expect(isLocalRepo('o/local')).toBe(false)
  })
})

describe('isFailed', () => {
  it('counts failures and timeouts of finished runs only', () => {
    expect(isFailed(run({ conclusion: 'failure' }))).toBe(true)
    expect(isFailed(run({ conclusion: 'timed_out' }))).toBe(true)
    expect(isFailed(run({ conclusion: 'success' }))).toBe(false)
    expect(isFailed(run({ status: 'in_progress', conclusion: '' }))).toBe(false)
  })
})

describe('slowestWorkflows', () => {
  it('ranks workflows by their usual duration, of the runs that passed or failed at their first attempt', () => {
    const runs = [
      run({ id: 1, workflow: 'ci', duration_s: 300 }),
      run({ id: 2, workflow: 'ci', duration_s: 500 }),
      run({ id: 3, workflow: 'lint', duration_s: 40 }),
      run({ id: 4, workflow: 'ci', status: 'in_progress', conclusion: '', duration_s: 9000 }),
      ...[5, 6, 7].map((id) => run({ id, workflow: 'ci', conclusion: 'cancelled', duration_s: 2 })),
      run({ id: 8, workflow: 'ci', attempt: 2, duration_s: 30 }),
      run({ id: 9, workflow: 'pages', attempt: 3, duration_s: 20 }),
    ]
    const stats = slowestWorkflows(runs, 5)
    expect(stats.map((s) => s.workflow)).toEqual(['ci', 'lint'])
    expect(stats[0]?.runs).toBe(2)
    expect(stats[0]?.p50_s).toBe(300)
    expect(stats[0]?.max_s).toBe(500)
  })
})

describe('scopeRuns', () => {
  const runs = [
    run({ id: 1 }),
    run({ id: 2, branch: 'dev' }),
    run({ id: 3, created_at: '2026-12-01T00:00:00Z' }),
  ]
  it('filters by variables', () => {
    expect(scopeRuns(runs, readVariables('?var-branch=dev'), null, 0).map((r) => r.id)).toEqual([2])
  })
  it('filters by time window', () => {
    const now = Date.parse('2026-12-18T12:00:00Z')
    const t = { kind: 'preset', preset: '24h' } as const
    expect(scopeRuns(runs, readVariables(''), t, now).map((r) => r.id)).toEqual([1, 2])
  })
})

describe('facets', () => {
  it('collects sorted unique values and skips missing ones', () => {
    const f = facets([
      run({ branch: 'b' }),
      run({ branch: 'a' }),
      run({ branch: 'a' }),
      run({ branch: '', actor: '' }),
    ])
    expect(f.branch).toEqual(['a', 'b'])
    expect(f.actor).toEqual(['maria'])
  })
})

describe('rateTone', () => {
  it.each([
    [null, 'muted'],
    [100, 'is-ok'],
    [90, 'is-ok'],
    [89.9, 'is-warn'],
    [70, 'is-warn'],
    [69.9, 'is-bad'],
    [0, 'is-bad'],
  ])('maps %s to %s', (rate, want) => {
    expect(rateTone(rate)).toBe(want)
  })
})

describe('unreadable dates', () => {
  it('sort last instead of breaking the comparator', () => {
    const list = [run({ id: 1, created_at: 'bad' }), run({ id: 2, created_at: '2026-12-18T10:00:00Z' })]
    expect(newestFirst(list).map((r) => r.id)).toEqual([2, 1])
  })
})
