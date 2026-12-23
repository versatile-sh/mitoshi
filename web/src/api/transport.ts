import { again } from '../lib/again'
import { isAppConfig } from '../model/guards'
import type { AppConfig, Mode } from '../model/types'
import { performanceFile } from './demoPerformance'

export type { Mode }

/** What a request asks for by name; a list is sent as the same name once for each value. */
export type Params = Record<string, string | number | readonly string[] | undefined>

type Route = { path: string; params?: Params }

/** What stands before the path of every request to the server. */
export const API_ROOT = '/api/'

const query = (params: Route['params']): string => {
  const q = new URLSearchParams()
  for (const [k, v] of Object.entries(params ?? {}))
    for (const one of Array.isArray(v) ? v : [v])
      if (one !== undefined && one !== '') q.append(k, String(one))
  const s = q.toString()
  return s ? `?${s}` : ''
}

const demoVariant = (...known: string[]): string => {
  const asked = new URLSearchParams(location.search).get('demo') ?? ''
  return known.includes(asked) ? `-${asked}` : ''
}

const e2eSamples: Readonly<Record<string, string>> = {
  218: 'cypress',
  219: 'junit',
  471: 'stacks',
  '099': 'java',
}

const e2eVariant = (id: unknown): string => {
  const asked = new URLSearchParams(location.search).get('e2e') ?? ''
  const known = ['cypress', 'junit', 'names', 'machines', 'rerun', 'stacks', 'java'].includes(asked)
  const sample = known ? asked : e2eSamples[String(id).slice(-3)]
  return sample ? `-${sample}` : ''
}

const demoFolders = [
  'vxc',
  'mitoshi',
  'shinsoku',
  'web-shop',
  'orders-api',
  'design-kit',
  'mobile-app',
  'docs-site',
]

/** The repositories of the sample data; the first is the one the files at the root of `demo/` describe. */
export const demoRepos = ['vtc', ...demoFolders].map((name) => `versatile-sh/${name}`)

const ofRepository = new Set([
  'runs',
  'trends',
  'prs',
  'prs/page',
  'prs/counts',
  'repo/workflows',
  'run',
  'run/graph',
  'run/diagnosis',
  'run/attempts',
  'run/annotations',
  'run/artifacts',
  'run/workflow',
  'run/tests',
  'run/e2e',
  'run/e2e/compare',
  'run/e2e/timeline',
  'run/e2e/causes',
  'run/interface',
  'run/a11y',
])

const ofShop = new Set([
  'run/cache',
  'run/e2e/test',
  'e2e',
  'e2e/suites',
  'e2e/specs',
  'e2e/tests',
  'e2e/errors',
  'e2e/errors/tests',
  'e2e/history',
])

const runsThatGoOn: Readonly<Record<string, string>> = { 50322598281: 'mitoshi/running' }

const demoFolder = (path: string, params: Route['params']): string | undefined => {
  const goesOn = runsThatGoOn[String(params?.id)]
  if (goesOn && ofRepository.has(path)) return goesOn
  const name = demoFolders.find((folder) => params?.repo === `versatile-sh/${folder}`)
  const isCsv = params?.format === 'csv'
  const isOfShop = name === 'web-shop' && (ofShop.has(path) || (isCsv && path === 'run/e2e'))
  return isOfShop || (!isCsv && ofRepository.has(path)) ? name : undefined
}

const ownTests: ReadonlySet<string> = new Set(['failing', 'flaky'])

type Asked = (name: string, or?: string) => string

const listed = (path: string, asked: Asked): string => {
  switch (path) {
    case 'prs/page':
      return asked('state', 'open') === 'all' ? path : `${path}-${asked('state', 'open')}`
    case 'e2e/tests':
      return ownTests.has(asked('sort')) ? `${path}-${asked('sort')}` : path
    case 'run/e2e/test':
    case 'e2e/history':
      return `${path}/${encodeURIComponent(asked('test'))}`
    case 'e2e/errors/tests':
      return `e2e/errors/${encodeURIComponent(asked('error'))}`
    default:
      return path
  }
}

const fileName = (text: string): string => text.replace(/[^A-Za-z0-9]+/g, '-').replace(/^-|-$/g, '')

