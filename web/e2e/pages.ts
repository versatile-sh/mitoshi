import type { Page } from '@playwright/test'
import { comparePages } from './comparePages'

export const REPO = 'versatile-sh/vtc'
export const RUN = `${REPO}/50322554217/0`

/** Page or state ids whose last panel may stop short of the bottom of the screen, each with the reason. */
export const bottomGapWaivers: Record<string, string> = {}

export type PageCase = {
  id: string
  hash: string
  query?: string
  mock?: (page: Page) => Promise<void>
  prepare?: (page: Page) => Promise<void>
}

type DemoPr = { summary?: Record<string, unknown> }

const patchPr = (number: string, edit: (detail: DemoPr) => void) => async (page: Page) => {
  await page.route(`**/demo/pr/${number}.json`, async (route) => {
    const response = await route.fetch()
    const detail = (await response.json()) as DemoPr
    edit(detail)
    await route.fulfill({ response, json: detail })
  })
  await page.reload()
  await page.getByText('Telemetry unavailable').waitFor()
}

const withoutSamples = patchPr('709', (detail) => {
  if (detail.summary) detail.summary.has_samples = false
})

const withoutSummary = patchPr('712', (detail) => {
  delete detail.summary
})

const settingsTabs = ['general', 'display', 'data', 'detectors', 'cost', 'tokens', 'orgs']

const runTabs = [
  'summary',
  'jobs',
  'graph',
  'shards',
  'workflow',
  'failures',
  'insights',
  'tests',
  'artifacts',
]

const RUN_TESTS = `#/run/${RUN}?tab=tests`

const testIds = {
  failed: 'ea9c3f6d3e0c34f917334f1b7ab7a895',
  visual: '3894cdafc802da9e7090e580471f10a5',
  flaky: '9dfa2ec86c9f9c35a6307b106fa2df0d',
  passed: '73e01f0ecd3a682530c511500987d346',
  'not-run': 'daa4399cd09e37560d3756dd4ce9cd8d',
}

const cypressIds = {
  '': 'd878d56625f0375c46785f8a2136db04',
  '-flaky': '0131f2a639693e4f9487e88b70dee2e8',
  '-skipped': 'cbbbe0f6535fa3de385c21f797b28181',
}

const keptId = 'e9e5c26451137dfa9d75c7ccc70bef26'

const VISUAL_TEST = `${RUN_TESTS}&test=${testIds.visual}&retry=1`

const unitTests = [
  {
    seq: 1,
    pkg: 'pkg/cart',
    name: 'TestTotal',
    outcome: 'fail',
    duration_s: 0.12,
    output: ['got 15, want 16'],
  },
  { seq: 2, pkg: 'pkg/cart', name: 'TestAdd', outcome: 'pass', duration_s: 0.01 },
  { seq: 3, pkg: 'pkg/order', name: 'TestOrder', outcome: 'pass', duration_s: 0.008 },
]

const unitJob = {
  job_id: 155249746937,
  seq: 3,
  runner: 'go test',
  done: 3,
  total: 3,
  failed: 1,
  running: [],
  running_more: 0,
  dropped: 0,
  finished: unitTests,
}

/** Picks an option of a switch by its label, also where a narrow screen shows it as a select. */
export const choose = (label: string, option: string) => async (page: Page) => {
  const host = page.locator('.segmented-host').filter({ has: page.locator(`[aria-label="${label}"]`) })
  await host.waitFor()
  if (await host.evaluate((el) => el.classList.contains('is-compact')))
    await host.locator('select').selectOption({
      label: (await host.locator('option', { hasText: option }).first().textContent()) ?? option,
    })
  else await host.locator('.segmented-item', { hasText: option }).click()
}

const patched = (path: string, over: Record<string, unknown>) => async (page: Page) => {
  await page.route(`**/demo/${path}.json`, async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...((await response.json()) as object), ...over } })
  })
}

const MACHINES = { hash: `${RUN_TESTS}&view=timeline`, query: 'e2e=machines' }

