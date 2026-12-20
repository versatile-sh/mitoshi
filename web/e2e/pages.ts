import type { Page } from '@playwright/test'

export const REPO = 'versatile-sh/vtc'
export const RUN = `${REPO}/50322554217/0`

/** Page or state ids whose last panel may stop short of the bottom of the screen, each with the reason. */
export const bottomGapWaivers: Record<string, string> = {}

export type PageCase = {
  id: string
  hash: string
  query?: string
  prepare?: (page: Page) => Promise<void>
}

const clickTab = (name: string) => async (page: Page) => {
  await page.getByRole('tab', { name, exact: true }).click()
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

const settingsTabs = ['General', 'Detectors', 'Display', 'Data', 'Tokens & connection']

const runTabs = ['summary', 'graph', 'jobs', 'insights', 'failures', 'shards', 'artifacts']

const repoTabs = ['overview', 'runs', 'workflows', 'prs', 'insights', 'failures', 'logs', 'trends']

export const pages: PageCase[] = [
  { id: 'fleet-home', hash: '#/' },
  { id: 'repositories', hash: '#/repos' },
  ...['runs', 'prs', 'flaky', 'profile', 'queue', 'cost'].map((name) => ({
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
  { id: 'run-small', hash: `#/run/${RUN}`, query: 'run=small' },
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
    id: `settings-${t.split(' ')[0]?.toLowerCase()}`,
    hash: '#/settings',
    prepare: clickTab(t),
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
}

export const states: StateCase[] = ['#/', `#/run/${RUN}`, `#/r/${REPO}/runs`].flatMap((hash, i) => {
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
