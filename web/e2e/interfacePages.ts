import { fileURLToPath } from 'node:url'
import type { Page } from '@playwright/test'
import { demoAnswer } from './demoAnswer'
import type { PageCase } from './pages'

type Json = Record<string, unknown>
type Rows = Json[]

/** The view of the demo that its tests act on most. */
export const VIEW = '#/run/:owner/:repo/:run/:attempt?tab=tests'

const LISTED = 2000
const LONG = 'a control with a very long name that a person wrote once and that nobody ever wanted to cut'

const rows = (body: Json, key: string): Rows => body[key] as Rows

const edited = (path: string, edit: (body: Json) => Json) => (page: Page) =>
  demoAnswer(page, `${path}.json`, edit)

const with_ = (over: Json) => (body: Json) => ({ ...body, ...over })

const copies = (row: Json | undefined, count: number, name: (i: number) => Json): Rows =>
  Array.from({ length: count }, (_, i) => ({ ...row, ...name(i) }))

const hex = (i: number): string => i.toString(16).padStart(16, '0')

const base = {
  run_id: 50322552217,
  run_attempt: 1,
  run_number: 1116,
  sha: '5d41402abc4b2a76b9719d911017c592ae1f3c08',
  at: '2026-12-18T09:40:12Z',
  partial: false,
  total: { controls: 5200, used: 1300 },
  problems: 40,
}

const doubtful = {
  gaps: ['still_running', 'missing_shard', 'failed_tests'],
  shards: { total: 8, reported: [1, 2, 3, 6, 7, 8], missing: [4, 5] },
  notes: [
    { path: 'interface-4.zip', reason: 'too_large', count: 1 },
    { path: 'interface-6.zip', reason: 'expired', count: 1 },
  ],
}

const crowded = (body: Json): Json => ({
  ...body,
  ...doubtful,
  base,
  no_base: '',
  total: { controls: 5400, used: 1200 },
  change: { new: 240, untested: 180, lost: 12 },
  controls: copies(rows(body, 'controls')[0], LISTED, (i) => ({
    id: hex(i),
    name: i % 5 === 0 ? `${LONG} ${i}` : `Control ${i}`,
    state: i < 180 ? 'new' : 'known',
    lost: i >= 180 && i < 192,
    tests: i < 192 ? 0 : i % 4,
  })),
  views: copies(rows(body, 'views')[0], 600, (i) => ({
    view: `/workspaces/:workspace/projects/:project/settings/integrations/${i}?section=advanced`,
    new: i % 3,
    untested: i % 2,
    state: i % 9 === 0 ? 'new' : 'known',
  })),
})

const crowdedMap = (body: Json): Json => ({
  ...body,
  controls: copies(rows(body, 'controls')[0], 1500, (i) => ({
    id: hex(i),
    name: i % 5 === 0 ? `${LONG} ${i}` : `Control ${i}`,
    in: '',
    shared: false,
    state: i < 40 ? 'new' : 'known',
    tests: i % 3,
    used_by: [],
    problems: [],
    places: [{ screen: 0, box: [10 + 60 * (i % 20), 10 + 30 * Math.floor(i / 20), 50, 22], look: true }],
  })),
})

const withoutBase = with_({ base: null, no_base: 'no_run', change: null })

const crowdedAccess = (body: Json): Json => ({
  ...body,
  ...doubtful,
  base,
  no_base: '',
  total: { critical: 300, serious: 900, moderate: 200, minor: 100, '': 20 },
  change: { new: 200, known: 1200, unknown: 120, fixed: 60 },
  problems: copies(
    rows(body, 'problems').find((p) => !p['review']),
    1500,
    (i) => ({
      id: hex(i),
      name: i % 5 === 0 ? `${LONG} ${i}` : `Element ${i}`,
      severity: (['critical', 'serious', 'moderate', 'minor', ''] as const)[i % 5],
      state: (['new', 'known', 'unknown'] as const)[i % 3],
      message: `Element has insufficient color contrast of 3.1, expected 4.5:1 ${LONG}`,
    }),
  ),
  fixed: copies(rows(body, 'problems')[0], 60, (i) => ({ id: hex(i + 5000), review: false })),
})

