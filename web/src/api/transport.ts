import { isAppConfig } from '../model/guards'
import type { AppConfig, Mode } from '../model/types'

export type { Mode }

/** What a request asks for by name; a list is sent as the same name once for each value. */
export type Params = Record<string, string | number | readonly string[] | undefined>

type Route = { path: string; params?: Params }

const query = (params: Route['params']): string => {
  const q = new URLSearchParams()
  for (const [k, v] of Object.entries(params ?? {}))
    for (const one of Array.isArray(v) ? v : [v])
      if (one !== undefined && one !== '') q.append(k, String(one))
  const s = q.toString()
  return s ? `?${s}` : ''
}

const demoVariant = (...known: string[]): string => {
  const run = new URLSearchParams(location.search).get('run') ?? ''
  return known.includes(run) ? `-${run}` : ''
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

const demoPath = ({ path, params }: Route): string => {
  const asked = (name: string, or = ''): string => String(params?.[name] ?? or)
  if (params?.format === 'csv') return `demo/${path}.csv`
  switch (path) {
    case 'runs':
      return 'demo/runs.json'
    case 'run':
      return `demo/run${demoVariant('small', 'live')}.json`
    case 'run/samples':
      return `demo/samples/${asked('job', '0')}.json`
    case 'run/graph':
      return `demo/graph${demoVariant('small', 'live')}.json`
    case 'run/diagnosis':
      return `demo/diagnosis${demoVariant('small', 'live')}.json`
    case 'run/logs':
      return `demo/logs/${asked('job', '0')}.txt`
    case 'pr':
      return `demo/pr/${asked('number', '0')}.json`
    case 'pr/files':
    case 'pr/context':
    case 'pr/e2e':
      return `demo/${path}-${asked('number', '0')}.json`
    case 'run/tests':
      return `demo/run/tests${demoVariant('live')}.json`
    case 'run/e2e':
    case 'run/e2e/compare':
    case 'run/e2e/timeline':
    case 'run/e2e/causes':
      return `demo/${path}${demoVariant('live') || e2eVariant(params?.id)}.json`
    case 'run/e2e/test':
      return `demo/run/e2e/test/${encodeURIComponent(asked('test'))}.json`
    case 'e2e/tests':
      return `demo/e2e/tests-${asked('sort', 'failing')}.json`
    case 'e2e/errors/tests':
      return `demo/e2e/errors/${encodeURIComponent(asked('error'))}.json`
    case 'e2e/history':
      return `demo/e2e/history/${encodeURIComponent(asked('test'))}.json`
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
