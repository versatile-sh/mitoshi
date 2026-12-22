import type { Page } from '@playwright/test'
import { demoAnswer } from './demoAnswer'
import type { PageCase } from './pages'

type Body = Record<string, unknown>

const SHOP = 'repo=versatile-sh/web-shop'
const MODEL = `#/tuning?tab=what-if&${SHOP}&workflow=ci`
const REFUSED = 'The token may not read this. It needs read access to the Actions of the repository.'

const patched = (file: string, change: Body) => (page: Page) =>
  demoAnswer<Body>(page, `${file}.json`, (body) => ({ ...body, ...change }))

const noRuns = { runs: 0, success: 0, failure: 0, cancelled: 0, other: 0 }
const noTimes = { p50_s: null, p95_s: null, success_pct: null }

const noTrends = (page: Page) =>
  demoAnswer<{ buckets: Body[]; totals: Body }>(page, 'trends/fleet.json', (body) => ({
    ...body,
    buckets: body.buckets.map((b) => ({ ...b, ...noRuns, ...noTimes })),
    totals: { ...body.totals, now: { ...noRuns, ...noTimes } },
    repositories: [],
    workflows: [],
    changes: [],
  }))

const noCost = async (page: Page) => {
  await patched('cost/window', {
    runs: 0,
    total_micros: 0,
    billed_minutes: 0,
    repositories: [],
    workflows: [],
    runners: [],
    tables: { repositories: [], workflows: [], runners: [] },
    jobs: [],
  })(page)
  await patched('cost/month', { so_far_micros: 0, forecast: null, budget: null, repositories: [] })(page)
}

const noDeploys = (page: Page) =>
  demoAnswer<{ repositories: Body[] }>(page, 'delivery.json', (body) => ({
    ...body,
    measured: 0,
    repositories: body.repositories.map((r) => ({ ...r, definition: null })),
    deploys: [],
    changes: [],
  }))

const press = (selector: string) => async (page: Page) => {
  await page.locator(selector).first().click()
}

/** The views of the Performance group: each one full, narrowed, with something opened and with nothing to show. */
export const performancePages: PageCase[] = [
  { id: 'performance-trends', hash: '#/trends' },
  { id: 'performance-trends-workflow', hash: `#/trends?${SHOP}&workflow=ci` },
  { id: 'performance-trends-none', hash: '#/trends', mock: noTrends },
  { id: 'performance-queue-repo', hash: `#/queue?${SHOP}&label=linux&target=60` },
  { id: 'performance-queue-none', hash: '#/queue', mock: patched('queue/plan', { capacity: [] }) },
  { id: 'performance-cost-workflows', hash: '#/cost?by=workflows' },
  { id: 'performance-cost-runners', hash: '#/cost?by=runners' },
  {
    id: 'performance-cost-budgets',
    hash: '#/cost',
    prepare: press('#cost-budgets .cell-head .btn:has-text("Edit")'),
  },
  { id: 'performance-cost-none', hash: '#/cost', mock: noCost },
  { id: 'performance-delivery', hash: '#/delivery' },
  { id: 'performance-delivery-changes', hash: '#/delivery?list=changes' },
  { id: 'performance-delivery-repo', hash: '#/delivery?repo=versatile-sh/orders-api&list=failures' },
  { id: 'performance-delivery-named', hash: '#/delivery?repo=versatile-sh/vtc&deploy=branch:main' },
  { id: 'performance-delivery-undecided', hash: '#/delivery?repo=versatile-sh/design-kit' },
  { id: 'performance-delivery-none', hash: '#/delivery', mock: noDeploys },
  { id: 'performance-tuning', hash: '#/tuning' },
  { id: 'performance-tuning-table', hash: '#/tuning', prepare: press('.segmented-item:has-text("Table")') },
  { id: 'performance-tuning-workflow', hash: `#/tuning?${SHOP}&workflow=ci`, prepare: press('.tn-head') },
  {
    id: 'performance-tuning-none',
    hash: '#/tuning',
    mock: patched('tuning', { suggestions: [], map: { workflows: [], kinds: [] } }),
  },
  { id: 'performance-what-if', hash: '#/tuning?tab=what-if' },
  { id: 'performance-what-if-model', hash: MODEL },
  {
    id: 'performance-what-if-changed',
    hash: `${MODEL}&edit=shards:browser:6&edit=undep:browser:build`,
    prepare: press('button.wi-lane:has-text("browser")'),
  },
  {
    id: 'performance-what-if-refused',
    hash: MODEL,
    mock: patched('tuning/whatif/web-shop-ci', { reason: 'few_runs', today: null, jobs: [], ideas: [] }),
  },
  { id: 'performance-runners', hash: '#/tuning?tab=runners' },
  {
    id: 'performance-runners-none',
    hash: '#/tuning?tab=runners',
    mock: patched('tuning/runners', { jobs: [], sampled_runs: 0 }),
  },
  { id: 'performance-storage', hash: '#/tuning?tab=storage' },
  { id: 'performance-storage-repo', hash: `#/tuning?tab=storage&${SHOP}` },
  { id: 'performance-storage-pays', hash: '#/tuning?tab=storage&repo=versatile-sh/vtc' },
  {
    id: 'performance-storage-refused',
    hash: `#/tuning?tab=storage&${SHOP}`,
    mock: patched('tuning/storage/web-shop', {
      caches: null,
      artifacts: null,
      caches_reason: REFUSED,
      artifacts_reason: REFUSED,
      suggestions: [],
    }),
  },
  { id: 'performance-waste', hash: '#/tuning?tab=waste' },
  { id: 'performance-waste-none', hash: '#/tuning?tab=waste', mock: patched('tuning', { losses: [] }) },
]
