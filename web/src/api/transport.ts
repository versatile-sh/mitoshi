import { isAppConfig } from '../model/guards'
import type { AppConfig } from '../model/types'

export type Mode = AppConfig['mode']

type Route = { path: string; params?: Record<string, string | number | undefined> }

const query = (params: Route['params']): string => {
  const q = new URLSearchParams()
  for (const [k, v] of Object.entries(params ?? {})) if (v !== undefined && v !== '') q.set(k, String(v))
  const s = q.toString()
  return s ? `?${s}` : ''
}

const demoVariant = (): string =>
  new URLSearchParams(location.search).get('run') === 'small' ? '-small' : ''

const demoPath = ({ path, params }: Route): string => {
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

export const detectMode = async (): Promise<AppConfig> => {
  if (new URLSearchParams(location.search).has('demo')) return { mode: 'demo', repos: ['versatile-sh/vtc'] }
  try {
    const res = await fetch('api/config', { headers: { accept: 'application/json' } })
    if (!res.ok) throw new Error(String(res.status))
    const body: unknown = await res.json()
    if (!isAppConfig(body)) throw new Error('bad config')
    return body
  } catch {
    return { mode: 'demo', repos: ['versatile-sh/vtc'] }
  }
}
