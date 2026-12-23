import { describe, expect, it } from 'vite-plus/test'
import type { RunSummary } from '../../model/types'
import {
  figuresOf,
  goesOn,
  groupChecks,
  jobRank,
  joinOpenPrs,
  openAtFirst,
  rollupParts,
  rollupSummary,
  rollupText,
  searchPrs,
  headMeta,
  joinPages,
  prsIn,
  prKey,
  searchHint,
  segmentLabel,
  splitPassing,
  treeSummary,
  workflowTree,
} from './derive'
import { OPEN_PRS_LIMIT } from './types'
import type { Check, CheckRollup, PrDetail, PrState, PrSummary } from './types'

const rollup = (extra: Partial<CheckRollup> = {}): CheckRollup => ({
  total: 30,
  success: 21,
  failure: 2,
  running: 4,
  queued: 1,
  skipped: 1,
  cancelled: 1,
  state: 'failure',
  required_failing: [],
  ...extra,
})

const pr = (number: number, state: PrState, updated: string, repo = 'o/r'): PrSummary => ({
  repo,
  number,
  title: `PR ${number}`,
  author: 'dev',
  branch: 'feat/x',
  base: 'main',
  state,
  draft: false,
  url: '',
  updated_at: updated,
  head_sha: 'abcdef1234',
  checks: rollup(),
})

describe('joinOpenPrs', () => {
  const a = [pr(1, 'open', '2026-12-18T08:00:00Z', 'o/a'), pr(2, 'merged', '2026-12-18T12:00:00Z', 'o/a')]
  const b = [pr(1, 'open', '2026-12-18T10:00:00Z', 'o/b')]

  it('puts the open pull requests of every repository in one list, newest update first', () => {
    const joined = joinOpenPrs([
      { repo: 'o/a', prs: a },
      { repo: 'o/b', prs: b },
    ])
    expect(joined).toMatchObject({ data: { truncated: [], unreachable: [] } })
    expect('data' in joined && joined.data.prs.map(prKey)).toEqual(['o/b#1', 'o/a#1'])
  })

  it('names the repositories without an answer and keeps the others', () => {
    const joined = joinOpenPrs([
      { repo: 'o/a', prs: null, error: 'gone' },
      { repo: 'o/b', prs: b },
    ])
    expect(joined).toEqual({ data: { prs: b, truncated: [], unreachable: ['o/a'] } })
  })

  it('names the repositories that have more than one answer holds', () => {
    const many = Array.from({ length: OPEN_PRS_LIMIT }, (_, i) =>
      pr(i, 'open', '2026-12-18T08:00:00Z', 'o/a'),
    )
    const joined = joinOpenPrs([
      { repo: 'o/a', prs: many },
      { repo: 'o/b', prs: b },
    ])
    expect(joined).toMatchObject({ data: { truncated: ['o/a'] } })
  })

  it('fails when no repository answered', () => {
    expect(joinOpenPrs([{ repo: 'o/a', prs: null, error: 'gone' }])).toEqual({ error: 'gone' })
  })
})

describe('searchPrs', () => {
  const list = [
    pr(1, 'open', '2026-12-18T08:00:00Z', 'o/api'),
    pr(2, 'open', '2026-12-18T09:00:00Z', 'o/web'),
  ]
  it('matches the title, repository and author words', () => {
    expect(searchPrs(list, 'web').map((p) => p.number)).toEqual([2])
    expect(searchPrs(list, 'DEV pr 1').map((p) => p.number)).toEqual([1])
  })
  it('returns the list unchanged for a blank query', () => {
    expect(searchPrs(list, '  ')).toBe(list)
  })
})

describe('rollup', () => {
  it('prints passed over those that were not skipped', () => {
    expect(rollupText(rollup())).toBe('21/29')
    expect(rollupText(rollup({ total: 47, success: 25, skipped: 20 }))).toBe('25/27')
  })
  it('leaves a skipped check out of the bar and keeps a cancelled one', () => {
    const parts = rollupParts(rollup({ skipped: 20, cancelled: 3 }))
    expect(parts.find((p) => p.tone === 'neutral')).toMatchObject({ count: 3, label: 'cancelled' })
  })
  it('summarises the non-empty parts', () => {
    expect(rollupSummary(rollup())).toBe(
      '30 checks: 21 passed, 2 failed, 4 running, 1 queued, 1 cancelled, 1 skipped',
    )
    expect(rollupSummary(rollup({ total: 0 }))).toBe('No checks reported yet')
  })
})

const run = (id: number, workflow: string): RunSummary => ({
  provider: 'github',
  repo: 'o/r',
  id,
  attempt: 1,
  workflow,
  status: 'completed',
  created_at: '2026-12-18T10:00:00Z',
  duration_s: 10,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
})