const demoPath = ({ path, params }: Route): string => {
  const asked: Asked = (name, or = '') => String(params?.[name] ?? or)
  const folder = demoFolder(path, params)
  const root = folder ? `/demo/fleet/${folder}` : '/demo'
  if (params?.format === 'csv') return `${root}/${path}${asked('list') && `/${asked('list')}`}.csv`
  if (folder) return `${root}/${listed(path, asked)}.json`
  const performance = performanceFile(path, params)
  if (performance) return performance
  switch (path) {
    case 'runs':
      return '/demo/runs.json'
    case 'run':
      return `/demo/run${demoVariant('small', 'live')}.json`
    case 'run/samples':
      return `/demo/samples/${asked('job', '0')}.json`
    case 'run/graph':
      return `/demo/graph${demoVariant('small', 'live')}.json`
    case 'run/diagnosis':
      return `/demo/diagnosis${demoVariant('small', 'live')}.json`
    case 'run/logs':
      return `/demo/logs/${asked('job', '0')}.txt`
    case 'logs/around':
      return '/demo/logs.json'
    case 'pr':
      return `/demo/pr/${asked('number', '0')}.json`
    case 'pr/files':
    case 'pr/context':
    case 'pr/runs':
    case 'pr/e2e':
    case 'pr/interface':
      return `/demo/${path}-${asked('number', '0')}.json`
    case 'run/tests':
      return `/demo/run/tests${demoVariant('live')}.json`
    case 'run/e2e':
    case 'run/e2e/compare':
    case 'run/e2e/timeline':
    case 'run/e2e/causes':
      return `/demo/${path}${demoVariant('live') || e2eVariant(params?.id)}.json`
    case 'run/e2e/replay':
      return `/demo/${path}/${asked('media')}.json`
    case 'run/e2e/replay/page':
      return `/demo/run/e2e/replay/${asked('media')}/page-${asked('n', '0')}.html`
    case 'run/e2e/replay/frame':
      return `/demo/run/e2e/replay/${asked('media')}/frame-${asked('n', '0')}.jpg`
    case 'run/e2e/replay/source':
      return `/demo/run/e2e/replay/${asked('media')}/source-${asked('n', '0')}.json`
    case 'run/interface/view':
      return `/demo/${path}/${fileName(asked('view')) || 'home'}.json`
    case 'e2e/tests':
      return `/demo/e2e/tests${asked('sort', 'all') === 'all' ? '' : `-${asked('sort')}`}.json`
    case 'tests/history':
    case 'flaky/history':
      return `/demo/${path}/${fileName(asked('name'))}.json`
    case 'trends':
      return `/demo/trends${demoVariant('small')}.json`
    default:
      return `/demo/${listed(path, asked)}.json`
  }
}

export const createTransport = (mode: Mode) => ({
  mode,
  url: (route: Route): string =>
    mode === 'demo' ? demoPath(route) : `${API_ROOT}${route.path}${query(route.params)}`,
  stream: (params: Partial<Record<'repo' | 'id' | 'attempt' | 'answers', string | number>>): string | null =>
    mode === 'demo' ? null : `${API_ROOT}stream${query(params)}`,
})

export type Transport = ReturnType<typeof createTransport>

export class ConfigUnavailableError extends Error {
  public readonly status: number | null

  public constructor(message: string, status: number | null) {
    super(message)
    this.name = 'ConfigUnavailableError'
    this.status = status
  }
}

/** The moment at which the sample data was taken: nothing in it is newer, and its pages begin their time here. */
export const SAMPLE_AT = '2026-12-18T15:57:40Z'

const CONFIG_TIMEOUT_MS = 5000

const demoConfig = (asked: URLSearchParams): AppConfig => ({
  mode: 'demo',
  repos: demoRepos,
  shared_dashboards: true,
  ...(asked.get('sync') === 'on-demand' ? { sync: 'on-demand' } : {}),
})

const LOST = 'lost'
const LATE = 'late'

const askConfig = (): Promise<Response | typeof LOST | typeof LATE> =>
  fetch('/api/config', {
    headers: { accept: 'application/json' },
    signal: AbortSignal.timeout(CONFIG_TIMEOUT_MS),
  }).catch((error: unknown) => (error instanceof DOMException ? LATE : LOST))

/** Resolves the deployment config; sample data is served only for an explicit `?demo` (with `sync=on-demand` as a local server that waits to be asked), any failure throws `ConfigUnavailableError`. */
export const detectMode = async (): Promise<AppConfig> => {
  const asked = new URLSearchParams(location.search)
  if (asked.has('demo')) return demoConfig(asked)
  const res = await again(askConfig, (answer) => answer === LOST)
  if (res === LOST || res === LATE) throw new ConfigUnavailableError('The server did not answer.', null)
  if (!res.ok) throw new ConfigUnavailableError(`The server answered HTTP ${res.status}.`, res.status)
  const body: unknown = await res.json().catch(() => null)
  if (!isAppConfig(body))
    throw new ConfigUnavailableError('The server sent an unexpected configuration.', res.status)
  return body
}
