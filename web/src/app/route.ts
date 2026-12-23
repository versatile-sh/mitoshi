import { createContext, useContext, useSyncExternalStore } from 'react'
import { own } from '../lib/own'
import { performanceHref, performanceRoute, type PerformanceRoute } from './performance'
import { LAST_REPO_KEY, readStored, writeStored } from './persist'
import { replayFocus, replayQuery, type ReplayFocus } from './replayFocus'
import { readSurface, writeSurface, type SurfaceFocus } from './surfaceFocus'

export type LogFocus = { job?: number; step?: number; line?: number }

export const runTabs = [
  'summary',
  'canvas',
  'graph',
  'jobs',
  'insights',
  'failures',
  'tests',
  'shards',
  'compare',
  'workflow',
  'artifacts',
] as const
export type RunTab = (typeof runTabs)[number]

export const jobPanes = ['steps', 'logs', 'findings', 'tests'] as const
export type JobPane = (typeof jobPanes)[number]

export const testViews = ['causes', 'compare', 'specs', 'tests', 'timeline'] as const
/** What the Tests tab of a run shows; without one it opens on the failure causes when something failed, else on the specs. */
export type TestView = (typeof testViews)[number]

/** The filters of the Tests tab, each kept in the hash query; an empty filter is not written. */
export type TestFilter = {
  outcome?: string[]
  project?: string[]
  spec?: string[]
  tag?: string[]
  q?: string
}

/** What the Tests tab of a run is showing: its view, its filters and the open test with the attempt on screen, or the replay of that attempt. */
export type TestsFocus = TestFilter &
  SurfaceFocus & { tool?: string; view?: TestView; test?: string; retry?: number; replay?: ReplayFocus }

/** Timeline selection and shard groups in the hash query: `open` and `shut` are the groups forced open or closed. */
export type RunFocus = LogFocus & {
  tab?: RunTab
  vs?: number
  pane?: JobPane
  open?: string[]
  shut?: string[]
  tests?: TestsFocus
}

export const prTabs = ['pipeline', 'timeline', 'tests', 'files'] as const
/** The sections of a pull request page after its overview, kept in the hash query; `timeline` is the pipeline on a time axis. */
export type PrTab = (typeof prTabs)[number]

/** What a pull request page is showing: its section and, in its pipeline, the run with the open job and the place in the log of it. */
export type PrFocus = LogFocus & { tab?: PrTab; run?: number; pane?: JobPane }

export const prFilters = ['closed', 'all'] as const
/** The pull request list filter kept in the hash of the prs tab; the open list is the default and is not written. */
export type PrFilter = (typeof prFilters)[number]

export const runStatuses = ['running', 'failed', 'success'] as const
/** The status a runs list is filtered to; the unfiltered list is the default and is not written. */
export type RunStatus = (typeof runStatuses)[number]

/** The filter of a runs list kept in the hash query: `status` and the search text `q`. */
export type RunsView = { status?: RunStatus; q?: string }

export const settingsSections = ['integrations', 'access', 'audit', 'policy', 'compliance'] as const
/** The sections of Settings that are whole pages of their own, each mounted under a tab. */
export type SettingsSection = (typeof settingsSections)[number]

export const settingsTabs = [
  'general',
  'detectors',
  'display',
  'data',
  'tokens',
  'cost',
  'orgs',
  'extensions',
  'ai',
  ...settingsSections,
] as const
export type SettingsTab = (typeof settingsTabs)[number]

export const integrationKeys = ['mcp', 'clients', 'tools', 'github', 'sources', 'sinks'] as const
/** The integration whose detail sheet is open, kept in the hash query of the integrations page as `open`. */
export type IntegrationKey = (typeof integrationKeys)[number]

export const repoTabs = [
  'overview',
  'runs',
  'workflows',
  'prs',
  'insights',
  'failures',
  'logs',
  'trends',
] as const
export type RepoTab = (typeof repoTabs)[number]

