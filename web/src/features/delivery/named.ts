import { useMemo, useSyncExternalStore } from 'react'
import { readStored, writeStored } from '../../app/persist'
import { deployOf } from './delivery'

const KEY = 'mitoshi-deploys'
const MAX = 100
const MAX_TEXT = 300

/** What this browser counts as a deploy, by repository, as `kind:name`. */
export type Named = Readonly<Record<string, string>>

const repoName = /^[\w.-]{1,100}\/[\w.-]{1,100}$/

/** Reads the kept choices; anything that is not a repository with a definition is dropped. */
export const readNamed = (raw: string | null): Named => {
  if (!raw) return {}
  try {
    const v: unknown = JSON.parse(raw)
    if (typeof v !== 'object' || v === null || Array.isArray(v)) return {}
    return Object.fromEntries(
      Object.entries(v)
        .filter(
          (e): e is [string, string] =>
            repoName.test(e[0]) &&
            typeof e[1] === 'string' &&
            e[1].length <= MAX_TEXT &&
            deployOf(e[1]) !== null,
        )
        .slice(-MAX),
    )
  } catch {
    return {}
  }
}

/** The choices with one changed; null forgets the one of that repository, and past the limit the oldest go. */
export const withNamed = (all: Named, repo: string, deploy: string | null): Named => {
  const rest = Object.entries(all).filter(([r]) => r !== repo)
  return Object.fromEntries((deploy ? [...rest, [repo, deploy]] : rest).slice(-MAX))
}

const listeners = new Set<() => void>()

const subscribe = (cb: () => void): (() => void) => {
  listeners.add(cb)
  addEventListener('storage', cb)
  return () => {
    listeners.delete(cb)
    removeEventListener('storage', cb)
  }
}

const raw = (): string | null => readStored(KEY)

/** Keeps what a repository counts as a deploy in this browser, or forgets it with null. */
export const nameDeploy = (repo: string, deploy: string | null): void => {
  const next = withNamed(readNamed(raw()), repo, deploy)
  writeStored(KEY, Object.keys(next).length > 0 ? JSON.stringify(next) : null)
  for (const l of listeners) l()
}

/** The definitions of a deploy kept in this browser. */
export const useNamed = (): Named => {
  const text = useSyncExternalStore(subscribe, raw, () => null)
  return useMemo(() => readNamed(text), [text])
}
