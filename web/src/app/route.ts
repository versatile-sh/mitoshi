import { useSyncExternalStore } from 'react'
import { readStored, writeStored } from './persist'

export type LogFocus = { job?: number; step?: number; line?: number }

export const runTabs = ['summary', 'pipeline', 'jobs', 'insights', 'failures', 'shards'] as const
export type RunTab = (typeof runTabs)[number]

export const jobPanes = ['steps', 'logs'] as const
export type JobPane = (typeof jobPanes)[number]

export type RunFocus = LogFocus & { tab?: RunTab; pane?: JobPane }

export const settingsTabs = ['general', 'detectors', 'display', 'data', 'tokens'] as const
export type SettingsTab = (typeof settingsTabs)[number]

export const repoTabs = ['overview', 'pipelines', 'prs', 'insights', 'failures', 'logs', 'trends'] as const
export type RepoTab = (typeof repoTabs)[number]

export const alertingTabs = ['rules', 'sinks', 'thresholds'] as const
export type AlertingTab = (typeof alertingTabs)[number]

export type Route =
  | { name: 'overview' }
  | { name: 'repos' }
  | { name: 'repo'; repo: string; tab: RepoTab }
  | ({ name: 'run'; repo: string; id: number; attempt: number } & RunFocus)
  | { name: 'pr'; repo: string; number: number }
  | { name: 'local' }
  | { name: 'alerting'; tab?: AlertingTab }
  | { name: 'access' }
  | { name: 'audit' }
  | { name: 'policy' }
  | { name: 'compliance' }
  | { name: 'integrations' }
  | { name: 'settings'; tab?: SettingsTab }
  | { name: 'login'; error?: string }
  | { name: 'runs'; repo: string }
  | { name: 'prs'; repo: string }
  | { name: 'rules' }
  | { name: 'sinks' }

export type RouteName = Route['name']