export const workflowViews = ['runs', 'file'] as const
/** What the Workflows tab shows for the selected workflow: its runs or its file; the runs are the default and are not written. */
export type WorkflowView = (typeof workflowViews)[number]

/** The workflow selected in the Workflows tab, by its file path, and what is shown for it. */
export type WorkflowPick = { workflow?: string; view?: WorkflowView }

export const alertingTabs = ['rules', 'sinks', 'lately'] as const
export type AlertingTab = (typeof alertingTabs)[number]

export const pickTabs = ['insights', 'logs'] as const
/** A page of every repository whose name is also a tab of one; its address never opens a repository on its own. */
export type PickTab = (typeof pickTabs)[number]

export const e2eTabs = ['overview', 'suites', 'runs', 'specs', 'tests', 'flaky', 'slowest', 'errors'] as const
/** What the results of the test suites show; the overview is the default and is not written. */
export type E2ETab = (typeof e2eTabs)[number]

export const homeTabs = ['trends', 'health', 'breakdown', 'dashboard', 'extensions'] as const
/** The tabs of the home after its overview, which is the default and is not written. */
export type HomeTab = (typeof homeTabs)[number]

export const resultFilters = ['framework', 'branch', 'project', 'tag', 'os', 'actor'] as const
/** What the results are narrowed to, each in the hash query under the name the API has for it; an empty filter is not written. */
export type ResultFilter = { [K in (typeof resultFilters)[number]]?: string }

export const flakyBands = ['often', 'sometimes', 'rarely'] as const
/** How often a flaky test was flaky, as the server cuts it. */
export type FlakyBand = (typeof flakyBands)[number]

/** Everything the lists of the results are narrowed by: the filters of every list, then a file, a text and a band for the lists of tests, and one error. */
export type ResultFocus = ResultFilter & { spec?: string; q?: string; severity?: FlakyBand; error?: string }

export type Route =
  | { name: 'overview'; tab?: HomeTab }
  | { name: 'repos'; query?: string }
  | ({ name: 'repo'; repo: string; tab: RepoTab; state?: PrFilter } & WorkflowPick & RunsView)
  | ({ name: 'run'; repo: string; id: number; attempt: number } & RunFocus)
  | ({ name: 'pr'; repo: string; number: number } & PrFocus)
  | { name: 'local' }
  | { name: 'alerting'; tab?: AlertingTab }
  | { name: 'settings'; tab?: SettingsTab; query?: string }
  | { name: 'login'; error?: string; reason?: string; provider?: string; request?: string }
  | { name: 'setup'; token?: string; error?: string }
  | { name: 'notfound'; path: string }
  | ({ name: 'runs'; repo?: string } & RunsView)
  | { name: 'prs'; repo?: string; query?: string }
  | { name: 'flaky'; repo?: string }
  | { name: 'profile'; repo?: string }
  | ({ name: 'e2e'; repo?: string; tab?: E2ETab; test?: string } & ResultFocus)
  | { name: 'interface'; repo?: string }
  | PerformanceRoute
  | { name: 'failures'; query?: string }
  | { name: 'pick'; tab: PickTab; query?: string }
  | { name: 'rules' }
  | { name: 'sinks' }

