import type { Page } from '@playwright/test'
import { demoAnswer } from './demoAnswer'
import type { PageCase } from './pages'

type Coverage = { coverage: Record<string, unknown> }

const nothingRead = (page: Page) =>
  demoAnswer<Coverage & { groups: unknown[]; totals: unknown }>(page, 'findings.json', (body) => ({
    ...body,
    groups: [],
    totals: { findings: 0, groups: 0, saving_s: 0, saving_usd: 0 },
    coverage: { runs_considered: 0, runs_analysed: 0, runs_failed: 0, runs_unread: 88, pending: 0 },
  }))

const partlyRead = (page: Page) =>
  demoAnswer<Coverage>(page, 'findings.json', (body) => ({
    ...body,
    coverage: { ...body.coverage, runs_unread: 120, repos: [] },
  }))

type FailuresBody = { runs: object[]; coverage: Record<string, unknown> }

const noFailureRead = (page: Page) =>
  demoAnswer<FailuresBody>(page, 'failures.json', (body) => ({
    causes: [],
    runs: body.runs.map((r) => ({ ...r, read: false, jobs: [], hits: [] })),
    coverage: { ...body.coverage, read: 0 },
  }))

const someFailuresRead = (page: Page) =>
  demoAnswer<FailuresBody>(page, 'failures.json', (body) => ({
    ...body,
    runs: body.runs.map((r, i) => (i % 3 ? r : { ...r, read: false, jobs: [], hits: [] })),
    coverage: { ...body.coverage, read: 46 },
  }))

type Line = Record<string, unknown>

const searchAnswer = (lines: Line[], coverage: Record<string, unknown>) => ({
  lines,
  total: lines.length,
  histogram: [],
  fields: {},
  coverage: {
    source: 'cache',
    runs_scanned: 88,
    jobs_searched: 0,
    jobs_not_cached: 0,
    truncated: false,
    ...coverage,
  },
})

const noLogHere = async (page: Page) => {
  await noFailureRead(page)
  await demoAnswer<Line[]>(page, 'logs.json', () => searchAnswer([], { jobs_not_cached: 412 }))
}

const someLogsHere = async (page: Page) => {
  await someFailuresRead(page)
  await demoAnswer<Line[]>(page, 'logs.json', (body) =>
    searchAnswer(body, { jobs_searched: 96, jobs_not_cached: 316, truncated: true }),
  )
}

type Card = Record<string, unknown> & { repo: string }

type OverviewBody = { repos: Card[] }

const manyRepos = (page: Page) =>
  demoAnswer<OverviewBody>(page, 'overview.json', (body) => ({
    ...body,
    repos: Array.from({ length: 320 }, (_, i) => {
      const card = body.repos[i % body.repos.length]!
      return i < body.repos.length ? card : { ...card, repo: `${card.repo}-platform-service-number-${i}` }
    }),
  }))

const unreadCard = ({ repo, provider, default_branch }: Card, unread: string): Card => ({
  repo,
  provider,
  default_branch,
  health: 'unknown',
  running: 0,
  queued: 0,
  failed_24h: 0,
  runs: 0,
  failed_runs: 0,
  success_rate_7d: null,
  p50_duration_s: null,
  p50_trend_pct: null,
  open_prs: 0,
  sparkline: [],
  unread,
})

const someReposUnread = (page: Page) =>
  demoAnswer<OverviewBody>(page, 'overview.json', (body) => ({
    ...body,
    repos: body.repos.map((card, i) =>
      i < 3 ? card : unreadCard(card, ['pending', 'paused', 'refused'][i % 3]!),
    ),
  }))

const openLine = async (page: Page) => {
  await page.locator('.lg-head').first().click()
  await page.locator('.lg-detail').first().waitFor()
}

const openRow = async (page: Page) => {
  await page.locator('.ins-toggle').first().click()
  await page.locator('.open-row').first().waitFor()
}

/** The fleet pages of the menu in the states a person meets: narrowed, with a row open, partly read and with nothing read. */
export const fleetPages: PageCase[] = [
  { id: 'insights-new', hash: '#/insights?new=1' },
  {
    id: 'insights-one-repository',
    hash: '#/insights?severity=high',
    query: 'var-repo=versatile-sh/web-shop',
  },
  { id: 'insights-no-match', hash: '#/insights?severity=high&detector=SET001' },
  {
    id: 'insights-open-row',
    hash: '#/insights',
    prepare: openRow,
  },
  { id: 'insights-partly-read', hash: '#/insights', mock: partlyRead },
  { id: 'insights-nothing-read', hash: '#/insights', mock: nothingRead },
  { id: 'failures-by-hour', hash: '#/failures?over=hours&by=steps' },
  { id: 'failures-runs', hash: '#/failures?view=runs&by=tests' },
  { id: 'failures-red-now', hash: '#/failures?red=1' },
  { id: 'failures-no-match', hash: '#/failures?kind=lint&slot=6-3', query: 'var-repo=versatile-sh/vtc' },
  { id: 'failures-open-cause', hash: '#/failures', prepare: openRow },
  { id: 'failures-partly-read', hash: '#/failures', mock: someFailuresRead },
  { id: 'failures-nothing-read', hash: '#/failures', mock: noFailureRead },
  { id: 'logs-repeated', hash: '#/logs?view=repeated', prepare: openLine },
  { id: 'logs-open-line', hash: '#/logs', prepare: openLine },
  { id: 'logs-no-match', hash: '#/logs', query: 'q=job:nowhere' },
  { id: 'logs-one-repository', hash: '#/logs', query: 'var-repo=versatile-sh/web-shop&q=' },
  { id: 'logs-partly-read', hash: '#/logs', mock: someLogsHere },
  { id: 'logs-nothing-read', hash: '#/logs', mock: noLogHere },
  { id: 'repositories-filtered', hash: '#/repos?health=failing,warn&sort=duration' },
  { id: 'repositories-slower', hash: '#/repos?slower=1' },
  { id: 'repositories-no-match', hash: '#/repos?q=nothing-here' },
  { id: 'repositories-one', hash: '#/repos', query: 'var-repo=versatile-sh/web-shop' },
  { id: 'repositories-many', hash: '#/repos', mock: manyRepos },
  { id: 'repositories-partly-read', hash: '#/repos', mock: someReposUnread },
]
