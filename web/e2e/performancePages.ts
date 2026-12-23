import type { Page } from '@playwright/test'
import { demoAnswer } from './demoAnswer'
import type { PageCase } from './pages'

type Body = Record<string, unknown>

const SHOP = 'var-repo=versatile-sh/web-shop'
const SHOP_CI = `${SHOP}&var-workflow=ci`
const MODEL = `/tuning?tab=what-if&${SHOP_CI}`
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
  { id: 'performance-trends', place: '/trends' },
  { id: 'performance-trends-compared', place: '/trends?chart=results&list=workflows' },
  { id: 'performance-trends-workflow', place: `/trends?${SHOP_CI}` },
  { id: 'performance-trends-none', place: '/trends', mock: noTrends },
  { id: 'performance-queue-repo', place: `/queue?${SHOP}&label=linux&target=60` },
  {
    id: 'performance-queue-unplanned',
    place: '/queue?by=repository',
    mock: patched('queue/plan', { capacity: [] }),
  },
  { id: 'performance-queue-none', place: '/queue', mock: patched('queue', { labels: [], repos: [] }) },
  { id: 'performance-cost-workflows', place: '/cost?by=workflows' },
  { id: 'performance-cost-runners', place: '/cost?by=runners' },
  {
    id: 'performance-cost-budgets',
    place: '/cost?by=budgets&chart=month',
    prepare: press('#cost-breakdown .cell-head .btn:has-text("Edit")'),
  },
  { id: 'performance-cost-jobs', place: '/cost?by=jobs' },
  { id: 'performance-cost-part', place: `/cost?chart=month&${SHOP_CI}&var-ref=pr` },
  { id: 'performance-cost-none', place: '/cost', mock: noCost },
  { id: 'performance-delivery', place: '/delivery' },
  { id: 'performance-delivery-deploys', place: '/delivery?list=deploys' },
  { id: 'performance-delivery-changes', place: '/delivery?list=changes' },
  { id: 'performance-delivery-repo', place: '/delivery?var-repo=versatile-sh/orders-api&list=failures' },
  { id: 'performance-delivery-named', place: '/delivery?var-repo=versatile-sh/vtc&deploy=branch:main' },
  { id: 'performance-delivery-undecided', place: '/delivery?var-repo=versatile-sh/design-kit' },
  { id: 'performance-delivery-none', place: '/delivery', mock: noDeploys },
  { id: 'performance-tuning', place: '/tuning' },
  { id: 'performance-tuning-table', place: '/tuning', prepare: press('.segmented-item:has-text("Table")') },
  {
    id: 'performance-tuning-workflow',
    place: `/tuning?${SHOP_CI}`,
    prepare: press('.tn-item .open-toggle'),
  },
  {
    id: 'performance-tuning-none',
    place: '/tuning',
    mock: patched('tuning', { suggestions: [], map: { workflows: [], kinds: [] } }),
  },
  { id: 'performance-what-if', place: '/tuning?tab=what-if' },
  { id: 'performance-what-if-model', place: MODEL },
  {
    id: 'performance-what-if-changed',
    place: `${MODEL}&edit=shards:browser:6&edit=undep:browser:build`,
    prepare: press('button.wi-lane:has-text("browser")'),
  },
  {
    id: 'performance-what-if-refused',
    place: MODEL,
    mock: patched('tuning/whatif/web-shop-ci', { reason: 'few_runs', today: null, jobs: [], ideas: [] }),
  },
  { id: 'performance-runners', place: '/tuning?tab=runners' },
  {
    id: 'performance-runners-none',
    place: '/tuning?tab=runners',
    mock: patched('tuning/runners', { jobs: [], sampled_runs: 0 }),
  },
  { id: 'performance-storage', place: '/tuning?tab=storage' },
  { id: 'performance-storage-repo', place: `/tuning?tab=storage&${SHOP}` },
  {
    id: 'performance-storage-artifacts',
    place: `/tuning?tab=storage&${SHOP}`,
    prepare: press('#tuning-kept .segmented-item:has-text("Artifacts")'),
  },
  { id: 'performance-storage-pays', place: '/tuning?tab=storage&var-repo=versatile-sh/vtc' },
  {
    id: 'performance-storage-refused',
    place: `/tuning?tab=storage&${SHOP}`,
    mock: patched('tuning/storage/web-shop', {
      caches: null,
      artifacts: null,
      caches_reason: REFUSED,
      artifacts_reason: REFUSED,
      suggestions: [],
    }),
  },
  { id: 'performance-waste', place: '/tuning?tab=waste' },
  { id: 'performance-waste-none', place: '/tuning?tab=waste', mock: patched('tuning', { losses: [] }) },
]