const splitHash = (hash: string): { path: string; query: URLSearchParams } => {
  const raw = hash.replace(/^#\/?/, '')
  const at = raw.indexOf('?')
  return {
    path: at === -1 ? raw : raw.slice(0, at),
    query: new URLSearchParams(at === -1 ? '' : raw.slice(at + 1)),
  }
}

const safeDecode = (part: string): string => {
  try {
    return decodeURIComponent(part)
  } catch {
    return part
  }
}

const positive = (v: string | null): number | null => {
  if (v === null) return null
  if (!/^\d+$/.test(v)) return null
  const n = Number(v)
  return Number.isSafeInteger(n) && n > 0 ? n : null
}

const pages: Record<string, Route> = {
  local: { name: 'local' },
}

const isRepoTab = (v: string | undefined): v is RepoTab => repoTabs.some((t) => t === v)

const isAlertingTab = (v: string | undefined): v is AlertingTab => alertingTabs.some((t) => t === v)

const isSettingsTab = (v: string | undefined): v is SettingsTab => settingsTabs.some((t) => t === v)

/** True for a Settings tab that is a whole page of its own. */
export const isSettingsSection = (v: string | undefined): v is SettingsSection =>
  settingsSections.some((t) => t === v)

const filtersOf = (query: URLSearchParams): { query?: string } => {
  const rest = query.toString()
  return rest ? { query: rest } : {}
}

const settingsRoute = (tab: SettingsTab | undefined, query: URLSearchParams): Route => {
  const rest = query.toString()
  return { name: 'settings', ...(tab ? { tab } : {}), ...(rest ? { query: rest } : {}) }
}

const oneOf = <T extends string>(list: readonly T[], v: string | null): T | null =>
  list.find((x) => x === v) ?? null

const scoped = (
  repo: string,
  tab: RepoTab,
  state: PrFilter | null = null,
  pick: WorkflowPick = {},
  view: RunsView = {},
): Route =>
  repo
    ? { name: 'repo', repo, tab, ...(state === null ? {} : { state }), ...pick, ...view }
    : { name: 'repos' }

const runsView = (query: URLSearchParams): RunsView => {
  const status = oneOf(runStatuses, query.get('status'))
  const q = query.get('q')
  return { ...(status === null ? {} : { status }), ...(q ? { q } : {}) }
}

const workflowPick = (query: URLSearchParams): WorkflowPick => {
  const workflow = query.get('wf')
  const view = oneOf(workflowViews, query.get('view'))
  return {
    ...(workflow ? { workflow } : {}),
    ...(workflow && view && view !== 'runs' ? { view } : {}),
  }
}

const names = (values: string[]): string[] => values.filter(Boolean)

type JobFocus = LogFocus & { pane?: JobPane }

const jobFocus = (query: URLSearchParams): JobFocus => {
  const job = positive(query.get('job'))
  const step = positive(query.get('step'))
  const line = positive(query.get('line'))
  const pane = oneOf(jobPanes, query.get('pane'))
  return {
    ...(job === null ? {} : { job }),
    ...(step === null ? {} : { step }),
    ...(line === null ? {} : { line }),
    ...(pane === null ? {} : { pane }),
  }
}

const jobQuery = (f: JobFocus, q: URLSearchParams): void => {
  if (f.job) q.set('job', String(f.job))
  if (f.step) q.set('step', String(f.step))
  if (f.line) q.set('line', String(f.line))
  if (f.pane) q.set('pane', f.pane)
}

const showsRun = (tab: PrTab): boolean => tab === 'pipeline' || tab === 'timeline'

const prFocus = (query: URLSearchParams): PrFocus => {
  const tab = oneOf(prTabs, query.get('tab'))
  if (tab === null) return {}
  const run = showsRun(tab) ? positive(query.get('run')) : null
  if (run === null) return { tab }
  const focus = jobFocus(query)
  return { tab, run, ...(focus.job ? focus : {}) }
}

const attemptIndex = (v: string | null): number | null => {
  if (v === null || !/^\d{1,3}$/.test(v)) return null
  return Number(v)
}

const testsFocus = (query: URLSearchParams): TestsFocus | null => {
  const view = oneOf(testViews, query.get('view'))
  const tool = query.get('tool')
  const q = query.get('q')
  const test = query.get('test')
  const retry = attemptIndex(query.get('retry'))
  const many = (['outcome', 'project', 'spec', 'tag'] as const).flatMap((k) => {
    const values = names(query.getAll(k))
    return values.length ? [[k, values] as const] : []
  })
  const focus: TestsFocus = {
    ...(tool ? { tool } : {}),
    ...(view === null ? {} : { view }),
    ...Object.fromEntries(many),
    ...(q ? { q } : {}),
    ...(test ? { test } : {}),
    ...(test && retry !== null ? { retry } : {}),
    ...(test ? replayFocus(query) : {}),
    ...readSurface(query),
  }
  return Object.keys(focus).length ? focus : null
}

const testsQuery = (f: TestsFocus, q: URLSearchParams): void => {
  if (f.tool) q.set('tool', f.tool)
  if (f.view) q.set('view', f.view)
  for (const k of ['outcome', 'project', 'spec', 'tag'] as const) for (const v of f[k] ?? []) q.append(k, v)
  if (f.q) q.set('q', f.q)
  if (f.test) q.set('test', f.test)
  if (f.test && f.retry !== undefined) q.set('retry', String(f.retry))
  if (f.test && f.replay) replayQuery(f.replay, q)
  writeSurface(f, q)
}

type ResultsRoute = Extract<Route, { name: 'e2e' }>

const testLists: ReadonlySet<E2ETab> = new Set(['tests', 'flaky', 'slowest'])

/** The part of a focus the open section can show: a file and a text narrow the lists of tests, a band the flaky ones, and an error belongs to one repository. */
export const focusIn = (tab: E2ETab, repo: string | undefined, f: ResultFocus): ResultFocus => {
  const kept = [
    ...resultFilters,
    ...(testLists.has(tab) ? (['spec', 'q'] as const) : []),
    ...(tab === 'flaky' ? (['severity'] as const) : []),
    ...(tab === 'errors' && repo ? (['error'] as const) : []),
  ]
  return Object.fromEntries(kept.flatMap((k) => (f[k] ? [[k, f[k]]] : [])))
}

const inRepo = (parts: string[]): { repo?: string } =>
  parts.length >= 2 ? { repo: `${parts[0]}/${parts[1]}` } : {}

const resultsRoute = (parts: string[], query: URLSearchParams): ResultsRoute | null => {
  const at = inRepo(parts)
  if (parts.length === 4 && parts[2] === 'test' && parts[3]) return { name: 'e2e', ...at, test: parts[3] }
  if (parts.length === 1 || parts.length > 2) return null
  const tab = oneOf(e2eTabs, query.get('tab')) ?? 'overview'
  const severity = oneOf(flakyBands, query.get('severity'))
  const asked = Object.fromEntries(
    ([...resultFilters, 'spec', 'q', 'error'] as const).map((k) => [k, query.get(k) ?? '']),
  )
  return {
    name: 'e2e',
    ...at,
    ...(tab === 'overview' ? {} : { tab }),
    ...focusIn(tab, at.repo, { ...asked, ...(severity ? { severity } : {}) }),
  }
}

const testsRoute = (view: string, parts: string[], query: URLSearchParams): Route | null => {
  switch (view) {
    case 'results':
      return resultsRoute(parts, query)
    case 'flaky':
      return { name: 'flaky', ...inRepo(parts) }
    case 'speed':
      return { name: 'profile', ...inRepo(parts) }
    case 'interface':
      return { name: 'interface', ...inRepo(parts) }
    default:
      return null
  }
}

const testViewsBefore: Readonly<Record<string, string>> = {
  e2e: 'results',
  flaky: 'flaky',
  profile: 'speed',
  interface: 'interface',
}

const resultsHref = (r: ResultsRoute): string => {
  if (r.repo && r.test) return `#/tests/results/${r.repo}/test/${encodeURIComponent(r.test)}`
  const tab = r.tab ?? 'overview'
  const q = new URLSearchParams(tab === 'overview' ? {} : { tab })
  for (const [k, v] of Object.entries(focusIn(tab, r.repo, r))) q.set(k, v)
  const rest = q.toString()
  return `#/tests${r.repo ? `/results/${r.repo}` : ''}${rest ? `?${rest}` : ''}`
}

const tabAliases: Record<string, RepoTab> = {
  pulls: 'prs',
  runs: 'runs',
  pipelines: 'runs',
  prs: 'prs',
  insights: 'insights',
  failures: 'failures',
  logs: 'logs',
  trends: 'trends',
}

const runTabParam = (v: string | null): string | null => (v === 'pipeline' ? 'canvas' : v)

const isPickTab = (v: string): v is PickTab => pickTabs.some((t) => t === v)

const parseHash = (hash: string): Route => {
  const { path, query } = splitHash(hash)
  const parts = path.split('/').filter(Boolean).map(safeDecode)
  const head = parts[0] ?? ''
  if (head === 'run' && parts.length >= 4) {
    const id = positive(parts[3] ?? null)
    const attempt = Number(parts[4] ?? 0)
    const tab = oneOf(runTabs, runTabParam(query.get('tab')))
    const vs = tab === 'compare' ? positive(query.get('vs')) : null
    const open = names(query.getAll('open'))
    const shut = names(query.getAll('shut'))
    const tests = tab === 'tests' ? testsFocus(query) : null
    if (id !== null) {
      const base = {
        name: 'run' as const,
        repo: `${parts[1]}/${parts[2]}`,
        id,
        attempt: Number.isSafeInteger(attempt) && attempt >= 0 ? attempt : 0,
      }
      return {
        ...base,
        ...(tab === null ? {} : { tab }),
        ...(vs === null ? {} : { vs }),
        ...jobFocus(query),
        ...(open.length ? { open } : {}),
        ...(shut.length ? { shut } : {}),
        ...(tests === null ? {} : { tests }),
      }
    }
  }
  if (head === 'r') {
    if (parts.length < 3) return { name: 'repos' }
    const tab = parts[3] === 'pipelines' ? 'runs' : parts[3]
    if (tab !== undefined && !isRepoTab(tab)) return { name: 'notfound', path: `/${parts.join('/')}` }
    const repoTab = isRepoTab(tab) ? tab : 'overview'
    return scoped(
      `${parts[1]}/${parts[2]}`,
      repoTab,
      repoTab === 'prs' ? oneOf(prFilters, query.get('state')) : null,
      repoTab === 'workflows' ? workflowPick(query) : {},
      repoTab === 'runs' ? runsView(query) : {},
    )
  }
  const alias = Object.hasOwn(tabAliases, head) ? tabAliases[head] : undefined
  if ((head === 'prs' || head === 'pulls') && parts.length < 3) return { name: 'prs', ...filtersOf(query) }
  if (head === 'failures' && parts.length < 3) return { name: 'failures', ...filtersOf(query) }
  if (head === 'repos') return { name: 'repos', ...filtersOf(query) }
  const before = own(testViewsBefore, head)
  if (before || head === 'tests')
    return (
      (before
        ? testsRoute(before, parts.slice(1), query)
        : testsRoute(parts[1] ?? 'results', parts.slice(2), query)) ?? {
        name: 'notfound',
        path: `/${parts.join('/')}`,
      }
    )
  if ((head === 'pipelines' || head === 'runs') && parts.length < 3)
    return { name: 'runs', ...runsView(query) }
  if (alias && parts.length >= 3) return scoped(`${parts[1]}/${parts[2]}`, alias)
  if (isPickTab(head)) return { name: 'pick', tab: head, ...filtersOf(query) }
  if (head === 'pr' && parts.length >= 4) {
    const number = positive(parts[3] ?? null)
    if (number !== null) return { name: 'pr', repo: `${parts[1]}/${parts[2]}`, number, ...prFocus(query) }
  }
  const performance = performanceRoute(head, query)
  if (performance) return performance
  if (head === 'login') {
    const said = (['error', 'reason', 'provider', 'request'] as const).flatMap((k) => {
      const v = query.get(k)
      return v ? [[k, v]] : []
    })
    return { name: 'login', ...Object.fromEntries(said) }
  }
  if (head === 'setup') {
    const token = query.get('token')
    const error = query.get('error')
    return { name: 'setup', ...(token ? { token } : {}), ...(error ? { error } : {}) }
  }
  if (head === 'admin') {
    const page = parts[1]
    return isSettingsSection(page) && page !== 'integrations'
      ? settingsRoute(page, query)
      : { name: 'overview' }
  }
  if (head === 'integrations') return settingsRoute('integrations', query)
  if (head === 'audit') return settingsRoute('audit', query)
  if (head === 'alerting' && parts[1] === 'thresholds') return settingsRoute('detectors', query)
  if (head === 'alerting') return { name: 'alerting', tab: isAlertingTab(parts[1]) ? parts[1] : 'rules' }
  if (head === 'settings') return settingsRoute(isSettingsTab(parts[1]) ? parts[1] : undefined, query)
  const page = own(pages, head)
  if (page) return page
  if (parts.length > 0) return { name: 'notfound', path: `/${parts.join('/')}` }
  const tab = oneOf(homeTabs, query.get('tab'))
  return tab === null ? { name: 'overview' } : { name: 'overview', tab }
}

let last: { hash: string; route: Route } | null = null

/** Parses a location hash; repeated calls with the same input return the same object. */
export const parseRoute = (hash: string): Route => {
  if (last && last.hash === hash) return last.route
  const route = parseHash(hash)
  last = { hash, route }
  return route
}

const prQuery = (f: PrFocus): string => {
  if (!f.tab) return ''
  const q = new URLSearchParams({ tab: f.tab })
  if (showsRun(f.tab) && f.run) {
    q.set('run', String(f.run))
    if (f.job) jobQuery(f, q)
  }
  return `?${q.toString()}`
}

const focusQuery = (f: RunFocus): string => {
  const q = new URLSearchParams()
  if (f.tab) q.set('tab', f.tab)
  if (f.tab === 'compare' && f.vs) q.set('vs', String(f.vs))
  jobQuery(f, q)
  for (const g of f.open ?? []) q.append('open', g)
  for (const g of f.shut ?? []) q.append('shut', g)
  if (f.tab === 'tests' && f.tests) testsQuery(f.tests, q)
  const out = q.toString()
  return out ? `?${out}` : ''
}

const unreachable = (value: never): never => {
  throw new Error(`unhandled link target ${JSON.stringify(value)}`)
}

const runsQuery = (view: RunsView): string => {
  const q = new URLSearchParams()
  if (view.status) q.set('status', view.status)
  if (view.q) q.set('q', view.q)
  const rest = q.toString()
  return rest ? `?${rest}` : ''
}

const repoQuery = (tab: RepoTab, state?: PrFilter, pick: WorkflowPick = {}, view: RunsView = {}): string => {
  if (tab === 'prs' && state) return `?state=${state}`
  if (tab === 'runs') return runsQuery(view)
  if (tab !== 'workflows' || !pick.workflow) return ''
  const q = new URLSearchParams({ wf: pick.workflow })
  if (pick.view && pick.view !== 'runs') q.set('view', pick.view)
  return `?${q.toString()}`
}

const repoHref = (
  repo: string,
  tab: RepoTab,
  state?: PrFilter,
  pick: WorkflowPick = {},
  view: RunsView = {},
): string =>
  !repo
    ? '#/repos'
    : tab === 'overview'
      ? `#/r/${repo}`
      : `#/r/${repo}/${tab}${repoQuery(tab, state, pick, view)}`

const withFilters = (query: string | undefined): string => (query ? `?${query}` : '')

export const href = (r: Route): string => {
  switch (r.name) {
    case 'overview':
      return r.tab ? `#/?tab=${r.tab}` : '#/'
    case 'repos':
      return `#/repos${withFilters(r.query)}`
    case 'repo':
      return repoHref(r.repo, r.tab, r.state, r, r)
    case 'runs':
      return r.repo ? repoHref(r.repo, 'runs', undefined, {}, r) : `#/runs${runsQuery(r)}`
    case 'prs':
      return r.repo ? repoHref(r.repo, 'prs') : `#/prs${withFilters(r.query)}`
    case 'flaky':
      return `#/tests/flaky${r.repo ? `/${r.repo}` : ''}`
    case 'profile':
      return `#/tests/speed${r.repo ? `/${r.repo}` : ''}`
    case 'e2e':
      return resultsHref(r)
    case 'interface':
      return `#/tests/interface${r.repo ? `/${r.repo}` : ''}`
    case 'trends':
    case 'queue':
    case 'cost':
    case 'delivery':
    case 'tuning':
      return performanceHref(r)
    case 'failures':
      return `#/failures${withFilters(r.query)}`
    case 'pick':
      return `#/${r.tab}${withFilters(r.query)}`
    case 'run':
      return `#/run/${r.repo}/${r.id}/${r.attempt}${focusQuery(r)}`
    case 'pr':
      return `#/pr/${r.repo}/${r.number}${prQuery(r)}`
    case 'notfound':
      return '#/'
    case 'local':
      return '#/local'
    case 'alerting':
      return `#/alerting/${r.tab ?? 'rules'}`
    case 'rules':
      return '#/alerting/rules'
    case 'sinks':
      return '#/alerting/sinks'
    case 'settings':
      return `${r.tab ? `#/settings/${r.tab}` : '#/settings'}${r.query ? `?${r.query}` : ''}`
    case 'login': {
      const q = new URLSearchParams()
      for (const k of ['error', 'reason', 'provider', 'request'] as const) if (r[k]) q.set(k, r[k])
      const rest = q.toString()
      return rest ? `#/login?${rest}` : '#/login'
    }
    case 'setup': {
      const q = new URLSearchParams()
      if (r.token) q.set('token', r.token)
      if (r.error) q.set('error', r.error)
      const rest = q.toString()
      return rest ? `#/setup?${rest}` : '#/setup'
    }
    default:
      return unreachable(r)
  }
}

export const repoOf = (r: Route): string | null => ('repo' in r ? (r.repo ?? null) : null)

/** The React key of the page a route opens: one per entity page (run, pull request), none otherwise.
 * A switch of repository then reuses the scope in place. */
export const pageKey = (r: Route): string | undefined => {
  switch (r.name) {
    case 'run':
      return `${r.repo}/${r.id}/${r.attempt}`
    case 'pr':
      return `${r.repo}/${r.number}`
    default:
      return undefined
  }
}

export const scopeRepoOf = (r: Route): string | null => (r.name === 'repo' && r.repo ? r.repo : null)

const followedPages: ReadonlySet<Route['name']> = new Set([
  'overview',
  'repos',
  'repo',
  'runs',
  'prs',
  'flaky',
  'profile',
  'e2e',
  'interface',
  'queue',
  'failures',
  'pick',
  'cost',
  'trends',
  'delivery',
  'tuning',
])

/** Whether a page lists what the followed repositories did, so it has nothing true to say before they were read. */
export const showsFollowed = (r: Route): boolean => followedPages.has(r.name)

const legacyHeads = new Set([
  ...Object.keys(tabAliases),
  ...Object.keys(testViewsBefore),
  'admin',
  'integrations',
  'audit',
])

/** The current form of a link written before a rename, or the hash itself when it is already current. */
export const canonicalHash = (hash: string): string => {
  const { path, query } = splitHash(hash)
  const parts = path.split('/').filter(Boolean)
  const head = parts[0] ?? ''
  const legacy =
    legacyHeads.has(head) ||
    (head === 'r' && parts[3] === 'pipelines') ||
    (head === 'tests' && parts[1] === 'results' && parts.length === 2) ||
    (head === 'run' && query.get('tab') === 'pipeline')
  const route = parseRoute(hash)
  return legacy && route.name !== 'notfound' ? href(route) : hash
}

let lastRepo = readStored(LAST_REPO_KEY) ?? ''

const settle = (): void => {
  const hash = location.hash
  const repo = repoOf(parseRoute(hash))
  if (repo && repo !== lastRepo) {
    lastRepo = repo
    writeStored(LAST_REPO_KEY, repo)
  }
  const next = canonicalHash(hash)
  if (next !== hash) history.replaceState(history.state, '', `${location.pathname}${location.search}${next}`)
}

const hearers = new Set<() => void>()

if (typeof window !== 'undefined') {
  settle()
  addEventListener('hashchange', () => {
    settle()
    for (const hear of hearers) hear()
  })
}

/** Every reader of the address hears of a change in the same event, so React draws them all at once. */
const subscribe = (hear: () => void) => {
  hearers.add(hear)
  return () => {
    hearers.delete(hear)
  }
}

const READ = 4
let read: readonly { hash: string; route: Route }[] = []

/** The route of a hash, read once for everybody: the same hash gives the same object. */
export const routeOf = (hash: string): Route => {
  const known = read.find((r) => r.hash === hash)
  if (known) return known.route
  const route = parseRoute(hash)
  read = [{ hash, route }, ...read.slice(0, READ - 1)]
  return route
}

const ShownHash = createContext<string | null>(null)

/** Holds the hash the page tree renders, so a page keeps one route while the next page loads. */
export const ShownHashProvider = ShownHash.Provider

/** True while the page on screen renders the address in the bar, false for the instant a deferred render still lags behind it. */
export const useAddressShown = (): boolean => {
  const shown = useContext(ShownHash)
  return useSyncExternalStore(
    subscribe,
    () => shown === null || shown === location.hash,
    () => true,
  )
}

/** The same question for a part of the page, asked while it is drawn: it is drawn again anyway once the page has caught up, so it does not listen. */
export const useCaughtUp = (): boolean => {
  const shown = useContext(ShownHash)
  return shown === null || shown === location.hash
}

/** The location hash; inside a page, the one that page renders, whatever the bar says meanwhile. */
export const useHash = (): string => {
  const shown = useContext(ShownHash)
  return useSyncExternalStore(
    subscribe,
    () => shown ?? location.hash,
    () => shown ?? '',
  )
}

/** The route of the location hash. */
export const useRoute = (): Route => routeOf(useHash())

/** One fact of the route, such as the page it names: its reader is drawn again only when that fact changes. */
export const useRouteFact = <T extends string | number | boolean | null | undefined>(
  factOf: (route: Route) => T,
): T => {
  const shown = useContext(ShownHash)
  return useSyncExternalStore(
    subscribe,
    () => factOf(routeOf(shown ?? location.hash)),
    () => factOf(routeOf(shown ?? '')),
  )
}

const HeldRepo = createContext<string | null>(null)

/** Holds everything inside it to one repository, as on the pages of that repository. */
export const HeldRepoProvider = HeldRepo.Provider

/** The repository that what is drawn here is about: the one it is held to, else the one that is open. */
export const useScopeRepo = (): string | null => {
  const held = useContext(HeldRepo)
  const open = useRouteFact(scopeRepoOf)
  return held ?? open
}

export const runHref = (r: { repo: string; id: number; attempt: number }, focus: RunFocus = {}): string =>
  href({ name: 'run', repo: r.repo, id: r.id, attempt: r.attempt, ...focus })

/** Rewrites the hash without a history entry and wakes every hash reader. */
export const replaceHash = (next: string): void => {
  if (next === location.hash) return
  const oldURL = location.href
  history.replaceState(history.state, '', `${location.pathname}${location.search}${next}`)
  dispatchEvent(new HashChangeEvent('hashchange', { oldURL, newURL: location.href }))
}
