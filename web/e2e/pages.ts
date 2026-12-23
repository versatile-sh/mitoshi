import type { Page } from '@playwright/test'
import { comparePages } from './comparePages'
import { demoAnswer } from './demoAnswer'
import { fleetPages } from './fleetPages'
import { performancePages } from './performancePages'
import { interfacePages } from './interfacePages'
import { replayPages } from './replayPages'

export const REPO = 'versatile-sh/vtc'
export const RUN = `${REPO}/50322554217/0`

/** The one run of the sample data that goes on. */
export const RUN_THAT_GOES_ON = 'versatile-sh/mitoshi/50322598281/1'

/** Page or state ids whose last panel may stop short of the bottom of the screen, each with the reason. */
export const bottomGapWaivers: Record<string, string> = {}

export type PageCase = {
  id: string
  place: string
  query?: string
  mock?: (page: Page) => Promise<void>
  prepare?: (page: Page) => Promise<void>
}

const settingsTabs = ['general', 'display', 'data', 'detectors', 'cost', 'tokens', 'orgs', 'extensions']

const runTabs = [
  'summary',
  'jobs',
  'canvas',
  'graph',
  'shards',
  'workflow',
  'failures',
  'insights',
  'tests',
  'artifacts',
]

const RUN_TESTS = `/run/${RUN}?tab=tests`

/** A run of the sample data with the reports of a browser suite and of three unit stacks. */
export const STACKS_RUN = 'versatile-sh/vtc/50322550471/1'

const STACKS_TESTS = `/run/${STACKS_RUN}?tab=tests`
const JAVA_TESTS = '/run/acme/api-gateway/50322550099/1?tab=tests'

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

/** Picks an option of a switch by its label, also where a narrow screen folds it into a picker. */
export const choose = (label: string, option: string) => async (page: Page) => {
  const host = page.locator('.segmented-host').filter({ has: page.locator(`[aria-label="${label}"]`) })
  await host.waitFor()
  if (await host.evaluate((el) => el.classList.contains('is-compact'))) {
    await host.getByRole('button').click()
    await page.getByRole('dialog', { name: label }).getByRole('option', { name: option }).first().click()
  } else await host.locator('.segmented-item', { hasText: option }).click()
}

/** Narrows a list to one option of a filter that is behind its button "Filters". */
export const pickFilter = async (page: Page, filter: string, option: string | RegExp) => {
  await page.getByRole('button', { name: /^Filters( \d+)?$/ }).click()
  await page
    .getByRole('dialog', { name: 'Filters' })
    .getByRole('button', { name: filter, exact: true })
    .click()
  await page.getByRole('option', { name: option }).click()
  await page.keyboard.press('Escape')
}

const edited = (path: string, edit: (body: Record<string, unknown>) => unknown) => (page: Page) =>
  demoAnswer(page, `${path}.json`, edit)

const MACHINES = { place: `${RUN_TESTS}&view=timeline`, query: 'e2e=machines' }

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

const withoutErrorText = (path: string) => (page: Page) =>
  demoAnswer<SampleErrors>(page, `${path}.json`, (body) => {
    for (const e of [body.error, ...(body.errors ?? [])]) delete e?.message
    return { ...body, can_read_text: false }
  })

const patched = (path: string, over: Record<string, unknown>) =>
  edited(path, (body) => ({ ...body, ...over }))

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

const listOf = (v: unknown) => (Array.isArray(v) ? (v as Record<string, unknown>[]) : [])

const noReportYet = patched('run/e2e-live', { runs: [], coverage: [], machines: [] })

const noSpecYet = async (page: Page) => {
  await noReportYet(page)
  const tests = { tests: 0, passed: 0, failed: 0, flaky: 0, skipped: 0, not_run: 0 }
  await edited('run/tests-live', (body) => ({
    ...body,
    jobs: listOf(body['jobs'])
      .filter((j) => j['suite'])
      .map((j) =>
        Object.assign(j, {
          done: 0,
          failed: 0,
          finished: [],
          silent_s: 0,
          suite: Object.assign(j['suite'] as object, {
            ended: false,
            specs: 0,
            specs_only: 0,
            tests,
            trouble: [],
          }),
        }),
      ),
  }))(page)
}