const compareMachines = async (page: Page) => {
  await page.getByRole('button', { name: /^Compare 1 to/ }).click()
  await page.getByRole('dialog').waitFor()
}

const manyMachines = {
  framework: 'playwright',
  forecast: {
    machines: 40,
    workers: 4,
    others: 1,
    duration_ms: 1_260_000,
    machine_ms: 46_800_000,
    overhead_ms: 154_000,
    model_ms: 1_241_000,
    best: 26,
    limit: { machines: 26, duration_ms: 1_198_000, job: 'Install, build and test the packaged application' },
    choices: Array.from({ length: 80 }, (_, i) => ({
      machines: i + 1,
      duration_ms: Math.max(1_198_000, 154_000 + 27_000_000 / (i + 1)),
      machine_ms: 40_640_000 + 154_000 * (i + 1),
    })),
  },
}

const noErrors = { errors: [], total: 0, failures: 0 }

type SampleErrors = { can_read_text?: boolean; error?: { message?: string }; errors?: { message?: string }[] }

const withoutErrorText = (path: string) => async (page: Page) => {
  await page.route(`**/demo/${path}.json`, async (route) => {
    const response = await route.fetch()
    const body = (await response.json()) as SampleErrors
    for (const e of [body.error, ...(body.errors ?? [])]) delete e?.message
    await route.fulfill({ response, json: { ...body, can_read_text: false } })
  })
}

const noRuns = { runs: [], run_count: 0, pass_rate: null, flaky_rate: null, p50_ms: null, trend: [] }

const actualOnly = {
  retry: 0,
  status: 'failed',
  started_at: '2026-12-18T15:08:19Z',
  duration_ms: 2340,
  worker: 0,
  parallel: 0,
  shard: 1,
  errors: [{ message: "Error: a snapshot doesn't exist at home.png, writing actual." }],
  media: [
    {
      id: '029ddf35a1ea4d130909ccab7cfd4c07',
      kind: 'image',
      name: 'home-actual.png',
      group: 'home',
      role: 'actual',
      content_type: 'image/png',
      size_bytes: 90544,
      inline: true,
      available: true,
    },
  ],
}

const onMachines = [
  { machine: 'blob-report-ubuntu-latest-1', retry: 0, status: 'passed' },
  { machine: 'blob-report-windows-latest-1', retry: 0, status: 'timed_out' },
  { machine: 'blob-report-windows-latest-1', retry: 1, status: 'failed' },
  { machine: 'blob-report-macos-latest-1', retry: 0, status: 'passed' },
].map((a) => ({ ...actualOnly, media: [], ...a, ...(a.status === 'passed' ? { errors: [] } : {}) }))

const pickReport = async (page: Page) => {
  await page.locator('#e2e-none .chip-btn').click()
  await page.getByRole('option').first().click()
}

const openIssueMenu = async (page: Page) => {
  await page.locator('.e2e-head-actions .popover-trigger').click()
  await page.getByRole('menuitem', { name: 'New issue on GitHub' }).waitFor()
}

const issueMenus: PageCase[] = [
  { id: 'run-test-issue', hash: `${RUN_TESTS}&test=${testIds.failed}`, prepare: openIssueMenu },
  {
    id: 'run-test-closed-issue',
    hash: `${RUN_TESTS}&test=${testIds.failed}`,
    mock: patched('run/e2e', { can_read_detail: false, jira: null }),
    prepare: openIssueMenu,
  },
]