const crowdedFleet = (body: Json): Json => {
  const names = Array.from({ length: 12 }, (_, i) => `acme/a-repository-with-a-long-name-${i}`)
  const spread = (list: Rows) =>
    names.flatMap((repo, i) =>
      list.slice(0, 40).map((r, j) => Object.assign({}, r, { repo, run_id: 100 * i + j })),
    )
  return {
    ...body,
    repos: names.flatMap((repo) =>
      rows(body, 'repos')
        .slice(0, 1)
        .map((r) => Object.assign({}, r, { repo })),
    ),
    trend: names.flatMap((repo) => {
      const own = rows(body, 'trend').filter((p) => p['repo'] === rows(body, 'repos')[0]?.['repo'])
      return own.map((p) => Object.assign({}, p, { repo }))
    }),
    views: spread(rows(body, 'views')),
    rules: spread(rows(body, 'rules')),
    coverage: {
      ...(body['coverage'] as Json),
      repos: names.length,
      runs: 412,
      views: 2160,
      views_untouched: 960,
      rules: 60,
    },
  }
}

const fleetWithout = (over: Json) => (body: Json) => ({
  ...body,
  repos: [],
  trend: [],
  views: [],
  rules: [],
  coverage: { ...(body['coverage'] as Json), runs: 0, runs_partial: 0, ...over },
})

const manyRuns = (body: Json): Json => {
  const [run] = rows(body, 'runs')
  const counts = { new: 12, untested: 7, lost: 1 }
  return {
    ...body,
    runs: [
      {
        ...run,
        base,
        no_base: '',
        change: counts,
        accessibility: { new: 3, known: 40, unknown: 2, fixed: 1 },
      },
      {
        ...run,
        run_id: 2,
        workflow: 'browser tests of every supported language',
        base,
        change: { new: 0, untested: 0, lost: 0 },
      },
      {
        ...run,
        run_id: 3,
        workflow: 'nightly',
        base: null,
        no_base: 'unread',
        change: null,
        accessibility: null,
        gaps: ['missing_shard'],
      },
      {
        ...run,
        run_id: 4,
        workflow: 'pages',
        total: null,
        change: null,
        base: null,
        no_base: 'no_run',
        accessibility: null,
      },
    ],
  }
}

const openControl = async (page: Page) => {
  await page.locator('.ui-box.is-used').first().click()
  await page.locator('.ui-fold.is-open').waitFor()
}

const openLayer = async (page: Page) => {
  await page.getByRole('button', { name: /^Layer of the page/ }).click()
  await page.locator('[data-slot="popover-content"]').getByRole('option').last().click()
}

const openTests = async (page: Page) => {
  await page.getByRole('button', { name: /^Opened by \d+ tests?$/ }).click()
  await page.locator('.ui-pop').waitFor()
}

const openProblem = async (page: Page) => {
  await page.locator('#access-view a.row-link').first().click()
  await page.getByRole('heading', { name: 'What the tool said' }).waitFor()
}

const openRow = async (page: Page) => {
  await page.locator('#interface-fleet tbody a.row-link').nth(1).click()
  await page.locator('.e2e-one-head').waitFor()
}

const openElement = async (page: Page) => {
  await openRow(page)
  await page.locator('#interface-rule-elements .ui-fold button').first().click()
  await page.locator('#interface-rule-elements .ui-fold.is-open').waitFor()
}

const CONTROLS = 'run/interface'
const MAPS = 'run/interface/view/*'
const ACCESS = 'run/a11y'
const FLEET = 'interface'

const ONE_MAP = new URL(
  '../public/demo/run/interface/view/run-owner-repo-run-attempt-tab-tests.json',
  import.meta.url,
)