const check = (id: number, name: string, extra: Partial<Check> = {}): Check => ({
  id,
  name,
  app: 'GitHub Actions',
  status: 'completed',
  conclusion: 'success',
  duration_s: 5,
  url: '',
  required: false,
  annotations_count: 0,
  ...extra,
})

describe('groupChecks', () => {
  it('groups by workflow run and puts failures first', () => {
    const groups = groupChecks(
      [
        check(1, 'build', { run_id: 10 }),
        check(2, 'test', { run_id: 20, conclusion: 'failure' }),
        check(3, 'lint', { run_id: 20 }),
        check(4, 'coverage', { app: 'Codecov' }),
      ],
      [run(10, 'release'), run(20, 'ci')],
    )
    expect(groups.map((g) => g.label)).toEqual(['ci', 'release', 'Codecov'])
    expect(groups[0]?.checks.map((c) => c.name)).toEqual(['test', 'lint'])
    expect(groups[0]?.failing).toBe(1)
  })
  it('keeps the run of a check that this server does not follow, so its jobs open here', () => {
    const groups = groupChecks([check(1, 'a', { run_id: 5 }), check(2, 'b', { run_id: 6 })], [])
    expect(groups.map((g) => [g.key, g.runId, g.run])).toEqual([
      ['run:5', 5, null],
      ['run:6', 6, null],
    ])
  })
})

const detail = (extra: Partial<PrDetail> = {}): PrDetail => ({
  pr: {
    repo: 'o/r',
    number: 1,
    title: 'PR 1',
    author: 'dev',
    branch: 'feat/x',
    base: 'main',
    state: 'open',
    draft: false,
    url: '',
    updated_at: '2026-12-18T10:00:00Z',
    head_sha: 'abcdef1234',
    checks: rollup(),
  },
  runs: [],
  checks: [],
  ...extra,
})

describe('figuresOf', () => {
  it('reads the longest run, the longest wait of a job, the time of all jobs and the cost from the runs and the checks', () => {
    const runs = [
      { ...run(1, 'ci'), duration_s: 1180, queue_s: 6, max_queue_s: 41, cost_usd: 3.39 },
      { ...run(2, 'lint'), duration_s: 115, queue_s: 9, max_queue_s: 9, cost_usd: 0.03 },
    ]
    const checks = [
      check(1, 'build', { run_id: 1, duration_s: 1100 }),
      check(2, 'lint', { run_id: 2, duration_s: 100 }),
      check(3, 'a check of another app', { duration_s: 9000 }),
    ]
    const figures = figuresOf(detail({ runs, checks }))
    expect(figures).toMatchObject({
      wall: { seconds: 1180, run: 1, workflow: 'ci', runs: 2 },
      queue_s: 41,
      runner: { seconds: 1200, jobs: 2 },
    })
    expect(figures?.cost_usd).toBeCloseTo(3.42)
  })

  it('says null for what the server does not know, never zero', () => {
    expect(figuresOf(detail({ runs: [{ ...run(1, 'ci'), queue_s: 6, cost_usd: null }] }))).toEqual({
      wall: { seconds: 10, run: 1, workflow: 'ci', runs: 1 },
      queue_s: null,
      runner: null,
      cost_usd: null,
    })
  })

  it('counts what goes on up to now, and nothing for a job that waits', () => {
    const { conclusion: _none, ...ci } = { ...run(1, 'ci'), status: 'in_progress' as const }
    const checks = [
      check(1, 'build', { run_id: 1, status: 'in_progress', started_at: '2026-12-18T10:00:30Z' }),
      check(2, 'test', { run_id: 1, status: 'queued', duration_s: 0, started_at: '2026-12-18T10:00:00Z' }),
      check(3, 'lint', { run_id: 1, duration_s: 20 }),
    ]
    const data = detail({ runs: [ci, { ...run(2, 'lint'), duration_s: 45 }], checks })
    expect(figuresOf(data, Date.parse('2026-12-18T10:01:00Z'))).toMatchObject({
      wall: { seconds: 60, run: 1 },
      runner: { seconds: 50, jobs: 3 },
    })
    expect(figuresOf(data)).toMatchObject({ wall: { seconds: 45, run: 2 }, runner: { seconds: 25 } })
  })

  it('has nothing to say of a commit without a run', () => {
    expect(figuresOf(detail({ checks: [check(1, 'a check of another app')] }))).toBeNull()
  })
})

describe('jobRank', () => {
  it.each([
    ['completed', 'failure', 0],
    ['completed', 'timed_out', 0],
    ['in_progress', undefined, 1],
    ['queued', undefined, 2],
    ['completed', 'cancelled', 3],
    ['completed', 'success', 4],
    ['completed', 'skipped', 4],
  ] as const)('ranks %s %s as %i', (status, conclusion, expected) => {
    expect(jobRank(status, conclusion)).toBe(expected)
  })
})