/** Fills the going run with `jobs` machines that each ended `specs` files, one in ten of them failed, and names more shards than ever start. */
export const crowdOf = (jobs: number, specs: number, shards: number) => async (page: Page) => {
  await noReportYet(page)
  const first = Date.parse('2026-12-18T15:08:00Z')
  const at = (i: number) => new Date(first + i * 200).toISOString()
  const name = (job: number, i: number) => `tests/area-${job}/case-${i}.spec.ts`
  const ended = (job: number) =>
    Array.from({ length: specs }, (_, i) => ({
      seq: i + 1,
      pkg: name(job, i),
      outcome: i % 10 === 0 ? 'fail' : 'pass',
      duration_s: 3 + (i % 40),
      at: at(i),
    }))
  const trouble = (job: number) =>
    Array.from({ length: Math.min(100, Math.ceil(specs / 10)) }, (_, i) => ({
      spec: name(job, specs - 10 - i * 10),
      project: 'chromium',
      title: ['A crowd', `keeps its place ${i}`],
      outcome: 'failed',
      retries: 2,
      at: at(specs - 10 - i * 10),
    }))
  const tests = { tests: specs * 4, passed: specs * 3, failed: specs / 10, flaky: 0, skipped: 0, not_run: 0 }
  await patched('run/tests-live', {
    jobs: Array.from({ length: jobs }, (_, i) => ({
      job_id: 155260000011 + i,
      seq: specs,
      runner: 'playwright',
      done: specs,
      total: specs + 40,
      failed: specs / 10,
      running: [{ name: `tests/area-${i}/now.spec.ts`, elapsed_s: 12 }],
      finished: ended(i),
      suite: { shard: i + 1, shards, specs, tests, trouble: trouble(i) },
    })),
  })(page)
}

const endedWith = (report: Record<string, unknown>) => async (page: Page) => {
  const ended = { status: 'completed', conclusion: 'failure', completed_at: '2026-12-18T15:14:00Z' }
  await patched('run/e2e-live', { ...report, machines: undefined })(page)
  await edited('run-live', (body) => ({
    ...body,
    run: Object.assign(body['run'] as object, ended),
    jobs: listOf(body['jobs']).map((j) => Object.assign(j, ended)),
  }))(page)
}

const pickReport = async (page: Page) => {
  await page.locator('#e2e-none .chip-btn').click()
  await page.getByRole('option').first().click()
}

const openIssueMenu = async (page: Page) => {
  await page.getByRole('button', { name: 'More about this test' }).click()
  await page.getByRole('menuitem', { name: 'New issue on GitHub' }).waitFor()
}

const issueMenus: PageCase[] = [
  { id: 'run-test-issue', place: `${RUN_TESTS}&test=${testIds.failed}`, prepare: openIssueMenu },
  {
    id: 'run-test-closed-issue',
    place: `${RUN_TESTS}&test=${testIds.failed}`,
    mock: patched('run/e2e', { can_read_detail: false, jira: null }),
    prepare: openIssueMenu,
  },
]

