import { useSyncExternalStore } from 'react'

export type LogFocus = { job?: number; step?: number; line?: number }

export type Route =
  | { name: 'runs'; repo: string }
  | ({ name: 'run'; repo: string; id: number; attempt: number } & LogFocus)

const positive = (v: string | null): number | undefined => {
  const n = Number(v)
  return v !== null && Number.isSafeInteger(n) && n > 0 ? n : undefined
}

const focusOf = (search: string): LogFocus => {
  const q = new URLSearchParams(search)
  const job = positive(q.get('job'))
  const step = positive(q.get('step'))
  const line = positive(q.get('line'))
  return {
    ...(job ? { job } : {}),
    ...(step ? { step } : {}),
    ...(line ? { line } : {}),
  }
}

export const parseRoute = (hash: string, fallbackRepo: string): Route => {
  const [path = '', search = ''] = hash.split('?', 2)
  const parts = path.replace(/^#\/?/, '').split('/').filter(Boolean).map(decodeURIComponent)
  if (parts[0] === 'run' && parts.length >= 4) {
    const id = Number(parts[3])
    const attempt = Number(parts[4] ?? 0)
    if (Number.isSafeInteger(id))
      return {
        name: 'run',
        repo: `${parts[1]}/${parts[2]}`,
        id,
        attempt: Number.isSafeInteger(attempt) ? attempt : 0,
        ...focusOf(search),
      }
  }
  if (parts[0] === 'runs' && parts.length >= 3) return { name: 'runs', repo: `${parts[1]}/${parts[2]}` }
  return { name: 'runs', repo: fallbackRepo }
}

const focusQuery = (f: LogFocus): string => {
  const q = new URLSearchParams()
  if (f.job) q.set('job', String(f.job))
  if (f.step) q.set('step', String(f.step))
  if (f.line) q.set('line', String(f.line))
  const s = q.toString()
  return s ? `?${s}` : ''
}

export const href = (r: Route): string =>
  r.name === 'run' ? `#/run/${r.repo}/${r.id}/${r.attempt}${focusQuery(r)}` : `#/runs/${r.repo}`

const subscribe = (cb: () => void) => {
  addEventListener('hashchange', cb)
  return () => removeEventListener('hashchange', cb)
}

export const useHash = (): string => useSyncExternalStore(subscribe, () => location.hash)

export const runHref = (r: { repo: string; id: number; attempt: number }, focus: LogFocus = {}): string =>
  href({ name: 'run', repo: r.repo, id: r.id, attempt: r.attempt, ...focus })
