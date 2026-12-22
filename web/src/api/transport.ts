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

const demoVariant = (): string =>
  new URLSearchParams(location.search).get('run') === 'small' ? '-small' : ''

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
      return `demo/run${demoVariant()}.json`
    case 'run/samples':
      return `demo/samples/${params?.job ?? 0}.json`
    case 'run/graph':
      return `demo/graph${demoVariant()}.json`
    case 'run/diagnosis':
      return `demo/diagnosis${demoVariant()}.json`
    case 'run/logs':
      return `demo/logs/${params?.job ?? 0}.txt`
    case 'pr':
      return `demo/pr/${params?.number ?? 0}.json`
    case 'pr/files':
    case 'pr/context':
    case 'pr/e2e':
      return `demo/${path}-${params?.number ?? 0}.json`
    case 'run/e2e':
    case 'run/e2e/compare':
    case 'run/e2e/timeline':
      return `demo/${path}${e2eVariant()}.json`
    case 'run/e2e/test':
      return `demo/run/e2e/test/${encodeURIComponent(params?.test ?? '')}.json`
    case 'e2e/tests':
      return `demo/e2e/tests-${params?.sort ?? 'failing'}.json`
    case 'e2e/errors/tests':
      return `demo/e2e/errors/${encodeURIComponent(params?.error ?? '')}.json`
    case 'e2e/history':
      return `demo/e2e/history/${encodeURIComponent(params?.test ?? '')}.json`
    case 'trends':
      return `demo/trends${demoVariant()}.json`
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

/** Resolves the deployment config; sample data is served only for an explicit `?demo`, any failure throws `ConfigUnavailableError`. */
export const detectMode = async (): Promise<AppConfig> => {
  if (new URLSearchParams(location.search).has('demo')) return { mode: 'demo', repos: ['versatile-sh/vtc'] }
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