const runTests: PageCase[] = [
  ...['compare', 'specs', 'tests', 'timeline'].map((view) => ({
    id: `run-tests-${view}`,
    place: `${RUN_TESTS}&view=${view}`,
  })),
  {
    id: 'run-tests-filtered',
    place: `${RUN_TESTS}&view=tests&outcome=failed&outcome=flaky&project=chromium`,
  },
  { id: 'run-tests-no-match', place: `${RUN_TESTS}&view=tests&q=zzzz` },
  { id: 'run-tests-timeline-filtered', place: `${RUN_TESTS}&view=timeline&project=firefox` },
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
      place: `${RUN_TESTS}&view=${view}`,
      query: `e2e=${tool}`,
    })),
  ),
  {
    id: 'run-tests-unit',
    place: RUN_TESTS,
    mock: patched('run/tests', { jobs: [unitJob] }),
    prepare: choose('Source of the tests', 'By job'),
  },
  ...['causes', 'compare', 'specs', 'tests', 'timeline'].map((view) => ({
    id: `run-tests-stacks-${view}`,
    place: `${STACKS_TESTS}&view=${view}`,
  })),
  ...['causes', 'compare', 'specs', 'tests'].map((view) => ({
    id: `run-tests-go-${view}`,
    place: `${STACKS_TESTS}&tool=go&view=${view}`,
  })),
  ...['causes', 'tests', 'timeline'].map((view) => ({
    id: `run-tests-java-${view}`,
    place: `${JAVA_TESTS}&view=${view}`,
  })),
  { id: 'run-tests-live', place: RUN_TESTS, query: 'demo=live' },
  { id: 'run-tests-live-all', place: `${RUN_TESTS}&view=specs`, query: 'demo=live' },
  { id: 'run-tests-live-start', place: RUN_TESTS, query: 'demo=live', mock: noSpecYet },
  {
    id: 'run-tests-live-no-report',
    place: `${RUN_TESTS}&tool=report`,
    query: 'demo=live',
    mock: noReportYet,
  },
  { id: 'run-tests-live-reported', place: `${RUN_TESTS}&tool=playwright`, query: 'demo=live' },
  {
    id: 'run-tests-live-ended',
    place: RUN_TESTS,
    query: 'demo=live',
    mock: endedWith({ runs: [], coverage: [] }),
  },
  { id: 'run-tests-live-over', place: `${RUN_TESTS}&tool=live`, query: 'demo=live', mock: endedWith({}) },
  { id: 'run-tests-live-on-demand', place: RUN_TESTS, query: 'demo=live&sync=on-demand' },
  {
    id: 'run-tests-live-crowd',
    place: `${RUN_TESTS}&view=specs`,
    query: 'demo=live',
    mock: crowdOf(4, 200, 12),
  },
  {
    id: 'run-job-live-suite',
    place: `/run/${RUN}?tab=jobs&job=155260000011&pane=tests`,
    query: 'demo=live',
  },
  {
    id: 'run-tests-none',
    place: `${RUN_TESTS}&tool=report`,
    mock: patched('run/e2e', { runs: [], coverage: [] }),
  },
  { id: 'run-tests-unread', place: RUN_TESTS, mock: patched('run/e2e', { runs: [] }) },
  { id: 'run-tests-names', place: RUN_TESTS, query: 'e2e=names' },
  { id: 'run-tests-names-picked', place: RUN_TESTS, query: 'e2e=names', prepare: pickReport },
  ...Object.entries(testIds).map(([name, id]) => ({
    id: `run-test-${name}`,
    place: `${RUN_TESTS}&test=${id}`,
  })),
  ...Object.entries(cypressIds).map(([name, id]) => ({
    id: `run-test-cypress${name}`,
    place: `${RUN_TESTS}&test=${id}`,
    query: 'e2e=cypress',
  })),
  { id: 'run-test-junit', place: `${RUN_TESTS}&test=${testIds.failed}`, query: 'e2e=junit' },
  ...['specs', 'tests', 'timeline'].map((view) => ({
    id: `run-tests-rerun-${view}`,
    place: `${RUN_TESTS}&view=${view}`,
    query: 'e2e=rerun',
  })),
  { id: 'run-test-rerun', place: `${RUN_TESTS}&test=${keptId}`, query: 'e2e=rerun' },
  {
    id: 'run-test-closed',
    place: `${RUN_TESTS}&test=${testIds.failed}`,
    mock: patched('run/e2e', { can_read_detail: false }),
  },
  { id: 'run-test-gone', place: `${RUN_TESTS}&test=${'f'.repeat(32)}` },
  {
    id: 'run-test-machines',
    place: `${RUN_TESTS}&test=${testIds.flaky}`,
    mock: patched(`run/e2e/test/${testIds.flaky}`, { attempts: onMachines }),
  },
  {
    id: 'run-test-one-image',
    place: `${RUN_TESTS}&test=${testIds.visual}`,
    mock: patched(`run/e2e/test/${testIds.visual}`, { attempts: [actualOnly] }),
  },
]

/** A page that the filter of every page narrows to one repository. */
const ofRepo = (place: string) => ({ place, query: `var-repo=${REPO}` })