const going = { status: 'in_progress' as const }
const waiting = { status: 'queued' as const }

const goesOnAs = (state: PrState, extra: Partial<PrDetail>): boolean => {
  const read = detail(extra)
  return goesOn({ ...read, pr: { ...read.pr, state } })
}

describe('goesOn', () => {
  it('is true while a run of the latest commit is not over, also after the merge', () => {
    const runs = [{ ...run(1, 'ci'), ...going }]
    expect(goesOnAs('open', { runs })).toBe(true)
    expect(goesOnAs('merged', { runs })).toBe(true)
  })

  it('is true for a check that is not over only while the pull request is open', () => {
    const checks = [check(1, 'deploy'), check(2, 'review', going)]
    expect(goesOnAs('open', { checks })).toBe(true)
    expect(goesOnAs('closed', { checks })).toBe(false)
  })

  it('is false once everything is over', () => {
    expect(goesOnAs('open', { runs: [run(1, 'ci')], checks: [check(1, 'deploy')] })).toBe(false)
  })
})

const job = (id: number, name: string, over: Partial<Check>) => check(id, name, { run_id: 1, ...over })

const failed = (id: number, name: string, ended?: string): Check =>
  job(id, name, { conclusion: 'failure', required: true, ...(ended ? { completed_at: ended } : {}) })

describe('workflowTree', () => {
  it('orders the jobs of a run by how much they need a look, and numbered ones by their number', () => {
    const [ci] = workflowTree(
      detail({
        runs: [run(1, 'ci')],
        checks: [
          job(10, 'race (10)', {}),
          job(11, 'race (2)', {}),
          job(12, 'test', going),
          job(13, 'e2e', waiting),
          job(14, 'portability', { conclusion: 'failure', required: true }),
          job(15, 'canary', { conclusion: 'cancelled' }),
        ],
      }),
    )
    expect(ci?.jobs.map((j) => j.name)).toEqual([
      'portability',
      'test',
      'e2e',
      'canary',
      'race (2)',
      'race (10)',
    ])
    expect([ci?.failing, ci?.jobsDone, ci?.jobs[0]?.required]).toEqual([1, 4, true])
  })
  it('puts what broke first on top of the failed jobs, and one without an end after them', () => {
    const [ci] = workflowTree(
      detail({
        runs: [run(1, 'ci')],
        checks: [
          failed(10, 'Never ended'),
          failed(11, 'All checks', '2026-12-18T15:54:04Z'),
          failed(12, 'Also open'),
          failed(13, 'Browser tests', '2026-12-18T15:53:55Z'),
          { ...failed(14, 'Advice', '2026-12-18T15:50:00Z'), required: false },
        ],
      }),
    )
    expect(ci?.jobs.map((j) => j.name)).toEqual([
      'Browser tests',
      'All checks',
      'Also open',
      'Never ended',
      'Advice',
    ])
  })
  it('puts the failing workflow first and the checks of an app under its name', () => {
    const tree = workflowTree(
      detail({
        runs: [run(10, 'release'), run(20, 'ci')],
        checks: [
          check(1, 'build', { run_id: 10, job_id: 91 }),
          check(2, 'test', { run_id: 20, conclusion: 'failure' }),
          check(3, 'lint', { run_id: 20 }),
          check(4, 'coverage', { app: 'Codecov' }),
        ],
      }),
    )
    expect(tree.map((w) => [w.name, w.runId, w.failing, w.jobsDone, w.jobsTotal])).toEqual([
      ['ci', 20, 1, 2, 2],
      ['Codecov', null, 0, 1, 1],
      ['release', 10, 0, 1, 1],
    ])
    expect(tree[0]?.jobs.map((j) => j.name)).toEqual(['test', 'lint'])
    expect(tree[2]?.jobs[0]?.jobId).toBe(91)
  })
  it('is empty with no workflows and no checks', () => {
    expect(workflowTree(detail())).toEqual([])
  })
  it('lists a run that has no job, because it waits or did not start', () => {
    const tree = workflowTree(detail({ runs: [run(10, 'ci')], checks: [check(1, 'build', { run_id: 10 })] }))
    expect(tree).toHaveLength(1)
    const broken = { ...run(20, 'release'), conclusion: 'startup_failure' as const }
    const both = workflowTree(
      detail({ runs: [run(10, 'ci'), broken], checks: [check(1, 'build', { run_id: 10 })] }),
    )
    expect(both.map((w) => [w.name, w.runId, w.failing, w.jobsTotal])).toEqual([
      ['release', 20, 1, 0],
      ['ci', 10, 0, 1],
    ])
  })
  it('puts a skipped workflow after the ones that ran', () => {
    const skipped = { ...run(1, 'bench'), conclusion: 'skipped' as const }
    expect(workflowTree(detail({ runs: [skipped, run(2, 'ci')] })).map((w) => w.name)).toEqual([
      'ci',
      'bench',
    ])
  })
})