const splitHash = (hash: string): { path: string; query: URLSearchParams } => {
  const raw = hash.replace(/^#\/?/, '')
  const at = raw.indexOf('?')
  return {
    path: at === -1 ? raw : raw.slice(0, at),
    query: new URLSearchParams(at === -1 ? '' : raw.slice(at + 1)),
  }
}

const positive = (v: string | null): number | null => {
  if (v === null) return null
  const n = Number(v)
  return Number.isSafeInteger(n) && n > 0 ? n : null
}

const pages: Record<string, Route> = {
  repos: { name: 'repos' },
  local: { name: 'local' },
  integrations: { name: 'integrations' },
}

const isRepoTab = (v: string | undefined): v is RepoTab => repoTabs.some((t) => t === v)

const isAlertingTab = (v: string | undefined): v is AlertingTab => alertingTabs.some((t) => t === v)

const isSettingsTab = (v: string | undefined): v is SettingsTab => settingsTabs.some((t) => t === v)

const oneOf = <T extends string>(list: readonly T[], v: string | null): T | null =>
  list.find((x) => x === v) ?? null

const scoped = (repo: string, tab: RepoTab): Route => (repo ? { name: 'repo', repo, tab } : { name: 'repos' })

const tabAliases: Record<string, RepoTab> = {
  runs: 'pipelines',
  prs: 'prs',
  insights: 'insights',
  failures: 'failures',
  logs: 'logs',
  trends: 'trends',
}

const adminPages: Record<string, Route> = {
  access: { name: 'access' },
  audit: { name: 'audit' },
  policy: { name: 'policy' },
  compliance: { name: 'compliance' },
}

export const parseRoute = (hash: string, fallbackRepo: string): Route => {
  const { path, query } = splitHash(hash)
  const parts = path.split('/').filter(Boolean).map(decodeURIComponent)
  const head = parts[0] ?? ''
  if (head === 'run' && parts.length >= 4) {
    const id = Number(parts[3])
    const attempt = Number(parts[4] ?? 0)
    const job = positive(query.get('job'))
    const step = positive(query.get('step'))
    const line = positive(query.get('line'))
    const tab = oneOf(runTabs, query.get('tab'))
    const pane = oneOf(jobPanes, query.get('pane'))
    if (Number.isSafeInteger(id)) {
      const base = {
        name: 'run' as const,
        repo: `${parts[1]}/${parts[2]}`,
        id,
        attempt: Number.isSafeInteger(attempt) ? attempt : 0,
      }
      return {
        ...base,
        ...(tab === null ? {} : { tab }),
        ...(job === null ? {} : { job }),
        ...(step === null ? {} : { step }),
        ...(line === null ? {} : { line }),
        ...(pane === null ? {} : { pane }),
      }
    }
  }
  if (head === 'r') {
    if (parts.length < 3) return { name: 'repos' }
    const tab = parts[3]
    return scoped(`${parts[1]}/${parts[2]}`, isRepoTab(tab) ? tab : 'overview')
  }
  const alias = Object.hasOwn(tabAliases, head) ? tabAliases[head] : undefined
  if (alias) return scoped(parts.length >= 3 ? `${parts[1]}/${parts[2]}` : fallbackRepo, alias)
  if (head === 'pr' && parts.length >= 4) {
    const number = Number(parts[3])
    if (Number.isSafeInteger(number)) return { name: 'pr', repo: `${parts[1]}/${parts[2]}`, number }
  }
  if (head === 'login') {
    const error = query.get('error')
    return error ? { name: 'login', error } : { name: 'login' }
  }
  if (head === 'admin') return adminPages[parts[1] ?? ''] ?? { name: 'overview' }
  if (head === 'alerting') return { name: 'alerting', tab: isAlertingTab(parts[1]) ? parts[1] : 'rules' }
  if (head === 'settings')
    return isSettingsTab(parts[1]) ? { name: 'settings', tab: parts[1] } : { name: 'settings' }
  return pages[head] ?? { name: 'overview' }
}

const focusQuery = (f: RunFocus): string => {
  const q = new URLSearchParams()
  if (f.tab) q.set('tab', f.tab)
  if (f.job) q.set('job', String(f.job))
  if (f.step) q.set('step', String(f.step))
  if (f.line) q.set('line', String(f.line))
  if (f.pane) q.set('pane', f.pane)
  const out = q.toString()
  return out ? `?${out}` : ''
}

const repoHref = (repo: string, tab: RepoTab): string =>
  !repo ? '#/repos' : tab === 'overview' ? `#/r/${repo}` : `#/r/${repo}/${tab}`

export const href = (r: Route): string => {
  switch (r.name) {
    case 'overview':
      return '#/'
    case 'repos':
      return '#/repos'
    case 'repo':
      return repoHref(r.repo, r.tab)
    case 'runs':
      return repoHref(r.repo, 'pipelines')
    case 'prs':
      return repoHref(r.repo, 'prs')
    case 'run':
      return `#/run/${r.repo}/${r.id}/${r.attempt}${focusQuery(r)}`
    case 'pr':
      return `#/pr/${r.repo}/${r.number}`
    case 'local':
      return '#/local'
    case 'alerting':
      return `#/alerting/${r.tab ?? 'rules'}`
    case 'rules':
      return '#/alerting/rules'
    case 'sinks':
      return '#/alerting/sinks'
    case 'access':
      return '#/admin/access'
    case 'audit':
      return '#/admin/audit'
    case 'policy':
      return '#/admin/policy'
    case 'compliance':
      return '#/admin/compliance'
    case 'integrations':
      return '#/integrations'
    case 'settings':
      return r.tab ? `#/settings/${r.tab}` : '#/settings'
    case 'login':
      return r.error ? `#/login?error=${encodeURIComponent(r.error)}` : '#/login'
    default:
      return '#/'
  }
}

export const repoOf = (r: Route): string | null => ('repo' in r ? r.repo : null)

export const scopeRepoOf = (r: Route): string | null => (r.name === 'repo' && r.repo ? r.repo : null)

const LAST_REPO = 'mitoshi-repo'

const legacyHeads = new Set(Object.keys(tabAliases))

let lastRepo = readStored(LAST_REPO) ?? ''

const settle = (): void => {
  const hash = location.hash
  const head = splitHash(hash).path.split('/').find(Boolean) ?? ''
  const route = parseRoute(hash, lastRepo)
  const repo = repoOf(route)
  if (repo && repo !== lastRepo) {
    lastRepo = repo
    writeStored(LAST_REPO, repo)
  }
  const next = href(route)
  if (legacyHeads.has(head) && next !== hash)
    history.replaceState(history.state, '', `${location.pathname}${location.search}${next}`)
}

if (typeof window !== 'undefined') {
  settle()
  addEventListener('hashchange', settle)
}

const subscribe = (cb: () => void) => {
  addEventListener('hashchange', cb)
  return () => removeEventListener('hashchange', cb)
}

export const useHash = (): string => useSyncExternalStore(subscribe, () => location.hash)

export const useRoute = (fallbackRepo: string): Route => parseRoute(useHash(), fallbackRepo)

export const useScopeRepo = (): string | null => scopeRepoOf(parseRoute(useHash(), ''))

export const runHref = (r: { repo: string; id: number; attempt: number }, focus: RunFocus = {}): string =>
  href({ name: 'run', repo: r.repo, id: r.id, attempt: r.attempt, ...focus })