const runTests: PageCase[] = [
  ...['compare', 'specs', 'tests', 'timeline'].map((view) => ({
    id: `run-tests-${view}`,
    hash: `${RUN_TESTS}&view=${view}`,
  })),
  { id: 'run-tests-filtered', hash: `${RUN_TESTS}&view=tests&outcome=failed&outcome=flaky&project=chromium` },
  { id: 'run-tests-no-match', hash: `${RUN_TESTS}&view=tests&q=zzzz` },
  { id: 'run-tests-timeline-filtered', hash: `${RUN_TESTS}&view=timeline&project=firefox` },
  { id: 'run-tests-machines', ...MACHINES },
  { id: 'run-tests-machines-open', ...MACHINES, prepare: compareMachines },
  {
    id: 'run-tests-machines-many',
    ...MACHINES,
    mock: patched('run/e2e/timeline-machines', { machines: [manyMachines] }),
    prepare: compareMachines,
  },
  ...['cypress', 'junit'].flatMap((tool) =>
    ['causes', 'compare', 'timeline'].map((view) => ({
      id: `run-tests-${tool}-${view}`,
      hash: `${RUN_TESTS}&view=${view}`,
      query: `e2e=${tool}`,
    })),
  ),
  {
    id: 'run-tests-unit',
    hash: RUN_TESTS,
    mock: patched('run/tests', { jobs: [unitJob] }),
    prepare: choose('Source of the tests', 'Unit'),
  },
  { id: 'run-tests-none', hash: RUN_TESTS, mock: patched('run/e2e', { runs: [], coverage: [] }) },
  { id: 'run-tests-unread', hash: RUN_TESTS, mock: patched('run/e2e', { runs: [] }) },
  { id: 'run-tests-names', hash: RUN_TESTS, query: 'e2e=names' },
  { id: 'run-tests-names-picked', hash: RUN_TESTS, query: 'e2e=names', prepare: pickReport },
  ...Object.entries(testIds).map(([name, id]) => ({
    id: `run-test-${name}`,
    hash: `${RUN_TESTS}&test=${id}`,
  })),
  ...Object.entries(cypressIds).map(([name, id]) => ({
    id: `run-test-cypress${name}`,
    hash: `${RUN_TESTS}&test=${id}`,
    query: 'e2e=cypress',
  })),
  { id: 'run-test-junit', hash: `${RUN_TESTS}&test=${testIds.failed}`, query: 'e2e=junit' },
  ...['specs', 'tests', 'timeline'].map((view) => ({
    id: `run-tests-rerun-${view}`,
    hash: `${RUN_TESTS}&view=${view}`,
    query: 'e2e=rerun',
  })),
  { id: 'run-test-rerun', hash: `${RUN_TESTS}&test=${keptId}`, query: 'e2e=rerun' },
  {
    id: 'run-test-closed',
    hash: `${RUN_TESTS}&test=${testIds.failed}`,
    mock: patched('run/e2e', { can_read_detail: false }),
  },
  { id: 'run-test-gone', hash: `${RUN_TESTS}&test=${'f'.repeat(32)}` },
  {
    id: 'run-test-machines',
    hash: `${RUN_TESTS}&test=${testIds.flaky}`,
    mock: patched(`run/e2e/test/${testIds.flaky}`, { attempts: onMachines }),
  },
  {
    id: 'run-test-one-image',
    hash: `${RUN_TESTS}&test=${testIds.visual}`,
    mock: patched(`run/e2e/test/${testIds.visual}`, { attempts: [actualOnly] }),
  },
]

const ERROR = `#/e2e/${REPO}?tab=errors&error=bb8253d5d158fe64`

const openBadge = async (page: Page) => {
  await page.locator('#e2e-list .cell-actions').getByRole('button', { name: 'Badge' }).click()
  await page.getByRole('dialog').locator('.e2e-badge').waitFor()
}