describe('treeSummary', () => {
  it('counts runs and jobs apart from the checks of other apps', () => {
    const tree = workflowTree(
      detail({
        runs: [run(10, 'ci')],
        checks: [
          check(1, 'a', { run_id: 10 }),
          check(2, 'b', { run_id: 10 }),
          check(3, 'c', { app: 'Codecov' }),
        ],
      }),
    )
    expect(treeSummary(tree)).toBe('1 run · 2 jobs · 1 other check')
  })
  it('never calls the check of an app a run', () => {
    expect(treeSummary(workflowTree(detail({ checks: [check(3, 'c', { app: 'Dependabot' })] })))).toBe(
      '1 other check',
    )
  })
  it('is absent when there is nothing to count', () => {
    expect(treeSummary([])).toBeUndefined()
  })
})

describe('splitPassing', () => {
  it('keeps what needs a look apart from what passed, the longest of those first', () => {
    const [ci] = workflowTree(
      detail({
        runs: [run(1, 'ci')],
        checks: [
          check(1, 'short', { run_id: 1, duration_s: 5 }),
          check(2, 'long', { run_id: 1, duration_s: 50 }),
          check(3, 'broken', { run_id: 1, conclusion: 'failure' }),
          check(4, 'stopped', { run_id: 1, conclusion: 'cancelled' }),
        ],
      }),
    )
    const { open, passing } = splitPassing(ci?.jobs ?? [])
    expect(open.map((j) => j.name)).toEqual(['broken', 'stopped'])
    expect(passing.map((j) => j.name)).toEqual(['long', 'short'])
  })
})

const tree = (over: Partial<Check>) =>
  workflowTree(
    detail({
      runs: [
        { ...run(1, 'ci'), duration_s: 900 },
        { ...run(2, 'lint'), duration_s: 40 },
      ],
      checks: [check(1, 'test', { run_id: 1 }), check(2, 'vet', { run_id: 2, ...over })],
    }),
  )

describe('openAtFirst', () => {
  it('opens every workflow with a failed job', () => {
    expect(openAtFirst(tree({ conclusion: 'failure' }))).toEqual(['run:2'])
  })
  it('opens the longest one when all is well, so that the list is never closed whole', () => {
    expect(openAtFirst(tree({}))).toEqual(['run:1'])
    expect(openAtFirst([])).toEqual([])
  })
})

describe('paging', () => {
  it('appends older pages after the newest and drops repeats', () => {
    const newest = [pr(9, 'closed', '2026-12-18T12:00:00Z'), pr(8, 'closed', '2026-12-18T11:00:00Z')]
    const older = [pr(8, 'closed', '2026-12-18T11:00:00Z'), pr(7, 'closed', '2026-12-18T10:00:00Z')]
    expect(joinPages(newest, older).map((p) => p.number)).toEqual([9, 8, 7])
  })
  it('puts the open and the closed ones in one list, each as the later answer has it', () => {
    const open = [pr(9, 'open', '2026-12-18T09:00:00Z'), pr(8, 'open', '2026-12-18T11:00:00Z')]
    const closed = [pr(9, 'merged', '2026-12-18T12:00:00Z'), pr(8, 'closed', '2026-12-18T10:00:00Z')]
    const all = prsIn('all', open, closed)
    expect(all).toHaveLength(2)
    expect(all).toContain(open[1])
    expect(all).toContain(closed[0])
    expect(prsIn('open', open, closed)).toBe(open)
    expect(prsIn('closed', open, closed)).toBe(closed)
  })
  it('says how many of the total are loaded while older ones remain', () => {
    expect(headMeta('closed', 50, 188, true)).toBe('50 most recent of 188')
    expect(headMeta('closed', 50, undefined, true)).toBe('50 most recent')
    expect(headMeta('closed', 188, 188, false)).toBe('')
    expect(headMeta('closed', 188, undefined, false)).toBe('188 shown')
  })
  it('calls the open ones and the latest closed ones together not the most recent', () => {
    expect(headMeta('all', 53, 188, true)).toBe('53 of 188')
    expect(headMeta('all', 53, undefined, true)).toBe('53 shown')
  })
  it('names the loaded rows a search covers', () => {
    expect(searchHint(200, true)).toBe('Search 200 loaded')
    expect(searchHint(12, false)).toBe('Search title, author or number')
  })
  it('shows the real total in a segment once known', () => {
    const counts = { open: 3, closed: 185, all: 188 }
    expect(segmentLabel('Closed', counts, 'closed')).toBe('Closed 185')
    expect(segmentLabel('All', counts, 'all')).toBe('All 188')
    expect(segmentLabel('All', undefined, 'all')).toBe('All')
  })
})
