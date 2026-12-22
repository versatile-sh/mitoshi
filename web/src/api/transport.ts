import { isAppConfig } from '../model/guards'
import type { AppConfig, Mode } from '../model/types'

export type { Mode }

type Route = { path: string; params?: Record<string, string | number | undefined> }

const query = (params: Route['params']): string => {
  const q = new URLSearchParams()
  for (const [k, v] of Object.entries(params ?? {})) if (v !== undefined && v !== '') q.set(k, String(v))
  const s = q.toString()
  return s ? `?${s}` : ''
}

const demoVariant = (...known: string[]): string => {
  const run = new URLSearchParams(location.search).get('run') ?? ''
  return known.includes(run) ? `-${run}` : ''
}

const e2eVariant = (): string => {
  const sample = new URLSearchParams(location.search).get('e2e') ?? ''
  return ['cypress', 'junit', 'names', 'machines', 'rerun'].includes(sample) ? `-${sample}` : ''
}

const demoPath = ({ path, params }: Route): string => {
  if (params?.format === 'csv') return `demo/${path}.csv`
  switch (path) {
    case 'runs':
      return 'demo/runs.json'
    case 'run':
      return `demo/run${demoVariant('small', 'live')}.json`
    case 'run/samples':
      return `demo/samples/${params?.job ?? 0}.json`
    case 'run/graph':
      return `demo/graph${demoVariant('small', 'live')}.json`
    case 'run/diagnosis':
      return `demo/diagnosis${demoVariant('small', 'live')}.json`
    case 'run/logs':
      return `demo/logs/${params?.job ?? 0}.txt`
    case 'pr':
      return `demo/pr/${params?.number ?? 0}.json`
    case 'pr/files':
    case 'pr/context':
    case 'pr/e2e':
      return `demo/${path}-${params?.number ?? 0}.json`
    case 'run/tests':
      return `demo/run/tests${demoVariant('live')}.json`
    case 'run/e2e':
    case 'run/e2e/compare':
    case 'run/e2e/timeline':
      return `demo/${path}${demoVariant('live') || e2eVariant()}.json`
    case 'run/e2e/test':
      return `demo/run/e2e/test/${encodeURIComponent(params?.test ?? '')}.json`
    case 'run/e2e/replay':
      return `demo/${path}/${params?.media ?? ''}.json`
    case 'run/e2e/replay/page':
      return `demo/run/e2e/replay/${params?.media ?? ''}/page-${params?.n ?? 0}.html`
    case 'run/e2e/replay/frame':
      return `demo/run/e2e/replay/${params?.media ?? ''}/frame-${params?.n ?? 0}.jpg`
    case 'run/e2e/replay/source':
      return `demo/run/e2e/replay/${params?.media ?? ''}/source-${params?.n ?? 0}.json`
    case 'e2e/tests':
      return `demo/e2e/tests-${params?.sort ?? 'failing'}.json`
    case 'e2e/errors/tests':
      return `demo/e2e/errors/${encodeURIComponent(params?.error ?? '')}.json`
    case 'e2e/history':
      return `demo/e2e/history/${encodeURIComponent(params?.test ?? '')}.json`
    case 'trends':
      return `demo/trends${demoVariant('small')}.json`
    default:
      return `demo/${path}.json`
  }
}

export const createTransport = (mode: Mode) => ({
  mode,
  url: (route: Route): string =>
    mode === 'demo' ? demoPath(route) : `api/${route.path}${query(route.params)}`,
  stream: (params: Route['params']): string | null => (mode === 'demo' ? null : `api/stream${query(params)}`),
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

const CONFIG_TIMEOUT_MS = 5000

const demoConfig = (asked: URLSearchParams): AppConfig => ({
  mode: 'demo',
  repos: ['versatile-sh/vtc'],
  ...(asked.get('sync') === 'on-demand' ? { sync: 'on-demand' } : {}),
})

/** Resolves the deployment config; sample data is served only for an explicit `?demo` (with `sync=on-demand` as a local server that waits to be asked), any failure throws `ConfigUnavailableError`. */
export const detectMode = async (): Promise<AppConfig> => {
  const asked = new URLSearchParams(location.search)
  if (asked.has('demo')) return demoConfig(asked)
  let res: Response
  try {
    res = await fetch('api/config', {
      headers: { accept: 'application/json' },
      signal: AbortSignal.timeout(CONFIG_TIMEOUT_MS),
    })
  } catch {
    throw new ConfigUnavailableError('The server did not answer.', null)
  }
  if (!res.ok) throw new ConfigUnavailableError(`The server answered HTTP ${res.status}.`, res.status)
  const body: unknown = await res.json().catch(() => null)
  if (!isAppConfig(body))
    throw new ConfigUnavailableError('The server sent an unexpected configuration.', res.status)
  return body
}