const ERROR = ofRepo(`/tests?tab=errors&open=${REPO}/bb8253d5d158fe64`)

const openBadge = async (page: Page) => {
  await page.getByRole('button', { name: 'More about these results' }).click()
  await page.getByRole('menuitem', { name: 'Badge for a README' }).click()
  await page.getByRole('dialog').locator('.e2e-badge').waitFor()
}

const e2ePages: PageCase[] = [
  { id: 'fleet-e2e-narrowed', place: '/tests?framework=go&branch=feat/vtc-shards&actor=dev' },
  { id: 'fleet-e2e-suites', place: '/tests?tab=suites' },
  { id: 'fleet-e2e-runs', place: '/tests?tab=runs' },
  { id: 'fleet-e2e-often-flaky', place: '/tests?tab=flaky&severity=often' },
  { id: 'fleet-e2e-nothing-left', place: '/tests?tab=slowest&framework=cypress&q=no+such+test' },
  { id: 'fleet-e2e-specs', place: '/tests?tab=specs' },
  { id: 'fleet-e2e-errors', place: '/tests?tab=errors' },
  { id: 'fleet-e2e-errors-no-text', place: '/tests?tab=errors', mock: withoutErrorText('e2e/errors') },
  { id: 'fleet-e2e-errors-none', place: '/tests?tab=errors', mock: patched('e2e/errors', noErrors) },
  { id: 'repo-e2e-error', ...ERROR },
  { id: 'repo-e2e-error-no-text', ...ERROR, mock: withoutErrorText('e2e/errors/bb8253d5d158fe64') },
  {
    id: 'repo-e2e-error-gone',
    ...ERROR,
    mock: patched('e2e/errors/bb8253d5d158fe64', { error: null, tests: [], total: 0 }),
  },
  { id: 'fleet-e2e-none', place: '/tests', mock: patched('e2e', noRuns) },
  { id: 'repo-e2e', ...ofRepo('/tests') },
  { id: 'repo-e2e-badge', ...ofRepo('/tests?tab=runs'), prepare: openBadge },
  {
    id: 'repo-e2e-no-badge',
    ...ofRepo('/tests?tab=runs'),
    mock: patched('config', { badges: [] }),
    prepare: openBadge,
  },
  ...['specs', 'tests', 'errors', 'flaky', 'slowest'].map((tab) => ({
    id: `repo-e2e-${tab}`,
    ...ofRepo(`/tests?tab=${tab}`),
  })),
  { id: 'repo-e2e-one-spec', ...ofRepo('/tests?tab=tests&spec=tests/checkout.spec.ts') },
  { id: 'e2e-test-history', place: `/tests/results/${REPO}/test/${testIds.failed}` },
]

const repoTabs = ['overview', 'runs', 'workflows', 'prs', 'insights', 'failures', 'logs', 'trends']

const DASHBOARD = '/?tab=dashboard'

const editDashboard = async (page: Page) => {
  await page.getByRole('button', { name: 'Edit', exact: true }).click()
  await page.getByRole('button', { name: 'Add a panel' }).waitFor()
}

const openDashboards = async (page: Page) => {
  await page.getByRole('tab', { name: 'Dashboard', exact: true }).click()
  await page.getByRole('menuitem', { name: 'New dashboard' }).waitFor()
}

const nameDashboard = async (page: Page) => {
  await openDashboards(page)
  await page.getByRole('menuitem', { name: 'New dashboard' }).click()
  await page.getByRole('textbox', { name: 'Name' }).fill('Costs and waiting of the platform team')
}

const startDashboard = async (page: Page) => {
  await nameDashboard(page)
  await page.getByRole('button', { name: 'Create' }).click()
  await page.getByRole('button', { name: 'Start with the default' }).waitFor()
}

const openGallery = async (page: Page) => {
  await editDashboard(page)
  await page.getByRole('button', { name: 'Add a panel' }).click()
  await page.getByRole('dialog', { name: 'Add a panel' }).waitFor()
}