const e2ePages: PageCase[] = [
  { id: 'fleet-e2e-specs', hash: '#/e2e?tab=specs' },
  { id: 'fleet-e2e-errors', hash: '#/e2e?tab=errors' },
  { id: 'fleet-e2e-errors-no-text', hash: '#/e2e?tab=errors', mock: withoutErrorText('e2e/errors') },
  { id: 'fleet-e2e-errors-none', hash: '#/e2e?tab=errors', mock: patched('e2e/errors', noErrors) },
  { id: 'repo-e2e-error', hash: ERROR },
  { id: 'repo-e2e-error-no-text', hash: ERROR, mock: withoutErrorText('e2e/errors/bb8253d5d158fe64') },
  {
    id: 'repo-e2e-error-gone',
    hash: ERROR,
    mock: patched('e2e/errors/bb8253d5d158fe64', { error: null, tests: [], total: 0 }),
  },
  { id: 'fleet-e2e-none', hash: '#/e2e', mock: patched('e2e', noRuns) },
  { id: 'repo-e2e', hash: `#/e2e/${REPO}` },
  { id: 'repo-e2e-badge', hash: `#/e2e/${REPO}`, prepare: openBadge },
  {
    id: 'repo-e2e-no-badge',
    hash: `#/e2e/${REPO}`,
    mock: patched('config', { badges: [] }),
    prepare: openBadge,
  },
  ...['specs', 'tests', 'errors', 'flaky', 'slowest'].map((tab) => ({
    id: `repo-e2e-${tab}`,
    hash: `#/e2e/${REPO}?tab=${tab}`,
  })),
  { id: 'repo-e2e-one-spec', hash: `#/e2e/${REPO}?tab=tests&spec=tests/checkout.spec.ts` },
  { id: 'e2e-test-history', hash: `#/e2e/${REPO}/test/${testIds.failed}` },
]

const repoTabs = ['overview', 'runs', 'workflows', 'prs', 'insights', 'failures', 'logs', 'trends']

export const pages: PageCase[] = [
  { id: 'fleet-home', hash: '#/' },
  { id: 'repositories', hash: '#/repos' },
  ...['runs', 'prs', 'flaky', 'profile', 'e2e', 'queue', 'cost'].map((name) => ({
    id: `fleet-${name}`,
    hash: `#/${name}`,
  })),
  ...['failures', 'insights', 'logs', 'trends'].map((tab) => ({ id: `pick-${tab}`, hash: `#/${tab}` })),
  ...['flaky', 'profile'].map((name) => ({ id: `repo-${name}`, hash: `#/${name}/${REPO}` })),
  ...repoTabs.map((t) => ({
    id: `repo-${t}`,
    hash: t === 'overview' ? `#/r/${REPO}` : `#/r/${REPO}/${t}`,
  })),
  ...runTabs.map((t) => ({
    id: `run-${t}`,
    hash: t === 'summary' ? `#/run/${RUN}` : `#/run/${RUN}?tab=${t}`,
  })),
  ...runTests,
  ...issueMenus,
  ...e2ePages,
  ...comparePages(RUN_TESTS, `#/pr/${REPO}/712`),
  { id: 'run-small', hash: `#/run/${RUN}`, query: 'run=small' },
  { id: 'run-small-failures', hash: `#/run/${RUN}?tab=failures`, query: 'run=small' },
  ...['704', '709', '712'].map((n) => ({ id: `pr-${n}`, hash: `#/pr/${REPO}/${n}` })),
  { id: 'pr-709-files', hash: `#/pr/${REPO}/709?tab=files` },
  { id: 'pr-709-no-samples', hash: `#/pr/${REPO}/709`, prepare: withoutSamples },
  { id: 'pr-712-no-summary', hash: `#/pr/${REPO}/712`, prepare: withoutSummary },
  {
    id: 'pr-704-notes',
    hash: `#/pr/${REPO}/704`,
    prepare: async (page) => {
      for (const summary of await page.locator('.pr-md-details > summary').all()) await summary.click()
    },
  },
  { id: 'run-graph-job', hash: `#/run/${RUN}?tab=graph&job=155249746937` },
  { id: 'alerting-rules', hash: '#/alerting/rules' },
  { id: 'alerting-sinks', hash: '#/alerting/sinks' },
  { id: 'alerting-thresholds', hash: '#/alerting/thresholds' },
  { id: 'trends', hash: `#/trends/${REPO}` },
  { id: 'logs', hash: `#/logs/${REPO}` },
  { id: 'failures', hash: `#/failures/${REPO}` },
  { id: 'failures-fleet', hash: '#/failures' },
  { id: 'insights', hash: `#/insights/${REPO}` },
  { id: 'local-runs', hash: '#/local' },
  ...settingsTabs.map((t) => ({
    id: `settings-${t}`,
    hash: `#/settings/${t}`,
  })),
  { id: 'integrations', hash: '#/settings/integrations' },
  { id: 'access', hash: '#/settings/access' },
  { id: 'audit', hash: '#/settings/audit' },
  { id: 'policy', hash: '#/settings/policy' },
  { id: 'compliance', hash: '#/settings/compliance' },
  { id: 'login', hash: '#/login' },
  { id: 'login-error', hash: '#/login?error=denied' },
  { id: 'setup', hash: '#/setup?token=demo' },
]

