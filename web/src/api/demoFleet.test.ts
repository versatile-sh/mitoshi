import { afterAll, beforeAll, describe, expect, it, vi } from 'vite-plus/test'
import config from '../../public/demo/config.json'
import cost from '../../public/demo/cost.json'
import findings from '../../public/demo/findings.json'
import overview from '../../public/demo/overview.json'
import queue from '../../public/demo/queue.json'
import plan from '../../public/demo/queue/plan.json'
import stats from '../../public/demo/stats.json'
import sync from '../../public/demo/sync.json'
import { sum as total } from '../lib/stats'
import { hasResult } from '../model/conclusion'
import { createTransport, demoRepos } from './transport'

type Row = {
  repo: string
  id: number
  status: string
  conclusion?: string
  created_at: string
  cost_usd?: number
}
type Page = { run: { id: number; repo: string; status: string } }
type Pull = {
  number: number
  state: string
  created_at?: string
  review_decision?: string
  mergeable?: string
}
type Queue = { repos: { repo: string }[]; coverage: { runs_considered: number } }
type Stats = { jobs: { repo: string }[]; coverage: { runs_considered: number } }

const PUBLIC = '../../public'

const files = new Set(Object.keys(import.meta.glob('../../public/demo/**/*.json')))
const runsOf = import.meta.glob<Row[]>('../../public/demo/{runs,fleet/*/runs}.json', {
  eager: true,
  import: 'default',
})
const pageOf = import.meta.glob<Page>('../../public/demo/{run,fleet/*/run,fleet/*/running/run}.json', {
  eager: true,
  import: 'default',
})
const pullsOf = import.meta.glob<Pull[]>('../../public/demo/{prs,fleet/*/prs}.json', {
  eager: true,
  import: 'default',
})

const testsOf = import.meta.glob<string>('../../public/demo/{flaky,interface,tests/profile}/*.json', {
  eager: true,
  import: 'default',
  query: '?raw',
})

const pagesOf = import.meta.glob<{ prs: Pull[] }>('../../public/demo/{prs,fleet/*/prs}/page*.json', {
  eager: true,
  import: 'default',
})
const contextOf = import.meta.glob<Pull>('../../public/demo/{pr,fleet/*/pr}/context-*.json', {
  eager: true,
  import: 'default',
})
const queueOf = import.meta.glob<Queue>('../../public/demo/queue/*.json', {
  eager: true,
  import: 'default',
})
const statsOf = import.meta.glob<Stats>('../../public/demo/stats/*.json', {
  eager: true,
  import: 'default',
})

const demo = createTransport('demo')
const at = (path: string, params: Record<string, string | number>): string =>
  PUBLIC + demo.url({ path, params })
const runBehind = ({ repo, id }: Row) => pageOf[at('run', { repo, id, attempt: 1 })]?.run

const rowsOf = (repo: string): Row[] => runsOf[at('runs', { repo })] ?? []
const rows = demoRepos.flatMap(rowsOf)
const done = rows.filter((r) => r.status === 'completed')

beforeAll(() => {
  vi.stubGlobal('location', { search: '?demo' })
})

afterAll(() => {
  vi.unstubAllGlobals()
})

const numbers = (list: Pull[] | undefined) => (list ?? []).map((p) => p.number)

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
      expect(total(card.history.finished)).toBe(own.filter(hasResult).length)
      expect(total(card.history.failed)).toBe(card.failed_runs)
    }
    for (const report of [findings, cost, stats]) expect(report.coverage.runs_analysed).toBe(done.length)
    expect(queue.coverage.runs_considered).toBe(rows.length)
  })

  it.each(demoRepos)('show the jobs of %s alone once it is picked', (repo) => {
    const picked = queueOf[at('queue', { repo })]
    expect(picked?.repos.map((r) => r.repo)).toEqual([repo])
    expect(picked?.coverage.runs_considered).toBe(rowsOf(repo).length)
    const measured = statsOf[at('stats', { repo })]
    expect(new Set(measured?.jobs.map((j) => j.repo))).toEqual(new Set([repo]))
  })

  it.each(demoRepos)('show the tests of %s alone once it is picked', (repo) => {
    for (const path of ['flaky', 'interface', 'tests/profile']) {
      const picked = testsOf[at(path, { repo })]
      expect(picked, path).toBeDefined()
      const named = [...(picked ?? '').matchAll(/"repo":\s*"([^"]+)"/g)].map(([, name]) => name)
      expect(named.filter((name) => name !== repo)).toEqual([])
    }
  })

  it('wait the same in the list of the labels and in the replay of their runners', () => {
    expect(queue.coverage).toEqual(plan.coverage)
    expect(queue.reads).toEqual(plan.reads)
    expect(queue.saturation.since).toBe(plan.replayed_since)
    const byHour = plan.heat.jobs.flat().reduce((sum, n) => sum + n, 0)
    expect(queue.labels.reduce((sum, l) => sum + l.jobs, 0)).toBe(byHour)
    for (const c of plan.capacity)
      expect(c.jobs).toBeLessThanOrEqual(queue.labels.find((l) => l.label === c.label)?.jobs ?? 0)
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

  it('open a run that ended as one that ended, and the run that goes on as itself', () => {
    const goOn = rows.filter((r) => r.status !== 'completed')
    expect(goOn).not.toHaveLength(0)
    for (const row of goOn)
      expect(runBehind(row)).toMatchObject({ id: row.id, repo: row.repo, status: row.status })
    for (const row of done) expect(runBehind(row)).toMatchObject({ repo: row.repo, status: 'completed' })
  })

  it.each(demoRepos)('%s says the same of a pull request in the list and on its page', (repo) => {
    const pulls = pullsOf[at('prs', { repo })] ?? []
    for (const { number, created_at, review_decision, mergeable } of pulls) {
      const known = contextOf[at('pr/context', { repo, number })]
      expect({ number, created_at, review_decision, mergeable }).toEqual({
        number,
        created_at: known?.created_at,
        review_decision: known?.review_decision || 'NONE',
        mergeable: known?.mergeable,
      })
    }
  })

  it.each(demoRepos)('%s lists only the pull requests in the state that was asked for', (repo) => {
    const pulls = pullsOf[at('prs', { repo })] ?? []
    const page = (state: string) => numbers(pagesOf[at('prs/page', { repo, state })]?.prs)
    expect(page('all')).toEqual(numbers(pulls))
    expect(page('open')).toEqual(numbers(pulls.filter((p) => p.state === 'open')))
    expect(page('closed')).toEqual(numbers(pulls.filter((p) => p.state !== 'open')))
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