const crowdedViews = async (page: Page) => {
  await edited(CONTROLS, crowded)(page)
  await page.route('**/demo/run/interface/view/workspaces-*.json', (route) =>
    route.fulfill({ path: fileURLToPath(ONE_MAP) }),
  )
}

/** The views Interface and Accessibility of a run, the fleet page and the pull request, in the states that a person meets. */
export const interfacePages = (runTests: string, pull: string, repo: string): PageCase[] => {
  const used = `${runTests}&tool=interface`
  const access = `${runTests}&tool=accessibility`
  const map = `${used}&page=${encodeURIComponent(VIEW)}`
  return [
    { id: 'interface-views', place: used },
    { id: 'interface-controls', place: `${used}&list=controls` },
    { id: 'interface-controls-none', place: `${used}&list=controls&q=nothing-is-called-this` },
    { id: 'interface-no-base', place: used, mock: edited(CONTROLS, withoutBase) },
    { id: 'interface-crowded', place: used, mock: crowdedViews },
    { id: 'interface-crowded-controls', place: `${used}&list=controls`, mock: crowdedViews },
    {
      id: 'interface-none',
      place: used,
      mock: edited(CONTROLS, with_({ total: null, change: null, views: [], controls: [], unopened: [] })),
    },
    { id: 'interface-map', place: map },
    { id: 'interface-map-control', place: map, prepare: openControl },
    { id: 'interface-map-layer', place: map, prepare: openLayer },
    { id: 'interface-map-tests', place: map, prepare: openTests },
    { id: 'interface-map-crowded', place: map, mock: edited(MAPS, crowdedMap) },
    { id: 'interface-map-empty', place: map, mock: edited(MAPS, with_({ controls: [], problems: [] })) },
    { id: 'accessibility-problems', place: access },
    { id: 'accessibility-problem', place: access, prepare: openProblem },
    { id: 'accessibility-rules', place: `${access}&list=rules` },
    { id: 'accessibility-fixed', place: `${access}&list=fixed` },
    { id: 'accessibility-crowded', place: access, mock: edited(ACCESS, crowdedAccess) },
    {
      id: 'accessibility-clean',
      place: access,
      mock: edited(ACCESS, with_({ total: {}, rules: [], problems: [], review: 0 })),
    },
    {
      id: 'accessibility-none',
      place: access,
      mock: edited(ACCESS, with_({ total: null, change: null, rules: [], problems: [], fixed: [] })),
    },
    { id: 'fleet-interface', place: '/tests/interface' },
    { id: 'repo-interface', place: '/tests/interface', query: `var-repo=${repo}` },
    { id: 'fleet-interface-crowded', place: '/tests/interface', mock: edited(FLEET, crowdedFleet) },
    { id: 'fleet-interface-workflows', place: '/tests/interface?tab=workflows' },
    { id: 'fleet-interface-views', place: '/tests/interface?tab=views' },
    { id: 'fleet-interface-view', place: '/tests/interface?tab=views', prepare: openRow },
    { id: 'fleet-interface-rules', place: '/tests/interface?tab=accessibility' },
    { id: 'fleet-interface-rule', place: '/tests/interface?tab=accessibility', prepare: openElement },
    {
      id: 'fleet-interface-crowded-workflows',
      place: '/tests/interface?tab=workflows',
      mock: edited(FLEET, crowdedFleet),
    },
    {
      id: 'fleet-interface-crowded-views',
      place: '/tests/interface?tab=views',
      mock: edited(FLEET, crowdedFleet),
    },
    {
      id: 'fleet-interface-crowded-rules',
      place: '/tests/interface?tab=accessibility',
      mock: edited(FLEET, crowdedFleet),
    },
    {
      id: 'fleet-interface-none',
      place: '/tests/interface',
      mock: edited(FLEET, fleetWithout({ stored_history: true })),
    },
    {
      id: 'fleet-interface-no-store',
      place: '/tests/interface',
      mock: edited(FLEET, fleetWithout({ stored_history: false })),
    },
    { id: 'pr-interface', place: pull, mock: edited('pr/interface-712', manyRuns) },
  ]
}