export const pages: PageCase[] = [
  { id: 'fleet-home', place: '/' },
  { id: 'fleet-dashboard', place: DASHBOARD },
  { id: 'fleet-dashboard-edit', place: DASHBOARD, prepare: editDashboard },
  { id: 'fleet-dashboard-gallery', place: DASHBOARD, prepare: openGallery },
  { id: 'fleet-dashboard-names', place: DASHBOARD, prepare: openDashboards },
  { id: 'fleet-dashboard-name', place: DASHBOARD, prepare: nameDashboard },
  { id: 'fleet-dashboard-new', place: DASHBOARD, prepare: startDashboard },
  { id: 'fleet-dashboard-gone', place: `${DASHBOARD}&board=gone` },
  { id: 'fleet-dashboard-shared', place: `${DASHBOARD}&board=shared.team-status`, prepare: editDashboard },
  {
    id: 'fleet-dashboard-linked',
    place: `${DASHBOARD}&layout=r2*500*cost*500*failure-rate&title=Costs+of+the+platform+team`,
  },
  { id: 'repositories', place: '/repos' },
  ...['runs', 'prs', 'flaky', 'profile', 'e2e', 'queue', 'cost'].map((name) => ({
    id: `fleet-${name}`,
    place: `/${name}`,
  })),
  ...['failures', 'insights', 'logs'].map((tab) => ({ id: `pick-${tab}`, place: `/${tab}` })),
  ...fleetPages,
  ...performancePages,
  ...['flaky', 'profile'].map((name) => ({ id: `repo-${name}`, place: `/${name}/${REPO}` })),
  ...repoTabs.map((t) => ({
    id: `repo-${t}`,
    place: t === 'overview' ? `/r/${REPO}` : `/r/${REPO}/${t}`,
  })),
  { id: 'run', place: `/run/${RUN}` },
  ...runTabs.map((t) => ({ id: `run-${t}`, place: `/run/${RUN}?tab=${t}` })),
  ...runTests,
  ...issueMenus,
  ...e2ePages,
  ...comparePages(RUN_TESTS, `/pr/${REPO}/712?tab=tests`),
  ...interfacePages(RUN_TESTS, `/pr/${REPO}/712?tab=tests`, REPO),
  ...replayPages(RUN_TESTS),
  { id: 'run-goes-on', place: `/run/${RUN_THAT_GOES_ON}` },
  ...['canvas', 'graph', 'jobs', 'failures', 'tests'].map((tab) => ({
    id: `run-goes-on-${tab}`,
    place: `/run/${RUN_THAT_GOES_ON}?tab=${tab}`,
  })),
  { id: 'run-goes-on-job', place: `/run/${RUN_THAT_GOES_ON}?tab=jobs&job=5032259828104` },
  { id: 'run-small', place: `/run/${RUN}`, query: 'demo=small' },
  { id: 'run-small-failures', place: `/run/${RUN}?tab=failures`, query: 'demo=small' },
  ...['701', '704', '709', '712'].map((n) => ({ id: `pr-${n}`, place: `/pr/${REPO}/${n}` })),
  ...['701', '712'].map((n) => ({ id: `pr-${n}-pipeline`, place: `/pr/${REPO}/${n}?tab=pipeline` })),
  {
    id: 'pr-701-folded-runs',
    place: `/pr/${REPO}/701?tab=pipeline`,
    prepare: async (page) => {
      const commit = page.getByRole('button', { name: 'Runs of e8b4a1c' })
      if ((await commit.getAttribute('aria-expanded')) === 'false') await commit.click()
      await page.getByRole('button', { name: 'Show 2 other runs' }).click()
    },
  },
  { id: 'pr-709-files', place: `/pr/${REPO}/709?tab=files` },
  { id: 'pr-701-tests-none', place: `/pr/${REPO}/701?tab=tests` },
  {
    id: 'pr-704-notes',
    place: `/pr/${REPO}/704`,
    prepare: async (page) => {
      for (const summary of await page.locator('.pr-md-details > summary').all()) await summary.click()
    },
  },
  { id: 'run-canvas-job', place: `/run/${RUN}?tab=canvas&job=155249746937` },
  { id: 'run-canvas-ended', place: '/run/versatile-sh/web-shop/50322593997/1?tab=canvas' },
  { id: 'run-graph-job', place: `/run/${RUN}?tab=graph&job=155249746937` },
  { id: 'alerting-rules', place: '/alerting/rules' },
  { id: 'alerting-sinks', place: '/alerting/sinks' },
  { id: 'alerting-lately', place: '/alerting/lately' },
  { id: 'trends', place: `/trends/${REPO}` },
  { id: 'logs', place: `/logs/${REPO}` },
  { id: 'failures', place: `/failures/${REPO}` },
  { id: 'failures-fleet', place: '/failures' },
  { id: 'insights', place: `/insights/${REPO}` },
  { id: 'local-runs', place: '/local' },
  ...settingsTabs.map((t) => ({
    id: `settings-${t}`,
    place: `/settings/${t}`,
  })),
  { id: 'integrations', place: '/settings/integrations' },
  { id: 'access', place: '/settings/access' },
  { id: 'audit', place: '/settings/audit' },
  { id: 'policy', place: '/settings/policy' },
  { id: 'compliance', place: '/settings/compliance' },
  { id: 'login', place: '/login' },
  { id: 'login-error', place: '/login?error=denied' },
  {
    id: 'login-reason',
    place: '/login?error=login_failed&reason=auth_time_missing&provider=okta&request=8f2c1b7a9d3e4f60',
  },
  { id: 'setup', place: '/setup?token=demo' },
]

