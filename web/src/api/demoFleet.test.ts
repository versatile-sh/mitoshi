import { afterAll, beforeAll, describe, expect, it, vi } from 'vite-plus/test'
import config from '../../public/demo/config.json'
import cost from '../../public/demo/cost.json'
import findings from '../../public/demo/findings.json'
import overview from '../../public/demo/overview.json'
import queue from '../../public/demo/queue.json'
import stats from '../../public/demo/stats.json'
import sync from '../../public/demo/sync.json'
import { createTransport, demoRepos } from './transport'

type Row = { repo: string; status: string; conclusion?: string; created_at: string; cost_usd?: number }
type Pull = { number: number; state: string }

const PUBLIC = '../../public'

const files = new Set(Object.keys(import.meta.glob('../../public/demo/**/*.json')))
const runsOf = import.meta.glob<Row[]>('../../public/demo/{runs,fleet/*/runs}.json', {
  eager: true,
  import: 'default',
})
const pullsOf = import.meta.glob<Pull[]>('../../public/demo/{prs,fleet/*/prs}.json', {
  eager: true,
  import: 'default',
})

const demo = createTransport('demo')
const at = (path: string, params: Record<string, string | number>): string =>
  PUBLIC + demo.url({ path, params })

const rowsOf = (repo: string): Row[] => runsOf[at('runs', { repo })] ?? []
const rows = demoRepos.flatMap(rowsOf)
const done = rows.filter((r) => r.status === 'completed')

beforeAll(() => {
  vi.stubGlobal('location', { search: '?demo' })
})

afterAll(() => {
  vi.unstubAllGlobals()
})

describe('the repositories of the sample data', () => {
  it('are the same ones in every file that lists them', () => {
    expect(config.repos).toEqual(demoRepos)
    expect(overview.repos.map((r) => r.repo)).toEqual(demoRepos)
    expect(sync.map((r) => r.repo)).toEqual(demoRepos)
  })

  it('count the same runs on the home, in the lists and in every report', () => {
    expect(overview.summary.runs).toBe(rows.length)
    for (const card of overview.repos) {
      const own = rowsOf(card.repo)
      expect(own.every((r) => r.repo === card.repo)).toBe(true)
      expect(card.runs).toBe(own.length)
      expect(card.failed_runs).toBe(own.filter((r) => r.conclusion === 'failure').length)
    }
    for (const report of [findings, cost, stats]) expect(report.coverage.runs_analysed).toBe(done.length)
    expect(queue.coverage.runs_analysed).toBe(rows.length)
  })

  it('cost the same in the rows, on the home and in the report', () => {
    const billed = done.reduce((sum, r) => sum + (r.cost_usd ?? 0), 0)
    expect(overview.summary.cost_runs).toBe(done.length)
    expect(overview.summary.cost_usd).toBeCloseTo(billed, 1)
    expect(cost.totals.cost_micros / 1e6).toBeCloseTo(billed, 1)
  })

  it('cover two weeks that end at the moment of the live run', () => {
    const times = rows.map((r) => Date.parse(r.created_at))
    expect(Math.max(...times)).toBeLessThanOrEqual(Date.parse('2026-12-18T15:57:40Z'))
    expect(Math.min(...times)).toBeGreaterThan(Date.parse('2026-12-04T15:57:40Z'))
    expect(Math.min(...times)).toBeLessThan(Date.parse('2026-12-06T00:00:00Z'))
  })

  it.each(demoRepos)('%s has every file its pages ask for', (repo) => {
    const pulls = pullsOf[at('prs', { repo })] ?? []
    const open = pulls.filter((p) => p.state === 'open').length
    expect(overview.repos.find((r) => r.repo === repo)?.open_prs).toBe(open)
    const asked = pulls.flatMap(({ number }) =>
      ['pr', 'pr/context', 'pr/files', 'pr/e2e', 'pr/interface'].map((path) => at(path, { repo, number })),
    )
    const own = [
      'trends',
      'prs/page',
      'prs/counts',
      'repo/workflows',
      'run',
      'run/graph',
      'run/diagnosis',
      'run/attempts',
      'run/annotations',
      'run/artifacts',
      'run/workflow',
      'run/tests',
      'run/e2e',
      'run/e2e/compare',
      'run/e2e/timeline',
      'run/e2e/causes',
      'run/interface',
      'run/a11y',
    ].map((path) => at(path, { repo, id: 1 }))
    expect([...asked, ...own].filter((file) => !files.has(file))).toEqual([])
    const folder = repo === demoRepos[0] ? '/demo/' : `/demo/fleet/${repo.split('/')[1]}/`
    expect(own.filter((file) => !file.startsWith(PUBLIC + folder))).toEqual([])
  })
})
