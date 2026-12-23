import type { HelpKey } from './pageHelp'

export type GuideEntry = { slug: string; title: string; group: string }

const inGroup = (group: string, titles: Record<string, string>): GuideEntry[] =>
  Object.entries(titles).map(([slug, title]) => ({ slug, title, group }))

/** Every guide with its first heading as its name, by what somebody comes for. */
export const GUIDES: GuideEntry[] = [
  ...inGroup('Getting started', {
    '01-what-is-mitoshi': 'What is Mitoshi',
    '02-quick-start-local': 'Quick start (local)',
    '20-quick-start-team': 'Quick start (team)',
    '33-which-repositories-appear': 'Which repositories appear',
    '04-sampler-action': 'The sampler action',
    '05-local-runs': 'Local runs',
    '13-troubleshooting': 'Troubleshooting',
    '24-faq': 'FAQ',
  }),
  ...inGroup('The pages', {
    '03-the-portal': 'The portal',
    '14-concepts': 'Concepts',
    '09-detectors-and-diagnosis': 'Detectors and diagnosis',
    '27-end-to-end-tests': 'Test results',
    '30-interface-and-accessibility': 'Interface and accessibility',
    '28-tuning': 'What to change',
    '25-ci-cost': 'CI cost',
    '29-delivery': 'Delivery',
    '21-alerting': 'Alerting',
    '23-settings': 'Settings',
  }),
  ...inGroup('Connect', {
    '32-integrations': 'Integrations',
    '22-data-sources': 'Data sources and integrations',
    '26-vtc': 'vtc',
    '31-extensions': 'Extensions',
    '18-ai-assistant': 'AI assistant',
  }),
  ...inGroup('Run a server', {
    '06-team-server': 'Team server',
    '08-configuration': 'Configuration',
    '07-auth-and-access': 'Authentication and access',
    '12-security-and-verification': 'Security and verification',
    '19-enterprise': 'Mitoshi for enterprise',
    '16-releases': 'Releases',
  }),
  ...inGroup('Programs and agents', {
    '10-cli-tui-mcp': 'CLI, TUI and MCP',
    '11-api': 'HTTP API',
    '15-agents': 'Agents and MCP',
    '17-agent-task-guides': 'Task guides for agents',
  }),
]

/** What the guides say about a page: the guide, the place in it, and the words that finish "Read about". */
export type GuidePlace = { guide: string; at?: string; about: string }

const portal = (at: string, about: string): GuidePlace => ({ guide: '03-the-portal', at, about })

const settings = (at: string, about: string): GuidePlace => ({
  guide: '23-settings',
  at: `tabs/${at}`,
  about,
})

const repositories = portal('the-menu/repositories', 'repositories')
const pullRequests = portal('the-menu/pull-requests', 'pull requests')
const runs = portal('the-menu/runs', 'runs')
const logs = portal('the-menu/logs', 'the log search')
const trends = portal('trends', 'trends')
const insights: GuidePlace = {
  guide: '09-detectors-and-diagnosis',
  at: 'reading-an-insight',
  about: 'insights',
}
const failures: GuidePlace = { guide: '09-detectors-and-diagnosis', at: 'diagnosis', about: 'failures' }

const forPage: Record<HelpKey, GuidePlace> = {
  overview: portal('home', 'Home'),
  repos: repositories,
  'repo-overview': repositories,
  runs,
  'repo-runs': runs,
  'repo-workflows': repositories,
  run: portal('a-run', 'a run'),
  prs: pullRequests,
  'repo-prs': pullRequests,
  pr: pullRequests,
  flaky: { guide: '14-concepts', at: 'flaky-tests-and-quarantine', about: 'flaky tests' },
  profile: { guide: '04-sampler-action', at: 'per-test-data', about: 'the times of tests' },
  e2e: { guide: '27-end-to-end-tests', at: 'over-time', about: 'test results' },
  interface: { guide: '30-interface-and-accessibility', at: 'over-time', about: 'the interface' },
  insights,
  'repo-insights': insights,
  failures,
  'repo-failures': failures,
  logs,
  'repo-logs': logs,
  trends,
  'repo-trends': trends,
  queue: portal('queue', 'the queue'),
  local: { guide: '05-local-runs', about: 'local runs' },
  cost: { guide: '25-ci-cost', at: 'the-panels', about: 'the cost of CI' },
  delivery: { guide: '29-delivery', at: 'the-panels', about: 'delivery' },
  tuning: { guide: '28-tuning', about: 'what to change' },
  'tuning-what-if': { guide: '28-tuning', at: 'what-if', about: 'the model' },
  'tuning-runners': { guide: '28-tuning', at: 'runners', about: 'the size of a runner' },
  'tuning-storage': { guide: '28-tuning', at: 'caches', about: 'caches' },
  'tuning-waste': { guide: '28-tuning', at: 'waste', about: 'waste' },
  'alerting-rules': { guide: '21-alerting', at: 'rules', about: 'rules' },
  'alerting-sinks': { guide: '21-alerting', at: 'destinations', about: 'destinations' },
  'alerting-lately': { guide: '21-alerting', at: 'lately', about: 'the last alerts' },
  'settings-general': {
    guide: '33-which-repositories-appear',
    at: 'choose-the-repositories',
    about: 'which repositories appear',
  },
  'settings-display': settings('general-display', 'the display settings'),
  'settings-data': settings('general-server', 'the settings of the server'),
  'settings-detectors': { guide: '09-detectors-and-diagnosis', at: 'catalog', about: 'every detector' },
  'settings-cost': { guide: '25-ci-cost', at: 'the-price-table', about: 'the price table' },
  'settings-tokens': settings('connections-tokens', 'the tokens'),
  'settings-orgs': settings('connections-organizations', 'organizations'),
  'settings-extensions': { guide: '31-extensions', about: 'extensions' },
  'settings-ai': { guide: '18-ai-assistant', at: 'turn-it-on', about: 'the assistant' },
  integrations: { guide: '22-data-sources', about: 'integrations' },
  access: { guide: '07-auth-and-access', at: 'role-bindings', about: 'who may read what' },
  policy: { guide: '07-auth-and-access', at: 'roles-and-policy', about: 'roles and policy' },
  audit: { guide: '19-enterprise', at: 'audit-and-compliance', about: 'the audit log' },
  compliance: { guide: '12-security-and-verification', at: 'verify-a-release', about: 'verifying a release' },
  login: { guide: '07-auth-and-access', at: 'providers', about: 'the ways to sign in' },
  setup: { guide: '20-quick-start-team', at: '1-register-the-github-app', about: 'the GitHub App' },
  notfound: portal('the-menu', 'the menu'),
}

/** Where the guides say more about a page. */
export const guideFor = (page: HelpKey): GuidePlace => forPage[page]

const sources = import.meta.glob('../../../../docs/guide/*.md', { query: '?raw', import: 'default' })

const loaders = new Map<string, () => Promise<unknown>>(
  Object.entries(sources).map(([path, load]) => [/([^/]+)\.md$/.exec(path)?.[1] ?? path, load]),
)

export const bundledSlugs = (): string[] => [...loaders.keys()]

/** Loads one bundled guide page as raw Markdown; each page is its own lazy chunk. */
export const loadGuide = async (slug: string): Promise<string> => {
  const load = loaders.get(slug)
  if (!load) throw new Error(`No guide named ${slug}`)
  const raw = await load()
  if (typeof raw !== 'string') throw new Error(`Guide ${slug} is not text`)
  return raw
}
