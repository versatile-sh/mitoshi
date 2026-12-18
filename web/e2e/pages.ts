import type { Page } from '@playwright/test'

export const REPO = 'versatile-sh/vtc'
export const RUN = `${REPO}/50322554217/0`

export type PageCase = {
  id: string
  hash: string
  query?: string
  canvas?: boolean
  prepare?: (page: Page) => Promise<void>
}

const clickTab = (name: string) => async (page: Page) => {
  await page.getByRole('tab', { name, exact: true }).click()
}

const settingsTabs = ['General', 'Detectors', 'Display', 'Data', 'Tokens & connection']

const runTabs = ['summary', 'pipeline', 'jobs', 'insights', 'failures', 'shards']

const repoTabs = ['overview', 'pipelines', 'prs', 'insights', 'failures', 'logs', 'trends']

export const pages: PageCase[] = [
  { id: 'fleet-home', hash: '#/' },
  { id: 'repositories', hash: '#/repos' },
  ...repoTabs.map((t) => ({
    id: `repo-${t}`,
    hash: t === 'overview' ? `#/r/${REPO}` : `#/r/${REPO}/${t}`,
  })),
  ...runTabs.map((t) => ({
    id: `run-${t}`,
    hash: t === 'summary' ? `#/run/${RUN}` : `#/run/${RUN}?tab=${t}`,
  })),
  ...['summary', 'pipeline', 'jobs'].map((t) => ({
    id: `run-${t}-canvas`,
    hash: t === 'summary' ? `#/run/${RUN}` : `#/run/${RUN}?tab=${t}`,
    canvas: true,
  })),
  { id: 'run-small', hash: `#/run/${RUN}`, query: 'run=small' },
  { id: 'run-small-canvas', hash: `#/run/${RUN}`, query: 'run=small', canvas: true },
  ...['704', '709', '712'].map((n) => ({ id: `pr-${n}`, hash: `#/pr/${REPO}/${n}` })),
  { id: 'alerting-rules', hash: '#/alerting/rules' },
  { id: 'alerting-sinks', hash: '#/alerting/sinks' },
  { id: 'alerting-thresholds', hash: '#/alerting/thresholds' },
  { id: 'trends', hash: `#/trends/${REPO}` },
  { id: 'logs', hash: `#/logs/${REPO}` },
  { id: 'failures', hash: `#/failures/${REPO}` },
  { id: 'insights', hash: `#/insights/${REPO}` },
  { id: 'local-runs', hash: '#/local' },
  ...settingsTabs.map((t) => ({
    id: `settings-${t.split(' ')[0]?.toLowerCase()}`,
    hash: '#/settings',
    prepare: clickTab(t),
  })),
  { id: 'integrations', hash: '#/integrations' },
  { id: 'access', hash: '#/admin/access' },
  { id: 'audit', hash: '#/admin/audit' },
  { id: 'policy', hash: '#/admin/policy' },
  { id: 'compliance', hash: '#/admin/compliance' },
  { id: 'login', hash: '#/login' },
  { id: 'login-error', hash: '#/login?error=denied' },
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
  const trigger = page.getByRole('button', { name, exact: true }).first()
  await trigger.click()
}

export const states: StateCase[] = ['#/', `#/run/${RUN}`, `#/r/${REPO}/pipelines`].flatMap((hash, i) => {
  const tag = ['fleet', 'run', 'repo'][i] ?? 'page'
  return [
    { id: `${tag}-sidebar-collapsed`, hash, wideOnly: true, collapsed: true },
    {
      id: `${tag}-help-drawer`,
      hash,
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
      id: `${tag}-repo-browser`,
      hash,
      skipNarrow: true,
      setup: async (page: Page) => {
        await page
          .getByRole('button', { name: /^Browse repositories/ })
          .first()
          .click()
        await page.getByRole('combobox', { name: 'Browse repositories' }).waitFor()
      },
    },
    {
      id: `${tag}-category-editor`,
      hash,
      skipNarrow: true,
      setup: async (page: Page) => {
        await page.getByRole('button', { name: 'New category' }).first().click()
        await page.getByRole('dialog', { name: 'New category' }).waitFor()
      },
    },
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