export type StateCase = {
  id: string
  place: string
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
  await page.locator('.dialog-full').waitFor()
}

const testStates: StateCase[] = [
  { id: 'run-test-slider', place: VISUAL_TEST, setup: choose('Comparison view', 'Slider') },
  { id: 'run-test-difference', place: VISUAL_TEST, setup: choose('Comparison view', 'Difference') },
  ...['image', 'tall-image', 'video'].map((kind, i) => ({
    id: `run-test-${kind}-dialog`,
    place: `${RUN_TESTS}&test=${testIds.failed}`,
    setup: openMedia(i),
  })),
  {
    id: 'run-test-steps-open',
    place: `${RUN_TESTS}&test=${testIds.failed}`,
    setup: async (page) => {
      for (const name of [/^Before Hooks/, /^beforeEach hook/, /^After Hooks/])
        await page.locator('#e2e-steps').getByRole('button', { name }).click()
    },
  },
  {
    id: 'run-test-actual-size',
    place: `${RUN_TESTS}&test=${testIds.failed}`,
    setup: async (page) => {
      await openMedia(1)(page)
      await page.getByRole('button', { name: 'Actual size' }).click()
      await page.getByRole('region', { name: /at its actual size$/ }).waitFor()
    },
  },
  {
    id: 'run-tests-filter-dropdown',
    place: RUN_TESTS,
    setup: async (page) => {
      await page
        .locator('.e2e-filters')
        .getByRole('button', { name: /^Filters/ })
        .click()
      await page.getByRole('dialog', { name: 'Filters' }).waitFor()
    },
  },
]

const shellStates: StateCase[] = ['/', `/run/${RUN}`, `/r/${REPO}/runs`].flatMap((place, i) => {
  const tag = ['fleet', 'run', 'repo'][i] ?? 'page'
  return [
    { id: `${tag}-sidebar-collapsed`, place, wideOnly: true, collapsed: true },
    {
      id: `${tag}-help-drawer`,
      place,
      skipNarrow: true,
      setup: async (page: Page) => {
        await page.getByRole('button', { name: /^Help, setup guide/ }).click()
        await page.getByRole('dialog', { name: 'Help' }).waitFor()
      },
    },
    {
      id: `${tag}-command-palette`,
      place,
      setup: async (page: Page) => {
        await page.keyboard.press('Control+k')
        await page.getByRole('combobox').first().waitFor()
      },
    },
    ...(tag === 'run'
      ? []
      : [{ id: `${tag}-time-range-dropdown`, place, setup: openDropdown('Time range') }]),
    {
      id: `${tag}-nav-drawer`,
      place,
      narrowOnly: true,
      setup: async (page: Page) => {
        await page.getByRole('button', { name: 'Open menu' }).click()
      },
    },
  ]
})

export const states: StateCase[] = [...shellStates, ...testStates]