export type StateCase = {
  id: string
  hash: string
  wideOnly?: boolean
  narrowOnly?: boolean
  skipNarrow?: boolean
  setup?: (page: Page) => Promise<void>
  collapsed?: boolean
}

const openDropdown = (name: string) => async (page: Page) => {
  const trigger = page.getByRole('button', { name: new RegExp(`^${name}`) }).first()
  await trigger.click()
  await page.locator('[data-slot="popover-content"], [data-slot="combobox-content"]').first().waitFor()
}

const openMedia = (nth: number) => async (page: Page) => {
  await page.locator('button.media-open').nth(nth).click()
  await page.getByRole('dialog').waitFor()
}

const testStates: StateCase[] = [
  { id: 'run-test-slider', hash: VISUAL_TEST, setup: choose('Comparison view', 'Slider') },
  { id: 'run-test-difference', hash: VISUAL_TEST, setup: choose('Comparison view', 'Difference') },
  ...['image', 'tall-image', 'video'].map((kind, i) => ({
    id: `run-test-${kind}-dialog`,
    hash: `${RUN_TESTS}&test=${testIds.failed}`,
    setup: openMedia(i),
  })),
  {
    id: 'run-test-steps-open',
    hash: `${RUN_TESTS}&test=${testIds.failed}`,
    setup: async (page) => {
      for (const name of [/^Before Hooks/, /^beforeEach hook/, /^After Hooks/])
        await page.locator('#e2e-steps').getByRole('button', { name }).click()
    },
  },
  {
    id: 'run-test-actual-size',
    hash: `${RUN_TESTS}&test=${testIds.failed}`,
    setup: async (page) => {
      await openMedia(1)(page)
      await page.getByRole('button', { name: 'Actual size' }).click()
      await page.getByRole('region', { name: /at its actual size$/ }).waitFor()
    },
  },
  {
    id: 'run-tests-filter-dropdown',
    hash: RUN_TESTS,
    setup: async (page) => {
      await page.locator('.e2e-filters button').first().click()
      await page.getByRole('listbox').waitFor()
    },
  },
]

const shellStates: StateCase[] = ['#/', `#/run/${RUN}`, `#/r/${REPO}/runs`].flatMap((hash, i) => {
  const tag = ['fleet', 'run', 'repo'][i] ?? 'page'
  return [
    { id: `${tag}-sidebar-collapsed`, hash, wideOnly: true, collapsed: true },
    {
      id: `${tag}-help-drawer`,
      hash,
      skipNarrow: true,
      setup: async (page: Page) => {
        await page.getByRole('button', { name: /^Help, setup guide/ }).click()
        await page.getByRole('dialog', { name: 'Help' }).waitFor()
      },
    },
    {
      id: `${tag}-command-palette`,
      hash,
      setup: async (page: Page) => {
        await page.keyboard.press('Control+k')
        await page.getByRole('combobox').first().waitFor()
      },
    },
    { id: `${tag}-time-range-dropdown`, hash, setup: openDropdown('Time range') },
    {
      id: `${tag}-nav-drawer`,
      hash,
      narrowOnly: true,
      setup: async (page: Page) => {
        await page.getByRole('button', { name: 'Open menu' }).click()
      },
    },
  ]
})

export const states: StateCase[] = [...shellStates, ...testStates]
