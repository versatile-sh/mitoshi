import { describe, expect, it } from 'vite-plus/test'
import type { RunSummary, Severity } from '../../model/types'
import {
  capPassing,
  failingChecks,
  groupChecks,
  hasQuietResources,
  jobRank,
  joinOpenPrs,
  rollupSummary,
  rollupText,
  searchPrs,
  headMeta,
  joinPages,
  prKey,
  searchHint,
  segmentLabel,
  selectPrs,
  statCells,
  topFindings,
  treeSummary,
  workflowTree,
  type StatCell,
} from './derive'
import { OPEN_PRS_LIMIT } from './types'
import type {
  Check,
  CheckRollup,
  PrDetail,
  PrFinding,
  PrJob,
  PrState,
  PrSummary,
  PrTotals,
  PrWorkflow,
} from './types'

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

const prs = [
  pr(1, 'open', '2026-12-18T10:00:00Z'),
  pr(2, 'merged', '2026-12-18T12:00:00Z'),
  pr(3, 'closed', '2026-12-18T11:00:00Z'),
  pr(4, 'open', '2026-12-18T13:00:00Z', 'other/repo'),
  pr(5, 'open', '2026-12-18T14:00:00Z'),
]

describe('selectPrs', () => {
  it('keeps one repository and sorts by recent update', () => {
    expect(selectPrs(prs, 'o/r', 'all').map((p) => p.number)).toEqual([5, 2, 3, 1])
  })
  it('splits open from closed and merged', () => {
    expect(selectPrs(prs, 'o/r', 'open').map((p) => p.number)).toEqual([5, 1])
    expect(selectPrs(prs, 'o/r', 'closed').map((p) => p.number)).toEqual([2, 3])
  })
  it('sorts a pull request with an unreadable date last without breaking the order', () => {
    const list = [pr(8, 'open', 'not a date'), pr(9, 'open', '2026-12-18T09:00:00Z')]
    expect(selectPrs(list, 'o/r', 'all').map((p) => p.number)).toEqual([9, 8])
  })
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
  it('prints passed over total', () => {
    expect(rollupText(rollup())).toBe('21/30')
  })
  it('summarises the non-empty parts', () => {
    expect(rollupSummary(rollup())).toBe(
      '30 checks: 21 passed, 2 failed, 4 running, 1 queued, 2 skipped or cancelled',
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

const totals: PrTotals = {
  wall_s: 1180,
  queue_s: 3450,
  runner_s: 7302,
  billed_min: 210,
  cost_usd: 3.39,
  cpu_avg: 54,
  cpu_p95: 100,
  mem_peak: 2 * 1024 ** 3,
  mem_peak_pct: 97,
  read_bytes: 1024 ** 2,
  write_bytes: 3 * 1024 ** 2,
  has_samples: true,
}

const cell = (cells: StatCell[], key: StatCell['key']): StatCell => {
  const c = cells.find((x) => x.key === key)
  if (!c) throw new Error(`missing ${key}`)
  return c
}

describe('statCells', () => {
  it('formats every cell from the summary', () => {
    const cells = statCells(detail({ summary: totals }))
    expect(cells.map((c) => [c.key, c.value, c.detail, c.quiet])).toEqual([
      ['wall', '19m 40s', null, false],
      ['queue', '57m 30s', null, false],
      ['runner', '2h 01m', null, false],
      ['billed', '210 min', '$3.39', false],
      ['cpu', '54%', 'p95 100%', false],
      ['memory', '2.0 GB', '97% of total', false],
      ['disk', '1.0 MB read', '3.0 MB written', false],
    ])
    expect(hasQuietResources(cells)).toBe(false)
  })
  it('keeps the resource cells quiet without samples', () => {
    const cells = statCells(detail({ summary: { ...totals, has_samples: false } }))
    expect(cell(cells, 'cpu')).toMatchObject({ value: '–', detail: null, quiet: true })
    expect(cell(cells, 'wall').quiet).toBe(false)
    expect(hasQuietResources(cells)).toBe(true)
  })
  it('derives the wall time from the runs when the server sends no summary', () => {
    const cells = statCells(detail({ runs: [run(1, 'ci'), { ...run(2, 'lint'), duration_s: 90 }] }))
    expect(cell(cells, 'wall').value).toBe('1m 30s')
    expect(cell(cells, 'queue')).toMatchObject({ value: '–', quiet: true })
    expect(cell(cells, 'billed')).toMatchObject({ value: '–', detail: null, quiet: true })
    expect(hasQuietResources(cells)).toBe(true)
  })
  it('shows a dash for the wall time with no runs', () => {
    expect(cell(statCells(detail()), 'wall')).toMatchObject({ value: '–', quiet: true })
  })
  it('omits the cost when it is unknown', () => {
    const cells = statCells(detail({ summary: { ...totals, cost_usd: null } }))
    expect(cell(cells, 'billed').detail).toBeNull()
  })
})

const pj = (
  job_id: number,
  name: string,
  status: PrJob['status'],
  conclusion?: PrJob['conclusion'],
): PrJob => ({
  job_id,
  name,
  status,
  ...(conclusion === undefined ? {} : { conclusion }),
  duration_s: 10,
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

describe('workflowTree', () => {
  const workflows: PrWorkflow[] = [
    {
      run_id: 2,
      attempt: 1,
      workflow: 'lint',
      status: 'completed',
      conclusion: 'success',
      duration_s: 40,
      jobs_done: 1,
      jobs_total: 1,
      jobs: [pj(20, 'vet', 'completed', 'success')],
    },
    {
      run_id: 1,
      attempt: 2,
      workflow: 'ci',
      status: 'in_progress',
      duration_s: 900,
      jobs_done: 3,
      jobs_total: 6,
      jobs: [
        pj(10, 'race (10)', 'completed', 'success'),
        pj(11, 'race (2)', 'completed', 'success'),
        pj(12, 'test', 'in_progress'),
        pj(13, 'e2e', 'queued'),
        pj(14, 'portability', 'completed', 'failure'),
        pj(15, 'canary', 'completed', 'cancelled'),
      ],
    },
  ]

  it('puts the failing workflow first and orders its jobs by rank', () => {
    const tree = workflowTree(detail({ workflows }))
    expect(tree.map((w) => w.name)).toEqual(['ci', 'lint'])
    expect(tree[0]?.failing).toBe(1)
    expect(tree[0]?.jobs.map((j) => j.name)).toEqual([
      'portability',
      'test',
      'e2e',
      'canary',
      'race (2)',
      'race (10)',
    ])
  })
  it('derives the progress of a running workflow from its jobs', () => {
    const tree = workflowTree(detail({ workflows }))
    expect(tree[0]?.progressPct).toBe(50)
    expect(tree[1]?.progressPct).toBeNull()
  })
  it('prefers the progress the server reports', () => {
    const [, ci] = workflows
    const tree = workflowTree(
      detail({ workflows: ci ? [{ ...ci, progress_pct: 71, jobs: [pj(1, 'a', 'in_progress')] }] : [] }),
    )
    expect(tree[0]?.progressPct).toBe(71)
  })
  it('falls back to the grouped checks without a workflow tree', () => {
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

const nodes = (names: [string, PrJob['conclusion']][]) =>
  workflowTree(
    detail({
      workflows: [
        {
          run_id: 1,
          attempt: 1,
          workflow: 'ci',
          status: 'completed',
          duration_s: 1,
          jobs_done: names.length,
          jobs_total: names.length,
          jobs: names.map(([n, c], i) => pj(i + 1, n, 'completed', c)),
        },
      ],
    }),
  )[0]?.jobs ?? []

describe('capPassing', () => {
  it.each([
    [
      [
        ['a', 'success'],
        ['b', 'success'],
        ['c', 'success'],
      ],
      2,
      2,
      1,
    ],
    [
      [
        ['a', 'success'],
        ['b', 'success'],
      ],
      2,
      2,
      0,
    ],
    [
      [
        ['a', 'failure'],
        ['b', 'success'],
        ['c', 'success'],
      ],
      1,
      2,
      1,
    ],
    [
      [
        ['a', 'failure'],
        ['b', 'cancelled'],
      ],
      3,
      2,
      0,
    ],
  ] as const)('case %# keeps the non-passing rows and caps the passing ones', (names, cap, head, rest) => {
    const out = capPassing(nodes(names.map(([n, c]) => [n, c])), cap)
    expect([out.head.length, out.rest.length]).toEqual([head, rest])
  })
})

const finding = (id: string, severity: Severity, seconds: number | null): PrFinding => ({
  id,
  detector: id.slice(0, 6),
  target: 'job',
  title: id,
  severity,
  confidence: 'high',
  provisional: false,
  vs: '',
  evidence: {},
  savings: { seconds, usd: null },
  action: { kind: 'text', text: '' },
  run_id: 1,
  attempt: 1,
})

describe('topFindings', () => {
  const findings = [
    finding('low-big', 'low', 900),
    finding('high-small', 'high', 10),
    finding('high-big', 'high', 500),
    finding('crit', 'critical', null),
    finding('info', 'info', 5),
  ]
  it('orders by severity, then savings, then id', () => {
    expect(topFindings(detail({ findings }), 10).map((f) => f.id)).toEqual([
      'crit',
      'high-big',
      'high-small',
      'low-big',
      'info',
    ])
  })
  it('caps the list', () => {
    expect(topFindings(detail({ findings }), 2)).toHaveLength(2)
  })
  it('is empty when the server sends none', () => {
    expect(topFindings(detail(), 5)).toEqual([])
  })
})

describe('failingChecks', () => {
  it('lists failed and timed out checks, required first', () => {
    const out = failingChecks(
      detail({
        checks: [
          check(1, 'b', { conclusion: 'failure' }),
          check(2, 'a', { conclusion: 'timed_out', required: true }),
          check(3, 'c'),
          check(4, 'd', { status: 'in_progress' }),
        ],
      }),
    )
    expect(out.map((c) => c.name)).toEqual(['a', 'b'])
  })

  it('puts the check that broke first before the one that only waited for it', () => {
    const red = (id: number, name: string, completed_at?: string): Check =>
      check(id, name, { conclusion: 'failure', required: true, ...(completed_at ? { completed_at } : {}) })
    const out = failingChecks(
      detail({
        checks: [
          red(1, 'All checks', '2026-12-18T15:54:04Z'),
          red(2, 'Browser tests', '2026-12-18T15:53:55Z'),
          red(3, 'Never ended'),
          red(4, 'Also open'),
        ],
      }),
    )
    expect(out.map((c) => c.name)).toEqual(['Browser tests', 'All checks', 'Also open', 'Never ended'])
  })
})

describe('paging', () => {
  it('appends older pages after the newest and drops repeats', () => {
    const newest = [pr(9, 'closed', '2026-12-18T12:00:00Z'), pr(8, 'closed', '2026-12-18T11:00:00Z')]
    const older = [pr(8, 'closed', '2026-12-18T11:00:00Z'), pr(7, 'closed', '2026-12-18T10:00:00Z')]
    expect(joinPages(newest, older).map((p) => p.number)).toEqual([9, 8, 7])
  })
  it('says how many of the total are loaded while older ones remain', () => {
    expect(headMeta(100, 188, true)).toBe('100 most recent of 188')
    expect(headMeta(100, undefined, true)).toBe('100 most recent')
    expect(headMeta(188, 188, false)).toBe('188 shown')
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
