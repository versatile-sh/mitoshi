import { describe, expect, it } from 'vite-plus/test'
import { readVariables, type Variables } from '../../app/variables'
import { isRunSummaries } from '../../model/guards'
import { asRecord, list, num, str, texts } from '../../model/read'
import { underWorkflow } from '../../lib/workflow'
import cases from './runsPage.cases.json'
import {
  areWhole,
  firstStep,
  isWhole,
  narrowed,
  nextStep,
  readRunsFilters,
  readRunsPage,
  runsFiltersOf,
  runsPageOf,
  type RunsPage,
} from './runsPage'

const held = cases.lists.flatMap((runs) => {
  if (!isRunSummaries(runs)) throw new Error('the cases hold something that is no run')
  return runs.map(underWorkflow)
})

const repos = ['acme/web-shop', 'acme/orders-api', 'acme/never-ran']

const statusOf = (s: string) => (s === 'running' || s === 'failed' || s === 'success' ? s : 'all')

const varsOf = (v: unknown): Variables => {
  const picked = asRecord(v)
  const none = readVariables('')
  return {
    ...none,
    workflow: texts(picked['workflow']),
    branch: texts(picked['branch']),
    event: texts(picked['event']),
    actor: texts(picked['actor']),
    ref: texts(picked['ref']),
  }
}

const said = ({ runs, total, found, in_range, running, failed, passed }: RunsPage) => ({
  ids: runs.map((r) => r.id),
  total,
  found,
  in_range,
  running,
  failed,
  passed,
})

describe('the page of runs that the sample data gets', () => {
  it.each(list(cases.asks).map((ask) => [str(ask['name']), ask] as const))(
    'is the one the server makes for %s',
    (_, ask) => {
      const page = runsPageOf(held, repos, {
        vars: varsOf(ask['vars']),
        status: statusOf(str(ask['status'])),
        search: str(ask['search']),
        limit: num(ask['limit']),
      })
      expect(said(page)).toEqual(ask['want'])
      expect([page.repos, page.newest]).toEqual([3, cases.newest])
    },
  )

  it('counts and dates the picked repositories alone', () => {
    const vars = readVariables('?var-repo=acme/orders-api&var-event=push')
    const page = runsPageOf(held, repos, { vars, status: 'all', search: '', limit: 100 })
    expect([page.repos, page.in_range, page.newest]).toEqual([1, 2, '2026-12-22T11:59:00Z'])
  })

  it('has the filters the server offers', () => {
    const { options, total } = runsFiltersOf(held)
    for (const key of ['workflow', 'branch', 'event', 'actor'] as const) {
      expect(options[key].toSorted()).toEqual(cases.filters[key])
      expect(total[key]).toBe(cases.filters[key].length)
    }
  })

  it('offers what the picked repositories ran alone', () => {
    const ran = held.filter((r) => r.repo === 'acme/orders-api')
    const { options, total } = runsFiltersOf(held, ['acme/orders-api'])
    expect(options.workflow).toEqual([...new Set(ran.map((r) => r.workflow))].toSorted())
    expect(options.workflow.length).toBeLessThan(cases.filters.workflow.length)
    expect(total.workflow).toBe(options.workflow.length)
  })
})

describe('a page that holds every run of the range', () => {
  const all = runsPageOf(held, repos, { vars: readVariables(''), status: 'all', search: '', limit: 100 })

  it('is narrowed here as the server would narrow it', () => {
    expect(isWhole(all)).toBe(true)
    expect(said(narrowed(all, 'failed', 'cart'))).toEqual({
      ...said(
        runsPageOf(held, repos, { vars: readVariables(''), status: 'failed', search: 'cart', limit: 100 }),
      ),
    })
  })

  it('is no longer whole with fewer rows', () => {
    expect(isWhole({ ...all, runs: all.runs.slice(0, 5) })).toBe(false)
  })
})

describe('what the server answers', () => {
  it('is read with its updates of Dependabot under one workflow', () => {
    const page = readRunsPage({ runs: cases.lists[0], total: 38_211, cut: 3, kept: 30, newest: cases.newest })
    expect(page.runs.map((r) => r.workflow)).toContain('Dependabot')
    expect([page.total, page.cut, page.kept, page.newest]).toEqual([38_211, 3, 30, cases.newest])
  })

  it('is refused when it holds no runs', () => {
    expect(() => readRunsPage({ total: 1 })).toThrow('runs payload')
  })

  it('may leave out values of a filter, and says so', () => {
    const some = readRunsFilters({
      branch: { options: ['main'], total: 412 },
      actor: { options: ['ana'], total: 1 },
    })
    expect(some.options).toEqual({ workflow: [], branch: ['main'], event: [], actor: ['ana'] })
    expect(areWhole(some)).toBe(false)
    expect(areWhole(readRunsFilters({ actor: { options: ['ana'], total: 1 } }))).toBe(true)
  })
})

describe('how much of the list is asked for', () => {
  it('is more at first over a few repositories, whose runs then are all there', () => {
    expect([1, 9, 10, 11, 1000].map(firstStep)).toEqual([300, 300, 300, 100, 100])
  })

  it('grows in steps to the most the server gives', () => {
    expect([100, 250, 300, 1000].map(nextStep)).toEqual([300, 300, 1000, 1000])
  })
})
