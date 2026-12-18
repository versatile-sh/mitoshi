import { useSyncExternalStore } from 'react'

export type LogFocus = { job?: number; step?: number; line?: number }

export type Route =
  | { name: 'overview' }
  | { name: 'repos' }
  | { name: 'runs'; repo: string }
  | ({ name: 'run'; repo: string; id: number; attempt: number } & LogFocus)
  | { name: 'prs'; repo: string }
  | { name: 'pr'; repo: string; number: number }
  | { name: 'insights' }
  | { name: 'failures' }
  | { name: 'logs' }
  | { name: 'trends' }
  | { name: 'local' }
  | { name: 'rules' }
  | { name: 'sinks' }
  | { name: 'access' }
  | { name: 'audit' }
  | { name: 'policy' }
  | { name: 'compliance' }
  | { name: 'integrations' }
  | { name: 'settings' }
  | { name: 'login'; error?: string }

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
  insights: { name: 'insights' },
  failures: { name: 'failures' },
  logs: { name: 'logs' },
  trends: { name: 'trends' },
  local: { name: 'local' },
  integrations: { name: 'integrations' },
  settings: { name: 'settings' },
}

const adminPages: Record<string, Route> = {
  access: { name: 'access' },
  audit: { name: 'audit' },
  policy: { name: 'policy' },
  compliance: { name: 'compliance' },
}

const alertingPages: Record<string, Route> = {
  rules: { name: 'rules' },
  sinks: { name: 'sinks' },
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
    if (Number.isSafeInteger(id)) {
      const base = {
        name: 'run' as const,
        repo: `${parts[1]}/${parts[2]}`,
        id,
        attempt: Number.isSafeInteger(attempt) ? attempt : 0,
      }
      return {
        ...base,
        ...(job === null ? {} : { job }),
        ...(step === null ? {} : { step }),
        ...(line === null ? {} : { line }),
      }
    }
  }
  if (head === 'runs')
    return { name: 'runs', repo: parts.length >= 3 ? `${parts[1]}/${parts[2]}` : fallbackRepo }
  if (head === 'prs')
    return { name: 'prs', repo: parts.length >= 3 ? `${parts[1]}/${parts[2]}` : fallbackRepo }
  if (head === 'pr' && parts.length >= 4) {
    const number = Number(parts[3])
    if (Number.isSafeInteger(number)) return { name: 'pr', repo: `${parts[1]}/${parts[2]}`, number }
  }
  if (head === 'login') {
    const error = query.get('error')
    return error ? { name: 'login', error } : { name: 'login' }
  }
  if (head === 'admin') return adminPages[parts[1] ?? ''] ?? { name: 'overview' }
  if (head === 'alerting') return alertingPages[parts[1] ?? ''] ?? { name: 'rules' }
  return pages[head] ?? { name: 'overview' }
}

const focusQuery = (f: LogFocus): string => {
  const q = new URLSearchParams()
  if (f.job) q.set('job', String(f.job))
  if (f.step) q.set('step', String(f.step))
  if (f.line) q.set('line', String(f.line))
  const out = q.toString()
  return out ? `?${out}` : ''
}

export const href = (r: Route): string => {
  switch (r.name) {
    case 'overview':
      return '#/'
    case 'repos':
      return '#/repos'
    case 'run':
      return `#/run/${r.repo}/${r.id}/${r.attempt}${focusQuery(r)}`
    case 'prs':
      return `#/prs/${r.repo}`
    case 'pr':
      return `#/pr/${r.repo}/${r.number}`
    case 'insights':
      return '#/insights'
    case 'failures':
      return '#/failures'
    case 'logs':
      return '#/logs'
    case 'trends':
      return '#/trends'
    case 'local':
      return '#/local'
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
      return '#/settings'
    case 'login':
      return r.error ? `#/login?error=${encodeURIComponent(r.error)}` : '#/login'
    default:
      return `#/runs/${r.repo}`
  }
}

export const repoOf = (r: Route): string | null => ('repo' in r ? r.repo : null)

const subscribe = (cb: () => void) => {
  addEventListener('hashchange', cb)
  return () => removeEventListener('hashchange', cb)
}

export const useHash = (): string => useSyncExternalStore(subscribe, () => location.hash)

export const useRoute = (fallbackRepo: string): Route => parseRoute(useHash(), fallbackRepo)

export const runHref = (r: { repo: string; id: number; attempt: number }, focus: LogFocus = {}): string =>
  href({ name: 'run', repo: r.repo, id: r.id, attempt: r.attempt, ...focus })
